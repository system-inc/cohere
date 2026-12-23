//go:build !windows

package driver

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A run takes its cache directories' locks many times, and every wait comes out of one bound, or runs that are stuck
// would cost the next its bound again each time. A lock nobody holds is still had once the bound is spent, since each
// take asks at least once.
func TestEveryWaitForALockComesOutOfOneBound(test *testing.T) {
	test.Parallel()
	var waits tableWaits
	take := func(directory string, longest time.Duration, spends time.Duration, isFree bool) time.Duration {
		test.Helper()
		var given time.Duration
		_, isHeld := waits.take(directory, longest, func(asked string, bound time.Duration) (func(), bool) {
			if asked != directory {
				test.Errorf("take of %s asked for %s's lock", directory, asked)
			}
			given = bound
			time.Sleep(spends)
			return func() { /* Nothing is held. */ }, isFree
		})
		if isHeld != isFree {
			test.Errorf("take of %s says held %t, want %t", directory, isHeld, isFree)
		}
		return given
	}
	if given := take("project", tableWriterWait, 30*time.Millisecond, true); given != tableWriterWait {
		test.Errorf("the first take was given %s, want %s", given, tableWriterWait)
	}
	if given := take("runtime", tableWriterWait, 0, true); given > tableWriterWait-30*time.Millisecond || given <= 0 {
		test.Errorf("after 30ms of waiting the next take was given %s, want the rest of %s", given, tableWriterWait)
	}
	if given := take("project", time.Millisecond, 0, false); given != time.Millisecond {
		test.Errorf("a take that may wait 1ms was given %s", given)
	}
	waits.spent = tableWriterWait + time.Millisecond
	for _, isFree := range []bool{true, false} {
		if given := take("project", tableWriterWait, 0, isFree); given != 0 {
			test.Errorf("with the bound spent a take was given %s, want none", given)
		}
	}
}

// A run that saves the format record is still at work, and its caller waits, so a run holding the cache costs it
// tableAnswerWait there and not the whole bound. The record is left as it is, and the run knows the cache was held.
func TestARunStillAtWorkWaitsAShortWhileToWrite(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	invocation := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
	directory := invocation.cacheDirectory(root)
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	release := heldTableLock(test, directory)
	saveError := writeFormatSection(invocation, root, &program.FormatSection{Key: "any"})
	release()
	if !errors.Is(saveError, errorTableHeld) {
		test.Errorf("saving the format record beside a stuck run says %v, want %v", saveError, errorTableHeld)
	}
	if waited := invocation.tableWaits.spent; waited < tableAnswerWait || waited >= tableWriterWait {
		test.Errorf("a run at work waited %s to write, want about %s", waited, tableAnswerWait)
	}
	if !invocation.tableWaits.hasGivenUp() {
		test.Error("the run doesn't know the cache was held")
	}
	reader := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
	if section := readFormatSection(reader, root); section != nil {
		test.Errorf("the format record was written without the lock: %+v", section)
	}
}

// A run somebody is reading beside as it ends waits the read out before it answers, so the run its caller starts next
// finds this one's write under way and waits for it. The lock is asked for by another the moment the answer comes, and
// this run has it.
//
// Not parallel: a run that has answered ignores the interrupt for its whole process, which the test puts back.
func TestARunWaitsOutAReadBeforeItAnswers(test *testing.T) {
	test.Cleanup(func() { signal.Reset(os.Interrupt, syscall.SIGHUP) })
	directory := test.TempDir()
	releaseRead, isRead := holdTableReadLock(directory, 0)
	if !isRead {
		test.Fatal("the read lock was not taken")
	}
	verdict, verdictFile, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: the test's own end of a pipe, read once.
	defer verdict.Close()
	invocation := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
	invocation.verdictFile = verdictFile

	written, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		release, _ := answerHoldingTable(invocation, directory, 0)
		<-written
		release()
	}()
	time.Sleep(2 * time.Millisecond)
	releaseRead()
	if _, readError := verdict.Read(make([]byte, 1)); readError != nil {
		test.Fatal(readError)
	}
	releaseNext, isFree := holdTableReadLock(directory, 0)
	releaseNext()
	close(written)
	<-done
	if isFree {
		test.Error("the run answered without the lock, so the next one reads the table before this one's write")
	}
}

// A run that read nothing the content pack lacks has nothing to save there, so it neither waits for a stuck run nor
// says something was left unwritten.
func TestARunWithNothingToSaveWaitsForNobody(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	named := []string{"--no-fix", "--json", "source/nested/b.ts"}
	for range 3 {
		fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--json")
		fixture.runAs(inProcessRun{}, fixture.root, nil, named...)
	}
	directory := tableDirectoryUnder(test, fixture.root)
	release := heldTableLock(test, directory)
	fixture.runAs(inProcessRun{}, fixture.root, nil, named...)
	notes, isLeft := treeOf(test, directory)["notes-after-return.txt"]
	release()
	if isLeft {
		test.Errorf("a run with nothing to save left a note: %s", notes)
	}
}

