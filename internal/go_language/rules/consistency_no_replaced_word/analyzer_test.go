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

// The flagged fixtures carry a // want on every kind of declaration that says `door` where it opens a word: a constant,
// a variable, a type and its field, an interface's method and a method of ours, a function, its parameter and its
// result, a type parameter, a local and a type switch's binding, the file `door_count.go` at its start, and
// `doorbell`'s package name, once, at its first file's clause. The comments fixture holds `door` in a comment's prose,
// a // line, a block comment and a parenthesized aside, each reported at the token, and quoted grammar, a code block, a
// directive, an example's output, a generated file's marker and words only holding `door`'s letters, which are not.
// analysistest fails on a finding no want expects as much as on a want nothing found, so the allowed fixture proves the
// rule stays quiet on words ending on `door`'s letters, on DoorDash's spellings, on capitals, on a string value, on an
// import's name, a use, an embedded field, a method an interface of another package fixes, a re-export, a //go:linkname
// name and an example; and the generated and third_party fixtures, on file names that are not the project's.
func TestAnalyzer(test *testing.T) {
	test.Parallel()
	analysistest.Run(
		errorsOnly{test},
		analysistest.TestData(),
		consistency_no_replaced_word.Analyzer,
		"flagged",
		"doorbell",
		"comments",
		"marked",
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
