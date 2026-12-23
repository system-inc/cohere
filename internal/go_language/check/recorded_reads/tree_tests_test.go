package recorded_reads

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/recorded_reads/tree_tests"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

// coheresRoot is cohere's own root, four directories above this package's own, the one way the package's tests reach
// cohere's tree, and the guard holds every test that reaches it to tree_tests.Names. Unless tree_tests.Gate is 1 it
// skips the test: the rules' fixtures are read all over the rules' directories and the module's root is stated on the
// way, so go's test cache would rerun this package on a change to neither, and steward runs these tests apart, keyed by
// what they judge.
func coheresRoot(test *testing.T) string {
	test.Helper()
	tree_gate.SkipUnlessOpen(test, tree_tests.Gate)
	root, rootError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if rootError != nil {
		test.Fatal(rootError)
	}
	return root
}

// Every test of the package whose calls reach coheresRoot is in tree_tests.Names, and every name there is such a test:
// steward runs the names alone with their gate open, so a test reaching the root unnamed would skip in Tests and
// never run keyed, and a name no such test has would run nothing.
func TestEveryRecordedReadsTestThatReachesCoheresTreeIsNamed(test *testing.T) {
	test.Parallel()
	found, readError := tree_gate.NamesUnheld(".", "coheresRoot", tree_tests.Names)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, finding := range found {
		test.Error(finding)
	}
}
