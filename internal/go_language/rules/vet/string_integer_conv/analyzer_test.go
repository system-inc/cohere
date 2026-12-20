package string_integer_conv

import (
	"testing"

	"golang.org/x/tools/go/analysis/passes/stringintconv"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/check/parity"
)

// x/tools' own fixtures for stringintconv, copied unchanged into testdata/src with their golden files, hold the port
// to every want the original expects, and to nothing more: a and typeparams for their wants, and fix with its
// suggested fixes too, every fix the port offers there, applied, turning each file into its golden one, as x/tools'
// test runs it.
func TestPortMatchesUpstreamWants(test *testing.T) {
	test.Parallel()
	parity.RequireUpstreamWants(test, Analyzer, analysistest.TestData(), "a", "typeparams")
	parity.RequireUpstreamWantsWithFixes(test, Analyzer, analysistest.TestData(), "fix")
}

// Over x/tools' fixtures and parity's, the second holding every branch of the judgment and of the fixes, the import
// each fmt fix adds in every layout of a file's imports among them, and the shapes most likely to differ, the original
// and the port find the same findings, each the same in every field, every fix edit for edit, which a golden file,
// gofmt'd before it is compared, would not hold to the character.
func TestPortMatchesOriginalFindingForFinding(test *testing.T) {
	test.Parallel()
	parity.RequireIdentical(test, stringintconv.Analyzer, Analyzer, analysistest.TestData(),
		"a", "fix", "typeparams", "parity", "parity/fresh", "example.com/library")
}

// Over the differences fixture the two make the same findings, and offer the same fixes, edit for edit, but where a
// record says the port withholds the original's "Format number as decimal (changes behavior)", which applied would
// not format the number, each record with its reason on the line above it.
func TestPortDiffersFromOriginalOnlyWhereItIsRight(test *testing.T) {
	test.Parallel()
	parity.RequireOnlyAdjudicated(test, stringintconv.Analyzer, Analyzer, analysistest.TestData(), "differences")
}

// The port describes itself in the original's words and at its address, so `go vet`'s own documentation is what
// cohere shows for it, and a change to it upstream reads here as a difference.
func TestPortTakesTheOriginalsDocumentationAndAddress(test *testing.T) {
	test.Parallel()
	if Analyzer.Doc != stringintconv.Analyzer.Doc {
		test.Errorf("the port's documentation is %q, where the original's is %q", Analyzer.Doc,
			stringintconv.Analyzer.Doc)
	}
	if Analyzer.URL != stringintconv.Analyzer.URL {
		test.Errorf("the port's address is %q, where the original's is %q", Analyzer.URL, stringintconv.Analyzer.URL)
	}
}
