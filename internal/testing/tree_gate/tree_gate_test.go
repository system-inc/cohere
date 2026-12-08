package tree_gate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The gate opens only at 1: unset, or at any other value, it skips its test, so the package's Tests run reads no
// file of cohere's tree, and at 1 it lets the test go on to the tree, as steward's keyed run sets it.
func TestTheGateSkipsUnlessItIsOne(test *testing.T) {
	test.Parallel()
	for value, skips := range map[string]bool{"": true, "0": true, "true": true, "1": false} {
		recorder := &skipRecorder{TB: test}
		skipUnless(recorder, "COHERE_PLANTED_TREE_TESTS", value)
		if recorder.skipped != skips {
			test.Errorf("the gate at %q skipped its test: %t, want %t", value, recorder.skipped, skips)
		}
	}
}

// plantedTests are a package's test files whose root helper is reached by a test directly, through a chain of
// helpers, through a package variable's initializer, through a method, and from the external test package, and is
// reached by no other test: not one that reads only its own fixture, not TestMain, and not a function whose name
// starts with Test that go test runs as no test.
var plantedTests = map[string]string{
	"root_test.go": `package planted

import (
	"path/filepath"
	"sync"
	"testing"
)

func coheresRoot(test *testing.T) string { return filepath.Join("..", "..") }

func TestDirect(test *testing.T) { coheresRoot(test) }

func loadTree(test *testing.T) string { return coheresRoot(test) }

func parsedTree(test *testing.T) string { return loadTree(test) }

func TestChained(test *testing.T) { parsedTree(test) }

var treeOnce = sync.OnceValue(func() string { return coheresRoot(nil) })

func TestThroughAVariable(test *testing.T) { treeOnce() }

type fixture struct{}

func (fixture) tree(test *testing.T) string { return coheresRoot(test) }

func TestThroughAMethod(test *testing.T) { fixture{}.tree(test) }

func TestMain(suite *testing.M) { coheresRoot(nil) }
`,
	"external_test.go": `package planted_test

import (
	"testing"

	"example.com/planted"
)

func TestFromOutside(test *testing.T) { planted.ExportedRoot(test) }
`,
	"export_test.go": `package planted

var ExportedRoot = coheresRoot
`,
	"other_test.go": `package planted

import "testing"

func Testlowercase(test *testing.T) { coheresRoot(test) }

func TestReadsNothing(test *testing.T) { _ = fixtureOf("testdata") }

func fixtureOf(name string) string { return name }
`,
}

// plantedReaching are the tests of plantedTests that reach its root helper, sorted.
var plantedReaching = []string{"TestChained", "TestDirect", "TestFromOutside", "TestThroughAMethod",
	"TestThroughAVariable"}

// plantedDirectory is plantedTests written into a directory of the test's own.
func plantedDirectory(test *testing.T) string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range plantedTests {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return directory
}

// Every test whose calls reach the root helper is read as reaching it, whichever way it gets there, and none other.
func TestEveryTestReachingTheRootHelperIsFoundAndNoOther(test *testing.T) {
	test.Parallel()
	reaching, readError := TestsReaching(plantedDirectory(test), "coheresRoot")
	if readError != nil {
		test.Fatal(readError)
	}
	if !slices.Equal(reaching, plantedReaching) {
		test.Errorf("the tests reaching the root helper read as %q, want %q", reaching, plantedReaching)
	}
}

// The names are held both ways: a reaching test they leave out, and a name no reaching test has, are each said; names
// that agree say nothing. A directory whose test files declare no root helper is an error, so a guard over the wrong
// directory fails rather than passing over nothing.
func TestTheNamesAreHeldToTheReachingTestsBothWays(test *testing.T) {
	test.Parallel()
	directory := plantedDirectory(test)
	if found, readError := NamesUnheld(directory, "coheresRoot", plantedReaching); readError != nil ||
		len(found) != 0 {
		test.Errorf("names that agree were refused: %q (%v)", found, readError)
	}
	stale := append(slices.Clone(plantedReaching[1:]), "TestReadsNothing")
	found, readError := NamesUnheld(directory, "coheresRoot", stale)
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"TestChained reaches coheresRoot, which the names leave out, so it would skip in Tests and never run keyed",
		"the names hold TestReadsNothing, which no test reaching coheresRoot has, so steward would run a test " +
			"that reads no tree, or none",
	}
	if !slices.Equal(found, want) {
		test.Errorf("names off both ways said %q, want %q", found, want)
	}
	_, readError = NamesUnheld(directory, "anotherRoot", plantedReaching)
	if readError == nil || !strings.Contains(readError.Error(), "declares anotherRoot") {
		test.Errorf("a root helper no test file declares said %v, want an error naming it", readError)
	}
}
