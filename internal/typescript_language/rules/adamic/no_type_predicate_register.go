package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-type-predicate. No decoder: which predicates a body proves is stage 0's proof,
// not a setting.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoTypePredicate})
}
