//go:build unix

package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// standInVerdictCache is the command line of a stand-in verdict-cache program in mode, keeping its bodies in a fresh
// folder of test's, and that folder.
func standInVerdictCache(test *testing.T, mode string) (string, string) {
	test.Helper()
	binary, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	folder := resolvedTemporary(test)
	return binary + " " + standInVerdictCacheArgument + " " + folder + " " + mode, folder
}

// keptBodies is each body folder, a stand-in verdict-cache program's, holds, by the hex of its action ID.
func keptBodies(test *testing.T, folder string) map[string]string {
	test.Helper()
	entries, readError := os.ReadDir(folder)
	if readError != nil {
		test.Fatal(readError)
	}
	bodies := map[string]string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".output") {
			continue
		}
		body, bodyError := os.ReadFile(filepath.Join(folder, entry.Name()))
		if bodyError != nil {
			test.Fatal(bodyError)
		}
		bodies[entry.Name()] = string(body)
	}
	return bodies
}

// seedBody keeps body in folder, a stand-in verdict-cache program's, under action, as a put of it would.
func seedBody(test *testing.T, folder string, action [sha256.Size]byte, body string) {
	test.Helper()
	named := filepath.Join(folder, hex.EncodeToString(action[:]))
	output := sha256.Sum256([]byte(body))
	writeFixtureFile(test, named, body)
	writeFixtureFile(test, named+".output", hex.EncodeToString(output[:]))
}

// passAction is the action ID of a pass of the reader of directory, of kind, at key, spelled out here rather than
// through wholeTreePassAction, so a change to either reads red.
func passAction(directory string, kind string, key string) [sha256.Size]byte {
	return sha256.Sum256([]byte("cohere-whole-tree-pass\x00" + directory + "\x00" + kind + "\x00" + key))
}

// travelJob is a job over fixture's tree with a replay store of its own, empty, its account said into account, and
// its passes travelling through program, none when it is empty.
func travelJob(test *testing.T, fixture *wholeTreeJobFixture, program string, account *bytes.Buffer) *integrateJobRun {
	test.Helper()
	job := fixture.job(test)
	job.steward, job.verdictProgram, job.account = resolvedTemporary(test), program, bufio.NewWriter(account)
	job.readers.replay, job.readers.verdictProgram = job.steward, job.verdictProgram
	return job
}

// travelRaceToken is the corpus's race token, so its -race run is keyed beside its plain one.
const travelRaceToken = "./internal/corpus" + raceRunSeparator + "^TestAWalk$"

// wholeTreeOf runs job's whole tree step over fixture's readers, the corpus's -race run among them, and returns what
// ran apart, its account flushed.
func wholeTreeOf(test *testing.T, fixture *wholeTreeJobFixture, job *integrateJobRun) []dueWholeTreeReader {
	test.Helper()
	_, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), []string{travelRaceToken},
		fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	return due
}

// A whole tree reader whose pass replays, its plain run and its -race run, has that pass and its last name marked used
// (#69ajer6), and a pass at another key keeps the time it had.
func TestAWholeTreePassReplayedIsMarkedUsed(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	var account bytes.Buffer
	due := wholeTreeOf(test, fixture, travelJob(test, fixture, "", &account))
	if len(due) != 2 || due[0].race || !due[1].race {
		test.Fatalf("a job with an empty store ran %v apart, want the corpus's plain run and its -race run", due)
	}
	later := travelJob(test, fixture, "", &account)
	store := integrateJobReplay{directory: later.replayDirectory(), by: strings.Repeat("2", 40)}
	other := strings.Repeat("f", 64)
	if recordError := store.record(wholeTreeStep, other, "passed", []string{"reader other"}); recordError != nil {
		test.Fatal(recordError)
	}
	used := []string{}
	for _, each := range due {
		if recordError := store.record(wholeTreeStep, each.key, "passed", each.inputs); recordError != nil {
			test.Fatal(recordError)
		}
		if lastError := store.keepWholeTreeLast(each); lastError != nil {
			test.Fatal(lastError)
		}
		used = append(used, store.recordPath(wholeTreeStep, each.key),
			store.recordPath(wholeTreeLastStep, wholeTreeLastName(each)))
	}
	lastUsed := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	unused := store.recordPath(wholeTreeStep, other)
	for _, path := range append([]string{unused}, used...) {
		if changeTimesError := os.Chtimes(path, lastUsed, lastUsed); changeTimesError != nil {
			test.Fatal(changeTimesError)
		}
	}
	if ran := wholeTreeOf(test, fixture, later); len(ran) != 0 {
		test.Fatalf("a job whose store holds both passes ran %v apart", ran)
	}
	for _, path := range used {
		if information, statError := os.Stat(path); statError != nil || !information.ModTime().After(lastUsed) {
			test.Errorf("%s was replayed and not marked used (%v)", path, statError)
		}
	}
	if information, statError := os.Stat(unused); statError != nil || !information.ModTime().Equal(lastUsed) {
		test.Errorf("a pass at another key was marked used (%v)", statError)
	}
}

