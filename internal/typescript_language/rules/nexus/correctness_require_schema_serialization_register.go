package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-require-schema-serialization.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which programs it judges is read from the program, and an option to allow a
// crossing or exempt a folder would be an allowance; a crossing that must stay carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessRequireSchemaSerialization})
}
