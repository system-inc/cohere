// Package tree_tests names load's tests that read cohere's whole tree and the variable that opens them (#unexpl1), in
// one place both readers of the list import: load's own tests, whose guard holds every test that reaches cohere's
// root to Names (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders), and command/steward, whose whole tree
// reader for load runs Names alone with Gate at 1 and keeps the rest of load's tests in Tests with Gate unset.
package tree_tests

// Gate is the variable load's tree tests skip without: each reaches cohere's tree through coheresRoot, which skips
// its test unless Gate is 1, so load's Tests run, under go's own key, reads none of the tree.
const Gate = "COHERE_TREE_TESTS"

// Names are the top-level tests of load that reach cohere's tree, each by its exact name, sorted: every test whose
// call graph reaches coheresRoot, and none other.
var Names = []string{
	"TestATakenReadIsGoBuildsOwn",
	"TestCoheresOwnBuildsBuildContextKeysArePredicted",
	"TestCoheresOwnBuildsShareTheHostsBuildList",
	"TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds",
	"TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders",
	"TestInProcessListingIsGoListsAnswerOnCohere",
	"TestInProcessListingIsGoListsAnswerOnCoheresOtherBuilds",
}
