package driver

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// encodeStdinFilesRecord is a request as the protocol spells it, written here from the protocol's description and not
// from the reader's code, so a frame both wrongly share is not read as right.
func encodeStdinFilesRecord(record stdinFilesRecord) []byte {
	var frame []byte
	for _, field := range [][]byte{[]byte(record.WorkingDirectory), []byte(record.Path), record.Text} {
		frame = binary.BigEndian.AppendUint64(frame, uint64(len(field)))
		frame = append(frame, field...)
	}
	return frame
}

// stdinFilesInput is a whole request stream: the header, then each record.
func stdinFilesInput(records ...stdinFilesRecord) string {
	input := []byte(stdinFilesMagic)
	for _, record := range records {
		input = append(input, encodeStdinFilesRecord(record)...)
	}
	return string(input)
}

// readStdinFilesAnswers parses a response stream, which opens with the header and holds whole answers.
func readStdinFilesAnswers(test *testing.T, output string) []stdinFilesAnswer {
	test.Helper()
	reader := bytes.NewReader([]byte(output))
	opening := make([]byte, len(stdinFilesMagic))
	if _, readError := io.ReadFull(reader, opening); readError != nil || string(opening) != stdinFilesMagic {
		test.Fatalf("the response does not open with the header: %q, %v", output, readError)
	}
	var answers []stdinFilesAnswer
	for reader.Len() > 0 {
		var status [4]byte
		if _, readError := io.ReadFull(reader, status[:]); readError != nil {
			test.Fatalf("an answer ends inside its status: %v", readError)
		}
		answer := stdinFilesAnswer{Status: binary.BigEndian.Uint32(status[:])}
		for _, field := range []*[]byte{new([]byte), &answer.Text, &answer.Errors} {
			var length [8]byte
			if _, readError := io.ReadFull(reader, length[:]); readError != nil {
				test.Fatalf("an answer ends inside a length: %v", readError)
			}
			*field = make([]byte, binary.BigEndian.Uint64(length[:]))
			if _, readError := io.ReadFull(reader, *field); readError != nil {
				test.Fatalf("an answer ends inside a field: %v", readError)
			}
			if field != &answer.Text && field != &answer.Errors {
				answer.Path = string(*field)
			}
		}
		answers = append(answers, answer)
	}
	return answers
}

// runStdinFilesForTest runs `cohere --fix --format --stdin-files` in directory over records, and returns the answers
// its response holds, what it said on stderr and its exit.
func runStdinFilesForTest(
	test *testing.T,
	run inProcessRun,
	directory string,
	records []stdinFilesRecord,
	arguments ...string,
) ([]stdinFilesAnswer, string, int) {
	test.Helper()
	run.input = stdinFilesInput(records...)
	output, stderr, code := runInProcessApartAs(test, run, directory, nil,
		append([]string{"--fix", "--format", "--stdin-files"}, arguments...)...)
	if output == "" {
		return nil, stderr, code
	}
	return readStdinFilesAnswers(test, output), stderr, code
}

const (
	stdinFilesUnfixed  = "export function value(): number {\n  const   first = 1\n  debugger;\n    return first }\n"
	stdinFilesQuoted   = "export const quote  =  \"x\";\n  debugger;\n"
	stdinFilesBrokenTs = "export function value(: number {\n"
	stdinFilesGoBuffer = "package probe\nfunc  Value( ) int {\n  return  2 }\n"
)

