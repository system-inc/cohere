package driver

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/unused_exports"
)

// A project's runtimes (#zbed9xx) are each a program of its own, built from the runtime's roots under its own tsconfig
// after the fix phase, so it reads the bytes the fixes left. A runtime reports the type errors of every project file
// its program holds, a file it reaches by a type alone included, and the base program reports those of the files no
// runtime holds. A runtime lints the files it loads at run time, and the base program lints the rest, a file every
// runtime reaches by a type alone among them (runtime_lint.go). Fixes stay on the base program, for every file.
//
// Each configuration of the run names its own runtimes (#r1wsj43): the run's own, and each nested repository's, whose
// Cohere.ts governs its files. A runtime roots only files its configuration governs, so a root run never reads a
// submodule's files as the root's runtime's roots, nor the root's as the submodule's. Its program may still reach a
// file another configuration governs, which is then one it holds and reports on like any other.

// runtimePrograms is what the runtimes' programs found: every project file some runtime holds, whose type errors the
// base program leaves to them; each runtime's type check; every file some runtime lints, by PathKey, which the base
// program leaves to them; and each runtime's lint walk. Each list is the run's own runtimes first in name order, then
// each nested repository's, outermost first. lintStopped is whether some runtime found a source type error, which
// stops lint (sourceTypeFindings), so the runtimes checked after it walked nothing.
type runtimePrograms struct {
	held        map[tspath.PathKey]struct{}
	checks      []runtimeTypeCheck
	linted      map[tspath.PathKey]bool
	lints       []runtimeLint
	lintStopped bool

	// referencedExports is every export some runtime's program refers to, by file name and then export name, which
	// the unused report counts as referenced (unused_exports.ReferencedExports); nil in a run that doesn't ask for it.
	referencedExports map[string]map[string]bool
}

