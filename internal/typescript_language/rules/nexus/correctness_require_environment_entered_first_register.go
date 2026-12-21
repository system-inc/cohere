package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-require-environment-entered-first.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is nexus/correctness-no-node-global-on-workerd's: it reads no option and takes the run's workers and
// project root, so a bare severity is how the rule is turned on, and a Worker's main, an entry it judges, is read from
// each worker's wrangler config. Every Next entry is read from Next's grammar for its name and where it sits, and an
// option naming a file to leave would be an allowance by name, which the rule takes none of.
func init() {
	rule.Register(rule.Registration[WorkersOptions]{
		Rule:     CorrectnessRequireEnvironmentEnteredFirst,
		DecodeAt: decodeWorkersOptions,
	})
}
