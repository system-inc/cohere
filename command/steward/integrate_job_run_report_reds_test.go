//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// redsModule is the module the reds below are cohere's own, as the job's tree declares it.
const redsModule = "github.com/system-inc/cohere"

// cohereFinding is a `{"kind":"finding"}` record as the self-check's cohere prints it under `--json`, its path
// absolute.
func cohereFinding(test *testing.T, path string, line int, column int, rule string, message string) string {
	test.Helper()
	record, marshalError := json.Marshal(map[string]any{"kind": "finding", "path": path, "line": line,
		"column": column, "severity": "error", "rule": rule, "messageId": "fixture", "message": message})
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	return string(record)
}

// cohereFailedSummary is the summary that ends a run whose findings refuse the landing.
const cohereFailedSummary = `{"kind":"summary","label":"","language":"Go","verdict":"fail","findings":1,"seconds":4.2}`

// uselessConcatenation is the message cohere-go/consistency-no-useless-concatenation says, the finding #629's red
// refused for.
const uselessConcatenation = "These two string literals are joined with `+` on one line, where the source could " +
	"have written one literal. Nothing is computed between them, so the join only adds an operator for a reader to " +
	"follow and a seam where the two halves can drift apart. Write them as one literal; a string too long for one " +
	"line can still be wrapped, with the `+` ending the line."

// selfCheckRedJob is a job whose self-check refused: its tree declares redsModule, cohere printed records, and the
// check kept what it said of itself, the refusal naming each finding by its absolute path, as checkCohere says it.
func selfCheckRedJob(test *testing.T, records ...string) (*integrateJobRun, *bytes.Buffer) {
	test.Helper()
	var account bytes.Buffer
	tree := failuresModule(test, redsModule)
	kept := "steward: cohere built for the self-check in 41.2s\n" +
		"steward: self-check . 812 checked, 0 cached, 1 findings, 4.2s\n" +
		"steward: cohere on the tree being landed did not read 0, so nothing landed:\n" +
		"  " + filepath.Join(tree, "internal/go_language/main_test.go") + ":238:82 " +
		"cohere-go/consistency-no-useless-concatenation " + uselessConcatenation + "\n"
	return &integrateJobRun{tree: tree, account: bufio.NewWriter(&account),
		failedStep:       &reportFailedStep{Step: "checks", Check: "selfCheck"},
		checkOutputs:     map[string][]byte{"selfCheck": []byte(kept)},
		selfCheckRecords: reportStream(records...), errorStream: discarded()}, &account
}

// wantFirstFailure fails test unless report's failedStep is failedStep and its first failure is exactly want with
// exactly lines, and Loom's schema 7 reader takes its line.
func wantFirstFailure(test *testing.T, report integrateJobReport, failedStep reportFailedStep, want reportFailure,
	lines []string,
) {
	test.Helper()
	if report.FailedStep == nil || *report.FailedStep != failedStep {
		test.Errorf("failedStep reads %+v, want %+v", report.FailedStep, failedStep)
	}
	failure := report.FirstFailure.Failure
	if failure == nil || *failure != want {
		test.Errorf("the first failure reads %+v, want %+v", failure, want)
	}
	if !slices.Equal(report.FirstFailure.Lines, lines) {
		test.Errorf("the first failure's lines read %q, want %q", report.FirstFailure.Lines, lines)
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	readSchemaSevenLine(test, line)
}

// A red self-check names cohere's findings (#629, whose red said only how long it ran): the first failure's file and
// line are the first finding's, the file relative to the tree, its message how many cohere found and the first in
// cohere's own words, and its lines one per finding, the format-only run's among them, each relative to the tree. Its
// package is empty, since cohere names none.
func TestARedSelfCheckNamesItsFindings(test *testing.T) {
	test.Parallel()
	job, _ := selfCheckRedJob(test)
	job.selfCheckRecords = reportStream(
		cohereFinding(test, filepath.Join(job.tree, "internal/go_language/main_test.go"), 238, 82,
			"cohere-go/consistency-no-useless-concatenation", uselessConcatenation),
		cohereFinding(test, filepath.Join(job.tree, "README.md"), 1, 1, "format",
			"the formatter could not check this file: it timed out"),
		cohereFailedSummary,
		`{"kind":"summary","label":"","language":"Format","verdict":"fail","findings":1,"seconds":0.3}`,
	)
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "checks", Check: "selfCheck"},
		reportFailure{File: "internal/go_language/main_test.go", Line: 238,
			Message: "cohere on the tree found 2 findings; the first is " +
				"cohere-go/consistency-no-useless-concatenation: " + uselessConcatenation},
		[]string{
			cutText("internal/go_language/main_test.go:238:82: cohere-go/consistency-no-useless-concatenation: "+
				uselessConcatenation, reportTextBounds.line),
			"README.md:1:1: format: the formatter could not check this file: it timed out",
		},
	)
}

