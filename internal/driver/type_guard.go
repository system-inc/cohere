package driver

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// typeGuardRounds is how many times the fixed program is checked before the guard gives up on finding which fixes
// leave an error and holds them all: for the fixes as made, without the files that hold the new errors, without the
// nearest files those import, and without every file they reach.
const typeGuardRounds = 4

// typeGuard keeps a fix that would leave a type error off the disk (#a29cv84). One `cohere --fix` on a project that
// compiled left 66 type errors in it, each from a rewrite that parsed (#16k66k4), so parsing is not enough to write.
//
// The files a rule fixed are worked out in memory, and the program over them is type-checked before any is written. An
// error is new when the program over the text the walk read has fewer of its code and message in its file, so a
// project that starts with errors is judged only on new ones, and a fix that moves a line makes none.
//
// A file with a new error loses its rules' fixes. One in a file nobody fixed, as a changed export's importer, costs the
// nearest fixed files it imports theirs. A file that keeps its errors without its own fixes was innocent of them and
// gets the fixes back. An error that outlasts those costs every fixed file its own file reaches theirs, so a cause
// several imports away doesn't cost a large project all of its fixes. What is left after typeGuardRounds does, as an
// error no import explains does at once, such as one from a global a fixed file declares. A held file is still
// formatted, and each finding whose repair was held says so (fixHeld). `--no-fix` asks the same, so it names no change
// that `--fix` won't make.
//
// The first check is of the fixed program, and with no error in it nothing can be new, so the check of the program
// before the fixes is made only when there is one. A run that type-checks has that check from its walk, which made it
// before any rule asked the checkers anything (program.FusedCheck). Any other builds the program again, since a rule's
// question can write an error into a checker (#hd4yar8), and one taken for old would hide a new one.
//
// It sees what this program's check sees and no more: not an error that belongs to no file, not a file no tsconfig
// holds or one only another project's program holds, and not a fix that changes what code does. An editor's save
// through --stdin-filepath is not checked.
type typeGuard struct {
	invocation    *cohereInvocation
	callerContext context.Context
	// root is what a file is named from in a reason.
	root string
	// graph is the program the walk ran over.
	graph *program.Graph
	// build is the project's program with overlay's texts in place of the disk's.
	build func(overlay map[string]string) (*program.Graph, time.Duration, error)
	// attachCaches gives the run its types section when it has none yet, for a run that asked for no type check.
	attachCaches func()

	// before is each file's errors in the program before the fixes, by signature, nil until it is asked for.
	before map[tspath.PathKey]map[string]int
	// checked is the last program checked, when no new error was found in it.
	checked *guardedProgram
	// kept is whether checked is what the disk holds, so later phases read it rather than build their own.
	kept bool
	// unnamed is the held files with rules no finding of the walk names, for reportHeld.
	unnamed         []unnamedHold
	scratchResult   *program.Result
	scratchPrograms *programOffer
}

// guardedProgram is a program over fixes and its finished type check, with what the check left for the next run.
type guardedProgram struct {
	graph          *program.Graph
	check          *typeCheck
	trial          *program.TypeDiagnosticsReuse
	computedShapes int
	building       time.Duration
}

// guardedFile is a file whose rules' fixes the guard judges: its place in the results, and its result with them and
// without.
type guardedFile struct {
	index int
	fixed edit.FileResult
	plain edit.FileResult
	held  bool
	hold  typeHold
	// broken is the new errors it had with its fixes in, in order, when it was held for them.
	broken []string
}

// brokenFile is a file of a checked program with errors the program before the fixes had not.
type brokenFile struct {
	sourceFile *ast.SourceFile
	errors     []string
}

// newTypeGuard is the guard of a run's fixes over graph, or nil when there is no program to check. build is the
// project's program with some files' texts given in place of the disk's.
func newTypeGuard(
	invocation *cohereInvocation,
	callerContext context.Context,
	location projectLocation,
	graph *program.Graph,
	build func(overlay map[string]string) (*program.Graph, time.Duration, error),
) *typeGuard {
	if graph == nil {
		return nil
	}
	return &typeGuard{
		invocation:    invocation,
		callerContext: callerContext,
		root:          location.Root,
		graph:         graph,
		build:         build,
		attachCaches: func() {
			if invocation.baseCaches() == nil {
				attachTypesCache(invocation, graph, location)
			}
		},
	}
}

