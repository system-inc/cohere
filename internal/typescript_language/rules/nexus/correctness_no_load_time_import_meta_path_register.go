package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/correctness-no-load-time-import-meta-path.
//
// No decoder: the rule takes no options. Whether a read runs at load is a fact of the syntax, the
// one exempt shape, the main-module guard, is exempt because it is harmless everywhere, and the one
// exempt file, one only next.config loads, is read from the program.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessNoLoadTimeImportMetaPath})
}
