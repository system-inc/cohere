//go:build unix

package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/git_tree"
)

// wholeTreeJobFixture is a laid tree holding a keyed reader's package, one kept in Tests, and another package, with a
// list naming the two readers and a job over it whose replay store lasts across the jobs the test makes.
type wholeTreeJobFixture struct {
	root, cache           string
	corpus, census, other string
	readers               []wholeTreeReader
	built                 map[string]string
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
		root:   root,
		cache:  test.TempDir(),
		corpus: "example.com/keyed/internal/corpus",
		census: "example.com/keyed/internal/census",
		other:  "example.com/keyed/internal/other",
		readers: []wholeTreeReader{
			{directory: "internal/corpus", keyed: true, judges: []string{"**/*.go"}, environment: []string{"PWD"},
				reason: "a fixture"},
			{directory: "internal/census", reason: "a fixture kept in Tests"},
		},
	}
	fixture.built = map[string]string{fixture.corpus: strings.Repeat("b", 64)}
	return fixture
}

func (fixture *wholeTreeJobFixture) job(test *testing.T) *integrateJobRun {
	// An account stream of its own, since the fixture's tests run in parallel and one stream is safe from one
	// goroutine alone (#nxycmsy).
	return &integrateJobRun{tree: fixture.root, scratch: test.TempDir(), cache: fixture.cache,
		merge: strings.Repeat("1", 40), account: bufio.NewWriter(io.Discard)}
}

func (fixture *wholeTreeJobFixture) packages() []string {
	return []string{fixture.corpus, fixture.census, fixture.other}
}

// build is a build of the readers that says each binary fixture.built names.
func (fixture *wholeTreeJobFixture) build(importPaths []string) (map[string]string, error) {
	built := map[string]string{}
	for _, importPath := range importPaths {
		built[importPath] = fixture.built[importPath]
	}
	return built, nil
}

// walked is the corpus's test log as it walks: from its directory two levels down, the root's listing and a Go file.
func (fixture *wholeTreeJobFixture) walked() map[string][]string {
	return map[string][]string{
		fixture.corpus: {testLogHeader, "getenv PWD", "open ../..", "open ../../top.go"},
		fixture.census: {testLogHeader, "open ../.."},
	}
}

