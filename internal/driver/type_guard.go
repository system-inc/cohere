package driver

import (
	"bufio"
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// typeGuardRounds is how many times the fixed program is checked whole before the guard gives up on finding which fixes
// leave an error and holds them all: for the fixes as made, twice without the fixes found to be to blame, since one
// left out can let another in, and without every file the ones with errors reach.
const typeGuardRounds = 4

// typeGuard keeps a fix that would leave a type error off the disk (#a29cv84). One `cohere --fix` on a project that
// compiled left 66 type errors in it, each from a rewrite that parsed (#16k66k4), so parsing is not enough to write.
//
// The files a rule fixed are worked out in memory, and the program over them is type-checked before any is written. An
// error is new when the program over the text the walk read has fewer of its code and message in its file, so a
// project that starts with errors is judged only on new ones, and a fix that moves a line makes none.
//
// What is held is the fixes of the one rule in the one file that leave the error, or of the few that only leave it
// together, found by building the program with some left out (fixTrials). Every other fix lands, in that file and in
// the rest. Where the trials can't tell, more is held and never less: the nearest fixes to the error first, then every
// file its own file reaches, and what is left after typeGuardRounds costs the run all its fixes. A held file is still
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

	// rules and proposeAfresh are the fix phase's: the rules it runs, and a file's proposals from the walk's on, with
	// relint asked for every later pass. crashed is told of each rule that crashes while one is.
	rules         []rule.Entry
	crashed       func(crash program.RuleCrash)
	proposeAfresh func(fileName string, relint edit.Propose) edit.Propose
	// silenced is the round's, which each relinter tells what it finds.
	silenced *silencedCode

	// before is each file's errors in the program before the fixes, by signature, nil until it is asked for.
	before map[tspath.PathKey]map[string]int
	// askedBefore is the files outside the project whose errors in before were asked of the program before the fixes.
	askedBefore map[tspath.PathKey]bool
	// names is the name of each file a new error was found in.
	names map[tspath.PathKey]string
	// standing is graph with its finished check when the guard of the round before made it, nil otherwise. The check
	// keeps what it found and nothing of the program, so holding it here holds no program graph has let go of.
	standing *guardedProgram
	// holding is the repairs the rounds before held, heldBefore the same ready to be matched to findings, and held is
	// those of this round.
	holding    []heldRepair
	heldBefore heldRepairs
	held       []heldRepair
	// checked is the last program checked, when no new error was found in it.
	checked *guardedProgram
	// kept is whether checked is what the disk holds, so later phases read it rather than build their own.
	kept bool
	// links is each other name the rounds so far found for a file, by the name its file is fixed under.
	links map[string]string
	// unnamed is the held files with rules no finding of this round's walk names, for reportHeld, and stillUnnamed
	// those of the rounds before.
	unnamed      []unnamedHold
	stillUnnamed []unnamedHold
}

// guardedProgram is a program over fixes and its finished type check, with what the check left for the next run.
type guardedProgram struct {
	graph          *program.Graph
	check          *typeCheck
	trial          *program.TypeDiagnosticsReuse
	computedShapes int
	building       time.Duration
	// outside is the errors of files outside the project that the check itself didn't ask (askOutside).
	outside []*ast.Diagnostic
}