// A self-check with one finding says it in the singular.
func TestARedSelfChecksOneFindingIsSaidSo(test *testing.T) {
	test.Parallel()
	job, _ := selfCheckRedJob(test)
	job.selfCheckRecords = reportStream(cohereFinding(test, filepath.Join(job.tree, "p.go"), 3, 30,
		"cohere-go/consistency-no-useless-concatenation", "joined"), cohereFailedSummary)
	failure := job.report(1, integrateJobReportSchema).FirstFailure.Failure
	if want := "cohere on the tree found 1 finding; the first is cohere-go/consistency-no-useless-concatenation: " +
		"joined"; failure == nil || failure.Message != want {
		test.Errorf("the first failure reads %+v, want the message %q", failure, want)
	}
}

// A finding's absolute path is read against the tree as given and with its links resolved, so each line names its
// file relative to the tree either way; a path outside the tree under a machine path is left out of the lines and
// counted in the message, and a message split across lines is said on one.
func TestASelfCheckFindingsPathIsSaidRelativeToTheTree(test *testing.T) {
	test.Parallel()
	job, _ := selfCheckRedJob(test)
	resolved, resolveError := filepath.EvalSymlinks(job.tree)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	job.selfCheckRecords = reportStream(
		cohereFinding(test, filepath.Join(resolved, "internal/x/x.go"), 3, 1, "cohere-go/unused-parameter",
			"parameter value\nis never read"),
		cohereFinding(test, loomMachinePaths[0]+"someone/elsewhere/y.go", 9, 2, "cohere-go/unused-parameter",
			"parameter other is never read"),
		cohereFinding(test, filepath.Join(job.tree, "internal/z/z.go"), 7, 4, "cohere-go/unused-parameter",
			"parameter last is never read"),
		cohereFailedSummary,
	)
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "checks", Check: "selfCheck"},
		reportFailure{File: "internal/x/x.go", Line: 3,
			Message: "(left out for holding a machine path: 1 of its lines naming where it failed)\n" +
				"cohere on the tree found 3 findings; the first is cohere-go/unused-parameter: parameter value\n" +
				"is never read"},
		[]string{
			"internal/x/x.go:3:1: cohere-go/unused-parameter: parameter value is never read",
			"internal/z/z.go:7:4: cohere-go/unused-parameter: parameter last is never read",
		},
	)
}

// A self-check of 31 findings holds the first 30 in its lines, and the account says the one it left out.
func TestASelfChecksLinesHoldThirtyFindings(test *testing.T) {
	test.Parallel()
	job, account := selfCheckRedJob(test)
	records, want := []string{}, []string{}
	for index := range reportFailureLinesMost + 1 {
		file := fmt.Sprintf("internal/p%d/p.go", index)
		records = append(records, cohereFinding(test, filepath.Join(job.tree, file), index+1, 5,
			"cohere-go/unused-parameter", "parameter value is never read"))
		if index < reportFailureLinesMost {
			want = append(want, fmt.Sprintf("%s:%d:5: cohere-go/unused-parameter: parameter value is never read",
				file, index+1))
		}
	}
	job.selfCheckRecords = reportStream(append(records, cohereFailedSummary)...)
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "checks", Check: "selfCheck"},
		reportFailure{File: "internal/p0/p.go", Line: 1,
			Message: "cohere on the tree found 31 findings; the first is cohere-go/unused-parameter: parameter " +
				"value is never read"},
		want,
	)
	if said := integrateJobAccount + "firstFailure's lines leave out the last 1 of cohere's 31 findings: the " +
		"report holds the first 30\n"; !strings.Contains(account.String(), said) {
		test.Errorf("the account doesn't say the finding left out, %q:\n%s", said, account.String())
	}
}

