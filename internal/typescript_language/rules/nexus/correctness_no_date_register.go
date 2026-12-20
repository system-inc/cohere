package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-date.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Its homes, its edges and the programs it judges are read from the program,
// and an option to allow a Date somewhere would be an allowance, which time leaves none of (#p1jwj29).
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessNoDate})
}
