package program

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A blanket directive is dead only where every rule that ran completed: a crashed rule, or one run to be measured
// alone, may be the one it silences, so a walk that left the blanket verdict to another still holds it live.
func TestADirectiveVerdictIsCompleteOnlyWhereEveryRuleCompleted(test *testing.T) {
	test.Parallel()
	ran := []rule.Entry{{Traits: rule.Traits{Name: "first"}}, {Traits: rule.Traits{Name: "second"}}}
	if !directivesComplete(ran, nil, nil) {
		test.Error("a walk where every rule completed is incomplete")
	}
	if directivesComplete(ran, nil, []RuleCrash{{RuleName: "second"}}) {
		test.Error("a walk where a rule crashed is complete")
	}
	if directivesComplete(ran, map[string]bool{"first": true}, nil) {
		test.Error("a walk where a rule was only measured is complete")
	}
}
