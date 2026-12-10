package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-require-environment-variable.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its one option names what the project's build does, the names it replaces with literals, each refused at load
// unless it is an environment variable name, and a bare severity leaves it empty. Which programs it judges is read
// from the program, and an option to allow a read or exempt a folder would be an allowance; a read that must stay
// carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[CorrectnessRequireEnvironmentVariableOptions]{
		Rule:   CorrectnessRequireEnvironmentVariable,
		Decode: decodeCorrectnessRequireEnvironmentVariableOptions,
	})
}