// TestStdinFilesAnswersInOrderAndSurvivesAPanic holds the three promises of the pool: the answers are in the order the
// records came whichever finishes first, a record that panics is answered failed with the stack and the records after
// it are answered, and a record's run is handed what a lone save would have, its cache off, no verdict descriptor, and
// one checker while records run side by side.
//
// Not parallel: it swaps runStdinFilesInvocation, which every batch in the package reads.
func TestStdinFilesAnswersInOrderAndSurvivesAPanic(test *testing.T) {
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	records := []stdinFilesRecord{
		{root, "Slow.ts", []byte("export const a = 1;\n")},
		{root, "Panics.ts", []byte("export const b = 1;\n")},
		{root, "Fast.ts", []byte("export const c = 1;\n")},
	}

	var lock sync.Mutex
	var finished []string
	var handed []*cohereInvocation
	fastFinished := make(chan struct{})
	original := runStdinFilesInvocation
	test.Cleanup(func() { runStdinFilesInvocation = original })
	runStdinFilesInvocation = func(invocation *cohereInvocation) int {
		path := ""
		for _, argument := range invocation.arguments {
			if value, found := strings.CutPrefix(argument, "--stdin-filepath="); found {
				path = value
			}
		}
		lock.Lock()
		handed = append(handed, invocation)
		lock.Unlock()
		switch path {
		case "Slow.ts":
			// Slow by waiting for the fast one, so it finishes last on a machine of any speed.
			waitForRecords(fastFinished)
		case "Panics.ts":
			panic("a printer broke")
		}
		code := runInvocation(invocation)
		lock.Lock()
		finished = append(finished, path)
		lock.Unlock()
		if path == "Fast.ts" {
			close(fastFinished)
		}
		return code
	}

	answers, stderr, code := runStdinFilesForTest(test, inProcessRun{}, root, records, "--jobs=3")
	if code != 0 {
		test.Fatalf("the batch exited %d:\n%s", code, stderr)
	}
	if finished[len(finished)-1] != "Slow.ts" {
		test.Fatalf("the control failed: the slow record did not finish last (%v), so order proves nothing", finished)
	}
	var paths []string
	for _, answer := range answers {
		paths = append(paths, answer.Path)
	}
	if !slices.Equal(paths, []string{"Slow.ts", "Panics.ts", "Fast.ts"}) {
		test.Fatalf("the answers are not in the order of the records: %v", paths)
	}
	if answers[1].Status != 2 || !strings.Contains(string(answers[1].Errors), "a printer broke") ||
		!strings.Contains(string(answers[1].Errors), "goroutine") || len(answers[1].Text) != 0 {
		test.Errorf("the panic is not answered as failed with its stack: exit %d, text %q, stderr:\n%s",
			answers[1].Status, answers[1].Text, answers[1].Errors)
	}
	if answers[0].Status != 0 || answers[2].Status != 0 || string(answers[2].Text) != "export const c = 1;\n" {
		test.Errorf("the records around the panic were not answered: %d %q, %d %q", answers[0].Status,
			answers[0].Text, answers[2].Status, answers[2].Text)
	}
	for _, invocation := range handed {
		if !slices.Contains(invocation.arguments, "--no-cache") {
			test.Errorf("a record's run was not given --no-cache: %v", invocation.arguments)
		}
		if invocation.verdictFile != nil {
			test.Errorf("a record's run was handed the verdict descriptor")
		}
		if invocation.stdinCheckers != 1 {
			test.Errorf("a record's run among several was built with %d checkers, not 1", invocation.stdinCheckers)
		}
	}

	handed = nil
	if _, _, soloCode := runStdinFilesForTest(test, inProcessRun{}, root, records[2:], "--jobs=1"); soloCode != 0 {
		test.Fatalf("the solo batch exited %d", soloCode)
	}
	if len(handed) != 1 || handed[0].stdinCheckers != 0 {
		test.Errorf("a record that runs alone is given the build's default checkers: %v", handed)
	}
}

// TestStdinFilesFramesAnyBytes holds the framing: a text or a path holding every byte value, a text that is itself a
// whole request, and an empty text, each come back as typed through a file type nothing formats, byte for byte, because
// every field is read by its length and no byte means anything else.
func TestStdinFilesFramesAnyBytes(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, nil)

	everyByte := make([]byte, 0, 256)
	for value := range 256 {
		everyByte = append(everyByte, byte(value))
	}
	pathBytes := []byte("odd")
	for value := 1; value < 256; value++ {
		if value != '/' && value != '\\' {
			pathBytes = append(pathBytes, byte(value))
		}
	}
	pathBytes = append(pathBytes, ".txt"...)
	nested := encodeStdinFilesRecord(stdinFilesRecord{root, "Inner.txt", []byte("inner")})
	records := []stdinFilesRecord{
		{root, "Bytes.txt", everyByte},
		{root, string(pathBytes), []byte("path")},
		{root, "Request.txt", append([]byte(stdinFilesMagic), nested...)},
		{root, "Empty.txt", nil},
		{root, "Last.txt", bytes.Repeat(everyByte, 300)},
	}
	answers, stderr, code := runStdinFilesForTest(test, inProcessRun{}, root, records)
	if code != 0 || len(answers) != len(records) {
		test.Fatalf("exit %d, %d answers for %d records:\n%s", code, len(answers), len(records), stderr)
	}
	for index, answer := range answers {
		if answer.Status != 0 || answer.Path != records[index].Path || !bytes.Equal(answer.Text, records[index].Text) {
			test.Errorf(
				"record %d (%q) did not come back as typed: exit %d, path %q, %d of %d bytes\n%s",
				index,
				records[index].Path,
				answer.Status,
				answer.Path,
				len(answer.Text),
				len(records[index].Text),
				answer.Errors,
			)
		}
	}
}

