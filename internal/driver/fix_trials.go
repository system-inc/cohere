package driver

import (
	"cmp"
	"errors"
	"fmt"
	"iter"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// fixTrialLimit is how many trials a run makes to find which fixes leave its type errors. Each is a program built and
// a few of its files checked, 1 to 2 s on a project of 3,000 files, and one cause among 1,000 fixes takes about 13. A
// run that needs more holds the suspects it has, so its end is never far off.
const fixTrialLimit = 48

// testFixTrialsVariable is the instrument fixTrialsAllowed reads.
const testFixTrialsVariable = "COHERE_TEST_FIX_TRIALS"

// fixTrialsAllowed is fixTrialLimit, or the count the COHERE_TEST_FIX_TRIALS instrument gives in the run's own
// environment, so a test can end a search part way on a project of three files.
func fixTrialsAllowed(invocation *cohereInvocation) int {
	if limit, parseError := strconv.Atoi(invocation.environmentValue(testFixTrialsVariable)); parseError == nil {
		return limit
	}
	return fixTrialLimit
}

// suspectScope is how far from a file with a new error the fixes suspected of it are taken.
type suspectScope int

const (
	// ownFixes are the file's own.
	ownFixes suspectScope = iota
	// nearestFixes are those of the fixed files it imports by the fewest steps.
	nearestFixes
	// reachedFixes are those of every fixed file it reaches along any import, and its own.
	reachedFixes
	// everyFix is the run's, for an error no import explains, such as one from a global a fixed file declares.
	everyFix
	// noFix is past them all.
	noFix
)

// errorInFile is one new type error by its file and signature.
type errorInFile struct {
	pathKey   tspath.PathKey
	signature string
}

// fixTrials finds which fixes leave the new type errors a full check found, and holds those alone (#2srp9gn). A trial
// is the program built with some fixes left out, asked about the files that broke and no other, so it costs a build
// and a few files' check where a full check asks every file.
type fixTrials struct {
	guard *typeGuard
	files map[tspath.PathKey]*guardedFile
	// links is the file that stands in files for each other name of its own.
	links map[tspath.PathKey]tspath.PathKey
	// textsOf is the texts of a program over the files as made says each is.
	textsOf func(made func(file *guardedFile) edit.SettledFile) map[string]string

	// imports is how the files reach one another in the first program with every fix in, nil until there was one, and
	// reached what each reaches (reach), as asked for.
	imports *program.OwnImports
	reached map[tspath.PathKey]map[tspath.PathKey]bool

	// forgiven is the errors no fix leaves that only a trial sees, of which the whole check is told nothing
	// (forgiveSeen).
	forgiven map[errorInFile]int

	// count is how many trials were made, of limit, and took how long they took together.
	count int
	limit int
	took  time.Duration

	// unfixed is the program before the fixes, which a file settled again asks its rules over, nil until one is.
	unfixed *program.Graph
	// relinters is a relinter's proposals over unfixed for each worker.
	relinters []edit.Propose
}

// findCauses holds the fixes that leave broken's errors, and says whether it held any or found an error no fix leaves.
// A trial that shows none of the errors can't tell what causes them, nor can a run with no trials left, and each file's
// fixes nearest its errors are held whole then.
func (trials *fixTrials) findCauses(broken []brokenFile) (bool, error) {
	asked := make([]tspath.PathKey, 0, len(broken))
	for _, file := range broken {
		asked = append(asked, file.pathKey)
	}
	if trials.count >= trials.limit {
		return trials.holdNearest(broken), nil
	}
	remaining, askError := trials.ask(asked, nil)
	if askError != nil {
		return false, askError
	}
	if len(remaining) == 0 {
		return trials.holdNearest(broken), nil
	}
	changed := false
	scopes := map[errorInFile]suspectScope{}
	for len(remaining) > 0 && trials.count < trials.limit {
		batch := trials.batchOf(remaining, scopes)
		if runError := trials.run(batch); runError != nil {
			return false, runError
		}
		var held []heldSearch
		for _, search := range batch {
			sought := errorInFile{pathKey: search.broken, signature: search.leaves}
			switch {
			case search.scope == noFix:
				seen := countOf(errorsIn(remaining, search.broken), search.leaves)
				seenWhole := countOf(errorsIn(broken, search.broken), search.leaves)
				forgiven, forgiveError := trials.forgive(sought, seen, seenWhole)
				if forgiveError != nil {
					return false, forgiveError
				}
				changed = changed || forgiven
				// With nothing to forgive it goes with every fix left out, so a scope asked about before is to blame.
				delete(scopes, sought)
			case search.found:
				holds := trials.hold(search.broken, search.leaves, search.causes)
				held = append(held, heldSearch{search: search, holds: holds})
			case search.cleared:
				// Out of trials, with the cause among these.
				trials.holdTogether(search)
				changed = true
			default:
				scopes[sought] = search.scope + 1
			}
		}
		if len(held) > 0 {
			changed = true
			// Every scope asked about was asked with the fixes just held still in.
			clear(scopes)
		}
		if settleError := trials.settleHeld(); settleError != nil {
			return false, settleError
		}
		if trials.count >= trials.limit {
			break
		}
		before := remaining
		if remaining, askError = trials.ask(asked, nil); askError != nil {
			return false, askError
		}
		for _, done := range held {
			gone := len(errorsIn(before, done.search.broken)) - len(errorsIn(remaining, done.search.broken))
			for _, hold := range done.holds {
				hold.more = max(gone-1, 0)
			}
		}
	}
	if !changed {
		return trials.holdNearest(broken), nil
	}
	return true, nil
}

// forgive takes the errors like sought that are in its file with every fix of the run left out for ones no fix leaves,
// the formatting's or one that was there and shows only now, and says whether there were any. seen is how many the last
// trial had with the fixes in, and seenWhole how many the last whole check had.
func (trials *fixTrials) forgive(sought errorInFile, seen int, seenWhole int) (bool, error) {
	if trials.count >= trials.limit {
		return false, nil
	}
	var every []fixUnit
	for pathKey := range trials.files {
		every = append(every, trials.unitsOf(pathKey)...)
	}
	left, askError := trials.ask([]tspath.PathKey{sought.pathKey}, every)
	if askError != nil {
		return false, askError
	}
	times := countOf(errorsIn(left, sought.pathKey), sought.signature)
	trials.forgiveSeen(sought, times, seen, seenWhole)
	return times > 0, nil
}

// forgiveSeen forgives times of sought in every later trial, and in the whole check only as many as it can have seen.
// A file asked alone can have an error the whole check doesn't, and one forgiven there for it would let a fix's own
// error of the same words through.
func (trials *fixTrials) forgiveSeen(sought errorInFile, times int, seen int, seenWhole int) {
	whole := max(times-max(seen-seenWhole, 0), 0)
	trials.guard.forgive(sought, whole)
	trials.forgiven[sought] += times - whole
}

// heldSearch is a finished search with the holds its causes got.
type heldSearch struct {
	search *fixSearch
	holds  []*typeHold
}

// errorsIn is the errors broken has in the file at pathKey.
func errorsIn(broken []brokenFile, pathKey tspath.PathKey) []string {
	for _, file := range broken {
		if file.pathKey == pathKey {
			return file.errors
		}
	}
	return nil
}

// countOf is how many of signatures are signature.
func countOf(signatures []string, signature string) int {
	count := 0
	for _, other := range signatures {
		if other == signature {
			count++
		}
	}
	return count
}

// batchOf is a search for the first error of each of broken's files that can share their trials: leaving out one's
// suspects can't change what another's file sees, along an import or through a global. The files that reach least come
// first, since an error can come from a file it reaches, whose own is then answered before it. scopes is how far each
// error's suspects are taken by now. The first file's search is always in it, and one with no suspect left has the
// scope noFix.
func (trials *fixTrials) batchOf(broken []brokenFile, scopes map[errorInFile]suspectScope) []*fixSearch {
	ordered := slices.Clone(broken)
	slices.SortStableFunc(ordered, func(left brokenFile, right brokenFile) int {
		return cmp.Compare(len(trials.reach(left.pathKey)), len(trials.reach(right.pathKey)))
	})
	var batch []*fixSearch
	for _, file := range ordered {
		search := &fixSearch{broken: file.pathKey, leaves: file.errors[0]}
		search.scope = scopes[errorInFile{pathKey: file.pathKey, signature: search.leaves}]
		for ; search.scope < noFix; search.scope++ {
			if search.suspects = trials.suspectsIn(search.scope, file.pathKey); len(search.suspects) > 0 {
				break
			}
		}
		if !slices.ContainsFunc(batch, func(other *fixSearch) bool {
			return trials.touches(search, other) || trials.touches(other, search)
		}) {
			batch = append(batch, search)
		}
	}
	return batch
}

// touches is whether a suspect of search is in a file other's file reaches, or is a suspect of other's too.
func (trials *fixTrials) touches(search *fixSearch, other *fixSearch) bool {
	reached := trials.reach(other.broken)
	theirs := map[tspath.PathKey]bool{}
	for _, unit := range other.suspects {
		theirs[unit.pathKey] = true
	}
	return slices.ContainsFunc(search.suspects, func(unit fixUnit) bool {
		return reached[unit.pathKey] || theirs[unit.pathKey]
	})
}

// suspectsIn is the fixes in scope of the file at pathKey, or none when they are only those of a nearer scope, which
// were asked about. Nearer files come first.
func (trials *fixTrials) suspectsIn(scope suspectScope, pathKey tspath.PathKey) []fixUnit {
	own := trials.unitsOf(pathKey)
	if scope == ownFixes {
		return own
	}
	known := map[tspath.PathKey]bool{pathKey: true}
	var nearest []fixUnit
	reached := slices.Clone(own)
	for _, layer := range trials.layers(pathKey)[1:] {
		for _, imported := range layer {
			known[imported] = true
			reached = append(reached, trials.unitsOf(imported)...)
		}
		if len(nearest) == 0 {
			nearest = slices.Clone(reached[len(own):])
		}
	}
	every := slices.Clone(reached)
	for _, other := range slices.Sorted(maps.Keys(trials.files)) {
		if !known[other] {
			every = append(every, trials.unitsOf(other)...)
		}
	}
	switch {
	case scope == nearestFixes:
		return nearest
	case scope == reachedFixes && len(reached) > max(len(own), len(nearest)):
		return reached
	case scope == everyFix && len(every) > len(reached):
		return every
	}
	return nil
}

// unitsOf is the fixes that land in the file at pathKey, by rule.
func (trials *fixTrials) unitsOf(pathKey tspath.PathKey) []fixUnit {
	file := trials.files[pathKey]
	if file == nil {
		return nil
	}
	var units []fixUnit
	for _, ruleName := range file.landing() {
		units = append(units, fixUnit{pathKey: pathKey, ruleName: ruleName})
	}
	return units
}

// askOutside asks checked's program about the files outside the project that can see a fixed one and that its check
// didn't ask: one that replayed the types section asked only those the type check reports on, and one that stopped at a
// file that doesn't parse asked none. A fix can break such a file, another project's say, and this run would say
// nothing of it (#8s9nd5f).
// An installed file isn't asked, though a fix to a global the project declares can break one that uses it.
//
// Mutates: checked it holds what they answer
func (trials *fixTrials) askOutside(checked *guardedProgram) {
	if !checked.check.isReplay && !checked.check.stoppedAtSyntax {
		return
	}
	outside := checked.graph.OutsideFiles()
	if !checked.check.stoppedAtSyntax {
		asked := checked.graph.ImportedFiles()
		outside = slices.DeleteFunc(outside, func(sourceFile *ast.SourceFile) bool {
			return slices.Contains(asked, sourceFile)
		})
	}
	if len(outside) == 0 {
		return
	}
	trials.learnImports(checked.graph)
	see, isEvery := trials.imports.ThatSee(slices.Collect(maps.Keys(trials.files)))
	if !isEvery {
		outside = filesAmong(outside, see)
	}
	checked.outside = checked.graph.DiagnosticsOf(trials.guard.callerContext, outside)
}

// learnImports reads how the files reach one another from graph, unless an earlier program with every fix in has said.
func (trials *fixTrials) learnImports(graph *program.Graph) {
	if trials.imports == nil {
		trials.imports = trials.importsThroughLinks(graph.OwnImports())
	}
}

// importsThroughLinks is imports with each link importing the file it is another name of, whose fixes are its own.
//
// Mutates: imports a link's own are added to
func (trials *fixTrials) importsThroughLinks(imports *program.OwnImports) *program.OwnImports {
	for link, kept := range trials.links {
		imports.Of[link] = append(imports.Of[link], kept)
	}
	return imports
}

// layers is the file at pathKey alone, then the files it imports, then those they import, and so on, each file once, at
// the fewest steps, in the order they are met.
func (trials *fixTrials) layers(pathKey tspath.PathKey) [][]tspath.PathKey {
	seen := map[tspath.PathKey]bool{pathKey: true}
	layers := [][]tspath.PathKey{{pathKey}}
	for {
		var next []tspath.PathKey
		for _, from := range layers[len(layers)-1] {
			for _, imported := range trials.imports.Of[from] {
				if !seen[imported] {
					seen[imported] = true
					next = append(next, imported)
				}
			}
		}
		if len(next) == 0 {
			return layers
		}
		layers = append(layers, next)
	}
}

// reach is every file whose types the one at pathKey can see, itself too: what it reaches along any import, and what
// can change types without being imported, with all that reaches.
func (trials *fixTrials) reach(pathKey tspath.PathKey) map[tspath.PathKey]bool {
	if reached, known := trials.reached[pathKey]; known {
		return reached
	}
	reached := map[tspath.PathKey]bool{}
	for _, from := range append([]tspath.PathKey{pathKey}, trials.imports.Everywhere...) {
		if reached[from] {
			continue
		}
		for _, layer := range trials.layers(from) {
			for _, imported := range layer {
				reached[imported] = true
			}
		}
	}
	trials.reached[pathKey] = reached
	return reached
}

// run asks each of batch's questions, one of every search that still has one in each trial, until all are done or the
// trials are.
//
// Mutates: batch each search holds what it found
func (trials *fixTrials) run(batch []*fixSearch) error {
	type asking struct {
		search *fixSearch
		next   func() ([]fixUnit, bool)
	}
	var live []asking
	for _, search := range batch {
		if search.scope == noFix {
			continue
		}
		next, stop := iter.Pull(search.questions)
		defer stop()
		live = append(live, asking{search: search, next: next})
	}
	for {
		var leftOut []fixUnit
		var files []tspath.PathKey
		live = slices.DeleteFunc(live, func(each asking) bool {
			question, isAsking := each.next()
			if isAsking {
				leftOut = append(leftOut, question...)
				files = append(files, each.search.broken)
			}
			return !isAsking
		})
		if len(live) == 0 || trials.count >= trials.limit {
			return nil
		}
		remaining, askError := trials.ask(files, leftOut)
		if askError != nil {
			return askError
		}
		for _, each := range live {
			each.search.remains = slices.Contains(errorsIn(remaining, each.search.broken), each.search.leaves)
		}
	}
}

// ask makes one trial: the program over every fix not held yet but leftOut, and the new errors in it of files.
func (trials *fixTrials) ask(files []tspath.PathKey, leftOut []fixUnit) ([]brokenFile, error) {
	started := time.Now()
	defer func() { trials.took += time.Since(started) }()
	trials.count++
	rulesOut := map[*guardedFile][]string{}
	for _, unit := range leftOut {
		file := trials.files[unit.pathKey]
		rulesOut[file] = append(rulesOut[file], unit.ruleName)
	}
	variants := make([]fileVariant, 0, len(rulesOut))
	for file, rules := range rulesOut {
		variants = append(variants, file.without(rules))
	}
	if settleError := trials.settleVariants(variants); settleError != nil {
		return nil, settleError
	}
	texts := trials.textsOf(func(file *guardedFile) edit.SettledFile {
		if rules, isOut := rulesOut[file]; isOut {
			return file.variants[file.without(rules).variantKey()]
		}
		return file.made
	})
	guard := trials.guard
	built, _, buildError := guard.build(texts)
	if buildError != nil {
		return nil, fmt.Errorf("building the type graph with some fixes left out: %w", buildError)
	}
	wanted := map[tspath.PathKey]bool{}
	for _, pathKey := range files {
		wanted[pathKey] = true
	}
	var sourceFiles []*ast.SourceFile
	for _, sourceFile := range built.Program.GetSourceFiles() {
		if wanted[sourceFile.PathKey()] {
			sourceFiles = append(sourceFiles, sourceFile)
		}
	}
	broken := guard.newErrors(built.DiagnosticsOf(guard.callerContext, sourceFiles), trials.forgiven)
	built.Retire()
	letGoOf(guard.invocation, built, "trial")
	return slices.DeleteFunc(broken, func(file brokenFile) bool { return !wanted[file.pathKey] }), nil
}

// settleVariants settles each of variants its file doesn't have yet, many at once.
//
// Mutates: variants each file keeps the ones it was settled for
func (trials *fixTrials) settleVariants(variants []fileVariant) error {
	unsettled := slices.DeleteFunc(slices.Clone(variants), func(variant fileVariant) bool {
		_, isSettled := variant.file.variants[variant.variantKey()]
		return isSettled
	})
	if len(unsettled) == 0 {
		return nil
	}
	workerCount := max(min(parallelFormatWorkers(), len(unsettled)), 1)
	if slices.ContainsFunc(unsettled, func(variant fileVariant) bool { return !variant.plain }) {
		if relinterError := trials.addRelinters(workerCount); relinterError != nil {
			return relinterError
		}
	}
	settled := make([]edit.SettledFile, len(unsettled))
	settleErrors := make([]error, len(unsettled))
	var workers sync.WaitGroup
	for worker := range workerCount {
		workers.Go(func() {
			for index := worker; index < len(unsettled); index += workerCount {
				var propose edit.Propose
				if !unsettled[index].plain {
					fileName := unsettled[index].file.fixed.Result.FileName
					propose = trials.guard.proposeAfresh(fileName, trials.relinters[worker])
				}
				settled[index], settleErrors[index] = unsettled[index].settle(propose)
			}
		})
	}
	workers.Wait()
	for index, variant := range unsettled {
		if variant.file.variants == nil {
			variant.file.variants = map[string]edit.SettledFile{}
		}
		variant.file.variants[variant.variantKey()] = settled[index]
	}
	return errors.Join(settleErrors...)
}

// addRelinters makes a relinter for each of count workers over the program before the fixes: the walked one where the
// run still has it, or one built again, which is asked for no type.
func (trials *fixTrials) addRelinters(count int) error {
	if trials.unfixed == nil {
		trials.unfixed = trials.guard.graph
		if trials.unfixed.IsLetGo() {
			built, _, buildError := trials.guard.build(trials.guard.textsBefore())
			if buildError != nil {
				return fmt.Errorf("building the type graph before the fixes: %w", buildError)
			}
			trials.unfixed = built
		}
	}
	for len(trials.relinters) < count {
		asked := newRelinter(trials.unfixed, trials.guard.rules, trials.guard.crashed)
		trials.relinters = append(trials.relinters, asked.proposals)
	}
	return nil
}

// settleHeld makes every file what its holds leave of it.
func (trials *fixTrials) settleHeld() error {
	var variants []fileVariant
	for _, file := range trials.files {
		if len(file.holds) > 0 {
			variants = append(variants, file.without(nil))
		}
	}
	if settleError := trials.settleVariants(variants); settleError != nil {
		return settleError
	}
	for _, variant := range variants {
		variant.file.made = variant.file.variants[variant.variantKey()]
	}
	return nil
}

// letGo lets go of the program the trials' rules were asked over, when it was built for them.
func (trials *fixTrials) letGo() {
	if trials.unfixed != nil && trials.unfixed != trials.guard.graph {
		trials.relinters = nil
		trials.unfixed.Retire()
		letGoOf(trials.guard.invocation, trials.unfixed, "unfixed")
	}
}

// hold holds causes, which together leave the error leaves in the file at broken, and returns the holds, one for each
// file they are in, which names the others.
func (trials *fixTrials) hold(broken tspath.PathKey, leaves string, causes []fixUnit) []*typeHold {
	rulesByFile := map[tspath.PathKey][]string{}
	for _, unit := range causes {
		rulesByFile[unit.pathKey] = append(rulesByFile[unit.pathKey], unit.ruleName)
	}
	var holds []*typeHold
	for pathKey, rules := range rulesByFile {
		hold := &typeHold{leaves: leaves, in: trials.inFile(broken, pathKey), rules: rules}
		for other := range rulesByFile {
			if other != pathKey {
				hold.with = append(hold.with, trials.guard.named(trials.files[other].fixed.Result.FileName))
			}
		}
		slices.Sort(hold.with)
		trials.files[pathKey].holds = append(trials.files[pathKey].holds, hold)
		holds = append(holds, hold)
	}
	return holds
}

// inFile is the file at broken as a hold in the one at pathKey names it: not at all when it is that one.
func (trials *fixTrials) inFile(broken tspath.PathKey, pathKey tspath.PathKey) string {
	if broken == pathKey {
		return ""
	}
	return trials.guard.named(trials.guard.names[broken])
}

// holdTogether holds every suspect of a search that ran out of trials with its cause among them.
func (trials *fixTrials) holdTogether(search *fixSearch) {
	for _, hold := range trials.hold(search.broken, search.leaves, search.suspects) {
		hold.with, hold.together = nil, true
	}
}

// holdNearest holds whole the fixes nearest each of broken's errors, the file's own or else those of the nearest fixed
// files it imports, and says whether it held any.
func (trials *fixTrials) holdNearest(broken []brokenFile) bool {
	held := false
	for _, file := range broken {
		units := trials.suspectsIn(ownFixes, file.pathKey)
		if len(units) == 0 {
			units = trials.suspectsIn(nearestFixes, file.pathKey)
		}
		held = trials.holdWhole(file, units, false) || held
	}
	return held
}

// holdReached holds whole every file broken's files reach along any import, their own among them, and says whether it
// held any that weren't held already.
func (trials *fixTrials) holdReached(broken []brokenFile) bool {
	held := false
	for _, file := range broken {
		var units []fixUnit
		for _, layer := range trials.layers(file.pathKey) {
			for _, imported := range layer {
				units = append(units, trials.unitsOf(imported)...)
			}
		}
		held = trials.holdWhole(file, units, true) || held
	}
	return held
}

// holdEverything holds every fix of the run, for the first of broken's errors.
func (trials *fixTrials) holdEverything(broken []brokenFile) {
	first := brokenFile{pathKey: broken[0].pathKey}
	for _, file := range broken {
		first.errors = append(first.errors, file.errors...)
	}
	for pathKey, file := range trials.files {
		if !file.whole {
			trials.holdWhole(first, []fixUnit{{pathKey: pathKey}}, true)
		}
	}
}

// holdWhole holds every fix of each file units are in, for the errors of broken, and says whether there was one.
// together is whether they are held as several files' for one error.
func (trials *fixTrials) holdWhole(broken brokenFile, units []fixUnit, together bool) bool {
	held := false
	for _, unit := range units {
		if file := trials.files[unit.pathKey]; !file.whole {
			file.holdWhole(typeHold{
				leaves:   broken.errors[0],
				more:     len(broken.errors) - 1,
				in:       trials.inFile(broken.pathKey, unit.pathKey),
				together: together,
			})
			held = true
		}
	}
	return held
}

// nameFromRoot is name from root, or whole when it isn't under it.
func nameFromRoot(root string, name string) string {
	cleaned := filepath.Clean(name)
	if relative, relativeError := filepath.Rel(root, cleaned); relativeError == nil &&
		relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(relative)
	}
	return cleaned
}
