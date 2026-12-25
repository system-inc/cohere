//go:build unix

package main

import (
	"bufio"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/testing/test_log"
	"github.com/system-inc/steward-go/source/gotest"
)

// wholeTreeJobFixture is a tree the test writes, holding a keyed reader's package, one kept in Tests, and another
// package, with a list naming the two readers and a job over it whose replay store, in the runner's steward folder,
// steward, lasts across the jobs the test makes.
type wholeTreeJobFixture struct {
	root, steward         string
	corpus, census, other string
	readers               []whole_tree_readers.Reader
	built, raceBuilt      map[string]string
}

func newWholeTreeJobFixture(test *testing.T) *wholeTreeJobFixture {
	test.Helper()
	root, _ := committedTree(test, map[string]string{
		"go.mod":                         "module example.com/keyed\n\ngo 1.27\n",
		"top.go":                         "package top\n",
		"documentation/guide.md":         "# guide\n",
		"internal/corpus/corpus_test.go": "package corpus\n",
		"internal/census/census_test.go": "package census\n",
		"internal/other/other_test.go":   "package other\n",
	})
	fixture := &wholeTreeJobFixture{
		root:    root,
		steward: test.TempDir(),
		corpus:  "example.com/keyed/internal/corpus",
		census:  "example.com/keyed/internal/census",
		other:   "example.com/keyed/internal/other",
		readers: []whole_tree_readers.Reader{
			{Directory: "internal/corpus", Keyed: true, Judges: []string{"**/*.go"}, Environment: []string{"PWD"},
				Reason: "a fixture"},
			{Directory: "internal/census", Reason: "a fixture kept in Tests"},
		},
	}
	fixture.built = map[string]string{fixture.corpus: strings.Repeat("b", 64)}
	fixture.raceBuilt = map[string]string{fixture.corpus: strings.Repeat("d", 64)}
	return fixture
}