// runtimeTypeCheck is one runtime's type check: its label (projectRuntime.label), which its findings name, and how its
// `--verbose` line names it (projectRuntime.spoken), its type findings, how many files it reported on and how many of
// those replayed their semantic diagnostics from its slot, and what building and checking its program took, the wait
// for the base program's check aside.
type runtimeTypeCheck struct {
	name     string
	spoken   string
	findings []typeFinding
	files    int
	replayed int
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

// runtimeRoots is every project file of graph that roots runtime, by file name: one its configuration governs that a
// glob root matches, or whose prologue holds a directive root (settings.Configuration.Rooted,
// next_js.HasFileDirective). Over the whole program rather than a named path's scope, since a run naming one file
// must not read a runtime as rootless. A file a plain ignore matched is no root, since nothing checks it, as
// settings.Configuration.ValidateSelectors leaves such files out of what an override reaches: a runtime rooted only in
// ignored files would check nothing and read green. configuration is the run's, which says what governs each file and
// which ignores reach it, a parent's included.
func runtimeRoots(graph *program.Graph, configuration *settings.Configuration, runtime projectRuntime) []string {
	var roots []string
	for _, sourceFile := range graph.ProjectFiles() {
		fileName := sourceFile.FileName().AsString()
		governingDirectory := ""
		if governing := configuration.GoverningRepository(fileName); governing != nil {
			governingDirectory = governing.Directory
		}
		if governingDirectory != runtime.repositoryDirectory {
			continue
		}
		if resolved := configuration.Resolve(fileName); resolved.Ignored && !resolved.TypesOnly {
			continue
		}
		if runtime.configuration.Rooted(runtime.runtime, fileName, func(directive string) bool {
			return next_js.HasFileDirective(sourceFile, directive)
		}) {
			roots = append(roots, fileName)
		}
	}
	return roots
}

// runtimeProgramRoots is what a runtime's program is built from, roots and every declaration file among graph's project
// files, the base program's (#n3was7n). A program built from roots holds only what they import, and a project's ambient
// declarations are imported by nothing: a `.d.ts` declaring `*.svg` modules, or a `declare global`, reaches a file only
// because the project's tsconfig includes it. Without them a runtime reads every import such a file answers as missing,
// where the project's own program resolves it. They come from the project's tsconfig, never the runtime's, since a
// runtime's tsconfig is shared across projects and names no file of this one, and roots replace its include. Every
// runtime holds all of them, as tsc would build a program from that include: a declaration meant for one runtime alone
// is reported under the others too. A declaration file carries no code that runs, so the runtime type-checks it and
// never lints it: the run-time reach and the files a runtime lints are read from roots alone.
func runtimeProgramRoots(graph *program.Graph, roots []string) []string {
	programRoots := slices.Clone(roots)
	for _, sourceFile := range graph.ProjectFiles() {
		fileName := sourceFile.FileName().AsString()
		if sourceFile.IsDeclarationFile && !slices.Contains(roots, fileName) {
			programRoots = append(programRoots, fileName)
		}
	}
	return programRoots
}

// checkRuntimes type-checks the project under each runtime its configurations name (projectRuntimesOf), and lints the
// files each loads at run time, one runtime at a time, each only once the base program's check is done, so no two
// programs' checkers run at once and the checker count is shared, never multiplied. A runtime is walked right after
// its own check, and nothing holds its program once it is walked, so at most one stands beside the base program. A
// source type error stops lint wherever it is found, so once a runtime has one, the runtimes after it walk nothing:
// a walk of a runtime checked before it is thrown away with the rest of lint when the types phase bails.
//
// baseCheck is nil in a run that doesn't type-check, and then no runtime is checked either. lint is nil in a run that
// doesn't lint, and then no runtime is walked. unused asks each runtime's program what exports it refers to, for the
// unused report, since a runtime may resolve a module the project's own program doesn't.
//
// Each runtime checks against its own slot (attachRuntimeTypesCache) and keeps its build info in the slot's directory,
// so a warm run replays what its own program found before, never another's.
//
// projectFiles is the run's scope: a runtime reports on the files it holds inside it, less those a plain ignore
// matched, as the base program does (typeCheckedFiles). inputs is the run cache's recorder, nil when the run is not
// recorded, so a runtime's tsconfig and everything its build reads are the run's inputs too. persist is the base
// check's (finishScopedTypeCheck).
//
// A runtime that roots none of this run's files is refused before any is built, since a runtime that checks nothing
// can't read green, when no file its settings govern roots it either (runtimeRootedAnywhere): its roots are wrong
// wherever it is run. One that roots some file this run's program doesn't hold is noted, named among the summary's
// gaps, and passed over: a runtime the root's settings write for a project discovered below them, the only place it
// can be written, a nested repository's at a root run, and the root's runtimes in a project below. Refused there, it
// would stop every run of the root, or of that project. So is a runtime whose tsconfig type-checks none of the files
// it holds, as under noCheck: it roots files, and checks nothing.
func checkRuntimes(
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
	lint *runtimeLintRequest,
	unused bool,
) (runtimePrograms, error) {
	var runtimes []projectRuntime
	var roots [][]string
	for _, runtime := range projectRuntimesOf(configuration, location.Root) {
		rooted := runtimeRoots(graph, configuration, runtime)
		switch {
		case len(rooted) > 0:
			runtimes, roots = append(runtimes, runtime), append(roots, rooted)
			continue
		}
		rootedAnywhere, rootedAnywhereError := runtimeRootedAnywhere(invocation, configuration, runtime)
		if rootedAnywhereError != nil {
			return runtimePrograms{}, fmt.Errorf("reading what the %s runtime roots: %w", runtime.label(),
				rootedAnywhereError)
		}
		if !rootedAnywhere {
			return runtimePrograms{}, fmt.Errorf("validating the lint config: lint config %s: %q roots none of the "+
				"files this file governs and leaves checked, and a runtime that checks nothing can't read green: "+
				"name a glob one of them matches, or a directive one of them opens with",
				runtime.runtime.DeclaredIn, "runtimes."+runtime.runtime.Name+".roots")
		}
		noteRuntimeNotChecked(invocation, runtime, "roots none of this run's files")
	}
	if len(runtimes) == 0 {
		return runtimePrograms{}, nil
	}
	projectFileNames := projectFileNamesOf(graph)
	scope := make(map[tspath.PathKey]struct{}, len(projectFiles))
	for _, sourceFile := range projectFiles {
		scope[sourceFile.PathKey()] = struct{}{}
	}

	found := runtimePrograms{held: map[tspath.PathKey]struct{}{}, linted: map[tspath.PathKey]bool{}}
	for index, runtime := range runtimes {
		buildStart := time.Now()
		runtimeGraph, buildError := program.Build(program.Options{
			ConfigurationFileName: runtime.runtime.Configuration,
			FallbackModules:       cohereFallbackModules(),
			CurrentDirectory:      location.Root,
			SingleThreaded:        singleThreaded,
			Checkers:              testCheckerCount(invocation),
			Roots:                 runtimeProgramRoots(graph, roots[index]),
			ProjectFileNames:      projectFileNames,
			Inputs:                inputs,
			ContentPack:           openContentPack(invocation, location.Root),
		})
		if buildError != nil {
			return runtimePrograms{}, fmt.Errorf("building the %s runtime's type graph: %w", runtime.label(),
				buildError)
		}
		buildDuration := time.Since(buildStart)
		// A file the runtime's tsconfig leaves unchecked stays the project's own program's, which reports it under its
		// own tsconfig: held, nobody would, and the summary would still count it checked.
		// Nor does it answer for a file only a route handler reaches through a `'use client'` file: the base program
		// does.
		programRoots := runtimeProgramRoots(graph, roots[index])
		behind, runtimeReach, reachError := runtimeReaches(runtimeGraph, runtime, roots[index], programRoots)
		if reachError != nil {
			return runtimePrograms{}, fmt.Errorf("reading what the %s runtime loads: %w", runtime.label(), reachError)
		}
		var checked []*ast.SourceFile
		for _, sourceFile := range runtimeGraph.ProjectFiles() {
			if runtimeTypeChecksFile(runtimeGraph, sourceFile) && !behind[sourceFile.FileName().AsString()] {
				checked = append(checked, sourceFile)
			}
		}
		if len(checked) == 0 {
			noteRuntimeNotChecked(invocation, runtime, "type-checks none of the files it holds")
			continue
		}
		// A run that type-checks keeps each runtime's slot, its types section and, on a recorded run, its findings,
		// which lint reads below. A run that only lints is never recorded, and keeps none.
		var slot *programCaches
		if baseCheck != nil {
			// The build parsed beside the base program's check; the slot and the checking wait for it to end.
			baseCheck.wait()
			checkStart := time.Now()
			slot = attachRuntimeTypesCache(invocation, runtimeGraph, location, runtime)
			check := startTypeCheck(invocation, callerContext, runtimeGraph,
				runtimeBuildInformationStore(invocation, location.Root, slot), slot)
			var reported []*ast.SourceFile
			for _, sourceFile := range checked {
				found.held[sourceFile.PathKey()] = struct{}{}
				if _, inScope := scope[sourceFile.PathKey()]; inScope {
					reported = append(reported, sourceFile)
				}
			}
			reported, _ = typeCheckedFiles(reported, configuration)
			diagnostics := finishTypeCheck(invocation, callerContext, check, reported, persist)
			replayed := 0
			if check.replayed > 0 {
				replayed = check.reuse.ReplayedAmong(reported)
			}
			typeCheck := runtimeTypeCheck{
				name:     runtime.label(),
				spoken:   runtime.spoken(),
				findings: typeFindingsOf(runtimeGraph, diagnostics),
				files:    len(reported),
				replayed: replayed,
				elapsed:  buildDuration + time.Since(checkStart),
			}
			found.checks = append(found.checks, typeCheck)
			found.lintStopped = found.lintStopped || sourceTypeFindings(typeCheck.findings) > 0
		}
		if unused {
			found.referencedExports = mergeReferencedExports(found.referencedExports,
				unused_exports.ReferencedExports(callerContext, runtimeGraph, runtimeGraph.ProjectFiles()))
		}
		if lint == nil || found.lintStopped {
			continue
		}
		walked, walkError := lintRuntime(callerContext, invocation, location, graph, runtimeGraph, configuration,
			runtime, runtimeReach, scope, lint, slot)
		if walkError != nil {
			return runtimePrograms{}, walkError
		}
		for pathKey := range walked.pathKeys {
			found.linted[pathKey] = true
		}
		found.lints = append(found.lints, walked)
	}
	return found, nil
}

// mergeReferencedExports is into with every export in more added, each by file name and then export name, made when
// into is nil and more names some.
func mergeReferencedExports(
	into map[string]map[string]bool,
	more map[string]map[string]bool,
) map[string]map[string]bool {
	merged := into
	for fileName, names := range more {
		if merged == nil {
			merged = map[string]map[string]bool{}
		}
		if merged[fileName] == nil {
			merged[fileName] = map[string]bool{}
		}
		for name := range names {
			merged[fileName][name] = true
		}
	}
	return merged
}

// noteRuntimeNotChecked says that runtime was not checked in this run, and why, in every mode, `--json` among them,
// and names it among the summary's gaps: the files it would have checked are the project's own program's to report,
// and a reader must not take that for the runtime's verdict.
//
// Mutates: invocation the runtime is among the summary's runtimes not checked
func noteRuntimeNotChecked(invocation *cohereInvocation, runtime projectRuntime, why string) {
	fmt.Fprintf(invocation.streams.errors, "note: the runtime %s %s, so it was not checked here\n", runtime.spoken(),
		why)
	showWarning(invocation)
	invocation.summary.Gaps.RuntimesNotChecked = append(invocation.summary.Gaps.RuntimesNotChecked, runtime.label())
}

// runtimeRootedAnywhere reports whether some file runtime's settings govern roots it, asked of the repository's own
// listing rather than this run's program (settings_file.WalkGoverned, the walk discovery makes): a runtime the root's
// settings write for a project discovered below them roots none of the root project's files, and one written for the
// root roots none of a project's below. Asked only of a runtime that roots none of this run's files, so a run each of
// whose runtimes roots one of its own walks nothing.
//
// A file counts as runtimeRoots counts it: a TypeScript or JavaScript source neither git's rules, the ignorePatterns
// nor a plain ignore leave out, matched against the runtime's roots from its settings file's directory. The glob roots
// are matched over the whole listing first, which reads no file. Only when none matches is any file read, for its
// prologue, nearest first, stopping at the first that holds a directive root; a file whose bytes don't hold the
// directive at all is not parsed, so one written with an escape in its quotes is not found, and refused, never let by.
// Every directory the walk listed, every ignore file it read and every file opened is an input of the run cache, so a
// typo fixed, or a root file added or deleted, misses the replay.
func runtimeRootedAnywhere(
	invocation *cohereInvocation,
	configuration *settings.Configuration,
	runtime projectRuntime,
) (bool, error) {
	ignorePatterns, rootIgnorePatternsError := rootIgnorePatterns(runtime.configuration.Root)
	if rootIgnorePatternsError != nil {
		return false, rootIgnorePatternsError
	}
	var candidates []string
	walk, walkError := settings_file.WalkGoverned(
		runtime.configuration.Root,
		ignorePatterns,
		func(listed settings_file.GovernedDirectory) bool {
			for _, entry := range listed.Entries {
				if !entry.Type().IsRegular() || listed.IgnoredByPatterns(entry.Name()) ||
					listed.IgnoredByGit(entry.Name(), false) {
					continue
				}
				fileName := filepath.Join(listed.Path, entry.Name())
				if !isRuntimeSource(fileName) {
					continue
				}
				if resolved := configuration.Resolve(fileName); resolved.Ignored && !resolved.TypesOnly {
					continue
				}
				if runtime.configuration.Rooted(runtime.runtime, fileName, func(string) bool { return false }) {
					return true
				}
				candidates = append(candidates, fileName)
			}
			return false
		},
	)
	if walkError != nil {
		return false, walkError
	}
	declareListedWalk(invocation, walk.Directories, walk.IgnoreFiles,
		trackedIgnoredIndex{index: walk.Index, root: walk.IndexRoot, scope: walk.IndexScope})
	if walk.Found {
		return true, nil
	}
	var directives []string
	for _, root := range runtime.runtime.Roots {
		if root.Directive != "" {
			directives = append(directives, root.Directive)
		}
	}
	if len(directives) == 0 {
		return false, nil
	}
	for _, fileName := range candidates {
		text, readError := os.ReadFile(fileName)
		if readError != nil {
			return false, readError
		}
		declareRunCacheInputs(invocation, fileName)
		if !slices.ContainsFunc(directives, func(directive string) bool {
			return bytes.Contains(text, []byte(directive))
		}) {
			continue
		}
		rooted := tspath.NormalizePath(fileName)
		sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: tspath.RootedFilePath(rooted),
			PathKey:  tspath.PathKey(rooted),
		}, string(text), core.GetScriptKindFromFileName(tspath.RootedFilePath(source_name.TreatedAs(rooted))))
		if runtime.configuration.Rooted(runtime.runtime, fileName, func(directive string) bool {
			return next_js.HasFileDirective(sourceFile, directive)
		}) {
			return true, nil
		}
	}
	return false, nil
}

