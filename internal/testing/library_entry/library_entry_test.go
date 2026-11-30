package library_entry_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// binaryPackage is the command that builds into the cohere binary, relative to this package.
const binaryPackage = "../../../command/cohere"

// builtBinary is the cohere command built once for this package's run, in a directory TestMain removes.
var builtBinary struct {
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}

func TestMain(main *testing.M) {
	// Every git this test binary starts reads none of the machine's configuration: the run it links starts git.
	if sealError := sealed_git.Seal(); sealError != nil {
		// Ignored: the process exits failed whether or not the reason reaches standard error.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(1)
	}
	code := main.Run()
	if builtBinary.directory != "" {
		if removeError := os.Remove(builtBinary.path); removeError != nil && !os.IsNotExist(removeError) {
			panic(removeError)
		}
		if removeError := os.Remove(builtBinary.directory); removeError != nil && !os.IsNotExist(removeError) {
			panic(removeError)
		}
	}
	os.Exit(code)
}

// buildCohere is the real binary, built on the first call. A failure to build is fatal, never a skip, since a skipped
// comparison reads exactly like a passing one.
func buildCohere(test *testing.T) string {
	test.Helper()
	// The binary's code is dead in this test binary, so Go keys a cached pass on its sources only through this.
	build_inputs.Record(test, ".", binaryPackage)
	builtBinary.once.Do(func() {
		builtBinary.directory, builtBinary.buildError = os.MkdirTemp("", "cohere-embed-test-")
		if builtBinary.buildError != nil {
			return
		}
		builtBinary.path = filepath.Join(builtBinary.directory, "cohere")
		build := exec.Command("go", "build", "-o", builtBinary.path, binaryPackage)
		builtBinary.output, builtBinary.buildError = build.CombinedOutput()
	})
	if builtBinary.buildError != nil {
		test.Fatalf("cannot build cohere: %v\n%s", builtBinary.buildError, builtBinary.output)
	}
	return builtBinary.path
}

