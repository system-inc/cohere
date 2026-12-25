package load

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// secondPlace is a workspace whose module imports a package one module holds, and the save that has a second module of
// the build hold it too, so go refuses the import as ambiguous, or takes the second's.
type secondPlace struct {
	files map[string]string
	save  func(test *testing.T, root string)

	// folder is the workspace's below the files' root, empty for the root itself.
	folder string

	// readLate says no walk enters a folder the listing names, so its first is kept without its answer (keepListing).
	readLate bool

	// taken is the folder below the workspace the import is of after the save, empty where go refuses it.
	taken string
}

// secondPlaceFiles are more over a module that imports path, and requires example.com/a from ./a, which holds it at
// held, and example.com/a/b, whose path is the longer beginning of path, from ./ab, which doesn't.
func secondPlaceFiles(path string, held string, more map[string]string) map[string]string {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n\nrequire (\n\texample.com/a v0.0.0\n\texample.com/a/b v0.0.0\n" +
			")\n\nreplace example.com/a => ./a\n\nreplace example.com/a/b => ./ab\n",
		"m.go":      "package m\n\nimport _ \"" + path + "\"\n",
		"a/go.mod":  "module example.com/a\n\ngo 1.27\n",
		held:        "package c\n",
		"ab/go.mod": "module example.com/a/b\n\ngo 1.27\n",
	}
	maps.Copy(files, more)
	return files
}

// secondPlaces are the ways a second module comes to hold an imported package, by what is saved.
func secondPlaces() map[string]secondPlace {
	const path = "example.com/a/b/c"
	const below = "example.com/a/b/testdata/c"
	return map[string]secondPlace{
		"in a folder made for it": {files: secondPlaceFiles(path, "a/b/c/c.go", nil),
			save: written("ab/c/c.go", "package c\n")},
		"in a folder without Go": {files: secondPlaceFiles(path, "a/b/c/c.go", map[string]string{
			"ab/c/README.md": "C.\n"}), save: written("ab/c/c.go", "package c\n")},
		"in the module of the shorter path": {files: secondPlaceFiles(path, "ab/c/c.go", nil),
			save: written("a/b/c/c.go", "package c\n")},
		"in a file another build holds": {files: secondPlaceFiles(path, "a/b/c/c.go", nil),
			save: written("ab/c/c_windows.go", "package c\n")},
		"in a module beside the workspace": {folder: "workspace", files: map[string]string{
			"workspace/go.mod": "module example.com/m\n\ngo 1.27\n\nrequire (\n\texample.com/a v0.0.0\n" +
				"\texample.com/a/b v0.0.0\n)\n\nreplace example.com/a => ../a\n\nreplace example.com/a/b => ../ab\n",
			"workspace/m.go": "package m\n\nimport _ \"" + path + "\"\n",
			"a/go.mod":       "module example.com/a\n\ngo 1.27\n", "a/b/c/c.go": "package c\n",
			"ab/go.mod": "module example.com/a/b\n\ngo 1.27\n",
		}, save: written("ab/c/c.go", "package c\n")},
		"at a module's own root": {files: secondPlaceFiles(path, "a/b/c/c.go", map[string]string{
			"go.mod": "module example.com/m\n\ngo 1.27\n\nrequire (\n\texample.com/a v0.0.0\n" +
				"\texample.com/a/b/c v0.0.0\n)\n\nreplace example.com/a => ./a\n\n" +
				"replace example.com/a/b/c => ./abc\n",
			"abc/go.mod": "module example.com/a/b/c\n\ngo 1.27\n"}), save: written("abc/c.go", "package c\n")},
		"below testdata made for it": {files: secondPlaceFiles(below, "a/b/testdata/c/c.go", nil),
			save: written("ab/testdata/c/c.go", "package c\n"), readLate: true},
		"below a main module's testdata": {files: secondPlaceFiles(below, "a/b/testdata/c/c.go", map[string]string{
			"go.work": "go 1.27\n\nuse (\n\t.\n\t./ab\n)\n", "ab/b.go": "package b\n",
			"go.mod": "module example.com/m\n\ngo 1.27\n\nrequire example.com/a v0.0.0\n\n" +
				"replace example.com/a => ./a\n",
			"ab/testdata/README.md": "Data.\n"}), save: written("ab/testdata/c/c.go", "package c\n"), readLate: true,
			taken: "ab/testdata/c"},
		"in a folder that stops being a module": {files: secondPlaceFiles(path, "a/b/c/c.go", map[string]string{
			"ab/c/c.go": "package c\n", "ab/c/go.mod": "module example.com/other\n\ngo 1.27\n"}),
			save: removed("ab/c/go.mod"), readLate: true},
	}
}

