//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// componentsFixture is the run cache fixture with the sets detected from its files, holding two components nothing
// imports beside its two files and the JSX types: five files, on record.
func componentsFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", settingsKeyTypeScript("", settingsKeySource))
	fixture.write("source/jsx.d.ts", settingsKeyJsx)
	fixture.write("source/Gone.tsx", "export function Gone() {\n    return <div />;\n}\n")
	fixture.write("source/Kept.tsx", "export function Kept() {\n    return <div />;\n}\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	return fixture
}

// Removing a component nothing imports replays every other file: which files get cohere:react is each file's own
// fingerprint's to hold, and no other file's sets moved (#p607bhs).
func TestRemovingAComponentReplaysEveryOtherFile(test *testing.T) {
	test.Parallel()
	fixture := componentsFixture(test)
	fixture.remove("source/Gone.tsx")
	fixture.commit()
	requireJudged(fixture, "a component nothing imports was removed", "0", "4")
}

// A file added in a new folder that sorts before every other file replays them all: it is the first file most of the
// project's rules are off for now, and no rule asks where any of those is off (#p607bhs).
func TestAFileAddedAheadOfEveryOtherReplaysThem(test *testing.T) {
	test.Parallel()
	for name, text := range map[string]string{
		"Plain.ts":  "export const plain = 1;\n",
		"Shown.tsx": "export function Shown() {\n    return <div />;\n}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := componentsFixture(test)
			fixture.write("source/Added/"+name, text)
			fixture.commit()
			requireJudged(fixture, "source/Added/"+name+" was added", "1", "5")
		})
	}
}

// A file whose own sets change is judged again though its bytes don't move: app/Home.ts is one of Next's own files
// once another file starts importing next, and a cohere:next rule reports it then as a run with no cache does.
func TestAFileThatGainsASetIsJudgedAgain(test *testing.T) {
	test.Parallel()
	const gained = `"rule":"@next/next/no-assign-module-variable"`
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", settingsKeyTypeScript("", `"app","source"`))
	fixture.write("source/next.d.ts", "declare module 'next/link' {\n    export const Link: string;\n}\n")
	fixture.write("app/Home.ts", "export function load(): number {\n    const module = 1;\n    return module;\n}\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	if before, _ := fixture.run(true, "--no-fix", "--json"); strings.Contains(before, gained) {
		test.Fatalf("a cohere:next rule reports app/Home.ts before any file imports next, so this proves nothing:\n%s",
			before)
	}

	fixture.write("source/Link.ts", "import { Link } from 'next/link';\nexport const shown = Link;\n")
	fixture.commit()
	warm, warmExit := fixture.run(true, "--no-fix", "--json")
	cold, coldExit := fixture.run(false, "--no-fix", "--json")
	if !strings.Contains(cold, gained) {
		test.Fatalf("no cohere:next rule reports app/Home.ts once a file imports next, so this proves nothing:\n%s",
			cold)
	}
	if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
		test.Errorf("the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n--- cold\n%s", warmExit,
			coldExit, warm, cold)
	}
}

// A finding that names where a guard is off is never replayed once that place changes: adamic/single-spread says the
// first file adamic/no-optional-widening is off for, by the top-level settings, and a file added ahead of it is that
// file now. Every file is judged again, since the finding could be in any (#pcdwwnr, #p607bhs).
func TestAFileAddedAheadOfWhereAGuardIsOffReJudgesEveryFile(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
		`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
		`"adamic/single-spread":"error","adamic/no-optional-widening":"off","adamic/no-hidden-key-write":"error",`+
		`"adamic/invariant-mutable":"error"}}`))
	fixture.write("source/a.ts", "declare const base: { z: number };\nconst Second = { b: 2 };\n"+
		"export const both = { ...base, ...Second };\nexport const a: number = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	const was = "`source/a.ts` by the top-level settings"
	const is = "`source/Added/First.ts` by the top-level settings"
	if before, _ := fixture.run(true, "--no-fix", "--json"); !strings.Contains(before, was) {
		test.Fatalf("no finding says the guard is off for %s, so this proves nothing:\n%s", was, before)
	}

	fixture.write("source/Added/First.ts", "export const first = 1;\n")
	fixture.commit()
	warm := requireJudged(fixture, "a file was added ahead of the first one the guard is off for", "3", "0")
	if strings.Contains(warm, was) || !strings.Contains(warm, is) {
		test.Errorf("the finding doesn't say the guard is off for %s:\n%s", is, warm)
	}
}
