package structure

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers structure/consistency-require-api-hook-result-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which hooks it judges is read from their declarations, and an option to list
// them would be a list to keep adding to.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireApiHookResultName})
}
