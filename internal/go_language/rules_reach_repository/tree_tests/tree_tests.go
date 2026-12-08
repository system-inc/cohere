// Package tree_tests names rules_reach_repository's tests that read cohere's tree and the variable that opens them
// (#y9x94tc), in one place both readers of the list import: rules_reach_repository's own tests, whose guard holds
// every test that reaches cohere's root to Names (TestEveryRulesReachTestThatReachesCoheresTreeIsNamed), and
// command/steward, whose whole tree reader for rules_reach_repository runs Names alone with Gate at 1 and keeps the
// rest of its tests in Tests with Gate unset.
package tree_tests

// Gate is the variable rules_reach_repository's tree tests skip without: each reaches cohere's tree through
// coheresRoot, which skips its test unless Gate is 1, so the package's Tests run, under go's own key, reads none of
// the tree.
const Gate = "COHERE_RULES_REACH_TREE_TESTS"

// Names are the top-level tests of rules_reach_repository that reach cohere's tree, each by its exact name, sorted:
// every test whose calls reach coheresRoot, and none other.
var Names = []string{
	"TestOnlyTheKnownPackagesWritePackageStateFromAFunction",
	"TestOnlyTheKnownRulesAskTheRunsFactResolver",
}