func (fixture *wholeTreeJobFixture) job(test *testing.T) *integrateJobRun {
	// An account stream of its own, since the fixture's tests run in parallel and one stream is safe from one
	// goroutine alone (#nxycmsy).
	job := &integrateJobRun{tree: fixture.root, scratch: test.TempDir(), steward: fixture.steward,
		merge: strings.Repeat("1", 40), account: bufio.NewWriter(io.Discard), errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	job.readers.host = "26B131"
	return job
}

func (fixture *wholeTreeJobFixture) packages() []string {
	return []string{fixture.corpus, fixture.census, fixture.other}
}

// build is a build of the readers that says each binary fixture.built names, and each -race binary
// fixture.raceBuilt names.
func (fixture *wholeTreeJobFixture) build(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
	built := wholeTreeBuilt{plain: map[string]string{}, race: map[string]string{}}
	for _, importPath := range importPaths {
		built.plain[importPath] = fixture.built[importPath]
	}
	for _, importPath := range raceImportPaths {
		built.race[importPath] = fixture.raceBuilt[importPath]
	}
	return built, nil
}

// walked is the corpus's test log as it walks: from its directory two levels down, the root's listing and a Go file,
// and the end a whole log has (test_log.End).
func (fixture *wholeTreeJobFixture) walked() map[string][]string {
	return map[string][]string{
		fixture.corpus: {gotest.LogHeaderLine, "getenv PWD", "open ../..", "open ../../top.go", test_log.EndLine},
		fixture.census: {gotest.LogHeaderLine, "open ../..", test_log.EndLine},
	}
}

// The integrate job's half of the whole tree readers (#zwaj870): a keyed reader with no pass runs apart, named on the
// script's line with its wrapper written to run the keyed binary; its pass is kept only once its log is proven and the
// job passed; the next job over the same tree and binary skips it; and another binary, which an embedded file or a
// module version go.work picks moves, runs it again. A log its key can't vouch for refuses the job and keeps nothing.
func TestAKeyedReaderRunsApartUntilItsPassIsKept(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	first := fixture.job(test)
	kept, due, fallbacks, wholeTreeError := first.readers.plan(fixture.readers, fixture.packages(), nil,
		fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	line := wholeTreeScriptLine(first.readers, due)
	if !slices.Equal(kept, []string{fixture.census, fixture.other}) || len(due) != 1 || due[0].importPath !=
		fixture.corpus || len(fallbacks) != 0 || !strings.Contains(line, "wholeTreeDue='"+fixture.corpus+"'") {
		test.Fatalf("the first job kept %q, ran %v apart, fell back on %v, and said %q", kept, due, fallbacks, line)
	}
	// The keyed reader is the one the Tests step counts (writeUncontrolledCounts), and the one kept in Tests isn't.
	if keyed := slices.Sorted(maps.Keys(first.readers.keyed)); !slices.Equal(keyed, []string{fixture.corpus}) {
		test.Fatalf("the first job keyed %q, want the corpus alone", keyed)
	}
	wrapper, readError := os.ReadFile(filepath.Join(first.scratch, wholeTreeWrapperName))
	if readError != nil || !strings.Contains(string(wrapper), first.readers.wholeTreeBinaries()+"/") ||
		strings.Contains(string(wrapper), "BINARIES") {
		test.Fatalf("the wrapper reads %q, %v, want it to run the keyed binaries' folder", wrapper, readError)
	}

	refused := fixture.job(test)
	readingADocument := fixture.walked()
	readingADocument[fixture.corpus] = append(readingADocument[fixture.corpus], "open ../../documentation/guide.md")
	if proveError := refused.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: readingADocument,
			ends: passedEnds(due)}); proveError == nil || len(refused.readers.passes) != 0 {
		test.Fatalf("a log reading a document it doesn't judge was proven (%v), keeping %d passes", proveError,
			len(refused.readers.passes))
	}
	failing := fixture.job(test)
	if proveError := failing.proveWholeTree(fixture.readers, due, wholeTreeRunsRead{reads: fixture.walked(),
		failed: []string{fixture.corpus},
		ends:   passedEnds(due)}); proveError != nil || len(failing.readers.passes) != 0 {
		test.Fatalf("a reader whose test failed was kept: %v, %d passes", proveError, len(failing.readers.passes))
	}
	if proveError := first.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: fixture.walked(), ends: passedEnds(due)}); proveError != nil {
		test.Fatal(proveError)
	}
	// The job hasn't passed yet, so the next one still finds no pass.
	if _, stillDue, _, stillError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), nil,
		fixture.build); stillError != nil || len(stillDue) != 1 {
		test.Fatalf("a pass was kept before the job passed: %d due (%v)", len(stillDue), stillError)
	}
	first.readers.keepWholeTreePasses()

	skipping := fixture.job(test)
	kept, due, _, wholeTreeError = skipping.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	line = wholeTreeScriptLine(skipping.readers, due)
	if wholeTreeError != nil || !slices.Equal(kept, []string{fixture.census, fixture.other}) || len(due) != 0 ||
		line != macBoxWholeTreeLine {
		test.Fatalf("the next job kept %q, ran %v apart and said %q (%v), want the reader skipped", kept, due, line,
			wholeTreeError)
	}
	fixture.built[fixture.corpus] = strings.Repeat("c", 64)
	if _, rebuilt, _, rebuiltError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), nil,
		fixture.build); rebuiltError != nil || len(rebuilt) != 1 {
		test.Fatalf("another binary over the same tree ran %d apart (%v), want the reader run again", len(rebuilt),
			rebuiltError)
	}
}

// A skip is decided only over a copied tree that is its `HEAD` alone (#zwaj870): with a pass kept, an untracked file, a
// judged one among them, keeps the reader in the module's go test, neither skipped nor run apart.
func TestADirtyCopiedTreeBlocksASkip(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	first := fixture.job(test)
	_, due, _, wholeTreeError := first.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	if proveError := first.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: fixture.walked(), ends: passedEnds(due)}); proveError != nil {
		test.Fatal(proveError)
	}
	first.readers.keepWholeTreePasses()
	writeFixtureFile(test, filepath.Join(fixture.root, "internal", "corpus", "untracked.go"), "package corpus\n")
	kept, due, fallbacks, wholeTreeError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), nil,
		fixture.build)
	if wholeTreeError != nil || !slices.Contains(kept, fixture.corpus) || len(due) != 0 || len(fallbacks) != 1 ||
		fallbacks[0].directory != "internal/corpus" || fallbacks[0].token != "" ||
		!strings.HasPrefix(fallbacks[0].why, "the copy isn't its `HEAD` alone") {
		test.Fatalf("over a dirty tree the job kept %q, ran %v apart, fell back on %v (%v), want the reader in Tests",
			kept, due, fallbacks, wholeTreeError)
	}
}

