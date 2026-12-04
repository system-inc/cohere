package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/settings"
)

// placedTree writes a settings directory holding a module, tool, and two oracles both named oracle.go, and returns it.
func placedTree(test *testing.T) string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range map[string]string{
		"tool/go.mod":                 "module example.com/tool\n\ngo 1.24\n",
		"oracles/rules/a/oracle.go":   "package main\n",
		"oracles/rules/b/oracle.go":   "package main\n",
		"oracles/rules/b/README.md":   "# not Go\n",
		"oracles/testdata/harness.go": "package main\n",
	} {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return directory
}

// placedOracles is a placed package of placedTree's oracles in its tool module.
var placedOracles = settings.PlacedPackage{
	Files:  []string{"oracles/testdata/harness.go", "oracles/rules/*/oracle.go"},
	Module: "tool",
	As:     "placed_oracle",
	Reason: "a fixture",
}

// A placed package resolves to its Go files, sorted, each with a virtual name below its directory that is unique where
// two files share a name and means nothing to go/build, and its overlay replaces each virtual name with the file on
// the disk (#hkd0np1).
func TestAPlacedPackageResolvesToUniqueVirtualNames(test *testing.T) {
	test.Parallel()
	directory := placedTree(test)
	resolved, resolveError := ResolvePlaced(directory, []settings.PlacedPackage{placedOracles})
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	placed := resolved[0]
	want := map[string]string{
		"oracles/rules/a/oracle.go":   "placed0_oracle_placed.go",
		"oracles/rules/b/oracle.go":   "placed1_oracle_placed.go",
		"oracles/testdata/harness.go": "placed2_harness_placed.go",
	}
	if len(placed.Files) != len(want) {
		test.Fatalf("resolved %+v, want %d files", placed.Files, len(want))
	}
	for _, file := range placed.Files {
		relative, relativeError := filepath.Rel(directory, file.Real)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		if virtual := want[filepath.ToSlash(relative)]; file.Virtual != filepath.Join(directory, "tool",
			"placed_oracle", virtual) {
			test.Errorf("%s is placed at %s, want %s", relative, file.Virtual, virtual)
		}
	}
	overlay, overlayError := placed.Overlay()
	if overlayError != nil || !strings.Contains(string(overlay), `"Replace"`) ||
		!strings.Contains(string(overlay), placed.Files[0].Virtual) {
		test.Errorf("the overlay is %s (%v)", overlay, overlayError)
	}
	if placed.Label() != "tool/placed_oracle" {
		test.Errorf("the label is %q", placed.Label())
	}
}

// A placed package is refused where it would place nothing or write the module's tree: a package directory already
// on the disk, and a pattern that matches no Go file. A module with no go.mod is no refusal but a package that says
// why it is missing, so its files are a gap the run names.
func TestAPlacedPackageIsRefusedWhereItCouldNotBePlacedAlone(test *testing.T) {
	test.Parallel()
	for name, refused := range map[string]struct {
		change func(directory string, entry *settings.PlacedPackage)
		says   string
	}{
		"its directory on the disk": {func(directory string, _ *settings.PlacedPackage) {
			if makeError := os.Mkdir(filepath.Join(directory, "tool", "placed_oracle"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
		}, "which is on the disk"},
		"a pattern matching no Go file": {func(_ string, entry *settings.PlacedPackage) {
			entry.Files = []string{"oracles/rules/*/README.md"}
		}, "matches no Go file"},
	} {
		directory := placedTree(test)
		entry := placedOracles
		refused.change(directory, &entry)
		if _, resolveError := ResolvePlaced(directory, []settings.PlacedPackage{entry}); resolveError == nil ||
			!strings.Contains(resolveError.Error(), refused.says) {
			test.Errorf("%s was refused with %v, want it to say %q", name, resolveError, refused.says)
		}
	}
}

// A placed package whose module holds no go.mod, as a submodule not checked out, resolves with its files and says why
// it is missing, so the run names them as a gap rather than refusing (#hkd0np1).
func TestAPlacedPackageWhoseModuleIsMissingSaysWhy(test *testing.T) {
	test.Parallel()
	entry := placedOracles
	entry.Module = "absent"
	resolved, resolveError := ResolvePlaced(placedTree(test), []settings.PlacedPackage{entry})
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if want := "compiles in absent, which holds no go.mod"; resolved[0].Missing != want || len(resolved[0].Files) != 3 {
		test.Errorf("resolved %+v, want its three files and %q", resolved[0], want)
	}
	if reason := NotCheckedPlaced(resolved[0], resolved[0].Missing); strings.HasPrefix(reason, CheckedByBuildPrefix) {
		test.Errorf("a missing module's files read as checked: %q", reason)
	}
}
