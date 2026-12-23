//go:build unix

// The stand-in Go child here is a /bin/sh script, as go_language_test.go's are, so the file builds on Unix.

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

// The footer names the first places whose findings don't add up and counts the findings of the rest, those lost apart
// from those counted twice, and says nothing of a run whose every finding is accounted for.
func TestTheFooterNamesTheFirstFindingsLost(test *testing.T) {
	test.Parallel()
	place := func(rule string, file string, count int) contract.UnaccountedFindings {
		return contract.UnaccountedFindings{Rule: "cohere-go/" + rule, File: "/project/deep/" + file, Count: count}
	}
	for _, each := range []struct {
		unaccounted []contract.UnaccountedFindings
		want        string
	}{
		{nil, ""},
		{[]contract.UnaccountedFindings{place("asmdecl", "a_arm64.s", 1)},
			"1 finding lost: cohere-go/asmdecl in a_arm64.s"},
		{[]contract.UnaccountedFindings{place("asmdecl", "a_arm64.s", 2), place("printf", "b.go", 1),
			place("nilness", "c.go", 1), place("nilness", "d.go", 3)},
			"7 findings lost: cohere-go/asmdecl in a_arm64.s (2), cohere-go/printf in b.go and 4 more"},
		{[]contract.UnaccountedFindings{place("asmdecl", "a_arm64.s", 1), place("printf", "b.go", -1)},
			"1 finding lost: cohere-go/asmdecl in a_arm64.s | 1 finding counted twice: cohere-go/printf in b.go"},
	} {
		if said := strings.Join(findingsLostSegments(each.unaccounted), " | "); said != each.want {
			test.Errorf("%+v reads %q, want %q", each.unaccounted, said, each.want)
		}
	}
}

// A run whose account can't place a finding fails: the footer, a root's combined one too, names the first of them, the
// account every one by its whole path, `--json` lists them, and the run cache never records it. One that calls itself
// complete beside them is refused.
//
// Not parallel: it drives check runs through contractRun, whose record acceptors set testInvocation's summary.
func TestARunThatLostAFindingFailsAndNamesIt(test *testing.T) {
	restorePackageStateAfter(test)
	lines := contractFixture(test, "GoFindingsLost.jsonl")
	lost := "⚠ 4 findings lost: cohere-go/asmdecl in a_arm64.s (2), cohere-go/printf in b.go and 1 more"

	testInvocation.output, testInvocation.summary = outputSettings{Mode: outputVerbose}, runSummary{}
	out, exitCode, runError := runFakeGoChild(test, printedRecords(test, strings.Join(lines, "\n"))+"\nexit 1")
	if runError != nil || exitCode != 1 {
		test.Fatalf("exit %d, err %v, want 1 and no refusal\n%s", exitCode, runError, out)
	}
	summary := testInvocation.summary
	if !summary.failed() || len(summary.Gaps.FindingsUnaccounted) != 3 || summary.Gaps.NoFindingsAccount {
		test.Errorf("the summary's gaps are %+v and failed is %t, want three places and a failure", summary.Gaps,
			summary.failed())
	}
	if said := footer(summary, plain, footerOptions{}); !strings.Contains(said, lost) || strings.Contains(said, "✓") {
		test.Errorf("the footer reads %q, want it failed and saying %q", said, lost)
	}
	combined := combinedFooter([]projectRun{{label: "api", summary: &projectSummary{Summary: summary}, exitCode: 1}},
		overallFacts{}, 0, plain)
	if !strings.Contains(combined, lost+" (api)") || strings.Contains(combined, "✓") {
		test.Errorf("the combined footer reads %q, want it failed and saying %q", combined, lost+" (api)")
	}
	for _, named := range []string{
		"lost 2 findings of cohere-go/asmdecl in /project/a_arm64.s",
		"lost 1 finding of cohere-go/printf in /project/b.go",
		"lost 1 finding of cohere-go/nilness in /project/c.go",
	} {
		if !strings.Contains(out, named) {
			test.Errorf("the account does not say %q:\n%s", named, out)
		}
	}

	complete := strings.Replace(strings.Join(lines, "\n"), `"complete":false,"exitCode":1`,
		`"complete":true,"exitCode":0`, 1)
	testInvocation.summary = runSummary{}
	out, exitCode, runError = runFakeGoChild(test, printedRecords(test, complete)+"\nexit 0")
	if runError == nil || !strings.Contains(runError.Error(), "calls the run complete, and its findings account has") {
		test.Errorf("exit %d, err %v, want the stream refused for calling itself complete\n%s", exitCode, runError, out)
	}
}

