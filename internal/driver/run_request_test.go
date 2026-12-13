package driver

import (
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/go_telemetry"
)

// isolatedInvocation is a run's state as TestMain makes testInvocation, made afresh for one parallel test: streams of
// its own, so what the run prints is written through that test's buffered writer alone, and the environment,
// output settings, command line, directory, executable and provenance testInvocation holds. Only a function that
// makes the copy reads testInvocation, here, so a parallel test never writes through the one the serial tests share.
func isolatedInvocation() *cohereInvocation {
	testInvocation.environmentLock.Lock()
	environment := slices.Clone(testInvocation.environment)
	testInvocation.environmentLock.Unlock()
	invocation := isolatedInvocationOver(environment)
	invocation.workingDirectory, invocation.workingDirectoryError =
		testInvocation.workingDirectory, testInvocation.workingDirectoryError
	return invocation
}

// ownRunStreams is streams of a run's own over the test process's files, named as TestMain names testInvocation's,
// so what it prints is written through a buffered writer no other run holds.
func ownRunStreams() *runStreams {
	runStreams := newRunStreams(os.Stdin, os.Stdout, os.Stderr)
	runStreams.program = os.Args[0]
	return runStreams
}

// testExecutable is the path of the running test binary, as TestMain names it, which no test changes.
func testExecutable() string {
	return testInvocation.executable
}

// isolatedInvocationOver is isolatedInvocation over environment, in the directory of testInvocation's.
func isolatedInvocationOver(environment []string) *cohereInvocation {
	invocation := newCohereInvocation(ownRunStreams(), nil, environment, testInvocation.started)
	invocation.output = testInvocation.output
	invocation.arguments = testInvocation.arguments
	invocation.workingDirectory = testInvocation.workingDirectory
	invocation.executable, invocation.executableError = testInvocation.executable, testInvocation.executableError
	invocation.provenance = testInvocation.provenance
	return invocation
}

// testInvocationIn is a run's state for a test of its own: streams of its own (isolatedInvocation's), output,
// command line and executable of testInvocation's, standing in directory, with variables over the test process's
// environment, each `NAME=value`. A test that hands a run a variable or a directory this way sets nothing of the
// process's.
func testInvocationIn(directory string, variables ...string) *cohereInvocation {
	invocation := isolatedInvocationOver(os.Environ())
	for _, variable := range variables {
		name, value, _ := strings.Cut(variable, "=")
		invocation.setEnvironment(name, value)
	}
	invocation.workingDirectory = directory
	return invocation
}

// seamFixture is one project of its own, a fixture for a run in process: its root, and the environment a run of it
// is handed, with a home and a cache directory of its own.
type seamFixture struct {
	root        string
	environment []string
}

