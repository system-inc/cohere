package driver

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A project's runtimes (#zbed9xx) are each a program of its own, built from the runtime's roots under its own tsconfig
// after the fix phase, so it reads the bytes the fixes left. A runtime reports the type errors of every project file
// its program holds, a file it reaches by a type alone included, and the base program reports those of the files no
// runtime holds. Lint and fixes stay on the base program, for every file.

// runtimeTypes is what the runtimes' type checks found: every project file some runtime holds, whose type errors the
// base program leaves to them, and each runtime's check, in the runtimes' name order.
type runtimeTypes struct {
	held   map[tspath.PathKey]struct{}
	checks []runtimeTypeCheck
}

// runtimeTypeCheck is one runtime's type check: its name, its type findings, how many files it reported on, and what
// building and checking its program took, the wait for the base program's check aside.
type runtimeTypeCheck struct {
	name     string
	findings []typeFinding
	files    int
	elapsed  time.Duration
}

// typeFinding is one type error as the types phase prints it: the diagnostic; whether it is about the compiler
// options rather than the source, asked of the program that found it (Graph.IsOptionsDiagnostic compares the
// diagnostic's file to that program's own, and a runtime's program is gone by the time the phase prints); and the
// runtimes whose programs found it, in name order, none for the base program's.
type typeFinding struct {
	diagnostic *ast.Diagnostic
	options    bool
	runtimes   []string
}

// typeFindingsOf is graph's diagnostics as findings no runtime names.
func typeFindingsOf(graph *program.Graph, diagnostics []*ast.Diagnostic) []typeFinding {
	findings := make([]typeFinding, len(diagnostics))
	for index, diagnostic := range diagnostics {
		findings[index] = typeFinding{diagnostic: diagnostic, options: graph.IsOptionsDiagnostic(diagnostic)}
	}
	return findings
}

// runtimeRoots is every project file of graph that roots runtime, by file name: one a glob root matches, or one whose
// prologue holds a directive root (settings.Configuration.Rooted, next_js.HasFileDirective). Over the whole program
// rather than a named path's scope, since a run naming one file must not read a runtime as rootless. A file a plain
// ignore matched is no root, since nothing checks it, as settings.Configuration.ValidateSelectors leaves such files
// out of what an override reaches: a runtime rooted only in ignored files would check nothing and read green.
func runtimeRoots(graph *program.Graph, configuration *settings.Configuration, runtime settings.Runtime) []string {
	var roots []string
	for _, sourceFile := range graph.ProjectFiles() {
		fileName := sourceFile.FileName().AsString()
		if resolved := configuration.Resolve(fileName); resolved.Ignored && !resolved.TypesOnly {
			continue
		}
		if configuration.Rooted(runtime, fileName, func(directive string) bool {
			return next_js.HasFileDirective(sourceFile, directive)
		}) {
			roots = append(roots, fileName)
		}
	}
	return roots
}

// checkRuntimeTypes type-checks the project under each of configuration's runtimes, one at a time, each only once the
// base program's check is done, so no two programs' checkers run at once and the checker count is shared, never
// multiplied. Nothing holds a runtime's program once it is checked, so at most one stands beside the base program.
//
// projectFiles is the run's scope: a runtime reports on the files it holds inside it, less those a plain ignore
// matched, as the base program does (typeCheckedFiles). inputs is the run cache's recorder, nil when the run is not
// recorded, so a runtime's tsconfig and everything its build reads are the run's inputs too. persist is the base
// check's (finishScopedTypeCheck).
//
// A runtime with no root is refused before any is built, since a runtime that checks nothing can't read green.
func checkRuntimeTypes(
	invocation *cohereInvocation,
	callerContext context.Context,
	location projectLocation,
	graph *program.Graph,
	baseCheck *typeCheck,
	configuration *settings.Configuration,
	projectFiles []*ast.SourceFile,
	singleThreaded bool,
	inputs *program.InputRecorder,
	persist bool,
) (runtimeTypes, error) {
	if len(configuration.Runtimes) == 0 {
		return runtimeTypes{}, nil
	}
	roots := make([][]string, len(configuration.Runtimes))
	for index, runtime := range configuration.Runtimes {
		roots[index] = runtimeRoots(graph, configuration, runtime)
		if len(roots[index]) == 0 {
			return runtimeTypes{}, fmt.Errorf("validating the lint config: lint config %s: %q roots no file of the "+
				"program, ignored ones aside, and a runtime that checks nothing can't read green: name a glob one "+
				"of the project's files matches, or a directive one of them opens with",
				runtime.DeclaredIn, "runtimes."+runtime.Name+".roots")
		}
	}
	projectFileNames := make([]string, 0, len(graph.ProjectFiles()))
	for _, sourceFile := range graph.ProjectFiles() {
		projectFileNames = append(projectFileNames, sourceFile.FileName().AsString())
	}
	scope := make(map[tspath.PathKey]struct{}, len(projectFiles))
	for _, sourceFile := range projectFiles {
		scope[sourceFile.PathKey()] = struct{}{}
	}

	found := runtimeTypes{held: map[tspath.PathKey]struct{}{}}
	for index, runtime := range configuration.Runtimes {
		buildStart := time.Now()
		runtimeGraph, buildError := program.Build(program.Options{
			ConfigurationFileName: runtime.Configuration,
			FallbackModules:       cohereFallbackModules(),
			CurrentDirectory:      location.Root,
			SingleThreaded:        singleThreaded,
			Checkers:              testCheckerCount(invocation),
			Roots:                 roots[index],
			ProjectFileNames:      projectFileNames,
			Inputs:                inputs,
			ContentPack:           openContentPack(invocation, location.Root),
		})
		if buildError != nil {
			return runtimeTypes{}, fmt.Errorf("building the %s runtime's type graph: %w", runtime.Name, buildError)
		}
		buildDuration := time.Since(buildStart)
		// The build parsed beside the base program's check; the checking waits for it to end.
		baseCheck.wait()
		checkStart := time.Now()
		// No cache slot and no build info: every run checks a runtime whole.
		check := startTypeCheck(invocation, callerContext, runtimeGraph, program.BuildInformationStore{}, nil)
		var reported []*ast.SourceFile
		for _, sourceFile := range runtimeGraph.ProjectFiles() {
			found.held[sourceFile.PathKey()] = struct{}{}
			if _, inScope := scope[sourceFile.PathKey()]; inScope {
				reported = append(reported, sourceFile)
			}
		}
		reported, _ = typeCheckedFiles(reported, configuration)
		diagnostics := finishTypeCheck(invocation, callerContext, check, reported, persist)
		found.checks = append(found.checks, runtimeTypeCheck{
			name:     runtime.Name,
			findings: typeFindingsOf(runtimeGraph, diagnostics),
			files:    len(reported),
			elapsed:  buildDuration + time.Since(checkStart),
		})
	}
	return found, nil
}

