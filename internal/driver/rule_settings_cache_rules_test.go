//go:build cohere_rules

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The findings comparisons live in this tagged file, so the plain binary can't call them: on stub rules every run
// reports nothing, and a plain test holding one run's findings to another's would compare two empty answers and pass
// (#wc07fwd).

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

// A guard's severity alone moves a cached verdict: adamic/no-indexed-access-write leaves a loosened bound to
// adamic/invariant-mutable only where that rule is as severe (rule.Context.RuleAsSevereFor). With it at a warning the
// site is an error of this rule's again, so a gate that was red stays red. Each run is warm over the one before, and
// says what a cold one does. No rule turns off between an error and a warning, so only the file's own settings
// fingerprint (program.LintCacheEntry.Settings) carries that change.
func TestAGuardsSeverityMovesTheVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	settingsWith := func(severity string) string {
		return settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "rules": {` +
			`"adamic/no-indexed-access-write": "error", "adamic/invariant-mutable": "` + severity + `"}}`)
	}
	// tsc accepts this and it throws in Node: `every.make({ kind: 'b' })` is typed 'b' and gives an 'a'.
	fixture.write("source/a.ts", `interface Maker<K extends string> {
    readonly make: <T extends { readonly kind: K }>(from: T) => { readonly kind: T['kind'] };
}
declare const only: Maker<'a'>;
export const a = 1;
export class Store {
    static readonly every: Maker<string> = only;
}
`)
	fixture.write("Cohere.ts", settingsWith("error"))
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	const site = `"line":7,"column":44,"severity":`
	left := site + `"error","rule":"adamic/invariant-mutable"`
	warned := site + `"warn","rule":"adamic/invariant-mutable"`
	own := site + `"error","rule":"adamic/no-indexed-access-write"`
	for _, step := range []struct {
		severity string
		want     []string
	}{
		{"warn", []string{warned, own}},
		{"error", []string{left}},
		{"off", []string{own}},
		{"error", []string{left}},
	} {
		fixture.write("Cohere.ts", settingsWith(step.severity))
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		found := ruleSettingsCacheFindings(warm)
		if found != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("with the guard at %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s"+
				"\n--- cold\n%s", step.severity, warmExit, coldExit, found, ruleSettingsCacheFindings(cold))
		}
		for _, finding := range []string{left, warned, own} {
			reported, want := strings.Contains(found, finding), slices.Contains(step.want, finding)
			if reported != want {
				test.Errorf("with the guard at %s, `%s` reported: %t, want %t, in\n%s", step.severity, finding,
					reported, want, found)
			}
		}
	}
}

// A guard's options alone move a cached verdict, for each file by its own: strict-void-return leaves a promise nobody
// waits for to no-misused-promises only where that rule looks (rule.RuleOptionsFor). Told not to, by the settings or by
// an override for one file, the place is this rule's in that file and is judged again there. Each run is warm over the
// one before, and says what a cold one does.
func TestAGuardsOptionsMoveTheVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const looksAway = `["error", {"checksVoidReturn": false}]`
	settingsWith := func(everywhere string, inA string) string {
		return settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "rules": {` +
			`"@typescript-eslint/strict-void-return": "error", "@typescript-eslint/no-misused-promises": ` +
			everywhere + `}, "overrides": [{"files": ["source/a.ts"], "rules": {` +
			`"@typescript-eslint/no-misused-promises": ` + inA + `}}]}`)
	}
	source := "declare function later(run: () => void): void;\nlater(async () => {});\nexport const kept = 1;\n"
	fixture.write("source/a.ts", source)
	fixture.write("source/c.ts", source)
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	fixture.write("Cohere.ts", settingsWith(`"error"`, `"error"`))
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	const promises = "no-misused-promises"
	const voids = "strict-void-return"
	for _, step := range []struct {
		name       string
		everywhere string
		inA        string
		wantA      string
		wantC      string
	}{
		{"an override looks away in a.ts", `"error"`, looksAway, voids, promises},
		{"neither looks away", `"error"`, `"error"`, promises, promises},
		{"every file looks away", looksAway, `"error"`, voids, voids},
		{"every file but a.ts", looksAway, `["error", {"checksVoidReturn": true}]`, promises, voids},
	} {
		fixture.write("Cohere.ts", settingsWith(step.everywhere, step.inA))
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		found := ruleSettingsCacheFindings(warm)
		if found != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("where %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", step.name, warmExit, coldExit, found, ruleSettingsCacheFindings(cold))
		}
		for file, want := range map[string]string{"source/a.ts": step.wantA, "source/c.ts": step.wantC} {
			for _, speaks := range []string{promises, voids} {
				reported := slices.ContainsFunc(strings.Split(found, "\n"), func(finding string) bool {
					return strings.Contains(finding, file+`"`) && strings.Contains(finding, `/`+speaks+`"`)
				})
				if reported != (speaks == want) {
					test.Errorf("where %s, %s reported in %s: %t, want %s alone, in\n%s", step.name, speaks, file,
						reported, want, found)
				}
			}
		}
	}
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
