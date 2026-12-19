//go:build cohere_rules

package driver

import (
	"testing"
)

const testMaterialRuleName = "nexus/consistency-require-test-material-in-tests-folder"

// A helper imported by a test and by a product file outside every runtime's roots is the product's, whatever the
// runtime that holds only the test says: the Node runtime rooted at the tests loads Fixture.ts through Check.Test.ts
// and sees one importer, a test, so it would call the helper test support. The project's own program sees both.
func TestAHelperAProductFileAlsoImportsIsNotTestMaterialUnderARuntime(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"source/lib/Fixture.ts":      "export const fixture = 1;\n",
		"source/tests/Check.Test.ts": "import { fixture } from '../lib/Fixture';\nexport const check = fixture;\n",
		"source/app/Page.ts":         "import { fixture } from '../lib/Fixture';\nexport const page = fixture;\n",
	}
	const rules = `"rules":{"` + testMaterialRuleName + `":"error"}`
	const runtimes = `"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tests/**"]}}`
	findingsAt := func(settings string) []printedTypeError {
		test.Helper()
		root := writeRuntimesProject(test, settings, files)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
		return ruleFindingsIn(test, root, output, testMaterialRuleName)
	}
	if found := findingsAt(`{` + rules + `,` + runtimes + `}`); len(found) != 0 {
		test.Errorf("under a runtime that holds only the test, the helper is reported: %+v", found)
	}
	if found := findingsAt(`{` + rules + `}`); len(found) != 0 {
		test.Errorf("with no runtimes the helper is reported, so the fixture is not a shared helper: %+v", found)
	}
}
