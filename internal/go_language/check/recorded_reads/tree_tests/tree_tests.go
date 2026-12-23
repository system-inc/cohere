// Package tree_tests names recorded_reads' tests that read cohere's tree and the variable that opens them (#qca0fjc),
// in one place both readers of the list import: recorded_reads' own tests, whose guard holds every test that reaches
// cohere's root to Names (TestEveryRecordedReadsTestThatReachesCoheresTreeIsNamed), and command/steward, whose whole
// tree reader for recorded_reads runs Names alone with Gate at 1 and keeps the rest of its tests in Tests with Gate
// unset.
package tree_tests

// Gate is the variable recorded_reads' tree tests skip without: each reaches cohere's tree through coheresRoot, which
// skips its test unless Gate is 1, so the package's Tests run, under go's own key, reads none of the tree.
const Gate = "COHERE_RECORDED_READS_TREE_TESTS"

// Names are the top-level tests of recorded_reads that reach cohere's tree, each by its exact name, sorted: every test
// whose calls reach coheresRoot, and none other.
var Names = []string{
	"TestEveryRuleIsHeardMakingAFinding",
	"TestItsGoReadsNoPackageItsKeyLeavesOut",
}

// EnginePatterns are the packages of the engine's own that Names' child runs every rule over beside the rules'
// fixtures, whose code reads more of other packages at once than a fixture does. This package is among them, and the
// child is its test binary, so they are also every package the child is built from or loads outside the fixtures but
// for what they import, and steward keys the reader by them (whole_tree_readers.Reader.GoChildPackages).
var EnginePatterns = []string{"./internal/go_language/check/...", "./internal/go_language/build_reads/...",
	"./internal/go_language/load/..."}
