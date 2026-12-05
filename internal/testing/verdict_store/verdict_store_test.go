package verdict_store

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// testReader is the reader every test judges as.
const testReader = "header differential"

// testContext is the context every test judges under but the one that changes it.
var testContext = []string{"-tags=cohere_test"}

// testBinary stands in for this run's test binary's digest, so no test reads the real binary.
var testBinary = strings.Repeat("b", 64)

// otherBinary stands in for another build's test binary, whose store file a run must neither read nor remove. It
// sorts before testBinary, so a reader that globbed for any binary's file would find it first.
var otherBinary = strings.Repeat("0", 64)

// coveredFiles is each path of pairs, a path then its contents, covered at its contents' digest.
func coveredFiles(pairs ...string) []Covered {
	covered := []Covered{}
	for index := 0; index+1 < len(pairs); index += 2 {
		covered = append(covered, CoveredFrom(pairs[index], []byte(pairs[index+1])))
	}
	return covered
}

// threeFiles are the files most tests cover.
var threeFiles = coveredFiles("a.go", "package a\n", "b/b.go", "package b\n", "c.go", "package c\n")

// paths are the paths of covered, in order.
func paths(covered []Covered) []string {
	named := []string{}
	for _, file := range covered {
		named = append(named, file.Path)
	}
	return named
}

// recordingJudge is a judge that passes every file it is handed but those in failing, and appends each path it is
// handed to handed. A failing file is only left out, not reported through test.Errorf as a real judge would, so the
// test that plants it can go on to pass.
//
// Mutates: handed collects the paths the judge was handed, across every batch, for the test to read.
func recordingJudge(handed *[]string, failing ...string) func(*testing.T, []Covered) Verdicts {
	return func(_ *testing.T, fresh []Covered) Verdicts {
		passed := []string{}
		for _, file := range fresh {
			*handed = append(*handed, file.Path)
			if !slices.Contains(failing, file.Path) {
				passed = append(passed, file.Path)
			}
		}
		return Verdicts{Passed: passed}
	}
}

// judgeRun is one run of a fresh process reading and writing the store in directory, as with no pending directory, as
// testBinary, under context, with a judge failing failing: what it handed the judge and its count.
func judgeRun(
	test *testing.T,
	directory string,
	context []string,
	covered []Covered,
	failing ...string,
) ([]string, Count) {
	test.Helper()
	handed := []string{}
	count, _ := judgeIn(test, &claims{}, directory, directory, testBinary, testReader, context, covered,
		recordingJudge(&handed, failing...))
	return handed, count
}

// requireRun fails test unless the run handed the judge exactly want and counted judged and replayed of covered.
func requireRun(test *testing.T, run string, handed []string, count Count, want []string, replayed int) {
	test.Helper()
	if !slices.Equal(handed, want) {
		test.Errorf("%s handed the judge %q, want %q", run, handed, want)
	}
	if count.Judged != len(want) || count.Replayed != replayed || count.Judged+count.Replayed != count.Covered {
		test.Errorf("%s counted %+v, want %d judged and %d replayed", run, count, len(want), replayed)
	}
}

// keptPaths are the paths the store file of testBinary, testReader and context in directory keeps, read through the
// package's own reader, failing test when it can't be read.
func keptPaths(test *testing.T, directory string, context []string) []string {
	test.Helper()
	kept, readError := readStoreFile(filepath.Join(directory, storeFileName(testBinary, testReader, context)))
	if readError != nil {
		test.Fatal(readError)
	}
	return slices.Sorted(maps.Keys(kept))
}

// With no store every file is judged, run after run, and nothing is written: not in the working directory, where a
// store file named relative to an empty directory would land. Red with the store used for an empty directory.
// Not parallel: it changes the process's working directory, which testing allows only under no parallel test.
func TestNoStoreJudgesEveryFileAndWritesNothing(test *testing.T) {
	working := test.TempDir()
	test.Chdir(working)
	for _, run := range []string{"the first run", "the second run"} {
		handed, count := judgeRun(test, "", testContext, threeFiles)
		requireRun(test, run, handed, count, paths(threeFiles), 0)
	}
	entries, readError := os.ReadDir(working)
	if readError != nil {
		test.Fatal(readError)
	}
	if len(entries) != 0 {
		test.Errorf("with no store, %d entries were written in the working directory, the first %s", len(entries),
			entries[0].Name())
	}
}

