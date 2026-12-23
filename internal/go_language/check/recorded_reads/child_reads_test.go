package recorded_reads

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"honnef.co/go/tools/config"

	"github.com/system-inc/cohere/internal/go_language/check/recorded_reads/tree_tests"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/go_root"
	"github.com/system-inc/cohere/internal/testing/package_closure"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/cohere/modules/go_listing"
)

// openChildReads reads again each path of the tree at root the child read or looked for, by its own log and by the
// files go names of what it loaded (report.GoReads), so this test's log holds them and steward's read proof judges
// each: no log of a test shows what a process it starts reads. A path the child looked for and didn't find is read here
// too, and isn't there. The log is go's, of what a process reads through os, from before its packages' variables are
// set (plantEarly).
//
// It fails when a path is neither in the tree, as root names it or by its real path, nor under one of childPlaces, so
// one that reaches the tree by another name is refused rather than passed over, but for a link the child makes in a
// temporary directory, which steward's guard refuses its binary the means of (TestNoKeyedWholeTreeReaderCanMakeALink);
// and when the log itself shows no Go file, no go.mod, no directory or not earlyRead, since it is then no log of a
// whole run. What no log shows is a file opened by a system call of a package's own, which none of the engine's does
// but listed_directories', to list a directory each of whose Go files it opens through os; and a link read by
// os.Readlink, which a tree keyed so holds none of.
func openChildReads(test *testing.T, root string, heard report) {
	test.Helper()
	working, workingError := os.Getwd()
	if workingError != nil {
		test.Fatal(workingError)
	}
	realRoot, resolveError := filepath.EvalSymlinks(root)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if earlyReadError != nil {
		test.Fatal(earlyReadError)
	}
	places := childPlaces(test)
	seen, unplaced := map[string]bool{}, map[string]bool{}
	files, modules, directories, isEarly := 0, 0, 0, false
	read := func(name string) fs.FileInfo {
		relative, isInTree := below(root, name)
		if !isInTree {
			relative, isInTree = below(realRoot, name)
		}
		if !isInTree {
			// The child fails where one of these is there (configuredAbove), so each was looked for and not found.
			_, isAbove := below(filepath.Dir(name), root)
			_, isAboveReal := below(filepath.Dir(name), realRoot)
			isConfiguration := filepath.Base(name) == config.ConfigName && (isAbove || isAboveReal)
			if !isConfiguration && !slices.ContainsFunc(places, func(place string) bool {
				return isPlacedBy(place, name)
			}) {
				unplaced[name] = true
			}
			return nil
		}
		if seen[relative] {
			return nil
		}
		seen[relative] = true
		// A stat is judged as an open is, but where a reader's entry says one of its files is only stated, which this
		// one's doesn't.
		information, statError := os.Lstat(filepath.Join(root, relative))
		if statError != nil && !errors.Is(statError, fs.ErrNotExist) && !errors.Is(statError, syscall.ENOTDIR) {
			test.Fatalf("reading %s as the child did: %v", name, statError)
		}
		return information
	}
	for _, line := range heard.ChildReads {
		operation, name, _ := strings.Cut(line, " ")
		isEarly = isEarly || (operation == "stat" && name == earlyRead)
		if !filepath.IsAbs(name) {
			name = filepath.Join(working, name)
		}
		switch operation {
		case "chdir":
			working = name
		case "open", "stat":
			switch information := read(name); {
			case information == nil:
			case information.IsDir():
				directories++
			case filepath.Base(name) == "go.mod":
				modules++
			case filepath.Ext(name) == ".go":
				files++
			}
		}
	}
	for _, name := range heard.GoReads {
		read(name)
	}
	for _, name := range slices.Sorted(maps.Keys(unplaced)) {
		test.Errorf("the child read %s, which is neither in the tree nor where go keeps what it builds from", name)
	}
	if files == 0 || modules == 0 || directories == 0 || !isEarly {
		test.Errorf("the child's log shows it reading %d Go files, %d go.mods and %d directories of %s, and what it "+
			"reads before its log opens: %t, so it is no log of a whole run", files, modules, directories, root,
			isEarly)
	}
	test.Logf("the child read or looked for %d paths of the tree, %d Go files among them", len(seen), files)
}

