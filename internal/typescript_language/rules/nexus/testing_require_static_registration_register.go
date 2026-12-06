package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/testing-require-static-registration.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. What it holds is what a per-case cache needs of every test file, so there is
// nothing for a configuration to tune.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: TestingRequireStaticRegistration})
}