// typeFindingIdentity is what makes two programs' type errors one finding: the file, the range, the code and the
// message.
type typeFindingIdentity struct {
	path     tspath.PathKey
	file     bool
	position int
	end      int
	code     int32
	message  string
}

// typeFindingIdentityOf is diagnostic's identity.
func typeFindingIdentityOf(diagnostic *ast.Diagnostic) typeFindingIdentity {
	identity := typeFindingIdentity{
		position: diagnostic.Loc().Pos(),
		end:      diagnostic.Loc().End(),
		code:     diagnostic.Code(),
		message:  diagnosticMessage(diagnostic),
	}
	if sourceFile := diagnostic.File(); sourceFile != nil {
		identity.path, identity.file = sourceFile.PathKey(), true
	}
	return identity
}

// mergeTypeFindings is the base program's type findings with each runtime's merged in, one finding per identity,
// naming every runtime that found it in name order. A finding the base program found too names none: the project's
// own program found it, so no runtime's globals are its cause. Only a finding about no file can be one, since the
// base reports no file a runtime holds.
//
// With no runtime, base is returned as it is, so a project that names none prints what it always has. With any, the
// findings are sorted, the ones about no file first, then by file, range, code and message.
func mergeTypeFindings(base []typeFinding, runtimes []runtimeTypeCheck) []typeFinding {
	if len(runtimes) == 0 {
		return base
	}
	type keyed struct {
		finding  typeFinding
		identity typeFindingIdentity
	}
	merged := make([]keyed, 0, len(base))
	foundByBase := make(map[typeFindingIdentity]bool, len(base))
	for _, finding := range base {
		identity := typeFindingIdentityOf(finding.diagnostic)
		foundByBase[identity] = true
		merged = append(merged, keyed{finding: finding, identity: identity})
	}
	foundByRuntime := map[typeFindingIdentity]int{}
	for _, check := range runtimes {
		for _, finding := range check.findings {
			identity := typeFindingIdentityOf(finding.diagnostic)
			if foundByBase[identity] {
				continue
			}
			if index, seen := foundByRuntime[identity]; seen {
				names := merged[index].finding.runtimes
				if names[len(names)-1] != check.name {
					merged[index].finding.runtimes = append(names, check.name)
				}
				continue
			}
			foundByRuntime[identity] = len(merged)
			merged = append(merged, keyed{
				finding: typeFinding{
					diagnostic: finding.diagnostic,
					options:    finding.options,
					runtimes:   []string{check.name},
				},
				identity: identity,
			})
		}
	}
	sort.SliceStable(merged, func(left, right int) bool {
		leftIdentity, rightIdentity := merged[left].identity, merged[right].identity
		switch {
		case leftIdentity.file != rightIdentity.file:
			return !leftIdentity.file
		case leftIdentity.path != rightIdentity.path:
			return leftIdentity.path < rightIdentity.path
		case leftIdentity.position != rightIdentity.position:
			return leftIdentity.position < rightIdentity.position
		case leftIdentity.end != rightIdentity.end:
			return leftIdentity.end < rightIdentity.end
		case leftIdentity.code != rightIdentity.code:
			return leftIdentity.code < rightIdentity.code
		}
		return leftIdentity.message < rightIdentity.message
	})
	findings := make([]typeFinding, len(merged))
	for index, entry := range merged {
		findings[index] = entry.finding
	}
	return findings
}

// runtimesClause is how a printed type error names the runtimes that found it, " (Node, WebBrowser)", and nothing
// for the base program's.
func runtimesClause(runtimes []string) string {
	if len(runtimes) == 0 {
		return ""
	}
	return " (" + strings.Join(runtimes, ", ") + ")"
}
