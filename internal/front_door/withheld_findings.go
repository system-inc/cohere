package front_door

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// withheldFindings is what a Go run withheld of house rules' findings, by rule: in generated files, which a generator
// wrote and our standards do not judge, and in copies of upstream source, which stay byte for byte upstream's
// (#gqy2c8a). Each is `{}` when none, so `--json` says a run withheld nothing rather than leave it unsaid.
type withheldFindings struct {
	AsGenerated map[string]int `json:"asGenerated"`
	AsCopied    map[string]int `json:"asCopied"`
}

// newWithheldFindings is the counts a lint record sent, copied, each an empty map where the record sent none.
func newWithheldFindings(asGenerated map[string]int, asCopied map[string]int) *withheldFindings {
	withheld := &withheldFindings{AsGenerated: maps.Clone(asGenerated), AsCopied: maps.Clone(asCopied)}
	if withheld.AsGenerated == nil {
		withheld.AsGenerated = map[string]int{}
	}
	if withheld.AsCopied == nil {
		withheld.AsCopied = map[string]int{}
	}
	return withheld
}

// joined is withheld with other's counts added, rule by rule, for a footer that sums several projects' summaries: nil
// while neither is a Go run's, so a root with no Go project says nothing.
func (withheld *withheldFindings) joined(other *withheldFindings) *withheldFindings {
	if other == nil {
		return withheld
	}
	sum := newWithheldFindings(nil, nil)
	for _, part := range []*withheldFindings{withheld, other} {
		if part == nil {
			continue
		}
		for rule, count := range part.AsGenerated {
			sum.AsGenerated[rule] += count
		}
		for rule, count := range part.AsCopied {
			sum.AsCopied[rule] += count
		}
	}
	return sum
}

// segment is the footer's count of what was withheld, empty when nothing was, so a run that withheld findings never
// reads like one that found none there:
//
//	3 findings withheld in generated files
//	3 findings withheld in generated files, 1 in copied files
//	1 finding withheld in copied files
func (withheld *withheldFindings) segment() string {
	if withheld == nil {
		return ""
	}
	generated, copied := sumOfCounts(withheld.AsGenerated), sumOfCounts(withheld.AsCopied)
	switch {
	case generated > 0 && copied > 0:
		return counted(generated, "finding", "findings") + " withheld in generated files, " + grouped(copied) +
			" in copied files"
	case generated > 0:
		return counted(generated, "finding", "findings") + " withheld in generated files"
	case copied > 0:
		return counted(copied, "finding", "findings") + " withheld in copied files"
	}
	return ""
}

// accountLines is the `--verbose` account of what was withheld, one line a kind that withheld any, each rule with its
// count, sorted by rule.
func (withheld *withheldFindings) accountLines() []string {
	var lines []string
	for _, kind := range []struct {
		where  string
		counts map[string]int
	}{{"generated files", withheld.AsGenerated}, {"copied files", withheld.AsCopied}} {
		total := sumOfCounts(kind.counts)
		if total == 0 {
			continue
		}
		var byRule []string
		for _, rule := range slices.Sorted(maps.Keys(kind.counts)) {
			byRule = append(byRule, fmt.Sprintf("%s %d", rule, kind.counts[rule]))
		}
		lines = append(lines, fmt.Sprintf("withheld %s of house rules in %s: %s",
			counted(total, "finding", "findings"), kind.where, strings.Join(byRule, ", ")))
	}
	return lines
}

// sumOfCounts is every count in counts, added.
func sumOfCounts(counts map[string]int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	return total
}