// brokenFile is a file with errors the program before the fixes had not, by signature, one for each.
type brokenFile struct {
	pathKey tspath.PathKey
	errors  []string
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
		names:         map[tspath.PathKey]string{},
		askedBefore:   map[tspath.PathKey]bool{},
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

// settleAgainWith gives the guard what it settles a file again with, once some of its fixes are held.
func (guard *typeGuard) settleAgainWith(
	rules []rule.Entry,
	crashed func(crash program.RuleCrash),
	proposeAfresh func(fileName string, relint edit.Propose) edit.Propose,
	silenced *silencedCode,
) {
	guard.silenced = silenced
	guard.rules, guard.crashed, guard.proposeAfresh = rules, crashed, proposeAfresh
}

// judge checks the program over the fixes of judged, none of which is written yet, and puts each file without the fixes
// that are held in its place, returning why by file name. results is what every file of the run came to, judged ones
// among them, and aliases is the other names of a file in it, which hold the same text. write is whether the run
// writes, and then the results that aren't judged are on disk already.
//
// A run that writes lets go of the walked program first, so the program over the fixes takes its memory: nothing reads
// the first again, since a later phase reads the fixed one or builds its own. A run that writes nothing keeps it for
// the phases to come, which report on it.
//
// Mutates: results a held file's result is the one without the fixes held
//
// Mutates: judged a held file is the one without the fixes held
func (guard *typeGuard) judge(
	results []edit.FileResult,
	judged *judgedFiles,
	aliases map[string]string,
	write bool,
) (map[string][]*typeHold, error) {
	names := map[string]tspath.PathKey{}
	for _, sourceFile := range guard.graph.ProjectFiles() {
		names[filepath.Clean(sourceFile.FileName().AsString())] = sourceFile.PathKey()
	}
	links := map[tspath.PathKey]tspath.PathKey{}
	for link, kept := range aliases {
		linkKey, isLinkOurs := names[link]
		if keptKey, isOurs := names[kept]; isLinkOurs && isOurs {
			links[linkKey] = keptKey
		}
	}
	files := map[tspath.PathKey]*guardedFile{}
	for index, result := range results {
		settled, isJudged := judged.files[result.FileName]
		if !isJudged {
			continue
		}
		if pathKey, isOurs := names[result.FileName]; isOurs {
			files[pathKey] = &guardedFile{index: index, fixed: settled, made: settled}
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	started := time.Now()
	guard.attachCaches()
	if write {
		// What the walk's own check found is taken as counts first, which need no program.
		if errors, known := guard.errorsOfTheWalk(); known {
			guard.before = countedByFile(errors)
		}
		guard.graph.Retire()
		letGoOf(guard.invocation, guard.graph, "walked")
	}
	textsOf := func(made func(file *guardedFile) edit.SettledFile) map[string]string {
		tried := slices.Clone(results)
		for _, file := range files {
			tried[file.index] = made(file).Result
		}
		return guard.textsWith(tried, aliases)
	}
	// Only a run that writes nothing takes an earlier one's word: one that writes builds the fixed program anyway, for
	// the phases after this, and no fix lands on an answer from a cache.
	if !write && guard.knowsThey(textsOf(asMade)) {
		printInvocation(guard.invocation, accountOutput(guard.invocation, guard.invocation.streams.output),
			"fix: an earlier run checked the types of %s, and nothing they rest on has changed, in %s\n",
			counted(len(files), "fixed file", "fixed files"), time.Since(started).Round(time.Millisecond))
		return nil, nil
	}
	trials := &fixTrials{
		guard:   guard,
		files:   files,
		links:   links,
		reached: map[tspath.PathKey]map[tspath.PathKey]bool{},

		forgiven: map[errorInFile]int{},
		limit:    fixTrialsAllowed(guard.invocation),
		textsOf:  textsOf,
	}
	defer trials.letGo()
	rounds, judgeError := guard.judgeInRounds(trials)
	if judgeError != nil {
		return nil, judgeError
	}
	if !write && guard.checked != nil {
		guard.keepAnswer(textsOf(asMade))
	}
	holds := map[string][]*typeHold{}
	for _, file := range files {
		if len(file.holds) > 0 {
			results[file.index] = file.made.Result
			judged.files[file.made.Result.FileName] = file.made
			holds[file.made.Result.FileName] = file.holds
		}
	}
	tried := ""
	if trials.count > 0 {
		tried = ", " + counted(trials.count, "trial", "trials") + " in " + trials.took.Round(time.Millisecond).String()
	}
	printInvocation(guard.invocation, accountOutput(guard.invocation, guard.invocation.streams.output),
		"fix: checked the types of %s before writing, %d held, in %s%s and %s\n",
		counted(len(files), "fixed file", "fixed files"), len(holds), counted(rounds, "round", "rounds"), tried,
		time.Since(started).Round(time.Millisecond))
	return holds, nil
}

// asMade is a judged file as this run would leave it: its fixes, but for those held so far.
func asMade(file *guardedFile) edit.SettledFile {
	return file.made
}

// knowsThey is whether an earlier run checked the project with texts in it and found no error, with nothing that rests
// on changed since (program.Graph.FixesKey).
func (guard *typeGuard) knowsThey(texts map[string]string) bool {
	caches := guard.invocation.baseCaches()
	if caches == nil || caches.types == nil {
		return false
	}
	key, hasKey := guard.graph.FixesKey(texts)
	return hasKey && caches.types.FixesChecked(key)
}

// keepAnswer keeps for later runs that guard.checked, the project with texts in it, has no error in any file. With one,
// whose it is was decided by other programs, the one before the fixes or one of some of them, and the key says nothing
// of what those read. Nor is it kept when:
//
//   - the program read other compiler options than the run's caches are keyed on, which leaves its check no trial;
//   - the check kept nothing of its own, as one the checker gave up in doesn't;
//   - the program differs from the one before the fixes by more than texts.
func (guard *typeGuard) keepAnswer(texts map[string]string) {
	if anyInAFile(guard.errorsOf(guard.checked)) || guard.checked.trial == nil ||
		guard.checked.trial.Recorded() == nil || !guard.graph.DiffersByTextsAlone(guard.checked.graph) {
		return
	}
	if key, hasKey := guard.graph.FixesKey(texts); hasKey {
		guard.invocation.baseCaches().types.KeepFixesChecked(key)
	}
}

// judgeInRounds checks the program over what trials' files are made of and holds what leaves a new error, until none is
// left or every fix is held, and returns how many times it checked.
//
// Mutates: trials its files are made without the fixes held, and it is told how they import one another
func (guard *typeGuard) judgeInRounds(trials *fixTrials) (int, error) {
	for round := 1; ; round++ {
		checked, checkError := guard.check(trials.textsOf(asMade))
		if checkError != nil {
			return round, checkError
		}
		trials.askOutside(checked)
		broken, brokenError := guard.brokenBy(checked)
		if brokenError != nil {
			return round, brokenError
		}
		if len(broken) == 0 {
			guard.checked = checked
			return round, nil
		}
		trials.learnImports(checked.graph)
		checked.graph.Retire()
		letGoOf(guard.invocation, checked.graph, "refused")
		changed := false
		switch {
		case round < typeGuardRounds-1:
			changed, checkError = trials.findCauses(broken)
			if checkError != nil {
				return round, checkError
			}
		case round < typeGuardRounds:
			changed = trials.holdReached(broken)
		}
		if !changed {
			trials.holdEverything(broken)
		}
		if settleError := trials.settleHeld(); settleError != nil {
			return round, settleError
		}
		// With every fix held the program is the one before them, which needs no check.
		if !changed {
			return round, nil
		}
	}
}

// textsBefore is the text of every project file as the walk read it.
func (guard *typeGuard) textsBefore() map[string]string {
	return guard.textsWith(nil, nil)
}

// textsWith is the text of every project file with results in it: what the walk read, so somebody's save since is
// never taken for a fix's doing, with each changed result's text in place of its file's. A result that is a format
// alone is among them whether or not the run writes, so `--no-fix` judges the text `--fix` would leave.
func (guard *typeGuard) textsWith(results []edit.FileResult, aliases map[string]string) map[string]string {
	made := map[string]string{}
	for _, result := range results {
		if result.Changed {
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
	if slot := guard.invocation.baseCaches(); slot != nil && slot.types != nil && guard.graph.Shapes != nil &&
		slot.isKeyOf(built) {
		built.Shapes, checked.computedShapes = built.FileShapes(guard.graph.Shapes)
		checked.trial = slot.types.Trial()
		caches = &programCaches{types: checked.trial}
	}
	checked.check = startTypeCheck(guard.callerContext, built, caches)
	checked.check.wait()
	if checked.check.stoppedAtSyntax {
		// Now, since a later round's rules may ask this program's checkers before anybody asks what the check says.
		checked.check.goPastSyntax(guard.callerContext)
	}
	return checked, nil
}

// errorsOf is a finished check's errors, those past a file that doesn't parse too, which the check itself stops at.
func (guard *typeGuard) errorsOf(checked *guardedProgram) []*ast.Diagnostic {
	return slices.Concat(checked.check.checked, checked.check.past, checked.outside)
}

// brokenBy is each file of checked with an error the program before the fixes had not, in name order, an error in no
// file left out. Nothing is asked of that program when checked has no error at all.
func (guard *typeGuard) brokenBy(checked *guardedProgram) ([]brokenFile, error) {
	errors := guard.errorsOf(checked)
	if !anyInAFile(errors) {
		return nil, nil
	}
	if guard.before == nil {
		before, beforeError := guard.errorsBefore()
		if beforeError != nil {
			return nil, beforeError
		}
		guard.before = before
	}
	broken := guard.newErrors(errors, nil)
	if asked, askError := guard.askBefore(checked, broken); !asked || askError != nil {
		return broken, askError
	}
	return guard.newErrors(errors, nil), nil
}

// anyInAFile is whether one of errors is in a file.
func anyInAFile(errors []*ast.Diagnostic) bool {
	return slices.ContainsFunc(errors, func(diagnostic *ast.Diagnostic) bool { return diagnostic.File() != nil })
}

// askBefore asks the program before the fixes about each file of broken that the type check doesn't report on, once a
// run, and says whether it asked any. The check guard.before was counted from may have replayed the files it does
// report on and asked no other, and an error that stood in one would then be taken for a fix's (#8s9nd5f). An installed
// file is among them, since a whole check asks it where the tsconfig has skipLibCheck off.
func (guard *typeGuard) askBefore(checked *guardedProgram, broken []brokenFile) (bool, error) {
	toAsk := map[tspath.PathKey]bool{}
	for _, file := range broken {
		if !guard.askedBefore[file.pathKey] {
			toAsk[file.pathKey] = true
		}
	}
	for _, sourceFile := range checked.graph.CheckedFiles() {
		delete(toAsk, sourceFile.PathKey())
	}
	if len(toAsk) == 0 {
		return false, nil
	}
	built, _, buildError := guard.build(guard.textsBefore())
	if buildError != nil {
		return false, fmt.Errorf("building the type graph before the fixes: %w", buildError)
	}
	counts := countedByFile(built.DiagnosticsOf(guard.callerContext, filesAmong(built.Program.GetSourceFiles(), toAsk)))
	built.Retire()
	letGoOf(guard.invocation, built, "unfixed")
	for pathKey := range toAsk {
		guard.askedBefore[pathKey] = true
		guard.before[pathKey] = counts[pathKey]
	}
	return true, nil
}

// filesAmong is each of files whose path is among wanted.
func filesAmong(files []*ast.SourceFile, wanted map[tspath.PathKey]bool) []*ast.SourceFile {
	return slices.DeleteFunc(slices.Clone(files), func(sourceFile *ast.SourceFile) bool {
		return !wanted[sourceFile.PathKey()]
	})
}

// newErrors is each file with one of errors the program before the fixes had not, in name order, an error in no file
// left out. That program's own were asked for already. forgiven is how many more of an error are taken for its own, nil
// for none.
func (guard *typeGuard) newErrors(errors []*ast.Diagnostic, forgiven map[errorInFile]int) []brokenFile {
	seen := map[tspath.PathKey]map[string]int{}
	byFile := map[tspath.PathKey]*brokenFile{}
	for _, diagnostic := range eachOnce(errors) {
		sourceFile := diagnostic.File()
		pathKey, signature := sourceFile.PathKey(), diagnosticSignature(diagnostic)
		if seen[pathKey] == nil {
			seen[pathKey] = map[string]int{}
		}
		seen[pathKey][signature]++
		here := errorInFile{pathKey: pathKey, signature: signature}
		if seen[pathKey][signature] <= guard.before[pathKey][signature]+forgiven[here] {
			continue
		}
		if byFile[pathKey] == nil {
			byFile[pathKey] = &brokenFile{pathKey: pathKey}
			guard.names[pathKey] = sourceFile.FileName().AsString()
		}
		byFile[pathKey].errors = append(byFile[pathKey].errors, signature)
	}
	broken := make([]brokenFile, 0, len(byFile))
	for _, file := range byFile {
		broken = append(broken, *file)
	}
	sort.Slice(broken, func(left int, right int) bool {
		return guard.names[broken[left].pathKey] < guard.names[broken[right].pathKey]
	})
	return broken
}

// forgive counts times more of one error among those before the fixes, since no fix leaves it.
func (guard *typeGuard) forgive(forgiven errorInFile, times int) {
	if guard.before[forgiven.pathKey] == nil {
		guard.before[forgiven.pathKey] = map[string]int{}
	}
	guard.before[forgiven.pathKey][forgiven.signature] += times
}

// errorsBefore is each file's errors before the fixes, by signature. See typeGuard for whose check says.
func (guard *typeGuard) errorsBefore() (map[tspath.PathKey]map[string]int, error) {
	if errors, known := guard.errorsOfTheWalk(); known {
		return countedByFile(errors), nil
	}
	checked, checkError := guard.check(guard.textsBefore())
	if checkError != nil {
		return nil, checkError
	}
	checked.graph.Retire()
	before := countedByFile(guard.errorsOf(checked))
	letGoOf(guard.invocation, checked.graph, "unfixed")
	return before, nil
}

// errorsOfTheWalk is what the type check of the walked program found, and whether it can say. The guard of the round
// before made that check, or the walk itself did: a walk that made none can't say, and one of a program in which some
// file doesn't parse says nothing of any file's types.
func (guard *typeGuard) errorsOfTheWalk() ([]*ast.Diagnostic, bool) {
	if guard.standing != nil {
		// Asking that program for the rest now would ask checkers this round's rules have asked already.
		return guard.standing.check.checked, !guard.standing.check.stoppedAtSyntax
	}
	if guard.graph.FusedCheck == nil {
		return nil, false
	}
	parts := guard.graph.FusedCheck.DiagnosticParts(guard.callerContext, guard.graph)
	return parts.All(), len(parts.Syntactic) == 0
}

// eachOnce is errors without one in no file, and with one said twice of the same place once. A whole check says an
// error of the binder's among its own and again among the checker's, and a check of one file says it only there.
func eachOnce(errors []*ast.Diagnostic) []*ast.Diagnostic {
	type place struct {
		file      *ast.SourceFile
		start     int
		end       int
		signature string
	}
	said := map[place]bool{}
	var once []*ast.Diagnostic
	for _, diagnostic := range errors {
		at := place{diagnostic.File(), diagnostic.Pos(), diagnostic.End(), diagnosticSignature(diagnostic)}
		if at.file == nil || said[at] {
			continue
		}
		said[at] = true
		once = append(once, diagnostic)
	}
	return once
}

// countedByFile is how many times each file has each of errors, by signature, an error in no file left out.
func countedByFile(errors []*ast.Diagnostic) map[tspath.PathKey]map[string]int {
	counts := map[tspath.PathKey]map[string]int{}
	for _, diagnostic := range eachOnce(errors) {
		sourceFile := diagnostic.File()
		if counts[sourceFile.PathKey()] == nil {
			counts[sourceFile.PathKey()] = map[string]int{}
		}
		counts[sourceFile.PathKey()][diagnosticSignature(diagnostic)]++
	}
	return counts
}

// named is fileName as a reason gives it, from the project's root, or whole when it isn't under it.
func (guard *typeGuard) named(fileName string) string {
	return nameFromRoot(guard.root, fileName)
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

// stands is whether the program guard is over has been checked already, by the guard of a round before.
func (guard *typeGuard) stands() bool {
	return guard != nil && guard.standing != nil
}

// linkNames is each other name the rounds so far found for a file, by the name its file is fixed under.
func (guard *typeGuard) linkNames() map[string]string {
	if guard == nil {
		return nil
	}
	return guard.links
}

// learnLinks adds links, other names of files by the name each file is fixed under, to those the guard knows.
func (guard *typeGuard) learnLinks(links map[string]string) {
	if guard == nil || len(links) == 0 {
		return
	}
	if guard.links == nil {
		guard.links = map[string]string{}
	}
	maps.Copy(guard.links, links)
}

// unnamedHolds is every hold no finding names that stands, in name order: this round's, and those of the rounds before
// in the files this one held nothing unnamed in.
func (guard *typeGuard) unnamedHolds() []unnamedHold {
	holds := slices.Clone(guard.unnamed)
	for _, earlier := range guard.stillUnnamed {
		if !slices.ContainsFunc(guard.unnamed, func(hold unnamedHold) bool {
			return hold.fileName == earlier.fileName
		}) {
			holds = append(holds, earlier)
		}
	}
	slices.SortStableFunc(holds, func(left unnamedHold, right unnamedHold) int {
		return strings.Compare(left.fileName, right.fileName)
	})
	return holds
}

// standOn hands guard what the guard of the round before knows: the other names of files, and of the very program guard
// is over its check, if a round made one, and the repairs held of it.
//
// A held repair stands for the rest of the run. A fix that lands later could free it, but asking again builds the
// program several times over, once for each trial, and throws away the walk the lint phase would have reused. Its
// finding says it is not fixed, and the next run asks again.
func (guard *typeGuard) standOn(before *typeGuard) {
	if guard == nil || before == nil {
		return
	}
	guard.learnLinks(before.links)
	guard.holding = slices.Concat(before.holding, before.held)
	guard.heldBefore = heldRepairsOf(guard.holding)
	guard.stillUnnamed = before.unnamedHolds()
	switch {
	case before.kept && before.checked.graph == guard.graph:
		guard.standing = before.checked
	case before.standing != nil && before.standing.graph == guard.graph:
		guard.standing = before.standing
	}
}

// checkOr is graph's type check: the guard's own when it checked this very program, that of the round before when it
// did, or start's.
func (guard *typeGuard) checkOr(graph *program.Graph, start func() *typeCheck) *typeCheck {
	if guard != nil && guard.standing != nil && guard.standing.graph == graph {
		return guard.standing.check
	}
	if guard != nil && guard.kept && guard.checked.graph == graph {
		return guard.checked.check
	}
	return start()
}

// heldRepairs is each of proposed, the findings whose repairs the fix pass was handed by file, that holds holds. What
// holds holds and no finding names is kept for reportHeld. aliases is the other names of a file in holds, and its
// findings under each are held alike.
func (guard *typeGuard) heldRepairs(
	holds map[string][]*typeHold,
	proposed map[string][]rule.Diagnostic,
	aliases map[string]string,
) []heldRepair {
	guard.unnamed = holdsNoFindingNames(holds, proposed)
	underEachName := maps.Clone(holds)
	for link, kept := range aliases {
		if inFile, isHeld := holds[kept]; isHeld {
			underEachName[link] = inFile
		}
	}
	guard.held = heldByTypes(underEachName, proposed)
	return guard.held
}

// stillHeld is why a round before held diagnostic's repair, the zero fixHeld when none did (standOn). The hold it
// returns is taken, so the next finding over the same text takes the next.
func (guard *typeGuard) stillHeld(diagnostic rule.Diagnostic) fixHeld {
	if guard == nil {
		return fixHeld{}
	}
	return fixHeldFor(guard.heldBefore, diagnostic)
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
	for _, unnamed := range guard.unnamedHolds() {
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