// The list fails closed (#zwaj870): an entry the gate lists no package for is never keyed; a gate of due readers
// alone is refused rather than handing the module's go test no package; and a reader declaring a variable no key here
// reads, one whose judges match nothing, or one whose build failed stays in the module's go test.
func TestTheWholeTreeListFailsClosed(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	stale := append(slices.Clone(fixture.readers), whole_tree_readers.Reader{Directory: "internal/moved", Keyed: true,
		Judges: []string{"**/*.go"}, Reason: "gone"})
	staleJob := fixture.job(test)
	_, staleDue, _, staleError := staleJob.readers.plan(stale, fixture.packages(), nil, fixture.build)
	if staleError != nil || slices.ContainsFunc(staleDue, func(each dueWholeTreeReader) bool {
		return each.reader.Directory == "internal/moved"
	}) {
		test.Errorf("an entry the gate lists no package for was keyed: %v, %v", staleDue, staleError)
	}
	// Each is noted, for steward whole-tree to say it judged nothing of them, and so is the reader with no key.
	if !slices.Equal(staleJob.readers.unlisted, []string{"internal/moved"}) ||
		!slices.Equal(staleJob.readers.unkeyed, []string{"internal/census"}) {
		test.Errorf("the job noted %q unlisted and %q unkeyed, want internal/moved and internal/census",
			staleJob.readers.unlisted, staleJob.readers.unkeyed)
	}
	// Refused before plan writes anything for the due readers or says any runs apart, as the integrate job did before
	// its stage had a type of its own.
	alone := fixture.job(test)
	said := []string{}
	alone.readers.account = func(line string) { said = append(said, line) }
	_, aloneDue, _, aloneError := alone.readers.plan(fixture.readers[:1], []string{fixture.corpus}, nil,
		fixture.build)
	if aloneError == nil || !strings.Contains(aloneError.Error(), "every package the gate lists is a whole tree "+
		"reader") || len(aloneDue) != 0 {
		test.Errorf("a gate of due readers alone ran %v apart (%v), want it refused", aloneDue, aloneError)
	}
	if _, statError := os.Stat(alone.readers.wholeTreeWrapperPath(false)); statError == nil {
		test.Error("a gate of due readers alone had its wrapper written before it was refused")
	}
	if slices.ContainsFunc(said, func(line string) bool { return strings.Contains(line, "runs apart") }) {
		test.Errorf("a gate of due readers alone said a reader runs apart before it was refused:\n%s",
			strings.Join(said, "\n"))
	}
	// steward whole-tree's stage runs no module beside its readers, so a gate of due readers alone is its to run.
	command := fixture.job(test)
	command.readers.moduleRun = false
	if _, commandDue, _, commandError := command.readers.plan(fixture.readers[:1], []string{fixture.corpus}, nil,
		fixture.build); commandError != nil || len(commandDue) != 1 {
		test.Errorf("with no module run a gate of a due reader alone ran %v apart (%v), want the reader due",
			commandDue, commandError)
	}
	declaring := slices.Clone(fixture.readers)
	declaring[0].Environment = []string{"PWD", "HOME"}
	matchingNothing := slices.Clone(fixture.readers)
	matchingNothing[0].Judges = []string{"**/*.go", "nowhere/**"}
	// Each case's reader falls back for its plain run and for its one race token, each named with the same reason.
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	for name, case_ := range map[string]struct {
		readers []whole_tree_readers.Reader
		build   func([]string, []string) (wholeTreeBuilt, error)
		why     string
	}{
		"a variable no key reads": {declaring, fixture.build, "it starts go or reads a variable of the build's " +
			"environment"},
		"judges matching nothing": {matchingNothing, fixture.build, "nowhere/**"},
		"a build that failed": {fixture.readers, func([]string, []string) (wholeTreeBuilt, error) {
			return wholeTreeBuilt{}, errors.New("the build failed")
		}, "their binaries didn't build: the build failed"},
	} {
		kept, due, fallbacks, keptError := fixture.job(test).readers.plan(case_.readers, fixture.packages(),
			[]string{token}, case_.build)
		if keptError != nil || !slices.Contains(kept, fixture.corpus) || len(due) != 0 {
			test.Errorf("%s: kept %q, ran %v apart (%v), want the reader in the module's go test", name, kept, due,
				keptError)
		}
		if len(fallbacks) != 2 || fallbacks[0].directory != "internal/corpus" || fallbacks[0].token != "" ||
			fallbacks[1].directory != "internal/corpus" || fallbacks[1].token != token ||
			!strings.Contains(fallbacks[0].why, case_.why) || fallbacks[1].why != fallbacks[0].why {
			test.Errorf("%s: fell back on %v, want the corpus's plain run and its -race run, each saying %q", name,
				fallbacks, case_.why)
		}
	}
}

