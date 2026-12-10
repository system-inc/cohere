package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-no-repeated-module-path-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder takes the run's project root, as the file-name rules' does, and reads the folder names a domain root
// goes by, defaulting them for a bare severity.
func init() {
	rule.Register(rule.Registration[ConsistencyNoRepeatedModulePathNameOptions]{
		Rule:     ConsistencyNoRepeatedModulePathName,
		DecodeAt: decodeConsistencyNoRepeatedModulePathNameOptions,
	})
}
