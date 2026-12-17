package library_entry_test

import (
	"path/filepath"
	"strings"
	"testing"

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