// TestStdinFilesRefusesWhatItCannotRead holds the ends of a stream: a header that is not this protocol's, a length past
// the limit, and a record cut short, each exit 2 with the reason on stderr, and the records before the cut answered.
func TestStdinFilesRefusesWhatItCannotRead(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	good := stdinFilesRecord{root, "Good.txt", []byte("good\n")}
	goodFrame := encodeStdinFilesRecord(good)
	overLimit := binary.BigEndian.AppendUint64(nil, stdinFilesFieldLimit+1)

	for _, testCase := range []struct {
		name     string
		input    string
		answered int
		stderr   string
	}{
		{"empty input", "", 0, "does not begin with its"},
		{"another protocol", "GET / HTTP/1.1\r\n", 0, "another protocol or another version"},
		{"another version", "CHSTDIN\x02", 0, "another protocol or another version"},
		{"a length past the limit", stdinFilesMagic + string(goodFrame) + string(overLimit), 1, "over the limit"},
		{"cut inside a length", stdinFilesMagic + string(goodFrame) + "\x00\x00\x00", 1, "ended inside a record"},
		{"cut inside a field", stdinFilesMagic + string(goodFrame) + string(goodFrame[:len(goodFrame)-3]), 1,
			"ended inside a record"},
		{"cut between fields", stdinFilesMagic + string(goodFrame) + string(goodFrame[:8+len(root)]), 1,
			"ended inside a record"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			run := inProcessRun{input: testCase.input}
			output, stderr, code := runInProcessApartAs(test, run, root, nil, "--fix", "--stdin-files")
			if code != 2 || !strings.Contains(stderr, testCase.stderr) {
				test.Fatalf("exit %d, wanted 2 and %q on stderr:\n%s", code, testCase.stderr, stderr)
			}
			if got := len(readStdinFilesAnswers(test, output)); got != testCase.answered {
				test.Errorf("%d records answered before the refusal, wanted %d", got, testCase.answered)
			}
		})
	}

	test.Run("a frame the batch cannot run", func(test *testing.T) {
		test.Parallel()
		answers, stderr, code := runStdinFilesForTest(test, inProcessRun{}, root, []stdinFilesRecord{
			{root, "", []byte("x")},
			{"relative/directory", "Relative.txt", []byte("x")},
			{filepath.Join(root, "missing"), "Missing.txt", []byte("x")},
			good,
		})
		if code != 0 || len(answers) != 4 {
			test.Fatalf("exit %d, %d answers:\n%s", code, len(answers), stderr)
		}
		for index, want := range []string{"names no path", "not absolute", "not a directory that exists"} {
			if answers[index].Status != 2 || !strings.Contains(string(answers[index].Errors), want) {
				test.Errorf("record %d: exit %d, wanted 2 and %q:\n%s", index, answers[index].Status, want,
					answers[index].Errors)
			}
		}
		if answers[3].Status != 0 || string(answers[3].Text) != "good\n" {
			test.Errorf("the record after the refused ones was not answered: %d %q", answers[3].Status, answers[3].Text)
		}
	})
}

