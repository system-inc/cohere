package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// testInvocationIn is a run's state for a test of its own: testInvocation's streams, output, command line and
// executable, standing in directory, with variables over the test process's environment, each `NAME=value`. A test
// that hands a run a variable or a directory this way sets nothing of the process's.
func testInvocationIn(directory string, variables ...string) *cohereInvocation {
	invocation := newCohereInvocation(testInvocation.streams, nil, os.Environ(), processStart)
	for _, variable := range variables {
		name, value, _ := strings.Cut(variable, "=")
		invocation.setEnvironment(name, value)
	}
	invocation.output = testInvocation.output
	invocation.arguments = testInvocation.arguments
	invocation.workingDirectory = directory
	invocation.executable, invocation.executableError = testInvocation.executable, testInvocation.executableError
	invocation.provenance = testInvocation.provenance
	return invocation
}

// seamFixture is one project of its own, a fixture for a run in process: its root, and the environment a run of it
// is handed, with a home and a cache directory of its own.
type seamFixture struct {
	root        string
	environment []string
}

// newSeamFixture writes a project of files, each name to its contents, in a directory of its own.
func newSeamFixture(test *testing.T, files map[string]string) seamFixture {
	test.Helper()
	// Its links resolved, as a process the directory is handed to reads it back from the system (os.Getwd), so a
	// run in process and the binary name the same directory.
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	home := test.TempDir()
	written := map[string]string{".gitignore": ".cache/\n"}
	maps.Copy(written, files)
	for name, contents := range written {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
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

// runRequestIn runs cohere in this process through the seam, in fixture's root, with arguments after the program's
// name, executable as the cohere it starts children from, and files of its own for its three streams.
func runRequestIn(test *testing.T, fixture seamFixture, executable string, arguments ...string) seamResult {
	test.Helper()
	input, openError := os.Open(os.DevNull)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: read from, never written, and the run is over by the close.
	defer input.Close()
	output, outputError := os.CreateTemp(test.TempDir(), "output")
	if outputError != nil {
		test.Fatal(outputError)
	}
	errorsFile, errorsError := os.CreateTemp(test.TempDir(), "errors")
	if errorsError != nil {
		test.Fatal(errorsError)
	}
	exitCode := runRequest(cohereRequest{
		arguments:        append([]string{executable}, arguments...),
		environment:      fixture.environment,
		workingDirectory: fixture.root,
		executable:       executable,
		input:            input,
		output:           output,
		errors:           errorsFile,
		started:          time.Now(),
	})
	result := seamResult{exitCode: exitCode}
	for _, read := range []struct {
		file *os.File
		into *string
	}{{output, &result.output}, {errorsFile, &result.errors}} {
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

// runRequestsAtOnce runs one request for each fixture in this process at once, with the same arguments, and returns
// what each printed once every one is over.
func runRequestsAtOnce(test *testing.T, fixtures []seamFixture, executable string, arguments ...string) []seamResult {
	test.Helper()
	results := make([]seamResult, len(fixtures))
	// Run returns once its parallel subtests have, so the runs overlap and are all over below.
	// Not parallel: it is the group the parallel runs wait in, so it returns only once each has.
	test.Run("at once", func(test *testing.T) {
		for index, fixture := range fixtures {
			test.Run(fmt.Sprint(index), func(test *testing.T) {
				test.Parallel()
				results[index] = runRequestIn(test, fixture, executable, arguments...)
			})
		}
	})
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
// nothing of another's. Run under -race, it is also the proof that they share no state a run writes. Three shapes,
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
		results := runRequestsAtOnce(test, fixtures, executable, "--no-fix", "--no-cache")
		sharedNothing(test, fixtures, results, "index.ts", 1)
	})
	test.Run("TypeScript, recorded then replayed", func(test *testing.T) {
		test.Parallel()
		fixtures := []seamFixture{
			newTypeScriptSeamFixture(test, "export const first: number = \"first\";\n"),
			newTypeScriptSeamFixture(test, "export const second: string = 2;\n"),
		}
		recorded := runRequestsAtOnce(test, fixtures, executable, "--no-fix")
		sharedNothing(test, fixtures, recorded, "index.ts", 1)
		replayed := runRequestsAtOnce(test, fixtures, executable, "--no-fix")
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
		results := runRequestsAtOnce(test, fixtures, executable, "--no-fix")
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
		result := runRequestIn(test, fixture, testInvocation.executable, testCase.argument)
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
// replays it; a replay finishes nothing, since it recorded nothing (runRequest's skipsRunCache). A run that never
// finished its recording would leave the next to check from source again, every time.
func TestAVerdictsEndIsRecordedForTheNextRunToReplay(test *testing.T) {
	test.Parallel()
	fixture := newTypeScriptSeamFixture(test, "export const value: number = \"text\";\n")
	recorded := runRequestIn(test, fixture, testInvocation.executable, "--no-fix")
	if recorded.exitCode != 1 || strings.Contains(recorded.output, "cached") {
		test.Fatalf("the first run exited %d, or replayed, so it proves nothing:\n%s%s", recorded.exitCode,
			recorded.output, recorded.errors)
	}
	replayed := runRequestIn(test, fixture, testInvocation.executable, "--no-fix")
	if replayed.exitCode != 1 || !strings.Contains(replayed.output, "cached") {
		test.Errorf("the second run exited %d and did not replay the first's recording:\n%s%s", replayed.exitCode,
			replayed.output, replayed.errors)
	}
}
