package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-schema-field-by-reference.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Which builders, merges and forms it reads is read from the program's Nexus
// and Structure, and an option to allow a field built in place would be an allowance; a field that must be built
// where it stands carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireSchemaFieldByReference})
}
