package findings_account

import (
	"maps"
	"slices"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
)

// Every count lands under its own analyzer, kind and file, whichever goroutines report at once, as the shards of a
// split package do.
func TestTalliesCountEveryReportFromEveryGoroutine(test *testing.T) {
	test.Parallel()
	const reporters = 8
	const reports = 100
	first, second := &analysis.Analyzer{Name: "first"}, &analysis.Analyzer{Name: "second"}
	tallies := &PackageTallies{}
	var group sync.WaitGroup
	for range reporters {
		group.Go(func() {
			for range reports {
				tallies.Made(first, "a.go")
				tallies.Taken(first, "b.go")
				tallies.Replaced(second, "a.go")
			}
		})
	}
	group.Wait()
	const total = reporters * reports
	tally := tallies.Of(first)
	if !maps.Equal(tally.Made, map[string]int{"a.go": total}) ||
		!maps.Equal(tally.Taken, map[string]int{"b.go": total}) || len(tally.Replaced) != 0 {
		test.Errorf("the first analyzer's tally is %+v, want %d made in a.go and taken in b.go", tally, total)
	}
	if files := tally.Files(); !slices.Equal(files, []string{"a.go", "b.go"}) {
		test.Errorf("the tally counts in %v, want a.go and b.go", files)
	}
	other := tallies.Of(second)
	if len(other.Made) != 0 || !maps.Equal(other.Replaced, map[string]int{"a.go": total}) {
		test.Errorf("the second analyzer's tally is %+v, want %d replaced in a.go alone", other, total)
	}
}

// A pass of a driver that keeps no tallies counts nothing and reads as empty, and so does an analyzer that reported
// nothing.
func TestNoTalliesCountNothing(test *testing.T) {
	test.Parallel()
	analyzer := &analysis.Analyzer{Name: "quiet"}
	var none *PackageTallies
	none.Made(analyzer, "a.go")
	for _, tally := range []Tally{none.Of(analyzer), (&PackageTallies{}).Of(analyzer)} {
		if len(tally.Files()) != 0 || len(tally.Replaced) != 0 {
			test.Errorf("a tally nothing was reported to is %+v, want it empty", tally)
		}
	}
}
