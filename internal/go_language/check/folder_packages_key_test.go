package check

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// folderExternalTests is the external test package of the folder the key tests write, by the ID the load gives it.
const folderExternalTests = "example.com/folder/x_test [example.com/folder/x.test]"

// An external test package's key, and its portable part, which an extra build restores from the host's run by, hold
// whether the package it tests has files in the build (#zmryat5). The external tests here import nothing of their
// folder's package, so nothing else of the key reads that package: an edit to its one file that leaves it a file moves
// neither, and its losing its last file and gaining one back each move both, back to the keys it had.
func TestAnExternalTestsKeyMovesWithWhetherItsFolderPackageHasFiles(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"go.mod":               "module example.com/folder\n\ngo 1.24\n",
		"x/x.go":               "package x\n\n// One is one.\nfunc One() int { return 1 }\n",
		"x/x_external_test.go": "package x_test\n\nimport \"testing\"\n\nfunc TestOne(test *testing.T) {}\n",
	})
	rules := []rule.Rule{structtagRule}
	keysOf := func(state string) (cache.Key, cache.Key) {
		test.Helper()
		session := NewCacheSession(testCaching(test, rules), rules)
		session.KeepForBuilds()
		loaded, loadError := load.PackagesCached(root, []string{"./..."}, []string{"GOWORK=off"}, nil,
			load.Caching{Restorer: session})
		if loadError != nil {
			test.Fatalf("%s: loading %s: %v", state, root, loadError)
		}
		if session.keptKeys == nil {
			test.Fatalf("%s: the restore keyed nothing: %v", state, session.counts.Problems)
		}
		for keyed, key := range session.keptKeys.Keys {
			if keyed.ID == folderExternalTests {
				return key, session.keptKeys.Portable[keyed]
			}
		}
		test.Fatalf("%s: no key of %s among %d packages", state, folderExternalTests, len(loaded.Packages))
		return cache.Key{}, cache.Key{}
	}
	write := func(contents string) {
		if writeError := os.WriteFile(filepath.Join(root, "x", "x.go"), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	withFile, withFilePortable := keysOf("x with its file")
	write("package x\n\n// One is one, edited.\nfunc One() int { return 1 }\n")
	edited, editedPortable := keysOf("x with its file edited")
	if edited != withFile || editedPortable != withFilePortable {
		test.Errorf("an edit that leaves x a file moved %s's key (%t) or portable part (%t)", folderExternalTests,
			edited != withFile, editedPortable != withFilePortable)
	}
	if removeError := os.Remove(filepath.Join(root, "x", "x.go")); removeError != nil {
		test.Fatal(removeError)
	}
	without, withoutPortable := keysOf("x without its file")
	if without == edited || withoutPortable == editedPortable {
		test.Errorf("x losing its last file left %s's key (%t) or portable part (%t) as it was", folderExternalTests,
			without == edited, withoutPortable == editedPortable)
	}
	write("package x\n\n// One is one, edited.\nfunc One() int { return 1 }\n")
	gained, gainedPortable := keysOf("x with its file again")
	if gained == without || gainedPortable == withoutPortable {
		test.Errorf("x gaining a file left %s's key (%t) or portable part (%t) as it was without one",
			folderExternalTests, gained == without, gainedPortable == withoutPortable)
	}
	if gained != edited || gainedPortable != editedPortable {
		test.Errorf("x with the same file again keyed %s otherwise than before it lost it", folderExternalTests)
	}
}

// The extra inputs keyInputs hands the keys are Caching.ExtraInputs' for every package, and the bit after them for an
// external test package alone: a package the table answers no external test package of keys only what it always did.
func TestKeyInputsAddTheBitToAnExternalTestPackageAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"go.mod":               "module example.com/folder\n\ngo 1.24\n",
		"x/ignored.go":         "//go:build ignore\n\npackage x\n",
		"x/x_external_test.go": "package x_test\n\nimport \"testing\"\n\nfunc TestOne(test *testing.T) {}\n",
		"y/y.go":               "package y\n",
	})
	loaded, loadError := load.Packages(root, []string{"./..."}, []string{"GOWORK=off"}, nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	session := &CacheSession{caching: &Caching{ExtraInputs: func(keyed *packages.Package) ([]string, error) {
		return []string{"extra of " + keyed.ID}, nil
	}}, folderPackages: loaded.FolderPackages}
	inputs := session.keyInputs()
	for _, keyed := range loaded.Roots {
		got, inputsError := inputs(keyed)
		if inputsError != nil {
			test.Fatal(inputsError)
		}
		wanted := []string{"extra of " + keyed.ID}
		if keyed.ID == folderExternalTests {
			wanted = append(wanted, "folder package has files: false")
		}
		if !slices.Equal(got, wanted) {
			test.Errorf("%s keys extra inputs %q, want %q", keyed.ID, got, wanted)
		}
	}
}
