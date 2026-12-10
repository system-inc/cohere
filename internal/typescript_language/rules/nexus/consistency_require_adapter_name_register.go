package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-adapter-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which interfaces are adapter interfaces is read from their names, and an
// option to allow another name would be an allowance; an adapter that must keep its name carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireAdapterName})
}
