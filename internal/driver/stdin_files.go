package driver

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/system-inc/cohere/internal/command_line/sentence"
)

// stdinFilesDefaultJobs is how many records run at once when `--jobs` is not given, or fewer where the machine has
// fewer cores. Measured on #g6fdvd4's 27 files with the shared files and parses: wall is flat from 4 to 16 (2.58 s at
// 4, 2.74 s at 8, 2.78 s at 16) and 4 used the least CPU, since a record's own work is small once the project is read
// and parsed once, so more records only compete for the cores and the memory.
const stdinFilesDefaultJobs = 4

// defineStdinFilesFlags defines `--stdin-files` and `--jobs` on a run's flags, beside the other flags a run defines
// before its own (newRunFlags), since run.go is at the house's length limit; runStdinFiles reads them.
func defineStdinFilesFlags(commandLine *flag.FlagSet) {
	commandLine.Bool("stdin-files", false,
		"with --fix, read framed records of working directory, path and text from stdin and answer each, in order, "+
			"with what --stdin-filepath would print and exit with for it, writing nothing to disk")
	commandLine.Int(
		"jobs",
		0,
		"with --stdin-files, how many records run at once (default: the lesser of 4 and one per core)",
	)
}

// runStdinFilesInvocation is how a record's invocation is run when a test names another way, so it can hold what a
// record is handed and what becomes of one whose run panics; nil is runInvocation. Nil rather than runInvocation
// because naming that in its declaration makes the run, which reaches it, an initialization cycle.
var runStdinFilesInvocation func(*cohereInvocation) int

// errorStdinFilesNeedsFix is the refusal for --stdin-files without --fix, for the reason --stdin-filepath's is
// (errorStdinNeedsFix): every record is answered as --fix would write it.
var errorStdinFilesNeedsFix = errors.New(
	"--stdin-files answers what --fix writes for each file it is given: pass --fix, and --format to format",
)

// runStdinFiles answers many editor saves in one process. It reads records from the run's standard input, each the
// working directory, path and text of one `cohere --fix [--format] --stdin-filepath <path>`, and answers each on the
// standard output with the exit that run would have given, the text it would have printed and what it would have said
// on stderr, in the order the records came (stdin_files_frame.go has the bytes).
//
// Each record is that single run, in this process: a fresh invocation over files of its own, started with the batch's
// flags and the record's path, so the project it is judged in, its settings, its ignores and its engine are the single
// run's, and an answer is the one a process started for the record would have given. Records run at most Jobs at once,
// and their own programs are held only while they run, but the batch keeps every file any record read, and each such
// file's parse, until it ends (stdinFilesShared), so its memory grows with the project files its records reach.
//
// A record that fails is answered as failed and the rest go on: a frame the batch cannot run, or a panic in the
// record's own goroutine, is answered status 2. A panic on a goroutine the compiler starts can't be caught there, and
// ends the process with exit 2, as one ends a single run. A stream that is truncated or declares a field past the limit
// ends the batch with exit 2 after every complete record before it is answered.
func runStdinFiles(
	invocation *cohereInvocation,
	commandLine *flag.FlagSet,
) (runEnd, error) {
	flagValue := flagValueOf(commandLine)
	switchOn := func(name string) bool { return flagValue(name) == "true" }
	jobCount, jobsError := strconv.Atoi(flagValue("jobs"))
	switch {
	case !switchOn("stdin-files"):
		return runEnd{}, errors.New(
			"--jobs is how many --stdin-files records run at once, and --stdin-files was not named",
		)
	case !switchOn("fix") || switchOn("no-fix") || switchOn("types") || switchOn("lint"):
		return runEnd{}, errorStdinFilesNeedsFix
	case len(commandLine.Args()) > 0:
		return runEnd{}, errors.New("--stdin-files takes its files from standard input, so no path may be named")
	case jobsError != nil || jobCount < 0:
		return runEnd{}, fmt.Errorf("--jobs is %s, and it is a count of records, 1 or more, or 0 for the default",
			flagValue("jobs"))
	}
	named := map[string]bool{}
	commandLine.Visit(func(set *flag.Flag) { named[set.Name] = true })
	if named["stdin-filepath"] {
		return runEnd{}, errors.New(
			"--stdin-files and --stdin-filepath contradict each other: one answers many files " +
				"from standard input, and the other one",
		)
	}
	// The process lives for every record, so it collects (collectForManyRecords).
	collectForManyRecords()
	workers := jobCount
	if workers == 0 {
		workers = min(stdinFilesDefaultJobs, runtime.GOMAXPROCS(0))
	}

	// The record's own run is given the batch's flags but these: it is one file's, and it keeps nothing.
	recordFlags := []string{"--no-cache"}
	commandLine.Visit(func(set *flag.Flag) {
		if set.Name != "stdin-files" && set.Name != "jobs" {
			recordFlags = append(recordFlags, "--"+set.Name+"="+set.Value.String())
		}
	})

	writer := invocation.streams.output
	if _, writeError := writer.WriteString(stdinFilesMagic); writeError != nil {
		return runEnd{}, writeError
	}
	if flushError := writer.Flush(); flushError != nil {
		return runEnd{}, flushError
	}
	reader := bufio.NewReader(invocation.streams.inputFile)
	if magicError := readStdinFilesMagic(reader); magicError != nil {
		return stdinFilesEnd(invocation, magicError), nil
	}

	// order holds the records in the order they came, jobs the ones not yet taken by a worker. Both are bounded, so the
	// reader stops when the workers and the writer are behind.
	type pending struct {
		record stdinFilesRecord
		answer stdinFilesAnswer
		done   chan struct{}
	}
	order := make(chan *pending, 2*workers)
	jobs := make(chan *pending, 2*workers)
	var readError error
	// stopped is set by the writer on its first failed write: nobody can read an answer now, so no more records are
	// taken or run. The writer goes on draining order, so nothing waits on it.
	var stopped atomic.Bool
	go func() {
		defer close(order)
		defer close(jobs)
		for !stopped.Load() {
			record, recordError := readStdinFilesRecord(reader)
			if recordError != nil {
				if !errors.Is(recordError, io.EOF) {
					readError = recordError
				}
				return
			}
			next := &pending{record: record, done: make(chan struct{})}
			order <- next
			jobs <- next
		}
	}()
	shared := newStdinFilesShared()
	var workersDone sync.WaitGroup
	for range workers {
		workersDone.Go(func() {
			for next := range jobs {
				if !stopped.Load() {
					next.answer = answerStdinFilesRecord(invocation, recordFlags, workers, shared, next.record)
				}
				close(next.done)
			}
		})
	}

	var writeError error
	for next := range order {
		<-next.done
		if writeError == nil {
			writeError = writeStdinFilesAnswer(writer, next.answer)
			if writeError != nil {
				stopped.Store(true)
			}
		}
	}
	workersDone.Wait()
	if writeError != nil {
		return runEnd{}, fmt.Errorf("writing an answer: %w", writeError)
	}
	if readError != nil {
		return stdinFilesEnd(invocation, readError), nil
	}
	return runEnd{}, nil
}

