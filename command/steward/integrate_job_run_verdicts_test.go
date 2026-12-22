//go:build unix

package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// A reader whose -race run reads apart from the tree (RaceTree) is proven under -race as ForRace's reader, its go
// child held to read nothing of the tree (#8036dsv): a Go file of the tree its plain run's proof vouches, judged there
// and read by its go child, is refused in its -race log, and so is the root's listing, whose names its -race key leaves
// out (#5ym5e6a). A log that reads nothing of the tree is proven.
func TestARaceTreeReadersRaceProofRefusesATreeRead(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers[0].StartsGo = "a fixture that lists its packages"
	fixture.readers[0].RaceTree = "a fixture whose -race run reads no file of the tree"
	child := &wholeTreeGo{root: filepath.Join(fixture.root, "..", "go"), modules: "/modules", cache: "/cache",
		toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{}}
	job := fixture.job(test)
	// The job makes the reader's `PATH` beside its keyed binary, in a folder the build of the readers would have made.
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	_, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), []string{token},
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.readers.goTool = child
			return fixture.build(importPaths, raceImportPaths)
		})
	if wholeTreeError != nil || len(due) != 2 || due[0].race || !due[1].race {
		test.Fatalf("the job ran %v apart (%v), want the corpus's plain run and its -race run", due, wholeTreeError)
	}
	// proving is a job over the fixture's store with the go the build said, as the job that ran the tests has.
	proving := func() *integrateJobRun {
		proof := fixture.job(test)
		proof.readers.goTool = child
		return proof
	}
	if proveError := proving().proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: fixture.walked()}); proveError != nil {
		test.Errorf("the plain run's read of a Go file was refused: %v", proveError)
	}
	// The -race run's proof alone, its plain run having left no log here.
	raceRefusals, proveError := proving().readers.proveRaces(due, wholeTreeRunsRead{raceReads: fixture.walked()})
	if proveError != nil || !strings.Contains(strings.Join(raceRefusals, "\n"), "open ../../top.go") {
		test.Errorf("the -race run's read of a Go file was proven (%q, %v), want it refused", raceRefusals,
			proveError)
	}
	if !strings.Contains(strings.Join(raceRefusals, "\n"), "open ../..: "+heldApart) {
		test.Errorf("the -race run's read of the root's listing was proven (%q), want it refused", raceRefusals)
	}
	readingNothing := fixture.walked()
	readingNothing[fixture.corpus] = slices.DeleteFunc(readingNothing[fixture.corpus], func(line string) bool {
		return strings.HasPrefix(line, "open ")
	})
	if raceRefusals, proveError := proving().readers.proveRaces(due,
		wholeTreeRunsRead{raceReads: readingNothing}); proveError != nil || len(raceRefusals) != 0 {
		test.Errorf("the -race run that read nothing of the tree was refused: %q, %v", raceRefusals, proveError)
	}
}