// The integrate job's half of the whole tree readers (#zwaj870): a keyed reader with no pass runs apart, named on the
// script's line with its wrapper written to run the keyed binary; its pass is kept only once its log is proven and the
// job passed; the next job over the same tree and binary skips it; and another binary, which an embedded file or a
// module version go.work picks moves, runs it again. A log its key can't vouch for refuses the job and keeps nothing.
func TestAKeyedReaderRunsApartUntilItsPassIsKept(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	notFailed := func(string) bool { return false }
	first := fixture.job(test)
	kept, due, line, wholeTreeError := first.wholeTree(fixture.readers, fixture.packages(), fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	if !slices.Equal(kept, []string{fixture.census, fixture.other}) || len(due) != 1 || due[0].importPath !=
		fixture.corpus || !strings.Contains(line, "wholeTreeDue='"+fixture.corpus+"'") {
		test.Fatalf("the first job kept %q, ran %v apart, and said %q", kept, due, line)
	}
	wrapper, readError := os.ReadFile(filepath.Join(first.scratch, wholeTreeWrapperName))
	if readError != nil || !strings.Contains(string(wrapper), first.wholeTreeBinaries()+"/") ||
		strings.Contains(string(wrapper), "BINARIES") {
		test.Fatalf("the wrapper reads %q, %v, want it to run the keyed binaries' folder", wrapper, readError)
	}

	refused := fixture.job(test)
	readingADocument := fixture.walked()
	readingADocument[fixture.corpus] = append(readingADocument[fixture.corpus], "open ../../documentation/guide.md")
	if proveError := refused.proveWholeTree(fixture.readers, due, readingADocument, notFailed); proveError == nil ||
		len(refused.wholeTreePasses) != 0 {
		test.Fatalf("a log reading a document it doesn't judge was proven (%v), keeping %d passes", proveError,
			len(refused.wholeTreePasses))
	}
	failing := fixture.job(test)
	if proveError := failing.proveWholeTree(fixture.readers, due, fixture.walked(),
		func(string) bool { return true }); proveError != nil || len(failing.wholeTreePasses) != 0 {
		test.Fatalf("a reader whose test failed was kept: %v, %d passes", proveError, len(failing.wholeTreePasses))
	}
	if proveError := first.proveWholeTree(fixture.readers, due, fixture.walked(), notFailed); proveError != nil {
		test.Fatal(proveError)
	}
	// The job hasn't passed yet, so the next one still finds no pass.
	if _, stillDue, _, stillError := fixture.job(test).wholeTree(fixture.readers, fixture.packages(),
		fixture.build); stillError != nil || len(stillDue) != 1 {
		test.Fatalf("a pass was kept before the job passed: %d due (%v)", len(stillDue), stillError)
	}
	first.keepWholeTreePasses()

	kept, due, line, wholeTreeError = fixture.job(test).wholeTree(fixture.readers, fixture.packages(), fixture.build)
	if wholeTreeError != nil || !slices.Equal(kept, []string{fixture.census, fixture.other}) || len(due) != 0 ||
		line != macBoxWholeTreeLine {
		test.Fatalf("the next job kept %q, ran %v apart and said %q (%v), want the reader skipped", kept, due, line,
			wholeTreeError)
	}
	fixture.built[fixture.corpus] = strings.Repeat("c", 64)
	if _, rebuilt, _, rebuiltError := fixture.job(test).wholeTree(fixture.readers, fixture.packages(),
		fixture.build); rebuiltError != nil || len(rebuilt) != 1 {
		test.Fatalf("another binary over the same tree ran %d apart (%v), want the reader run again", len(rebuilt),
			rebuiltError)
	}
}

// A skip is decided only over a laid tree that is its `HEAD` alone (#zwaj870): with a pass kept, an untracked file, a
// judged one among them, keeps the reader in the module's go test, neither skipped nor run apart.
func TestADirtyLaidTreeBlocksASkip(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	first := fixture.job(test)
	_, due, _, wholeTreeError := first.wholeTree(fixture.readers, fixture.packages(), fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	if proveError := first.proveWholeTree(fixture.readers, due, fixture.walked(),
		func(string) bool { return false }); proveError != nil {
		test.Fatal(proveError)
	}
	first.keepWholeTreePasses()
	writeFixtureFile(test, filepath.Join(fixture.root, "internal", "corpus", "untracked.go"), "package corpus\n")
	kept, due, line, wholeTreeError := fixture.job(test).wholeTree(fixture.readers, fixture.packages(), fixture.build)
	if wholeTreeError != nil || !slices.Contains(kept, fixture.corpus) || len(due) != 0 || line != macBoxWholeTreeLine {
		test.Fatalf("over a dirty tree the job kept %q, ran %v apart, said %q (%v), want the reader in Tests", kept,
			due, line, wholeTreeError)
	}
}

// The list fails closed (#zwaj870): an entry the gate lists no package for is never keyed; a gate of due readers
// alone is refused rather than handing the module's go test no package; and a reader declaring a variable no key here
// reads, one whose judges match nothing, or one whose build failed stays in the module's go test.
func TestTheWholeTreeListFailsClosed(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	stale := append(slices.Clone(fixture.readers), wholeTreeReader{directory: "internal/moved", keyed: true,
		judges: []string{"**/*.go"}, reason: "gone"})
	_, staleDue, _, staleError := fixture.job(test).wholeTree(stale, fixture.packages(), fixture.build)
	if staleError != nil || slices.ContainsFunc(staleDue, func(each dueWholeTreeReader) bool {
		return each.reader.directory == "internal/moved"
	}) {
		test.Errorf("an entry the gate lists no package for was keyed: %v, %v", staleDue, staleError)
	}
	if _, _, _, aloneError := fixture.job(test).wholeTree(fixture.readers[:1], []string{fixture.corpus},
		fixture.build); aloneError == nil {
		test.Error("a gate of due readers alone handed the module's go test no package")
	}
	declaring := slices.Clone(fixture.readers)
	declaring[0].environment = []string{"PWD", "HOME"}
	matchingNothing := slices.Clone(fixture.readers)
	matchingNothing[0].judges = []string{"**/*.go", "nowhere/**"}
	for name, case_ := range map[string]struct {
		readers []wholeTreeReader
		build   func([]string) (map[string]string, error)
	}{
		"a variable no key reads": {declaring, fixture.build},
		"judges matching nothing": {matchingNothing, fixture.build},
		"a build that failed": {fixture.readers, func([]string) (map[string]string, error) {
			return nil, errors.New("the build failed")
		}},
	} {
		kept, due, _, keptError := fixture.job(test).wholeTree(case_.readers, fixture.packages(), case_.build)
		if keptError != nil || !slices.Contains(kept, fixture.corpus) || len(due) != 0 {
			test.Errorf("%s: kept %q, ran %v apart (%v), want the reader in the module's go test", name, kept, due,
				keptError)
		}
	}
}

// A submodule is asked its own status, its ignored files included, since the superproject's never reports an ignored
// file inside one, and its `HEAD`, which must be its gitlink's commit, since one laid as files alone answers for the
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
	_, due, _, wholeTreeError := first.wholeTree(fixture.readers, fixture.packages(), fixture.build)
	if wholeTreeError != nil || len(due) != 1 {
		test.Fatalf("the first job ran %v apart (%v), want the corpus", due, wholeTreeError)
	}
	if !slices.Equal(first.wholeTreeTaken, []string{fixture.corpus}) {
		test.Errorf("a reader run apart noted %q for the why record, want the corpus alone", first.wholeTreeTaken)
	}
	if proveError := first.proveWholeTree(fixture.readers, due, fixture.walked(),
		func(string) bool { return false }); proveError != nil {
		test.Fatal(proveError)
	}
	first.keepWholeTreePasses()
	skipping := fixture.job(test)
	if _, skippedDue, _, skipError := skipping.wholeTree(fixture.readers, fixture.packages(),
		fixture.build); skipError != nil || len(skippedDue) != 0 {
		test.Fatalf("the next job ran %v apart (%v), want the reader skipped", skippedDue, skipError)
	}
	if !slices.Equal(skipping.wholeTreeTaken, []string{fixture.corpus}) {
		test.Errorf("a skipped reader noted %q for the why record, want the corpus alone", skipping.wholeTreeTaken)
	}
}
