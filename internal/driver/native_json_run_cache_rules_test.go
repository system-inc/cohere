//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// nexus/correctness-no-raw-json and nexus/import-require-path-alias both judge an import of raw JSON's home by what
// else its file imports and by whether the home is there. One edit to either moves both verdicts, so a run over the
// cache an earlier tree left must say what a run with none says.
func TestAnImportOfRawJsonsHomeIsJudgedAgainWhenItsReasonMoves(test *testing.T) {
	test.Parallel()
	const home = "libraries/nexus/source/serialization/NativeJson.ts"
	const early = "libraries/nexus/source/system/runtime/Early.ts"
	const byPath = "import { NativeJson } from '../../serialization/NativeJson';\nexport const native = NativeJson;\n"
	const byAlias = "import { NativeJson } from '@nexus/source/serialization/NativeJson';\n" +
		"export const native = NativeJson;\n"
	const clock = "import { Clock } from '@nexus/source/time/Clock';\nexport const at = Clock;\n"
	const clockType = "import type { Clock } from '@nexus/source/time/Clock';\nexport type At = typeof Clock;\n"
	const native = "export const NativeJson = { parse: (text: string): unknown => text };\n"
	const pathRule = `"nexus/import-require-path-alias"`
	const jsonRule = `"nexus/correctness-no-raw-json"`
	for _, row := range []struct {
		name string
		// before is the early file's text, and edited what the edit writes, a name with no text being removed.
		before string
		edited map[string]string
		// first and second name the rules that report the early file, before the edit and after it.
		first  []string
		second []string
		// isHeld says the edit leaves the file importing what isn't there, so the run judges it by no rule.
		isHeld bool
	}{
		{name: "a first import through an alias is added", before: byPath,
			edited: map[string]string{early: clock + byPath}, second: []string{pathRule, jsonRule}},
		{name: "a type import becomes one of a value", before: clockType + byPath,
			edited: map[string]string{early: clock + byPath}, second: []string{pathRule, jsonRule}},
		{name: "the only import through an alias goes", before: clock + byPath,
			edited: map[string]string{early: byPath}, first: []string{pathRule, jsonRule}},
		{name: "the path becomes the alias", before: byPath, edited: map[string]string{early: byAlias},
			second: []string{jsonRule}},
		// An import that resolves to nothing is the compiler's to report, and a run holds the file's lint until it
		// resolves.
		{name: "the home goes", before: byPath, edited: map[string]string{home: ""}, isHeld: true},
		{name: "the home goes, beside an alias", before: clock + byPath, edited: map[string]string{home: ""},
			first: []string{pathRule, jsonRule}, isHeld: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.remove("source")
			files := map[string]string{
				"tsconfig.json": settingsKeyTypeScript(settingsKeyNexus, `"libraries"`),
				"Cohere.ts": settingsKeyRules(map[string]string{
					"nexus/import-require-path-alias": `["error",{"aliasesFromTsconfigPaths":true}]`,
					"nexus/correctness-no-raw-json":   `"error"`,
				}, ""),
				"libraries/nexus/source/serialization/Json.ts": "export const Json = 1;\n",
				"libraries/nexus/source/time/Clock.ts":         "export const Clock = 1;\n",
				home:                                           native,
				early:                                          row.before,
			}
			for name, text := range files {
				fixture.write(name, text)
			}
			fixture.commit()
			ruleSettingsCacheRecord(fixture)
			before, _ := fixture.run(true, "--no-fix", "--json")
			for name, text := range row.edited {
				if text == "" {
					fixture.remove(name)
					continue
				}
				fixture.write(name, text)
			}
			fixture.commit()
			warm, warmExit := fixture.run(true, "--no-fix", "--json")
			cold, coldExit := fixture.run(false, "--no-fix", "--json")

			requireReports := func(when string, output string, want []string) {
				test.Helper()
				for _, ruleName := range []string{pathRule, jsonRule} {
					isReported, isWanted := false, false
					for finding := range strings.Lines(ruleSettingsCacheFindings(output)) {
						isReported = isReported ||
							strings.Contains(finding, "/"+early+`"`) && strings.Contains(finding, ruleName)
					}
					for _, wanted := range want {
						isWanted = isWanted || wanted == ruleName
					}
					if isReported != isWanted {
						test.Errorf("%s, %s reports the file: %t, want %t\n%s", when, ruleName, isReported, isWanted,
							output)
					}
				}
			}
			requireReports("before the edit", before, row.first)
			requireReports("after it, with no cache", cold, row.second)
			if isHeld := strings.Contains(cold, `"held"`); isHeld != row.isHeld {
				test.Errorf("after the edit the run holds the file: %t, want %t\n%s", isHeld, row.isHeld, cold)
			}
			if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
				test.Errorf("the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n--- cold\n%s",
					warmExit, coldExit, warm, cold)
			}
		})
	}
}
