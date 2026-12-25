//go:build cohere_rules

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// no-floating-promises leaves a test alone where it's Node's own, which another file may hand on, and has words of its
// own for a call with no answer, whose type may come from another too. Each moves the verdict on a warm run, which says
// what a cold one does (#qfr228d). A comment there moves nothing, so the files that make the calls are replayed.
func TestWhatAnUnwaitedCallRestsOnMovesItsVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const floating = "@typescript-eslint/no-floating-promises"
	const nodesTest = "export { test } from 'node:test';\n"
	const ownTest = "export declare function test(name: string, run: () => void): Promise<void>;\n"
	loadGiving := func(given string) string {
		return "export const shop = 'corner';\nexport declare function load(): Promise<" + given + ">;\n"
	}
	const caught = "Nothing waits for `pay()`"
	const upstreams = "Promises must be awaited"
	fixture.write("source/a.ts", "import { load } from './Shop';\n"+
		"const pay = async () => { try { return await load(); } catch { return undefined; } };\n"+
		"export const begin = () => { pay(); };\n")
	fixture.write("source/Shop.ts", loadGiving("void"))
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
		gives  string
		// isReported is whether the rule reports the test.
		isReported bool
		// words is what the rule says of the call in a.ts.
		words string
		// replayed is how many files a warm run replays, empty where that says nothing.
		replayed string
	}{
		{"a comment is added", "// What every check runs with.\n" + nodesTest, "void", false, caught, "5"},
		{"the test is our own", ownTest, "void", true, caught, ""},
		{"it is Node's again", nodesTest, "void", false, caught, ""},
		{"the call has an answer", nodesTest, "string", false, upstreams, ""},
		{"it has none again", nodesTest, "void", false, caught, ""},
	} {
		fixture.write("source/Checks.ts", step.checks)
		fixture.write("source/Shop.ts", loadGiving(step.gives))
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
		// The findings above are places, so the words are looked for in what each run prints.
		for run, output := range map[string]string{"warm": warm, "cold": cold} {
			for _, words := range []string{caught, upstreams} {
				isSaid := slices.ContainsFunc(strings.Split(output, "\n"), func(line string) bool {
					return strings.Contains(line, `source/a.ts"`) && strings.Contains(line, words)
				})
				if isSaid != (words == step.words) {
					test.Errorf("where %s, the %s run says %q of the call: %t, in\n%s", step.name, run, words, isSaid,
						output)
				}
			}
		}
	}
}
