package main

import (
	"slices"
	"strings"
	"testing"
)

// A pair that skipped a corpus says so on its table, read from its records, naming the corpus and how many of the
// corpora it measured, as a gap is said; a pair that skipped none says nothing of the kind.
func TestASkippedCorpusIsNamedOnTheTable(test *testing.T) {
	test.Parallel()
	header := tableHeader{
		base:   builtBinary{side: sideBase, commit: "1111111111111111111111111111111111111111"},
		branch: builtBinary{side: sideBranch, commit: "2222222222222222222222222222222222222222"},
		rounds: 2,
	}
	skipping := fixtureRecords()
	for index := range skipping {
		skipping[index].SkippedCorpora = []string{corpusAdamic}
	}
	want := "- skipped by --skip: adamic; this pair measured 2 of the 4 corpora, and compares only with a pair that " +
		"skipped the same\n"
	if table := renderTable(header, skipping); !strings.Contains(table, want) {
		test.Errorf("the table of a pair that skipped adamic does not say %q:\n%s", want, table)
	}
	if table := renderTable(header, fixtureRecords()); strings.Contains(table, "skipped by --skip") {
		test.Errorf("the table of a pair that skipped nothing says it skipped something:\n%s", table)
	}
}

// The command line measures every corpus unless --skip names one, leaves out only the corpora it names, in their
// usual order, and refuses a name that is no corpus, a name given twice, and a skip of every corpus.
func TestSkipLeavesOutOnlyTheCorporaItNames(test *testing.T) {
	test.Parallel()
	required := []string{"--base", "abc123", "--out", "/out"}
	unskipped, parseError := parseCommandLine(required)
	if parseError != nil {
		test.Fatal(parseError)
	}
	if measured := measuredCorpora(unskipped.skip); !slices.Equal(measured, corpusOrder) {
		test.Errorf("with no --skip the pair measures %q, want every corpus %q", measured, corpusOrder)
	}
	skipping, skipError := parseCommandLine(append(required, "--skip", corpusAdamic))
	if skipError != nil {
		test.Fatal(skipError)
	}
	if want := []string{corpusRoot, corpusReference, corpusLoom}; !slices.Equal(measuredCorpora(skipping.skip), want) {
		test.Errorf("--skip adamic measures %q, want %q", measuredCorpora(skipping.skip), want)
	}
	for _, refused := range []struct {
		arguments []string
		says      string
	}{
		{[]string{"--skip", "adamics"}, "--skip adamics names no corpus"},
		{[]string{"--skip", corpusLoom, "--skip", corpusLoom}, "--skip loom is given twice"},
		{[]string{"--skip", corpusRoot, "--skip", corpusReference, "--skip", corpusLoom, "--skip", corpusAdamic},
			"leaves out every corpus"},
	} {
		if _, refusal := parseCommandLine(append(slices.Clone(required), refused.arguments...)); refusal == nil ||
			!strings.Contains(refusal.Error(), refused.says) {
			test.Errorf("%q was refused with %v, want one saying %q", refused.arguments, refusal, refused.says)
		}
	}
}
