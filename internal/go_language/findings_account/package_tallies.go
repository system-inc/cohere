package findings_account

import (
	"sync"

	"golang.org/x/tools/go/analysis"
)

// PackageTallies are the tallies of every analyzer one checker run runs on one package. A dispatched rule reports from
// its dispatcher's walk, on several goroutines when the package splits, and the rule's own action hands those findings
// on later, so the count sits here, where both reach it, under the rule's own analyzer. Every method may be called from
// several goroutines at once, but Of, which is read once the checker has returned. A nil PackageTallies counts nothing,
// as a pass of any driver but cohere-go's has none.
type PackageTallies struct {
	lock       sync.Mutex
	byAnalyzer map[*analysis.Analyzer]*Tally
}

// Made counts one finding analyzer's rule made in file.
func (tallies *PackageTallies) Made(analyzer *analysis.Analyzer, file string) {
	tallies.count(analyzer, file, func(tally *Tally) *map[string]int { return &tally.Made })
}

// Taken counts one of the host's findings analyzer's rule reported in file as its own.
func (tallies *PackageTallies) Taken(analyzer *analysis.Analyzer, file string) {
	tallies.count(analyzer, file, func(tally *Tally) *map[string]int { return &tally.Taken })
}

// Replaced counts one finding analyzer's rule made in file that was dropped for the host's there.
func (tallies *PackageTallies) Replaced(analyzer *analysis.Analyzer, file string) {
	tallies.count(analyzer, file, func(tally *Tally) *map[string]int { return &tally.Replaced })
}

// Of is analyzer's tally on the package, empty for one that reported nothing there.
func (tallies *PackageTallies) Of(analyzer *analysis.Analyzer) Tally {
	if tallies == nil || tallies.byAnalyzer[analyzer] == nil {
		return Tally{}
	}
	return *tallies.byAnalyzer[analyzer]
}

// count adds one to file's count among counted's of analyzer's tally. Its lock is taken once a finding, which most
// rules make none of on most packages, so nothing is made for an analyzer until it reports.
func (tallies *PackageTallies) count(
	analyzer *analysis.Analyzer,
	file string,
	counted func(tally *Tally) *map[string]int,
) {
	if tallies == nil {
		return
	}
	tallies.lock.Lock()
	defer tallies.lock.Unlock()
	tally := tallies.byAnalyzer[analyzer]
	if tally == nil {
		tally = &Tally{}
		if tallies.byAnalyzer == nil {
			tallies.byAnalyzer = map[*analysis.Analyzer]*Tally{}
		}
		tallies.byAnalyzer[analyzer] = tally
	}
	counts := counted(tally)
	if *counts == nil {
		*counts = map[string]int{}
	}
	(*counts)[file]++
}