// A fresh store judges every file, and the next run replays every one and judges none. What the fresh store kept is
// what the same judge passed with no store, so a fresh store equals no store. Red with the replay ignored.
func TestAFreshStoreKeepsWhatNoStorePassesAndTheNextRunReplaysIt(test *testing.T) {
	test.Parallel()
	noStoreJudge, noStorePassed := recordingJudge(&[]string{}), []string{}
	noStoreCount, _ := judgeIn(test, &claims{}, "", "", testBinary, testReader, testContext, threeFiles,
		func(judging *testing.T, fresh []Covered) Verdicts {
			verdicts := noStoreJudge(judging, fresh)
			noStorePassed = verdicts.Passed
			return verdicts
		})
	if noStoreCount.Judged != len(threeFiles) {
		test.Fatalf("with no store the run counted %+v, want every file judged", noStoreCount)
	}
	directory := test.TempDir()
	handed, count := judgeRun(test, directory, testContext, threeFiles)
	requireRun(test, "the fresh store's run", handed, count, paths(threeFiles), 0)
	kept := keptPaths(test, directory, testContext)
	if !slices.Equal(kept, slices.Sorted(slices.Values(noStorePassed))) {
		test.Errorf("the fresh store kept %q, and with no store the judge passed %q", kept, noStorePassed)
	}
	handed, count = judgeRun(test, directory, testContext, threeFiles)
	requireRun(test, "the second run", handed, count, []string{}, len(threeFiles))
}

// A file whose content changed is the only one judged again. Red with the replay reading the path alone, not its
// digest.
func TestOnlyAChangedFileIsJudgedAgain(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	judgeRun(test, directory, testContext, threeFiles)
	changed := slices.Clone(threeFiles)
	changed[1] = CoveredFrom("b/b.go", []byte("package b\n\nvar moved = 1\n"))
	handed, count := judgeRun(test, directory, testContext, changed)
	requireRun(test, "the run after b/b.go changed", handed, count, []string{"b/b.go"}, 2)
}

// A file no longer covered drops out of the store file, so a deleted file's verdict isn't kept. Red with the old
// entries written back beside this run's.
func TestAFileNoLongerCoveredDropsOutOfTheStore(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	judgeRun(test, directory, testContext, threeFiles)
	remaining := []Covered{threeFiles[0], threeFiles[2]}
	handed, count := judgeRun(test, directory, testContext, remaining)
	requireRun(test, "the run without b/b.go", handed, count, []string{}, 2)
	if kept := keptPaths(test, directory, testContext); !slices.Equal(kept, paths(remaining)) {
		test.Errorf("after b/b.go was dropped the store keeps %q, want %q", kept, paths(remaining))
	}
}

// Another binary's store file for the same reader and context is never read, so nothing of it replays, and is left as
// it was. Red with the store file found by reader and context alone.
func TestAnotherBinarysStoreFileIsNeitherReadNorRemoved(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	otherName := storeFileName(otherBinary, testReader, testContext)
	if writeError := writeStoreFile(directory, otherName, threeFiles); writeError != nil {
		test.Fatal(writeError)
	}
	otherPath := filepath.Join(directory, otherName)
	before, beforeError := os.ReadFile(otherPath)
	if beforeError != nil {
		test.Fatal(beforeError)
	}
	handed, count := judgeRun(test, directory, testContext, threeFiles)
	requireRun(test, "the run beside another binary's store", handed, count, paths(threeFiles), 0)
	after, afterError := os.ReadFile(otherPath)
	if afterError != nil {
		test.Fatalf("another binary's store file is gone or unreadable after the run: %v", afterError)
	}
	if !bytes.Equal(before, after) {
		test.Errorf("another binary's store file was\n%s\nand after the run is\n%s", before, after)
	}
}

