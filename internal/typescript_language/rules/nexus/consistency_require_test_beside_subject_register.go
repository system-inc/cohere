package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-test-beside-subject, in no set: it turns on once the mirrored tests the
// census of #8ky1g33 found have moved.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is the folder rules' one: no option is read, and the run's project root is taken, so a test is judged
// only inside the project and its subject is named from the root.
func init() {
	rule.Register(rule.Registration[ProjectRootOptions]{
		Rule:     ConsistencyRequireTestBesideSubject,
		DecodeAt: decodeProjectRootOptions,
	})
}
