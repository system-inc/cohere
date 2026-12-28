package base

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers base/consistency-no-hand-compared-caller.
//
// A file of its own rather than a line in a shared register.go, so two authors landing at once touch nothing in
// common. It takes no option: what the rule needs to know, the project's access tables and Base's declarations say.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyNoHandComparedCaller})
}