// A store file that isn't the format, to the last byte, replays nothing: every covered file is judged, with the reason
// logged, and the file is rewritten so the next run replays again. Each case keeps lines that would replay every file
// if read past the fault. Red with the header read past.
func TestAMalformedStoreFileJudgesEveryFileWithTheReasonLogged(test *testing.T) {
	test.Parallel()
	lines := []string{}
	for _, file := range threeFiles {
		lines = append(lines, file.Digest+" "+file.Path)
	}
	reversed := slices.Clone(lines)
	slices.Reverse(reversed)
	for _, malformed := range []struct {
		name     string
		contents string
	}{
		{"another version's header", "cohere verdict store 0\n" + strings.Join(lines, "\n") + "\n"},
		{"no header", strings.Join(lines, "\n") + "\n"},
		{"a line that is no digest and path",
			formatHeader + "\n" + strings.Join(lines, "\n") + "\nnot a verdict\n"},
		{"lines out of order", formatHeader + "\n" + strings.Join(reversed, "\n") + "\n"},
		{"no final newline", formatHeader + "\n" + strings.Join(lines, "\n")},
	} {
		test.Run(malformed.name, func(subtest *testing.T) {
			subtest.Parallel()
			directory := subtest.TempDir()
			name := storeFileName(testBinary, testReader, testContext)
			if writeError := os.WriteFile(filepath.Join(directory, name), []byte(malformed.contents),
				0o644); writeError != nil {
				subtest.Fatal(writeError)
			}
			handed := []string{}
			count, doubts := judgeIn(subtest, &claims{}, directory, directory, testBinary, testReader, testContext,
				threeFiles, recordingJudge(&handed))
			requireRun(subtest, "the run over the malformed store", handed, count, paths(threeFiles), 0)
			if len(doubts) != 1 || !strings.Contains(doubts[0], "malformed") {
				subtest.Errorf("the run over the malformed store logged %q, want the one reason naming it malformed",
					doubts)
			}
			handed, count = judgeRun(subtest, directory, testContext, threeFiles)
			requireRun(subtest, "the run after", handed, count, []string{}, len(threeFiles))
		})
	}
}

// A file the judge fails isn't kept, so the next run judges it again, and keeps it once it passes. Red with every
// judged file kept, passed or not.
func TestAFailedFileIsNotKeptAndIsJudgedAgain(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	handed, count := judgeRun(test, directory, testContext, threeFiles, "b/b.go")
	requireRun(test, "the run failing b/b.go", handed, count, paths(threeFiles), 0)
	if kept := keptPaths(test, directory, testContext); !slices.Equal(kept, []string{"a.go", "c.go"}) {
		test.Errorf("after b/b.go failed the store keeps %q, want a.go and c.go", kept)
	}
	handed, count = judgeRun(test, directory, testContext, threeFiles)
	requireRun(test, "the run after", handed, count, []string{"b/b.go"}, 2)
	if kept := keptPaths(test, directory, testContext); !slices.Equal(kept, paths(threeFiles)) {
		test.Errorf("after b/b.go passed the store keeps %q, want every file", kept)
	}
}

// A changed context replays nothing kept under the old one. Red with the store file named by the reader alone.
func TestAChangedContextReplaysNothing(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	judgeRun(test, directory, testContext, threeFiles)
	handed, count := judgeRun(test, directory, []string{"-tags=cohere_test,other"}, threeFiles)
	requireRun(test, "the run under another context", handed, count, paths(threeFiles), 0)
}

// No two splits of the same text into a reader and a context name one store file, nor take one claim. Red with the
// parts joined without their lengths.
func TestNoTwoSplitsOfAReaderAndContextShareAFile(test *testing.T) {
	test.Parallel()
	splits := []struct {
		reader  string
		context []string
	}{
		{"ab", []string{"c"}},
		{"a", []string{"bc"}},
		{"a", []string{"b", "c"}},
		{"a", []string{"b", "c", ""}},
	}
	names := map[string]int{}
	claimed := &claims{}
	for index, split := range splits {
		name := storeFileName(testBinary, split.reader, split.context)
		if earlier, isNamed := names[name]; isNamed {
			test.Errorf("%q under %q and %q under %q share the store file %s", split.reader, split.context,
				splits[earlier].reader, splits[earlier].context, name)
		}
		names[name] = index
		if !claimed.claim(split.reader, split.context) {
			test.Errorf("%q under %q was refused a claim no other split took", split.reader, split.context)
		}
	}
}

