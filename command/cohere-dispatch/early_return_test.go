//go:build !windows

package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A run that returns early gives its caller exactly what a run that waits gives: every byte of stdout and
// stderr and the exit code, on a clean tree, a tree with findings (the formatter's, since the stub rules report none),
// one with a type error, and a run whose fixes rewrite a file. Only what the caller does not wait for moves: cohere's
// cache write, which this also waits for and reads back (#zqsdzbq, early return).
func TestReturningEarlyChangesNothingTheCallerSees(test *testing.T) {
	test.Parallel()
	dispatcher, cohere := buildDispatcherAndCohere(test)
	scenarios := []earlyReturnScenario{
		{"clean", map[string]string{"Clean.ts": "export const clean = 1;\n"}, []string{"--no-fix"}, 0, ""},
		{
			"findings",
			map[string]string{"Producer.ts": "export function value(): number {\n    return 1;\n}\n"},
			[]string{"--no-fix"},
			1,
			"",
		},
		{
			"a type error",
			map[string]string{"Broken.ts": "export const broken: number = \"text\";\n"},
			[]string{"--no-fix"},
			1,
			"",
		},
		{
			"a rewrite",
			map[string]string{"Producer.ts": "export function value(): number {\n    return 1;\n}\n"},
			nil,
			0,
			"",
		},
	}
	for _, scenario := range scenarios {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			requireReturningEarlyChangesNothing(test, dispatcher, cohere, scenario)
		})
	}
}

// earlyReturnScenario is one project and command line the early-return check runs, the exit code both runs of it
// must give, and text the output must hold when it is set: the code is asserted, so a fixture that went clean by
// accident, and so proves nothing about findings, fails here instead of passing as two identical clean runs, and the
// text names the finding the scenario is about, so another finding can't stand in for it.
type earlyReturnScenario struct {
	name      string
	files     map[string]string
	arguments []string
	exitCode  int
	says      string
}

