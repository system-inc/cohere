// Command stub_cohere is the cohere binary on stub rules, for tests that start cohere as a child and judge the driver,
// not a rule: the catalog's names resolve and settings read as they do in cohere, and no rule reports a finding or
// makes a fix. It links no rule package, so a change to a rule does not rebuild it, and the tests that start it do not
// rerun for one.
package main

import (
	"github.com/system-inc/cohere/internal/process_boundary"
	"github.com/system-inc/cohere/internal/typescript_language/stub_rules"
)

// main registers the stubs and hands the process to process_boundary.
func main() {
	stub_rules.Register()
	process_boundary.Run()
}