// TestStdinFilesRefusesFlagsThatContradictIt: the batch answers what --fix writes, for files on stdin, so each of
// --stdin-filepath, a path, a missing --fix and a --jobs with nothing to run is a refusal before it reads a byte.
func TestStdinFilesRefusesFlagsThatContradictIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	for _, arguments := range [][]string{
		{"--format", "--stdin-files"},
		{"--fix", "--no-fix", "--stdin-files"},
		{"--fix", "--types", "--stdin-files"},
		{"--fix", "--stdin-files", "--stdin-filepath", "Producer.ts"},
		{"--fix", "--stdin-files", "Producer.ts"},
		{"--fix", "--stdin-files", "--jobs=-1"},
		{"--fix", "--jobs=2"},
	} {
		run := inProcessRun{input: stdinFilesMagic}
		output, stderr, code := runInProcessApartAs(test, run, root, nil, arguments...)
		if code == 0 || output != "" || stderr == "" {
			test.Errorf(
				"%v: exit %d, wanted a refusal on stderr and nothing on stdout:\n%q\n%s",
				arguments,
				code,
				output,
				stderr,
			)
		}
	}
}

// TestStdinFilesLeavesNothingBehind: a batch makes files for each record and removes each, and a second batch in the
// same process answers as the first did.
func TestStdinFilesLeavesNothingBehind(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	temporary := test.TempDir()
	records := []stdinFilesRecord{{root, "Producer.ts", []byte(stdinFilesUnfixed)}, {root, "Data.txt", []byte("x\n")}}

	var first []stdinFilesAnswer
	for round := range 2 {
		run := inProcessRun{input: stdinFilesInput(records...)}
		output, stderr, code := runInProcessApartAs(test, run, root, []string{"TMPDIR=" + temporary, "TMP=" + temporary,
			"TEMP=" + temporary}, "--fix", "--format", "--stdin-files")
		if code != 0 {
			test.Fatalf("round %d exited %d:\n%s", round, code, stderr)
		}
		answers := readStdinFilesAnswers(test, output)
		if round == 0 {
			first = answers
		} else if !slices.EqualFunc(first, answers, func(left stdinFilesAnswer, right stdinFilesAnswer) bool {
			return left.Status == right.Status &&
				bytes.Equal(left.Text, right.Text) &&
				bytes.Equal(left.Errors, right.Errors)
		}) {
			test.Errorf("the second batch answered differently from the first")
		}
		left, readError := os.ReadDir(temporary)
		if readError != nil && !errors.Is(readError, os.ErrNotExist) {
			test.Fatal(readError)
		}
		if len(left) != 0 {
			var names []string
			for _, entry := range left {
				names = append(names, entry.Name())
			}
			test.Errorf("round %d left %d files in the temporary directory: %s", round, len(left), fmt.Sprint(names))
		}
	}
}

// TestStdinFilesRecordsShareTheDiskAndTheParses holds what the batch is for: records over one project are built over
// one layer of disk reads and one cache of parses, so the second record asks the disk and the parser for nothing the
// first asked. The records save three different texts of one file, so the buffer is never what is shared, and run one
// at a time, so what each added to the layer and the cache is its own.
//
// Not parallel: it swaps runStdinFilesInvocation, which every batch in the package reads.
func TestStdinFilesRecordsShareTheDiskAndTheParses(test *testing.T) {
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	records := []stdinFilesRecord{
		{root, "Producer.ts", []byte(stdinFilesUnfixed)},
		{root, "Producer.ts", []byte("export const second  =  2\n")},
		{root, "Producer.ts", []byte("export const third  =  3\n")},
	}

	type snapshot struct {
		shared *stdinFilesShared
		files  int
		parses int
	}
	var lock sync.Mutex
	var snapshots []snapshot
	test.Cleanup(func() { runStdinFilesInvocation = nil })
	runStdinFilesInvocation = func(invocation *cohereInvocation) int {
		code := runInvocation(invocation)
		taken := snapshot{shared: invocation.stdinShared}
		if taken.shared != nil {
			taken.files, taken.parses = taken.shared.files.Length(), taken.shared.parses.Length()
		}
		lock.Lock()
		snapshots = append(snapshots, taken)
		lock.Unlock()
		return code
	}

	answers, stderr, code := runStdinFilesForTest(test, inProcessRun{}, root, records, "--jobs=1")
	if code != 0 || len(answers) != len(records) || len(snapshots) != len(records) {
		test.Fatalf("exit %d, %d answers and %d runs for %d records:\n%s", code, len(answers), len(snapshots),
			len(records), stderr)
	}
	if snapshots[0].shared == nil ||
		snapshots[1].shared != snapshots[0].shared ||
		snapshots[2].shared != snapshots[0].shared {
		test.Fatalf("the records were not handed one layer and cache: %p %p %p", snapshots[0].shared,
			snapshots[1].shared, snapshots[2].shared)
	}
	// Consumer.ts and Sibling.ts are project files the record does not overlay, so each is read and parsed once.
	if snapshots[0].files == 0 || snapshots[0].parses < 2 {
		test.Fatalf(
			"the first record read %d paths and parsed %d project files, so the control failed: nothing was shared",
			snapshots[0].files,
			snapshots[0].parses,
		)
	}
	for index := 1; index < len(snapshots); index++ {
		if snapshots[index].files != snapshots[0].files || snapshots[index].parses != snapshots[0].parses {
			test.Errorf("record %d asked the disk or the parser again: %d paths and %d parses after it, "+
				"%d and %d after the first", index+1, snapshots[index].files, snapshots[index].parses,
				snapshots[0].files, snapshots[0].parses)
		}
	}
	if !strings.Contains(string(answers[1].Text), "second") || strings.Contains(string(answers[1].Text), "first") {
		test.Errorf("the second record was answered from another record's text:\n%s", answers[1].Text)
	}
}

