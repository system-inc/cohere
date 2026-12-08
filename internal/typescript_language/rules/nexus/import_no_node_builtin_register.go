package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/import-no-node-builtin.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which programs it judges is read from the program, and an option to allow a
// module or exempt a folder would be an allowance; an import nexus can't yet replace carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ImportNoNodeBuiltin})
}
