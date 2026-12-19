//go:build !cohere_rules

package driver

import "github.com/system-inc/cohere/internal/typescript_language/stub_rules"

// Registers a stub for every TypeScript rule, in place of the rules: the tests of this binary need the catalog's names
// to resolve, and judge no file by a rule's own code, so a change to a rule does not rerun them. A test that needs a
// rule's findings, fixes or settings is built with the cohere_rules tag instead (rules_linked_test.go), and
// internal/typescript_language/registry holds the table to the real catalog.
func init() {
	stub_rules.Register()
}