const (
	// recordHoldDeadline is how long the records of a pool that is wide enough may take to arrive on any machine.
	recordHoldDeadline = 30 * time.Second
	// recordHoldMoment is how long a full pool is held for a record too many to show itself. A machine too slow to show
	// one in it passes a pool that is too wide, and never fails one that isn't.
	recordHoldMoment = 200 * time.Millisecond
)

// waitForRecords waits for happened, for as long as any machine may take (recordHoldDeadline). What never happens
// leaves the test to its own assertions, which then fail.
func waitForRecords(happened <-chan struct{}) {
	select {
	case <-happened:
	case <-time.After(recordHoldDeadline):
	}
}

// recordHold keeps a batch's records from finishing until want of them run at once, so how many a pool runs is counted
// at any speed of the machine: a slow one takes longer to bring them together and never brings fewer.
type recordHold struct {
	want int
	// full is closed as the want-th record arrives, over as one more than want does, and release once the records may
	// finish.
	full, over, release chan struct{}

	lock            sync.Mutex
	running, widest int
	isFull, isOver  bool
}

// newRecordHold is a hold for a pool that should run want records at once.
func newRecordHold(want int) *recordHold {
	return &recordHold{want: want, full: make(chan struct{}), over: make(chan struct{}), release: make(chan struct{})}
}

// run is one record's run: it arrives, waits to be let go, and leaves.
func (hold *recordHold) run(*cohereInvocation) int {
	hold.lock.Lock()
	hold.running++
	hold.widest = max(hold.widest, hold.running)
	if hold.running == hold.want && !hold.isFull {
		hold.isFull = true
		close(hold.full)
	}
	if hold.running > hold.want && !hold.isOver {
		hold.isOver = true
		close(hold.over)
	}
	hold.lock.Unlock()
	<-hold.release
	hold.lock.Lock()
	hold.running--
	hold.lock.Unlock()
	return 0
}

// letGo lets the records finish once want have arrived and one more has had a moment to. A pool too small never brings
// want together, so only then does the wait reach its deadline, which leaves widest at how many did arrive.
func (hold *recordHold) letGo() {
	defer close(hold.release)
	select {
	case <-hold.full:
	case <-time.After(recordHoldDeadline):
		return
	}
	select {
	case <-hold.over:
	case <-time.After(recordHoldMoment):
	}
}

