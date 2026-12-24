//go:build cohere_rules

package driver

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// guardSeveritySites are four files with nothing wrong in them, each one site a rule passes by only while it trusts
// other rules: a spread of an exact const, a predicate on one, a part of one seen with an optional key, and a write
// outside generic code. They're named as a tests folder's files are, since a folder finding would run the project in a
// process of its own.
var guardSeveritySites = map[string]string{
	"Spread.ts": "declare const base: { z: number };\nconst Second = { b: 2 } as const;\n" +
		"export const both = { ...base, ...Second };\n",
	"Own.ts": "const Variants = { Primary: { name: 'primary' }, Ghost: { name: 'ghost' } };\n" +
		"export function isVariant(value: unknown): value is keyof typeof Variants {\n" +
		"    return typeof value === 'string' && Object.hasOwn(Variants, value);\n}\n",
	"Part.ts": "const Theme = { components: { radius: 2 } } as const;\n" +
		"export const view: { readonly components: { readonly radius: number; readonly name?: string } } = Theme;\n",
	"Write.ts": "interface Getter {\n    get<T>(o: T, k: keyof T): T[keyof T];\n}\nexport const loose: Getter = {\n" +
		"    get(_o: unknown, _k: PropertyKey) {\n        return JSON.parse('1');\n    },\n};\n",
}

// guardSeverityAskers are the rules that judge those files, by the file each judges.
var guardSeverityAskers = map[string]string{
	"Spread.ts": "adamic/single-spread", "Own.ts": "adamic/no-type-predicate",
	"Part.ts": "adamic/no-optional-widening", "Write.ts": "adamic/no-indexed-access-write",
}

// guardSeverities is a severity by rule name, as settings write them.
type guardSeverities map[string]string

// guardSeveritySettings has every rule of the sites and every rule they trust at an error but those turned names, for
// every file, and those folder names for the files under source/<name>/.
func guardSeveritySettings(test *testing.T, turned guardSeverities, name string, folder guardSeverities) string {
	test.Helper()
	rules := guardSeverities{
		"adamic/single-spread": "error", "adamic/no-type-predicate": "error", "adamic/no-optional-widening": "error",
		"adamic/no-indexed-access-write": "error", "adamic/nominal-class": "error",
		"adamic/no-hidden-key-write": "error", "adamic/invariant-mutable": "error",
		"@typescript-eslint/no-unsafe-return": "error",
	}
	maps.Copy(rules, turned)
	configuration := map[string]any{"rules": rules}
	if name != "" {
		configuration["overrides"] = []any{
			map[string]any{"files": []string{"source/" + name + "/**"}, "rules": folder},
		}
	}
	text, marshalError := json.Marshal(configuration)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	return settings_fixture.CohereTypeScript(string(text))
}

// TestATestsFolderAtAWarningLeavesTheSourceAlone: two rules others trust, no-optional-widening and no-unsafe-return,
// are turned down for a tests folder, for the whole project, or off for the folder (#pkjhz78). At a warning in the
// folder the source is left alone, since what they find there is still said, and in the folder itself, where a warning
// would stand in for an error, each rule that trusts them reports. Off in the folder withdraws the trust everywhere. No
// row reports Part.ts where its own rule is turned down, which then trusts itself at that severity.
func TestATestsFolderAtAWarningLeavesTheSourceAlone(test *testing.T) {
	test.Parallel()
	warn := guardSeverities{"adamic/no-optional-widening": "warn", "@typescript-eslint/no-unsafe-return": "warn"}
	off := guardSeverities{"adamic/no-optional-widening": "off", "@typescript-eslint/no-unsafe-return": "off"}
	for name, row := range map[string]struct {
		project, tests guardSeverities
		want           []string
	}{
		"every rule at an error": {},
		"a warning in another file, and in this one": {
			tests: warn, want: []string{"tests/Own.ts", "tests/Spread.ts", "tests/Write.ts"},
		},
		"a warning for the whole project": {
			project: warn,
			want:    []string{"Own.ts", "Spread.ts", "Write.ts", "tests/Own.ts", "tests/Spread.ts", "tests/Write.ts"},
		},
		"off in another file": {
			tests: off,
			want: []string{
				"Own.ts", "Part.ts", "Spread.ts", "Write.ts", "tests/Own.ts", "tests/Spread.ts", "tests/Write.ts",
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			for site, text := range guardSeveritySites {
				fixture.write("source/"+site, text)
				fixture.write("source/tests/"+site, text)
			}
			fixture.write("Cohere.ts", guardSeveritySettings(test, row.project, "tests", row.tests))
			fixture.commit()
			output, _ := fixture.run(false, "--no-fix", "--json")
			var found []string
			for line := range strings.Lines(output) {
				var finding struct{ Path, Rule, Severity string }
				if json.Unmarshal([]byte(line), &finding) != nil || finding.Rule == "" {
					continue
				}
				if guardSeverityAskers[path.Base(finding.Path)] != finding.Rule {
					continue
				}
				if finding.Severity != "error" {
					test.Errorf("%s is reported at %q, want its rule's error", finding.Path, finding.Severity)
				}
				found = append(found, finding.Path[strings.LastIndex(finding.Path, "source/")+len("source/"):])
			}
			slices.Sort(found)
			if !slices.Equal(found, row.want) {
				test.Errorf("the rules that trust others report %q, want %q:\n%s", found, row.want, output)
			}
		})
	}
}