// A Go run that linted and gave no account of its findings fails, whatever it calls itself, says there is none, and is
// never recorded, while one whose lint phase did not run has none to give and passes.
//
// Not parallel: it drives check runs through contractRun, whose record acceptors set testInvocation's summary.
func TestAGoRunWithNoFindingsAccountFails(test *testing.T) {
	restorePackageStateAfter(test)
	const account = `,"findingsAccount":{"made":0,"taken":0,"printed":0,"dropped":{}}`
	clean := strings.Join(contractFixture(test, "GoClean.jsonl"), "\n")
	silent := strings.Replace(clean, account, "", 1)
	if silent == clean {
		test.Fatal("GoClean.jsonl holds no account to leave out")
	}
	testInvocation.output, testInvocation.summary = outputSettings{Mode: outputVerbose}, runSummary{}
	out, exitCode, runError := runFakeGoChild(test, printedRecords(test, silent)+"\nexit 0")
	if runError != nil || exitCode != 1 {
		test.Fatalf("exit %d, err %v, want the run failed and not refused\n%s", exitCode, runError, out)
	}
	summary := testInvocation.summary
	if !summary.failed() || !summary.Gaps.NoFindingsAccount {
		test.Errorf("the summary's gaps are %+v and failed is %t, want no account and a failure", summary.Gaps,
			summary.failed())
	}
	said := footer(summary, plain, footerOptions{})
	if !strings.Contains(said, "⚠ no account of what became of the findings") || strings.Contains(said, "✓") {
		test.Errorf("the footer reads %q, want it failed and saying there is no account", said)
	}

	testInvocation.summary = runSummary{}
	out, exitCode, runError = runFakeGoChild(test, printedRecords(test, clean)+"\nexit 0")
	if runError != nil || exitCode != 0 || testInvocation.summary.failed() {
		test.Errorf("the run that gave one exits %d, err %v\n%s", exitCode, runError, out)
	}

	complete := true
	language := goLanguage("module")
	for _, each := range []struct {
		name     string
		run      *contractRun
		recorded bool
	}{
		{"linted with no account", &contractRun{language: language, linted: true}, false},
		{"linted with one that adds up",
			&contractRun{language: language, linted: true, findingsAccount: &contract.FindingsAccount{}}, true},
		{"never linted", &contractRun{language: language}, true},
		{"a Swift run", &contractRun{language: swiftLanguage, linted: true}, true},
	} {
		each.run.summary = &contractSummaryRecord{Complete: &complete}
		if reason := contractRunUnrecordable(each.run, 0); (reason == "") != each.recorded {
			test.Errorf("%s: the run cache's refusal is %q, want it recorded: %t", each.name, reason, each.recorded)
		}
	}
}

// An account that contradicts itself, or the lint record it came in, is refused as any count stated twice is.
//
// Not parallel: it renders check runs through contractRun, whose record acceptors set testInvocation's summary.
func TestAFindingsAccountThatContradictsItselfIsRefused(test *testing.T) {
	restorePackageStateAfter(test)
	clean := strings.Join(contractFixture(test, "GoClean.jsonl"), "\n")
	for _, each := range []struct{ account, refusal string }{
		{`{"made":1,"taken":0,"printed":0,"dropped":{}}`, "has 1 findings made and taken, and accounts for 0"},
		{`{"made":1,"taken":0,"printed":1,"dropped":{}}`, "counts 0 findings, and its findings account printed 1"},
		{`{"made":0,"taken":0,"printed":0,"dropped":{},` +
			`"unaccounted":[{"rule":"cohere-go/x","file":"/a.go","count":0}]}`,
			"names cohere-go/x in /a.go as unaccounted by none"},
	} {
		stream := strings.Replace(clean, `{"made":0,"taken":0,"printed":0,"dropped":{}}`, each.account, 1)
		_, refusalError := acceptGoStream(test, contractModeCheck, strings.Split(stream, "\n"))
		if refusalError == nil || !strings.Contains(refusalError.Error(), each.refusal) {
			test.Errorf("the account %s was met with %v, want a refusal saying %q", each.account, refusalError,
				each.refusal)
		}
	}
}