// A kept pass is put to the verdict-cache program as one body a run (#treeshare): under the sha256 of
// `cohere-whole-tree-pass`, the reader's directory, `plain` or `race`, and its key, zero-separated, a first line naming
// the same, then the replay record exactly as the store kept it. A later job whose replay store is empty gets each
// before deciding the reader is due, files it, and skips the reader's runs, saying so; one whose store already holds a
// record at the key keeps its own. A job with no program gets nothing, and a program that doesn't start is said once.
func TestAKeptPassPutsItsBodyAndAnEmptyReplayStoreReplaysIt(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	program, bodies := standInVerdictCache(test, standInBehaves)
	var account bytes.Buffer
	first := travelJob(test, fixture, program, &account)
	// The job makes the reader's folders beside its keyed binary, in a folder the build of the readers would have made.
	if makeError := os.MkdirAll(first.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	due := wholeTreeOf(test, fixture, first)
	if len(due) != 2 || due[0].race || !due[1].race {
		test.Fatalf("the first job ran %v apart, want the corpus's plain run and its -race run", due)
	}
	if !strings.Contains(account.String(), "whole tree internal/corpus: the runner's verdict-cache program keeps no "+
		"pass of it at key "+due[0].key[:12]) {
		test.Errorf("the first job's ask of an empty program said:\n%s", account.String())
	}
	if proveError := first.proveWholeTree(fixture.readers, due, wholeTreeRunsRead{reads: fixture.walked(),
		raceReads: fixture.walked(), ends: passedEnds(due)}); proveError != nil {
		test.Fatal(proveError)
	}
	first.readers.keepWholeTreePasses()
	want := map[string]string{}
	for _, each := range due {
		kind, said := "plain", "whole tree internal/corpus passed"
		if each.race {
			kind, said = "race", "whole tree internal/corpus -race passed"
		}
		action := passAction("internal/corpus", kind, each.key)
		want[hex.EncodeToString(action[:])] = "cohere-whole-tree-pass 1 internal/corpus " + kind + " " + each.key +
			"\n" + said + "\nrecorded by " + shortCommit(first.merge) + "\n" + strings.Join(each.inputs, "\n") + "\n"
	}
	if put := keptBodies(test, bodies); !maps.Equal(put, want) {
		test.Fatalf("the program was put\n%q\nwant\n%q", put, want)
	}

	account.Reset()
	if replayed := wholeTreeOf(test, fixture, travelJob(test, fixture, program, &account)); len(replayed) != 0 {
		test.Errorf("a job with an empty replay store ran %v apart, want each run replayed from the program", replayed)
	}
	for _, line := range []string{
		"whole tree internal/corpus: its pass at key " + due[0].key[:12] + " came from the runner's verdict-cache " +
			"program",
		"whole tree internal/corpus -race: its pass at key " + due[1].key[:12] + " came from the runner's " +
			"verdict-cache program",
		"skipped internal/corpus: unchanged since " + shortCommit(first.merge),
		"skipped internal/corpus -race: unchanged since " + shortCommit(first.merge),
	} {
		if !strings.Contains(account.String(), line) {
			test.Errorf("the job with an empty replay store doesn't say %q:\n%s", line, account.String())
		}
	}

	holding := travelJob(test, fixture, program, &account)
	own := integrateJobReplay{directory: holding.replayDirectory(), by: strings.Repeat("2", 40)}
	if recordError := own.record(wholeTreeStep, due[0].key, "whole tree internal/corpus passed",
		due[0].inputs); recordError != nil {
		test.Fatal(recordError)
	}
	ownRecord, ownError := os.ReadFile(own.recordPath(wholeTreeStep, due[0].key))
	if ownError != nil {
		test.Fatal(ownError)
	}
	wholeTreeOf(test, fixture, holding)
	if after, readError := os.ReadFile(own.recordPath(wholeTreeStep, due[0].key)); readError != nil ||
		!bytes.Equal(after, ownRecord) {
		test.Errorf("a replay store holding the pass's record reads %q (%v) after the get, want its own %q", after,
			readError, ownRecord)
	}

	for name, unstarted := range map[string]string{"no program": "", "a program that isn't there": filepath.Join(
		resolvedTemporary(test), "nowhere")} {
		account.Reset()
		if ran := wholeTreeOf(test, fixture, travelJob(test, fixture, unstarted, &account)); len(ran) != 2 {
			test.Errorf("with %s the job ran %v apart, want both runs", name, ran)
		}
		if said := strings.Count(account.String(), "didn't start"); said != map[bool]int{true: 1}[unstarted != ""] {
			test.Errorf("with %s the account said it didn't start %d times:\n%s", name, said, account.String())
		}
	}
}

// A body the verdict-cache program answers for a reader's pass is filed only when it is the pass asked for
// (#treeshare): a first line naming another reader, kind or key, or a record of another reader's pass, of the -race
// run, naming no commit as its recorder, holding no inputs, or of inputs that don't digest to the key, refuses the
// whole body, files no record, and the reader runs.
func TestAPassBodyNotTheOneAskedForIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	due := wholeTreeOf(test, fixture, travelJob(test, fixture, "", &bytes.Buffer{}))
	key, inputs := due[0].key, strings.Join(due[0].inputs, "\n")+"\n"
	other := strings.Repeat("e", 64)
	header := func(directory string, kind string, key string) string {
		return "cohere-whole-tree-pass 1 " + directory + " " + kind + " " + key + "\n"
	}
	asked := header("internal/corpus", "plain", key)
	record := "whole tree internal/corpus passed\nrecorded by 11111111\n" + inputs
	for _, row := range []struct {
		name, body, why string
	}{
		{"another reader", header("internal/census", "plain", key) + record, "its first line is"},
		{"another kind", header("internal/corpus", "race", key) + record, "its first line is"},
		{"another key", header("internal/corpus", "plain", other) + record, "its first line is"},
		{"another reader's record", asked + "whole tree internal/census passed\nrecorded by 11111111\n" + inputs,
			"its record says"},
		{"the -race run's record", asked + "whole tree internal/corpus -race passed\nrecorded by 11111111\n" + inputs,
			"its record says"},
		{"a record naming no recorder", asked + "whole tree internal/corpus passed\nby 11111111\n" + inputs,
			"naming no commit as its recorder"},
		{"a recorder that is no commit", asked + "whole tree internal/corpus passed\nrecorded by \x1b[31mforged\n" +
			inputs, "naming no commit as its recorder"},
		{"a record holding no inputs", asked + "whole tree internal/corpus passed\nrecorded by 11111111\n",
			"holds no inputs"},
		{"a record of other inputs", asked + record + "binary " + other + "\n", "not its key"},
	} {
		program, bodies := standInVerdictCache(test, standInBehaves)
		seedBody(test, bodies, passAction("internal/corpus", "plain", key), row.body)
		var account bytes.Buffer
		job := travelJob(test, fixture, program, &account)
		ran := wholeTreeOf(test, fixture, job)
		if len(ran) != 2 {
			test.Errorf("%s: the job ran %v apart, want the corpus's runs", row.name, ran)
		}
		if _, _, found := (integrateJobReplay{directory: job.replayDirectory()}).recorded(wholeTreeStep,
			key); found {
			test.Errorf("%s: the body was filed as the pass", row.name)
		}
		if !strings.Contains(account.String(), "is refused, since") || !strings.Contains(account.String(), row.why) {
			test.Errorf("%s: the get said, want a refusal saying %q:\n%s", row.name, row.why, account.String())
		}
	}
}