// requireNames fails test unless directory holds exactly the entries named want.
func requireNames(test *testing.T, directory string, want ...string) {
	test.Helper()
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		test.Fatal(readError)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, slices.Sorted(slices.Values(want))) {
		test.Errorf("%s holds %q, want %q", directory, names, want)
	}
}

// A judging with a pending directory writes its verdicts and its count there, and nothing in the store it reads; with
// no store it still writes there, a fresh judging the job can keep. Red with the files written to the store.
func TestAJudgingWritesToPendingAndNothingToTheStore(test *testing.T) {
	test.Parallel()
	store, pending, pendingWithoutStore := test.TempDir(), test.TempDir(), test.TempDir()
	written := []string{storeFileName(testBinary, testReader, testContext),
		countFileName(testBinary, testReader, testContext)}
	handed := []string{}
	count, _ := judgeIn(test, &claims{}, store, pending, testBinary, testReader, testContext, threeFiles,
		recordingJudge(&handed))
	requireRun(test, "the run writing to pending", handed, count, paths(threeFiles), 0)
	requireNames(test, store)
	requireNames(test, pending, written...)
	handed = []string{}
	count, _ = judgeIn(test, &claims{}, "", pendingWithoutStore, testBinary, testReader, testContext, threeFiles,
		recordingJudge(&handed))
	requireRun(test, "the run with no store", handed, count, paths(threeFiles), 0)
	requireNames(test, pendingWithoutStore, written...)
}

// Pending files moved into the store replay in a later run reading it, which writes to a pending directory of its
// own. Red with the verdicts read from the pending directory.
func TestPendingFilesMovedIntoTheStoreReplay(test *testing.T) {
	test.Parallel()
	store, pending, laterPending := test.TempDir(), test.TempDir(), test.TempDir()
	judgeIn(test, &claims{}, store, pending, testBinary, testReader, testContext, threeFiles,
		recordingJudge(&[]string{}))
	entries, readError := os.ReadDir(pending)
	if readError != nil {
		test.Fatal(readError)
	}
	// The integrate job's keep, once the run's read proof passes: every pending file moved into the store.
	for _, entry := range entries {
		if renameError := os.Rename(filepath.Join(pending, entry.Name()),
			filepath.Join(store, entry.Name())); renameError != nil {
			test.Fatal(renameError)
		}
	}
	handed := []string{}
	count, _ := judgeIn(test, &claims{}, store, laterPending, testBinary, testReader, testContext, threeFiles,
		recordingJudge(&handed))
	requireRun(test, "the run after the pending files were kept", handed, count, []string{}, len(threeFiles))
}

// The count file beside the verdicts holds the count line the judging logs. A run with no directory writes none, as
// TestNoStoreJudgesEveryFileAndWritesNothing holds. Red with the count file written from another count.
func TestTheCountFileHoldsTheLoggedCountLine(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	judgeRun(test, directory, testContext, threeFiles)
	changed := slices.Clone(threeFiles)
	changed[1] = CoveredFrom("b/b.go", []byte("package b\n\nvar moved = 1\n"))
	_, count := judgeRun(test, directory, testContext, changed)
	contents, readError := os.ReadFile(filepath.Join(directory, countFileName(testBinary, testReader, testContext)))
	if readError != nil {
		test.Fatal(readError)
	}
	want := "verdict store header differential: judged 1, replayed 2, of 3 covered" + judgingSaid(count) + "\n"
	if logged := countLine(testReader, count) + "\n"; logged != want {
		test.Errorf("the run logged %q, want %q", logged, want)
	}
	if string(contents) != want {
		test.Errorf("the count file holds %q, and the run logged %q", contents, want)
	}
}