// A self-check refused with no finding, for a gap, says its own last lines, as it did before it named findings.
func TestASelfCheckRefusedWithNoFindingSaysItsLastLines(test *testing.T) {
	test.Parallel()
	job, _ := selfCheckRedJob(test, `{"kind":"summary","label":"","language":"Go","verdict":"pass","findings":0,`+
		`"gaps":{"unbuilt":2},"seconds":4.2}`)
	job.checkOutputs["selfCheck"] = []byte("steward: cohere on the tree being landed did not read 0, so nothing " +
		"landed:\n  .: gaps: unbuilt=2\n")
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "checks", Check: "selfCheck"},
		reportFailure{Message: "the selfCheck check of the checks step refused and named no failing test; its last " +
			"lines say why"},
		[]string{"steward: cohere on the tree being landed did not read 0, so nothing landed:",
			".: gaps: unbuilt=2"},
	)
}

// vetOutput is what go 1.27's vet printed in a tree of three packages: a package that failed to type-check, under its
// `# <import path>` line and with `vet: ` before its place, then each analyzer's finding, under no header.
const vetOutput = "# example.com/m/broken\n" +
	"vet: broken/broken.go:3:23: undefined: missing\n" +
	"other/other.go:7:26: fmt.Printf format %d has arg \"x\" of wrong type string\n" +
	"user/user.go:11:9: example.com/m/other.Range struct literal uses unkeyed fields\n" +
	"user/two.go:5:26: fmt.Printf format %s has arg 3 of wrong type int\n"

// A red vet names its first place: the package by its directory below the tree, the file, the line and vet's own
// message, and its lines every place vet named, `vet: ` dropped. An analyzer's finding alone, under no header, is read
// the same.
func TestARedVetNamesItsFirstPlace(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		output string
		want   reportFailure
		lines  []string
	}{
		{name: "a package that failed to type-check first", output: vetOutput,
			want: reportFailure{Package: "broken", File: "broken/broken.go", Line: 3, Message: "undefined: missing"},
			lines: []string{
				"broken/broken.go:3:23: undefined: missing",
				"other/other.go:7:26: fmt.Printf format %d has arg \"x\" of wrong type string",
				"user/user.go:11:9: example.com/m/other.Range struct literal uses unkeyed fields",
				"user/two.go:5:26: fmt.Printf format %s has arg 3 of wrong type int",
			}},
		{name: "an analyzer's finding at the module's root",
			output: "main.go:12:2: unreachable code\n",
			want:   reportFailure{Package: ".", File: "main.go", Line: 12, Message: "unreachable code"},
			lines:  []string{"main.go:12:2: unreachable code"}},
	} {
		var account bytes.Buffer
		job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
			failedStep:   &reportFailedStep{Step: "checks", Check: "vet"},
			checkOutputs: map[string][]byte{"vet": []byte(row.output)}, errorStream: discarded()}
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			wantFirstFailure(
				test,
				job.report(1, integrateJobReportSchema),
				reportFailedStep{Step: "checks", Check: "vet"},
				row.want,
				row.lines,
			)
		})
	}
}

// ruleCpuRedOutput is what the rule CPU budget's go test printed under -v when a rule ran past its budget, as
// TestRegisteredRuleCpuBudget fails it, at rule_budget_test.go:273.
const ruleCpuRedOutput = "=== RUN   TestRegisteredRuleCpuBudget\n" +
	"=== PAUSE TestRegisteredRuleCpuBudget\n" +
	"=== CONT  TestRegisteredRuleCpuBudget\n" +
	"    rule_budget_test.go:273: rule CPU budget exceeded: cohere-typescript/no-floating-promises 41.250ms > " +
	"25.000ms\n" +
	"--- FAIL: TestRegisteredRuleCpuBudget (3.21s)\n" +
	"FAIL\n" +
	"FAIL\t" + redsModule + "/internal/typescript_language/registry\t3.512s\n" +
	"FAIL\n"