// A content pack with nothing new in it is let go without a wait, whoever holds the cache.
func TestAContentPackWithNothingNewWaitsForNobody(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	invocation := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
	if openContentPack(invocation, root) == nil {
		test.Fatal("no content pack was opened, so this proves nothing")
	}
	release := heldTableLock(test, invocation.cacheDirectory(root))
	saveContentPack(invocation)
	release()
	if waited := invocation.tableWaits.spent; waited != 0 || invocation.tableWaits.hasGivenUp() {
		test.Errorf("a run that read nothing new waited %s to save it, and gave up %t", waited,
			invocation.tableWaits.hasGivenUp())
	}
}

// A run whose cache another run holds answers its caller first and waits after, so nobody waits in front of a run that
// is done (#yxryg7y). The lock is let go only once the answer has come, so a run that waited first would have spent its
// whole bound by then, and this one has spent only what it waited after.
//
// Not parallel: a run that has answered ignores the interrupt for its whole process, which the test puts back.
func TestARunAnswersBeforeItWaitsForTheTable(test *testing.T) {
	test.Cleanup(func() { signal.Reset(os.Interrupt, syscall.SIGHUP) })
	directory := test.TempDir()
	releaseStuck := heldTableLock(test, directory)
	verdict, verdictFile, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: the test's own end of a pipe, read once.
	defer verdict.Close()
	invocation := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
	invocation.verdictFile = verdictFile

	held := make(chan bool, 1)
	go func() {
		release, isHeld := answerHoldingTable(invocation, directory, 1)
		release()
		held <- isHeld
	}()
	answer := make([]byte, 1)
	if _, readError := verdict.Read(answer); readError != nil || answer[0] != 1 {
		test.Fatalf("the answer was %v (%v), want 1", answer, readError)
	}
	releaseStuck()
	if !<-held {
		test.Error("the run went without the lock, though it was let go as soon as the answer came")
	}
	if waited := invocation.tableWaits.spent; waited >= tableWriterWait {
		test.Errorf("the run waited %s for a lock let go as soon as it answered, so it waited before it did", waited)
	}
}

// A run stopped partway through its write holds the cache's lock for as long as it lives. The next run says what a run
// with no cache says, with the same exit code, leaves every file of the table as it was, and says the cache was held.
// The run after it, with the lock let go, is told of the write left out, and writes its own.
func TestARunBesideAStuckOneAnswersAndLeavesTheTable(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	json := func(cached bool) (string, int) {
		test.Helper()
		arguments := []string{"--no-fix", "--json"}
		if !cached {
			arguments = append(arguments, "--no-cache")
		}
		return fixture.runAs(inProcessRun{}, fixture.root, nil, arguments...)
	}
	json(true)
	directory := tableDirectoryUnder(test, fixture.root)
	fixture.write("source/a.ts", "export const a: number = 1;\nexport var late = 2;\n")

	release := heldTableLock(test, directory)
	before := treeOf(test, directory)
	cold, coldExit := json(false)
	beside, besideExit := json(true)
	after := treeOf(test, directory)
	// Two more beside it with the same to say, of the kind the run cache never records, which reads no notes. One it
	// does record would take the note before it left its own.
	for range 2 {
		fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--json", "--timing")
	}
	release()

	if ruleSettingsCacheFindings(beside) != ruleSettingsCacheFindings(cold) || besideExit != coldExit ||
		besideExit != 1 {
		test.Errorf("beside a stuck run cohere exits %d and says\n%s\nwant %d and\n%s", besideExit, beside, coldExit,
			cold)
	}
	if summary := summaryOfRun(test, beside); !summary.Cache.Held {
		test.Errorf("the summary doesn't say the cache was held: %+v", summary.Cache)
	}
	delete(after, "notes-after-return.txt")
	for name, text := range before {
		if after[name] != text {
			test.Errorf("%s was written without the lock", name)
		}
	}
	if len(after) != len(before) {
		test.Errorf("the table's folder has %d files, want the %d it had", len(after), len(before))
	}

	next, _ := json(true)
	summary := summaryOfRun(test, next)
	said := slices.DeleteFunc(slices.Clone(summary.Cache.LastRun), func(line string) bool {
		return line != tableNotWritten()
	})
	if summary.Cache.Held || len(said) != 1 {
		test.Errorf("the next run doesn't say once what was left unwritten, or says the cache is held still: %+v",
			summary.Cache)
	}
	// Twice more, since a run over files written this second is not recorded whole.
	json(true)
	json(true)
	if last, _ := json(true); !summaryOfRun(test, last).Cache.Replayed {
		test.Errorf("with the lock let go no run wrote one for the next to replay:\n%s", last)
	}
}

// tableDirectoryUnder is the directory of the one cache table under root, found by its lock.
func tableDirectoryUnder(test *testing.T, root string) string {
	test.Helper()
	var found []string
	for name := range treeOf(test, root) {
		if filepath.Base(name) == "table.lock" {
			found = append(found, filepath.Join(root, filepath.Dir(name)))
		}
	}
	if len(found) != 1 {
		test.Fatalf("%d cache tables under %s, want one: %q", len(found), root, found)
	}
	return found[0]
}

// treeOf is the text of every file under directory, by its path from there.
func treeOf(test *testing.T, directory string) map[string]string {
	test.Helper()
	texts := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return walkError
		}
		text, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		name, relativeError := filepath.Rel(directory, path)
		texts[name] = string(text)
		return relativeError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return texts
}
