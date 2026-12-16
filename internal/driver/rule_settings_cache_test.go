package driver

import (
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A rule may ask whether another rule is on for its file or for every linted file (rule.Context.RuleOnFor and
// RuleOnEverywhere), so its cached verdict must not replay once the answer changes. The answers are carried by the
// findings cache's key, and these hold the command's key to it. program's
// TestAMovedKeyReRunsARuleWhoseGuardWasTurnedOff holds that a moved key gives the asking rule the new answer on a
// warm run.

// ruleSettingsCacheFindings is the findings of a `--json` run, one per line, so a warm run and a cold one can be
// compared without what describes the invocation.
func ruleSettingsCacheFindings(output string) string {
	finding := regexp.MustCompile(`"path":"[^"]*","line":\d+,"column":\d+,"severity":"\w+","rule":"[^"]+"`)
	return strings.Join(finding.FindAllString(output, -1), "\n")
}

// ruleSettingsCacheRecord runs until an unchanged tree replays, so the findings are on record: a run over files
// written this second is not recorded.
func ruleSettingsCacheRecord(fixture *runCacheFixture) {
	fixture.test.Helper()
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	if output, _ := fixture.run(true, "--no-fix"); !isRunCacheReplay(output) {
		fixture.test.Fatalf(
			"an unchanged tree did not replay, so the findings may never have been recorded:\n%s",
			output,
		)
	}
}

// ruleSettingsCacheHoldWarmToCold runs warm and cold, requires the warm run to say the findings key moved, and holds
// its findings and exit to the cold run's.
func ruleSettingsCacheHoldWarmToCold(fixture *runCacheFixture, change string) {
	fixture.test.Helper()
	warm, warmExit := fixture.run(true, "--no-fix", "--json")
	cold, coldExit := fixture.run(false, "--no-fix", "--json")
	if want := `"findingsMissReason":"the findings on record were taken under another key: the configuration`; !strings.
		Contains(warm, want) {
		fixture.test.Errorf("after %s the findings key did not move (%s), so a rule asking about another "+
			"rule's settings would replay its old verdict:\n%s", change, want, warm)
	}
	if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
		fixture.test.Errorf("after %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
			"--- cold\n%s", change, warmExit, coldExit, warm, cold)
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