// A proof that errs on the plain runs still proves the -race runs, the two joined, as the job proved them before its
// stage had a type of its own: the plain run's go.sum, which its listing names, can't be read, and the -race run's
// missing log is still said and held unproven.
func TestAPlainRunsProofErrorStillProvesTheRaceRuns(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.root, _ = committedTree(test, map[string]string{
		"go.mod":                         "module example.com/keyed\n\ngo 1.27\n",
		"go.sum":                         "",
		"top.go":                         "package top\n",
		"internal/corpus/corpus_test.go": "package corpus\n",
		"internal/census/census_test.go": "package census\n",
		"internal/other/other_test.go":   "package other\n",
	})
	fixture.readers[0].StartsGo = "a fixture that lists its packages"
	fixture.readers[0].Judges = []string{"**/*.go", "go.sum"}
	// Gone from the copy, which its `HEAD` still names, so the plain run's proof can't read it.
	if removeError := os.Remove(filepath.Join(fixture.root, "go.sum")); removeError != nil {
		test.Fatal(removeError)
	}
	job := fixture.job(test)
	said := []string{}
	job.readers.account = func(line string) { said = append(said, line) }
	plain := dueWholeTreeReader{reader: fixture.readers[0], importPath: fixture.corpus, key: strings.Repeat("a", 64)}
	race := plain
	race.race, race.token = true, "./internal/corpus"
	proveError := job.proveWholeTree(fixture.readers, []dueWholeTreeReader{plain, race},
		wholeTreeRunsRead{reads: fixture.walked()})
	if proveError == nil || !strings.Contains(proveError.Error(), "go.sum") {
		test.Errorf("the plain run's proof read %v, want the go.sum it couldn't read", proveError)
	}
	if !slices.Contains(said, "whole tree internal/corpus -race left no test log, so no pass of it is kept") ||
		!slices.ContainsFunc(job.readers.unproven, func(refusal string) bool {
			return strings.HasPrefix(refusal, "internal/corpus -race left no test log")
		}) {
		test.Errorf("the -race run wasn't proven after the plain run's proof erred: said\n%s\nunproven %q",
			strings.Join(said, "\n"), job.readers.unproven)
	}
}

// A submodule is asked its own status, its ignored files included, since the superproject's never reports an ignored
// file inside one, and its `HEAD`, which must be its gitlink's commit, since one copied as files alone answers for the
// superproject and judgedModulePins couldn't read its go.sum files (#a7n5308, #tbhxvrw). A submodule that is its own
// repository at its pin and says nothing keeps the readers keyable; one holding an ignored file, at another commit, or
// whose git fails, keeps them in Tests and is named. Only gitlinks are asked, so a file or a directory of the tree
// starts no git.
func TestASubmoduleHoldingAnIgnoredFileBlocksASkip(test *testing.T) {
	test.Parallel()
	listing := &treeListing{
		modes: map[string]git_tree.Mode{
			"go.mod":     git_tree.ModeRegular,
			"internal":   git_tree.ModeTree,
			"TypeScript": git_tree.ModeGitlink,
			"vendor/lib": git_tree.ModeGitlink,
		},
		objects: map[string]string{"TypeScript": "pinned", "vendor/lib": "library"},
	}
	status := []string{"status", "--porcelain", "--ignored", "--untracked-files=all"}
	typeScript, library := filepath.Join("/tree", "TypeScript"), filepath.Join("/tree", "vendor", "lib")
	// The submodules are asked in path order, and the first that refuses ends the asking, so each case records what
	// is asked of it and nothing past it: recordedGit fails an answer never asked.
	clean := map[string]gitAnswer{
		gitCallKey(typeScript, "rev-parse", "HEAD"): {output: "pinned"},
		gitCallKey(typeScript, status...):           {},
		gitCallKey(library, "rev-parse", "HEAD"):    {output: "library"},
		gitCallKey(library, status...):              {},
	}
	if why := submodulesNotClean(recordedGit(test, clean), "/tree", listing); why != "" {
		test.Errorf("clean submodules at their pins read as %q", why)
	}
	for name, answers := range map[string]map[string]gitAnswer{
		"an ignored file": {
			gitCallKey(typeScript, "rev-parse", "HEAD"): {output: "pinned"},
			gitCallKey(typeScript, status...):           {output: "!! tsc/built/out.js"},
		},
		"a failed status": {
			gitCallKey(typeScript, "rev-parse", "HEAD"): {output: "pinned"},
			gitCallKey(typeScript, status...):           {exit: 128},
		},
		"the superproject's commit as its HEAD": {
			gitCallKey(typeScript, "rev-parse", "HEAD"): {output: "superproject"},
		},
		"no HEAD it can read": {gitCallKey(typeScript, "rev-parse", "HEAD"): {exit: 128}},
	} {
		why := submodulesNotClean(recordedGit(test, answers), "/tree", listing)
		if !strings.Contains(why, "the submodule TypeScript") {
			test.Errorf("a submodule with %s read as %q, want it named", name, why)
		}
	}
}

