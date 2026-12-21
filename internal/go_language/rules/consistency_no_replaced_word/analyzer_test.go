package consistency_no_replaced_word_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_replaced_word"
	"github.com/system-inc/cohere/policy"
)

// The registry's entry is well formed and its name fits our naming scheme, so the rule reaches a finding line as a
// name a reader can look up.
func TestRuleIsAWellFormedOwnRule(test *testing.T) {
	test.Parallel()
	if validateError := consistency_no_replaced_word.Rule.Validate(); validateError != nil {
		test.Fatal(validateError)
	}
	_, parseError := policy.Naming.ParseRuleName("cohere-go", "consistency-no-replaced-word")
	if parseError != nil {
		test.Fatal(parseError)
	}
}

// No entry of policy/ReplacedWords.json names Go, so every fixture reads clean, and analysistest fails on a finding no
// want expects. The doors fixture says door in every kind of declaration, a constant, a variable, a type and its
// field, an interface's method and a method of ours, a function, its parameter and its result, a type parameter, a
// local and a type switch's binding, in the file door_count.go's name and in comments' prose, and doorbell is a
// package named on it: door is an ordinary word of ours (#k5aqqjd). The allowed fixture holds fetch, orm and drizzle,
// TypeScript's replaced words alone, and the generated and third_party fixtures hold file names that are not the
// project's.
func TestAnalyzer(test *testing.T) {
	test.Parallel()
	analysistest.Run(
		errorsOnly{test},
		analysistest.TestData(),
		consistency_no_replaced_word.Analyzer,
		"doors",
		"doorbell",
		"allowed",
		"generated",
		"third_party/library",
	)
}

// errorsOnly hands analysistest.Run a reporter that isn't a testing.TB. Given a testing.TB, Run first proves the go
// command works by building a throwaway program, and a runner of prebuilt test binaries refuses a test that builds.
// Loading the fixtures needs only go list.
type errorsOnly struct{ test *testing.T }

func (reporter errorsOnly) Errorf(format string, arguments ...any) {
	reporter.test.Helper()
	reporter.test.Errorf(format, arguments...)
}
