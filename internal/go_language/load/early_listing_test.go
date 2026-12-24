package load

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// vendoredListingFiles are a module that vendors its one dependency, so `go list -m -json all` refuses under vendor
// mode, the lister's state fails, and every load lists by go list (#6tj6hxk). Its test imports a vendored package
// nothing else does, so each listing lists that one by name in a second go list.
var vendoredListingFiles = map[string]string{
	"go.mod": "module example.com/vendored\n\ngo 1.24\n\nrequire example.com/dependency v1.0.0\n",
	"vendor/modules.txt": "# example.com/dependency v1.0.0\n## explicit; go 1.24\nexample.com/dependency/greeting\n" +
		"example.com/dependency/helper\n",
	"vendor/example.com/dependency/greeting/greeting.go": "package greeting\n\n// Greeting is a word.\n" +
		"func Greeting() string { return \"path: \" }\n",
	"vendor/example.com/dependency/helper/helper.go": "package helper\n\n// Helper is a word.\n" +
		"func Helper() string { return \"path: \" }\n",
	"vendored.go": "package vendored\n\nimport \"example.com/dependency/greeting\"\n\n// Joined is a word.\n" +
		"func Joined() string { return greeting.Greeting() }\n",
	"inner/inner.go": "package inner\n\n// Inner is one.\nconst Inner = 1\n",
	"vendored_test.go": "package vendored\n\nimport (\n\t\"testing\"\n\n\t\"example.com/dependency/helper\"\n)\n\n" +
		"func TestJoined(test *testing.T) {\n\tif Joined() != helper.Helper() {\n\t\ttest.Error(\"no\")\n\t}\n}\n",
}

// vendorMode is the environment every load of a vendored fixture runs under: `GOFLAGS` naming vendor mode, so a -mod
// the runner's own `GOFLAGS` holds never reaches the fixture. The sealed boxes' environment exports -mod=readonly,
// which turns vendor mode off, so go list reads no vendor directory, never refuses an inconsistent one, and lists the
// vendored imports as missing modules.
var vendorMode = []string{"GOFLAGS=-mod=vendor"}

// vendoredWorkspace writes vendoredListingFiles into a directory of its own and returns it.
func vendoredWorkspace(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeListingFiles(test, root, vendoredListingFiles)
	return root
}

// listedEarlyIn is the answer for root under children, its go list run early over patterns (ListEarly), with no store.
func listedEarlyIn(test *testing.T, root string, children *Children, patterns []string) *GoEnvironment {
	test.Helper()
	goEnvironment, environmentError := ReadGoEnvironment(root, vendorMode, nil, children)
	if environmentError != nil {
		test.Fatal(environmentError)
	}
	goEnvironment.ListEarly(patterns, nil)
	return goEnvironment
}

// sameListing reports whether two listings hold the same packages, roots and test-only packages, by value.
func sameListing(first *listing, second *listing) bool {
	return reflect.DeepEqual(first.packages, second.packages) && reflect.DeepEqual(first.roots, second.roots) &&
		reflect.DeepEqual(first.testOnly, second.testOnly)
}

// Every load under the answer of the patterns the early batch listed takes what it printed, a reload's too, so no load
// of a vendored workspace starts a go command once the run's first load has begun (#6tj6hxk). The loads keep no
// fingerprints, so the second is not answered from the first's remembered listing (Fingerprints.remembered) and lists
// as a reload whose listing could not be remembered does.
func TestEveryLoadUnderTheAnswerTakesTheEarlyListing(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	children := &Children{}
	goEnvironment := listedEarlyIn(test, root, children, []string{"./..."})
	children.LoadBegins()
	for _, load := range []string{"the first load", "the reload"} {
		loaded, loadError := PackagesCached(root, []string{"./..."}, vendorMode, nil,
			Caching{GoEnvironment: goEnvironment, Children: children})
		if loadError != nil {
			test.Fatalf("%s: %v", load, loadError)
		}
		if loaded.ListedInProcess || !strings.Contains(loaded.GoListReason, "go list -m -json all") {
			test.Fatalf("%s listed in process (%t) or doubted otherwise: %q", load, loaded.ListedInProcess,
				loaded.GoListReason)
		}
	}
	if late := children.Late(); len(late) != 0 {
		test.Errorf("the loads started %d go commands after the first began, want 0: %q", len(late), late)
	}
}

