package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-undeclared-component-key.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which keys a component takes is said by the component's own type.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessNoUndeclaredComponentKey})
}
