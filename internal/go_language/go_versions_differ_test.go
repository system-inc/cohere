package go_language

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// A run whose go command answers another `GOVERSION` than the release cohere-go was built with lists its packages
// through go list, since the in-process lister declines, and its summary says both versions, while every file is
// still checked and the exit is unchanged. A run under cohere-go's own release says nothing (#10jd42n).
// Not parallel: a case puts its own go first on `PATH`, which every go command of the run in the process reads
func TestTheSummarySaysTheGoVersionsWhenTheListerDeclinesForThem(test *testing.T) {
	cases := []struct {
		name string
		// standIn is set to put a go first on `PATH` that answers go env with another `GOVERSION`, and runs the real
		// one for everything else.
		standIn bool
	}{
		{name: "the go command is another release", standIn: true},
		{name: "the go command is cohere-go's own release"},
	}
	// Another release than this binary's, whatever it is.
	otherVersion := runtime.Version() + "-other"
	for _, each := range cases {
		// Not parallel: it sets `PATH`, which every go command of the run in the process reads
		test.Run(each.name, func(test *testing.T) {
			if each.standIn {
				realGo, lookPathError := exec.LookPath("go")
				if lookPathError != nil {
					test.Fatal(lookPathError)
				}
				toolchain := test.TempDir()
				// go env -json prints each name as `"NAME": "value"`, and only `GOVERSION`'s value is replaced.
				script := "#!/bin/sh\n" +
					"if [ \"$1\" = env ] && [ \"$2\" = -json ]; then\n" +
					"  output=$('" + realGo + "' \"$@\") || exit $?\n" +
					"  printf '%s\\n' \"$output\" | sed 's/\"GOVERSION\": \"[^\"]*\"/\"GOVERSION\": \"" + otherVersion +
					"\"/'\n" +
					"  exit 0\n" +
					"fi\n" +
					"exec '" + realGo + "' \"$@\"\n"
				if writeError := executable_testing.WriteFile(filepath.Join(toolchain, "go"), []byte(script),
					0o755); writeError != nil {
					test.Fatal(writeError)
				}
				test.Setenv("PATH", toolchain+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			root := test.TempDir()
			writeFixtureFiles(test, root, map[string]string{
				"go.mod": "module example.com/versions\n\ngo 1.21\n",
				"versions.go": "// Package versions is the module's one package.\npackage versions\n\n" +
					"// Value is one.\nconst Value = 1\n",
			})
			_, stream := runOverRaw(test, root, exitClean, "--no-fix", "--host-build-only")
			var summary contract.SummaryRecord
			for line := range strings.Lines(stream) {
				if strings.HasPrefix(line, `{"kind":"summary"`) {
					if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
						test.Fatal(decodeError)
					}
				}
			}
			var want *contract.GoVersionsDiffer
			if each.standIn {
				want = &contract.GoVersionsDiffer{GoCommand: otherVersion, BuiltWith: runtime.Version()}
			}
			if (summary.GoVersionsDiffer == nil) != (want == nil) ||
				want != nil && *summary.GoVersionsDiffer != *want {
				test.Errorf("the summary says the versions differ as %+v, want %+v", summary.GoVersionsDiffer, want)
			}
			if !summary.Complete || summary.ExitCode != exitClean {
				test.Errorf("the summary reads complete %t and exit %d, want a complete run that exits clean",
					summary.Complete, summary.ExitCode)
			}
		})
	}
}
