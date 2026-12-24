package registry

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// strict-void-return leaves a promise nobody waits for to no-misused-promises (#f3b03hs), so over every row either
// authority's rule has, with both rules on, no place it reports by itself may be left with no finding, and it may
// report nothing it didn't by itself. Each rule has the row's options where the row is its own, and none otherwise.
func TestNoPlaceOfUpstreamsRowsLosesItsLastFinding(test *testing.T) {
	test.Parallel()
	const promises = "no-misused-promises"
	const voids = "strict-void-return"
	corpusAt := slices.IndexFunc(eslintCorpora, func(corpus eslintCorpus) bool {
		return corpus.prefix == "@typescript-eslint/"
	})
	corpus := eslintCorpora[corpusAt]
	entries := map[string]rule.Entry{}
	for _, entry := range rule.Registered() {
		if name, isOurs := strings.CutPrefix(entry.Name, corpus.prefix); isOurs {
			entries[name] = entry
		}
	}
	program := corpusProgram{
		defaultFilename: corpus.defaultFilename,
		fixtures:        readCorpusFixtures(test, filepath.Join(corpus.directory, corpus.fixtures)),
	}
	for _, name := range []string{promises, voids} {
		text, readError := os.ReadFile(filepath.Join(corpus.directory, name+".json"))
		if readError != nil {
			test.Fatal(readError)
		}
		rows, decodeError := decodeCorpusRows(text)
		if decodeError != nil {
			test.Fatal(decodeError)
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			left := 0
			for _, row := range rows {
				bound := map[string]rule.Bound{
					promises: entries[promises].Unconfigured, voids: entries[voids].Unconfigured,
				}
				own, refusal := bindCorpusOptions(entries[name], row.Options)
				if refusal != "" || row.Skipped != "" {
					continue
				}
				bound[name] = own
				left += placesLeftInRow(test, program, row, bound[promises], bound[voids])
			}
			if left == 0 {
				test.Error("no row's place was left to no-misused-promises, so this compared nothing")
			}
		})
	}
}

// placesLeftInRow runs both rules on row, holds strict-void-return's findings beside no-misused-promises to the ones it
// has by itself, and says how many places it left.
func placesLeftInRow(
	test *testing.T,
	program corpusProgram,
	row eslintCorpusRow,
	promises rule.Bound,
	voids rule.Bound,
) int {
	test.Helper()
	reported := program.run(test, promises, row).Diagnostics
	alone := program.run(test, voids, row).Diagnostics
	beside := program.runGuarded(test, voids, row,
		rule_testing.Guards{
			promises.Name:                rule_testing.GuardOnEverywhere,
			"no-promise-executor-return": rule_testing.GuardOffHere,
		},
		rule_testing.GuardOptions{promises.Name: promises}).Diagnostics

	isAmong := func(finding rule.Diagnostic, findings []rule.Diagnostic) bool {
		return slices.ContainsFunc(findings, func(other rule.Diagnostic) bool {
			return other.Message.Id == finding.Message.Id && other.Range == finding.Range
		})
	}
	left := 0
	for _, finding := range alone {
		if isAmong(finding, beside) {
			continue
		}
		left++
		if !slices.ContainsFunc(reported, func(other rule.Diagnostic) bool {
			return strings.HasPrefix(other.Message.Id, "voidReturn") &&
				other.Range.Pos() < finding.Range.End() && finding.Range.Pos() < other.Range.End()
		}) {
			test.Errorf("row %s has a place neither rule reports any more, %s at %v:\n%s", row.key(),
				finding.Message.Id, finding.Range, row.Code)
		}
	}
	for _, finding := range beside {
		if !isAmong(finding, alone) {
			test.Errorf("row %s has a finding strict-void-return hasn't by itself, %s at %v:\n%s", row.key(),
				finding.Message.Id, finding.Range, row.Code)
		}
	}
	return left
}
