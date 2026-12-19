package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-api-function-export-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. What is an API function is read from the program's Nexus, and an option to
// allow another name would be an allowance; an export that must keep its name carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireApiFunctionExportName})
}
