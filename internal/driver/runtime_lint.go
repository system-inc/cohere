package driver

import (
	"cmp"
	"context"
	"fmt"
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

// runtimeLintRequest is what a run that lints hands each runtime's walk: the rules, every registered one that doesn't
// read other files, and whether the walk collects per-rule timings. A rule that reads other files judges a fact about
// the project (a file's importers, whether a module is reachable) from the program it is handed, which a runtime's
// program, holding only what its roots load, makes wrong, so the project's own program runs those rules, baseShare,
// over the files the runtimes lint (lintBaseShare).
type runtimeLintRequest struct {
	rules     []rule.Entry
	baseShare []rule.Entry
	timings   bool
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
	request := &runtimeLintRequest{timings: timings}
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			request.baseShare = append(request.baseShare, registered)
		} else {
			request.rules = append(request.rules, registered)
		}
	}
	return request
}

// baseLintFiles is the files of scope no runtime lints, linted by PathKey, which are the base program's to lint, scope
// itself when no runtime lints any; the files some runtime lints, as the base program holds them, which the base
// program walks with the rules a runtime's program can't judge (lintBaseShare); and those by file name, which a base
// walk over every file in scope names them by. By PathKey, since a runtime may spell a file as an import of it does,
// `value.ts` for Value.ts on a disk that folds case, and the base would lint it again under its own spelling.
func baseLintFiles(
	scope []*ast.SourceFile,
	linted map[tspath.PathKey]bool,
) (baseFiles []*ast.SourceFile, runtimeFiles []*ast.SourceFile, runtimesLint map[string]bool) {
	if len(linted) == 0 {
		return scope, nil, nil
	}
	baseFiles = make([]*ast.SourceFile, 0, len(scope))
	runtimesLint = map[string]bool{}
	for _, sourceFile := range scope {
		if linted[sourceFile.PathKey()] {
			runtimeFiles = append(runtimeFiles, sourceFile)
			runtimesLint[sourceFile.FileName().AsString()] = true
			continue
		}
		baseFiles = append(baseFiles, sourceFile)
	}
	return baseFiles, runtimeFiles, runtimesLint
}

// lintBaseShare walks files, which some runtime lints, in graph, the project's own program, with the rules that read
// other files (runtimeLintRequest), since a runtime's program holds only what its roots load and judges them wrongly.
// A file no such rule applies to is not walked, as Walk would skip it, and the runtimes judge its directives whole
// (Graph.DirectiveVerdictsElsewhere), so only files this walk dispatches count as walked by it. Nil when there is no
// such file or rule, and a nil result is nothing walked.
//
// reuse is the walk's own findings section (attachBaseShareFindingsCache), nil to walk every file: the base program's
// section holds one entry per file, and this walk's rule list differs from the fix phase's over the same files, so
// sharing it would have each replace the other's entry and neither ever replay. Timings are not collected, as a
// runtime's are not merged into the base's.
//
// Mutates: graph its findings cache is reuse and its timings are off for the walk, and set back after
func lintBaseShare(
	callerContext context.Context,
	graph *program.Graph,
	files []*ast.SourceFile,
	request *runtimeLintRequest,
	reuse *program.FindingsReuse,
) (*runtimeLint, error) {
	if len(request.baseShare) == 0 {
		return nil, nil
	}
	applies := graph.RulesApplyTo(request.baseShare)
	var dispatched []*ast.SourceFile
	for _, sourceFile := range files {
		if applies(sourceFile.FileName().AsString()) {
			dispatched = append(dispatched, sourceFile)
		}
	}
	if len(dispatched) == 0 {
		return nil, nil
	}
	walkStart := time.Now()
	baseReuse, timings := graph.FindingsReuse, graph.CollectTimings
	graph.FindingsReuse, graph.CollectTimings = reuse, false
	result, walkError := graph.Walk(callerContext, dispatched, request.baseShare)
	graph.FindingsReuse, graph.CollectTimings = baseReuse, timings
	if walkError != nil {
		return nil, fmt.Errorf("running the rules that read other files over the files runtimes lint: %w", walkError)
	}
	walked := &runtimeLint{
		name:    "",
		spoken:  "the project's own program, the rules that read other files",
		files:   map[string]bool{},
		result:  result,
		options: graph.Program.Options(),
		elapsed: time.Since(walkStart),
	}
	for _, sourceFile := range dispatched {
		walked.files[sourceFile.FileName().AsString()] = true
	}
	return walked, nil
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
	namesByKey    map[tspath.PathKey]string
	result        program.Result
	options       *core.CompilerOptions
	elapsed       time.Duration
	unreadImports []program.UnresolvedDynamicImport
	// typesRanOut is the files whose types the checkers that judged it gave up on (program.Graph.GaveUpIn), and
	// judgedInOrderFor what a judgment in order took (program.Graph.JudgedInOrderFor).
	typesRanOut      []string
	judgedInOrderFor time.Duration
}

