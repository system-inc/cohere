// Package tree_tests names check's tests that read cohere's tree and the variable that opens them (#y9x94tc), in one
// place both readers of the list import: check's own tests, whose guard holds every test that reaches cohere's root
// to Names (TestEveryCheckTestThatReachesCoheresTreeIsNamed), and command/steward, whose whole tree reader for check
// runs Names alone with Gate at 1 and keeps the rest of check's tests in Tests with Gate unset.
package tree_tests

// Gate is the variable check's tree tests skip without: each reaches cohere's tree through coheresRoot, which skips
// its test unless Gate is 1, so check's Tests run, under go's own key, reads none of the tree.
const Gate = "COHERE_CHECK_TREE_TESTS"

// Names are the top-level tests of check that reach cohere's tree, each by its exact name, sorted: every test whose
// calls reach coheresRoot, and none other.
var Names = []string{
	"TestTheTreeLoadsAShimCallerWithNoTypeError",
}
