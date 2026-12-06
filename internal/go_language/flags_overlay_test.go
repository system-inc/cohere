package go_language

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// flagsOverlayFixture is a module whose greeting package a go flags overlay places two virtual files in, each replaced
// by a file below adapters/testdata, which no walk of go's or the census's enters (#b5shc3f).
var flagsOverlayFixture = filepath.Join("testdata", "flags-overlay")

// flagsOverlayFiles are the fixture's virtual files at root, each by its replacement's path there.
func flagsOverlayFiles(root string) map[string]string {
	return map[string]string{
		filepath.Join(root, "greeting", "one_adapter.go"): filepath.Join(root, "adapters", "testdata", "one.go"),
		filepath.Join(root, "greeting", "two_adapter.go"): filepath.Join(root, "adapters", "testdata", "two.go"),
	}
}

// withFlagsOverlay writes the fixture's overlay at root to a file of the test's own, outside root, and sets the
// process's `GOFLAGS` to name it, as a run under `GOFLAGS='-overlay=<overlay.json>'` is started. It returns the file.
func withFlagsOverlay(test *testing.T, root string) string {
	test.Helper()
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": flagsOverlayFiles(root)})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlay := filepath.Join(test.TempDir(), "overlay.json")
	if writeError := os.WriteFile(overlay, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" -overlay="+overlay))
	return overlay
}

// A go flags overlay's virtual files are members of the census, each judged from its replacement's bytes, so the
// load reaching them is no file the census never counted: the run counts both, reports the planted initialism at its
// replacement's real path and never at the virtual one, and its inputs record names the overlay file and both
// replacements, so a replay misses when either moves (#b5shc3f).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAFlagsOverlaysVirtualFilesAreCountedAndJudgedAtTheirRealPaths(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	overlay := withFlagsOverlay(test, root)
	ran, noted := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	if strings.Contains(noted, "census never counted") {
		test.Fatalf("the census never counted the overlay's virtual files:\n%s", noted)
	}
	one := filepath.Join(root, "adapters", "testdata", "one.go")
	finding := `"file":"` + one + `","line":4`
	if !strings.Contains(ran.stream, finding) || !strings.Contains(ran.stream, "oneURL") {
		test.Errorf("the planted initialism is not reported at its replacement's path, %s:\n%s", finding, ran.stream)
	}
	for virtual, real := range flagsOverlayFiles(root) {
		// The inputs record names each replacement; no record names a virtual file but beside its real one.
		if !strings.Contains(ran.stream, `"`+real+`"`) {
			test.Errorf("no record names the replacement %s:\n%s", real, ran.stream)
		}
		for line := range strings.Lines(ran.stream) {
			if strings.Contains(line, `"file":"`+virtual+`"`) {
				test.Errorf("a record names the virtual %s as its file:\n%s", virtual, line)
			}
		}
	}
	if !strings.Contains(ran.stream, `"`+overlay+`"`) {
		test.Errorf("the inputs record names no overlay file %s:\n%s", overlay, ran.stream)
	}
	var project contract.ProjectRecord
	for line := range strings.Lines(ran.stream) {
		if strings.HasPrefix(line, `{"kind":"project"`) {
			if decodeError := json.Unmarshal([]byte(line), &project); decodeError != nil {
				test.Fatal(decodeError)
			}
		}
	}
	// greeting.go and the two virtual files.
	if project.FilesInPackage != 3 || project.FilesOurs != 3 || project.FilesInScope != 3 {
		test.Errorf("want 3 files counted, ours and in scope, the two virtual among them, got %+v", project)
	}
	if !strings.Contains(ran.stream, `"complete":true`) {
		test.Errorf("the run is not complete:\n%s\n%s", ran.stream, noted)
	}
}

// A run that fixes under a go flags overlay refuses outright, in words, before its first record: a fix in a virtual
// file would write to a name no disk holds (#b5shc3f).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAFixingRunUnderAFlagsOverlayRefusesInWords(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	withFlagsOverlay(test, root)
	arguments := []string{"--contract", fmt.Sprint(contract.Version), "--root", root}
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	exitCode := runOverlapping(arguments, nil, &standardOutput, &standardError, rules.All(), nil,
		isolatedSource(test, standardLibrarySource{}), true, nil)
	if exitCode != exitRefused {
		test.Errorf("exit %d, want %d", exitCode, exitRefused)
	}
	if !strings.Contains(standardError.String(), "--no-fix") ||
		!strings.Contains(standardError.String(), filepath.Join(root, "greeting", "one_adapter.go")) {
		test.Errorf("the refusal does not say why in words:\n%s", standardError.String())
	}
	if standardOutput.Len() != 0 {
		test.Errorf("a refused run wrote records:\n%s", standardOutput.String())
	}
}
