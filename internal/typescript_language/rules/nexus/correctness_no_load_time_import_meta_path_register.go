package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-load-time-import-meta-path.
//
// No decoder: the rule takes no options. Whether a read runs at load is a fact of the syntax, the
// one exempt shape, the main-module guard, is exempt because it is harmless everywhere, a file only
// next.config loads is read from the program, and a test file is told by test_material.IsTestFile.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessNoLoadTimeImportMetaPath})
}
