package driver

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A runtime lints the files it loads at run time (#zbed9xx): the project files its program reaches from its roots
// along the imports that load a module (Graph.RunTimeReach) that its own settings govern, inside the run's scope, and
// that no ignore keeps from lint. The base program lints every other file in scope, so a file every runtime reaches by
// a type alone, a types file, is still linted, by the base, and every file is linted by at least one program. The
// base and the runtimes lint files apart, and two runtimes may lint one file, so a finding two programs make is one
// finding naming the runtimes that made it.

// runtimeLintRequest is what a run that lints hands each runtime's walk: the rules, every registered one as the base
// walk is handed, and whether the walk collects per-rule timings.
type runtimeLintRequest struct {
	rules   []rule.Entry
	timings bool
}

// runtimeFixHold is what the fix phase holds for the runtimes (applyProposedFixes), each set by the base program's
// cleaned file names: linted, the files the runtimes will lint, where an unused-disable repair is the runtimes' to
// judge; and held, the files their programs will type-check, linted among them, where a repair from a rule that reads
// the program may break that runtime's type check, since the project's program alone judged it.
type runtimeFixHold struct {
	linted map[string]bool
	held   map[string]bool
}

// runtimeFixHoldBeforeFix is what the fix phase holds for the runtimes, read before it (#zbed9xx): for each runtime,
// the files its program will hold, from its roots along every import, and the files it will lint, its run-time reach
// among the files its settings govern and no ignore keeps from lint, as lintRuntime reads it. The runtimes are built
// after the fix phase, from the bytes it leaves, so both are read before it, from the same bytes:
//
//   - from graph, the base program, when the runtime resolves every import as the base does
//     (program.SameModuleResolution), since both reaches are then the same, and that costs nothing;
//   - otherwise from the runtime's own program, built here for them alone, on one checker, and dropped: a runtime
//     whose `paths`, conditions or resolution are its own reaches files the base's reach can't say.
//
// Empty for a run that neither type-checks nor lints, and when no runtime roots a file. A fix that changes a file's
// imports can leave a file in it that no runtime lints or holds after the fix, whose repairs then wait a run.
func runtimeFixHoldBeforeFix(
	invocation *cohereInvocation,
	location projectLocation,
	graph *program.Graph,
	configuration *settings.Configuration,
	runtimesRun bool,
) (runtimeFixHold, error) {
	if !runtimesRun || graph == nil || configuration == nil {
		return runtimeFixHold{}, nil
	}
	linted := map[tspath.PathKey]bool{}
	held := map[tspath.PathKey]bool{}
	for _, runtime := range projectRuntimesOf(configuration, location.Root) {
		roots := runtimeRoots(graph, configuration, runtime)
		if len(roots) == 0 {
			continue
		}
		reachGraph := graph
		runtimeConfiguration, readError := program.ReadProjectConfiguration(runtime.runtime.Configuration)
		if readError != nil {
			return runtimeFixHold{}, fmt.Errorf("reading the %s runtime's tsconfig: %w", runtime.label(), readError)
		}
		if !program.SameModuleResolution(graph.Program.Options(), runtimeConfiguration.CompilerOptions) {
			built, buildError := program.Build(program.Options{
				ConfigurationFileName: runtime.runtime.Configuration,
				FallbackModules:       cohereFallbackModules(),
				CurrentDirectory:      location.Root,
				SingleThreaded:        true,
				Roots:                 roots,
				ProjectFileNames:      projectFileNamesOf(graph),
				ContentPack:           openContentPack(invocation, location.Root),
			})
			if buildError != nil {
				return runtimeFixHold{}, fmt.Errorf("building the %s runtime's type graph: %w", runtime.label(),
					buildError)
			}
			reachGraph = built
			for _, sourceFile := range built.ProjectFiles() {
				held[sourceFile.PathKey()] = true
			}
		} else {
			reached, reachError := graph.ImportReach(roots)
			if reachError != nil {
				return runtimeFixHold{}, fmt.Errorf("reading what the %s runtime holds: %w", runtime.label(),
					reachError)
			}
			for _, sourceFile := range graph.ProjectFiles() {
				if reached[sourceFile.FileName().AsString()] {
					held[sourceFile.PathKey()] = true
				}
			}
		}
		reach, reachError := reachGraph.RunTimeReach(roots)
		if reachError != nil {
			return runtimeFixHold{}, fmt.Errorf("reading what the %s runtime loads: %w", runtime.label(), reachError)
		}
		for _, sourceFile := range runtimeLintable(reachGraph, reach, configuration, runtime) {
			linted[sourceFile.PathKey()] = true
			held[sourceFile.PathKey()] = true
		}
	}
	hold := runtimeFixHold{linted: map[string]bool{}, held: map[string]bool{}}
	for _, sourceFile := range graph.ProjectFiles() {
		fileName := filepath.Clean(sourceFile.FileName().AsString())
		hold.linted[fileName] = linted[sourceFile.PathKey()]
		hold.held[fileName] = held[sourceFile.PathKey()]
	}
	return hold, nil
}

// runtimeLintable is every project file of runtimeGraph a runtime lints, whatever the run's scope: one reach holds,
// that the runtime's own settings govern, since a file another repository's settings govern is that repository's
// runtimes' to lint or the base's, and that no ignore keeps from lint, since the base walk counts every ignored file.
func runtimeLintable(
	runtimeGraph *program.Graph,
	reach program.RunTimeReach,
	configuration *settings.Configuration,
	runtime projectRuntime,
) []*ast.SourceFile {
	var files []*ast.SourceFile
	for _, sourceFile := range runtimeGraph.ProjectFiles() {
		fileName := sourceFile.FileName().AsString()
		if !reach.Files[fileName] {
			continue
		}
		governingDirectory := ""
		if governing := configuration.GoverningRepository(fileName); governing != nil {
			governingDirectory = governing.Directory
		}
		if governingDirectory != runtime.repositoryDirectory || configuration.Resolve(fileName).Ignored {
			continue
		}
		files = append(files, sourceFile)
	}
	return files
}

// projectFileNamesOf is graph's project files by file name, the set a runtime's program is told is the project's.
func projectFileNamesOf(graph *program.Graph) []string {
	names := make([]string, 0, len(graph.ProjectFiles()))
	for _, sourceFile := range graph.ProjectFiles() {
		names = append(names, sourceFile.FileName().AsString())
	}
	return names
}

// runtimeLintRequestOf is the request a run hands each runtime's walk, nil for a run that doesn't lint, which walks
// no runtime.
func runtimeLintRequestOf(runLint bool, timings bool) *runtimeLintRequest {
	if !runLint {
		return nil
	}
	return &runtimeLintRequest{rules: registry.All(), timings: timings}
}

// baseLintFiles is the files of scope no runtime lints, linted by PathKey, which are the base program's to lint, scope
// itself when no runtime lints any, and the others by the base program's file names, which a base walk over every
// file in scope names them by. By PathKey, since a runtime may spell a file as an import of it does, `value.ts` for
// Value.ts on a disk that folds case, and the base would lint it again under its own spelling.
func baseLintFiles(
	scope []*ast.SourceFile,
	linted map[tspath.PathKey]bool,
) ([]*ast.SourceFile, map[string]bool) {
	if len(linted) == 0 {
		return scope, nil
	}
	files := make([]*ast.SourceFile, 0, len(scope))
	runtimesLint := map[string]bool{}
	for _, sourceFile := range scope {
		if linted[sourceFile.PathKey()] {
			runtimesLint[sourceFile.FileName().AsString()] = true
			continue
		}
		files = append(files, sourceFile)
	}
	return files, runtimesLint
}

// runtimeLint is one runtime's lint walk: its label (projectRuntime.label), which its findings name, and how its
// `--verbose` line names it (projectRuntime.spoken); the files it linted, by file name and by PathKey; the walk's
// result; its program's compiler options, which its files' readiness is measured under; what the walk took; and the
// dynamic imports in the files it linted whose module its program could not resolve.
type runtimeLint struct {
	name          string
	spoken        string
	files         map[string]bool
	pathKeys      map[tspath.PathKey]bool
	result        program.Result
	options       *core.CompilerOptions
	elapsed       time.Duration
	unreadImports []program.UnresolvedDynamicImport
}

// lintRuntime walks the files runtime loads at run time in runtimeGraph, its program, with lint's rules, configured as
// the base program, graph, is (configureLintFrom), and answering RuleOffSomewhere from the base's files. slot is the
// runtime's own, nil for none, whose findings section the walk replays and records on a recorded run. roots are the
// runtime's roots, scope the run's files by PathKey, and configuration the run's, which says what governs each file
// and which ignores reach it. A runtime that loads no file to lint walks nothing, and its result is empty.
//
// Mutates: runtimeGraph it is configured for lint here, and walked
func lintRuntime(
	callerContext context.Context,
	invocation *cohereInvocation,
	location projectLocation,
	graph *program.Graph,
	runtimeGraph *program.Graph,
	configuration *settings.Configuration,
	runtime projectRuntime,
	roots []string,
	scope map[tspath.PathKey]struct{},
	request *runtimeLintRequest,
	slot *programCaches,
) (runtimeLint, error) {
	walkStart := time.Now()
	reach, reachError := runtimeGraph.RunTimeReach(roots)
	if reachError != nil {
		return runtimeLint{}, fmt.Errorf("reading what the %s runtime loads: %w", runtime.label(), reachError)
	}
	walked := runtimeLint{
		name:     runtime.label(),
		spoken:   runtime.spoken(),
		files:    map[string]bool{},
		pathKeys: map[tspath.PathKey]bool{},
		options:  runtimeGraph.Program.Options(),
	}
	var files []*ast.SourceFile
	for _, sourceFile := range runtimeLintable(runtimeGraph, reach, configuration, runtime) {
		if _, inScope := scope[sourceFile.PathKey()]; !inScope {
			continue
		}
		files = append(files, sourceFile)
		walked.files[sourceFile.FileName().AsString()] = true
		walked.pathKeys[sourceFile.PathKey()] = true
	}
	for _, unread := range reach.UnresolvedDynamicImports {
		if walked.files[unread.File] {
			walked.unreadImports = append(walked.unreadImports, unread)
		}
	}
	if len(files) > 0 {
		configureLintFrom(runtimeGraph, configuration, location.Root, invocation)
		runtimeGraph.RuleSettingsFrom = graph
		runtimeGraph.CollectTimings = request.timings
		// After the settings and RuleSettingsFrom, which the findings key reads.
		attachRuntimeFindingsCache(invocation, runtimeGraph, location, runtime, slot)
		result, walkError := runtimeGraph.Walk(callerContext, files, request.rules)
		if walkError != nil {
			return runtimeLint{}, fmt.Errorf("running rules under the %s runtime: %w", runtime.label(), walkError)
		}
		walked.result = result
	}
	walked.elapsed = time.Since(walkStart)
	return walked, nil
}

// configureLintFrom hands graph what lint reads from a graph, made from lintConfiguration as configureLint made the
// first graph's: the configuration, the options anchored at directory, each nested repository's options, the
// registry's names and aliases, and the readiness the run measures. For the graph rebuilt after a fix rewrite, and
// for each runtime's program, which lint walks under the same settings as the base program.
//
// Mutates: graph it is handed the settings lint walks it under
func configureLintFrom(
	graph *program.Graph,
	lintConfiguration *settings.Configuration,
	directory string,
	invocation *cohereInvocation,
) {
	graph.LintConfiguration = lintConfiguration
	graph.RuleOptions = registry.OptionsAt(optionsBase(lintConfiguration, directory))
	graph.NestedRuleOptions = nestedRuleOptions(lintConfiguration, directory)
	graph.RegisteredRuleNames = directiveRuleNames()
	graph.RuleAliases = registry.Aliases()
	graph.Readiness = requestedReadiness(invocation)
}

// mergedLint is the lint phase's result across every program: the base walk's result with every runtime's merged in,
// its findings one per identity, sorted as a walk sorts them; runtimes, each finding's runtimes in name order, none
// for the base program's; and lints, each runtime's walk, for its own `--verbose` line.
type mergedLint struct {
	result   program.Result
	runtimes [][]string
	lints    []runtimeLint
}

// lintFindingIdentity is what makes two programs' findings one: the file, the range, the rule and the message.
type lintFindingIdentity struct {
	path        tspath.PathKey
	file        bool
	position    int
	end         int
	rule        string
	messageId   string
	description string
}

// lintFindingIdentityOf is diagnostic's identity.
func lintFindingIdentityOf(diagnostic rule.Diagnostic) lintFindingIdentity {
	identity := lintFindingIdentity{
		position:    diagnostic.Range.Pos(),
		end:         diagnostic.Range.End(),
		rule:        diagnostic.RuleName,
		messageId:   diagnostic.Message.Id,
		description: diagnostic.Message.Description,
	}
	if diagnostic.SourceFile != nil {
		identity.path, identity.file = diagnostic.SourceFile.PathKey(), true
	}
	return identity
}

// mergeLint merges every runtime's lint walk into base, the base program's, which describes the files no runtime
// lints (program.ResultForFiles). With no runtime walk, base is returned as it is, so a project that names no
// runtime prints what it always has.
//
// A finding two runtimes make is one, naming both; the base lints none of a runtime's files, so no base finding is also
// a runtime's. An unused-disable finding on a file two runtimes linted stands only if both made it
// (unusedInSomeProgramOnly). A crash in a runtime's walk is the run's crash. A file's notes and readiness are those of
// the program that linted it, and of a file two runtimes linted, the first's notes, and the record that reads least
// ready (worseAdamic). A file is replayed when every program that linted it replayed it.
func mergeLint(base program.Result, lints []runtimeLint) mergedLint {
	merged := mergedLint{result: base, lints: lints}
	if len(lints) == 0 {
		merged.runtimes = make([][]string, len(base.Diagnostics))
		return merged
	}
	type found struct {
		diagnostic rule.Diagnostic
		runtimes   []string
	}
	findings := make([]found, 0, len(base.Diagnostics))
	for _, diagnostic := range base.Diagnostics {
		findings = append(findings, found{diagnostic: diagnostic})
	}
	byIdentity := map[lintFindingIdentity]int{}
	merged.result.Coverage.FilesCrashed = slices.Clone(base.Coverage.FilesCrashed)
	merged.result.Coverage.RulesCrashed = slices.Clone(base.Coverage.RulesCrashed)
	// Copies, filled below, so the base walk's own maps are never written. Adamic stays nil when no walk measured
	// readiness, which readinessOf reads as nothing measured.
	notes := cloneByFile(base.Notes)
	if notes == nil {
		notes = map[string]program.RuleNotes{}
	}
	adamic := cloneByFile(base.Adamic)
	replayed := cloneByFile(base.ReplayedFiles)
	if replayed == nil {
		replayed = map[string]bool{}
	}
	replayedBy := map[string]int{}
	lintedBy := map[string]int{}
	for _, walked := range lints {
		for _, diagnostic := range walked.result.Diagnostics {
			identity := lintFindingIdentityOf(diagnostic)
			if index, seen := byIdentity[identity]; seen {
				if !slices.Contains(findings[index].runtimes, walked.name) {
					findings[index].runtimes = append(findings[index].runtimes, walked.name)
				}
				continue
			}
			byIdentity[identity] = len(findings)
			findings = append(findings, found{diagnostic: diagnostic, runtimes: []string{walked.name}})
		}
		merged.result.Coverage.FilesCrashed = append(merged.result.Coverage.FilesCrashed,
			walked.result.Coverage.FilesCrashed...)
		merged.result.Coverage.RulesCrashed = append(merged.result.Coverage.RulesCrashed,
			walked.result.Coverage.RulesCrashed...)
		for fileName := range walked.files {
			lintedBy[fileName]++
			if walked.result.ReplayedFiles[fileName] {
				replayedBy[fileName]++
			}
			if fileNotes, noted := walked.result.Notes[fileName]; noted {
				if _, kept := notes[fileName]; !kept {
					notes[fileName] = fileNotes
				}
			}
			if record, measured := walked.result.Adamic[fileName]; measured {
				if adamic == nil {
					adamic = map[string]*program.AdamicRecord{}
				}
				if previous, known := adamic[fileName]; known {
					record = worseAdamic(previous, record)
				}
				adamic[fileName] = record
			}
		}
	}
	for fileName, count := range lintedBy {
		if replayedBy[fileName] == count {
			replayed[fileName] = true
		}
	}
	findings = slices.DeleteFunc(findings, func(finding found) bool {
		return unusedInSomeProgramOnly(finding.diagnostic, finding.runtimes, lintedBy)
	})
	// The coverage block's dead suppressions follow the findings: each is named once, and the count is theirs.
	merged.result.Coverage.DeadSuppressions = deadSuppressionsAcross(base.Coverage.DeadSuppressions, lints, lintedBy)
	merged.result.Coverage.UnusedSuppressions = base.Coverage.UnusedSuppressionsForUnrunRules +
		len(merged.result.Coverage.DeadSuppressions)
	merged.result.Notes, merged.result.Adamic, merged.result.ReplayedFiles = notes, adamic, replayed
	merged.result.FilesReplayed = len(replayed)
	fileName := func(diagnostic rule.Diagnostic) string {
		if diagnostic.SourceFile == nil {
			return ""
		}
		return diagnostic.SourceFile.FileName().AsString()
	}
	// The order a walk sorts its findings in (program.sortDiagnostics), so the base's own keep their order.
	slices.SortStableFunc(findings, func(first, second found) int {
		return cmp.Or(
			cmp.Compare(fileName(first.diagnostic), fileName(second.diagnostic)),
			cmp.Compare(first.diagnostic.Range.Pos(), second.diagnostic.Range.Pos()),
			cmp.Compare(first.diagnostic.Range.End(), second.diagnostic.Range.End()),
			cmp.Compare(first.diagnostic.RuleName, second.diagnostic.RuleName),
			cmp.Compare(first.diagnostic.Message.Id, second.diagnostic.Message.Id),
			cmp.Compare(first.diagnostic.Message.Description, second.diagnostic.Message.Description),
		)
	})
	merged.result.Diagnostics = make([]rule.Diagnostic, len(findings))
	merged.runtimes = make([][]string, len(findings))
	for index, finding := range findings {
		merged.result.Diagnostics[index] = finding.diagnostic
		// Found in the walks' order, the run's own runtimes before each nested repository's, which is no label
		// order.
		slices.Sort(finding.runtimes)
		merged.runtimes[index] = finding.runtimes
	}
	return merged
}

// unusedInSomeProgramOnly reports whether diagnostic, found by the runtimes named, is an unused suppression some other
// program that linted its file used: a directive is dead only if it is dead in every program that linted the file,
// lintedBy counting them by file name, since a runtime's globals can make the finding it suppresses where another
// runtime's don't. Every other finding stands as found.
func unusedInSomeProgramOnly(diagnostic rule.Diagnostic, runtimes []string, lintedBy map[string]int) bool {
	if diagnostic.RuleName != settings.UnusedDisable || diagnostic.SourceFile == nil {
		return false
	}
	return len(runtimes) < lintedBy[diagnostic.SourceFile.FileName().AsString()]
}

// deadSuppressionsAcross is the directives that kept nothing in every program that linted their file: the base walk's
// in the files it lints, and a runtime's where every runtime that linted the file found the directive dead, by file,
// line and the rules it names. The base walk's sites in a runtime's files are dropped, since the base doesn't lint
// them: the fix walk lint reuses walked every file, so it names them. The count of directives naming only unrun rules
// stays the base walk's, which has no file to divide it by.
func deadSuppressionsAcross(
	base []program.DeadSuppression,
	lints []runtimeLint,
	lintedBy map[string]int,
) []program.DeadSuppression {
	key := func(dead program.DeadSuppression) string {
		return fmt.Sprintf("%s\x00%d\x00%s", dead.File, dead.Line, strings.Join(dead.Rules, "\x00"))
	}
	var across []program.DeadSuppression
	for _, dead := range base {
		if lintedBy[dead.File] == 0 {
			across = append(across, dead)
		}
	}
	foundBy := map[string]int{}
	for _, walked := range lints {
		for _, dead := range walked.result.Coverage.DeadSuppressions {
			if !walked.files[dead.File] {
				continue
			}
			foundBy[key(dead)]++
			if foundBy[key(dead)] == lintedBy[dead.File] {
				across = append(across, dead)
			}
		}
	}
	return across
}

// worseAdamic is the record of two programs' measures of one file that reads least ready: one unmeasured, or else the
// one with more findings. A file is ready only if it is in every program that linted it.
func worseAdamic(first *program.AdamicRecord, second *program.AdamicRecord) *program.AdamicRecord {
	switch {
	case !first.Measured():
		return first
	case !second.Measured():
		return second
	case second.Findings() > first.Findings():
		return second
	}
	return first
}

// cloneByFile is a copy of byFile, nil for nil.
func cloneByFile[Value any](byFile map[string]Value) map[string]Value {
	if byFile == nil {
		return nil
	}
	cloned := make(map[string]Value, len(byFile))
	for fileName, value := range byFile {
		cloned[fileName] = value
	}
	return cloned
}

// noteRuntimeUnreadImports names each dynamic import a runtime's program could not resolve in a file it linted, one
// note each under `--verbose`, and keeps every one among the summary's gaps, which `--json` names and the footer
// counts.
//
// Mutates: invocation each unread import is among the summary's gaps
func noteRuntimeUnreadImports(invocation *cohereInvocation, lints []runtimeLint) {
	for _, walked := range lints {
		for _, unread := range walked.unreadImports {
			fmt.Fprintf(accountOutput(invocation, invocation.streams.errors),
				"note: %s:%d:%d imports %s, which the runtime %s can't resolve, so what it loads was not read\n",
				unread.File, unread.Line, unread.Column, unread.Specifier, walked.spoken)
			invocation.summary.Gaps.RuntimeUnreadImports = append(invocation.summary.Gaps.RuntimeUnreadImports,
				runtimeUnreadImport{
					Runtime:   walked.name,
					Path:      unread.File,
					Line:      unread.Line,
					Column:    unread.Column,
					Specifier: unread.Specifier,
				})
		}
	}
	showWarning(invocation)
}

// printRuntimeLintLines prints each runtime's `--verbose` line after the lint phase's own: its findings before the
// merge, the rules it ran over the files it walked, its nodes, and what its walk took.
func printRuntimeLintLines(invocation *cohereInvocation, lints []runtimeLint) {
	for _, walked := range lints {
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"lint under %s: %d findings, %d rules over %d files, %d nodes visited, in %s%s\n",
			walked.spoken, len(walked.result.Diagnostics), walked.result.Coverage.RulesRun,
			walked.result.Coverage.FilesWalked, walked.result.Coverage.NodesVisited, round(walked.elapsed),
			replayedFromCache(walked.result),
		)
	}
}
