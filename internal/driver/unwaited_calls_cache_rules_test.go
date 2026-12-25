//go:build cohere_rules

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// no-floating-promises leaves a test alone where it's Node's own, which another file may hand on. What that one hands on
// moves the verdict on a warm run, which says what a cold one does (#qfr228d). A comment there moves nothing, so the
// file that makes the call is replayed.
func TestWhatAnUnwaitedCallRestsOnMovesItsVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const floating = "@typescript-eslint/no-floating-promises"
	const nodesTest = "export { test } from 'node:test';\n"
	const ownTest = "export declare function test(name: string, run: () => void): Promise<void>;\n"
	fixture.write("source/c.ts", "import { test } from './Checks';\ntest('a', () => {});\n")
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	fixture.write("source/node.d.ts", "declare module 'node:test' {\n"+
		"\texport function test(name: string, run: () => void): Promise<void>;\n}\n")
	fixture.write("source/Checks.ts", nodesTest)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"extends": ["cohere:typescript"], "rules": {"`+floating+`": "error"}}`))
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	for _, step := range []struct {
		name   string
		checks string
		// isReported is whether the rule reports the test.
		isReported bool
		// replayed is how many files a warm run replays, empty where that says nothing.
		replayed string
	}{
		{"a comment is added", "// What every check runs with.\n" + nodesTest, false, "4"},
		{"the test is our own", ownTest, true, ""},
		{"it is Node's again", nodesTest, false, ""},
	} {
		fixture.write("source/Checks.ts", step.checks)
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		found := ruleSettingsCacheFindings(warm)
		if found != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("where %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", step.name, warmExit, coldExit, found, ruleSettingsCacheFindings(cold))
		}
		if want := `"cached":` + step.replayed + `,`; step.replayed != "" && !strings.Contains(warm, want) {
			test.Errorf("where %s the warm run didn't replay %s files (%s):\n%s", step.name, step.replayed, want, warm)
		}
		isReported := slices.ContainsFunc(strings.Split(found, "\n"), func(finding string) bool {
			return strings.Contains(finding, `source/c.ts"`) && strings.Contains(finding, `"`+floating+`"`)
		})
		if isReported != step.isReported {
			test.Errorf("where %s, the test was reported: %t, want %t, in\n%s", step.name, isReported, step.isReported,
				found)
		}
	}
}
