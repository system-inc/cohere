package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-test-material-in-tests-folder, in no set: it turns on once the folders the
// census of #8ky1g33 found have moved.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder reads no option, and takes the run's project root, so only the folders inside the project are judged,
// and the project's kind, so a single file of test support is judged only in an application.
func init() {
	rule.Register(rule.Registration[TestMaterialOptions]{
		Rule:     ConsistencyRequireTestMaterialInTestsFolder,
		DecodeAt: decodeTestMaterialOptions,
	})
}
