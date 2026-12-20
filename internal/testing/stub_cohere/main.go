// Command stub_cohere is the cohere binary on stub rules, for tests that start cohere as a child and judge the driver,
// not a rule: the catalog's names resolve and settings read as they do in cohere, and no rule reports a finding or
// makes a fix. It links no rule package, so a change to a rule does not rebuild it, and the tests that start it do not
// rerun for one.
package main

import (
	"github.com/system-inc/cohere/internal/process_boundary"
	"github.com/system-inc/cohere/internal/typescript_language/stub_rules"
)

// init registers the stubs, as every_rule's packages register the real rules in theirs, so main is the same one call
// as command/cohere's and the catalog is whole before the process boundary reads anything.
func init() {
	stub_rules.Register()
}

// main hands the process to process_boundary, as command/cohere's does.
func main() {
	process_boundary.Run()
}
