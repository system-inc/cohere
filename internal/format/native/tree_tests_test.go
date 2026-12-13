package native

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/format/native/tree_tests"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
	"github.com/system-inc/cohere/internal/testing/typescript_fixtures"
)

// coheresRoot is cohere's own root, the one way native's gated tests reach cohere's tree, which the guard holds to
// tree_tests.Names (TestEveryNativeTestThatReachesCoheresTreeIsNamed). Unless tree_tests.Gate is 1 it skips the test
// (#01vve6z): a walk of the TypeScript fixtures lists every directory holding one, and go's test cache keys a listing
// on each entry's size and time, so a Markdown file beside a fixture, or a new folder at the root, would rerun all of
// native. Native's package runs in Tests with the gate unset, under go's own key, which then holds none of the tree,
// and steward runs the tests that reach here apart with the gate at 1, keyed by the TypeScript files they judge.
func coheresRoot(test *testing.T) string {
	test.Helper()
	tree_gate.SkipUnlessOpen(test, tree_tests.Gate)
	root, absoluteError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	return root
}

// typeScriptCorpus is every file below root whose extension is exactly one tree_tests.Extensions lists, the walk the
// tree tests read cohere's fixtures by and the one TestItsWalkPassesByUnjudgedNames holds to the names steward keys
// it by. typescript_fixtures.Under folds an extension's case, and steward judges a file's content by its extension
// as written (whole_tree_readers.Reader.JudgedBy), so a file such as Upper.TS is passed by here, never read: a read
// the key doesn't judge would be one its replay could miss.
func typeScriptCorpus(root string) []string {
	return slices.DeleteFunc(typescript_fixtures.Under(root, tree_tests.Extensions...), func(path string) bool {
		return !slices.Contains(tree_tests.Extensions, filepath.Ext(path))
	})
}

// Every test of native whose calls reach coheresRoot is in tree_tests.Names, and every name there is such a test
// (#01vve6z): steward runs the names alone with their gate open, so a test reaching the root unnamed would skip in
// Tests and never run keyed, and a name no such test has would run nothing.
func TestEveryNativeTestThatReachesCoheresTreeIsNamed(test *testing.T) {
	test.Parallel()
	found, readError := tree_gate.NamesUnheld(".", "coheresRoot", tree_tests.Names)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, finding := range found {
		test.Error(finding)
	}
}