// Two loads that take the early listing each decode one of their own from go list's printed bytes, so no two share a
// package (#6tj6hxk), and each is the one go list itself lists of the same patterns, by value.
func TestTwoTakesShareNoDecodedPackage(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	patterns := []string{"./..."}
	goEnvironment := listedEarlyIn(test, root, nil, patterns)
	fresh, freshError := listWithGoList(goEnvironment.guard, goEnvironment.workspace, goEnvironment.fullEnvironment,
		patterns, nil)
	if freshError != nil {
		test.Fatal(freshError)
	}
	first, firstError := list(goEnvironment, patterns, nil, nil, nil, nil, nil)
	if firstError != nil {
		test.Fatal(firstError)
	}
	second, secondError := list(goEnvironment, patterns, nil, nil, nil, nil, nil)
	if secondError != nil {
		test.Fatal(secondError)
	}
	if len(first.testOnly) == 0 {
		test.Fatal("the listing lists nothing only the tests import, so its second go list went untried")
	}
	for name, taken := range map[string]*listing{"the first take": first, "the second take": second} {
		if !sameListing(taken, fresh) {
			test.Errorf("%s is not go list's own listing of the same patterns", name)
		}
	}
	held := map[*listedPackage]bool{}
	for _, listedPackage := range first.packages {
		held[listedPackage] = true
	}
	for _, listedPackage := range second.packages {
		if held[listedPackage] {
			test.Errorf("both takes hold %s's one decoded package", listedPackage.ImportPath)
		}
	}
}

// The early listing is taken only by a load under the same answer of the same patterns (#6tj6hxk): a load of other
// patterns, or one under another answer of the same workspace and environment, runs go list as it always has, and
// lists what go list lists.
func TestOnlyTheSameAnswerAndPatternsTakeTheEarlyListing(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	workspace, absoluteError := filepath.Abs(root)
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	listings, stop := WatchPackageListings(workspace)
	defer stop()
	goEnvironment := listedEarlyIn(test, root, nil, []string{"./..."})
	other, otherError := ReadGoEnvironment(root, vendorMode, nil, nil)
	if otherError != nil {
		test.Fatal(otherError)
	}
	cases := []struct {
		name          string
		goEnvironment *GoEnvironment
		patterns      []string
		listings      int64
	}{
		{"the same answer and patterns", goEnvironment, []string{"./..."}, 0},
		{"other patterns", goEnvironment, []string{"./inner"}, 1},
		{"another answer", other, []string{"./..."}, 2},
	}
	for _, each := range cases {
		listings.Store(0)
		listed, listError := list(each.goEnvironment, each.patterns, nil, nil, nil, nil, nil)
		if listError != nil {
			test.Fatalf("%s: %v", each.name, listError)
		}
		if ran := listings.Load(); ran != each.listings {
			test.Errorf("%s ran go list %d times, want %d", each.name, ran, each.listings)
		}
		fresh, freshError := listWithGoList(each.goEnvironment.guard, each.goEnvironment.workspace,
			each.goEnvironment.fullEnvironment, each.patterns, nil)
		if freshError != nil {
			test.Fatal(freshError)
		}
		if !sameListing(listed, fresh) {
			test.Errorf("%s listed otherwise than go list does", each.name)
		}
	}
}

// A go list that failed in the early batch listed nothing to fingerprint, so no load takes it (#6tj6hxk): each runs go
// list of its own, as main's loads do, and fails with its words, here a go.mod that requires a module the vendor
// directory does not hold, which vendor mode refuses.
func TestAFailedEarlyListingIsNeverTaken(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	writeListingFiles(test, root, map[string]string{
		"go.mod": "module example.com/vendored\n\ngo 1.24\n\nrequire (\n\texample.com/dependency v1.0.0\n" +
			"\texample.com/missing v1.0.0\n)\n",
	})
	workspace, absoluteError := filepath.Abs(root)
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	patterns := []string{"./..."}
	goEnvironment := listedEarlyIn(test, root, nil, patterns)
	_, ownError := listWithGoList(goEnvironment.guard, goEnvironment.workspace, goEnvironment.fullEnvironment,
		patterns, nil)
	if ownError == nil {
		test.Fatal("go list listed a vendored module whose go.mod requires a module vendor/modules.txt lacks")
	}
	listings, stop := WatchPackageListings(workspace)
	defer stop()
	for _, take := range []string{"the first load", "the second load"} {
		listings.Store(0)
		_, takenError := list(goEnvironment, patterns, nil, nil, nil, nil, nil)
		if takenError == nil || takenError.Error() != ownError.Error() {
			test.Errorf("%s failed with %v, want go list's own %v", take, takenError, ownError)
		}
		if ran := listings.Load(); ran != 1 {
			test.Errorf("%s ran go list %d times, want its own one", take, ran)
		}
	}
}

// rootFiles are the Go files of each variant of the root package path a load holds, by name.
func rootFiles(loaded *Loaded, path string) []string {
	var names []string
	for _, loadedPackage := range loaded.Packages {
		if loadedPackage.PkgPath != path {
			continue
		}
		for _, file := range loadedPackage.GoFiles {
			names = append(names, filepath.Base(file))
		}
	}
	return names
}

