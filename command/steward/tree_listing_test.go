//go:build unix

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A change on main to a package a binary links, with its command's directory left as it was, makes the binary's inputs
// differ, and names the package; a branch that holds the change reads the same (#ehjasc6). Before, only
// command/steward was compared, so after #j3bfnyt changed internal/go_language/project every older branch read as
// main's.
//
// The fixture is a module whose command/steward imports internal/gate, which imports internal/deeper, and
// internal/unlinked, which nothing the binary links imports. A change on main to deeper differs; one to unlinked does
// not.
func TestABinarysInputsDifferWhenAPackageItLinksDiffers(test *testing.T) {
	test.Parallel()
	for _, change := range []struct {
		name, file  string
		branchHasIt bool
		wantDiffers string
	}{
		{name: "a package the binary links, two imports down", file: "internal/deeper/deeper.go",
			wantDiffers: "internal/deeper"},
		{name: "the same change, which the branch already holds", file: "internal/deeper/deeper.go",
			branchHasIt: true},
		{name: "a package the binary never links", file: "internal/unlinked/unlinked.go"},
		{name: "go.sum, which pins what the binary links from outside", file: "go.sum", wantDiffers: "go.sum"},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			files := map[string]string{
				"go.mod": "module example.com/fixture\n\ngo 1.27\n",
				"go.sum": "",
				"command/steward/main.go": "package main\n\nimport _ \"example.com/fixture/internal/gate\"\n\n" +
					"func main() {}\n",
				"internal/gate/gate.go":         "package gate\n\nimport _ \"example.com/fixture/internal/deeper\"\n",
				"internal/deeper/deeper.go":     "package deeper\n",
				"internal/unlinked/unlinked.go": "package unlinked\n",
			}
			for name, contents := range files {
				writeFixtureFile(test, filepath.Join(fixture.repository, name), contents)
			}
			fixture.git(fixture.repository, "add", ".")
			fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("a module the binary links"))
			worktreeA := fixture.worktree("a")
			fixture.git(worktreeA, "merge", "-q", "--no-edit", "-m", "Merge main", "main")
			// Main moves on, in a file the binary links or one it doesn't.
			writeFixtureFile(test, filepath.Join(fixture.repository, change.file), files[change.file]+"// changed\n")
			fixture.git(fixture.repository, "commit", "-q", "-am", fixtureSubject("change "+change.file))
			if change.branchHasIt {
				fixture.git(worktreeA, "merge", "-q", "--no-edit", "-m", "Merge main", "main")
			}

			froms, tos, treesError := readTreeListings(worktreeA, "HEAD", "main")
			if treesError != nil {
				test.Fatal(treesError)
			}
			if differs := buildInputsDiffer(worktreeA, froms, tos, "command/steward", nil, "the binary",
				false); differs != change.wantDiffers {
				test.Errorf("the binary's inputs differ in %q, want %q", differs, change.wantDiffers)
			}
		})
	}
}

// writeFixtureFile writes a file, making its directory. A file something then runs is written with
// writeExecutableFixture, since Linux can refuse to start one written here.
func writeFixtureFile(test *testing.T, path string, contents string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}