// isRuntimeSource reports whether the file at fileName is one a runtime's program could root: TypeScript or
// JavaScript, as the program parses it, an Adamic `.a` file as TypeScript (source_name.TreatedAs).
func isRuntimeSource(fileName string) bool {
	switch core.GetScriptKindFromFileName(
		tspath.RootedFilePath(source_name.TreatedAs(tspath.NormalizePath(fileName))),
	) {
	case core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX:
		return true
	}
	return false
}

// runtimeTypeChecksFile reports whether graph, a runtime's program, type-checks sourceFile as it does a TypeScript
// file: one the compiler's own test does not skip (Program.SkipTypeChecking: noCheck, skipLibCheck on a declaration
// file, skipDefaultLibCheck on a default library, a JavaScript file checkJs or `// @ts-nocheck` turns off), and no
// plain JavaScript file, one with neither checkJs nor `// @ts-check`, which the checker reports only the few errors
// plain JavaScript gets (ast.IsPlainJSFile).
func runtimeTypeChecksFile(graph *program.Graph, sourceFile *ast.SourceFile) bool {
	if graph.Program.SkipTypeChecking(sourceFile, false) {
		return false
	}
	return !ast.IsPlainJSFile(sourceFile, graph.Program.Options().CheckJs)
}

// runtimeBuildInformationStore is where a runtime's program keeps its incremental build info: its slot's own
// directory, under the identity the project's own program keeps its build info under (typesBuildInformationStore).
// The file is named by the tsconfig's path, so a runtime that names the project's tsconfig, or two that share one,
// would read and overwrite each other's in one directory. The zero store, so a full check that writes none, with no
// slot.
func runtimeBuildInformationStore(
	invocation *cohereInvocation,
	root string,
	slot *programCaches,
) program.BuildInformationStore {
	if slot == nil {
		return program.BuildInformationStore{}
	}
	store := typesBuildInformationStore(invocation, root)
	if store.Directory != "" {
		store.Directory = slot.directory
	}
	return store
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
// naming every runtime that found it, sorted by label. A finding the base program found too names none: the project's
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
				if !slices.Contains(merged[index].finding.runtimes, check.name) {
					merged[index].finding.runtimes = append(merged[index].finding.runtimes, check.name)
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
		// Found in the checks' order, the run's own runtimes before each nested repository's, which is no label
		// order: `Node` sorts after `Libraries/base: Node`.
		slices.Sort(entry.finding.runtimes)
		findings[index] = entry.finding
	}
	return findings
}