// A red rule CPU budget names its failing test, its file and line, the message testing printed, and its package in
// failures, from the check's own go test.
func TestARedRuleCpuNamesItsFailingTest(test *testing.T) {
	test.Parallel()
	var account bytes.Buffer
	job := &integrateJobRun{tree: failuresModule(test, redsModule), account: bufio.NewWriter(&account),
		failedStep:   &reportFailedStep{Step: "checks", Check: "ruleCpu"},
		checkOutputs: map[string][]byte{"ruleCpu": []byte(ruleCpuRedOutput)}, errorStream: discarded()}
	report := job.report(1, integrateJobReportSchema)
	said := "rule_budget_test.go:273: rule CPU budget exceeded: cohere-typescript/no-floating-promises 41.250ms > " +
		"25.000ms"
	wantFirstFailure(test, report, reportFailedStep{Step: "checks", Check: "ruleCpu"},
		reportFailure{Package: redsModule + "/internal/typescript_language/registry",
			Test: "TestRegisteredRuleCpuBudget", File: "rule_budget_test.go", Line: 273, Message: said},
		[]string{said})
	if len(report.Failures) != 1 || report.Failures[0].Package != "internal/typescript_language/registry" ||
		report.Failures[0].Part != "ruleCpu" || !slices.Equal(report.Failures[0].Tests,
		[]string{"TestRegisteredRuleCpuBudget"}) {
		test.Errorf("failures read %+v, want the registry's budget test in ruleCpu", report.Failures)
	}
}

// A copy that refused names its own sentence, the last line it said, here the pin no store holds (typeScriptPinGap),
// rather than that the step named no failing test; its lines are what it said.
// Not parallel: the copy runs git on this process's own environment, which the test seals, and the step writes the
// package-wide streams.
func TestACopyRefusalNamesItsSentence(test *testing.T) {
	test.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	test.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	fixture := newIntegrateJobFixture(test)
	macMirror := filepath.Join(fixture.macMirrors, "TypeScript.git")
	fixture.git(fixture.macMirrors, "init", "-q", "--bare", macMirror)
	pin, _ := typeScriptPinMerge(test, fixture)
	mirrors := test.TempDir()
	fixture.git(mirrors, "init", "-q", "--bare", filepath.Join(mirrors, "TypeScript.git"))
	var account bytes.Buffer
	job := &integrateJobRun{repository: fixture.repository, merge: fixture.mergedOntoMain(), mirrors: mirrors,
		typeScriptStores: []string{filepath.Join(fixture.history, "TypeScript.git", "objects"),
			filepath.Join(macMirror, "objects")},
		account: bufio.NewWriter(&account), errorStream: discarded()}
	code := 0
	said := capturedTerminal(test, func() { code = job.step("copy", job.copyTree) })
	gap := job.typeScriptPinGap(pin)
	if code == 0 || !strings.Contains(gap, "is in none of the object stores") || job.copied {
		test.Fatalf("the copy exited %d, copied %t, its gap %q:\n%s", code, job.copied, gap, said)
	}
	if holdsMachinePath(gap) {
		test.Fatalf("the test's own scratch is under a machine path, so the gap is never said: %q", gap)
	}
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "copy"},
		reportFailure{Message: gap},
		[]string{cutText(stepRefusalPrefix+gap, reportTextBounds.line)},
	)
}

