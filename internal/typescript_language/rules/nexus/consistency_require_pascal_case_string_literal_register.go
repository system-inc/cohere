package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-pascal-case-string-literal.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing
// at once touch nothing in common.
//
// No decoder: the rule takes no options. A spelling someone outside the project decides is declared in an
// External type, which the rule already leaves alone, so an option listing exempt values would be a second
// way to say the same thing.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequirePascalCaseStringLiteral})
}