// requireReturningEarlyChangesNothing runs scenario through dispatcher and cohere twice, waiting for cohere and
// returning early, and fails unless the caller sees the same bytes and code both times, the code scenario names, and
// cohere then writes its cache table.
func requireReturningEarlyChangesNothing(
	test *testing.T,
	dispatcher string,
	cohere string,
	scenario earlyReturnScenario,
) {
	test.Helper()
	durations := regexp.MustCompile(`\d+(\.\d+)?(ms|s|µs| GB)\b`)
	clock := regexp.MustCompile(`\d\d:\d\d:\d\d`)
	invocationLines := regexp.MustCompile(`(?m)^ *(total|memory:) .*\n`)

	type outcome struct {
		stdout, stderr string
		code           int
		root           string
	}
	run := func(wait bool) outcome {
		root := writeEarlyReturnProject(test, scenario.files)
		command := earlyReturnCommand(test, dispatcher, cohere, root, scenario.arguments...)
		if wait {
			command.Env = append(command.Env, "COHERE_WAIT=1")
		}
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		code := 0
		if runError := command.Run(); runError != nil {
			exitError, isExit := runError.(*exec.ExitError)
			if !isExit {
				test.Fatalf("running the dispatcher: %v", runError)
			}
			code = exitError.ExitCode()
		}
		normalize := func(text string) string {
			normalized := invocationLines.ReplaceAllString(text, "")
			normalized = bytes.NewBufferString(normalized).String()
			resolved, resolveSymlinksError := filepath.EvalSymlinks(root)
			if resolveSymlinksError != nil {
				test.Fatalf("resolving the project's root: %v", resolveSymlinksError)
			}
			normalized = regexp.MustCompile(regexp.QuoteMeta(resolved)).ReplaceAllString(normalized, "ROOT")
			normalized = regexp.MustCompile(regexp.QuoteMeta(root)).ReplaceAllString(normalized, "ROOT")
			return clock.ReplaceAllString(durations.ReplaceAllString(normalized, "D"), "T")
		}
		return outcome{normalize(stdout.String()), normalize(stderr.String()), code, root}
	}

	waited := run(true)
	early := run(false)
	if waited.code != scenario.exitCode {
		test.Fatalf("the run that waited exited %d, want %d, so the fixture does not hold what %q means:\n%s\n%s",
			waited.code, scenario.exitCode, scenario.name, waited.stdout, waited.stderr)
	}
	if !strings.Contains(waited.stdout, scenario.says) {
		test.Fatalf("the run that waited never said %q, so %q is not the finding it was:\n%s", scenario.says,
			scenario.name, waited.stdout)
	}
	if early.stdout != waited.stdout || early.stderr != waited.stderr || early.code != waited.code {
		test.Fatalf(
			"returning early changed what the caller sees:\n--- waited (exit %d)\n%s\n%s\n--- early (exit %d)\n%s\n%s",
			waited.code,
			waited.stdout,
			waited.stderr,
			early.code,
			early.stdout,
			early.stderr,
		)
	}

	// cohere finishes alone after an early return, and what it finishes is the cache table: a run that
	// rewrote files records no run of its own, and still writes the sections it produced.
	deadline := time.Now().Add(30 * time.Second)
	for {
		files, globError := filepath.Glob(filepath.Join(early.root, ".cache", "cohere", "*.gob"))
		if globError != nil {
			test.Fatalf("looking for the cache table: %v", globError)
		}
		if len(files) > 0 {
			break
		}
		if time.Now().After(deadline) {
			test.Fatal("cohere that returned early never wrote its cache table")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, statError := os.Stat(
		filepath.Join(early.root, ".cache", "cohere", "notes-after-return.txt"),
	); statError == nil {
		test.Error("cohere left a note after returning, so something it did in the background failed")
	}
	// The crash file is where cohere's stderr goes once its caller has the verdict (process_boundary's
	// releaseStandardFiles), so it is there, and empty when nothing in the background crashed.
	crash, readError := os.ReadFile(filepath.Join(early.root, ".cache", "cohere", "crash-after-return.txt"))
	if readError != nil {
		test.Errorf(
			"cohere kept its caller's stderr after returning, which a caller capturing it waits on: %v",
			readError,
		)
	}
	if len(crash) > 0 {
		test.Errorf("cohere crashed after returning: %s", crash)
	}
}

// buildDispatcherAndCohere returns this dispatcher and the cohere it runs, built from the working tree. The cohere is
// the one on stub rules (internal/testing/stub_cohere): these tests judge what the dispatcher hands its caller and
// the driver's verdict byte, never a rule's finding, so a change to a rule does not rerun them. What the cohere still
// reports is the checker's type errors and the formatter's findings and fixes, which the scenarios use.
func buildDispatcherAndCohere(test *testing.T) (dispatcher string, cohere string) {
	return buildBinary(test, "."), buildBinary(test, "../../internal/testing/stub_cohere")
}

// writeEarlyReturnProject writes a small project with one lint rule on, plus the given files, and returns
// its root.
//
// The settings are written formatted, as the formatter leaves them: a bare run formats (#b1sjy7b), so a
// fixture whose own settings the formatter would rewrite turns every clean run into one that exits 1 on it.
func writeEarlyReturnProject(test *testing.T, extra map[string]string) string {
	root := test.TempDir()
	files := map[string]string{
		"tsconfig.json": "{\n" +
			"  \"compilerOptions\": {\n" +
			"    \"target\": \"ES2022\",\n" +
			"    \"module\": \"esnext\",\n" +
			"    \"moduleResolution\": \"bundler\",\n" +
			"    \"strict\": true,\n" +
			"    \"noEmit\": true\n" +
			"  },\n" +
			"  \"include\": [\"**/*.ts\"]\n" +
			"}\n",
		"Cohere.ts": "import type { CohereConfigurationInterface } " +
			"from \"@system-inc/cohere/CohereConfiguration\";\n\n" +
			"export default {\n  extends: \"./NexusCohere.jsonc\",\n  rules: { \"no-debugger\": \"error\" },\n} " +
			"satisfies CohereConfigurationInterface;\n",
		"NexusCohere.jsonc": "{ \"format\": {} }\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	for name, contents := range files {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root
}

// earlyReturnCommand runs the dispatcher on root the way a terminal would, returning early unless the
// caller adds COHERE_WAIT. The test doesn't end before the cohere it started has, which writes in root after its caller
// has its answer and would otherwise be writing there as the test's folder is removed.
func earlyReturnCommand(
	test *testing.T,
	dispatcher string,
	cohere string,
	root string,
	arguments ...string,
) *exec.Cmd {
	test.Helper()
	command := exec.Command(dispatcher, arguments...)
	command.Dir = root
	// Never read, and held by cohere until it exits, so a write to it fails once cohere is gone.
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	command.Stdin = reader
	test.Cleanup(func() {
		_ = reader.Close()   // Ignored: this process's own copy, never read.
		defer writer.Close() // Ignored: whatever is left in it is for nobody.
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if _, writeError := writer.Write([]byte{0}); writeError != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		test.Error("cohere was still running 30 s after its test")
	})
	command.Env = append(os.Environ(), "COHERE_BINARY="+cohere, "CI=", "COHERE_WAIT=")
	return command
}

// A run that is waited for answers nobody on a descriptor, so one the variable already named is not its listener, and
// that one's other end being gone stops nothing: handed on, cohere would end with 143 and say nothing.
func TestAWaitedRunIsDeafToAVerdictDescriptorItWasNotGiven(test *testing.T) {
	test.Parallel()
	dispatcher, cohere := buildDispatcherAndCohere(test)
	root := writeEarlyReturnProject(test, map[string]string{"Clean.ts": "export const clean = 1;\n"})
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: never read, and gone before the run starts is the case.
	_ = reader.Close()
	defer writer.Close() // Ignored: never written.
	command := earlyReturnCommand(test, dispatcher, cohere, root, "--no-fix")
	command.Env = append(command.Env, "COHERE_WAIT=1", verdictVariable+"=3")
	command.ExtraFiles = []*os.File{writer}
	if output, runError := command.CombinedOutput(); runError != nil || !strings.Contains(string(output), "✓") {
		test.Errorf("a waited run handed another's descriptor ended with %v, saying %q", runError, output)
	}
}

// A profiled run does not return early. The profile is something the caller reads, so the moment the
// dispatcher returns it must be whole: a gzip stream that reads to its end. Stopped after the verdict, it
// could be read half-written, or empty, with a failure to close it swallowed.
func TestAProfiledRunIsWholeWhenTheCallerHasItsAnswer(test *testing.T) {
	test.Parallel()
	dispatcher, cohere := buildDispatcherAndCohere(test)
	for round := range 5 {
		root := writeEarlyReturnProject(test, map[string]string{"Clean.ts": "export const clean = 1;\n"})
		profilePath := filepath.Join(root, "cpu.pprof")
		// Output to a file rather than a buffer, as a terminal takes it: a buffer is fed through a pipe the
		// child holds open, so the test would wait for cohere to exit and see a whole profile whenever
		// it was written.
		output, createError := os.Create(filepath.Join(test.TempDir(), "output"))
		if createError != nil {
			test.Fatal(createError)
		}
		command := earlyReturnCommand(test, dispatcher, cohere, root, "--no-fix", "--profile", profilePath)
		command.Stdout, command.Stderr = output, output
		runError := command.Run()
		closeError := output.Close()
		if runError != nil {
			// Ignored: the run already failed, and that is what fails the test; its output is only context.
			written, _ := os.ReadFile(output.Name())
			test.Fatalf("round %d: the profiled run failed: %v\n%s", round, runError, written)
		}
		if closeError != nil {
			test.Fatalf("round %d: closing the run's output: %v", round, closeError)
		}
		file, openError := os.Open(profilePath)
		if openError != nil {
			test.Fatalf("round %d: no profile when the caller had its answer: %v", round, openError)
		}
		reader, gzipError := gzip.NewReader(file)
		if gzipError != nil {
			_ = file.Close() // Ignored: a profile only read, and the test fails on what the read found.
			test.Fatalf(
				"round %d: the profile is not a whole gzip stream when the caller had its answer: %v",
				round,
				gzipError,
			)
		}
		read, copyError := io.Copy(io.Discard, reader)
		_ = file.Close() // Ignored: a profile only read, to its end.
		if copyError != nil || read == 0 {
			test.Fatalf(
				"round %d: the profile read %d bytes and then %v when the caller had its answer",
				round,
				read,
				copyError,
			)
		}
	}
}

// A run holds off reading the table while another run holds the table's lock, and goes ahead the moment
// the lock is released. A caller may run the fix step and then the check back to back, and the first of a pair
// like that writes the table after its caller has its answer, so without the wait the second would read
// around the write and miss what it recorded. The test stands in for a writer still finishing in the
// background, which makes the wait certain rather than a race the writer usually wins on a fixture this
// small.
//
// Whether the second run then replays is deliberately not asserted: the run cache records the project's
// ancestor directories, and the shared temporary directory above a test's moves under other processes.
//
// The project is no repository, because the lock and the table need none: run in a project with no `.git`, cohere
// still writes table.lock, findings.gob and its run-*.gob, and replays the run after it, as in one git made. Its
// `.gitignore` ignores the cache all the same, so the run says nothing about a cache that would be tracked.
func TestARunWaitsForAWriterStillHoldingTheTable(test *testing.T) {
	test.Parallel()
	dispatcher, cohere := buildDispatcherAndCohere(test)
	root := writeEarlyReturnProject(
		test,
		map[string]string{"Clean.ts": "export const clean = 1;\n", ".gitignore": ".cache/\n"},
	)
	if output, outputError := earlyReturnCommand(
		test,
		dispatcher,
		cohere,
		root,
		"--no-fix",
	).CombinedOutput(); outputError != nil {
		test.Fatalf("the first run failed: %v\n%s", outputError, output)
	}

	// The first run's child may still be finishing; taking the lock waits for it.
	lock, openError := os.OpenFile(filepath.Join(root, ".cache", "cohere", "table.lock"), os.O_RDWR, 0)
	if openError != nil {
		test.Fatalf("the first run left no table lock: %v", openError)
	}
	// Ignored: a lock file only locked, never written; its lock is dropped below, or with the descriptor.
	defer lock.Close()
	if flockError := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); flockError != nil {
		test.Fatal(flockError)
	}

	second := earlyReturnCommand(test, dispatcher, cohere, root, "--no-fix")
	var output bytes.Buffer
	second.Stdout, second.Stderr = &output, &output
	// The run gives up on the lock after two seconds and answers without it, so one that ended isn't one that didn't
	// wait: how long it took says which, by a clock read as it ended, whenever this test comes to look.
	const held = 1500 * time.Millisecond
	started := time.Now()
	if startError := second.Start(); startError != nil {
		test.Fatal(startError)
	}
	var took time.Duration
	finished := make(chan error, 1)
	go func() {
		waitError := second.Wait()
		took = time.Since(started)
		finished <- waitError
	}()
	select {
	case waitError := <-finished:
		if took < held {
			test.Fatalf("the second run finished in %v with the table's lock held (%v):\n%s", took, waitError,
				output.String())
		}
		finished <- waitError
	case <-time.After(held):
	}
	if unlockError := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); unlockError != nil {
		test.Fatalf("releasing the table's lock: %v", unlockError)
	}
	select {
	case waitError := <-finished:
		if waitError != nil {
			test.Fatalf("the second run failed: %v\n%s", waitError, output.String())
		}
	case <-time.After(30 * time.Second):
		test.Fatal("the second run did not finish after the lock was released")
	}
}