// childPlaces are the directories outside the tree the child may read below: go's own root and caches, which steward's
// key holds by their content or by what the tree's go.sums pin, the directories for temporary files, which each run
// makes afresh, and the null device. Go's root and the temporary directories are named by their real paths too, as a
// process started in one names it; the caches are read as go env spells them, and resolving one would stat directories
// above it that steward's read proof refuses.
func childPlaces(test *testing.T) []string {
	test.Helper()
	places := []string{go_root.GoRoot(test), os.TempDir(), filepath.Dir(builtHeard.path)}
	for _, place := range slices.Clone(places) {
		real, resolveError := filepath.EvalSymlinks(place)
		if resolveError != nil {
			test.Fatal(resolveError)
		}
		places = append(places, real)
	}
	settings := exec.Command("go", "env", "GOMODCACHE", "GOCACHE")
	output, outputError := settings.Output()
	if outputError != nil {
		test.Fatal(outputError)
	}
	return append(places, append(strings.Split(strings.TrimSpace(string(output)), "\n"), os.DevNull)...)
}

// isPlacedBy reports whether name is place, lies below it, or is a directory on the way down to it, however its letters
// are cased: a process asks for its own path in capitals to learn whether the volume tells the two apart.
func isPlacedBy(place string, name string) bool {
	foldedPlace, foldedName := strings.ToLower(place), strings.ToLower(name)
	_, isBelow := below(foldedPlace, foldedName)
	_, isAbove := below(foldedName, foldedPlace)
	return isBelow || isAbove
}

// below is name's path from directory, and whether it is directory or lies below it.
func below(directory string, name string) (string, bool) {
	relative, relativeError := filepath.Rel(directory, name)
	return relative, relativeError == nil && filepath.IsLocal(relative)
}

// headerFiles are the lists of a package's files go reads only the headers of, beside those a build reads.
var headerFiles = []go_listing.FileList{go_listing.IgnoredGoFiles, go_listing.TestGoFiles, go_listing.XTestGoFiles}

// The packages steward keys this reader by, those tree_tests.EnginePatterns names and each of ours they import as
// package_closure reads imports, hold every file of the tree go reads to build the child and to list what it loads
// (#xc18hvv). It asks go list, so it finds an import package_closure reads otherwise than go does, or a package the
// child comes to be built from that the patterns lack. The key it judges holds what its answer turns on, those files,
// go itself, and by this test's binary how package_closure reads an import, so a change to any reruns it. A closure of
// one engine package alone is shown to miss a rule's file and one outside go_language.
func TestItsGoReadsNoPackageItsKeyLeavesOut(test *testing.T) {
	test.Parallel()
	root := coheresRoot(test)
	arguments := append([]string{"-test", "./internal/go_language/check/recorded_reads"}, tree_tests.EnginePatterns...)
	read := []string{}
	for _, listed := range build_inputs.Listing(test, root, []string{"TestGoFiles", "XTestGoFiles"}, arguments...) {
		if listed.Standard {
			continue
		}
		for _, file := range listed.SourceFiles(append(go_listing.BuildFileLists(), headerFiles...)) {
			// A test main go generates is named by its path in the build cache: go's own, not ours.
			if filepath.IsAbs(file) {
				continue
			}
			relative, relativeError := filepath.Rel(root, listed.Path(file))
			// The go.sum that pins a module of the module cache holds it, and its gitlink's commit the submodule.
			if relativeError == nil && filepath.IsLocal(relative) &&
				!strings.HasPrefix(filepath.ToSlash(relative), typescript_submodule.Path+"/") {
				read = append(read, filepath.ToSlash(relative))
			}
		}
	}
	left := func(patterns ...string) []string {
		closure, closureError := package_closure.Read(os.DirFS(root), patterns)
		if closureError != nil {
			test.Fatal(closureError)
		}
		return slices.DeleteFunc(slices.Clone(read), closure.Holds)
	}
	if missed := left(tree_tests.EnginePatterns...); len(missed) > 0 {
		test.Errorf("go reads %d files its key doesn't hold, %q first", len(missed), missed[0])
	}
	missed := left("./internal/go_language/build_reads/...")
	isRule := func(file string) bool { return strings.HasPrefix(file, "internal/go_language/rules/") }
	isOutside := func(file string) bool { return !strings.HasPrefix(file, "internal/go_language/") }
	if !slices.ContainsFunc(missed, isRule) || !slices.ContainsFunc(missed, isOutside) {
		test.Errorf("a key by one engine package alone leaves out %d of the %d files go reads, and no rule's or none "+
			"outside go_language: the listing isn't of what the child is built from", len(missed), len(read))
	}
}
