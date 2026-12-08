package value_gate

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/format/estree/value_gate/tree_tests"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

// formatDirectory is internal/format, two directories above this package's own, every package of which the gate
// reads: the one way value_gate's tests reach cohere's tree, which the guard holds to tree_tests.Names
// (TestEveryValueGateTestThatReachesCoheresTreeIsNamed). Unless tree_tests.Gate is 1 it skips the test (#y9x94tc): a
// load of ./... there walks every directory of cohere's module to name what it could reach, so go's test cache would
// rerun the package on any new file in the tree. The package runs in Tests with the gate unset, under go's own key,
// which then holds none of the tree, and steward runs the tests that reach here apart with the gate at 1, keyed by
// what they judge.
func formatDirectory(test *testing.T) string {
	test.Helper()
	tree_gate.SkipUnlessOpen(test, tree_tests.Gate)
	return filepath.Join("..", "..")
}

// Every test of value_gate whose calls reach formatDirectory is in tree_tests.Names, and every name there is such a
// test (#y9x94tc): steward runs the names alone with their gate open, so a test reaching the tree unnamed would skip in
// Tests and never run keyed, and a name no such test has would run nothing.
func TestEveryValueGateTestThatReachesCoheresTreeIsNamed(test *testing.T) {
	test.Parallel()
	found, readError := tree_gate.NamesUnheld(".", "formatDirectory", tree_tests.Names)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, finding := range found {
		test.Error(finding)
	}
}