// lintRuntime walks the files runtime loads at run time in runtimeGraph, its program, with lint's rules, configured as
// the base program, graph, is (configureLintFrom), and answering RuleOffSomewhere from the base's files. slot is the
// runtime's own, nil for none, whose findings section the walk replays and records on a recorded run. reach is what the
// runtime loads at run time (runtimeReaches), scope the run's files by PathKey, and configuration the run's, which
// says what governs each file and which ignores reach it. A runtime that loads no file to lint walks nothing, and its
// result is empty.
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
	reach program.RunTimeReach,
	scope map[tspath.PathKey]struct{},
	request *runtimeLintRequest,
	slot *programCaches,
) (runtimeLint, error) {
	walkStart := time.Now()
	walked := runtimeLint{
		name:       runtime.label(),
		spoken:     runtime.spoken(),
		files:      map[string]bool{},
		pathKeys:   map[tspath.PathKey]bool{},
		namesByKey: map[tspath.PathKey]string{},
		options:    runtimeGraph.Program.Options(),
	}
	var files []*ast.SourceFile
	for _, sourceFile := range runtimeLintable(runtimeGraph, reach, configuration, runtime) {
		if _, inScope := scope[sourceFile.PathKey()]; !inScope {
			continue
		}
		files = append(files, sourceFile)
		walked.files[sourceFile.FileName().AsString()] = true
		walked.pathKeys[sourceFile.PathKey()] = true
		walked.namesByKey[sourceFile.PathKey()] = sourceFile.FileName().AsString()
	}
	for _, unread := range reach.UnresolvedDynamicImports {
		if walked.files[unread.File] {
			walked.unreadImports = append(walked.unreadImports, unread)
		}
	}
	if len(files) > 0 && len(request.rules) > 0 {
		configureLintFrom(runtimeGraph, configuration, location.Root, invocation)
		runtimeGraph.RuleSettingsFrom, runtimeGraph.ReportsTypes = graph, graph.ReportsTypes
		runtimeGraph.WalkOnForeignCheckers = invocation.environmentValue(testForeignCheckersVariable) != ""
		// This walk leaves out the rules that read other files, so in a file the project's own program walks with them
		// (lintBaseShare) it judges a directive's names for the rules it ran and no more, and that walk judges the
		// rest. In a file that walk never dispatches, no rule of its applying, this walk judges every verdict.
		// Asked of the base program's spelling of the file, the one lintBaseShare asks by, since a runtime may spell
		// it as an import of it does and a glob in the settings matches one spelling.
		applies := graph.RulesApplyTo(request.baseShare)
		baseSpellings := map[tspath.PathKey]string{}
		for _, sourceFile := range graph.ProjectFiles() {
			baseSpellings[sourceFile.PathKey()] = sourceFile.FileName().AsString()
		}
		runtimeGraph.DirectiveVerdictsElsewhere = func(sourceFile *ast.SourceFile) bool {
			if baseSpelling, held := baseSpellings[sourceFile.PathKey()]; held {
				return applies(baseSpelling)
			}
			return applies(sourceFile.FileName().AsString())
		}
		runtimeGraph.CollectTimings = request.timings
		// After the settings and RuleSettingsFrom, which the findings key reads.
		attachRuntimeFindingsCache(invocation, runtimeGraph, location, runtime, slot)
		result, walkError := runtimeGraph.Walk(callerContext, files, request.rules)
		if walkError != nil {
			return runtimeLint{}, fmt.Errorf("running rules under the %s runtime: %w", runtime.label(), walkError)
		}
		walked.result = result
		walked.typesRanOut = runtimeGraph.Judge().GaveUpIn(callerContext)
		walked.judgedInOrderFor = runtimeGraph.JudgedInOrderFor()
	}
	walked.elapsed = time.Since(walkStart)
	return walked, nil
}

