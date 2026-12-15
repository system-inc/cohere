package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-no-uppercase-initialism.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is the folder rules' one: no option is read, and the run's project root is taken, so a file's name is
// judged only inside the project and under no folder of someone else's. Without a root the rule still judges every
// declared name.
func init() {
	rule.Register(rule.Registration[ProjectRootOptions]{
		Rule:     ConsistencyNoUppercaseInitialism,
		DecodeAt: decodeProjectRootOptions,
	})
}
