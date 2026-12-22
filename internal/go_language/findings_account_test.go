package go_language

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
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

// A placed package's findings are accounted for as the workspace's are. The harness the settings place beside the
// oracles lies below testdata, which the census never enters, so its planted initialism, which no run writes, is one
// in a file placed and not ours. Narrowed to one oracle, what the package's build finds in the others is outside the
// paths named.
func TestAPlacedPackagesFindingsAreAccountedFor(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	settled := requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.PlacedNotOurs, 1)
	requireDropped(test, settled, findings_account.Suppressed, 1)
	requireDropped(test, settled, findings_account.OutsideNamedPaths, 0)

	narrowed, narrowedStream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache",
		filepath.Join(root, "oracles", "rules", "alpha", "oracle.go"))
	settled = requireNothingLost(test, narrowed, narrowedStream)
	requireDropped(test, settled, findings_account.PlacedNotOurs, 1)
	// beta's, plan9.go's and test.go's initialisms.
	requireDropped(test, settled, findings_account.OutsideNamedPaths, 3)
}

// vet's directive reads the files of a package the constraints leave out, so where a placed file lies beside a package
// the host builds, the host's build finds in it what its placed build does. The placed build, which compiles the file,
// writes the finding, once, and the host's is explained by the project record naming that build as the file's.
func TestAFindingTheHostMakesInAPlacedFileIsWrittenByItsPlacedBuild(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	alpha := filepath.Join(root, "oracles", "rules", "alpha")
	oracle := filepath.Join(alpha, "oracle.go")
	contents, readError := os.ReadFile(oracle)
	if readError != nil {
		test.Fatal(readError)
	}
	// go reads a //go:debug only above the package clause, and vet's directive says so of one below it.
	writeFixtureFiles(test, alpha, map[string]string{
		"oracle.go": string(contents) + "\n//go:debug panicnil=1\n",
		"alpha.go":  "// Package alpha is one the host builds beside an oracle placed elsewhere.\npackage alpha\n",
	})
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	settled := requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.CheckedWherePlaced, 1)
	written := 0
	for line := range strings.Lines(stream) {
		if strings.HasPrefix(line, `{"kind":"finding"`) && strings.Contains(line, `"file":"`+oracle+`"`) &&
			strings.Contains(line, `"rule":"cohere-go/directive"`) {
			written++
		}
	}
	if written != 1 {
		test.Errorf("the misplaced directive is written %d times, want once, by the placed build:\n%s", written,
			stream)
	}
	reason := excludedReason(test, stream, "oracle.go")
	if !strings.HasPrefix(reason, "checked by the placed package") {
		test.Errorf("the project record says oracle.go is %q, want it checked by its placed package", reason)
	}
}

// A finding in a file that imports "C" lands on cgo's translation of the file, in the go command's build cache, which
// is no file of the project's, so the run drops it and names it as lost, is incomplete, and fails. Every finding in
// the file cgo writes of its own is explained as cgo's.
//
// This holds what the run says while such a finding is lost (#w2xpvh4). Once cgo's positions are read back to the file
// they came from, the finding is written at native.go's own line and this test turns round: the run then names nothing
// as lost, and is complete.
func TestAFindingInAFileThatImportsCIsNamedAsLost(test *testing.T) {
	test.Parallel()
	cgo_testing.RequireTranslation(test)
	root := copyFixture(test, filepath.Join("testdata", "cgo"))
	writeFixtureFiles(test, root, map[string]string{"native.go": "// Package native calls C.\npackage native\n\n" +
		"// #include <stdlib.h>\nimport \"C\"\n\nimport \"fmt\"\n\n" +
		"// Absolute is the magnitude of value, from C's abs, written by the wrong verb.\n" +
		"func Absolute(value int) string {\n\treturn fmt.Sprintf(\"%s\", int(C.abs(C.int(value))))\n}\n"})
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	settled := settledFindings(test, ran)
	lostPrintf := 0
	for _, each := range settled.Unaccounted {
		contents, readError := os.ReadFile(each.File)
		if readError != nil {
			test.Fatal(readError)
		}
		// Only a translation of native.go opens with a directive naming it.
		if !strings.Contains(string(contents), "//line "+filepath.Join(root, "native.go")+":1:1\n") {
			test.Errorf("%+v is named as lost, and its file is no translation of native.go", each)
		}
		if each.Rule == "cohere-go/printf" {
			lostPrintf += each.Count
		}
	}
	if lostPrintf != 1 {
		test.Errorf("the run lost %d printf findings, want the one planted: %+v", lostPrintf, settled)
	}
	if settled.Dropped[findings_account.WrittenByCgo] == 0 {
		test.Errorf("no finding is explained as in cgo's own file: %+v", settled)
	}
	if strings.Contains(stream, `"rule":"cohere-go/printf","messageId"`) {
		test.Errorf("the planted finding was written, so it is no longer lost and this test turns round:\n%s", stream)
	}
	if !strings.Contains(stream, `"complete":false,"exitCode":1`) {
		test.Errorf("a run that lost a finding calls itself complete:\n%s", stream)
	}
}
