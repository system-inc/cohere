// Package tree_tests names value_gate's tests that read cohere's tree and the variable that opens them (#y9x94tc), in
// one place both readers of the list import: value_gate's own tests, whose guard holds every test that reaches
// internal/format to Names (TestEveryValueGateTestThatReachesCoheresTreeIsNamed), and command/steward, whose whole tree
// reader for value_gate runs Names alone with Gate at 1 and keeps the rest of value_gate's tests in Tests with Gate
// unset.
package tree_tests

// Gate is the variable value_gate's tree tests skip without: each reaches cohere's tree through formatDirectory, which
// skips its test unless Gate is 1, so value_gate's Tests run, under go's own key, reads none of the tree.
const Gate = "COHERE_VALUE_GATE_TREE_TESTS"

// Names are the top-level tests of value_gate that reach cohere's tree, each by its exact name, sorted: every test
// whose calls reach formatDirectory, and none other.
var Names = []string{
	"TestNoValueIsConvertedToAnEmptyInterface",
}
