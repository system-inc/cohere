package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-enter-module-outside-entry.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is nexus/correctness-no-node-global-on-workerd's, as nexus/correctness-no-load-time-work's is: a Worker's
// main, an entry that may enter, is read from each worker's wrangler config, and every other entry from the program,
// so the rule takes no option, and an option naming a file that may enter would be an allowance by name.
func init() {
	rule.Register(rule.Registration[WorkersOptions]{
		Rule:     CorrectnessNoEnterModuleOutsideEntry,
		DecodeAt: decodeWorkersOptions,
	})
}