// A Go file added to a listed directory between the early batch's go list and the load moves the fingerprint the batch
// read right after it, so the load runs its own go list, after the first load began, and lists the file (#6tj6hxk);
// the listing it keeps holds the file, so the next run, a new answer over the same store, reads it kept and holds the
// file too. A load that took the batch's bytes would hold no file the go list never saw, and keep that listing under
// a fingerprint that holds it, which every next run would read as unmoved and replay.
func TestAFileAddedAfterTheEarlyListingIsListedByTheLoad(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	store := newMemoryStore()
	children := &Children{}
	goEnvironment := listedEarlyIn(test, root, children, []string{"./..."})
	writeListingFiles(test, root, map[string]string{
		"added.go": "package vendored\n\n// Added is one.\nconst Added = 1\n",
	})
	children.LoadBegins()
	loaded, loadError := PackagesCached(root, []string{"./..."}, vendorMode, nil,
		Caching{GoEnvironment: goEnvironment, Children: children, Listings: store})
	if loadError != nil {
		test.Fatal(loadError)
	}
	if files := rootFiles(loaded, "example.com/vendored"); !slices.Contains(files, "added.go") {
		test.Errorf("the load holds %q of the root package, want added.go among them", files)
	}
	if late := children.Late(); len(late) == 0 {
		test.Error("the load started no go command after it began, so it took the batch's listing from before the add")
	}
	next, nextError := PackagesCached(root, []string{"./..."}, vendorMode, nil, Caching{Listings: store})
	if nextError != nil {
		test.Fatal(nextError)
	}
	if !next.ListingKept {
		test.Error("the next run listed again, so it never read the listing the load kept")
	}
	if files := rootFiles(next, "example.com/vendored"); !slices.Contains(files, "added.go") {
		test.Errorf("the next run holds %q of the root package, want added.go among them", files)
	}
}

// A file saved once go list has read it, while the run still holds the bytes it read before, leaves go list's answer
// unkept (#xx48xca): the answer is of the older bytes, and kept as the newer ones' it would be every later run's. The
// early listing makes the order certain, go list first, then the save, then the load.
func TestAFileSavedAfterGoListReadItKeepsNoListing(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	patterns := []string{"./..."}
	store := newMemoryStore()
	goEnvironment := listedEarlyIn(test, root, nil, patterns)
	saved := filepath.Join(root, "inner", "inner.go")
	held := func(file string) ([]byte, bool) {
		return []byte(vendoredListingFiles["inner/inner.go"]), file == saved
	}
	writeListingFiles(test, root, map[string]string{
		"inner/inner.go": "package inner\n\nimport \"strings\"\n\n// Inner is one.\n" +
			"var Inner = strings.Count(\"a\", \"a\")\n",
	})
	importsOfInner := func(goEnvironment *GoEnvironment, held Held) []string {
		listed, _, listError := cachedList(goEnvironment, patterns, store, held, nil, NewFingerprints(), nil, nil)
		if listError != nil {
			test.Fatal(listError)
		}
		return listed.byPath["example.com/vendored/inner"].Imports
	}
	if imports := importsOfInner(goEnvironment, held); len(imports) != 0 {
		test.Fatalf("the load listed inner importing %q, so it never took what go list read before the save", imports)
	}
	later, environmentError := ReadGoEnvironment(root, vendorMode, nil, nil)
	if environmentError != nil {
		test.Fatal(environmentError)
	}
	if imports := importsOfInner(later, nil); !slices.Equal(imports, []string{"strings"}) {
		test.Errorf("a later run lists inner importing %q, want the strings its saved file imports", imports)
	}
}

// Two builds that keep what go list answered them read the disk's fingerprints once between them (#xx48xca), each
// directory once, beside the run's fingerprints of the bytes it holds.
func TestBuildsThatAskGoListShareTheDisksFingerprints(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	store := newMemoryStore()
	fingerprints := NewFingerprints()
	for _, system := range []string{"linux", "windows"} {
		goEnvironment, environmentError := ReadGoEnvironment(root, append([]string{"GOOS=" + system}, vendorMode...),
			nil, nil)
		if environmentError != nil {
			test.Fatal(environmentError)
		}
		listed, _, listError := cachedList(goEnvironment, []string{"./..."}, store, nil, nil, fingerprints, nil, nil)
		if listError != nil {
			test.Fatal(listError)
		}
		if _, stored := store.KeptListing(listingKey(goEnvironment, []string{"./..."})); listed.inProcess || !stored {
			test.Fatalf("%s's build listed in process (%t) or kept no listing (%t)", system, listed.inProcess, !stored)
		}
	}
	directories, computed := fingerprints.onDisk().DirectoriesFingerprinted()
	if directories == 0 || computed != int64(directories) {
		test.Errorf("two builds fingerprinted the disk's %d directories %d times, want each once", directories,
			computed)
	}
}