// configureLintFrom hands graph what lint reads from a graph, made from lintConfiguration as configureLint made the
// first graph's: the configuration, the options anchored at directory, each nested repository's options, the
// registry's names, guards and aliases, and the readiness the run measures. For the graph rebuilt after a fix rewrite,
// and for each runtime's program, which lint walks under the same settings as the base program.
//
// Mutates: graph it is handed the settings lint walks it under
func configureLintFrom(
	graph *program.Graph,
	lintConfiguration *settings.Configuration,
	directory string,
	invocation *cohereInvocation,
) {
	graph.LintConfiguration = lintConfiguration
	graph.RuleOptions = registry.OptionsAt(
		optionsBase(directoryNoter(invocation), lintConfiguration, directory),
	)
	graph.NestedRuleOptions = nestedRuleOptions(invocation, lintConfiguration, directory)
	graph.RegisteredRuleNames = directiveRuleNames()
	graph.RegisteredGuards = registry.Guards()
	graph.RuleAliases = registry.Aliases()
	graph.Readiness = requestedReadiness(invocation)
}

// mergedLint is the lint phase's result across every program: the base walk's result with every runtime's merged in,
// its findings one per identity, sorted as a walk sorts them; runtimes, each finding's runtimes in name order, none
// for the base program's; lints, each runtime's walk, for its own `--verbose` line; and baseShare, the base program's
// walk of the rules that read other files over the files the runtimes lint (lintBaseShare), nil when it walked none.
type mergedLint struct {
	result    program.Result
	runtimes  [][]string
	lints     []runtimeLint
	baseShare *runtimeLint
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
// lints (program.ResultForFiles), and baseShare, the base program's walk of the rules that read other files over the
// files runtimes lint, nil when it walked none. With no runtime walk, base is returned as it is, so a project that
// names no runtime prints what it always has.
//
// A finding two runtimes make is one, naming both, and is held from its fix if either held it; a rule that reads other
// files runs in the base alone, so no finding of the base's is also a runtime's, and the findings of baseShare name no
// runtime. An unused-disable finding on a file two runtimes linted stands only if both made it
// (unusedInSomeProgramOnly); the base's verdict on a blanket directive stands only if every runtime that linted the
// file found it unused too, since a blanket may be used by a rule the base didn't run there. A crash in a walk is the
// run's crash. A file's notes are those of the programs that linted it, each rule's from the first that ran it, and its
// readiness the record that reads least ready (worseAdamic). A file is replayed when every program that linted it
// replayed it, baseShare among them.
func mergeLint(base program.Result, baseShare *runtimeLint, lints []runtimeLint) mergedLint {
	merged := mergedLint{result: base, lints: lints, baseShare: baseShare}
	if len(lints) == 0 {
		merged.runtimes = make([][]string, len(base.Diagnostics))
		return merged
	}
	type found struct {
		diagnostic rule.Diagnostic
		runtimes   []string
		// fromBase is a finding of the project's own program, which lints a runtime's file for the rules that read
		// other files and for the directive verdicts a runtime's share leaves to it.
		fromBase bool
	}
	findings := make([]found, 0, len(base.Diagnostics))
	for _, diagnostic := range base.Diagnostics {
		findings = append(findings, found{diagnostic: diagnostic, fromBase: true})
	}
	if baseShare != nil {
		for _, diagnostic := range baseShare.result.Diagnostics {
			findings = append(findings, found{diagnostic: diagnostic, fromBase: true})
		}
	}
	byIdentity := map[lintFindingIdentity]int{}
	merged.result.Coverage.FilesCrashed = slices.Clone(base.Coverage.FilesCrashed)
	merged.result.Coverage.RulesCrashed = slices.Clone(base.Coverage.RulesCrashed)
	merged.result.Coverage.FingerprintsCrashed = slices.Clone(base.Coverage.FingerprintsCrashed)
	if baseShare != nil {
		merged.result.Coverage.FilesCrashed = append(merged.result.Coverage.FilesCrashed,
			baseShare.result.Coverage.FilesCrashed...)
		// Two walks of one program, so the second names again each rule the first ended when its types ran out.
		for _, crash := range baseShare.result.Coverage.RulesCrashed {
			if !slices.ContainsFunc(base.Coverage.RulesCrashed, func(named program.RuleCrash) bool {
				return named.RuleName == crash.RuleName && named.FileName == crash.FileName
			}) {
				merged.result.Coverage.RulesCrashed = append(merged.result.Coverage.RulesCrashed, crash)
			}
		}
		merged.result.Coverage.FingerprintsCrashed = append(merged.result.Coverage.FingerprintsCrashed,
			baseShare.result.Coverage.FingerprintsCrashed...)
		merged.result.DerivedRules = merged.result.DerivedRules.Plus(baseShare.result.DerivedRules)
	}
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
	// The files the base program walked for the rules that read other files come first, so a file's notes and
	// readiness start from theirs and the runtimes' add to them.
	if baseShare != nil {
		for fileName := range baseShare.files {
			if fileNotes, noted := baseShare.result.Notes[fileName]; noted {
				notes[fileName] = fileNotes
			}
			if record, measured := baseShare.result.Adamic[fileName]; measured {
				if adamic == nil {
					adamic = map[string]*program.AdamicRecord{}
				}
				adamic[fileName] = record
			}
		}
	}
	// replayedBy and walkedBy count programs for a file's replay, the project's own among them, where lintedBy counts
	// the runtimes alone, which is what a verdict on a runtime's rules waits for.
	replayedBy := map[string]int{}
	walkedBy := map[string]int{}
	lintedBy := map[string]int{}
	if baseShare != nil {
		for fileName := range baseShare.files {
			walkedBy[fileName]++
			if baseShare.result.ReplayedFiles[fileName] {
				replayedBy[fileName]++
			}
		}
	}
	for _, walked := range lints {
		for _, diagnostic := range walked.result.Diagnostics {
			identity := lintFindingIdentityOf(diagnostic)
			if index, seen := byIdentity[identity]; seen {
				if !slices.Contains(findings[index].runtimes, walked.name) {
					findings[index].runtimes = append(findings[index].runtimes, walked.name)
				}
				// One program found the code parted from its comment, or that the fix would part them, and what it says
				// is what keeps the code.
				if findings[index].diagnostic.Parted == "" && diagnostic.Parted != "" ||
					heldByWalk(findings[index].diagnostic) == (fixHeld{}) && heldByWalk(diagnostic) != (fixHeld{}) {
					findings[index].diagnostic = diagnostic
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
		merged.result.Coverage.FingerprintsCrashed = append(merged.result.Coverage.FingerprintsCrashed,
			walked.result.Coverage.FingerprintsCrashed...)
		merged.result.DerivedRules = merged.result.DerivedRules.Plus(walked.result.DerivedRules)
		for fileName := range walked.files {
			lintedBy[fileName]++
			walkedBy[fileName]++
			if walked.result.ReplayedFiles[fileName] {
				replayedBy[fileName]++
			}
			if fileNotes, noted := walked.result.Notes[fileName]; noted {
				notes[fileName] = withRulesOf(notes[fileName], fileNotes)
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
	for fileName, count := range walkedBy {
		if replayedBy[fileName] == count {
			replayed[fileName] = true
		}
	}
	findings = slices.DeleteFunc(findings, func(finding found) bool {
		if finding.fromBase {
			return unusedBlanketSomeRuntimeUsed(finding.diagnostic, lints)
		}
		return unusedInSomeProgramOnly(finding.diagnostic, finding.runtimes, lintedBy)
	})
	// The coverage block's dead suppressions follow the findings: each is named once, and the count is theirs.
	merged.result.Coverage.DeadSuppressions = deadSuppressionsAcross(base.Coverage.DeadSuppressions, baseShare, lints,
		lintedBy)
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

// unusedBlanketSomeRuntimeUsed reports whether diagnostic, a finding of the project's own program, is an unused
// directive that names no rule, which some runtime that linted its file did not find unused: the base ran only some
// of the rules there, so a rule only a runtime ran may be the one the directive silences. Every other finding stands.
func unusedBlanketSomeRuntimeUsed(diagnostic rule.Diagnostic, lints []runtimeLint) bool {
	if diagnostic.RuleName != settings.UnusedDisable || diagnostic.SourceFile == nil ||
		diagnostic.Message.Description != program.UnusedBlanketDisableDescription {
		return false
	}
	pathKey := diagnostic.SourceFile.PathKey()
	// The zero-based line the directive's comment starts on, which is how a walk's dead sites name it.
	line := strings.Count(diagnostic.SourceFile.Text()[:diagnostic.Range.Pos()], "\n")
	for _, walked := range lints {
		// By PathKey, since a runtime may spell the file as an import of it does. A runtime lists a blanket dead only
		// where every rule it ran on the file completed, so one whose rule crashed there leaves it live.
		fileName, linted := walked.namesByKey[pathKey]
		if !linted {
			continue
		}
		if !slices.ContainsFunc(walked.result.Coverage.DeadSuppressions, func(dead program.DeadSuppression) bool {
			return dead.File == fileName && dead.Line == line && len(dead.Rules) == 0
		}) {
			return true
		}
	}
	return false
}

// withRulesOf is into with each rule's notes in more that into holds none for, so a file's notes from two programs
// that ran different rules are both kept, and from two that ran one rule, the first's.
func withRulesOf(into program.RuleNotes, more program.RuleNotes) program.RuleNotes {
	merged := make(program.RuleNotes, len(into)+len(more))
	for ruleName, counts := range more {
		merged[ruleName] = counts
	}
	for ruleName, counts := range into {
		merged[ruleName] = counts
	}
	return merged
}

// deadSuppressionsAcross is the directives that kept nothing in every program that could judge them: the base walk's
// in the files it lints, and in a runtime's file each directive by file, line and the rules it names that every
// program that linted the file and ran some rule it names found dead. Those programs are the runtimes that linted the
// file and baseShare, the base program's walk of the rules that read other files, nil when it walked none; a program
// that ran none of the rules the directive names lists it among its unrun suppressions and is not asked, and one whose
// rules used it lists it nowhere, so the directive is not dead. The base walk's sites in a runtime's files are dropped,
// since the base doesn't lint them: the fix walk lint reuses walked every file, so it names them. The count of
// directives naming only unrun rules stays the base walk's, which has no file to divide it by.
func deadSuppressionsAcross(
	base []program.DeadSuppression,
	baseShare *runtimeLint,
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
	var programs []*runtimeLint
	if baseShare != nil {
		programs = append(programs, baseShare)
	}
	for index := range lints {
		programs = append(programs, &lints[index])
	}
	foundBy, unrunBy := map[string]int{}, map[string]int{}
	var order []program.DeadSuppression
	for _, walked := range programs {
		for _, dead := range walked.result.Coverage.DeadSuppressions {
			if !walked.files[dead.File] {
				continue
			}
			if foundBy[key(dead)] == 0 {
				order = append(order, dead)
			}
			foundBy[key(dead)]++
		}
		for _, unrun := range walked.result.Coverage.UnrunSuppressions {
			if walked.files[unrun.File] {
				unrunBy[key(unrun)]++
			}
		}
	}
	for _, dead := range order {
		linting := lintedBy[dead.File]
		if baseShare != nil && baseShare.files[dead.File] {
			linting++
		}
		if foundBy[key(dead)] == linting-unrunBy[key(dead)] {
			across = append(across, dead)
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
func printRuntimeLintLines(invocation *cohereInvocation, lints []runtimeLint, baseShare *runtimeLint) {
	walks := lints
	if baseShare != nil {
		walks = append(slices.Clone(lints), *baseShare)
	}
	for _, walked := range walks {
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"lint under %s: %d findings, %d rules over %d files, %d nodes visited, in %s%s\n",
			walked.spoken, len(walked.result.Diagnostics), walked.result.Coverage.RulesRun,
			walked.result.Coverage.FilesWalked, walked.result.Coverage.NodesVisited, round(walked.elapsed),
			replayedFromCache(walked.result),
		)
	}
}