// An import two modules of the build hold is one go refuses, or one it takes from the main module alone, and the next
// run lists it so, though no file or folder of a listed package has moved since the listing was kept (#xsfay35).
func TestAnImportASecondModuleComesToHoldIsListedByTheNextRun(test *testing.T) {
	test.Parallel()

	for name, each := range secondPlaces() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := test.TempDir()
			writeListingFiles(test, root, each.files)
			runs := &aheadRuns{root: filepath.Join(root, each.folder), patterns: []string{"./..."},
				environment: []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="}, store: newMemoryStore()}
			holdToSecondPlace(test, runs, each, func() { each.save(test, root) })
		})
	}
}

// A package of the module cache is found in a second module as any other is, though its own folder never moves.
func TestAnImportOfACachedModuleIsListedOnceAFolderHoldsItToo(test *testing.T) {
	test.Parallel()

	workspace, environment := writeStaleWorkspace(test, staleWorkspaceFiles, map[string]string{
		"a/go.mod": "module example.com/a\n\ngo 1.21\n\nrequire (\n\texample.com/dep v1.0.0\n" +
			"\texample.com/dep/deep v0.0.0\n)\n\nreplace example.com/dep/deep => ../deep\n",
		"a/a.go":      "package a\n\nimport _ \"example.com/dep/deep/below\"\n",
		"deep/go.mod": "module example.com/dep/deep\n\ngo 1.21\n",
	})
	runs := &aheadRuns{root: workspace, patterns: []string{"example.com/a/..."}, environment: environment,
		store: newMemoryStore()}
	holdToSecondPlace(test, runs, secondPlace{}, func() {
		written("deep/below/below.go", "package below\n")(test, workspace)
	})
}

// holdToSecondPlace fails the test unless runs' listing is kept while nothing changes, from its second run on or, where
// place is read late, its third, and is made again by the run after save, the import refused, or of place's folder.
func holdToSecondPlace(test *testing.T, runs *aheadRuns, place secondPlace, save func()) {
	test.Helper()
	first, _ := runs.next(test)
	if first.hasError() {
		test.Fatal("the first run's listing has an error, so nothing here would keep it")
	}
	if _, kept := runs.next(test); kept == place.readLate {
		test.Fatalf("the second run reads the listing kept %t, want %t", kept, !place.readLate)
	}
	if _, kept := runs.next(test); !kept {
		test.Fatal("the third run lists again")
	}
	save()
	listed, kept := runs.next(test)
	if kept {
		test.Error("the run after a second module held the package reads the listing from before it")
	}
	if place.taken != "" {
		if !slices.ContainsFunc(listed.packages, func(each *listedPackage) bool {
			return strings.HasSuffix(each.Directory, string(filepath.Separator)+filepath.FromSlash(place.taken))
		}) {
			test.Errorf("the run after a second module held the package lists none in %s", place.taken)
		}
	} else if !strings.Contains(listingErrors(listed), "ambiguous import") {
		test.Errorf("the run after a second module held the package lists %q, want an ambiguous import",
			listingErrors(listed))
	}
	runs.holdToFresh(test)
}

// listingErrors are what listed says is wrong with its packages, a line each.
func listingErrors(listed *listing) string {
	var said strings.Builder
	for _, each := range listed.packages {
		if each.Error != nil {
			fmt.Fprintln(&said, each.Error.Message)
		}
	}
	return said.String()
}

// The driver replays a whole run while none of its inputs has moved, so a second module that comes to hold an imported
// package moves one, a folder's entries (#xsfay35).
func TestASecondModuleHoldingAnImportMovesTheInputs(test *testing.T) {
	test.Parallel()

	for name, each := range secondPlaces() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			holdToMovedInputs(test, each.files, each.folder, each.save)
		})
	}
}