// A refusal sentence naming our stores, as production's pin gap does, is still said: each word holding a machine
// path reads `…/` and its last element, and the rest of the sentence is kept. The line itself, which says the paths
// whole, is left out of the lines and counted.
func TestAStepsRefusalUnderAMachinePathSaysItsSentence(test *testing.T) {
	test.Parallel()
	var account bytes.Buffer
	refusal := "the merge's TypeScript pin 892f165d78c3b7b1b38c1927f894e85e6fd0bc96 is in none of the object stores " +
		"the job's TypeScript.git borrows: %s/history/TypeScript.git/objects (missing), %s/mirrors/TypeScript.git/" +
		"objects/ (present) (cat-file: exit status 128). Loom's runner copies the pin there at the job's start " +
		"(#qt2bbyx), so this is the road's to fix and never a red of this merge"
	mirrors := loomMachinePaths[2] + "-mirrors"
	job := &integrateJobRun{account: bufio.NewWriter(&account), failedStep: &reportFailedStep{Step: "copy"},
		stepOutputs: map[string][]byte{"copy": []byte(
			"steward: the merge holds TypeScript at libraries/typescript_go\n" +
				"steward: " + fmt.Sprintf(refusal, mirrors, mirrors) + "\n")}, errorStream: discarded()}
	wantFirstFailure(test, job.report(1, integrateJobReportSchema), reportFailedStep{Step: "copy"},
		reportFailure{Message: "(left out for holding a machine path: 1 of its lines naming where it failed)\n" +
			"the merge's TypeScript pin 892f165d78c3b7b1b38c1927f894e85e6fd0bc96 " +
			"is in none of the object stores the job's TypeScript.git borrows: …/objects (missing), …/objects " +
			"(present) (cat-file: exit status 128). Loom's runner copies the pin there at the job's start " +
			"(#qt2bbyx), so this is the road's to fix and never a red of this merge"},
		[]string{"steward: the merge holds TypeScript at libraries/typescript_go"})
}

// whoseRepository is a repository whose main holds p.go, three lines, gone.go, m.go, README.md, d.go and u.go, and a
// merge onto main of a change that adds p.go's fourth line, adds q.go, deletes gone.go, moves m.go to n.go unchanged,
// rewrites README.md's last paragraph, only deletes a line of d.go and leaves u.go alone. It returns the repository and
// the merge. Its git and the job's diff read the config the test seals in this process's own
// environment, so its caller is never parallel.
func whoseRepository(test *testing.T) (string, string) {
	test.Helper()
	sealed := []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"}
	for _, variable := range sealed {
		name, value, _ := strings.Cut(variable, "=")
		test.Setenv(name, value)
	}
	repository := test.TempDir()
	git := func(arguments ...string) string {
		test.Helper()
		output, gitError := gitOutput(repository, arguments...)
		if gitError != nil {
			test.Fatal(gitError)
		}
		return output
	}
	git("init", "-q", "-b", "main")
	writeFixtureFile(test, filepath.Join(repository, "p.go"), "package p\n\nconst a = \"x\" + \"y\"\n")
	writeFixtureFile(test, filepath.Join(repository, "gone.go"), "package p\n")
	writeFixtureFile(test, filepath.Join(repository, "m.go"), "package p\n\n// m is moved whole.\nconst m = 1\n")
	writeFixtureFile(test, filepath.Join(repository, "README.md"), "# Cohere\n\nThe old words.\n")
	writeFixtureFile(test, filepath.Join(repository, "d.go"), "package p\n\n// d loses this line.\nconst d = 1\n")
	writeFixtureFile(test, filepath.Join(repository, "u.go"), "package p\n\nconst u = 1\n")
	git("add", "-A")
	git("commit", "-q", "-m", "main")
	git("switch", "-q", "-c", "change")
	writeFixtureFile(test, filepath.Join(repository, "p.go"), "package p\n\nconst a = \"x\" + \"y\"\n"+
		"const b = \"z\" + \"w\"\n")
	writeFixtureFile(test, filepath.Join(repository, "q.go"), "// Package q is new to this change.\npackage q\n")
	for _, removed := range []string{"gone.go", "m.go"} {
		if removeError := os.Remove(filepath.Join(repository, removed)); removeError != nil {
			test.Fatal(removeError)
		}
	}
	writeFixtureFile(test, filepath.Join(repository, "n.go"), "package p\n\n// m is moved whole.\nconst m = 1\n")
	writeFixtureFile(test, filepath.Join(repository, "README.md"), "# Cohere\n\nThe new words.\n")
	writeFixtureFile(test, filepath.Join(repository, "d.go"), "package p\n\nconst d = 1\n")
	git("add", "-A")
	git("commit", "-q", "-m", "change")
	return repository, git("commit-tree", "change^{tree}", "-p", "main", "-p", "change", "-m", "Merge change")
}

