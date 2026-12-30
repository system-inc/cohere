package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// In a test one after another is nearly always meant, so no loop in test material is judged (#84516d5), while the same
// loop in a file whose name or folder only looks like a test's is reported.
func TestPerformanceNoIndependentAwaitInLoopLeavesTestMaterial(test *testing.T) {
	test.Parallel()
	source := performanceNoIndependentAwaitInLoopSource("    for (const item of items) { await fetchItem(item); }")
	for path, isQuiet := range map[string]bool{
		"source/Tree.Test.ts":                    true,
		"source/tests/Tree.ts":                   true,
		"source/tests/helpers/Tree.ts":           true,
		"source/tests/Tree.WebBrowser.Scenes.ts": true,
		"source/Tree.ts":                         false,
		"source/contests/Tree.ts":                false,
		"source/Tree.spec.ts":                    false,
		"source/TreeTest.ts":                     false,
	} {
		test.Run(path, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop,
				map[string]string{path: source}, path)
			if isQuiet {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
		})
	}
}

// The doc tag that once held the contract declines nothing, so it is refused in test material as anywhere.
func TestPerformanceNoIndependentAwaitInLoopRefusesTheTagInTestMaterial(test *testing.T) {
	test.Parallel()
	const path = "source/tests/Hooks.ts"
	result := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop, map[string]string{
		path: "export interface Hook {\n    /** @runsInOrder each hook relies on the one before */\n" +
			"    run(): Promise<void>;\n}\nexport const hooks: Hook[] = [];\n",
	}, path)
	rule_testing.ExpectFindings(test, result, "contractTag")
}
