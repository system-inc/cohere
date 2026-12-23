package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule stopped on a file when its types ran out is no bug of cohere's, so the run says what happened and what a
// person can do. Any other cause keeps a crash's words.
func TestARuleWhoseTypesRanOutIsNotCalledACrash(test *testing.T) {
	test.Parallel()
	stopped := runCrash{Path: "a.ts", Rule: "adamic/no-example", Cause: rule.ErrorTypesRanOut.Error()}.message()
	for _, want := range []string{
		"cohere stopped its rule adamic/no-example on this file: " + rule.ErrorTypesRanOut.Error(),
		"The rule's verdict on this file is missing, and the file's other rules ran.",
		"give a step of it a type of its own",
	} {
		if !strings.Contains(stopped, want) {
			test.Errorf("the run doesn't say %q of it:\n%s", want, stopped)
		}
	}
	if strings.Contains(stopped, "bug in cohere") {
		test.Errorf("the run calls a type that costs too much a bug in cohere:\n%s", stopped)
	}
	crashed := runCrash{Path: "a.ts", Rule: "adamic/no-example", Cause: "index out of range"}.message()
	if !strings.Contains(crashed, "crashed on this file (index out of range). This is a bug in cohere") {
		test.Errorf("a panic lost its words:\n%s", crashed)
	}
}
