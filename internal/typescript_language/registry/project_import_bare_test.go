package registry

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestTheBareProjectImportRuleLoadsAndJudges writes nexus/boundary-no-project-import as a bare
// severity, the form a library checked from its own root lists it in, and runs what the config layer
// binds. Refused at load, the library sets could not list it bare; bound and declining, the library's
// every '@project' import would go unjudged.
func TestTheBareProjectImportRuleLoadsAndJudges(test *testing.T) {
	test.Parallel()
	bound, decodeError := optionsThroughTheConfigurationLayer(test, "nexus/boundary-no-project-import", `"error"`)
	if decodeError != nil {
		test.Fatalf("the bare severity was refused at load: %v", decodeError)
	}
	result := rule_testing.RunBound(test, bound, "/repo/source/services/Thing.ts",
		"import { helper } from '@project/source/Helper';\n")
	rule_testing.ExpectFindings(test, result, "forbiddenProjectImport")
}
