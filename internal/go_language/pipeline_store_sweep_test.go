package go_language

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/contract"
)

// deadStoreFiles is how many files plantDeadStore gives the executable a sweep removes.
const deadStoreFiles = 3

// plantDeadStore gives the project at root's findings store the entries of three other executables, two marked used
// now, which a sweep keeps, and one a day ago, which it removes, and returns that one's directory.
func plantDeadStore(test *testing.T, root string) string {
	test.Helper()
	for _, executable := range []string{"kept 0", "kept 1", "dead"} {
		store := cache.Open(filepath.Join(root, ".cache", "cohere"), executable, nil)
		for _, key := range []cache.Key{{0x01}, {0x02}} {
			if putError := store.Put(key, []byte("an entry")); putError != nil {
				test.Fatal(putError)
			}
		}
		if markError := store.MarkIdentityUsed(); markError != nil {
			test.Fatal(markError)
		}
	}
	dead := identityStoreDirectory(root, "dead")
	aDayAgo := time.Now().Add(-24 * time.Hour)
	if timesError := os.Chtimes(filepath.Join(dead, "used"), aDayAgo, aDayAgo); timesError != nil {
		test.Fatal(timesError)
	}
	return dead
}

// isThere reports whether something is at path.
func isThere(path string) bool {
	_, statError := os.Lstat(path)
	return statError == nil
}

