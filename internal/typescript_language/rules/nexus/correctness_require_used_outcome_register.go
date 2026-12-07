package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-require-used-outcome.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing
// at once touch nothing in common.
//
// No decoder: the rule takes no options. An outcome is read from its type, so there is no list of
// types to configure, and an option exempting some would be a `void` that says nothing about why.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessRequireUsedOutcome})
}