// holdToMovedInputs fails the test unless save moves an input of a load of the workspace in folder of files, whose
// inputs stand still until then.
func holdToMovedInputs(
	test *testing.T, files map[string]string, folder string, save func(test *testing.T, root string),
) {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeListingFiles(test, root, files)
	loaded, loadError := Packages(filepath.Join(root, folder), []string{"./..."},
		[]string{"CGO_ENABLED=0", "GOFLAGS="}, nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	inputs := loaded.Inputs()
	before := inputsNow(inputs)
	if again := inputsNow(inputs); again != before {
		test.Fatalf("the inputs moved with nothing saved:\n%s\nthen\n%s", before, again)
	}
	save(test, root)
	if inputsNow(inputs) == before {
		test.Errorf("no input moved, so the driver replays the run:\n%s", before)
	}
}

// inputsNow is what inputs' directories hold now, a line each. The driver keeps when each last changed, which moves
// with what it holds.
func inputsNow(inputs Inputs) string {
	var found strings.Builder
	for _, directory := range inputs.Directories {
		entries, readError := os.ReadDir(directory)
		fmt.Fprintf(&found, "%s holds", directory)
		for _, entry := range entries {
			fmt.Fprintf(&found, " %s", entry)
		}
		fmt.Fprintln(&found, "", readError)
	}
	return found.String()
}

// The way to another place names no more than decides it: from below the module's directory to the last folder there,
// ended by a go.mod, and never in the module that holds the package, or one whose path only starts with the same
// letters.
func TestTheWayToAnotherPlaceEndsWhereGoStopsLooking(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, map[string]string{
		"whole/b/c/README.md": "C.\n", "short/b/README.md": "B.\n", "none/README.md": "None.\n",
		"ended/b/go.mod": "module example.com/ended\n", "ended/b/c/c.go": "package c\n",
		"letters/b/c/c.go": "package c\n",
	})
	graph := moduleGraph{}
	for _, name := range []string{"whole", "short", "none", "ended"} {
		graph.folders = append(graph.folders, folderModule{path: "example.com/a", directory: filepath.Join(root, name)})
	}
	graph.folders = append(graph.folders,
		folderModule{path: "example.com/a/b/c", directory: filepath.Join(root, "whole")},
		folderModule{path: "example.com/lett", directory: filepath.Join(root, "letters")})
	for _, each := range []struct {
		importPath string
		owner      string
		want       string
	}{
		{"example.com/a/b/c", "example.com/other", "whole[whole/b whole/b/c] short[short/b] none[none] " +
			"ended[ended/b] whole[whole]"},
		{"example.com/a/b/c", "example.com/a", "whole[whole]"},
		{"example.com/a/testdata", "example.com/other", "whole[whole]whole/testdata short[short]short/testdata " +
			"none[none]none/testdata ended[ended]ended/testdata"},
		{"example.com/letters/b/c", "example.com/other", ""},
	} {
		var got []string
		for _, place := range graph.placeFinder().otherPlaces(each.importPath, each.owner) {
			got = append(got, fmt.Sprintf("%s%s%s", place.module, place.folders, place.unseen))
		}
		found := strings.ReplaceAll(strings.Join(got, " "), root+string(filepath.Separator), "")
		if found != each.want {
			test.Errorf("%s in %s could come to be at\n%s\nwant\n%s", each.importPath, each.owner, found, each.want)
		}
	}
}

// A finder asks the disk about a folder once, so what one gathering says of it is one answer, and the next gathering's
// finder asks again, so a folder or a go.mod made between the two is seen (#07sw42x).
func TestAPlaceFinderAsksOnceAndTheNextAsksAgain(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, map[string]string{"module/b/README.md": "B.\n"})
	graph := moduleGraph{folders: []folderModule{{path: "example.com/a", directory: filepath.Join(root, "module")}}}
	placesOf := func(finder *placeFinder) string {
		var said []string
		for _, place := range finder.otherPlaces("example.com/a/b/c", "example.com/other") {
			for _, folder := range place.folders {
				said = append(said, filepath.ToSlash(strings.TrimPrefix(folder, root+string(filepath.Separator))))
			}
		}
		return strings.Join(said, " ")
	}
	first := graph.placeFinder()
	if got := placesOf(first); got != "module/b" {
		test.Fatalf("before c is made the places are %q, want module/b", got)
	}
	written("module/b/c/README.md", "C.\n")(test, root)
	if got := placesOf(first); got != "module/b" {
		test.Errorf("the same finder, once c is made, says %q, want its first answer", got)
	}
	second := graph.placeFinder()
	if got := placesOf(second); got != "module/b module/b/c" {
		test.Errorf("the next finder says %q, want c's folder too", got)
	}
	written("module/b/go.mod", "module example.com/made\n")(test, root)
	if got := placesOf(second); got != "module/b module/b/c" {
		test.Errorf("the same finder, once a go.mod ends the module at b, says %q, want its first answer", got)
	}
	if got := placesOf(graph.placeFinder()); got != "module/b" {
		test.Errorf("the next finder says %q, want the way to end at b", got)
	}
}
