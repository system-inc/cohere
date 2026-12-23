package program

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// One pattern holding a comma and two patterns either side of it are different overrides, and a finding naming one
// names words the other's doesn't, so their lines of RulesWeakenedSomewhere differ, and so does the findings key that
// holds them (#r1wsj43). Joined by a bare comma, the two read as one line. A tab moved from one field into the next
// is kept apart the same way, and a rule off somewhere never reads as one that only warns there (#pkjhz78).
func TestARuleWeakenedLineKeepsEachPartWhole(test *testing.T) {
	test.Parallel()
	for _, pair := range []struct {
		name          string
		first, second rule.RuleWeakened
	}{
		{"a pattern holding a comma",
			rule.RuleWeakened{File: "a.ts", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a,b"}},
			rule.RuleWeakened{File: "a.ts", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a", "b"}}},
		{"a tab moved between the file and the override's file",
			rule.RuleWeakened{File: "a\tb", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a"}},
			rule.RuleWeakened{File: "a", OverrideIn: "b\tCohere.ts", OverrideFiles: []string{"a"}}},
		{"off and a warning in the same place",
			rule.RuleWeakened{File: "a.ts", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a"}},
			rule.RuleWeakened{File: "a.ts", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a"}, Warns: true}},
	} {
		if first, second := ruleWeakenedLine("guard", pair.first), ruleWeakenedLine(
			"guard",
			pair.second,
		); first == second {
			test.Errorf("%s: %+v and %+v read as one line, %q", pair.name, pair.first, pair.second, first)
		}
	}
}
