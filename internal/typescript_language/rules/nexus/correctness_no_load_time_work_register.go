package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-load-time-work.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is nexus/correctness-no-node-global-on-workerd's: it reads no option and takes the run's workers and
// project root, so a bare severity is how the rule is turned on, and a worker's `main`, an entry the rule leaves, is
// read from each worker's wrangler config. Every other entry is read from the program and the project's package.json
// files, and an option naming a file to leave would be an allowance by name, which the rule takes none of (#kxbck69).
func init() {
	rule.Register(rule.Registration[WorkersOptions]{
		Rule:     CorrectnessNoLoadTimeWork,
		DecodeAt: decodeWorkersOptions,
	})
}
