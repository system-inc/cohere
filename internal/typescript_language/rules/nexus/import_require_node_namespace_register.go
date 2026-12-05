package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/import-require-node-namespace.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing
// at once touch nothing in common.
//
// The decoder reads everyNodeImport. A bare severity reads no options, and the rule then keeps the
// reading it has always had.
func init() {
	rule.Register(rule.Registration[ImportRequireNodeNamespaceOptions]{
		Rule:   ImportRequireNodeNamespace,
		Decode: rule.DecodeOptionsInto[ImportRequireNodeNamespaceOptions](),
	})
}