// Every keyed reader the job takes out of the module's go test is noted for the why record, whether it runs apart or is
// skipped (#24pasb6): the record listed only the module's packages, so no reader was ever in the last job's record,
// and each that ran apart read "its test binary is new since the last job" on every job (J-x4ca4ts, J-hj3jhqf). A
// package left in the module's go test is never noted, since the record lists it already.
func TestTheWhyRecordListsTheReadersTakenOutOfTheModulesRun(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	first := fixture.job(test)
	_, due, _, wholeTreeError := first.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil || len(due) != 1 {
		test.Fatalf("the first job ran %v apart (%v), want the corpus", due, wholeTreeError)
	}
	if !slices.Equal(first.readers.taken, []string{fixture.corpus}) {
		test.Errorf("a reader run apart noted %q for the why record, want the corpus alone", first.readers.taken)
	}
	if proveError := first.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: fixture.walked(), ends: passedEnds(due)}); proveError != nil {
		test.Fatal(proveError)
	}
	first.readers.keepWholeTreePasses()
	skipping := fixture.job(test)
	if _, skippedDue, _, skipError := skipping.readers.plan(fixture.readers, fixture.packages(), nil,
		fixture.build); skipError != nil || len(skippedDue) != 0 {
		test.Fatalf("the next job ran %v apart (%v), want the reader skipped", skippedDue, skipError)
	}
	if !slices.Equal(skipping.readers.taken, []string{fixture.corpus}) {
		test.Errorf("a skipped reader noted %q for the why record, want the corpus alone", skipping.readers.taken)
	}
}

// passedEnds is the ends of a run in which each of due passed, none of its tests skipped, as a whole tree run that
// printed every end reads (wholeTreeEndsOf).
func passedEnds(due []dueWholeTreeReader) wholeTreeEnds {
	ends := wholeTreeEnds{plain: map[string]string{}, race: map[string]string{}}
	for _, each := range due {
		if each.race {
			ends.race[each.importPath] = "pass"
		} else {
			ends.plain[each.importPath] = "pass"
		}
	}
	return ends
}

