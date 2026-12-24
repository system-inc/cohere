package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-no-interface-prefix.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. A name that has the prefix's letters and is right as it is opens with a brand,
// and joins policy/Brands.json for every project at once (#hg1x8sk).
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyNoInterfacePrefix})
}
