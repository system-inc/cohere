package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-boolean-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. An option bag is told by its type's own name, as Kirk ruled, and an option
// naming more bags or exempt names would be the allowance the ruling declined.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireBooleanName})
}
