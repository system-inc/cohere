//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `--verbose` names each trust a guard withdraws, once, with the first file the guard is off for and the override
// that does it (#pcdwwnr): adamic/single-spread and adamic/no-type-predicate both trust adamic/no-optional-widening,
// which an override turns off for source/nested/.
func TestVerboseNamesEachWithdrawnTrust(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], `+
		`"rules": {"adamic/single-spread": "error", "adamic/no-type-predicate": "error", `+
		`"adamic/no-optional-widening": "error", "adamic/no-hidden-key-write": "error"}, "overrides": [`+
		`{"files": ["source/nested/**"], "rules": {"adamic/no-optional-widening": "off"}}]}`))
	fixture.commit()
	output, _ := fixture.run(false, "--no-fix")
	for _, trusting := range []string{"adamic/no-type-predicate", "adamic/single-spread"} {
		want := "  trust withdrawn: " + trusting + " trusts adamic/no-optional-widening to be on for every linted " +
			"file, and the settings turn it off for `source/nested/b.ts` by the override for `source/nested/**` in " +
			"`Cohere.ts`\n"
		if strings.Count(output, want) != 1 {
			test.Errorf("--verbose doesn't name %s's withdrawn trust once (%q):\n%s", trusting, want, output)
		}
	}
	if strings.Contains(output, "trusts adamic/no-hidden-key-write") {
		test.Errorf("--verbose names a trust adamic/no-hidden-key-write, on for every file, doesn't withdraw:\n%s",
			output)
	}
}

// Toggling one rule's override for one file moves the key, so every rule runs again on every file: a rule that asked
// RuleOnFor about it there is never replayed under the old answer. no-var is the guard here, turned off for a.ts and
// then on again; nothing else in the settings changes.
func TestTogglingOneRulesOverrideForOneFileMovesTheFindingsCacheKey(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	settingsWith := func(severity string) string {
		return settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "overrides": [` +
			`{"files": ["source/a.ts"], "rules": {"no-var": "` + severity + `"}}]}`)
	}
	fixture.write("Cohere.ts", settingsWith("off"))
	fixture.write("source/a.ts", "export const a = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	fixture.write("Cohere.ts", settingsWith("error"))
	ruleSettingsCacheHoldWarmToCold(fixture, "no-var's override for a.ts turned it on")
}

// A file added where an override turns a rule off moves the key with no settings file changing, since RuleOnEverywhere
// answers from every linted file. no-var is off under source/ and on again for a.ts and b.ts, so it is on for every
// linted file until c.ts is added, and then off for one.
func TestAFileAddedWhereARuleIsOffMovesTheFindingsCacheKey(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "overrides": [`+
		`{"files": ["source/**"], "rules": {"no-var": "off"}}, `+
		`{"files": ["source/a.ts", "source/nested/b.ts"], "rules": {"no-var": "error"}}]}`))
	fixture.write("source/a.ts", "export const a = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	fixture.write("source/c.ts", "export const c = 1;\n")
	fixture.commit()
	ruleSettingsCacheHoldWarmToCold(fixture, "c.ts was added where no-var is off")
}

// A file added before the first file a rule is off for moves the key, though the rule was off somewhere already: a
// finding whose trust that withdraws names the first such file in path order (#pcdwwnr), and the new file is it now.
// no-var is off for c.ts, and b0.ts, off too, sorts before it.
func TestAFileAddedBeforeTheFirstFileARuleIsOffForMovesTheFindingsCacheKey(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "overrides": [`+
		`{"files": ["source/**"], "rules": {"no-var": "off"}}, `+
		`{"files": ["source/a.ts", "source/nested/b.ts"], "rules": {"no-var": "error"}}]}`))
	fixture.write("source/a.ts", "export const a = 1;\n")
	fixture.write("source/c.ts", "export const c = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	fixture.write("source/b0.ts", "export const b0 = 1;\n")
	fixture.commit()
	ruleSettingsCacheHoldWarmToCold(fixture, "b0.ts was added before c.ts, the first file no-var is off for")
}
