package go_language

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// settledFindings is the settlement of a run's findings account over its own census. A run whose lint phase wrote its
// findings has one, so none fails the test.
func settledFindings(test *testing.T, ran *pipeline) findings_account.Settlement {
	test.Helper()
	if ran.findingsAccount == nil {
		test.Fatal("the run has no account of its findings")
	}
	return ran.findingsAccount.Settle(ran.described.inCensus)
}

// requireNothingLost fails test unless every finding of the run is accounted for, and as many are printed as the lint
// record of its stream counts, and returns the settlement.
func requireNothingLost(test *testing.T, ran *pipeline, stream string) findings_account.Settlement {
	test.Helper()
	settled := settledFindings(test, ran)
	if len(settled.Unaccounted) != 0 {
		test.Errorf("the run lost or repeated %+v", settled.Unaccounted)
	}
	if lint := lintRecordOf(test, stream); settled.Printed != lint.Findings {
		test.Errorf("the account printed %d findings and the lint record counts %d", settled.Printed, lint.Findings)
	}
	return settled
}

// requireDropped fails test unless settled explains count findings by reason.
func requireDropped(
	test *testing.T,
	settled findings_account.Settlement,
	reason findings_account.Reason,
	count int,
) {
	test.Helper()
	if settled.Dropped[reason] != count {
		test.Errorf("%d findings are explained as %s, want %d: %+v", settled.Dropped[reason], reason, count, settled)
	}
}

// Findings in assembly git ignores and in assembly the settings do are each explained by the one that leaves the file
// out: plain.s's one, and the two of the host architecture's file of frame.
func TestAFindingInAnIgnoredFileIsExplainedByWhatIgnoresIt(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, map[string]string{
		".gitignore": "/plain/plain.s\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"ignorePatterns": [{"pattern": "frame/frame_` +
			runtime.GOARCH + `.s", "reason": "Kept byte for byte.", "kind": "ThirdParty"}], "go": {"rules": {}}}`),
	})
	ran, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only")
	settled := requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.IgnoredByGit, 1)
	requireDropped(test, settled, findings_account.IgnoredBySettings, 2)
}

// A run narrowed to one file of a package lints the package whole, and what it finds in the others is explained as
// outside the paths named.
func TestAFindingOutsideTheNamedPathsIsExplained(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, nil)
	ran, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only",
		filepath.Join(root, "frame", "frame.go"))
	requireDropped(test, requireNothingLost(test, ran, stream), findings_account.OutsideNamedPaths, 2)
}

// vet's directive reads a package's files the host's constraints leave out, and what it finds in one is explained as
// that under `--host-build-only`, where no build of the run compiles the file.
func TestAFindingInAFileTheHostsConstraintsLeaveOutIsExplained(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	// No machine these tests run on is plan9, and vet refuses a //go:debug outside package main and its tests.
	root := assemblyModule(test, map[string]string{
		"plain/plain_plan9.go": "//go:debug panicnil=1\n\npackage plain\n",
	})
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	requireDropped(test, requireNothingLost(test, ran, stream), findings_account.LeftOutByConstraints, 1)
}

// What a //cohere:ignore comment withholds is explained as that, as many as the lint record counts withheld in a run of
// one build, and what is wrong with a comment is a finding like any other: written while its rule is on, and explained
// once the settings turn the rule off.
func TestIgnoreCommentsAndTheirOwnFindingsAreAccountedFor(test *testing.T) {
	test.Parallel()
	fixture := filepath.Join("testdata", "suppression")
	ran, stream := runOverRaw(test, copyFixture(test, fixture), exitFindings, "--no-fix", "--no-cache")
	settled := requireNothingLost(test, ran, stream)
	withheld := 0
	for _, count := range lintRecordOf(test, stream).WithheldBySuppression {
		withheld += count
	}
	if withheld == 0 {
		test.Fatal("the fixture's comments withhold nothing")
	}
	requireDropped(test, settled, findings_account.Suppressed, withheld)
	requireDropped(test, settled, findings_account.RuleOff, 0)
	aboutComments := strings.Count(stream, `"rule":"cohere-go/consistency-no-unused-ignore"`)
	if aboutComments == 0 {
		test.Fatal("the fixture writes no finding of an unused comment")
	}

	off := copyFixture(test, fixture)
	writeFixtureFiles(test, off, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
		`{"go": {"rules": {"cohere-go/consistency-no-unused-ignore": "off"}}}`)})
	ran, stream = runOverRaw(test, off, exitFindings, "--no-fix", "--no-cache")
	settled = requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.RuleOff, aboutComments)
}

// Over every build, a finding is made once however many builds show it: the extra builds take the host's or make their
// own, the merge explains each repeat, and nothing is lost, cold, warm and without the cache alike.
func TestEveryBuildsFindingsAreAccountedFor(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, nil)
	for _, extra := range [][]string{{"--no-fix"}, {"--no-fix"}, {"--no-fix", "--no-cache"}} {
		ran, stream := runOverRaw(test, root, exitFindings, extra...)
		if len(ran.buildRuns) < 2 {
			test.Fatalf("the run checked %d builds, want the host's and another", len(ran.buildRuns))
		}
		requireNothingLost(test, ran, stream)
	}
	// The other build of a module whose code no build tells apart but one file takes what the host found in it.
	otherBuilds := copyFixture(test, filepath.Join("testdata", "other-builds"))
	ran, stream := runOverRaw(test, otherBuilds, exitFindings, "--no-fix", "--no-cache")
	requireNothingLost(test, ran, stream)
}

// A placed package's findings are accounted for as the workspace's are, but one: the harness the settings place beside
// the oracles lies below testdata, which the census never enters, so its planted initialism, which no run writes, is
// named as lost. Narrowed to one oracle, what the package's build finds in the others is outside the paths named.
func TestAPlacedPackagesFindingsAreAccountedForButItsHarness(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	harness := []findings_account.Unaccounted{{Rule: "cohere-go/consistency-no-uppercase-initialism",
		File: filepath.Join(root, "oracles", "testdata", "main.go"), Count: 1}}
	ran, _ := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	settled := settledFindings(test, ran)
	if !slices.Equal(settled.Unaccounted, harness) {
		test.Errorf("the run names %+v, want the harness's finding alone, %+v", settled.Unaccounted, harness)
	}
	requireDropped(test, settled, findings_account.Suppressed, 1)
	requireDropped(test, settled, findings_account.OutsideNamedPaths, 0)

	narrowed, _ := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache",
		filepath.Join(root, "oracles", "rules", "alpha", "oracle.go"))
	settled = settledFindings(test, narrowed)
	if !slices.Equal(settled.Unaccounted, harness) {
		test.Errorf("narrowed, the run names %+v, want the harness's finding alone, %+v", settled.Unaccounted, harness)
	}
	// beta's, plan9.go's and test.go's initialisms.
	requireDropped(test, settled, findings_account.OutsideNamedPaths, 3)
}
