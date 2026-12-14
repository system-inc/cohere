package base

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers base/boundary-no-module-worker-import.
//
// A file of its own rather than a line in a shared register.go, so two authors landing at once touch nothing in
// common.
//
// Its decoder reads no option and takes the project's folders from the run, so a bare severity is how the rule is
// turned on, and which folders it judges is read from the project's package.json.
func init() {
	rule.Register(rule.Registration[BaseFoldersOptions]{
		Rule:     BoundaryNoModuleWorkerImport,
		DecodeAt: decodeBaseFoldersOptions,
	})
}