// guardSeverityLibrary is librarySettingsFixture with every rule at an error in both repositories, and a spread of an
// exact const in the parent's source/a.ts, which single-spread passes by.
func guardSeverityLibrary(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("Cohere.ts", guardSeveritySettings(test, nil, "", nil))
	fixture.write("source/library/Cohere.ts", guardSeveritySettings(test, nil, "", nil))
	fixture.write("source/a.ts", guardSeveritySites["Spread.ts"]+"export const a: number = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	if output, _ := fixture.run(true, "--no-fix", "--json"); strings.Contains(output, `"rule":"adamic/single-spread"`) {
		test.Fatalf("single-spread reports a.ts before any guard is turned down, so this proves nothing:\n%s", output)
	}
	return fixture
}

// A guard a nested repository turns down to a warning re-judges that repository's files alone, and the parent's spread
// stays quiet. Turned off there it re-judges every file, and the spread is reported, naming where (#pkjhz78).
func TestAGuardTurnedDownInANestedRepositoryReJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	fixture := guardSeverityLibrary(test)
	fixture.write("source/library/Cohere.ts",
		guardSeveritySettings(test, guardSeverities{"adamic/invariant-mutable": "warn"}, "", nil))
	warm := requireJudged(fixture, "the library turned invariant-mutable down to a warning", "2", "2")
	if strings.Contains(warm, `"rule":"adamic/single-spread"`) {
		test.Errorf("a warning in the library withdrew the parent's trust:\n%s", warm)
	}
	ruleSettingsCacheRecord(fixture)

	fixture.write("source/library/Cohere.ts",
		guardSeveritySettings(test, guardSeverities{"adamic/invariant-mutable": "off"}, "", nil))
	warm = requireJudged(fixture, "the library turned invariant-mutable off", "4", "0")
	want := "turn it off for `source/library/Long.ts` by the top-level settings of `source/library/Cohere.ts`"
	if !strings.Contains(warm, want) {
		test.Errorf("the parent's spread isn't reported as it should be (%s):\n%s", want, warm)
	}
}

// `--verbose` names a trust a guard withdraws by only warning where the rule is an error, with the first such file
// (#pkjhz78). adamic/no-type-predicate only warns itself, so it loses nothing and its trust isn't listed.
func TestVerboseNamesATrustAWarningWithdraws(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", guardSeveritySettings(test, guardSeverities{"adamic/no-type-predicate": "warn"},
		"nested", guardSeverities{"adamic/no-optional-widening": "warn"}))
	fixture.commit()
	output, _ := fixture.run(false, "--no-fix")
	want := "  trust withdrawn: adamic/single-spread trusts adamic/no-optional-widening to be as severe as itself in " +
		"each file, and the settings only warn with it for `source/nested/b.ts` by the override for " +
		"`source/nested/**` in `Cohere.ts`\n"
	if strings.Count(output, want) != 1 {
		test.Errorf("--verbose doesn't name single-spread's withdrawn trust once (%q):\n%s", want, output)
	}
	if strings.Contains(output, "adamic/no-type-predicate trusts adamic/no-optional-widening") {
		test.Errorf("--verbose names a trust no file's no-type-predicate lost:\n%s", output)
	}
}
