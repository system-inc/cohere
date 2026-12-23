//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An options-only edit to the library's Cohere.ts, for a rule no other rule asks about, re-judges the library's two
// files alone, and the finding the new option gives shows: the fixture's own two files replay, since the settings
// that judge them did not move (#r1wsj43).
func TestAnOptionsOnlyEditToANestedCohereTsReJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(libraryMaximum("1")))
	warm := requireJudged(fixture, "the library's max-lines option changed", "2", "2")
	if !strings.Contains(warm, `"rule":"max-lines"`) {
		test.Errorf("the library's new max-lines option gave no finding:\n%s", warm)
	}
}

// libraryGuardSettings is the settings of the program's two repositories in the tests below: single-spread, the three
// rules it trusts an exact const under and no-type-predicate, which no rule asks about, all at an error but
// invariant-mutable at guard and no-type-predicate at asker.
func libraryGuardSettings(guard string, asker string) string {
	return settings_fixture.CohereTypeScript(`{"rules":{"nexus/consistency-no-ambiguous-identifier":"off",` +
		`"@typescript-eslint/no-inferrable-types":"off","adamic/single-spread":"error",` +
		`"adamic/no-optional-widening":"error","adamic/no-hidden-key-write":"error",` +
		`"adamic/invariant-mutable":"` + guard + `","adamic/no-type-predicate":"` + asker + `"}}`)
}

// libraryGuardFixture is librarySettingsFixture with every rule of libraryGuardSettings at an error in both
// repositories, and a spread of an exact const in the parent's source/a.ts, which single-spread trusts.
func libraryGuardFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("Cohere.ts", libraryGuardSettings("error", "error"))
	fixture.write("source/library/Cohere.ts", libraryGuardSettings("error", "error"))
	fixture.write("source/a.ts", "declare const base: { z: number };\nconst Second = { b: 2 };\n"+
		"export const both = { ...base, ...Second };\nexport const a: number = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	if output, _ := fixture.run(true, "--no-fix", "--json"); strings.Contains(output, `"rule":"adamic/single-spread"`) {
		test.Fatalf("single-spread reports a.ts before any guard is weakened, so this proves nothing:\n%s", output)
	}
	return fixture
}

// A guard the library turns down to a warning re-judges every file of the program: the parent's a.ts, whose own
// settings didn't move, has its spread reported again, saying where the guard only warns, since a warning in the
// library would stand in for this rule's error in the parent (#pkjhz78).
func TestAGuardWarningInANestedRepositoryReJudgesTheParentsFiles(test *testing.T) {
	test.Parallel()
	fixture := libraryGuardFixture(test)
	fixture.write("source/library/Cohere.ts", libraryGuardSettings("warn", "error"))
	warm := requireJudged(fixture, "the library turned invariant-mutable down to a warning", "4", "0")
	for _, want := range []string{
		`"rule":"adamic/single-spread"`,
		"but the settings only warn with it for `source/library/Long.ts` by the top-level settings of " +
			"`source/library/Cohere.ts`",
	} {
		if !strings.Contains(warm, want) {
			test.Errorf("the parent's spread isn't reported as it should be (%s):\n%s", want, warm)
		}
	}
}

// A rule no other rule asks about moves between an error and a warning in the library, and the library's two files
// alone are judged again: an entry's settings fingerprint holds the asking rule's severity in its own file, so the key
// says nothing of it and the parent's two files replay (#pkjhz78).
func TestAnAskingRulesSeverityInANestedRepositoryReJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	fixture := libraryGuardFixture(test)
	fixture.write("source/library/Cohere.ts", libraryGuardSettings("error", "warn"))
	requireJudged(fixture, "the library turned no-type-predicate down to a warning", "2", "2")
	ruleSettingsCacheRecord(fixture)

	fixture.write("source/library/Cohere.ts", libraryGuardSettings("error", "error"))
	requireJudged(fixture, "the library turned no-type-predicate back up to an error", "2", "2")
}

// Adding a Cohere.ts where the library kept none re-judges the library's files and no others, and so does removing
// it: the settings that judge the library's files changed, from cohere's defaults to its own and back, and the
// settings that judge the fixture's own files did not (#r1wsj43).
func TestAddingOrRemovingANestedCohereTsReJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, "")
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(libraryMaximum("1")))
	fixture.commit()
	requireJudged(fixture, "the library's Cohere.ts was added", "2", "2")
	ruleSettingsCacheRecord(fixture)

	fixture.remove("source/library/Cohere.ts")
	fixture.commit()
	requireJudged(fixture, "the library's Cohere.ts was removed", "2", "2")
}
