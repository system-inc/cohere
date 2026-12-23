package go_language

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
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

// vet's directive reads a package's files the host's constraints leave out, and what it finds in one is written, under
// `--host-build-only` too, where no build of the run compiles the file.
func TestAFindingInAFileTheHostsConstraintsLeaveOutIsWritten(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	// No machine these tests run on is plan9, and vet refuses a //go:debug outside package main and its tests.
	root := assemblyModule(test, map[string]string{
		"plain/plain_plan9.go": "//go:debug panicnil=1\n\npackage plain\n",
	})
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	requireNothingLost(test, ran, stream)
	written := findingRecords(test, stream)
	if !slices.ContainsFunc(written, func(each contract.FindingRecord) bool {
		return filepath.Base(each.File) == "plain_plan9.go" && each.Rule == "cohere-go/directive"
	}) {
		test.Errorf("the run writes no finding of plain_plan9.go's misplaced directive:\n%s", stream)
	}
}

// A comment that withholds nothing, in a file the host leaves out and another build compiles, is said by both, the host
// by the two rules that judge such a file and the other by every rule. The other's word is written, and the host's is
// explained by the build that compiles the file having judged it.
func TestACommentTheHostLeavesOutIsJudgedWhereItIsCompiled(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "other-builds"))
	path := filepath.Join(root, "internal", "separator", "separator_windows.go")
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	commented := strings.Replace(string(contents), "// Separator joins",
		"//cohere:ignore buildtag nothing is wrong with a build line here\n// Separator joins", 1)
	writeFixtureFiles(test, filepath.Dir(path), map[string]string{"separator_windows.go": commented})
	for _, name := range []string{"cold", "warm"} {
		ran, stream := runOverRaw(test, root, exitFindings, "--no-fix")
		settled := requireNothingLost(test, ran, stream)
		if settled.Dropped[findings_account.JudgedWhereCompiled] == 0 {
			test.Errorf("the %s run explains nothing as judged where it's compiled: %+v", name, settled)
		}
		if said := strings.Count(stream, `"rule":"cohere-go/consistency-no-unused-ignore"`); said != 1 {
			test.Errorf("the %s run says %d times that the comment withholds nothing, want once", name, said)
		}
	}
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

// An extra build that takes the host's findings on the files both compile stores them in its entry beside the one it
// made in a file of its own, and stores how many of both, so the next run, which restores the entry whole, has as many
// in as out.
func TestAStoredEntryCountsWhatItsBuildTookFromTheHost(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, syntaxInheritFixture)
	registered := append(rules.All(), plantedProbe(&enteredFiles{entered: map[string]int{}}))
	for _, each := range []struct {
		name  string
		taken int
	}{{name: "cold", taken: 2}, {name: "warm", taken: 0}} {
		ran, stream, _ := runOverRegistered(test, root, exitFindings, registered, nil, "--no-fix")
		if took := windowsRun(test, ran).inheritedFindings; took != each.taken {
			test.Fatalf("windows took %d findings from the host in the %s run, want %d", took, each.name, each.taken)
		}
		requireNothingLost(test, ran, stream)
	}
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