// TestStdinFilesRunsFewRecordsAtOnceByDefault: without `--jobs` a batch runs the lesser of 4 and one per core at once,
// and with it exactly that many. The records are held in the seam until that many run together (recordHold).
//
// Not parallel: it swaps runStdinFilesInvocation, which every batch in the package reads, and the process's core count.
func TestStdinFilesRunsFewRecordsAtOnceByDefault(test *testing.T) {
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	var records []stdinFilesRecord
	for range 24 {
		records = append(records, stdinFilesRecord{root, "Data.txt", []byte("x\n")})
	}

	test.Cleanup(func() { runStdinFilesInvocation = nil })
	// The machine's own count, read now: read inside the cleanup it would be the last case's.
	previous := runtime.GOMAXPROCS(0)
	test.Cleanup(func() { runtime.GOMAXPROCS(previous) })
	for _, testCase := range []struct {
		cores     int
		arguments []string
		want      int
	}{
		{8, nil, 4},
		{2, nil, 2},
		{8, []string{"--jobs=2"}, 2},
		{8, []string{"--jobs=6"}, 6},
	} {
		runtime.GOMAXPROCS(testCase.cores)
		hold := newRecordHold(testCase.want)
		runStdinFilesInvocation = hold.run
		go hold.letGo()
		if _, stderr, code := runStdinFilesForTest(
			test,
			inProcessRun{},
			root,
			records,
			testCase.arguments...,
		); code != 0 {
			test.Fatalf("%v exited %d:\n%s", testCase.arguments, code, stderr)
		}
		if hold.widest != testCase.want {
			test.Errorf("%d cores and %v brought %d records together, want %d", testCase.cores, testCase.arguments,
				hold.widest, testCase.want)
		}
	}
}

// TestStdinFilesStopsRunningRecordsOnceAnAnswerCannotBeWritten: when the reader of a batch's output goes away, the
// batch stops taking records, so it does not run the rest of a long input for nobody. The output is a pipe whose
// reading end this test closes after the header and the first answer, so every later write fails, which
// runRequestForTest takes as the run's output file (runInProcessApartAs makes its own files, which cannot fail). Every
// record but the first waits in the seam until the pipe is closed, so the failure lands while the input still has
// records to run, and after it a batch can be ahead of its writer by the few its queues hold and no more.
//
// Not parallel: it swaps runStdinFilesInvocation, which every batch in the package reads.
func TestStdinFilesStopsRunningRecordsOnceAnAnswerCannotBeWritten(test *testing.T) {
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	const given = 60
	records := make([]stdinFilesRecord, given)
	for index := range records {
		records[index] = stdinFilesRecord{root, "Data.txt", []byte("x\n")}
	}

	var ran atomic.Int64
	outputClosed := make(chan struct{})
	test.Cleanup(func() { runStdinFilesInvocation = nil })
	runStdinFilesInvocation = func(*cohereInvocation) int {
		if ran.Add(1) > 1 {
			waitForRecords(outputClosed)
		}
		return 0
	}

	reading, writing, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: closing the reading end is how this test ends the batch's output, so a second close loses nothing.
	test.Cleanup(func() { _ = reading.Close() })
	skip := func(count uint64) bool {
		_, readError := io.ReadFull(reading, make([]byte, count))
		return readError == nil
	}
	go func() {
		// The header, then one whole answer (its status, then three fields), and then nobody reads.
		if skip(uint64(len(stdinFilesMagic))) && skip(4) {
			for range 3 {
				var length [8]byte
				if _, readError := io.ReadFull(reading, length[:]); readError != nil ||
					!skip(binary.BigEndian.Uint64(length[:])) {
					break
				}
			}
		}
		// Ignored: this is the close the test is about, and a failed one leaves the writer succeeding, which the
		// test's own assertion on how many records ran reports.
		_ = reading.Close()
		close(outputClosed)
	}()
	errorsFile, createError := os.CreateTemp(test.TempDir(), "errors")
	if createError != nil {
		test.Fatal(createError)
	}

	code := runRequestForTest(test, inProcessRun{input: stdinFilesInput(records...)}, root, nil, writing, errorsFile,
		[]string{"--fix", "--format", "--stdin-files", "--jobs=1"})
	if code == 0 {
		test.Errorf("the batch exited 0 though its answers could not be written")
	}
	if said := readForTest(test, errorsFile.Name()); !strings.Contains(said, "riting an answer") {
		test.Errorf("the failed write was not said: %q", said)
	}
	if ran.Load() == 0 || ran.Load() >= given/3 {
		test.Errorf("the batch ran %d of %d records after its output failed, want a few and well under all", ran.Load(),
			given)
	}
}