// A keyed reader's -race run is keyed the same way (#24pasb6): the race token of a reader with no pass comes out of the
// -race run's tokens and runs apart under -race through the -race wrapper, beside the plain run it is keyed apart from;
// its pass is kept only once its -race log is proven and the job passed; the next job over the same tree skips it; and
// another -race binary, or another run pattern, runs it again. A log its -race key can't vouch for refuses the job.
func TestAKeyedReadersRaceRunRunsApartUntilItsPassIsKept(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	races := []string{token, "./internal/other"}
	// proveRaces is job's proof of due's -race runs alone, from raceReads, the -race parts' logs, with raceFailed the
	// packages whose -race test failed: its plain runs left no log here, which refuses nothing.
	proveRaces := func(job *integrateJobRun, due []dueWholeTreeReader, raceReads map[string][]string,
		raceFailed []string) error {
		raceRefusals, proveError := job.readers.proveRaces(due, wholeTreeRunsRead{raceReads: raceReads,
			raceFailed: raceFailed, ends: passedEnds(due)})
		return errors.Join(proveError, refusalsError(raceRefusals))
	}
	first := fixture.job(test)
	kept, due, _, wholeTreeError := first.readers.plan(fixture.readers, fixture.packages(), races, fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	line := wholeTreeScriptLine(first.readers, due)
	if !slices.Equal(kept, []string{fixture.census, fixture.other}) || len(due) != 2 || due[0].race ||
		!due[1].race || due[1].token != token || due[1].importPath != fixture.corpus {
		test.Fatalf("the first job kept %q and ran %v apart, want the corpus's plain run and its -race run", kept, due)
	}
	if !slices.Equal(first.readers.racesTaken, []string{token}) || !slices.Equal(dueRaceTokens(due), []string{token}) {
		test.Errorf("the job took %q out of the -race run and ran %q apart, want the corpus's token alone",
			first.readers.racesTaken, dueRaceTokens(due))
	}
	if !strings.Contains(line, "wholeTreeRaceDue='"+token+"'") || !strings.Contains(line, "wholeTreeRaceExec='") {
		test.Errorf("the script's line says %q, want the due -race token and its wrapper", line)
	}
	wrapper, readError := os.ReadFile(filepath.Join(first.scratch, wholeTreeRaceWrapperName))
	if readError != nil || !strings.Contains(string(wrapper), first.readers.wholeTreeBinaries()+"/") ||
		!strings.Contains(string(wrapper), wholeTreeRaceBinarySuffix+`"`) ||
		strings.Contains(string(wrapper), "BINARIES") {
		test.Fatalf("the -race wrapper reads %q, %v, want it to run the keyed -race binaries", wrapper, readError)
	}

	refused := fixture.job(test)
	readingADocument := fixture.walked()
	readingADocument[fixture.corpus] = append(readingADocument[fixture.corpus], "open ../../documentation/guide.md")
	if proveError := proveRaces(refused, due, readingADocument, nil); proveError == nil ||
		len(refused.readers.passes) != 0 {
		test.Fatalf("a -race log reading a document it doesn't judge was proven (%v), keeping %d passes", proveError,
			len(refused.readers.passes))
	}
	failing := fixture.job(test)
	if proveError := proveRaces(failing, due, fixture.walked(), []string{fixture.corpus}); proveError != nil ||
		len(failing.readers.passes) != 0 {
		test.Fatalf("a reader whose -race test failed was kept: %v, %d passes", proveError,
			len(failing.readers.passes))
	}
	silent := fixture.job(test)
	if proveError := proveRaces(silent, due, nil, nil); proveError != nil || len(silent.readers.passes) != 0 {
		test.Fatalf("a reader whose -race run left no log was kept: %v, %d passes", proveError,
			len(silent.readers.passes))
	}
	if proveError := proveRaces(first, due, fixture.walked(), nil); proveError != nil {
		test.Fatal(proveError)
	}
	if len(first.readers.passes) != 1 || !first.readers.passes[0].race {
		test.Fatalf("the -race proof kept %v, want the -race run's pass alone", first.readers.passes)
	}
	// The job hasn't passed yet, so the next one still finds no pass.
	if _, stillDue, _, stillError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), races,
		fixture.build); stillError != nil || len(dueRaceTokens(stillDue)) != 1 {
		test.Fatalf("a pass was kept before the job passed: %d due (%v)", len(stillDue), stillError)
	}
	first.readers.keepWholeTreePasses()

	skipping := fixture.job(test)
	_, due, _, wholeTreeError = skipping.readers.plan(fixture.readers, fixture.packages(), races, fixture.build)
	if wholeTreeError != nil || len(dueRaceTokens(due)) != 0 || len(due) != 1 || due[0].race {
		test.Fatalf("the next job ran %v apart (%v), want only the plain run, whose pass wasn't kept", due,
			wholeTreeError)
	}
	if !slices.Equal(skipping.readers.racesTaken, []string{token}) {
		test.Errorf("a skipped -race run noted %q for the why record, want its token", skipping.readers.racesTaken)
	}
	fixture.raceBuilt[fixture.corpus] = strings.Repeat("e", 64)
	if _, rebuilt, _, rebuiltError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), races,
		fixture.build); rebuiltError != nil || len(dueRaceTokens(rebuilt)) != 1 {
		test.Fatalf("another -race binary over the same tree ran %v apart (%v), want the -race run again", rebuilt,
			rebuiltError)
	}
	fixture.raceBuilt[fixture.corpus] = strings.Repeat("d", 64)
	other := []string{"./internal/corpus" + raceRunSeparator + "^TestAnotherWalk$"}
	if _, rerun, _, rerunError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), other,
		fixture.build); rerunError != nil || len(dueRaceTokens(rerun)) != 1 {
		test.Fatalf("another run pattern ran %v apart (%v), want the -race run again", rerun, rerunError)
	}
}

// A -race binary the build didn't say leaves the reader's token in the -race run, which runs it as before, and says so
// (#24pasb6): its key would read no binary.
func TestAReadersRaceRunWithNoRaceBinaryStaysInTheRaceRun(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.raceBuilt = map[string]string{}
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	job := fixture.job(test)
	_, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), []string{token}, fixture.build)
	if wholeTreeError != nil || len(dueRaceTokens(due)) != 0 || len(job.readers.racesTaken) != 0 {
		test.Fatalf("a -race run with no binary ran %v apart, took %q (%v), want its token left in the -race run", due,
			job.readers.racesTaken, wholeTreeError)
	}
}

