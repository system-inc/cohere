package driver

import (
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
