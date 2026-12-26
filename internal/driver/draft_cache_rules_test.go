//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// The caller-data rule reads a draft's type as it's written, through an alias in another file of the project and in the
// package that declares it (#90sahcq). Either may be changed so that the finished type stays the same, `string[]` here,
// and the answer doesn't. A warm run says what a cold one does then, and a comment beside the alias moves nothing.
func TestWhatADraftIsWrittenAsMovesItsVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const drafts = "export type Draft<T> = T extends readonly (infer E)[] ? E[] : " +
		"{ -readonly [K in keyof T]: T[K] };\n" +
		"export declare function run<R extends Record<string, (names: Draft<string[]>) => number>>(steps: R): R;\n"
	const imported = "import type { Draft } from 'drafts';\n"
	const alias = "export type NamesType = Draft<string[]>;\n"
	const names = imported + alias
	fixture.write("node_modules/drafts/package.json", `{"name":"drafts","version":"1.0.0","types":"index.d.ts"}`)
	fixture.write("node_modules/drafts/index.d.ts", drafts)
	fixture.write("source/a.ts", "import type { NamesType } from './Names';\n"+
		"export function add(names: NamesType): number {\n    return names.push('');\n}\n")
	fixture.write("source/c.ts", "import { run } from 'drafts';\n"+
		"export const steps = run({\n    add(names: string[]) {\n        return names.push('');\n    },\n});\n")
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	fixture.write("source/Names.ts", names)
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	for _, step := range []struct {
		name         string
		names        string
		drafts       string
		wantA, wantC bool
		// replayed is how many of the four files a warm run replays, empty where it isn't held.
		replayed string
	}{
		{"a comment is added", imported + "// The names.\n" + alias, drafts, false, false, "3"},
		{"the alias names a plain list", "export type NamesType = string[];\n", drafts, true, false, ""},
		{"the alias names the draft again", names, drafts, false, false, ""},
		{
			"the package hands over the state itself", names,
			strings.ReplaceAll(drafts, "-readonly", ""), true, true, "",
		},
		{"the package hands over a draft again", names, drafts, false, false, ""},
	} {
		fixture.write("source/Names.ts", step.names)
		fixture.write("node_modules/drafts/index.d.ts", step.drafts)
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		found := ruleSettingsCacheFindings(warm)
		if found != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("where %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", step.name, warmExit, coldExit, found, ruleSettingsCacheFindings(cold))
		}
		if !strings.Contains(cold, `"typeErrors":0`) {
			test.Errorf("where %s the types don't check, so no rule is heard:\n%s", step.name, cold)
		}
		if want := `"cached":` + step.replayed + `,`; step.replayed != "" && !strings.Contains(warm, want) {
			test.Errorf("where %s the warm run didn't replay %s files (%s):\n%s", step.name, step.replayed, want, warm)
		}
		for file, want := range map[string]bool{"source/a.ts": step.wantA, "source/c.ts": step.wantC} {
			isReported := false
			for finding := range strings.SplitSeq(found, "\n") {
				isReported = isReported || strings.Contains(finding, file+`"`) &&
					strings.Contains(finding, `"nexus/correctness-no-caller-data-mutation"`)
			}
			if isReported != want {
				test.Errorf("where %s, reported in %s: %t, want %t, in\n%s", step.name, file, isReported, want, found)
			}
		}
	}
}
