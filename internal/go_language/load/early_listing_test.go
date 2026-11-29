package load

import (
	"path/filepath"
	"reflect"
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
	goEnvironment, environmentError := ReadGoEnvironment(root, nil, nil, children)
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
		loaded, loadError := PackagesCached(root, []string{"./..."}, nil, nil,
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
	first, firstError := list(goEnvironment, patterns, nil, nil, nil, nil)
	if firstError != nil {
		test.Fatal(firstError)
	}
	second, secondError := list(goEnvironment, patterns, nil, nil, nil, nil)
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
	other, otherError := ReadGoEnvironment(root, nil, nil, nil)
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
		listed, listError := list(each.goEnvironment, each.patterns, nil, nil, nil, nil)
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

// A go list that failed in the early batch fails every load that takes it with the error the load's own go list
// returns (#6tj6hxk): a go.mod that requires a module the vendor directory does not hold, which vendor mode refuses.
func TestAFailedEarlyListingFailsTheLoadAsItsOwnWould(test *testing.T) {
	test.Parallel()
	root := vendoredWorkspace(test)
	writeListingFiles(test, root, map[string]string{
		"go.mod": "module example.com/vendored\n\ngo 1.24\n\nrequire (\n\texample.com/dependency v1.0.0\n" +
			"\texample.com/missing v1.0.0\n)\n",
	})
	patterns := []string{"./..."}
	goEnvironment := listedEarlyIn(test, root, nil, patterns)
	_, ownError := listWithGoList(goEnvironment.guard, goEnvironment.workspace, goEnvironment.fullEnvironment,
		patterns, nil)
	if ownError == nil {
		test.Fatal("go list listed a vendored module whose go.mod requires a module vendor/modules.txt lacks")
	}
	for _, take := range []string{"the first take", "the second take"} {
		_, takenError := list(goEnvironment, patterns, nil, nil, nil, nil)
		if takenError == nil || takenError.Error() != ownError.Error() {
			test.Errorf("%s failed with %v, want go list's own %v", take, takenError, ownError)
		}
	}
}