// newSeamFixture writes a project of files, each name, slashed below the root, to its contents, in a directory of its
// own.
func newSeamFixture(test *testing.T, files map[string]string) seamFixture {
	test.Helper()
	// Its links resolved, as a process the directory is handed to reads it back from the system (os.Getwd), so a
	// run in process and the binary name the same directory.
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	// Go's telemetry off in it, so no go a Go fixture's cohere-go child runs starts a child writing into it after.
	home := go_telemetry.OffHome(test)
	written := map[string]string{".gitignore": ".cache/\n"}
	maps.Copy(written, files)
	for name, contents := range written {
		path := filepath.Join(root, filepath.FromSlash(name))
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	environment := append(withoutVariables(os.Environ(), "HOME", "XDG_CACHE_HOME"),
		"HOME="+home, "XDG_CACHE_HOME="+filepath.Join(home, "cache"))
	return seamFixture{root: root, environment: environment}
}

// newTypeScriptSeamFixture is a TypeScript project holding one file, index.ts, with source, beside a tsconfig that
// includes it.
func newTypeScriptSeamFixture(test *testing.T, source string) seamFixture {
	test.Helper()
	return newSeamFixture(test, map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "es2022", "module": "esnext" }, ` +
			`"include": ["*.ts"] }` + "\n",
		"index.ts": source,
	})
}

// newGoSeamFixture is a Go module holding one file, main.go, with source, which a run checks through a cohere-go
// child.
func newGoSeamFixture(test *testing.T, source string) seamFixture {
	test.Helper()
	return newSeamFixture(test, map[string]string{
		"go.mod":  "module example.com/seam\n\ngo 1.24\n",
		"main.go": source,
	})
}

// seamResult is what a run in process printed and the code it ended with.
type seamResult struct {
	output   string
	errors   string
	exitCode int
}

// runRequestIn runs cohere in this process through the seam, a request of seamRequestIn's, and returns what it
// printed and the code it ended with.
func runRequestIn(test *testing.T, fixture seamFixture, executable string, arguments ...string) seamResult {
	test.Helper()
	request := seamRequestIn(test, fixture, executable, arguments...)
	return seamResultOf(test, request, RunRequest(request))
}

// seamRequestIn is a request for a run through the seam in fixture's root, with arguments after the program's name,
// executable as the cohere it starts children from, and files of its own for its three streams, which seamResultOf
// reads back once the run is over.
func seamRequestIn(test *testing.T, fixture seamFixture, executable string, arguments ...string) Request {
	test.Helper()
	input, openError := os.Open(os.DevNull)
	if openError != nil {
		test.Fatal(openError)
	}
	test.Cleanup(func() {
		// Ignored: read from, never written, and the run is over by the cleanup.
		_ = input.Close()
	})
	output, outputError := os.CreateTemp(test.TempDir(), "output")
	if outputError != nil {
		test.Fatal(outputError)
	}
	errorsFile, errorsError := os.CreateTemp(test.TempDir(), "errors")
	if errorsError != nil {
		test.Fatal(errorsError)
	}
	return Request{
		Arguments:        append([]string{executable}, arguments...),
		Environment:      fixture.environment,
		WorkingDirectory: fixture.root,
		Executable:       executable,
		Input:            input,
		Output:           output,
		Errors:           errorsFile,
		Started:          time.Now(),
	}
}

// seamResultOf is what the run handed request printed, read back from its output and errors once it is over, and
// exitCode, the code it ended with.
func seamResultOf(test *testing.T, request Request, exitCode int) seamResult {
	test.Helper()
	result := seamResult{exitCode: exitCode}
	for _, read := range []struct {
		file *os.File
		into *string
	}{{request.Output, &result.output}, {request.Errors, &result.errors}} {
		if closeError := read.file.Close(); closeError != nil {
			test.Fatal(closeError)
		}
		contents, readError := os.ReadFile(read.file.Name())
		if readError != nil {
			test.Fatal(readError)
		}
		*read.into = string(contents)
	}
	return result
}

// afterDiscoveryHold and afterGoChildHold are the instruments a run at once is held in: after discovery listed the
// tree, which a replay passes too, and after a Go run's cohere-go child ended.
const (
	afterDiscoveryHold = "COHERE_TEST_CREATE_AFTER_DISCOVERY"
	afterGoChildHold   = "COHERE_TEST_WRITE_AFTER_GO_CHILD"
)

// holdText is what each run at once writes into its hold: more than a pipe holds, 64 KiB on Linux and macOS, so the
// run's write waits on the test's reading, and less than the 128 KiB Linux allows one variable, since a Go run hands
// its cohere-go child the environment that carries it.
var holdText = strings.Repeat("held\n", 20000)

// runRequestsAtOnce runs one request for each fixture in this process at once, with the same arguments, holds each
// inside its run until every one has reached its hold, and returns what each printed once every one is over. The hold
// is the instrument holdVariable names, which writes the text of its `_TEXT` variable to the path it names, here a
// named pipe of the run's own that the test opens to read and write, so the run's open never waits and its write of
// holdText fills the pipe and waits on the test. The test reads a run's first byte to know it arrived, and reads no
// more until the last has, so each run was running while every other was, whatever `-parallel` and `GOMAXPROCS` say.
func runRequestsAtOnce(
	test *testing.T,
	fixtures []seamFixture,
	holdVariable string,
	executable string,
	arguments ...string,
) []seamResult {
	test.Helper()
	holdDirectory := test.TempDir()
	requests := make([]Request, len(fixtures))
	holds := make([]*os.File, 0, len(fixtures))
	for index, fixture := range fixtures {
		path := filepath.Join(holdDirectory, fmt.Sprint(index))
		makeHoldPipe(test, path)
		hold, openError := os.OpenFile(path, os.O_RDWR, 0)
		if openError != nil {
			test.Fatal(openError)
		}
		holds = append(holds, hold)
		fixture.environment = append(slices.Clone(fixture.environment), holdVariable+"="+path,
			holdVariable+"_TEXT="+holdText)
		requests[index] = seamRequestIn(test, fixture, executable, arguments...)
	}
	exitCodes := make([]int, len(requests))
	ended := make([]chan struct{}, len(requests))
	var running sync.WaitGroup
	for index, request := range requests {
		ended[index] = make(chan struct{})
		running.Go(func() {
			defer close(ended[index])
			exitCodes[index] = RunRequest(request)
		})
	}
	// Each hold drained until the runs are over, then closed, so every run finishes, a run that never reached its
	// hold before the test failed among them, and the reads below end.
	release := sync.OnceFunc(func() {
		for _, hold := range holds {
			go func() {
				// Ignored: the drain ends when the hold is closed below, its only error.
				_, _ = io.Copy(io.Discard, hold)
			}()
		}
		running.Wait()
		for _, hold := range holds {
			// Ignored: a pipe of the test's own, read to its end.
			_ = hold.Close()
		}
	})
	defer release()
	for index, hold := range holds {
		arrived := make(chan error, 1)
		go func() {
			_, readError := io.ReadFull(hold, make([]byte, 1))
			arrived <- readError
		}()
		select {
		case readError := <-arrived:
			if readError != nil {
				test.Fatalf("reading run %d's hold: %v", index, readError)
			}
		case <-ended[index]:
			result := seamResultOf(test, requests[index], exitCodes[index])
			test.Fatalf("run %d ended before it reached its hold (%s), so the runs were never held at once:\n%s%s",
				index, holdVariable, result.output, result.errors)
		}
	}
	release()
	results := make([]seamResult, len(requests))
	for index, request := range requests {
		results[index] = seamResultOf(test, request, exitCodes[index])
	}
	return results
}

// sharedNothing fails test unless each of results, a run of the fixture at its index, ended with exitCode and named
// the finding at its own file, and named nothing of the other fixtures' roots.
func sharedNothing(test *testing.T, fixtures []seamFixture, results []seamResult, file string, exitCode int) {
	test.Helper()
	for index, result := range results {
		if result.exitCode != exitCode {
			test.Errorf("run %d exited %d, want %d:\n%s%s", index, result.exitCode, exitCode, result.output,
				result.errors)
		}
		if !strings.Contains(result.output, filepath.Join(fixtures[index].root, file)+":") {
			test.Errorf("run %d did not report its own finding:\n%s%s", index, result.output, result.errors)
		}
		for other, fixture := range fixtures {
			if other != index && strings.Contains(result.output+result.errors, fixture.root) {
				test.Errorf("run %d reported run %d's directory %s:\n%s%s", index, other, fixture.root,
					result.output, result.errors)
			}
		}
	}
}

// The seam carries a run whole (#5e6zvke): runs in this process at once, each in a directory of its own with a
// finding of its own, its own streams and its own environment, each report their own finding and exit code and
// nothing of another's. Each is held inside its run until the other has reached the same point (runRequestsAtOnce),
// so the two are running at once. Run under -race, it is also the proof that they share no state a run writes. Three
// shapes,
// since each keeps different state: TypeScript with the run cache off; TypeScript with it on, recorded at once and
// then replayed at once, which is where the tee, the delivery record, the table locks and the onces live; and a Go
// module, whose verdict a cohere-go child started from the request's executable computes.
func TestRunsInProcessAtOnceShareNothing(test *testing.T) {
	test.Parallel()
	executable := buildCohere(test)
	test.Run("TypeScript, the run cache off", func(test *testing.T) {
		test.Parallel()
		fixtures := []seamFixture{
			newTypeScriptSeamFixture(test, "export const first: number = \"first\";\n"),
			newTypeScriptSeamFixture(test, "export const second: string = 2;\n"),
		}
		results := runRequestsAtOnce(test, fixtures, afterDiscoveryHold, executable, "--no-fix", "--no-cache")
		sharedNothing(test, fixtures, results, "index.ts", 1)
	})
	test.Run("TypeScript, recorded then replayed", func(test *testing.T) {
		test.Parallel()
		fixtures := []seamFixture{
			newTypeScriptSeamFixture(test, "export const first: number = \"first\";\n"),
			newTypeScriptSeamFixture(test, "export const second: string = 2;\n"),
		}
		recorded := runRequestsAtOnce(test, fixtures, afterDiscoveryHold, executable, "--no-fix")
		sharedNothing(test, fixtures, recorded, "index.ts", 1)
		replayed := runRequestsAtOnce(test, fixtures, afterDiscoveryHold, executable, "--no-fix")
		sharedNothing(test, fixtures, replayed, "index.ts", 1)
		for index, result := range replayed {
			if !strings.Contains(result.output, "cached") {
				test.Errorf("run %d did not replay its own recording:\n%s%s", index, result.output, result.errors)
			}
		}
	})
	test.Run("a Go child each", func(test *testing.T) {
		test.Parallel()
		fixtures := []seamFixture{
			newGoSeamFixture(test, "package main\n\nconst FIRST_COUNT = 1\n\nfunc main() { _ = FIRST_COUNT }\n"),
			newGoSeamFixture(test, "package main\n\nconst SECOND_COUNT = 2\n\nfunc main() { _ = SECOND_COUNT }\n"),
		}
		results := runRequestsAtOnce(test, fixtures, afterGoChildHold, executable, "--no-fix")
		sharedNothing(test, fixtures, results, "main.go", 1)
		for index, result := range results {
			if !strings.Contains(result.output, "consistency-no-screaming-snake-case") {
				test.Errorf("run %d's cohere-go child did not report its finding:\n%s%s", index, result.output,
					result.errors)
			}
		}
	})
}

// durations are the times a report states, which no two runs share.
var durations = regexp.MustCompile(`\b[0-9]+(\.[0-9]+)?(ms|s)\b`)

// A run in process through the seam prints what the built cohere prints for the same fixture, command line and
// environment, and ends with its exit code: the seam is main's run, not a second one.
func TestARunInProcessPrintsWhatTheBinaryPrints(test *testing.T) {
	test.Parallel()
	executable := buildCohere(test)
	fixture := newTypeScriptSeamFixture(test, "export const value: number = \"text\";\n")
	arguments := []string{"--no-fix", "--no-cache"}
	inProcess := runRequestIn(test, fixture, executable, arguments...)

	command := exec.Command(executable, arguments...)
	command.Dir = fixture.root
	command.Env = fixture.environment
	var output strings.Builder
	var errorsText strings.Builder
	command.Stdout, command.Stderr = &output, &errorsText
	exitCode := 0
	if runError := command.Run(); runError != nil {
		exitError, isExit := runError.(*exec.ExitError)
		if !isExit {
			test.Fatal(runError)
		}
		exitCode = childExitCode(test, exitError)
	}
	if inProcess.exitCode != exitCode {
		test.Errorf("in process the run exited %d, and the binary %d", inProcess.exitCode, exitCode)
	}
	for _, stream := range []struct{ name, inProcess, binary string }{
		{"stdout", inProcess.output, output.String()},
		{"stderr", inProcess.errors, errorsText.String()},
	} {
		inProcessText := durations.ReplaceAllString(stream.inProcess, "DURATION")
		binaryText := durations.ReplaceAllString(stream.binary, "DURATION")
		if inProcessText != binaryText {
			test.Errorf("%s differs, durations aside:\n--- in process\n%s\n--- binary\n%s", stream.name,
				inProcessText, binaryText)
		}
	}
}

// `--help` is a run that answered, and ends 0, where a refused flag ends 2, the codes flag.CommandLine exited with
// before the run had flags of its own (parseRunFlags). A caller tells the two apart by the code alone.
func TestHelpEndsZeroAndARefusedFlagTwo(test *testing.T) {
	test.Parallel()
	fixture := newTypeScriptSeamFixture(test, "export const value: number = 1;\n")
	for _, testCase := range []struct {
		argument string
		want     int
	}{{"--help", 0}, {"-h", 0}, {"--no-such-flag", 2}} {
		result := runRequestIn(test, fixture, testExecutable(), testCase.argument)
		if result.exitCode != testCase.want {
			test.Errorf("cohere %s exited %d, want %d:\n%s%s", testCase.argument, result.exitCode, testCase.want,
				result.output, result.errors)
		}
		if !strings.Contains(result.errors, "Usage of") {
			test.Errorf("cohere %s printed no usage:\n%s", testCase.argument, result.errors)
		}
	}
}

// A run whose end is a verdict finishes the run cache, which records it, and the next run with nothing changed
// replays it; a replay finishes nothing, since it recorded nothing (RunRequest's skipsRunCache). A run that never
// finished its recording would leave the next to check from source again, every time.
func TestAVerdictsEndIsRecordedForTheNextRunToReplay(test *testing.T) {
	test.Parallel()
	fixture := newTypeScriptSeamFixture(test, "export const value: number = \"text\";\n")
	recorded := runRequestIn(test, fixture, testExecutable(), "--no-fix")
	if recorded.exitCode != 1 || strings.Contains(recorded.output, "cached") {
		test.Fatalf("the first run exited %d, or replayed, so it proves nothing:\n%s%s", recorded.exitCode,
			recorded.output, recorded.errors)
	}
	replayed := runRequestIn(test, fixture, testExecutable(), "--no-fix")
	if replayed.exitCode != 1 || !strings.Contains(replayed.output, "cached") {
		test.Errorf("the second run exited %d and did not replay the first's recording:\n%s%s", replayed.exitCode,
			replayed.output, replayed.errors)
	}
}

// A run whose output cannot be written says so on its errors under its program's name, as its command line names it
// first (runStreams.program), and ends 1 where it would have ended 0. The line is the only word a person gets that the
// report never reached them, so it names the program they ran, never `.`, the name of no program at all.
func TestAnOutputThatCannotBeWrittenIsSaidUnderTheRunsProgram(test *testing.T) {
	test.Parallel()
	fixture := newTypeScriptSeamFixture(test, "export const value: number = 1;\n")
	request := seamRequestIn(test, fixture, testExecutable(), "--no-fix", "--no-cache")
	request.Arguments[0] = filepath.Join(test.TempDir(), "cohere")
	unwritable, openError := os.Open(request.Output.Name())
	if openError != nil {
		test.Fatal(openError)
	}
	if closeError := request.Output.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	request.Output = unwritable
	result := seamResultOf(test, request, RunRequest(request))
	if result.exitCode != 1 {
		test.Errorf("a run whose output could not be written exited %d, want 1:\n%s", result.exitCode, result.errors)
	}
	said := false
	for line := range strings.SplitSeq(result.errors, "\n") {
		said = said || strings.HasPrefix(line, "cohere: Writing the output failed")
	}
	if !said {
		test.Errorf("no line of the run's errors starts `cohere: Writing the output failed`:\n%s", result.errors)
	}
}

// rename resolves a relative --directory from where its run stands, as every relative path of a run does (#5e6zvke),
// never from where the process does: two runs standing in two directories, each naming the same relative directory,
// each plan the rename in the project below their own.
func TestRenameResolvesARelativeDirectoryFromWhereItsRunStands(test *testing.T) {
	test.Parallel()
	fixtures := make([]seamFixture, 0, 2)
	for range 2 {
		fixtures = append(fixtures, newSeamFixture(test, map[string]string{
			"project/tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "es2022", ` +
				`"module": "esnext" }, "include": ["*.ts"] }` + "\n",
			"project/index.ts": "export const counted = 1;\nexport const doubled = counted * 2;\n",
		}))
	}
	for index, fixture := range fixtures {
		result := runRequestIn(test, fixture, testExecutable(), renameVerbName, "--directory", "project",
			"counted", "tallied")
		if result.exitCode != 0 {
			test.Errorf("run %d's rename exited %d, want 0:\n%s%s", index, result.exitCode, result.output,
				result.errors)
		}
		own := filepath.ToSlash(filepath.Join(fixture.root, "project", "index.ts"))
		if !strings.Contains(result.output, "would rename counted to tallied") ||
			!strings.Contains(result.output, own) {
			test.Errorf("run %d did not plan the rename in its own %s:\n%s%s", index, own, result.output,
				result.errors)
		}
		for other, otherFixture := range fixtures {
			if other != index && strings.Contains(result.output+result.errors, otherFixture.root) {
				test.Errorf("run %d planned in run %d's directory %s:\n%s", index, other, otherFixture.root,
					result.output)
			}
		}
	}
}
