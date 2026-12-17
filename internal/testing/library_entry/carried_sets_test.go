package library_entry_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// basePattern is the first of cohere:system-inc/base's own ignorePatterns, which neither cohere:typescript, the set
// base extends, nor cohere's default ignores, nor the fixture names: a probe it excludes can only have been read
// through that set's bytes, so the note naming it shows the program installed the sets it carries (#fhsb5ay).
const basePattern = "**/wasm/photon/core/photon_rs_bg.js"

// fixturePattern is an ignore pattern of the fixture's own Cohere.ts and of no set: a probe it excludes shows the run
// read this fixture's settings as the program's own, so the set's note above is about this fixture and not a pass
// read from some other governing file.
const fixturePattern = "fixture_own/**"

// TestEveryProgramReadsTheSetsItCarries runs the cohere binary and the host that embeds cohere as `host cohere` on a
// project whose Cohere.ts extends cohere:system-inc/base, with `--print-configuration` asked about a file each ignore
// pattern excludes. Each program must name base's pattern, which it reads only once carried_sets.Install has handed
// the sets over: the binary's main calls it first, and the host's through cohere.Run. A program that skipped it is
// refused, naming the set and saying no sets were installed.
func TestEveryProgramReadsTheSetsItCarries(test *testing.T) {
	test.Parallel()
	programs := []struct {
		name string
		// start is the command line and environment that run the program over arguments, built when the case runs.
		start func(test *testing.T, arguments ...string) (string, []string, []string)
	}{
		{"the cohere binary", func(test *testing.T, arguments ...string) (string, []string, []string) {
			return buildCohere(test), environmentFor(test.TempDir()), arguments
		}},
		{"the host that embeds cohere", func(test *testing.T, arguments ...string) (string, []string, []string) {
			host := buildHost(test)
			return host, environmentFor(test.TempDir(), "HOST_SELF="+host), append([]string{"cohere"}, arguments...)
		}},
	}
	for _, program := range programs {
		test.Run(program.name, func(test *testing.T) {
			test.Parallel()
			root := projectRoot(test)
			writeFiles(test, root, map[string]string{
				"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
					"\"include\": [\"source\"] }\n",
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"cohere:system-inc/base",` +
					`"ignorePatterns":[{"pattern":"` + fixturePattern + `","reason":"The fixture's own.",` +
					`"kind":"Generated"}]}`),
				"source/Thing.ts": "export const thing = 1;\n",
			})
			probes := []struct {
				file    string
				pattern string
			}{
				// The control: the fixture's own pattern, so the run read this Cohere.ts.
				{filepath.Join("fixture_own", "Thing.ts"), fixturePattern},
				{filepath.Join("wasm", "photon", "core", "photon_rs_bg.js"), basePattern},
			}
			for _, probe := range probes {
				path, environment, arguments := program.start(test, "--print-configuration", probe.file)
				got := runProgram(test, path, root, environment, arguments...)
				want := "is excluded by ignore pattern \"" + probe.pattern + "\""
				if got.code != 0 || !strings.Contains(got.errors, want) {
					test.Errorf("--print-configuration %s ended %d, want 0 and a note that it %s:\n%s\n%s",
						probe.file, got.code, want, got.output, got.errors)
				}
			}
		})
	}
}

// TestTwoRunsAtOnceReadTheSetsTheyInstall starts two cohere.Runs at once in this process, as `adamic cohere` may,
// each reading cohere:system-inc/base's ignorePatterns. Each Run installs the sets as it starts, and the install
// writes once per process (carried_sets.Install), so under -race neither write races the other or the reads beside
// it, and each Run names the pattern only base holds.
func TestTwoRunsAtOnceReadTheSetsTheyInstall(test *testing.T) {
	test.Parallel()
	root := projectRoot(test)
	writeFiles(test, root, map[string]string{
		"tsconfig.json":   "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, \"include\": [\"source\"] }\n",
		"Cohere.ts":       settings_fixture.CohereTypeScript(`{"extends":"cohere:system-inc/base"}`),
		"source/Thing.ts": "export const thing = 1;\n",
	})
	want := "is excluded by ignore pattern \"" + basePattern + "\""
	// Everything each Run needs is made here, before either starts, so the two goroutines do nothing but Run: a
	// temporary directory made inside them takes the test's lock, which would order one Run's start after the other's
	// and hide the race this test is for.
	invocations := make([]cohere.Invocation, 2)
	outputs := make([]string, 2)
	for index := range invocations {
		files := test.TempDir()
		outputs[index] = files
		input, inputError := os.Open(os.DevNull)
		output, outputError := os.Create(filepath.Join(files, "output"))
		errorsFile, errorsError := os.Create(filepath.Join(files, "errors"))
		if openError := errors.Join(inputError, outputError, errorsError); openError != nil {
			test.Fatal(openError)
		}
		for _, file := range []*os.File{input, output, errorsFile} {
			test.Cleanup(func() {
				// Ignored: each file is read by its path below, so a close that fails loses nothing the test reads.
				_ = file.Close()
			})
		}
		invocations[index] = cohere.Invocation{
			Program: "cohere",
			Arguments: []string{
				"--print-configuration",
				filepath.Join("wasm", "photon", "core", "photon_rs_bg.js"),
			},
			WorkingDirectory: root,
			Environment:      environmentFor(test.TempDir()),
			Input:            input,
			Output:           output,
			Errors:           errorsFile,
		}
	}
	codes := make([]int, 2)
	start := make(chan struct{})
	var runs sync.WaitGroup
	for index := range invocations {
		runs.Go(func() {
			<-start
			codes[index] = cohere.Run(invocations[index])
		})
	}
	close(start)
	runs.Wait()
	for index, code := range codes {
		said, readError := os.ReadFile(filepath.Join(outputs[index], "errors"))
		if readError != nil {
			test.Fatal(readError)
		}
		if code != 0 || !strings.Contains(string(said), want) {
			test.Errorf("run %d of two at once ended %d, want 0 and a note that the file %s:\n%s", index+1, code,
				want, said)
		}
	}
}