// stdinFilesEnd is the end of a batch whose input could not be read as records: the reason on stderr, and exit 2, the
// code a flag the run refuses ends with.
func stdinFilesEnd(invocation *cohereInvocation, reason error) runEnd {
	fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", sentence.FromError(reason))
	return runEnd{exitCode: 2, skipsRunCache: true}
}

// answerStdinFilesRecord runs one record as the single run it stands for, and never panics or returns without an
// answer: whatever happens to it is its status.
func answerStdinFilesRecord(
	invocation *cohereInvocation,
	recordFlags []string,
	workers int,
	shared *stdinFilesShared,
	record stdinFilesRecord,
) (answer stdinFilesAnswer) {
	answer.Path = record.Path
	defer func() {
		if recovered := recover(); recovered != nil {
			answer = stdinFilesAnswer{
				Status: 2,
				Path:   record.Path,
				Errors: fmt.Appendf(
					nil,
					"cohere: %s\npanic: %v\n\n%s",
					"this record panicked",
					recovered,
					debug.Stack(),
				),
			}
		}
	}()
	refuse := func(reason string) stdinFilesAnswer {
		return stdinFilesAnswer{Status: 2, Path: record.Path, Errors: fmt.Appendf(nil, "cohere: %s\n", reason)}
	}

	if record.Path == "" {
		return refuse("a record names no path, so there is no file to answer for")
	}
	directory := record.WorkingDirectory
	if directory == "" {
		if invocation.workingDirectoryError != nil {
			return refuse(sentence.FromError(fmt.Errorf("resolving the working directory: %w",
				invocation.workingDirectoryError)))
		}
		directory = invocation.workingDirectory
	}
	if !filepath.IsAbs(directory) {
		return refuse(fmt.Sprintf("the working directory of %s is %q, and it is not absolute", record.Path, directory))
	}
	if information, statError := os.Stat(directory); statError != nil || !information.IsDir() {
		return refuse(
			fmt.Sprintf("the working directory of %s, %s, is not a directory that exists", record.Path, directory),
		)
	}

	files, filesError := newStdinFilesRecordFiles(invocation.temporaryDirectory(), record.Text)
	if filesError != nil {
		return refuse(sentence.FromError(fmt.Errorf("making the files this record runs over: %w", filesError)))
	}
	defer files.remove()

	invocation.environmentLock.Lock()
	environment := slices.Clone(invocation.environment)
	invocation.environmentLock.Unlock()
	arguments := slices.Concat([]string{invocation.programName()}, recordFlags,
		[]string{"--stdin-filepath=" + record.Path})
	recordInvocation := newRequestInvocation(Request{
		Arguments:         arguments,
		Environment:       environment,
		WorkingDirectory:  directory,
		Executable:        invocation.executable,
		ExecutableError:   invocation.executableError,
		ParentProcess:     invocation.parentProcess,
		RunningExecutable: invocation.runningExecutable,
		Self:              invocation.self,
		Input:             files.input,
		Output:            files.output,
		Errors:            files.errors,
		Started:           time.Now(),
		Provenance:        invocation.provenance,
	})
	recordInvocation.stdinShared = shared
	if workers > 1 {
		recordInvocation.stdinCheckers = 1
	}
	runRecord := runStdinFilesInvocation
	if runRecord == nil {
		runRecord = runInvocation
	}
	exitCode := runRecord(recordInvocation)

	text, errorsText, readError := files.read()
	if readError != nil {
		return refuse(sentence.FromError(fmt.Errorf("reading what this record answered: %w", readError)))
	}
	// A run that was ended without a code of its own is a failure, as the caller of a process reads one.
	status := uint32(1)
	if exitCode >= 0 {
		status = uint32(exitCode)
	}
	return stdinFilesAnswer{Status: status, Path: record.Path, Text: text, Errors: errorsText}
}
