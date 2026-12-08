package check

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/tree_tests"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

// coheresRoot is cohere's own root, the one way check's gated tests reach cohere's tree, which the guard holds to
// tree_tests.Names (TestEveryCheckTestThatReachesCoheresTreeIsNamed). Unless tree_tests.Gate is 1 it skips the test
// (#y9x94tc): a load rooted there reads the root's listing, so go's test cache would rerun all of check, minutes of
// it, on a new file at the root. Check's package runs in Tests with the gate unset, under go's own key, which then
// holds none of the tree, and steward runs the tests that reach here apart with the gate at 1, keyed by what they
// judge.
func coheresRoot(test *testing.T) string {
	test.Helper()
	tree_gate.SkipUnlessOpen(test, tree_tests.Gate)
	root, absoluteError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	return root
}

// Every test of check whose calls reach coheresRoot is in tree_tests.Names, and every name there is such a test
// (#y9x94tc): steward runs the names alone with their gate open, so a test reaching the root unnamed would skip in
// Tests and never run keyed, and a name no such test has would run nothing.
func TestEveryCheckTestThatReachesCoheresTreeIsNamed(test *testing.T) {
	test.Parallel()
	found, readError := tree_gate.NamesUnheld(".", "coheresRoot", tree_tests.Names)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, finding := range found {
		test.Error(finding)
	}
}