// A judging whose judge passes a file read by no reader says how many in its count line and its count file, and keeps
// the file, so the next run replays it. Without one, the line says nothing of it, as
// TestTheCountFileHoldsTheLoggedCountLine holds. Red with the count line leaving out the files read by no reader.
func TestTheCountLineSaysTheFilesReadByNoReader(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	count, _ := judgeIn(test, &claims{}, directory, directory, testBinary, testReader, testContext, threeFiles,
		func(_ *testing.T, fresh []Covered) Verdicts {
			return Verdicts{Passed: paths(fresh), Unread: []string{"b/b.go"}}
		})
	if count.Unread != 1 {
		test.Errorf("the run counted %+v, want b/b.go alone read by no reader", count)
	}
	contents, readError := os.ReadFile(filepath.Join(directory, countFileName(testBinary, testReader, testContext)))
	if readError != nil {
		test.Fatal(readError)
	}
	want := "verdict store header differential: judged 3 (1 read by no reader), replayed 0, of 3 covered" +
		judgingSaid(count) + "\n"
	if string(contents) != want {
		test.Errorf("the count file holds %q, want %q", contents, want)
	}
	if kept := keptPaths(test, directory, testContext); !slices.Equal(kept, paths(threeFiles)) {
		test.Errorf("after b/b.go passed read by no reader the store keeps %q, want every file", kept)
	}
}

// The count line ends with how long the judge took, at least as long as the judge spent, and a judging that replayed
// every file says no time, since no judge ran. Red with the time left out of the count line, or measured around
// nothing.
func TestTheCountLineSaysHowLongTheJudgeTook(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	const spent = 50 * time.Millisecond
	count, _ := judgeIn(test, &claims{}, directory, directory, testBinary, testReader, testContext, threeFiles,
		func(_ *testing.T, fresh []Covered) Verdicts {
			time.Sleep(spent)
			return Verdicts{Passed: paths(fresh)}
		})
	if count.Judging < spent {
		test.Errorf("the judge slept %s and the count says it took %s", spent, count.Judging)
	}
	if line := countLine(testReader, count); !strings.HasSuffix(line, judgingSaid(count)) ||
		!strings.Contains(line, ", the judge took ") {
		test.Errorf("the count line %q doesn't end with how long the judge took", line)
	}
	if said := countLine(
		testReader,
		Count{Judged: 2, Replayed: 1, Covered: 3, Judging: 1234 * time.Millisecond},
	); said !=
		"verdict store header differential: judged 2, replayed 1, of 3 covered, the judge took 1.2s" {
		test.Errorf("a judging of 1.234s says %q", said)
	}
	replayed, _ := judgeIn(test, &claims{}, directory, directory, testBinary, testReader, testContext, threeFiles,
		recordingJudge(&[]string{}))
	if line := countLine(testReader, replayed); strings.Contains(line, "the judge took") {
		test.Errorf("a judging that replayed every file says %q, want no time", line)
	}
}

// renamedTemporary is the temporary a failed rename's error names, as os.Rename words it: `rename <old> <new>: why`.
var renamedTemporary = regexp.MustCompile(`rename (\S+) \S+: `)

// Every temporary is named opening with the binary's digest, seen through renames made to fail: each final name is a
// directory holding a file, which no file can be renamed over, and the rename's error names the temporary. Red with
// the temporary named without the binary's digest.
func TestATemporaryIsNamedOpeningWithTheBinarysDigest(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	finals := []string{storeFileName(testBinary, testReader, testContext),
		countFileName(testBinary, testReader, testContext)}
	for _, name := range finals {
		if makeError := os.Mkdir(filepath.Join(directory, name), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(filepath.Join(directory, name, "held"), nil, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	_, doubts := judgeIn(test, &claims{}, directory, directory, testBinary, testReader, testContext, threeFiles,
		recordingJudge(&[]string{}))
	temporaries := []string{}
	for _, reason := range doubts {
		if found := renamedTemporary.FindStringSubmatch(reason); found != nil {
			temporaries = append(temporaries, found[1])
		}
	}
	if len(temporaries) != len(finals) {
		test.Fatalf("the run's doubts %q name %d failed renames, want one for each of %q", doubts, len(temporaries),
			finals)
	}
	for _, temporary := range temporaries {
		if filepath.Dir(temporary) != directory || !strings.HasPrefix(filepath.Base(temporary), testBinary+"-") {
			test.Errorf("the temporary %s isn't in %s named opening with the binary's digest", temporary, directory)
		}
	}
	// A temporary whose rename failed is removed, so only the directories standing in for the final names are left.
	requireNames(test, directory, finals...)
}
