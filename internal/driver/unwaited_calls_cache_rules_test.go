//go:build cohere_rules

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// no-floating-promises leaves a call alone by what other files declare: what the library's place takes, what the call
// has to tell, and whose test a name is. Each moves its verdict on a warm run, which says what a cold one does
// (#qfr228d). A comment in one of those files moves nothing, so the file that makes the call is replayed.
func TestWhatAnUnwaitedCallRestsOnMovesItsVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const floating = "@typescript-eslint/no-floating-promises"
	placeTaking := func(given string) string {
		return "export declare function watch(run: () => " + given + "): void;\n"
	}
	loadGiving := func(given string, comment string) string {
		return "export const shop = 'corner';\n" + comment + "export declare function load(): Promise<" + given + ">;\n"
	}
	const nodesTest = "export { test } from 'node:test';\n"
	const ownTest = "export declare function test(name: string, run: () => void): Promise<void>;\n"
	fixture.write("source/a.ts", "import { watch } from './library';\nimport { load } from './Shop';\n"+
		"const refresh = async () => { try { return await load(); } catch { return undefined; } };\n"+
		"watch(() => { refresh(); });\n")
	fixture.write("source/c.ts", "import { test } from './Checks';\ntest('a', () => {});\n")
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	fixture.write("source/node.d.ts", "declare module 'node:test' {\n"+
		"\texport function test(name: string, run: () => void): Promise<void>;\n}\n")
	fixture.write("source/library.d.ts", placeTaking("void"))
	fixture.write("source/Shop.ts", loadGiving("void", ""))
	fixture.write("source/Checks.ts", nodesTest)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"extends": ["cohere:typescript"], "rules": {"`+floating+`": "error"}}`))
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	for _, step := range []struct {
		name    string
		place   string
		gives   string
		comment string
		checks  string
		// reported is the files the rule reports a call in.
		reported []string
		// replayed is how many files a warm run replays, empty where that says nothing.
		replayed string
	}{
		{"a comment is added", "void", "void", "// The orders.\n", nodesTest, nil, "6"},
		{"the call has an answer", "void", "string", "", nodesTest, []string{"source/a.ts"}, ""},
		{"it has none again", "void", "void", "", nodesTest, nil, ""},
		{"the place takes a promise", "void | Promise<void>", "void", "", nodesTest, []string{"source/a.ts"}, ""},
		{"the test is our own", "void", "void", "", ownTest, []string{"source/c.ts"}, ""},
		{"all is as it was", "void", "void", "", nodesTest, nil, ""},
	} {
		fixture.write("source/library.d.ts", placeTaking(step.place))
		fixture.write("source/Shop.ts", loadGiving(step.gives, step.comment))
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
		for _, file := range []string{"source/a.ts", "source/c.ts"} {
			reported := slices.ContainsFunc(strings.Split(found, "\n"), func(finding string) bool {
				return strings.Contains(finding, file+`"`) && strings.Contains(finding, `"`+floating+`"`)
			})
			if reported != slices.Contains(step.reported, file) {
				test.Errorf("where %s, a call in %s was reported: %t, want %q alone, in\n%s", step.name, file, reported,
					step.reported, found)
			}
		}
	}
}
