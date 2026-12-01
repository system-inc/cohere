package load

import (
	"crypto/sha256"
	"testing"
)

// folderPackagesFiles are a module of three folders, each holding an external test package: one whose own package has
// files of its own, one whose own package has only in-package tests, and one whose own package's only file the build
// constraints leave out, so the build has no file of it.
var folderPackagesFiles = map[string]string{
	"go.mod": "module example.com/folders\n\ngo 1.27\n",

	"full/full.go":               "package full\n\n// Full is one.\nfunc Full() int { return 1 }\n",
	"full/full_external_test.go": "package full_test\n\nimport \"testing\"\n\nfunc TestFull(test *testing.T) {}\n",

	"testsonly/only_test.go": "package testsonly\n\nimport \"testing\"\n\nfunc TestOnly(test *testing.T) {}\n",
	"testsonly/external_test.go": "package testsonly_test\n\nimport \"testing\"\n\n" +
		"func TestExternal(test *testing.T) {}\n",

	"alone/ignored.go":       "//go:build ignore\n\npackage alone\n",
	"alone/external_test.go": "package alone_test\n\nimport \"testing\"\n\nfunc TestAlone(test *testing.T) {}\n",
}

// folderPackagesWanted are whether each external test package's own package has files in the build, by its ID.
var folderPackagesWanted = map[string]bool{
	"example.com/folders/full_test [example.com/folders/full.test]":           true,
	"example.com/folders/testsonly_test [example.com/folders/testsonly.test]": true,
	"example.com/folders/alone_test [example.com/folders/alone.test]":         false,
}

// requireFolderPackages fails unless folderPackages answers folderPackagesWanted for each external test package, and
// answers no other package of roots as one.
func requireFolderPackages(test *testing.T, path string, folderPackages *FolderPackages, roots []string) {
	test.Helper()
	for identifier, wanted := range folderPackagesWanted {
		hasFiles, external := folderPackages.HasFiles(identifier)
		if !external || hasFiles != wanted {
			test.Errorf("%s: %s reads has files %t, external %t, want %t, true", path, identifier, hasFiles, external,
				wanted)
		}
	}
	for _, identifier := range roots {
		if _, isWanted := folderPackagesWanted[identifier]; isWanted {
			continue
		}
		if hasFiles, external := folderPackages.HasFiles(identifier); external {
			test.Errorf("%s: %s, no external test package, reads as one, has files %t", path, identifier, hasFiles)
		}
	}
}

// Each load path records, for each external test package, whether the package it tests has files in the build, read
// from the listing: true where that package has files of its own or only in-package tests, false where the build
// constraints leave out its only file. The in-process lister's, go list's and a kept listing's graph alike, and no
// other package reads as an external test package (#zmryat5).
func TestEachLoadPathRecordsWhetherAnExternalTestsPackageHasFiles(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, folderPackagesFiles)
	environment := []string{"GOWORK=off", "CGO_ENABLED=0"}
	identifiersOf := func(loaded *Loaded) []string {
		var roots []string
		for _, root := range loaded.Roots {
			roots = append(roots, root.ID)
		}
		return roots
	}

	store := &listingMap{listings: map[[sha256.Size]byte][]byte{}}
	inProcess, loadError := PackagesCached(directory, []string{"./..."}, environment, nil, Caching{Listings: store})
	if loadError != nil {
		test.Fatal(loadError)
	}
	if !inProcess.ListedInProcess {
		test.Fatalf("the in-process lister did not answer: %s", inProcess.GoListReason)
	}
	requireFolderPackages(test, "in process", inProcess.FolderPackages, identifiersOf(inProcess))

	kept, keptError := PackagesCached(directory, []string{"./..."}, environment, nil, Caching{Listings: store})
	if keptError != nil {
		test.Fatal(keptError)
	}
	if !kept.ListingKept {
		test.Fatal("the second load listed again rather than read the kept listing")
	}
	requireFolderPackages(test, "kept", kept.FolderPackages, identifiersOf(kept))

	goEnvironment := goEnvironmentOf(test, directory, environment)
	goList, listError := listWithGoList(goEnvironment.guard, directory, goEnvironment.fullEnvironment,
		[]string{"./..."}, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	built := newGraph(goList, directory, nil)
	var roots []string
	for _, root := range built.roots {
		roots = append(roots, root.loaded.ID)
	}
	requireFolderPackages(test, "go list", built.folderPackages, roots)
}

// A nil table, as a caller that never loaded has, answers no package as an external test package.
func TestANilFolderPackagesAnswersNothing(test *testing.T) {
	test.Parallel()
	var folderPackages *FolderPackages
	hasFiles, external := folderPackages.HasFiles("example.com/folders/full_test [example.com/folders/full.test]")
	if hasFiles || external {
		test.Errorf("a nil table reads has files %t, external %t", hasFiles, external)
	}
}