// A reader that keeps verdicts (VerdictStore) is keyed on keeping them and never on where (#8036dsv): its key holds
// `verdict store kept` and no input naming the store, one that keeps none holds no such input and is handed no folder,
// and its own store folder is named and a pending folder made beside its keyed binary for its wrapper. Nothing is made
// in the store before a pass is kept, not even the reader's empty folder. Proven, its reads of the two variables, of
// its binary's file in its folder, which isn't there yet, and under its pending folder pass, and the same reads by a
// reader that keeps none are each refused.
func TestAVerdictStoreReaderIsKeyedAndProvenWithItsStore(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	keeping := slices.Clone(fixture.readers)
	keeping[0].VerdictStore = "a fixture that keeps a verdict per file"
	job := fixture.job(test)
	// The job makes the folders beside the keyed binary, in a folder the build of the readers would have made.
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, due, _, wholeTreeError := job.readers.plan(keeping, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil || len(due) != 1 || filepath.Dir(due[0].verdicts) != job.readers.verdictStoreDirectory() {
		test.Fatalf("the job ran %v apart (%v), want the corpus with a folder of the store %s", due, wholeTreeError,
			job.readers.verdictStoreDirectory())
	}
	if !slices.Contains(due[0].inputs, "verdict store kept") || slices.ContainsFunc(due[0].inputs,
		func(input string) bool { return strings.Contains(input, verdictStoreName) }) {
		test.Errorf("the key of a reader that keeps verdicts read %q, want that it keeps them and not where",
			due[0].inputs)
	}
	keyed := keyedBinary(job.readers.wholeTreeBinaries(), job.readers.readerDirectory(keeping[0]))
	handed, readError := os.ReadFile(keyed + wholeTreeVerdictsName)
	if readError != nil || string(handed) != due[0].verdicts {
		test.Errorf("the store written for its wrapper reads %q (%v), want %s", handed, readError, due[0].verdicts)
	}
	pending := keyed + wholeTreeVerdictsPendingName
	if information, statError := os.Stat(pending); statError != nil || !information.IsDir() {
		test.Errorf("no pending folder was made at %s: %v", pending, statError)
	}
	if _, statError := os.Stat(job.readers.verdictStoreDirectory()); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("the verdict store %s was made before any pass was kept: %v", job.readers.verdictStoreDirectory(),
			statError)
	}
	_, plainDue, _, plainError := fixture.job(test).readers.plan(
		fixture.readers,
		fixture.packages(),
		nil,
		fixture.build,
	)
	if plainError != nil || len(plainDue) != 1 {
		test.Fatalf("the job ran %v apart (%v), want the corpus", plainDue, plainError)
	}
	if plainDue[0].verdicts != "" || slices.ContainsFunc(plainDue[0].inputs, func(input string) bool {
		return strings.HasPrefix(input, "verdict store")
	}) {
		test.Errorf("a reader that keeps no verdicts was handed the folder %q and keyed on %q", plainDue[0].verdicts,
			plainDue[0].inputs)
	}
	binary := fixture.built[fixture.corpus]
	storeReads := []string{"getenv " + verdictStoreVariable, "getenv " + verdictPendingVariable,
		"open " + filepath.Join(due[0].verdicts, binary+"-headers.verdicts"),
		"stat " + filepath.Join(pending, binary+"-headers.count")}
	reading := fixture.walked()
	reading[fixture.corpus] = append(reading[fixture.corpus], storeReads...)
	// The job that made the pending folder proves it, as the job that ran the tests does: another job's lies elsewhere.
	if proveError := job.proveWholeTree(keeping, due, wholeTreeRunsRead{reads: reading}); proveError != nil {
		test.Errorf("the store's reads by a reader that keeps verdicts were refused: %v", proveError)
	}
	for _, read := range storeReads {
		unkept := fixture.walked()
		unkept[fixture.corpus] = append(unkept[fixture.corpus], read)
		if proveError := fixture.job(test).proveWholeTree(fixture.readers, plainDue,
			wholeTreeRunsRead{reads: unkept}); proveError == nil {
			test.Errorf("%s by a reader that keeps no verdicts was proven", read)
		}
	}
}

