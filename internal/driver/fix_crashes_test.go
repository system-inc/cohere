package driver

import (
	"bufio"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// noCrash fails the test when a rule it relints with crashes, for the tests that plant none.
func noCrash(test *testing.T) func(crash program.RuleCrash) {
	test.Helper()
	return func(crash program.RuleCrash) {
		test.Errorf("%s crashed on %s: %v", crash.RuleName, crash.FileName, crash.Cause)
	}
}

// The end of a run names each crash of the fix phase once, counts a file nothing checked apart from a rule that
// crashed, and leaves a crash on a file as found to lint wherever lint ran (#51yf0eg).
func TestTheRunsEndNamesTheCrashesLintDidNot(test *testing.T) {
	test.Parallel()
	asFound := runCrash{Path: "/a.ts", Rule: "one", Cause: "boom"}
	asFixed := runCrash{Path: "/a.ts", Rule: "one", Cause: "boom", Fixing: true}
	elsewhere := runCrash{Path: "/b.ts", Rule: "one", Cause: "boom", Fixing: true}
	wholeFile := runCrash{Path: "/c.ts", Cause: "boom"}
	format := runCrash{Path: "/a.ts", Rule: formatterRuleName, Cause: "boom", Formatting: true}
	for _, testCase := range []struct {
		name    string
		crashes []runCrash
		// lint is what became of the lint phase, and linted the crashes it named.
		lint   phaseOutcome
		linted []runCrash
		named  int
		files  int
		rules  int
		unread string
		// sentence is what the run says it fell short of.
		sentence string
	}{
		{"none", nil, outcomeSkipped, nil, 0, 0, 0, "", ""},
		{"on a file as found", []runCrash{asFound}, outcomeSkipped, nil, 1, 0, 1,
			"1 rule crash left a file's verdict missing", namedRuleGapsSentence},
		{"where lint was never reached", []runCrash{asFound}, outcomeNotReached, nil, 1, 0, 1,
			"1 rule crash left a file's verdict missing", namedRuleGapsSentence},
		{"as found and as fixed", []runCrash{asFound, asFixed}, outcomeSkipped, nil, 1, 0, 1,
			"1 rule crash left a file's verdict missing", namedRuleGapsSentence},
		{"as fixed", []runCrash{asFixed}, outcomeSkipped, nil, 1, 0, 1, "1 rule crash while fixing",
			namedRuleGapsSentence},
		{"one of each", []runCrash{asFound, elsewhere}, outcomeSkipped, nil, 2, 0, 2, "2 rule crashes",
			namedRuleGapsSentence},
		{"a whole file", []runCrash{wholeFile}, outcomeSkipped, nil, 1, 1, 0, "", namedGapsSentence},
		{"a whole file and a rule", []runCrash{wholeFile, asFound}, outcomeSkipped, nil, 2, 1, 1,
			"1 rule crash left a file's verdict missing", namedGapsSentence},
		{"as found, where lint ran and met none", []runCrash{asFound, wholeFile}, outcomeRan, nil, 0, 0, 0, "", ""},
		{"as found, where lint took the walk", []runCrash{asFound}, outcomeReused, []runCrash{asFound}, 0, 0, 1,
			"1 rule crash left a file's verdict missing", namedRuleGapsSentence},
		{"as found, where lint took the walk and left the file to its runtime", []runCrash{asFound}, outcomeReused, nil,
			0, 0, 0, "", ""},
		{"the formatter's, where lint ran", []runCrash{format}, outcomeRan, nil, 1, 0, 1,
			"1 file the formatter failed on", namedFormatGapsSentence},
		{"the formatter's, where lint took the walk", []runCrash{format}, outcomeReused, nil, 1, 0, 1,
			"1 file the formatter failed on", namedFormatGapsSentence},
		{"the formatter's and a rule's on one file", []runCrash{asFound, format}, outcomeSkipped, nil, 2, 0, 2,
			"1 rule crash left a file's verdict missing, 1 file the formatter failed on", namedRuleGapsSentence},
		{"the formatter's and a whole file", []runCrash{wholeFile, format}, outcomeSkipped, nil, 2, 1, 1,
			"1 file the formatter failed on", namedGapsSentence},
		{"the formatter's, beside one lint named", []runCrash{format}, outcomeRan, []runCrash{asFound}, 1, 0, 2,
			"1 rule crash left a file's verdict missing, 1 file the formatter failed on", namedRuleGapsSentence},
		{"as fixed, beside one lint named", []runCrash{elsewhere}, outcomeRan, []runCrash{asFound}, 1, 0, 2,
			"2 rule crashes", namedRuleGapsSentence},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			invocation := &cohereInvocation{streams: newRunStreams(nil, nil, nil), fixCrashes: testCase.crashes}
			invocation.output.Mode = outputJson
			report := &pipelineReport{invocation: invocation}
			report.record(phaseLint, testCase.lint, 0, "")
			gaps := &invocation.summary.Gaps
			if len(testCase.linted) > 0 {
				gaps.Crashes, gaps.RuleCrashes = testCase.linted, len(testCase.linted)
				gaps.Unread = missingVerdicts(len(testCase.linted))
				report.incompleteBeyondPhases = namedRuleGapsSentence
			}
			var written strings.Builder
			out := bufio.NewWriter(&written)
			nameFixCrashes(invocation, report, out)
			flushStream(test, out)
			if named := strings.Count(written.String(), `"kind":"crash"`); named != testCase.named {
				test.Errorf("%d crashes named, want %d:\n%s", named, testCase.named, written.String())
			}
			if gaps.CrashedFiles != testCase.files || gaps.RuleCrashes != testCase.rules ||
				len(gaps.Crashes) != testCase.files+testCase.rules {
				test.Errorf("%d files and %d rules crashed, %d listed, want %d and %d", gaps.CrashedFiles,
					gaps.RuleCrashes, len(gaps.Crashes), testCase.files, testCase.rules)
			}
			if gaps.Unread != testCase.unread || report.incompleteBeyondPhases != testCase.sentence {
				test.Errorf("the run says %q and %q, want %q and %q", gaps.Unread, report.incompleteBeyondPhases,
					testCase.unread, testCase.sentence)
			}
		})
	}
}
