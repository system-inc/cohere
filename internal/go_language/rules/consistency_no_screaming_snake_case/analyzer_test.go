package consistency_no_screaming_snake_case_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_screaming_snake_case"
	"github.com/system-inc/cohere/policy"
)

// The registry's entry is well formed and its name fits the house scheme, so the rule reaches a finding line as a
// name a reader can look up.
func TestRuleIsAWellFormedHouseRule(test *testing.T) {
	test.Parallel()
	if validateError := consistency_no_screaming_snake_case.Rule.Validate(); validateError != nil {
		test.Fatal(validateError)
	}
	_, parseError := policy.Naming.ParseRuleName("cohere-go", "consistency-no-screaming-snake-case")
	if parseError != nil {
		test.Fatal(parseError)
	}
}

// The flagged fixtures carry a // want on every declared name with an underscore in it, of every kind a name is
// declared as, and on every local value that opens with a capital, with the suggestion each must offer. analysistest
// fails on a finding no want expects as much as on a want nothing found, so the allowed and lookalike fixtures prove
// the rule stays quiet on MixedCaps names, lowerCamel locals and local types, the blank identifier, uses of another
// package's snake-case names, test and example grammar, directive names, constants named exactly as the syscall or
// golang.org/x/sys constant they mirror, names read from an external key spelled exactly as they are, and names with
// no MixedCaps form.
func TestAnalyzer(test *testing.T) {
	test.Parallel()
	analysistest.Run(
		errorsOnly{test},
		analysistest.TestData(),
		consistency_no_screaming_snake_case.Analyzer,
		"flagged",
		"allowed",
		"lookalike",
	)
}

// A package-level alias, constant or variable that re-exports another package's object under that object's own name
// spells a name chosen where the object is declared (re_export), so it is left here and judged there. reexports
// hands on reexported's HTTP_CLIENT, MAX_RETRIES and DEFAULT_HOST, two of the standard library's from os and unicode,
// which are no system packages, and the unix stand-in's Stat_t, and stays quiet on each; reexported, which is ours,
// carries the want for each of its names at its own declaration, so the finding moves there and is reported once. A
// re-export under another spelling, through a conversion or a call, or inside a function names something of its own
// and stays a finding, and so does a name whose value is another name of a spec. A variable handing on a function
// under its own name and a generic alias passing its own parameters straight through are re-exports too, and a
// generic alias that swaps, fixes or drops an argument stays a finding. The system constants' own case, which reads a
// conversion and a comparison, is TestAnalyzer's allowed/system.go, unchanged beside it.
func TestAReExportIsJudgedWhereItsObjectIsDeclared(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_screaming_snake_case.Analyzer,
		"reexports", "reexported")
}

// errorsOnly hands analysistest.Run a reporter that isn't a testing.TB. Given a testing.TB, Run first proves the go
// command works by building a throwaway program, and a runner of prebuilt test binaries refuses a test that builds.
// Loading the fixtures needs only go list.
type errorsOnly struct{ test *testing.T }

func (reporter errorsOnly) Errorf(format string, arguments ...any) {
	reporter.test.Helper()
	reporter.test.Errorf(format, arguments...)
}
