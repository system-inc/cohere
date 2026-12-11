package go_language

import "github.com/system-inc/cohere/internal/go_language/rules"

// RuleNames are the names a go block's settings may give a rule: every registered rule's and the pipeline's own
// (pipelineRuleNames), the list cohere-go's settings refuse any other name against. The declaration a project's
// Cohere.ts satisfies names them, so a misspelled Go rule is a type error where it is written and a real one never is.
func RuleNames() []string {
	return knownRuleNames(rules.All())
}
