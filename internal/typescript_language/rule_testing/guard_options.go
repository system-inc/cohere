package rule_testing

import (
	"fmt"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// GuardOptions is the options a fixture's guards run with, as the rule under test asks for them through
// rule.RuleOptionsFor: each guard by its name, bound to its options as rule.Bind or a registered rule's own decoder
// (rule.Entry.Bind) binds it. A guard on for a bare severity is bound with none.
type GuardOptions map[string]rule.Bound

// boundOf is ruleName as the fixture bound it. A guard that is on and that the fixture gave no options panics, for the
// reason Guards.settingOf does: a fixture says everything its rule asks.
func (options GuardOptions) boundOf(ruleName string) rule.Bound {
	bound, given := options[ruleName]
	if !given {
		// Invariant: a fixture binds every guard its rule asks the options of, so a missing one is the fixture's
		// mistake, and the panic fails the test that ran it.
		panic(fmt.Sprintf("the rule asked which options %q runs with, which the fixture's GuardOptions do not say",
			ruleName))
	}
	return bound
}