// printTypeFindings prints the types phase's findings, each naming the runtimes that found it, or in the human view
// the one line that stands for them when a generated file is missing (foldTypeDiagnostics).
//
// Mutates: typeErrorFiles each file a finding about the source is in, which no readiness can call ready, is marked
func printTypeFindings(
	invocation *cohereInvocation,
	missing []program.MissingInput,
	findings []typeFinding,
	typeErrorFiles map[string]bool,
) {
	diagnostics := make([]*ast.Diagnostic, len(findings))
	for index, found := range findings {
		diagnostics[index] = found.diagnostic
		if file := found.diagnostic.File(); file != nil && !found.options {
			typeErrorFiles[file.FileName().AsString()] = true
		}
	}
	if foldTypeDiagnostics(invocation, missing, diagnostics) {
		return
	}
	for _, found := range findings {
		printCompilerDiagnostic(invocation, found.diagnostic, found.runtimes)
	}
}

// printRuntimeTypeLines prints each runtime's `--verbose` line after the types phase's own: its count before the
// merge, so the lines can add up to more than the phase's, what its build and check took, and what its slot replayed,
// which the summary counts too.
//
// Mutates: invocation its summary's TypesReplayed gains what each runtime's slot replayed
func printRuntimeTypeLines(invocation *cohereInvocation, checks []runtimeTypeCheck) {
	for _, check := range checks {
		replayedClause := ""
		if check.replayed > 0 {
			invocation.summary.Cache.TypesReplayed += check.replayed
			replayedClause = fmt.Sprintf("; %d of %d files' semantic diagnostics replayed from cache",
				check.replayed, check.files)
		}
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"types under %s: %d diagnostics over %d files in %s%s\n",
			check.spoken, len(check.findings), check.files, round(check.elapsed), replayedClause,
		)
	}
}

// sourceTypeFindings is how many of findings are about the source rather than the compiler options: the ones that
// stop lint, since only they make the semantics wrong (program.IsOptionsDiagnostic).
func sourceTypeFindings(findings []typeFinding) int {
	count := 0
	for _, found := range findings {
		if !found.options {
			count++
		}
	}
	return count
}

// runtimesClause is how a printed type error names the runtimes that found it, " (Node, WebBrowser)", and nothing
// for the base program's.
func runtimesClause(runtimes []string) string {
	if len(runtimes) == 0 {
		return ""
	}
	return " (" + strings.Join(runtimes, ", ") + ")"
}
