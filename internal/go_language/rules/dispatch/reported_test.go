package dispatch

import (
	"maps"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// byBaseName is counts by each file's base name, never nil.
func byBaseName(counts map[string]int) map[string]int {
	named := map[string]int{}
	for file, count := range counts {
		named[filepath.Base(file)] += count
	}
	return named
}

// reportedByFile is how many findings action holds in each file, by the file's base name.
func reportedByFile(action *checker.Action) map[string]int {
	counts := map[string]int{}
	for _, diagnostic := range action.Diagnostics {
		counts[rule.FileOf(action.Package.Fset, diagnostic.Pos)]++
	}
	return byBaseName(counts)
}

// Every finding a listener reports is counted as made as it reports it (#p34jyy2), once, whatever hands it on: in a
// package split into shards, each file-local listener's from the shard that heard it, and each other's from its one
// run, the counts by file are the findings the rule's own action ends with.
func TestAFindingIsCountedOnceHoweverItsPackageSplits(test *testing.T) {
	test.Parallel()
	requireSplitting(test)
	for _, shardBytes := range []int{defaultShardBytes, 1} {
		dispatcher := NewSyntax()
		dispatcher.shardBytes = shardBytes
		local := &heardFiles{contexts: map[*rule.Context]bool{}}
		whole := &heardFiles{contexts: map[*rule.Context]bool{}}
		analyzers := []*analysis.Analyzer{
			dispatcher.RuleAnalyzer(rule.Namespace+"local", "local", "hears some files", local.listen(true)),
			dispatcher.RuleAnalyzer(rule.Namespace+"whole", "whole", "hears every file", whole.listen(false)),
		}
		graph, analyzeError := checker.Analyze(analyzers, loadFixture(test, "walked"),
			&checker.Options{Reported: rule.Reported})
		if analyzeError != nil {
			test.Fatalf("analyzing the fixture: %v", analyzeError)
		}
		if split := len(local.contexts) > 1; split != (shardBytes == 1) {
			test.Fatalf("at %d bytes a shard the file-local listener ran in %d contexts", shardBytes,
				len(local.contexts))
		}
		for _, action := range graph.Roots {
			if action.Err != nil {
				test.Fatalf("running %s: %v", action, action.Err)
			}
			tally, reported := action.Tally(), reportedByFile(action)
			// Findings in both files, so a shard that lost one would show.
			if len(reported) != 2 || !maps.Equal(byBaseName(tally.Made), reported) || len(tally.Taken) != 0 ||
				len(tally.Replaced) != 0 {
				test.Errorf("at %d bytes a shard %s is counted as %+v, want the %v it reported made and nothing else",
					shardBytes, action.Analyzer.Name, tally, reported)
			}
		}
	}
}

// A confined rule's tally says each of its own findings as made, those inside a standing function as replaced too,
// and the host's it reported there as taken, never as made.
func TestTheHostsFindingsInAStandingFunctionAreCountedAsTaken(test *testing.T) {
	test.Parallel()
	dispatcher := NewSyntax()
	namingName := rule.Namespace + "naming"
	naming := dispatcher.RuleAnalyzer(namingName, "naming", "reports each name and if", namingListener())
	standing := newPlantedStanding(test, everyStandingFunction, hostsFindingsOnStanding(), namingName)
	options := standing.options()
	options.Reported = rule.Reported
	graph, analyzeError := checker.Analyze([]*analysis.Analyzer{naming}, loadFixture(test, "standing"), options)
	if analyzeError != nil {
		test.Fatalf("analyzing the fixture: %v", analyzeError)
	}
	action := graph.Roots[0]
	if action.Err != nil {
		test.Fatalf("running %s: %v", action, action.Err)
	}
	tally := action.Tally()
	// On first.go the names of its three functions and the ifs outside the two that stand, and on second.go the names
	// of its two and the if outside the one that stands.
	if made := byBaseName(tally.Made); !maps.Equal(made, map[string]int{"first.go": 5, "second.go": 3}) {
		test.Errorf("the rule is counted as making %v, want 5 on first.go and 3 on second.go", made)
	}
	replaced := byBaseName(tally.Replaced)
	if !maps.Equal(replaced, map[string]int{"first.go": 2, "second.go": 1}) {
		test.Errorf("%v of the rule's own are counted as replaced, want each standing function's name", replaced)
	}
	if taken := byBaseName(tally.Taken); !maps.Equal(taken, map[string]int{"first.go": 3, "second.go": 1}) {
		test.Errorf("%v of the host's are counted as taken, want those inside the standing functions", taken)
	}
	if reported := reportedByFile(action); !maps.Equal(reported, map[string]int{"first.go": 6, "second.go": 3}) {
		test.Errorf("the rule reported %v, want what it made less what was replaced, and what it took", reported)
	}
}

// A run that sets no key counts nothing, and its rules report as they always did.
func TestARunWithoutTheKeyCountsNothing(test *testing.T) {
	test.Parallel()
	dispatcher := NewSyntax()
	heard := &heardFiles{contexts: map[*rule.Context]bool{}}
	hearing := dispatcher.RuleAnalyzer(rule.Namespace+"hearing", "hearing", "hears every file", heard.listen(false))
	action := analyzeFixture(test, "walked", hearing).Roots[0]
	if action.Err != nil || len(action.Diagnostics) == 0 || len(action.Tally().Files()) != 0 {
		test.Errorf("the rule ended with %v and %d findings, counted as %+v, want findings and no count", action.Err,
			len(action.Diagnostics), action.Tally())
	}
}