// A reader's -race run is proven by the logs of the -race parts, and its plain run by those of the plain parts
// (#24pasb6): the two never read each other's, since each is held to its own key.
func TestTheRaceLogsAreThoseOfTheRacePartsAlone(test *testing.T) {
	test.Parallel()
	output := []byte(`{"Action":"build-output","Output":"WORK=/work/go-build1\n"}` + "\n" +
		boxStepMarker + "tests 1\n" + boxRaceMarker + "\n" +
		`{"Action":"build-output","Output":"WORK=/work/go-build2\n"}` + "\n" + boxStepMarker + "whole-tree-race 1\n")
	reads := map[string]map[string][]string{
		"go-build1": {"example.com/a": {"plain"}},
		"go-build2": {"example.com/a": {"race"}},
	}
	tests := scriptTestsRun(output)
	plain, plainError := logsOfRunParts(tests.parts, tests.unread, reads, false)
	raced, racedError := logsOfRunParts(tests.parts, tests.unread, reads, true)
	if plainError != nil || racedError != nil || !slices.Equal(plain["example.com/a"], []string{"plain"}) ||
		!slices.Equal(raced["example.com/a"], []string{"race"}) {
		test.Errorf("the plain logs read %v (%v) and the -race logs %v (%v), want one part's each", plain, plainError,
			raced, racedError)
	}
}

// The -race tokens left to the gate's -race run are its tokens without the ones plan keyed (#24pasb6), in their
// order: a keyed token runs only apart, and every other token still runs, so none runs twice and none runs nowhere.
func TestTheRaceRunKeepsEveryTokenButTheKeyedOnes(test *testing.T) {
	test.Parallel()
	races := []string{"./internal/edit", "./internal/go_language/load@^(TestA)$", "./internal/go_language@AtOnce"}
	if left := racesLeft(races, []string{"./internal/go_language/load@^(TestA)$"}); !slices.Equal(left,
		[]string{"./internal/edit", "./internal/go_language@AtOnce"}) {
		test.Errorf("with load's token keyed the -race run keeps %q", left)
	}
	if left := racesLeft(races, nil); !slices.Equal(left, races) {
		test.Errorf("with nothing keyed the -race run keeps %q, want every token", left)
	}
}

// A tests' run that ended short of its verdict refuses the job for its own reason, said before the whole tree readers
// are proven (J-fpkbs48): what it never reached left the readers' proof nothing that speaks of the change, so the
// proof's refusal would stand in the run's place and hide it. Here the run passes its plain part, then dies of a full
// disk with no test failing, and the one test log it left opens the repository's root from a package the list
// doesn't name, which the readers' proof refuses on its own.
func TestARunThatEndedShortIsRefusedForItsOwnReasonBeforeTheReadersAreProven(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply(
		"tests.run",
		boxModulesMarker+"the box's installed modules at /opt/loom-tools/gomod-cohere, offline\n"+
			boxMarker+"COMMIT on "+runtime.GOOS+"/"+runtime.GOARCH+"\n"+
			`{"ImportPath":"","Action":"build-output","Output":"WORK=/stand-in/go-build1\n"}`+"\n"+
			`{"Action":"pass","Package":"example.com/fixture/alpha","Elapsed":1}`+"\n"+
			"write error: No space left on device\n",
	)
	fixture.reply("tests.exit", "1")
	work := filepath.Join(fixture.replies, "tests.work", "go-build1", "b001")
	writeFixtureFile(test, filepath.Join(work, "importcfg.link"),
		"packagefile example.com/fixture/alpha.test=/cache/x-d\n")
	writeFixtureFile(test, filepath.Join(work, "testlog.txt"), "# test log\nopen ..\n")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and nothing integrated:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	want := "steward: no verdict from " + integrateJobBox() + "'s own run, so nothing integrates: " +
		integrateJobBox() + "'s run ended exit status 1 with no test failing (write error: No space left on device"
	if !strings.Contains(ran.errors, want) {
		test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
	}
	if strings.Contains(ran.errors, "the whole tree readers and the list disagree") {
		test.Errorf("the integrate job blamed the whole tree readers for a run that ended short:\n%s", ran.errors)
	}
}

