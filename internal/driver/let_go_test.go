package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A run that rewrote a file collects the program it walked once it has let go of it, since with cohere's own collector
// off nothing else would and the program would stay in memory beside the next. The collection is the run's own and
// starts after the letting go, or it would find the program in use. A run that rewrote nothing lets go of nothing, and
// one whose environment set the collector leaves the collecting to it.
//
// It is the binary's to show, since a test binary keeps Go's own collector and its runs start no collection.
func TestARunThatRewroteAFileCollectsTheWalkedProgram(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	const formatted = "export const one = 1;\n"
	const unformatted = "export const one   =   1;\n"
	write := func(test *testing.T, path string, contents string) {
		test.Helper()
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for name, row := range map[string]struct {
		source      string
		environment []string
		says        string
	}{
		"rewrote a file": {source: unformatted, says: "let go: the walked program is gone, collected by the run"},
		"the environment sets GOGC": {
			source:      unformatted,
			environment: []string{"GOGC=100"},
			says:        "let go: the walked program is gone, collected by the test",
		},
		"the environment sets the memory limit": {
			source:      unformatted,
			environment: []string{"GOMEMLIMIT=8GiB"},
			says:        "let go: the walked program is gone, collected by the test",
		},
		"rewrote nothing": {source: formatted},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for fileName, contents := range map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
					`"module":"esnext","moduleResolution":"bundler"},"files":["one.ts"]}`,
				"package.json": `{"name":"fixture","private":true,"type":"module"}`,
				"one.ts":       formatted,
			} {
				write(test, filepath.Join(root, fileName), contents)
			}
			run := func() string {
				test.Helper()
				command := exec.Command(binary, "--verbose", "--no-cache")
				command.Dir = root
				// The machine's own collector settings are left out, or every row would be one that sets them.
				command.Env = append(withoutVariables(os.Environ(), "GOGC", "GOMEMLIMIT"),
					append([]string{testLetGoVariable + "=1"}, row.environment...)...)
				output, runError := command.CombinedOutput()
				if runError != nil {
					test.Fatalf("running cohere: %v\n%s", runError, output)
				}
				return string(output)
			}
			// The fixture's own files are formatted first, so what the run below rewrites is the row's alone.
			run()
			write(test, filepath.Join(root, "one.ts"), row.source)
			output := run()
			if rebuilt := strings.Contains(output, "graph rebuilt in"); rebuilt != (row.source == unformatted) {
				test.Fatalf("the run rebuilt its graph: %v, so it isn't what this row is about:\n%s", rebuilt, output)
			}
			if said := strings.Contains(output, "let go: "); said != (row.says != "") ||
				!strings.Contains(output, row.says) {
				test.Errorf("the run doesn't say %q:\n%s", row.says, output)
			}
		})
	}
}