// A reader's own store folder is named by every input of its key but the tree's files (readerVerdictStore, #8036dsv):
// the same inputs with other names, other contents, or another count of files keyed by their headers name the one
// folder, inside the job's store, and another binary, other go settings or another variable's value each name another.
// A reader that keeps none is handed no folder.
func TestAReadersStoreFolderIsNamedByItsKeyButTheFiles(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{steward: resolvedTemporary(test), errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	keeping := whole_tree_readers.Reader{
		Directory:    "internal/load",
		VerdictStore: "a fixture that keeps a verdict per file",
	}
	base := []string{"reader internal/load", "binary " + strings.Repeat("b", 64), "run r", "names n1",
		"contents c1, 9 files", "go headers version 3, 4 files", "environment PWD=/tree/internal/load",
		"verdict store kept", "go root /go", "go settings s", "go variables v"}
	// with is base with the input starting with prefix, which must be one, made input.
	with := func(prefix string, input string) []string {
		test.Helper()
		index := slices.IndexFunc(base, func(each string) bool { return strings.HasPrefix(each, prefix) })
		if index < 0 {
			test.Fatalf("no input starts with %q", prefix)
		}
		replaced := slices.Clone(base)
		replaced[index] = input
		return replaced
	}
	folder := job.readers.readerVerdictStore(keeping, base)
	if filepath.Dir(folder) != job.readers.verdictStoreDirectory() {
		test.Fatalf("the reader's folder is %s, want one of the store %s", folder, job.readers.verdictStoreDirectory())
	}
	for _, row := range []struct {
		name   string
		inputs []string
		same   bool
	}{
		{name: "other names", inputs: with("names ", "names n2"), same: true},
		{name: "other contents", inputs: with("contents ", "contents c2, 10 files"), same: true},
		{name: "another count of header files", inputs: with("go headers ", "go headers version 3, 5 files"),
			same: true},
		{name: "another binary", inputs: with("binary ", "binary "+strings.Repeat("c", 64))},
		{name: "other go settings", inputs: with("go settings ", "go settings s2")},
		{name: "another variable's value", inputs: with("environment ", "environment PWD=/elsewhere")},
	} {
		if same := job.readers.readerVerdictStore(keeping, row.inputs) == folder; same != row.same {
			test.Errorf("%s named the same folder %t, want %t", row.name, same, row.same)
		}
	}
	if unkept := job.readers.readerVerdictStore(
		whole_tree_readers.Reader{Directory: "internal/load"},
		base,
	); unkept != "" {
		test.Errorf("a reader that keeps no verdicts was handed the folder %s", unkept)
	}
}

// The wrapper runs a keyed binary with `COHERE_VERDICT_STORE` at the folder made beside it as `<binary>.verdicts` and
// `COHERE_VERDICT_PENDING` at its pending folder beside it, and with neither variable when no folder is made, even
// where the wrapper's own environment holds both, so a reader is handed a store by its job alone (#8036dsv).
func TestTheWrapperHandsAReaderItsVerdictStore(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "sha256sum")
	binaries, directory := resolvedTemporary(test), resolvedTemporary(test)
	keyed := keyedBinary(binaries, directory)
	report := filepath.Join(resolvedTemporary(test), "report")
	// The keyed binary stands in for a test: it says the two folders it was handed, or that it was handed none.
	writeFixtureFile(test, keyed, "#!/bin/sh\nprintf '%s\\n%s\\n' \"${"+verdictStoreVariable+"-unset}\" \"${"+
		verdictPendingVariable+"-unset}\" > '"+report+"'\n")
	if chmodError := os.Chmod(keyed, 0o755); chmodError != nil {
		test.Fatal(chmodError)
	}
	sum, sumError := exec.Command("sha256sum", keyed).Output()
	if sumError != nil {
		test.Fatal(sumError)
	}
	writeFixtureFile(test, keyed+".sum", strings.Fields(string(sum))[0]+"\n")
	wrapper := filepath.Join(resolvedTemporary(test), "wrapper")
	writeFixtureFile(test, wrapper, strings.ReplaceAll((&wholeTreeStage{}).wholeTreeWrapper(), "BINARIES", binaries))
	if chmodError := os.Chmod(wrapper, 0o755); chmodError != nil {
		test.Fatal(chmodError)
	}
	folder := filepath.Join(resolvedTemporary(test), verdictStoreName, strings.Repeat("1", 64))
	// The wrapper inherits a store and a pending folder of its own environment's, which no reader may be handed.
	inherited := []string{verdictStoreVariable + "=/inherited/store", verdictPendingVariable + "=/inherited/pending"}
	for _, row := range []struct {
		name, folder, want string
	}{
		{"a reader that keeps verdicts", folder, folder + "\n" + keyed + wholeTreeVerdictsPendingName + "\n"},
		{"a reader that keeps none", "", "unset\nunset\n"},
	} {
		if row.folder == "" {
			if removeError := os.Remove(keyed + wholeTreeVerdictsName); removeError != nil &&
				!errors.Is(removeError, os.ErrNotExist) {
				test.Fatal(removeError)
			}
		} else {
			writeFixtureFile(test, keyed+wholeTreeVerdictsName, row.folder)
		}
		run := exec.Command(wrapper, filepath.Join(resolvedTemporary(test), "the.test"))
		run.Dir = directory
		run.Env = append(os.Environ(), append(slices.Clone(inherited), "PWD="+directory)...)
		if output, runError := run.CombinedOutput(); runError != nil {
			test.Fatalf("%s: the wrapper ended %v:\n%s", row.name, runError, output)
		}
		said, readError := os.ReadFile(report)
		if readError != nil {
			test.Fatal(readError)
		}
		if string(said) != row.want {
			test.Errorf("%s was handed\n%s\nwant\n%s", row.name, said, row.want)
		}
	}
}

