package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-api-key-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. What an Api is and what each key holds are read from the program's Nexus, and
// an option to allow a word would be a list to keep adding to; a key that must keep its name carries a reasoned
// disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireApiKeyName})
}
