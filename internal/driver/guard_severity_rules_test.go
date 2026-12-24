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

// guardSeveritySites are five files each holding one site a rule passes by only while it trusts other rules. Nothing is
// wrong in the first four: a spread of an exact const and of an ExactType parameter, a predicate on an exact const, and
// a part of one seen with an optional key. The last writes a value outside generic code that no-unsafe-return reports.
// They're named as a tests folder's files are, since a folder finding would run the project in a process of its own.
var guardSeveritySites = map[string]string{
	"Spread.ts": "declare const base: { z: number };\nconst Second = { b: 2 } as const;\n" +
		"export const both = { ...base, ...Second };\n",
	"Exact.ts": "import type { ExactType } from './Markers';\ndeclare const base: { z: number };\n" +
		"export function merged<Shape extends object>(shape: ExactType<Shape>): Shape {\n" +
		"    return { ...base, ...shape };\n}\n",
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
	"Spread.ts": "adamic/single-spread", "Exact.ts": "adamic/single-spread", "Own.ts": "adamic/no-type-predicate",
	"Part.ts": "adamic/no-optional-widening", "Write.ts": "adamic/no-indexed-access-write",
}

// guardSeverities is a severity by rule name, as settings write them.
type guardSeverities map[string]string

// guardSeveritySettings has every rule of the sites and every rule they trust at an error but those turned names, for
// every file, and those tests names for the files under source/tests/.
func guardSeveritySettings(test *testing.T, turned guardSeverities, tests guardSeverities) string {
	test.Helper()
	rules := guardSeverities{
		"adamic/single-spread": "error", "adamic/no-type-predicate": "error", "adamic/no-optional-widening": "error",
		"adamic/no-indexed-access-write": "error", "adamic/nominal-class": "error",
		"adamic/no-hidden-key-write": "error", "adamic/invariant-mutable": "error",
		"@typescript-eslint/no-unsafe-return": "error",
	}
	maps.Copy(rules, turned)
	configuration := map[string]any{"rules": rules}
	if tests != nil {
		configuration["overrides"] = []any{map[string]any{"files": []string{"source/tests/**"}, "rules": tests}}
	}
	text, marshalError := json.Marshal(configuration)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	return settings_fixture.CohereTypeScript(string(text))
}

// guardsTurned is every rule the sites trust, at severity.
func guardsTurned(severity string) guardSeverities {
	return guardSeverities{
		"adamic/no-optional-widening": severity, "adamic/no-hidden-key-write": severity,
		"adamic/invariant-mutable": severity, "adamic/nominal-class": severity,
		"@typescript-eslint/no-unsafe-return": severity,
	}
}

// TestATestsFolderAtAWarningGetsNoNewErrors: every rule others trust is turned down for a tests folder or for the whole
// project (#pkjhz78). At a warning the code with nothing wrong in it stays quiet, in the folder and out of it, and only
// the write whose own guard now warns at that very site is an error of no-indexed-access-write's. Off in the folder
// withdraws every trust everywhere. Part.ts isn't reported where its own rule is off.
func TestATestsFolderAtAWarningGetsNoNewErrors(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		project, tests guardSeverities
		want           []string
	}{
		"every rule at an error":        {},
		"a warning in the tests folder": {tests: guardsTurned("warn"), want: []string{"tests/Write.ts"}},
		"a warning for the whole project": {
			project: guardsTurned("warn"), want: []string{"Write.ts", "tests/Write.ts"},
		},
		"off in the tests folder": {
			tests: guardsTurned("off"),
			want: []string{
				"Exact.ts", "Own.ts", "Part.ts", "Spread.ts", "Write.ts",
				"tests/Exact.ts", "tests/Own.ts", "tests/Spread.ts", "tests/Write.ts",
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			for _, folder := range []string{"source/", "source/tests/"} {
				fixture.write(folder+"Markers.ts", "export type ExactType<T> = T;\n")
				for site, text := range guardSeveritySites {
					fixture.write(folder+site, text)
				}
			}
			fixture.write("Cohere.ts", guardSeveritySettings(test, row.project, row.tests))
			fixture.commit()
			output, _ := fixture.run(false, "--no-fix", "--json")
			var found []string
			for line := range strings.Lines(output) {
				var finding struct{ Path, Rule, Severity string }
				if json.Unmarshal([]byte(line), &finding) != nil || finding.Rule == "" ||
					guardSeverityAskers[path.Base(finding.Path)] != finding.Rule {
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

// Turning no-unsafe-return down to a warning in a nested repository judges that repository's two files again and no
// others, over a warm cache, and the write it covered there is an error of no-indexed-access-write's at once: a file's
// own severities are in its entry's settings fingerprint, so the findings key needn't hold them (#pkjhz78).
func TestAGuardTurnedDownOverAWarmCacheJudgesItsFilesAgain(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("Cohere.ts", guardSeveritySettings(test, nil, nil))
	fixture.write("source/library/Cohere.ts", guardSeveritySettings(test, nil, nil))
	fixture.write("source/a.ts", guardSeveritySites["Write.ts"]+"export const a: number = 1;\n")
	fixture.write("source/library/Long.ts", guardSeveritySites["Write.ts"])
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	const reported = `"rule":"adamic/no-indexed-access-write"`
	if output, _ := fixture.run(true, "--no-fix", "--json"); strings.Contains(output, reported) {
		test.Fatalf("a write is reported before its guard is turned down, so this proves nothing:\n%s", output)
	}

	fixture.write("source/library/Cohere.ts",
		guardSeveritySettings(test, guardSeverities{"@typescript-eslint/no-unsafe-return": "warn"}, nil))
	warm := requireJudged(fixture, "the library turned no-unsafe-return down to a warning", "2", "2")
	if strings.Count(warm, reported) != 1 {
		test.Errorf("want the library's write reported, and the parent's left to its error:\n%s", warm)
	}
}
