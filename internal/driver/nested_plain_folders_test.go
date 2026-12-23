package driver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The scan of the submodules keeps every folder it lists for the build, which lists them next, and reads none a second
// time: a folder the run has already listed answers from that listing. The planted listing names a settings file the
// disk doesn't hold, so a scan that read the disk again would refuse nothing.
func TestTheSubmoduleScanSharesTheRunsListings(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".git/HEAD": "ref: refs/heads/main\n",
		".gitmodules": "[submodule \"one\"]\n\tpath = one\n\turl = ../one\n" +
			"[submodule \"two\"]\n\tpath = two\n\turl = ../two\n",
		"one/.git":            "gitdir: ../.git/modules/one\n",
		"two/.git":            "gitdir: ../.git/modules/two\n",
		"one/docs/data.json":  "{}\n",
		"two/docs/data.json":  "{}\n",
		"elsewhere/Cohere.ts": "export default {};\n",
	})
	listings := program.NewDirectoryListings()
	walks, refusal := refuseNestedPlainFolderSettings(root, listings)
	if refusal != nil {
		test.Fatalf("two clean submodules were refused: %v", refusal)
	}
	if len(walks) != 2 || walks[0].Root != filepath.Join(root, "one") || walks[1].Root != filepath.Join(root, "two") {
		test.Fatalf("the walks are %+v, want one's and then two's", walks)
	}
	for _, folder := range []string{"one", "one/docs", "two", "two/docs"} {
		if _, listed := listings.Listing(filepath.Join(root, folder)); !listed {
			test.Errorf("the scan listed %s and didn't keep the listing", folder)
		}
	}

	planted, readDirectoryError := os.ReadDir(filepath.Join(root, "elsewhere"))
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	listings.Add(filepath.Join(root, "two", "docs"), planted)
	if _, plantedRefusal := refuseNestedPlainFolderSettings(root, listings); plantedRefusal == nil {
		test.Error("the scan read two/docs from the disk, though the run had listed it")
	}
}

// Whether a file is there is answered by the run's listings only when its folder is listed and names nothing like it.
func TestAFileIsAskedOfTheDiskUnlessItsFoldersListingLeavesItOut(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"listed/.gitignore":   "scratch\n",
		"listed/later.txt":    "",
		"unlisted/.gitignore": "scratch\n",
	})
	if symlinkError := os.Symlink("nowhere", filepath.Join(root, "listed", "dangling")); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	entries, readDirectoryError := os.ReadDir(filepath.Join(root, "listed"))
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	listings := program.NewDirectoryListings()
	listings.Add(filepath.Join(root, "listed"), entries)
	writeTree(test, root, map[string]string{"listed/unnamed.txt": ""})
	invocation := &cohereInvocation{discoveredListings: listings}
	_, upperCaseError := os.Stat(filepath.Join(root, "listed", ".GITIGNORE"))
	for path, want := range map[string]bool{
		"listed/.gitignore":   true,
		"listed/dangling":     false,
		"listed/unnamed.txt":  false,
		"unlisted/.gitignore": true,
		"unlisted/absent":     false,
		// A disk that ignores case finds it, and one that doesn't has none.
		"listed/.GITIGNORE": upperCaseError == nil,
	} {
		if got := isOnDisk(invocation, filepath.Join(root, path)); got != want {
			test.Errorf("%s is on disk: %t, want %t", path, got, want)
		}
	}
	if !isOnDisk(&cohereInvocation{}, filepath.Join(root, "listed", "unnamed.txt")) {
		test.Error("a run with no listings didn't ask the disk")
	}
}

// Discovery lists a submodule's folders to count what the root's ignorePatterns match there, and keeps those listings
// for the scan and the build. A folder a pattern takes whole is never listed.
func TestDiscoveryKeepsTheListingsOfASubmoduleItCounts(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"tsconfig.json":              discoveryTsconfig,
		"library/.git":               "gitdir: ../.git/modules/library\n",
		"library/source/deep/One.ts": "export const one = 1;\n",
		"library/taken/Two.ts":       "export const two = 2;\n",
		"library/inner/.git":         "gitdir: ../../.git/modules/inner\n",
		"library/inner/docs/data.md": "# data\n",
	})
	found, discoverProjectsError := discoverProjects(root, []string{"library/taken/**"})
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	for folder, want := range map[string]bool{
		"library":             true,
		"library/source":      true,
		"library/source/deep": true,
		"library/inner":       true,
		"library/inner/docs":  true,
		"library/taken":       false,
	} {
		if _, listed := found.Listings.Listing(filepath.Join(root, folder)); listed != want {
			test.Errorf("%s is among discovery's listings: %t, want %t", folder, listed, want)
		}
	}
}
