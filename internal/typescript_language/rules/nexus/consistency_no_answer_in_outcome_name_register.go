package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-no-answer-in-outcome-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which types are a request's outcome is said by the types themselves, and an
// option naming some would be the list the marker exists to replace.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyNoAnswerInOutcomeName})
}
