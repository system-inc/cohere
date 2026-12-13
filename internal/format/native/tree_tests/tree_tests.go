// Package tree_tests names native's tests that read cohere's tree, the variable that opens them and the kinds of file
// they read (#01vve6z), in one place both readers of the list import: native's own tests, whose guard holds every test
// that reaches cohere's root to Names (TestEveryNativeTestThatReachesCoheresTreeIsNamed), and command/steward, whose
// whole tree reader for native runs Names alone with Gate at 1, keyed by the files of Extensions, and keeps the rest
// of native's tests in Tests with Gate unset.
package tree_tests

// Gate is the variable native's tree tests skip without: each reaches cohere's tree through coheresRoot, which skips
// its test unless Gate is 1, so native's Tests run, under go's own key, reads none of the tree.
const Gate = "COHERE_NATIVE_TREE_TESTS"

// Names are the top-level tests of native that reach cohere's tree, each by its exact name, sorted: every test whose
// calls reach coheresRoot, and none other.
var Names = []string{
	"TestFormattingFromTheGuardsTreePrintsWhatParsingAgainPrints",
}

// Extensions are the kinds of TypeScript file, each with its leading dot, that the tree tests' walk reads, the ones
// with a printer that takes a tree: the list the walk reads by and the one steward keys the reader by, so the two
// can't drift.
var Extensions = []string{".ts", ".tsx"}