// The sweep keeps, in each reader's folder of the store, every file of a binary the job ran, however old, and of
// another binary while a week hasn't passed since its last write, and removes the rest by name, then each folder it
// left empty (#8036dsv); an entry that is no regular file, or whose name names no binary, it leaves, and so a folder
// still holding one, and a file in the store beside the folders.
func TestTheVerdictStoreSweepKeepsWhatIsInUseOrYoung(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{steward: resolvedTemporary(test), account: bufio.NewWriter(io.Discard),
		errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	store := job.readers.verdictStoreDirectory()
	kept, emptied, young := filepath.Join(store, strings.Repeat("1", 64)), filepath.Join(store,
		strings.Repeat("2", 64)), filepath.Join(store, strings.Repeat("3", 64))
	now := time.Now()
	running, other := strings.Repeat("a", 64), strings.Repeat("f", 64)
	day := 24 * time.Hour
	entries := []struct {
		place     string
		directory bool
		age       time.Duration
		kept      bool
	}{
		{place: filepath.Join(kept, running+"-old.verdicts"), age: 30 * day, kept: true},
		{place: filepath.Join(kept, other+"-young.verdicts"), age: 6 * day, kept: true},
		{place: filepath.Join(kept, other+"-old.verdicts"), age: 8 * day},
		{place: filepath.Join(kept, other+"-old.count"), age: 8 * day},
		{place: filepath.Join(kept, other+"-held"), directory: true, age: 30 * day, kept: true},
		{place: filepath.Join(kept, "unnamed"), age: 30 * day, kept: true},
		{place: filepath.Join(emptied, other+"-old.verdicts"), age: 8 * day},
		{place: filepath.Join(young, other+"-young.verdicts"), age: 6 * day, kept: true},
		{place: filepath.Join(store, other+"-loose.verdicts"), age: 30 * day, kept: true},
	}
	for _, entry := range entries {
		if entry.directory {
			if makeError := os.MkdirAll(entry.place, 0o755); makeError != nil {
				test.Fatal(makeError)
			}
		} else {
			writeFixtureFile(test, entry.place, "verdicts\n")
		}
		if timesError := os.Chtimes(entry.place, now.Add(-entry.age), now.Add(-entry.age)); timesError != nil {
			test.Fatal(timesError)
		}
	}
	job.readers.sweepVerdictStore([]string{running}, now)
	for _, entry := range entries {
		_, statError := os.Lstat(entry.place)
		if isKept := statError == nil; isKept != entry.kept {
			test.Errorf("%s was kept %t (%v), want %t", entry.place, isKept, statError, entry.kept)
		}
	}
	for folder, wantKept := range map[string]bool{kept: true, emptied: false, young: true} {
		_, statError := os.Lstat(folder)
		if isKept := statError == nil; isKept != wantKept {
			test.Errorf("the folder %s was kept %t (%v), want %t", folder, isKept, statError, wantKept)
		}
	}
}

// Each count line a run left in its pending folder for its binary is said on its reader's line, its own -race run's
// from its own pending folder and marked, in its files' order, and no other binary's nor any the store folder holds; a
// run that left no count says so, and a reader handed no folder says nothing (#8036dsv).
func TestTheVerdictCountsAreSaidOnTheReadersLine(test *testing.T) {
	test.Parallel()
	var account bytes.Buffer
	job := &integrateJobRun{tree: resolvedTemporary(test), scratch: resolvedTemporary(test),
		account: bufio.NewWriter(&account), errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	keeping := whole_tree_readers.Reader{
		Directory:    "internal/load",
		VerdictStore: "a fixture that keeps a verdict per file",
	}
	folder := filepath.Join(resolvedTemporary(test), verdictStoreName, strings.Repeat("1", 64))
	binary, other := strings.Repeat("a", 64), strings.Repeat("f", 64)
	pending := job.readers.keyedBinaryOf(keeping, false) + wholeTreeVerdictsPendingName
	racePending := job.readers.keyedBinaryOf(keeping, true) + wholeTreeVerdictsPendingName
	writeFixtureFile(test, filepath.Join(pending, binary+"-headers.count"), "judged 2 of 9 files, replayed 7\n")
	writeFixtureFile(test, filepath.Join(pending, binary+"-directories.count"), "judged 1 of 3 directories\n")
	writeFixtureFile(test, filepath.Join(pending, binary+"-headers.verdicts"), "verdicts\n")
	writeFixtureFile(test, filepath.Join(pending, other+"-headers.count"), "judged 9 of 9 files\n")
	writeFixtureFile(test, filepath.Join(racePending, binary+"-headers.count"), "judged 4 of 9 files\n")
	writeFixtureFile(test, filepath.Join(folder, binary+"-kept.count"), "judged by a run kept before\n")
	said := func(each dueWholeTreeReader) string {
		account.Reset()
		job.readers.sayVerdictCounts(each)
		if flushError := job.account.Flush(); flushError != nil {
			test.Fatal(flushError)
		}
		return account.String()
	}
	for _, row := range []struct {
		name string
		each dueWholeTreeReader
		want string
	}{
		{name: "a run that left counts", each: dueWholeTreeReader{reader: keeping, binary: binary, verdicts: folder},
			want: integrateJobAccount + "whole tree internal/load: judged 1 of 3 directories\n" + integrateJobAccount +
				"whole tree internal/load: judged 2 of 9 files, replayed 7\n"},
		{name: "its -race run", each: dueWholeTreeReader{reader: keeping, binary: binary, verdicts: folder,
			race: true}, want: integrateJobAccount + "whole tree internal/load -race: judged 4 of 9 files\n"},
		{name: "a binary with no count", each: dueWholeTreeReader{reader: keeping, binary: strings.Repeat("c", 64),
			verdicts: folder}, want: integrateJobAccount + "whole tree internal/load left no verdict count\n"},
		{name: "a reader handed no folder", each: dueWholeTreeReader{reader: keeping, binary: binary}},
	} {
		if got := said(row.each); got != row.want {
			test.Errorf("%s said\n%s\nwant\n%s", row.name, got, row.want)
		}
	}
}

// Once the job passed, each reader whose pass is kept has the verdicts files its run left in its pending folder for
// its own binary moved into its own store folder, and nothing else (keepWholeTreeVerdicts, #8036dsv): a count, a
// temporary a write left, another binary's verdicts and a folder each stay in pending, and a reader whose run was
// never kept has its pending verdicts left where they are.
func TestOnlyAPassedReadersOwnVerdictsAreKept(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{tree: resolvedTemporary(test), scratch: resolvedTemporary(test),
		steward: resolvedTemporary(test), merge: strings.Repeat("1", 40), account: bufio.NewWriter(io.Discard),
		errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	binary, other := strings.Repeat("a", 64), strings.Repeat("f", 64)
	// verdictsOf is a due reader of directory under binary, its key and its store folder each named by digit.
	verdictsOf := func(directory string, digit string) dueWholeTreeReader {
		return dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: directory, VerdictStore: "a fixture"},
			key: strings.Repeat(digit, 64), binary: binary,
			verdicts: filepath.Join(job.readers.verdictStoreDirectory(), strings.Repeat(digit, 64))}
	}
	passed, unkept := verdictsOf("internal/one", "1"), verdictsOf("internal/two", "2")
	job.readers.passes = []dueWholeTreeReader{passed}
	pendingOf := func(each dueWholeTreeReader) string {
		return job.readers.keyedBinaryOf(each.reader, each.race) + wholeTreeVerdictsPendingName
	}
	files := []struct {
		name  string
		moved bool
	}{
		{name: binary + "-headers.verdicts", moved: true},
		{name: binary + "-directories.verdicts", moved: true},
		{name: binary + "-headers.count"},
		{name: binary + "-headers.verdicts.123.temporary"},
		{name: other + "-headers.verdicts"},
	}
	for _, each := range []dueWholeTreeReader{passed, unkept} {
		for _, file := range files {
			writeFixtureFile(test, filepath.Join(pendingOf(each), file.name), file.name+"\n")
		}
		if makeError := os.MkdirAll(filepath.Join(pendingOf(each), binary+"-held.verdicts"), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	job.readers.keepWholeTreePasses()
	for _, each := range []dueWholeTreeReader{passed, unkept} {
		isPassed := each.reader.Directory == passed.reader.Directory
		for _, file := range files {
			contents, readError := os.ReadFile(filepath.Join(each.verdicts, file.name))
			_, pendingError := os.Lstat(filepath.Join(pendingOf(each), file.name))
			moved := readError == nil && string(contents) == file.name+"\n" && errors.Is(pendingError, os.ErrNotExist)
			if want := file.moved && isPassed; moved != want {
				test.Errorf("%s's %s was moved into its store %t (%v, %v), want %t", each.reader.Directory, file.name,
					moved, readError, pendingError, want)
			}
		}
		if _, statError := os.Lstat(filepath.Join(pendingOf(each), binary+"-held.verdicts")); statError != nil {
			test.Errorf("%s's pending folder lost the folder in it: %v", each.reader.Directory, statError)
		}
	}
}

// A move whose rename and staged copy both fail leaves its source and no staged copy behind (#8036dsv): the target is a
// directory holding a file, which a rename over it refuses, so the move takes its copy road and its staged copy, under
// a name of its own beside the target, can't be renamed over it either.
func TestAFailedMoveLeavesItsSourceAndNoStagedCopy(test *testing.T) {
	test.Parallel()
	directory := resolvedTemporary(test)
	from := filepath.Join(directory, "pending", "binary-key.verdicts")
	to := filepath.Join(directory, "store", "binary-key.verdicts")
	writeFixtureFile(test, from, "cohere verdict store 1\n")
	writeFixtureFile(test, filepath.Join(to, "held"), "a file that keeps the target a directory\n")
	if moveError := moveFile(from, to); moveError == nil {
		test.Fatal("a move over a directory holding a file succeeded")
	}
	if _, statError := os.Stat(from); statError != nil {
		test.Errorf("the source is gone after a failed move: %v", statError)
	}
	entries, readError := os.ReadDir(filepath.Dir(to))
	if readError != nil {
		test.Fatal(readError)
	}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(to) {
			test.Errorf("a failed move left %s beside its target", entry.Name())
		}
	}
}