// writeProject lays a TypeScript project at directory with one lint finding, a `debugger` statement.
func writeProject(test *testing.T, directory string) {
	test.Helper()
	files := map[string]string{
		"tsconfig.json":       "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, \"include\": [\"source\"] }\n",
		"CohereSettings.json": `{"rules":{"no-debugger":"error"}}`,
		"source/Thing.ts":     "export function thing(): number {\n  debugger;\n  return 1;\n}\n",
	}
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// elapsedTime matches a duration as the report prints it, `1.2s`, `35ms` or `1m02s`.
var elapsedTime = regexp.MustCompile(`\b\d+(\.\d+)?(ms|s|m\d+s)\b`)

// memoryLine is the report's account of the collector, which differs by design: the binary sets the collector's policy
// at start, and a host that calls Run keeps its own, so each says something else about the same project.
var memoryLine = regexp.MustCompile(`(?m)^\s*memory: .*\n`)

// normalized is a report with every elapsed time replaced, since two runs of one project never take the same time, and
// the memory line left out.
func normalized(report string) string {
	return elapsedTime.ReplaceAllString(memoryLine.ReplaceAllString(report, ""), "<time>")
}

// projectRoot is a temporary directory by its real path, which is where a binary started in it says it stands, since
// the shell's own spelling of a link is not in the environment the test gave it.
func projectRoot(test *testing.T) string {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return root
}

// environmentFor is the process's environment with a home and cache of its own, so two runs start cold and neither
// reads what the other recorded.
func environmentFor(test *testing.T) []string {
	test.Helper()
	return append(os.Environ(), "HOME="+test.TempDir(), "XDG_CACHE_HOME=", "COHERE_VERDICT_FD=")
}

// runBinary runs the built binary and returns its standard output, standard error and exit code.
func runBinary(test *testing.T, binary string, directory string, arguments []string) (string, string, int) {
	test.Helper()
	command := exec.Command(binary, arguments...)
	command.Dir = directory
	command.Env = environmentFor(test)
	var output strings.Builder
	var errorsText strings.Builder
	command.Stdout, command.Stderr = &output, &errorsText
	runError := command.Run()
	if runError == nil {
		return output.String(), errorsText.String(), 0
	}
	exitError, isExit := runError.(*exec.ExitError)
	if !isExit {
		test.Fatalf("running cohere: %v", runError)
	}
	return output.String(), errorsText.String(), exitError.ExitCode()
}

// runEmbedded runs cohere.Run in this process, Self naming binary, and returns the same three.
func runEmbedded(test *testing.T, binary string, directory string, arguments []string) (string, string, int) {
	test.Helper()
	files := test.TempDir()
	output, outputError := os.Create(filepath.Join(files, "output"))
	if outputError != nil {
		test.Fatal(outputError)
	}
	errorsFile, errorsError := os.Create(filepath.Join(files, "errors"))
	if errorsError != nil {
		test.Fatal(errorsError)
	}
	input, inputError := os.Open(os.DevNull)
	if inputError != nil {
		test.Fatal(inputError)
	}
	exitCode := cohere.Run(cohere.Invocation{
		Program:          "cohere",
		Arguments:        arguments,
		WorkingDirectory: directory,
		Environment:      environmentFor(test),
		Input:            input,
		Output:           output,
		Errors:           errorsFile,
		Self:             []string{binary},
	})
	for _, file := range []*os.File{input, output, errorsFile} {
		if closeError := file.Close(); closeError != nil {
			test.Fatal(closeError)
		}
	}
	read := func(name string) string {
		contents, readError := os.ReadFile(filepath.Join(files, name))
		if readError != nil {
			test.Fatal(readError)
		}
		return string(contents)
	}
	return read("output"), read("errors"), exitCode
}

// TestRunIsTheBinary holds the public Run to what the binary does: the same exit code, and the same standard output
// and standard error once elapsed times are normalized, for one project, which the run checks itself, and for a root
// of two, where each project is a child started through Self.
func TestRunIsTheBinary(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	arguments := []string{"--no-fix", "--no-cache", "--verbose"}

	test.Run("one project", func(test *testing.T) {
		test.Parallel()
		root := projectRoot(test)
		writeProject(test, root)
		wantOutput, wantErrors, wantCode := runBinary(test, binary, root, arguments)
		if wantCode == 0 || !strings.Contains(wantOutput, "no-debugger") {
			test.Fatalf("the project's finding did not reach the binary's report, exit %d:\n%s\n%s",
				wantCode, wantOutput, wantErrors)
		}
		gotOutput, gotErrors, gotCode := runEmbedded(test, binary, root, arguments)
		compare(test, wantOutput, wantErrors, wantCode, gotOutput, gotErrors, gotCode)
	})

	test.Run("two projects, each a child through Self", func(test *testing.T) {
		test.Parallel()
		root := projectRoot(test)
		writeProject(test, filepath.Join(root, "first"))
		writeProject(test, filepath.Join(root, "second"))
		wantOutput, wantErrors, wantCode := runBinary(test, binary, root, arguments)
		if wantCode == 0 || !strings.Contains(wantOutput, "2 projects") {
			test.Fatalf("the root did not check two projects, exit %d:\n%s\n%s", wantCode, wantOutput, wantErrors)
		}
		gotOutput, gotErrors, gotCode := runEmbedded(test, binary, root, arguments)
		compare(test, wantOutput, wantErrors, wantCode, gotOutput, gotErrors, gotCode)
	})
}

// compare fails the test where the binary's run and Run's differ.
func compare(
	test *testing.T,
	wantOutput string,
	wantErrors string,
	wantCode int,
	gotOutput string,
	gotErrors string,
	gotCode int,
) {
	test.Helper()
	if gotCode != wantCode {
		test.Errorf("Run exited %d, the binary %d\nRun:\n%s\n%s", gotCode, wantCode, gotOutput, gotErrors)
	}
	if normalized(gotOutput) != normalized(wantOutput) {
		test.Errorf("Run's output differs from the binary's\nRun:\n%s\nbinary:\n%s", normalized(gotOutput),
			normalized(wantOutput))
	}
	if normalized(gotErrors) != normalized(wantErrors) {
		test.Errorf("Run's errors differ from the binary's\nRun:\n%s\nbinary:\n%s", normalized(gotErrors),
			normalized(wantErrors))
	}
}
