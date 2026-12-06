package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-assert-reason.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is the folder rules' one: no option is read, and the run's project root is taken, so a `tests` folder
// is read below it.
func init() {
	rule.Register(rule.Registration[ProjectRootOptions]{
		Rule:     ConsistencyRequireAssertReason,
		DecodeAt: decodeProjectRootOptions,
	})
}
