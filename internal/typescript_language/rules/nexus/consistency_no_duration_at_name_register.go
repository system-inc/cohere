package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-no-duration-at-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. A name ending in At is a moment in every project, and an option naming exempt
// names would be an allowance Kirk's rule leaves none of (#0ady0hp).
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyNoDurationAtName})
}