// summaryRecordOf is the summary record of stream, failing when it has none.
func summaryRecordOf(test *testing.T, stream string) contract.SummaryRecord {
	test.Helper()
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"summary"`) {
			continue
		}
		var summary contract.SummaryRecord
		if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
			test.Fatal(decodeError)
		}
		return summary
	}
	test.Fatalf("no summary record in\n%s", stream)
	return contract.SummaryRecord{}
}

// recordWatch is a run's standard output that notes, as each record reaches it, whether directory was still there, by
// the record's kind, for the last record of each.
type recordWatch struct {
	directory string
	stream    bytes.Buffer
	there     map[string]bool
}

func (watch *recordWatch) Write(line []byte) (int, error) {
	var record struct {
		Kind string `json:"kind"`
	}
	if decodeError := json.Unmarshal(line, &record); decodeError != nil {
		return 0, decodeError
	}
	watch.there[record.Kind] = isThere(watch.directory)
	return watch.stream.Write(line)
}

// A run sweeps its findings store once every finding is written and before the records that close it (#6vbh4x0): the
// other executable's directory is there as the last finding and the lint record reach standard output, so no finding
// waits for the sweep, and gone as the timeline and the summary do, whose summary says what the sweep removed.
func TestTheStoreIsSweptAfterTheFindingsAndBeforeTheSummary(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "vet-finding"))
	watch := &recordWatch{directory: plantDeadStore(test, root), there: map[string]bool{}}
	runOverConfigured(test, root, exitFindings, func(pipeline *pipeline) {
		pipeline.writer = contract.NewWriter(watch)
	}, "--no-fix", "--timeline")
	for _, kind := range []contract.Kind{contract.KindFinding, contract.KindLint, contract.KindTimeline,
		contract.KindSummary} {
		there, written := watch.there[string(kind)]
		before := kind == contract.KindFinding || kind == contract.KindLint
		if !written || there != before {
			test.Errorf("want a %s record written, the other executable's directory there %v, got written %v and "+
				"there %v", kind, before, written, there)
		}
	}
	summary := summaryRecordOf(test, watch.stream.String())
	if summary.StoreSweep == nil || summary.StoreSweep.RemovedFiles != deadStoreFiles {
		test.Errorf("want the summary to say %d files removed, got %+v", deadStoreFiles, summary.StoreSweep)
	}
}

// Every run that opens the project's findings store sweeps it, once (#6vbh4x0): one with no extra build, which writes
// no pack, one that checks extra builds, each of which reads and writes the store, and one whose load failed, whose
// tree would keep every set while it stays broken. The summary says what the sweep did, and what it left since no store
// writes it is named on stderr, one line for the run, and is no problem of the lint record's.
func TestEveryRunWithAStoreSweepsItOnce(test *testing.T) {
	test.Parallel()

	fixture := func(name string) func(*testing.T) string {
		return func(test *testing.T) string { return copyFixture(test, filepath.Join("testdata", name)) }
	}
	for name, run := range map[string]struct {
		root     func(*testing.T) string
		wantExit int
		// builds is how many builds the lint record names, the host's among them, 0 for a run of the host's alone.
		builds     int
		loadFailed bool
	}{
		"no extra build": {root: fixture("clean"), wantExit: exitClean},
		"extra builds":   {root: fixture("other-builds"), wantExit: exitFindings, builds: 3},
		"a failed load":  {root: vendoredBench, wantExit: exitFindings, loadFailed: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := run.root(test)
			dead := plantDeadStore(test, root)
			stray := filepath.Join(projectStoreDirectory(root), "notes.txt")
			if writeError := os.WriteFile(stray, []byte("a person's notes"), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			_, stream, noted := runOverNoted(test, root, run.wantExit, nil, "--no-fix")
			if strings.Contains(stream, listingRefused) != run.loadFailed {
				test.Fatalf("the premise: want the load failed %v:\n%s", run.loadFailed, stream)
			}
			if !run.loadFailed {
				lint := lintRecordOf(test, stream)
				if len(lint.Builds) != run.builds {
					test.Fatalf("the premise: want %d builds, got %d", run.builds, len(lint.Builds))
				}
				if lint.Cache.Problems != 0 {
					test.Errorf("want what the sweep left no problem of the lint record's, got %d", lint.Cache.Problems)
				}
			}
			if isThere(dead) || !isThere(stray) {
				test.Errorf("want the other executable's directory gone and %s kept, got them there %v and %v", stray,
					isThere(dead), isThere(stray))
			}
			sweep := summaryRecordOf(test, stream).StoreSweep
			if sweep == nil || sweep.RemovedFiles != deadStoreFiles || sweep.IdentitiesLeft != 0 ||
				sweep.FlatLayoutLeft || sweep.Unrecognized != 1 {
				test.Errorf("want the summary to say %d files removed, 1 path left and nothing more, got %+v",
					deadStoreFiles, sweep)
			}
			said := "cohere-go: the findings cache: sweeping the store of other executables left what no store " +
				"writes: " + stray + "\n"
			if times := strings.Count(noted, said); times != 1 {
				test.Errorf("want %q on stderr once, got it %d times in\n%s", said, times, noted)
			}
		})
	}
}

// vendoredBench is a module with one Go file whose listing go refuses, so its load fails.
func vendoredBench(test *testing.T) string {
	test.Helper()
	return writeVendoredModule(test, benchFile)
}

// A run that keeps no findings store sweeps none (#6vbh4x0): not under `--no-cache`, with extra builds, whose session
// holds their entries in memory, or without, and not under `--timing`. Nor does the editor's save, which opens the
// store and which someone waits on. Each leaves the other executable's directory whole and its summary says no sweep.
func TestARunWithNoStoreAndASaveSweepNothing(test *testing.T) {
	test.Parallel()

	for name, run := range map[string]struct {
		fixture  string
		wantExit int
		flag     string
	}{
		"--no-cache":                   {fixture: "clean", wantExit: exitClean, flag: "--no-cache"},
		"--no-cache with extra builds": {fixture: "other-builds", wantExit: exitFindings, flag: "--no-cache"},
		"--timing":                     {fixture: "clean", wantExit: exitClean, flag: "--timing"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := copyFixture(test, filepath.Join("testdata", run.fixture))
			dead := plantDeadStore(test, root)
			_, stream := runOverRaw(test, root, run.wantExit, "--no-fix", run.flag)
			if !isThere(dead) {
				test.Error("the run swept a store it does not keep")
			}
			if sweep := summaryRecordOf(test, stream).StoreSweep; sweep != nil {
				test.Errorf("want the summary to say no sweep, got %+v", sweep)
			}
		})
	}
	test.Run("a save", func(test *testing.T) {
		test.Parallel()

		root := copyFixture(test, filepath.Join("testdata", "vet-finding"))
		dead := plantDeadStore(test, root)
		saved := filepath.Join(root, "vet.go")
		buffer, readError := os.ReadFile(saved)
		if readError != nil {
			test.Fatal(readError)
		}
		saveRun(test, root, saved, buffer)
		if !isThere(dead) {
			test.Error("the save swept the store")
		}
	})
}