// whoseSelfCheckJob is a red self-check of the merge whoseRepository makes, cohere having found each of findings, a
// file and line of the tree, with the same rule and message.
func whoseSelfCheckJob(test *testing.T, message string, findings ...string) *integrateJobRun {
	test.Helper()
	repository, merge := whoseRepository(test)
	job, _ := selfCheckRedJob(test)
	job.repository, job.merge = repository, merge
	records := []string{}
	for _, finding := range findings {
		file, line, _ := strings.Cut(finding, ":")
		number, numberError := strconv.Atoi(line)
		if numberError != nil {
			test.Fatal(numberError)
		}
		records = append(records, cohereFinding(test, filepath.Join(job.tree, file), number, 11,
			"cohere-go/consistency-no-useless-concatenation", message))
	}
	job.selfCheckRecords = reportStream(append(records, cohereFailedSummary)...)
	return job
}

// whoseRule is the finding these tests plant, and whoseUnchanged the end of a line the merge didn't change.
const (
	whoseRule      = "cohere-go/consistency-no-useless-concatenation: joined"
	whoseUnchanged = " (a line this pull request didn't change)"
)

// A red self-check says whose each finding's line is: ` (this change)` on a line the merge added, in a file it changed
// or one it added, and ` (a line this pull request didn't change)` on a line main already had, in a file the merge
// moved as well, and its message says it of the first finding.
// Not parallel: the merge's diff runs git on this process's own environment, which the test seals.
func TestARedSelfCheckSaysWhoseEachLineIs(test *testing.T) {
	for _, row := range []struct {
		name     string
		findings []string
		end      string
		lines    []string
	}{
		{name: "the first on a line this change added", findings: []string{"p.go:4", "p.go:3", "q.go:1", "n.go:4"},
			end: ", on a line this pull request changed",
			lines: []string{"p.go:4:11: " + whoseRule + " (this change)", "p.go:3:11: " + whoseRule + whoseUnchanged,
				"q.go:1:11: " + whoseRule + " (this change)", "n.go:4:11: " + whoseRule + whoseUnchanged}},
		{name: "the first on a line this change left alone", findings: []string{"p.go:3", "p.go:4"},
			end:   ", on a line this pull request didn't change",
			lines: []string{"p.go:3:11: " + whoseRule + whoseUnchanged, "p.go:4:11: " + whoseRule + " (this change)"}},
	} {
		job := whoseSelfCheckJob(test, "joined", row.findings...)
		file, line, _ := strings.Cut(row.findings[0], ":")
		number, numberError := strconv.Atoi(line)
		if numberError != nil {
			test.Fatal(numberError)
		}
		// Not parallel: the parent seals git's config in this process's own environment.
		test.Run(row.name, func(test *testing.T) {
			wantFirstFailure(
				test,
				job.report(1, integrateJobReportSchema),
				reportFailedStep{Step: "checks", Check: "selfCheck"},
				reportFailure{File: file, Line: number, Message: fmt.Sprintf("cohere on the tree found %d findings; "+
					"the first is cohere-go/consistency-no-useless-concatenation: joined%s", len(row.findings),
					row.end)},
				row.lines,
			)
		})
	}
}

