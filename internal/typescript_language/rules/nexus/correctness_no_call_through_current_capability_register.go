package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-call-through-current-capability.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which functions it judges and where each is its own module's are read from
// the program, and an option to allow a call through one elsewhere would be an allowance; a call that must stay
// carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessNoCallThroughCurrentCapability})
}
