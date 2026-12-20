package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-sorted-named-imports, off in the style set until steward's run of its fix
// over ahra, Structure and Nexus lands (#5ych8bq).
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. One order for every list is the point, and an option choosing another would
// be a second order of ours.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireSortedNamedImports})
}
