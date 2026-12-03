package go_types

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/modules/go_listing"
)

// keyFixture writes one checkout at root: a module of its own with one package, which the listing names
// beside a standard package and one from the module cache, and returns that listing as go list would print
// it from there.
func keyFixture(test *testing.T, root string, source string) *listing {
	test.Helper()
	shim := filepath.Join(root, "libraries", "typescript_shim", "ast")
	if createDirectoryError := os.MkdirAll(shim, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(
		filepath.Join(shim, "go.mod"),
		[]byte("module example.com/shim/ast\n\ngo 1.27\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(filepath.Join(shim, "ast.go"), []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	packages := []*go_listing.Package{
		{ImportPath: "strings", Name: "strings", Standard: true, GoFiles: []string{"builder.go", "strings.go"}},
		{ImportPath: "golang.org/x/sync/errgroup", Name: "errgroup", GoFiles: []string{"errgroup.go"},
			Module: &go_listing.Module{
				Path:      "golang.org/x/sync",
				Version:   "v0.17.0",
				Directory: filepath.Join(test.TempDir(), "mod", "golang.org", "x", "sync@v0.17.0"),
			}},
		{ImportPath: "example.com/shim/ast", Name: "ast", Directory: shim, GoFiles: []string{"ast.go"},
			Module: &go_listing.Module{
				Path:      "example.com/shim/ast",
				Directory: shim,
				GoMod:     filepath.Join(shim, "go.mod"),
			}},
	}
	result := &listing{packages: packages, byPath: map[string]*go_listing.Package{}}
	for _, listedPackage := range packages {
		result.byPath[listedPackage.ImportPath] = listedPackage
	}
	return result
}

var keyEnvironment = map[string]string{"GOVERSION": "go1.27.0", "GOOS": "linux", "GOARCH": "amd64", "GOEXPERIMENT": ""}

var everyPackage = map[string]bool{"strings": true, "golang.org/x/sync/errgroup": true, "example.com/shim/ast": true}

// The same tree keys the same from any checkout path, and a module from the module cache keys by its
// version, never by where that cache sits: a key is a fact of the tree, and never of the machine it is on.
func TestAProductKeysTheSameFromAnotherCheckoutPath(test *testing.T) {
	test.Parallel()

	product := Product{Name: "fixture", Patterns: []string{"./..."}}
	first, second := test.TempDir(), test.TempDir()
	firstKey, firstDescription, productKeyError := productKey(
		product,
		first,
		keyEnvironment,
		keyFixture(test, first, "package ast\n"),
		everyPackage,
	)
	if productKeyError != nil {
		test.Fatal(productKeyError)
	}
	secondKey, secondDescription, productKeyError := productKey(
		product,
		second,
		keyEnvironment,
		keyFixture(test, second, "package ast\n"),
		everyPackage,
	)
	if productKeyError != nil {
		test.Fatal(productKeyError)
	}
	if firstKey != secondKey || firstDescription != secondDescription {
		test.Fatalf(
			"one tree at two paths keyed %s and %s:\n%s\n%s",
			firstKey,
			secondKey,
			firstDescription,
			secondDescription,
		)
	}
	if strings.Contains(firstDescription, first) {
		test.Fatalf("the description names the checkout path %s:\n%s", first, firstDescription)
	}
}

// A product's key moves with what changes its export data: a repository file's contents, the Go release,
// the target. The description names the package whose facts moved, so a mismatch is found by reading it.
func TestAProductKeyMovesWithWhatChangesItsExportData(test *testing.T) {
	test.Parallel()

	product := Product{Name: "fixture", Patterns: []string{"./..."}}
	root := test.TempDir()
	baseKey, baseDescription, productKeyError := productKey(
		product,
		root,
		keyEnvironment,
		keyFixture(test, root, "package ast\n"),
		everyPackage,
	)
	if productKeyError != nil {
		test.Fatal(productKeyError)
	}

	edited := test.TempDir()
	editedKey, editedDescription, productKeyError := productKey(
		product,
		edited,
		keyEnvironment,
		keyFixture(test, edited, "package ast\n\nvar Planted int\n"),
		everyPackage,
	)
	if productKeyError != nil {
		test.Fatal(productKeyError)
	}
	if editedKey == baseKey {
		test.Error("an edited repository file kept the product's key")
	}
	if baseLine, editedLine := packageLine(
		baseDescription,
		"example.com/shim/ast",
	), packageLine(editedDescription, "example.com/shim/ast"); baseLine == editedLine {
		test.Errorf("the description's line for the edited package did not move: %q", baseLine)
	}
	if packageLine(baseDescription, "strings") != packageLine(editedDescription, "strings") {
		test.Error("the description's line for a package nothing changed moved")
	}

	for name, value := range map[string]string{
		"GOVERSION":    "go1.27.1",
		"GOOS":         "darwin",
		"GOARCH":       "arm64",
		"GOEXPERIMENT": "nosynchashtriemap",
	} {
		environment := map[string]string{}
		for key, original := range keyEnvironment {
			environment[key] = original
		}
		environment[name] = value
		key, _, productKeyError := productKey(
			product,
			root,
			environment,
			keyFixture(test, root, "package ast\n"),
			everyPackage,
		)
		if productKeyError != nil {
			test.Fatal(productKeyError)
		}
		if key == baseKey {
			test.Errorf("%s=%s kept the product's key", name, value)
		}
	}
}

func packageLine(description string, path string) string {
	for _, line := range strings.Split(description, "\n") {
		if strings.HasPrefix(line, "package "+path+" ") {
			return line
		}
	}
	return ""
}

// A package from a directory outside the repository has no path every machine shares, so it is refused a
// key rather than keyed by where it sits here.
func TestAPackageOutsideTheRepositoryIsRefusedAKey(test *testing.T) {
	test.Parallel()

	root, elsewhere := test.TempDir(), test.TempDir()
	listed := keyFixture(test, elsewhere, "package ast\n")
	_, _, productKeyError := productKey(Product{Name: "fixture"}, root, keyEnvironment, listed, everyPackage)
	if productKeyError == nil || !strings.Contains(productKeyError.Error(), "outside the repository") {
		test.Fatalf("a package outside the repository was keyed: %v", productKeyError)
	}
}

// Export data stands only for a package that imports nothing of the source module: one that does is read
// from source, against the source module as this load reads it.
func TestExportDataStandsOnlyForWhatImportsNothingOfTheSource(test *testing.T) {
	test.Parallel()

	source := &go_listing.Module{Path: "example.com/cohere"}
	outside := &go_listing.Module{Path: "example.com/outside"}
	packages := []*go_listing.Package{
		{ImportPath: "fmt", Standard: true},
		{ImportPath: "example.com/outside/leaf", Module: outside, Deps: []string{"fmt"}},
		{ImportPath: "example.com/cohere/rule", Module: source, Deps: []string{"example.com/outside/leaf", "fmt"}},
		{ImportPath: "example.com/outside/adapter", Module: outside, Deps: []string{"example.com/cohere/rule", "fmt"}},
		{
			ImportPath: "example.com/cohere/rules",
			Module:     source,
			Deps:       []string{"example.com/outside/adapter", "example.com/cohere/rule"},
		},
	}
	listed := &listing{packages: packages}
	exported := exportSet(listed, "example.com/cohere")
	want := map[string]bool{"fmt": true, "example.com/outside/leaf": true}
	if len(exported) != len(want) {
		test.Fatalf("export data stands for %v, want %v", exported, want)
	}
	for path := range want {
		if !exported[path] {
			test.Errorf("export data does not stand for %s, which imports nothing of the source module", path)
		}
	}
}

// A runner of prebuilt tests refuses a go command whose `GOFLAGS` carries `-overlay`, and the loader reads an
// overlay itself, so its go commands never see one; every other flag reaches them as set.
func TestTheGoCommandsSeeNoOverlay(test *testing.T) {
	test.Parallel()

	environment := goEnvironment([]string{"GOFLAGS=-p=4 -overlay=/tmp/x.json -tags=planted --overlay=/tmp/y.json"})
	last := ""
	for _, variable := range environment {
		if strings.HasPrefix(variable, "GOFLAGS=") {
			last = variable
		}
	}
	if last != "GOFLAGS=-p=4 -tags=planted" {
		test.Fatalf("the go commands' GOFLAGS is %q, want -p=4 -tags=planted", last)
	}
}

// A product is built in a directory of the process's own under os.TempDir, never in the user cache directory
// nor in adamic's build cache, whatever `ADAMIC_BUILD_CACHE_DIR` names: a test reads nothing the machine or
// another process left behind (#aceh84x). The home and caches here are the test's own, so a directory made in
// the wrong place is made in this test's temporary directory too.
//
// Not parallel: it sets `TMPDIR`, `HOME`, `XDG_CACHE_HOME` and `ADAMIC_BUILD_CACHE_DIR` for the whole process,
// which test.Setenv refuses beside a parallel test.
func TestTheProductsDirectoryIsTheProcesssOwnTemporaryDirectory(test *testing.T) {
	temporary, home, adamicBuildCache := test.TempDir(), test.TempDir(), test.TempDir()
	test.Setenv("TMPDIR", temporary)
	test.Setenv("HOME", home)
	test.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	test.Setenv("ADAMIC_BUILD_CACHE_DIR", adamicBuildCache)
	userCache, userCacheDirectoryError := os.UserCacheDir()
	if userCacheDirectoryError != nil {
		test.Fatal(userCacheDirectoryError)
	}

	directory, makeProductsDirectoryError := makeProductsDirectory()
	if makeProductsDirectoryError != nil {
		test.Fatal(makeProductsDirectoryError)
	}
	if !within(directory, os.TempDir()) {
		test.Errorf("the products directory %s is not inside the temporary directory %s", directory, os.TempDir())
	}
	if within(directory, userCache) {
		test.Errorf("the products directory %s is inside the user cache directory %s", directory, userCache)
	}
	if within(directory, adamicBuildCache) {
		test.Errorf("the products directory %s is inside ADAMIC_BUILD_CACHE_DIR's %s", directory, adamicBuildCache)
	}
	entries, readDirectoryError := os.ReadDir(adamicBuildCache)
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	if len(entries) > 0 {
		test.Errorf("ADAMIC_BUILD_CACHE_DIR's %s was written: %s", adamicBuildCache, entries[0].Name())
	}
}

// within reports whether path is parent or inside it.
func within(path string, parent string) bool {
	relative, relativePathError := filepath.Rel(parent, path)
	return relativePathError == nil &&
		relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(relative)
}

// RemoveProducts removes the directory the process builds its products in, and what it holds, and a process
// that has none removes nothing.
//
// Not parallel: it removes the process's products directory, which a parallel test's product would be in.
func TestRemoveProductsRemovesTheProcesssDirectory(test *testing.T) {
	directory, productsDirectoryError := productsDirectory()
	if productsDirectoryError != nil {
		test.Fatal(productsDirectoryError)
	}
	if writeError := os.WriteFile(filepath.Join(directory, "0000.a"), []byte("planted"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if removeProductsError := RemoveProducts(); removeProductsError != nil {
		test.Fatal(removeProductsError)
	}
	if _, statError := os.Stat(directory); !errors.Is(statError, fs.ErrNotExist) {
		test.Fatalf("the products directory %s is still there after RemoveProducts: %v", directory, statError)
	}
	if removeProductsError := RemoveProducts(); removeProductsError != nil {
		test.Fatalf("RemoveProducts in a process with no products directory: %v", removeProductsError)
	}
}