// guards is whether the guard has to judge result before it is written: a rule's fix is in it. The removal of a dead
// directive takes out a comment, which changes no type.
func (guard *typeGuard) guards(result edit.FileResult) bool {
	return guard != nil && result.Changed && slices.ContainsFunc(result.Applied, func(applied edit.Proposal) bool {
		return applied.RuleName != settings.UnusedDisable
	})
}

// judge checks the program over results' fixes, and puts the result without its fixes in place of each whose fixes are
// held, returning why by file name. aliases is the other names of a file in results, which hold the same text. write is
// whether the results that aren't guarded are on disk already.
//
// Mutates: results a held file's result is the one without its rules' fixes
func (guard *typeGuard) judge(
	results []edit.FileResult,
	aliases map[string]string,
	withoutFixes func(edit.FileResult) (edit.FileResult, error),
	write bool,
) (map[string]typeHold, error) {
	names := map[string]tspath.PathKey{}
	for _, sourceFile := range guard.graph.ProjectFiles() {
		names[filepath.Clean(sourceFile.FileName().AsString())] = sourceFile.PathKey()
	}
	files := map[tspath.PathKey]*guardedFile{}
	for index, result := range results {
		if !guard.guards(result) {
			continue
		}
		if pathKey, isOurs := names[result.FileName]; isOurs {
			files[pathKey] = &guardedFile{index: index, fixed: result}
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	started := time.Now()
	guard.attachCaches()
	if os.Getenv("SCRATCH_LET_GO") != "" {
		scratchLive("before letting go")
		watched := weak.Make(guard.graph.Program)
		owner, release := guard.graph.Program.GetTypeCheckerForFile(guard.callerContext, guard.graph.ProjectFiles()[0])
		release()
		watchedChecker := weak.Make(owner)
		owner = nil
		alive := func(moment string) {
			runtime.GC()
			runtime.GC()
			fmt.Fprintf(os.Stderr, "CLOCK program alive %t checker alive %t %s\n", watched.Value() != nil,
				watchedChecker.Value() != nil, moment)
		}
		guard.graph.Program = nil
		if early := guard.invocation.scratchEarly; early != nil {
			early.programs.program.Store(nil)
			early.programs.graph.Store(nil)
		}
		alive("after graph.Program and early")
		for _, forget := range rule.ScratchForgets {
			forget()
		}
		alive("after the rules caches")
		guard.graph.FusedCheck = nil
		alive("after FusedCheck")
		if guard.scratchResult != nil {
			for index := range guard.scratchResult.Diagnostics {
				guard.scratchResult.Diagnostics[index].Suggestions = nil
			}
			alive("after suggestions")
			guard.scratchResult.Notes = nil
			alive("after notes")
			guard.scratchResult.Diagnostics = nil
			alive("after diagnostics")
			*guard.scratchResult = program.Result{}
			alive("after result")
		}
		guard.graph.CompilerHost = nil
		alive("after compiler host")
		guard.graph.FindingsReuse, guard.graph.Readiness = nil, nil
		alive("after findings reuse")
		if guard.scratchPrograms != nil {
			guard.scratchPrograms.program.Store(nil)
			guard.scratchPrograms.graph.Store(nil)
			alive("after the speculation's offer")
		}
		scratchLive("after letting go of the program")
	}
	rounds := 0
	for {
		rounds++
		checked, checkError := guard.check(guard.textsWith(results, aliases, write))
		if checkError != nil {
			return nil, checkError
		}
		broken, brokenError := guard.brokenBy(checked)
		scratchLive("with the fixed program checked")
		if brokenError != nil {
			return nil, brokenError
		}
		if len(broken) == 0 {
			guard.checked = checked
			break
		}
		checked.graph.Retire()
		held := false
		switch {
		case rounds < typeGuardRounds-1:
			held = guard.holdFor(broken, files, checked.graph)
		case rounds < typeGuardRounds:
			held, checkError = guard.holdReached(broken, files, checked.graph)
			if checkError != nil {
				return nil, checkError
			}
		}
		if !held {
			guard.holdEverything(broken, files)
		}
		heldFiles := 0
		for _, file := range files {
			if file.held && file.plain.FileName == "" {
				plain, plainError := withoutFixes(file.fixed)
				if plainError != nil {
					return nil, plainError
				}
				file.plain = plain
			}
			results[file.index] = file.fixed
			if file.held {
				heldFiles++
				results[file.index] = file.plain
			}
		}
		// With every fix held the program is the one before them, which needs no check.
		if heldFiles == len(files) {
			break
		}
	}
	holds := map[string]typeHold{}
	for _, file := range files {
		if file.held {
			holds[file.fixed.FileName] = file.hold
		}
	}
	printInvocation(guard.invocation, accountOutput(guard.invocation, guard.invocation.streams.output),
		"fix: checked the types of %s before writing, %d held, in %s and %s\n",
		counted(len(files), "fixed file", "fixed files"), len(holds), counted(rounds, "round", "rounds"),
		time.Since(started).Round(time.Millisecond))
	return holds, nil
}

// textsWith is the text of every project file with results in it: what the walk read, so somebody's save since is
// never taken for a fix's doing, with each result's text in place of its file's. A result that isn't guarded is a
// format alone, which is on disk already on a run that writes, and is left out on one that doesn't.
func (guard *typeGuard) textsWith(
	results []edit.FileResult,
	aliases map[string]string,
	write bool,
) map[string]string {
	made := map[string]string{}
	for _, result := range results {
		if result.Changed && (write || guard.guards(result)) {
			made[result.FileName] = result.Text
		}
	}
	texts := make(map[string]string, len(guard.graph.ProjectFiles()))
	for _, sourceFile := range guard.graph.ProjectFiles() {
		name := sourceFile.FileName().AsString()
		cleaned := filepath.Clean(name)
		if kept, isAlias := aliases[cleaned]; isAlias {
			cleaned = kept
		}
		if text, isMade := made[cleaned]; isMade {
			texts[name] = text
			continue
		}
		texts[name] = sourceFile.Text()
	}
	return texts
}

// check builds the program over texts and type-checks it. What it records for the next run is its own until the
// program is kept.
func (guard *typeGuard) check(texts map[string]string) (*guardedProgram, error) {
	built, building, buildError := guard.build(texts)
	if buildError != nil {
		return nil, fmt.Errorf("building the type graph over the fixes: %w", buildError)
	}
	checked := &guardedProgram{graph: built, building: building}
	var caches *programCaches
	if slot := guard.invocation.baseCaches(); slot != nil && slot.types != nil && guard.graph.Shapes != nil {
		built.Shapes, checked.computedShapes = built.FileShapes(guard.graph.Shapes)
		checked.trial = slot.types.Trial()
		caches = &programCaches{types: checked.trial}
	}
	checked.check = startTypeCheck(
		guard.invocation,
		guard.callerContext,
		built,
		program.BuildInformationStore{},
		caches,
	)
	checked.check.wait()
	return checked, nil
}

// errorsOf is a finished check's errors. One of a program in which some file doesn't parse says nothing of any file's
// types, so every file is asked again.
func (guard *typeGuard) errorsOf(checked *guardedProgram) []*ast.Diagnostic {
	if checked.check.stoppedAtSyntax {
		return checked.graph.DiagnosticsDespiteSyntax(guard.callerContext)
	}
	return checked.check.checked
}

// brokenBy is each file of checked with an error the program before the fixes had not, in name order, an error in no
// file left out. Nothing is asked of that program when checked has no error at all.
func (guard *typeGuard) brokenBy(checked *guardedProgram) ([]brokenFile, error) {
	errors := guard.errorsOf(checked)
	if !slices.ContainsFunc(errors, func(diagnostic *ast.Diagnostic) bool { return diagnostic.File() != nil }) {
		return nil, nil
	}
	if guard.before == nil {
		before, beforeError := guard.errorsBefore()
		if beforeError != nil {
			return nil, beforeError
		}
		guard.before = before
	}
	seen := map[tspath.PathKey]map[string]int{}
	byFile := map[tspath.PathKey]*brokenFile{}
	for _, diagnostic := range errors {
		sourceFile := diagnostic.File()
		if sourceFile == nil {
			continue
		}
		pathKey, signature := sourceFile.PathKey(), diagnosticSignature(diagnostic)
		if seen[pathKey] == nil {
			seen[pathKey] = map[string]int{}
		}
		seen[pathKey][signature]++
		if seen[pathKey][signature] <= guard.before[pathKey][signature] {
			continue
		}
		if byFile[pathKey] == nil {
			byFile[pathKey] = &brokenFile{sourceFile: sourceFile}
		}
		byFile[pathKey].errors = append(byFile[pathKey].errors, signature)
	}
	broken := make([]brokenFile, 0, len(byFile))
	for _, file := range byFile {
		broken = append(broken, *file)
	}
	sort.Slice(broken, func(left int, right int) bool {
		return broken[left].sourceFile.FileName() < broken[right].sourceFile.FileName()
	})
	return broken, nil
}

// errorsBefore is each file's errors before the fixes, by signature. See typeGuard for whose check says.
func (guard *typeGuard) errorsBefore() (map[tspath.PathKey]map[string]int, error) {
	var errors []*ast.Diagnostic
	known := false
	if guard.graph.FusedCheck != nil {
		parts := guard.graph.FusedCheck.DiagnosticParts(guard.callerContext, guard.graph)
		errors, known = parts.All(), len(parts.Syntactic) == 0
	}
	if !known {
		texts := map[string]string{}
		for _, sourceFile := range guard.graph.ProjectFiles() {
			texts[sourceFile.FileName().AsString()] = sourceFile.Text()
		}
		checked, checkError := guard.check(texts)
		if checkError != nil {
			return nil, checkError
		}
		checked.graph.Retire()
		errors = guard.errorsOf(checked)
	}
	before := map[tspath.PathKey]map[string]int{}
	for _, diagnostic := range errors {
		sourceFile := diagnostic.File()
		if sourceFile == nil {
			continue
		}
		if before[sourceFile.PathKey()] == nil {
			before[sourceFile.PathKey()] = map[string]int{}
		}
		before[sourceFile.PathKey()][diagnosticSignature(diagnostic)]++
	}
	return before, nil
}

// holdFor holds the fixes that broken's errors point at, reading imports from graph, the program that has them, and
// says whether it held any.
//
// Mutates: files a file is held, or let go when it has the same errors without its fixes
func (guard *typeGuard) holdFor(
	broken []brokenFile,
	files map[tspath.PathKey]*guardedFile,
	graph *program.Graph,
) bool {
	// Every question is asked of the fixes this round checked, so a file held for its own error is still what an
	// importer's error is laid on.
	fixedThisRound := map[tspath.PathKey]*guardedFile{}
	for pathKey, file := range files {
		if !file.held {
			fixedThisRound[pathKey] = file
		}
	}
	heldAny := false
	var innocent []*guardedFile
	for _, brokenHere := range broken {
		pathKey := brokenHere.sourceFile.PathKey()
		if own := fixedThisRound[pathKey]; own != nil {
			own.broken = brokenHere.errors
			guard.holdFile(own, typeHold{leaves: brokenHere.errors[0], more: len(brokenHere.errors) - 1})
			heldAny = true
			continue
		}
		causes := graph.NearestImported(brokenHere.sourceFile, func(sourceFile *ast.SourceFile) bool {
			return fixedThisRound[sourceFile.PathKey()] != nil
		})
		for _, cause := range causes {
			guard.holdFile(fixedThisRound[cause.PathKey()], typeHold{
				leaves: brokenHere.errors[0],
				more:   len(brokenHere.errors) - 1,
				in:     guard.named(brokenHere.sourceFile),
			})
			heldAny = true
		}
		if own := files[pathKey]; own != nil && len(causes) > 0 && slices.Equal(own.broken, brokenHere.errors) {
			innocent = append(innocent, own)
		}
	}
	for _, file := range innocent {
		file.held = false
	}
	return heldAny
}

// holdReached holds the fixes of every file broken's files reach along any import, their own among them, reading
// imports from graph, and says whether it held any that weren't held already.
//
// Mutates: files every one reached is held
func (guard *typeGuard) holdReached(
	broken []brokenFile,
	files map[tspath.PathKey]*guardedFile,
	graph *program.Graph,
) (bool, error) {
	held := false
	for _, brokenHere := range broken {
		reached, reachError := graph.ImportReach([]string{brokenHere.sourceFile.FileName().AsString()})
		if reachError != nil {
			return false, fmt.Errorf("reading what a file with a new type error imports: %w", reachError)
		}
		for _, file := range files {
			if file.held || !reached[filepath.ToSlash(file.fixed.FileName)] {
				continue
			}
			guard.holdFile(file, typeHold{
				leaves:   brokenHere.errors[0],
				more:     len(brokenHere.errors) - 1,
				in:       guard.named(brokenHere.sourceFile),
				together: true,
			})
			held = true
		}
	}
	return held, nil
}

// holdEverything holds every fix of the run, for the first of broken's errors.
//
// Mutates: files every one not held yet is
func (guard *typeGuard) holdEverything(broken []brokenFile, files map[tspath.PathKey]*guardedFile) {
	more := -1
	for _, brokenHere := range broken {
		more += len(brokenHere.errors)
	}
	for _, file := range files {
		guard.holdFile(file, typeHold{
			leaves:   broken[0].errors[0],
			more:     more,
			in:       guard.named(broken[0].sourceFile),
			together: true,
		})
	}
}

// holdFile holds file's fixes for hold, unless they are held already.
//
// Mutates: file it is held, and says why
func (guard *typeGuard) holdFile(file *guardedFile, hold typeHold) {
	if file.held {
		return
	}
	for _, applied := range file.fixed.Applied {
		if !slices.Contains(hold.rules, applied.RuleName) {
			hold.rules = append(hold.rules, applied.RuleName)
		}
	}
	file.held, file.hold = true, hold
}

// named is sourceFile's name from the project's root, or whole when it isn't under it.
func (guard *typeGuard) named(sourceFile *ast.SourceFile) string {
	name := filepath.Clean(sourceFile.FileName().AsString())
	if relative, relativeError := filepath.Rel(guard.root, name); relativeError == nil &&
		relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(relative)
	}
	return name
}

// keepWhenLanded keeps the checked program for later phases when the disk holds what it was built over: every result
// the run would write was written, and nobody saved a file under it that the fix phase had a result for. A file it had
// none for, saved since the walk, is read by later phases as the walk read it. What the program's check recorded is the
// run's then.
func (guard *typeGuard) keepWhenLanded(results []edit.FileResult) {
	if guard == nil || guard.checked == nil || slices.ContainsFunc(results, func(result edit.FileResult) bool {
		return result.LeftAsSaved || result.ChangedDuringRun || result.NotWritten != "" || result.Failed
	}) {
		return
	}
	guard.kept = true
	if caches := guard.invocation.baseCaches(); caches != nil && guard.checked.trial != nil {
		guard.checked.trial.FinishGlobals(guard.checked.check.globalsClean)
		caches.types.Keep(guard.checked.trial)
		caches.shapes = guard.checked.graph.Shapes
		caches.computedShapes += guard.checked.computedShapes
	}
}

// graphOr is the program after the fixes and how long it took to build: the one the guard checked when it is what the
// disk holds and nothing was written since, or rebuild's.
func (guard *typeGuard) graphOr(
	writtenSince int,
	rebuild func(overlay map[string]string) (*program.Graph, time.Duration, error),
) (*program.Graph, time.Duration, error) {
	if guard == nil || !guard.kept || writtenSince > 0 {
		return rebuild(nil)
	}
	return guard.checked.graph, guard.checked.building, nil
}

// checkOr is graph's type check: the guard's own when it checked this very program, or start's.
func (guard *typeGuard) checkOr(graph *program.Graph, start func() *typeCheck) *typeCheck {
	if guard != nil && guard.kept && guard.checked.graph == graph {
		return guard.checked.check
	}
	return start()
}

// heldRepairs is each of proposed, the findings whose repairs the fix pass was handed by file, that holds held. What
// holds held and no finding names is kept for reportHeld.
func (guard *typeGuard) heldRepairs(holds map[string]typeHold, proposed map[string][]rule.Diagnostic) []heldRepair {
	guard.unnamed = holdsNoFindingNames(holds, proposed)
	return heldByTypes(holds, proposed)
}

// heldByTypes is each of proposed, the findings whose repairs the fix pass was handed by file, that holds held.
func heldByTypes(holds map[string]typeHold, proposed map[string][]rule.Diagnostic) []heldRepair {
	fileNames := make([]string, 0, len(holds))
	for fileName := range holds {
		fileNames = append(fileNames, fileName)
	}
	sort.Strings(fileNames)
	var held []heldRepair
	for _, fileName := range fileNames {
		for _, diagnostic := range proposed[fileName] {
			held = append(held, heldRepairOf(
				repairCandidate{fileName: fileName, diagnostic: diagnostic},
				fixHeld{Reason: holds[fileName].reason()},
			))
		}
	}
	return held
}

// unnamedHold is a held file with fixes from rules that found nothing in it before this run's other fixes and its
// formatting, so no finding says those were held.
type unnamedHold struct {
	fileName string
	rules    []string
	reason   string
}

// holdsNoFindingNames is each held file with a fix from a rule none of proposed, its findings, is of, in name order.
func holdsNoFindingNames(holds map[string]typeHold, proposed map[string][]rule.Diagnostic) []unnamedHold {
	var unnamed []unnamedHold
	for fileName, hold := range holds {
		var rules []string
		for _, ruleName := range hold.rules {
			if !slices.ContainsFunc(proposed[fileName], func(diagnostic rule.Diagnostic) bool {
				return diagnostic.RuleName == ruleName
			}) {
				rules = append(rules, ruleName)
			}
		}
		if len(rules) > 0 {
			unnamed = append(unnamed, unnamedHold{fileName: fileName, rules: rules, reason: hold.reason()})
		}
	}
	sort.Slice(unnamed, func(left int, right int) bool { return unnamed[left].fileName < unnamed[right].fileName })
	return unnamed
}

// reportHeld prints what the fix phase held and nothing later will say, counts it in the summary, and returns how many
// of them fail the run. A held file's rules that no finding names are said here on every run. The finding of each held
// repair is the lint phase's to say, with why it was held, so it is said here only on a run that doesn't lint.
//
// Each is a finding, so the run fails and every view names the rule: the file still needs what the rule asked for, and
// a fix nobody can make is a bug in cohere a person would otherwise never hear of. A rule the settings have at `warn`
// is said and doesn't fail the run, as in lint.
func (guard *typeGuard) reportHeld(
	out *bufio.Writer,
	held []heldRepair,
	lintConfiguration *settings.Configuration,
	lints bool,
) int {
	if guard == nil {
		return 0
	}
	said, warnings := 0, 0
	for _, unnamed := range guard.unnamed {
		finding := unnamedHoldFinding(unnamed, lintConfiguration)
		printFinding(guard.invocation, out, finding,
			fmt.Sprintf("%s:1:1 - %s [fix/held]%s\n", finding.Path, finding.Message, fixHeldClause(finding.FixHeld)))
		said++
		if finding.Severity == "warn" {
			warnings++
		}
	}
	if !lints {
		diagnostics := make([]rule.Diagnostic, 0, len(held))
		for _, repair := range held {
			diagnostics = append(diagnostics, repair.diagnostic)
			printRuleDiagnostic(guard.invocation, out, repair.diagnostic, lintConfiguration, nil, repair.held)
		}
		said += len(diagnostics)
		warnings += lintWarningCount(diagnostics, lintConfiguration)
	}
	guard.invocation.summary.Findings += said
	guard.invocation.summary.WarningFindings += warnings
	return said - warnings
}

// unnamedHoldFinding is unnamed as a finding on its file, a warning when every rule it names is one there.
func unnamedHoldFinding(unnamed unnamedHold, lintConfiguration *settings.Configuration) runFinding {
	severity := "warn"
	for _, ruleName := range unnamed.rules {
		if lintConfiguration == nil ||
			lintConfiguration.Resolve(unnamed.fileName).Rules[ruleName].Severity != settings.SeverityWarn {
			severity = "error"
		}
	}
	return runFinding{
		Path:      unnamed.fileName,
		Line:      1,
		Column:    1,
		Severity:  severity,
		Rule:      "fix",
		MessageId: "held",
		Message: "this file has more to fix once its other fixes are in, by " + strings.Join(unnamed.rules, ", ") +
			", and none of them was made",
		FixHeld: fixHeld{Reason: unnamed.reason},
	}
}
