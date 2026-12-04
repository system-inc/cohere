package go_language

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules"
)

// placedFixture is the placed-packages case's fixture: two oracles placed in its tool module (#hkd0np1).
var placedFixture = filepath.Join("testdata", "placed-packages")

// treeBytes is every file below directory, by its path there, with its bytes.
func treeBytes(test *testing.T, directory string) map[string]string {
	test.Helper()
	files := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		files[path] = string(contents)
		return readError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

// A placed package's files are checked at their own paths, each counted as built by its placed package's build, so a
// summary reads them as covered rather than as a gap; and the run writes nothing below the module it places them in,
// whose tree is byte for byte what it was, with no directory at the place the package was placed (#hkd0np1).
func TestAPlacedPackageIsCheckedAtItsOwnPathsAndItsModuleIsNeverWritten(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	module := filepath.Join(root, "tool")
	before := treeBytes(test, module)
	ran, standardError := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	if standardError != "" {
		test.Errorf("the run said on stderr:\n%s", standardError)
	}
	for _, oracle := range []string{"alpha", "beta"} {
		reason := `{"file":"` + filepath.Join(root, "oracles", "rules", oracle, "oracle.go") +
			`","reason":"checked by the placed package tool/placed_oracle build"}`
		if !strings.Contains(ran.stream, reason) {
			test.Errorf("the project record holds no %s, so the %s oracle is not counted as built", reason, oracle)
		}
	}
	finding := `"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") + `","line":8`
	if !strings.Contains(ran.stream, finding) {
		test.Errorf("the planted initialism is not reported at its own path, %s:\n%s", finding, ran.stream)
	}
	if after := treeBytes(test, module); !maps.Equal(before, after) {
		test.Errorf("the module's tree moved under the run:\nbefore %v\nafter  %v", before, after)
	}
	if _, statError := os.Lstat(filepath.Join(module, "placed_oracle")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the run left the placed package's directory on the disk (%v)", statError)
	}
}

// A placed package whose module fails to type-check under its tags fails its build in words, at the first of its
// files, and the run is incomplete, never a green over a package that never type-checked: the module's own type
// error is never dropped as a dependency's findings are.
func TestAPlacedPackageWhoseModuleFailsToTypeCheckFailsInWords(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	thing := filepath.Join(root, "tool", "internal", "thing", "thing.go")
	contents, readError := os.ReadFile(thing)
	if readError != nil {
		test.Fatal(readError)
	}
	broken := string(contents) + "\n// broken is a type error in the module's own package.\nvar broken int = \"text\"\n"
	if writeError := os.WriteFile(thing, []byte(broken), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	failure := `"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") + `","line":1`
	if !strings.Contains(ran.stream, failure) ||
		!strings.Contains(ran.stream, "the placed package tool/placed_oracle was not checked: 1 type errors outside "+
			"its files") {
		test.Errorf("the module's type error did not fail the placed build in words:\n%s", ran.stream)
	}
	if !strings.Contains(ran.stream, `"complete":false`) {
		test.Errorf("the run called itself complete over a placed package that never type-checked:\n%s", ran.stream)
	}
	if strings.Contains(ran.stream, "alphaURL") {
		test.Errorf("a placed package that never type-checked was linted:\n%s", ran.stream)
	}
}

// A placed package whose module is missing, as a submodule not checked out, leaves its files a gap the project record
// names, never skipped in silence and never read as checked, and the rest of the project is checked (#hkd0np1).
func TestAPlacedPackageWhoseModuleIsMissingIsANamedGap(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	if removeError := os.Remove(filepath.Join(root, "tool", "go.mod")); removeError != nil {
		test.Fatal(removeError)
	}
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	reason := `{"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") +
		`","reason":"not checked: its placed package tool/placed_oracle compiles in tool, which holds no go.mod"}`
	if !strings.Contains(ran.stream, reason) {
		test.Errorf("the project record holds no %s:\n%s", reason, ran.stream)
	}
	if strings.Contains(ran.stream, "placedPackages") {
		test.Errorf("a placed package that never loaded is named as checked:\n%s", ran.stream)
	}
}
