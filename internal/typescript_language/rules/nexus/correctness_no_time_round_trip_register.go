package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-time-round-trip.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. A trip an assertion judges is told by the code itself, so no option names
// files or folders to leave out (#hx9zmfd).
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessNoTimeRoundTrip})
}