// A reader whose run was refused for a read its key can't vouch for, or whose test failed, keeps no pass, and so puts
// nothing to the verdict-cache program even once the job keeps its passes (#treeshare).
func TestARefusedOrFailedRunPutsNoPass(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	reading := fixture.walked()
	reading[fixture.corpus] = append(reading[fixture.corpus], "open ../../documentation/guide.md")
	for _, row := range []struct {
		name   string
		log    map[string][]string
		failed bool
	}{
		{name: "a read its key can't vouch for", log: reading},
		{name: "a failed test", log: fixture.walked(), failed: true},
	} {
		program, bodies := standInVerdictCache(test, standInBehaves)
		var account bytes.Buffer
		job := travelJob(test, fixture, program, &account)
		_, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
		if wholeTreeError != nil || len(due) != 1 {
			test.Fatalf("%s: the job ran %v apart (%v), want the corpus", row.name, due, wholeTreeError)
		}
		runs := wholeTreeRunsRead{reads: row.log}
		if row.failed {
			runs.failed = []string{fixture.corpus}
		}
		// Ignored: the refusal is the point, and no pass kept is what's held below.
		_ = job.proveWholeTree(fixture.readers, due, runs)
		job.readers.keepWholeTreePasses()
		if put := keptBodies(test, bodies); len(put) != 0 {
			test.Errorf("%s put %q to the program", row.name, put)
		}
	}
}

