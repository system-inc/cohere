package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/boundary-no-worker-translations-import.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is nexus/correctness-no-node-global-on-workerd's: it reads no option and takes the run's workers and
// project root, so a bare severity is how the rule is turned on, and which files it judges is read from each
// worker's wrangler config.
func init() {
	rule.Register(rule.Registration[WorkersOptions]{
		Rule:     BoundaryNoWorkerTranslationsImport,
		DecodeAt: decodeWorkersOptions,
	})
}