// A red self-check judges a finding about a file whole, cohere's `fix` and `format`, placed at 1:1 by convention, by
// its file alone, as #715's red should have read when its README.md's rewrite was refused for its formatting: the
// merge's own in a file it changed on any line, README.md's last or a file it only shortened, and a line it didn't
// change in a file it left alone or only moved. A finding of a line's own rule at the same 1:1 of a changed file still
// reads as the line it names.
// Not parallel: as TestARedSelfCheckSaysWhoseEachLineIs.
func TestARedSelfCheckSaysAWholeFileFindingIsItsFiles(test *testing.T) {
	repository, merge := whoseRepository(test)
	job, _ := selfCheckRedJob(test)
	job.repository, job.merge = repository, merge
	const rewrite = "--fix would rewrite this file: format"
	records := []string{}
	for _, finding := range []struct{ file, rule, message string }{
		{"README.md", "fix", rewrite}, {"d.go", "fix", rewrite}, {"q.go", "format", "the formatter could not check"},
		{"u.go", "fix", rewrite}, {"n.go", "fix", rewrite}, {"p.go", "fix", rewrite},
		{"p.go", "cohere-go/consistency-no-useless-concatenation", "joined"},
	} {
		records = append(records, cohereFinding(test, filepath.Join(job.tree, finding.file), 1, 1, finding.rule,
			finding.message))
	}
	job.selfCheckRecords = reportStream(append(records, cohereFailedSummary)...)
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "checks", Check: "selfCheck"},
		reportFailure{File: "README.md", Line: 1, Message: "cohere on the tree found 7 findings; the first is fix: " +
			rewrite + ", on a line this pull request changed"},
		[]string{
			"README.md:1:1: fix: " + rewrite + " (this change)",
			"d.go:1:1: fix: " + rewrite + " (this change)",
			"q.go:1:1: format: the formatter could not check (this change)",
			"u.go:1:1: fix: " + rewrite + whoseUnchanged,
			"n.go:1:1: fix: " + rewrite + whoseUnchanged,
			"p.go:1:1: fix: " + rewrite + " (this change)",
			"p.go:1:1: cohere-go/consistency-no-useless-concatenation: joined" + whoseUnchanged,
		},
	)
}

// A fill judges main's own tip and changes nothing of its own, so its lines say neither whose they are.
// Not parallel: as TestARedSelfCheckSaysWhoseEachLineIs.
func TestAFillsRedSaysNoLinesChange(test *testing.T) {
	job := whoseSelfCheckJob(test, "joined", "p.go:4")
	job.options.Fill = true
	wantFirstFailure(
		test,
		job.report(1, integrateJobReportSchema),
		reportFailedStep{Step: "checks", Check: "selfCheck"},
		reportFailure{File: "p.go", Line: 4, Message: "cohere on the tree found 1 finding; the first is " +
			"cohere-go/consistency-no-useless-concatenation: joined"},
		[]string{"p.go:4:11: cohere-go/consistency-no-useless-concatenation: joined"},
	)
}

// A line past its bound is cut in the finding's message, so it still ends saying whose it is.
// Not parallel: as TestARedSelfCheckSaysWhoseEachLineIs.
func TestALongLineKeepsWhoseItIs(test *testing.T) {
	job := whoseSelfCheckJob(test, strings.Repeat("x", 600), "p.go:4")
	lines := job.report(1, integrateJobReportSchema).FirstFailure.Lines
	if len(lines) != 1 || len(lines[0]) != reportTextBounds.line || !strings.HasSuffix(lines[0], "x (this change)") {
		test.Errorf("the long line reads %q, want it cut to %d ending (this change)", lines, reportTextBounds.line)
	}
}

// A red vet says whose each place's line is, and its message says it of the first.
// Not parallel: as TestARedSelfCheckSaysWhoseEachLineIs.
func TestARedVetSaysWhoseEachLineIs(test *testing.T) {
	repository, merge := whoseRepository(test)
	var account bytes.Buffer
	job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
		repository: repository, merge: merge, failedStep: &reportFailedStep{Step: "checks", Check: "vet"},
		checkOutputs: map[string][]byte{"vet": []byte("p.go:3:11: string concatenation of constants\n" +
			"p.go:4:11: string concatenation of constants\n")}, errorStream: discarded()}
	wantFirstFailure(test, job.report(1, integrateJobReportSchema), reportFailedStep{Step: "checks", Check: "vet"},
		reportFailure{Package: ".", File: "p.go", Line: 3,
			Message: "string concatenation of constants, on a line this pull request didn't change"},
		[]string{"p.go:3:11: string concatenation of constants (a line this pull request didn't change)",
			"p.go:4:11: string concatenation of constants (this change)"})
}