// A red run's failures are said, each failing test with its output as verdictLine says them on any red, before the
// whole tree readers' refusal, which is said after them (J-9rpd52j): under the runner's go-test verb the
// test jobs run one after another, so a red in Tests stops the whole-tree job before it starts, its gated tests never
// run, and the readers' refusal of that ended the job with eight packages named failed and none of their output said.
// Here a test fails with its own words, and the one test log the run left opens the repository's root from a package
// the list doesn't name, which the readers' proof refuses on its own.
func TestARedRunsFailuresAreSaidBeforeTheReadersRefusal(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	failing := `{"Action":"output","Package":"example.com/fixture/alpha","Test":"TestAlpha","Output":` +
		`"    alpha_test.go:9: export data version 5 is greater than maximum supported version 4\n"}` + "\n"
	fixture.reply(
		"tests.run",
		boxModulesMarker+"the box's installed modules at /opt/loom-tools/gomod-cohere, offline\n"+
			boxMarker+"COMMIT on "+runtime.GOOS+"/"+runtime.GOARCH+"\n"+
			`{"ImportPath":"","Action":"build-output","Output":"WORK=/stand-in/go-build1\n"}`+"\n"+failing+
			`{"Action":"fail","Package":"example.com/fixture/alpha","Test":"TestAlpha","Elapsed":0.1}`+"\n"+
			`{"Action":"output","Package":"example.com/fixture/alpha","Output":"FAIL\n"}`+"\n"+
			`{"Action":"fail","Package":"example.com/fixture/alpha","Elapsed":0.2}`+"\n",
	)
	fixture.reply("tests.exit", "1")
	work := filepath.Join(fixture.replies, "tests.work", "go-build1", "b001")
	writeFixtureFile(test, filepath.Join(work, "importcfg.link"),
		"packagefile example.com/fixture/alpha.test=/cache/x-d\n")
	writeFixtureFile(test, filepath.Join(work, "testlog.txt"), "# test log\nopen ..\n")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and nothing integrated:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	failed := strings.Index(ran.errors, "steward: "+integrateJobBox()+"'s tests on "+runtime.GOOS+"/"+runtime.GOARCH+
		" failed, so nothing landed:\n  example.com/fixture/alpha TestAlpha\n    "+
		"    alpha_test.go:9: export data version 5 is greater than maximum supported version 4\n")
	refused := strings.Index(ran.errors, "steward: the whole tree readers and the list disagree")
	if failed < 0 || refused < failed {
		test.Errorf("the integrate job said its failing test at %d and the readers' refusal at %d, want the test's "+
			"output said, then the refusal:\n%s", failed, refused, ran.errors)
	}
}

// The integrate job holds each test package that ran to the list by its own test log, in the plain parts and the
// -race parts alike (#z15hs2d): alpha, whose log stats the copied tree's root from its own directory as `..`, refuses
// the landing, named with its read and the cure, whichever part read it; and the driver, which ran and left no log in
// its work directory, refuses nothing.
func TestAnIntegrateJobRefusesATestThatReadsTheRoot(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name              string
		plainLog, raceLog string
	}{
		{"a read in a plain part", "stat go.mod\nstat ..\n", "stat go.mod\n"},
		{"a read in a -race part", "stat go.mod\n", "stat go.mod\nstat ..\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture, kept := newPartsFixture(test)
			fixture.reply("tests.run", partsRun("", partsWork("go-build3")+"\n"+partsPassed(partsAlpha, false)+"\n"+
				partsPassed(partsCommand, false)))
			fixture.plantLog("go-build1", partsAlpha, row.plainLog)
			fixture.plantLog("go-build3", partsAlpha, row.raceLog)
			job := fixture.integrateJob(fixture.merged(), keptSettings(kept)...)
			if job.exit == 0 {
				test.Fatalf("an integrate job whose test stats the repository's root integrated:\n%s", job.errors)
			}
			refusal := ""
			for line := range strings.SplitSeq(job.errors, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), partsAlpha+" reads `stat ") {
					refusal = strings.TrimSpace(line)
				}
			}
			if !strings.Contains(job.errors, "steward: the whole tree readers and the list disagree, so nothing "+
				"integrates") || !strings.HasSuffix(refusal, ", the log's stat ..`: "+rootReadCure) {
				test.Errorf("the job's refusal doesn't name alpha's read of the root and the cure:\n%s", job.errors)
			}
			if strings.Contains(job.errors, partsCommand+" reads `") {
				test.Errorf("the driver, which left no log, was refused:\n%s", job.errors)
			}
		})
	}
}
