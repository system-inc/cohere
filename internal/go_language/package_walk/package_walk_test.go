package package_walk_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
)

// walkedFiles are a module's files below its root, each by its slash path, chosen so each directory go's walk leaves
// out holds a package and a go.mod of its own that a walk entering it would find.
var walkedFiles = map[string]string{
	"go.mod":                      "module example.com/walked\n\ngo 1.27\n",
	"walked.go":                   "package walked\n",
	"ordinary/ordinary.go":        "package ordinary\n",
	"ordinary/deeper/deeper.go":   "package deeper\n",
	".hidden/hidden.go":           "package hidden\n",
	".hidden/inner/go.mod":        "module example.com/hidden\n",
	"_under/under.go":             "package under\n",
	"_under/inner/go.mod":         "module example.com/under\n",
	"testdata/fixture.go":         "package fixture\n",
	"testdata/inner/go.mod":       "module example.com/fixture\n",
	"nested/go.mod":               "module example.com/nested\n\ngo 1.27\n",
	"nested/nested.go":            "package nested\n",
	"nested/inner/go.mod":         "module example.com/nested/inner\n\ngo 1.27\n",
	"nested/inner/inner.go":       "package inner\n",
	"nested/inner/.hidden/go.mod": "module example.com/nested/hidden\n",
}

// copyWalked writes walkedFiles into a directory of the test's own and returns it, its links resolved, so each walked
// path is named as the walk names it.
func copyWalked(test *testing.T) string {
	test.Helper()
	root, rootError := filepath.EvalSymlinks(test.TempDir())
	if rootError != nil {
		test.Fatal(rootError)
	}
	for name, contents := range walkedFiles {
		file := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root
}

// Skips leaves out a name go's walk leaves out, one that starts with a dot or an underscore and testdata, and keeps
// every other, one with a dot or an underscore past its first character among them.
func TestSkipsLeavesOutWhatGoLeavesOut(test *testing.T) {
	test.Parallel()
	for _, name := range []string{".hidden", ".git", "_under", "testdata"} {
		if !package_walk.Skips(name) {
			test.Errorf("Skips(%q) is false, and go's walk leaves it out", name)
		}
	}
	for _, name := range []string{"ordinary", "with.dot", "with_under", "testdata2", "Testdata"} {
		if package_walk.Skips(name) {
			test.Errorf("Skips(%q) is true, and go's walk enters it", name)
		}
	}
}

// Directories walks the root and its ordinary directories, every depth of them, and leaves out a dot directory, an
// underscore directory, testdata and a nested module, each with everything below it, and never follows a symbolic
// link to a directory, as go's walk doesn't.
func TestDirectoriesWalksWhatGoWalks(test *testing.T) {
	test.Parallel()
	root := copyWalked(test)
	if linkError := os.Symlink(filepath.Join(root, "ordinary"), filepath.Join(root, "linked")); linkError != nil {
		test.Fatal(linkError)
	}
	walked, whole := package_walk.Directories(root)
	if !whole {
		test.Fatalf("%s was not walked whole", root)
	}
	relative := make([]string, 0, len(walked))
	for _, directory := range walked {
		named, relativeError := filepath.Rel(root, directory)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		relative = append(relative, filepath.ToSlash(named))
	}
	slices.Sort(relative)
	if want := []string{".", "ordinary", "ordinary/deeper"}; !slices.Equal(relative, want) {
		test.Errorf("Directories walked %v, want %v", relative, want)
	}
}

// ModulesBelow lists the root's go.mod and each nested module's, a module nested in a nested module among them,
// sorted, and none in a directory go's walk leaves out.
func TestModulesBelowListsNestedModules(test *testing.T) {
	test.Parallel()
	root := copyWalked(test)
	modules, modulesError := package_walk.ModulesBelow(root)
	if modulesError != nil {
		test.Fatal(modulesError)
	}
	if want := []string{"go.mod", "nested/go.mod", "nested/inner/go.mod"}; !slices.Equal(modules, want) {
		test.Errorf("ModulesBelow listed %v, want %v", modules, want)
	}
}

// MembershipLines names each module file of the workspace by its digest or as absent, and each nested go.mod the walk
// reaches by its digest, once each.
func TestMembershipLinesNameEachModuleFile(test *testing.T) {
	test.Parallel()
	root := copyWalked(test)
	lines, linesError := package_walk.MembershipLines(root, []string{"."})
	if linesError != nil {
		test.Fatal(linesError)
	}
	digestOf := func(name string) string {
		digest := sha256.Sum256([]byte(walkedFiles[name]))
		return hex.EncodeToString(digest[:])
	}
	want := []string{
		"membership go.work absent",
		"membership go.work.sum absent",
		"membership Cohere.ts absent",
		"membership Cohere.jsonc absent",
		"membership go.mod " + digestOf("go.mod"),
		"membership go.sum absent",
		"membership nested/go.mod " + digestOf("nested/go.mod"),
		"membership nested/inner/go.mod " + digestOf("nested/inner/go.mod"),
	}
	if !slices.Equal(lines, want) {
		test.Errorf("MembershipLines are\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}