// A harness the settings place so a package compiles, and whose own path they ignore, as somebody else's code, is
// linted with the package, and what is found in it is ignored by the settings there as anywhere.
func TestAFindingInAnIgnoredHarnessIsExplainedByWhatIgnoresIt(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	harness, readError := os.ReadFile(filepath.Join(root, "oracles", "testdata", "main.go"))
	if readError != nil {
		test.Fatal(readError)
	}
	writeFixtureFiles(test, root, map[string]string{
		"oracles/harness/main.go": string(harness),
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"ignorePatterns": [{"pattern": "oracles/harness/**", ` +
			`"reason": "Somebody else's harness.", "kind": "ThirdParty"}], "go": {"rules": {}, "placedPackages": [` +
			`{"files": ["oracles/harness/main.go", "oracles/rules/*/oracle.go"], "module": "tool", ` +
			`"as": "placed_oracle", "tags": ["placedoracle"], "reason": "Only the tool's module may import it."}]}}`),
	})
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	settled := requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.IgnoredBySettings, 1)
	requireDropped(test, settled, findings_account.PlacedNotOurs, 0)
}

// A placed file whose module is missing is checked by no build, which the project record says of it and which doesn't
// fail the run, and vet's directive reads it from the package beside it all the same: what it finds there is explained
// by that gap, and the run stays complete.
func TestAFindingInAPlacedFileNoBuildChecksIsExplainedByTheGap(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	alpha := filepath.Join(root, "oracles", "rules", "alpha")
	contents, readError := os.ReadFile(filepath.Join(alpha, "oracle.go"))
	if readError != nil {
		test.Fatal(readError)
	}
	writeFixtureFiles(test, alpha, map[string]string{
		"oracle.go": string(contents) + "\n//go:debug panicnil=1\n",
		"alpha.go":  "// Package alpha is one the host builds beside an oracle placed elsewhere.\npackage alpha\n",
	})
	if removeError := os.Remove(filepath.Join(root, "tool", "go.mod")); removeError != nil {
		test.Fatal(removeError)
	}
	// Without its go.mod the tool's own package is the project's, so what it holds decides the exit.
	ran, stream, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix", "--no-cache")
	settled := requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.PlacedUnchecked, 1)
	requireDropped(test, settled, findings_account.CheckedWherePlaced, 0)
	if !strings.Contains(stream, `"complete":true`) {
		test.Errorf("a run that names the gap calls itself incomplete:\n%s", stream)
	}
	reason := excludedReason(test, stream, "oracle.go")
	if !strings.HasPrefix(reason, "not checked: its placed package") {
		test.Errorf("the project record says oracle.go is %q, want it named as checked by no build", reason)
	}
}

// headerModule is a module of one package with a C header beside its Go files, whose misplaced constraint vet's
// buildtag reports, with what files names.
func headerModule(test *testing.T, files map[string]string) string {
	test.Helper()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	root := filepath.Join(base, "project")
	written := map[string]string{
		"go.mod":       "module example.com/header\n\ngo 1.27\n",
		"Cohere.ts":    settings_fixture.CohereTypeScript(`{"go": {"rules": {}}}`),
		"shim/shim.go": "// Package shim has a header beside it.\npackage shim\n",
		// A constraint counts only with a blank line after it.
		"shim/shim.h": "// +build darwin\n#ifndef SHIM_H\n#define SHIM_H\n#endif\n",
	}
	maps.Copy(written, files)
	writeFixtureFiles(test, root, written)
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	return root
}

// A finding in a C header is explained by what leaves the header out as it would a Go file: git, the settings, or the
// paths the run names. The run is clean and complete.
func TestAFindingInAHeaderIsExplainedByWhatLeavesTheHeaderOut(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name   string
		files  map[string]string
		path   string
		reason findings_account.Reason
	}{
		{name: "ignored by git", files: map[string]string{".gitignore": "*.h\n"},
			reason: findings_account.IgnoredByGit},
		{name: "ignored by the settings", files: map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": [{"pattern": "shim/*.h", "reason": "Somebody else's.", "kind": "ThirdParty"}], ` +
				`"go": {"rules": {}}}`)}, reason: findings_account.IgnoredBySettings},
		{name: "outside the paths", path: "shim/shim.go", reason: findings_account.OutsideNamedPaths},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			root := headerModule(test, each.files)
			arguments := []string{"--no-fix", "--no-cache", "--host-build-only"}
			if each.path != "" {
				arguments = append(arguments, filepath.Join(root, filepath.FromSlash(each.path)))
			}
			ran, stream := runOverRaw(test, root, exitClean, arguments...)
			requireDropped(test, requireNothingLost(test, ran, stream), each.reason, 1)
		})
	}
}

// In a run that names a path, a header beside it is outside the paths, in a module the go.work uses from outside its
// root as in one below it, while a file in no module, as the build cache's are, is outside every run's: nothing speaks
// for it, so a finding lost there is named and never explained.
func TestAFileInNoModuleIsNeverOutsideTheNamedPaths(test *testing.T) {
	test.Parallel()
	root := headerModule(test, map[string]string{
		"go.work":               "go 1.27\n\nuse (\n\t.\n\t../library\n)\n",
		"../library/go.mod":     "module example.com/library\n\ngo 1.27\n",
		"../library/library.go": "// Package library is beside the workspace's root.\npackage library\n",
		"../library/library.h":  "\n",
	})
	ran, _ := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only",
		filepath.Join(root, "shim", "shim.go"))
	base := filepath.Dir(root)
	for path, want := range map[string]findings_account.Reason{
		filepath.Join(root, "shim", "shim.h"):                       findings_account.OutsideNamedPaths,
		filepath.Join(base, "library", "library.h"):                 findings_account.OutsideNamedPaths,
		filepath.Join(base, "cache", "go-build", "7f", "7f1483a-d"): findings_account.Unexplained,
	} {
		if reason := ran.described.reasonOutOfScope(path); reason != want {
			test.Errorf("a finding in %s is explained as %q, want %q", path, reason, want)
		}
	}
}