// A verdict-cache program that misbehaves never hangs the job nor files a pass (#treeshare): its misbehavior is said,
// and the reader simply runs. Each row is one of the stand-in's modes and the refusal it must draw, so dropping the
// check a row covers reads red in it: an answer to a request never made or not yet made (the id check); a hit's file
// short of its size (the size check); a body under another body's digest (the digest check); a FIFO or a link as the
// hit's file (the regular-file check); a hit past the bound on a body (the size bound); answers each inside an
// exchange's bound but together past the session's (the session deadline); and a program that lingers after its close
// with its output closed (the bounded wait, which kills it by its own pid). Each mode that misbehaves on a hit answers
// with an honest pass otherwise, so a dropped check files it; the slow and lingering ones answer misses. The waits are
// the test's own, short ones.
func TestAMisbehavingProgramFilesNoPassAndHangsNothing(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	due := wholeTreeOf(test, fixture, travelJob(test, fixture, "", &bytes.Buffer{}))
	key := due[0].key
	honest := "cohere-whole-tree-pass 1 internal/corpus plain " + key + "\nwhole tree internal/corpus passed\n" +
		"recorded by 11111111\n" + strings.Join(due[0].inputs, "\n") + "\n"
	for _, row := range []struct {
		mode    string
		why     string
		seeded  bool
		session time.Duration
	}{
		{mode: standInWrongId, why: "it answered request 8, waiting for 1", seeded: true},
		{mode: standInOutOfOrder, why: "it answered request 2, waiting for 1", seeded: true},
		{mode: standInShortBody, why: fmt.Sprintf("bytes, not the %d its hit said", len(honest)), seeded: true},
		{mode: standInWrongDigest, why: "doesn't digest to its output ID", seeded: true},
		{mode: standInFifo, why: "is no regular file", seeded: true},
		{mode: standInLink, why: "is no regular file", seeded: true},
		{mode: standInHuge, why: fmt.Sprintf("past the %d a body may be", wholeTreePassMost), seeded: true},
		{mode: standInSlow, why: "the session's 600ms ran out", session: 600 * time.Millisecond},
		{mode: standInLingers, why: "hadn't ended within 1s of its input closing, so it was killed by its pid"},
	} {
		program, bodies := standInVerdictCache(test, row.mode)
		if row.seeded {
			seedBody(test, bodies, passAction("internal/corpus", "plain", key), honest)
		}
		switch row.mode {
		case standInFifo:
			if fifoError := syscall.Mkfifo(filepath.Join(bodies, "fifo"), 0o600); fifoError != nil {
				test.Fatal(fifoError)
			}
		case standInHuge:
			// Sparse, so the file past the bound costs no disk, and honest in its first bytes, so only the bound
			// refuses it.
			writeFixtureFile(test, filepath.Join(bodies, "huge"), honest)
			if truncateError := os.Truncate(filepath.Join(bodies, "huge"), wholeTreePassMost+1); truncateError != nil {
				test.Fatal(truncateError)
			}
		}
		var account bytes.Buffer
		job := travelJob(test, fixture, program, &account)
		job.readers.verdictWaits = verdictCacheWaits{session: row.session, stop: time.Second}
		ran := wholeTreeOf(test, fixture, job)
		if len(ran) != 2 {
			test.Errorf("%s: the job ran %v apart, want the corpus's runs", row.mode, ran)
		}
		if _, _, found := (integrateJobReplay{directory: job.replayDirectory()}).recorded(wholeTreeStep,
			key); found {
			test.Errorf("%s: a pass was filed", row.mode)
		}
		if !strings.Contains(account.String(), row.why) {
			test.Errorf("%s: the account doesn't say %q:\n%s", row.mode, row.why, account.String())
		}
	}
}