// A finding in a file nothing the run knows of speaks for, here one a rule adds to the file set of its own, is dropped
// by the scope as no file of the project's, so the run names it as lost, is incomplete and fails, where it would
// otherwise read as clean.
func TestAFindingInAFileNothingSpeaksForIsNamedAsLost(test *testing.T) {
	test.Parallel()
	const nowhere = "/nowhere/made_up.go"
	root := headerModule(test, map[string]string{"shim/shim.h": "\n"})
	reportsNowhere := rule.Rule{Name: rule.Namespace + "planted-nowhere", Origin: rule.OriginVet,
		UpstreamName: "nowhere",
		Analyzer: &analysis.Analyzer{Name: "nowhere", Doc: "Reports in a file of no package.",
			Run: func(pass *analysis.Pass) (any, error) {
				pass.Reportf(pass.Fset.AddFile(nowhere, -1, 1).Pos(0), "planted")
				return nil, nil
			}}}
	ran, stream, _ := runOverRegistered(test, root, exitFindings, []rule.Rule{reportsNowhere}, nil, "--no-fix",
		"--no-cache", "--host-build-only")
	lost := []findings_account.Unaccounted{{Rule: reportsNowhere.Name, File: nowhere, Count: 1}}
	if settled := settledFindings(test, ran); !slices.Equal(settled.Unaccounted, lost) {
		test.Errorf("the run names %+v, want the planted finding, %+v", settled.Unaccounted, lost)
	}
	if !strings.Contains(stream, `"complete":false,"exitCode":1`) {
		test.Errorf("a run that lost a finding calls itself complete:\n%s", stream)
	}
}

// A header of ours that nothing leaves out is written in as a Go file of ours is, and nothing is lost.
func TestAFindingInAHeaderOfOursIsWritten(test *testing.T) {
	test.Parallel()
	root := headerModule(test, nil)
	ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	if settled := requireNothingLost(test, ran, stream); settled.Printed != 1 {
		test.Errorf("the run printed %d findings, want the header's one: %+v", settled.Printed, settled)
	}
}

// A finding in a file that imports "C" is made and written at the file's own line, cold and from the findings cache
// alike, and nothing is lost. What cgo wrote of its own is explained as cgo's.
func TestAFindingInAFileWithCgoIsCountedWhereItIsWritten(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, nativeSource, nil)
	for _, name := range []string{"cold", "warm"} {
		ran, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--host-build-only")
		settled := requireNothingLost(test, ran, stream)
		if settled.Printed != len(nativeFindings) {
			test.Errorf("the %s run printed %d findings, want the %d planted", name, settled.Printed,
				len(nativeFindings))
		}
		if found := cgoFindings(test, stream); !slices.Equal(found, nativeFindings) {
			test.Errorf("the %s run found %q, want %q", name, found, nativeFindings)
		}
		if settled.Dropped[findings_account.WrittenByCgo] == 0 {
			test.Errorf("the %s run explains nothing as in what cgo wrote: %+v", name, settled)
		}
		if !strings.Contains(stream, `"complete":true`) {
			test.Errorf("the %s run calls itself incomplete:\n%s", name, stream)
		}
	}
}

// A deferred call that hands C a pointer is one cgo wraps in a function literal of its own, on a line far past the
// limit. Whatever a rule finds in that is nobody's to change, so a file whose every line is short is clean and the run
// complete.
func TestACallCgoWrapsLosesNothing(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, "// Package native calls C.\npackage native\n\n// #include <stdio.h>\n"+
		"// #include <stdlib.h>\nimport \"C\"\n\nimport \"unsafe\"\n\n// Say writes text through C.\n"+
		"func Say(text string) {\n\tname := C.CString(text)\n"+
		"\t// Unsafe: name is C's own copy of text, which free takes back by its address.\n"+
		"\tdefer C.free(unsafe.Pointer(name))\n\tC.puts(name)\n}\n", nil)
	ran, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache")
	requireNothingLost(test, ran, stream)
	if !strings.Contains(stream, `"complete":true`) {
		test.Errorf("the run calls itself incomplete:\n%s", stream)
	}
}

// A finding at the name cgo gave one of C's, in the project's own file, is explained as cgo's and never as the file's
// being generated, which it isn't, while the same rule's finding in the author's words beside it is written.
func TestAFindingAtANameCgoGaveIsExplainedAsCgos(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, nativeSource, nil)
	ran, stream, _ := runOverRegistered(test, root, exitFindings, []rule.Rule{callNamed}, nil, "--no-fix", "--no-cache",
		"--host-build-only")
	settled := requireNothingLost(test, ran, stream)
	requireDropped(test, settled, findings_account.Generated, 0)
	if settled.Printed != 1 || settled.Dropped[findings_account.WrittenByCgo] == 0 {
		test.Errorf("the run settled as %+v, want the author's call printed and cgo's explained", settled)
	}
}

// A run narrowed to one file of a package that imports "C" elsewhere explains what it finds in the other as it does in
// any file outside the paths named.
func TestAFindingInACgoFileOutsideTheNamedPathsIsExplained(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, nativeSource, nil)
	ran, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only",
		filepath.Join(root, "plain.go"))
	requireDropped(test, requireNothingLost(test, ran, stream), findings_account.OutsideNamedPaths,
		len(nativeFindings))
}
