package settings

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An override's `rulesFrom` (#xm60qr6): for the files it matches, the lint rules that run are exactly the rules the
// named house sets configure, each as that set configures it on its own, and every other rule is off. The block's
// own rules apply after the narrowing, and a later block still applies on top, as any override's rules do. Adamic's
// fixed measurement set is the case: the type check and format run there, and of lint only the language's rules.

// rulesFromProject narrows bench/holdout's `.a` files to cohere:adamic, tunes one adamic rule in the same block, and
// re-states no-debugger for every `.a` file in a later block.
const rulesFromProject = `{
	"rules": {"no-var": "error", "no-debugger": "error"},
	"overrides": [
		{
			"files": ["bench/holdout/**/*.a"],
			"reason": "A fixed measurement set: of lint only the language's own rules.",
			"rulesFrom": ["cohere:adamic"],
			"rules": {"adamic/union-write": "warn"}
		},
		{"files": ["**/*.a"], "rules": {"no-debugger": "warn"}}
	]
}`

func TestRulesFromNarrowsItsFilesToTheNamedSetsRules(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(rulesFromProject)})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	narrowed := loaded.Resolve("bench/holdout/primes.a")
	outside := loaded.Resolve("bench/primes.a")

	if !reflect.DeepEqual(narrowed.NarrowedBy, []string{"cohere:adamic"}) || outside.NarrowedBy != nil {
		test.Errorf("narrowed by %v inside and %v outside, want [cohere:adamic] and nil",
			narrowed.NarrowedBy, outside.NarrowedBy)
	}
	for _, check := range []struct {
		resolved Resolved
		where    string
		rule     string
		want     Status
		severity Severity
	}{
		// The set's rules run, at the set's own settings.
		{narrowed, "inside", "adamic/no-void-widening", StatusEnabled, SeverityError},
		// The project's own ruling is off for the narrowed files, by a ruling rather than for want of one.
		{narrowed, "inside", "no-var", StatusScopedOff, SeverityOff},
		// The core rules every load contributes are the binary's, not the set's, so they are off too.
		{narrowed, "inside", "no-const-assign", StatusScopedOff, SeverityOff},
		// The block's own rules apply after its narrowing.
		{narrowed, "inside", "adamic/union-write", StatusEnabled, SeverityWarn},
		// A later block applies on top, so the narrowing happened at its own position.
		{narrowed, "inside", "no-debugger", StatusEnabled, SeverityWarn},
		{outside, "outside", "no-var", StatusEnabled, SeverityError},
		{outside, "outside", "adamic/no-void-widening", StatusUnconfigured, SeverityOff},
		{outside, "outside", "no-debugger", StatusEnabled, SeverityWarn},
	} {
		status, setting := check.resolved.StatusOf(check.rule)
		if status != check.want || setting.Severity != check.severity {
			test.Errorf("%s the narrowing, %s is %v at %v, want %v at %v",
				check.where, check.rule, status, setting.Severity, check.want, check.severity)
		}
	}

	// What the findings cache and the walk key a file's rules on: two files resolving differently are two
	// resolutions, and the rules each runs differ, so neither can be answered with the other's.
	if narrowed.Identity() == nil || narrowed.Identity() == outside.Identity() {
		test.Error("a narrowed file and one outside the narrowing shared a resolution")
	}
	if again := loaded.Resolve("bench/holdout/sub/other.a"); again.Identity() != narrowed.Identity() {
		test.Error("two files the same narrowing matched resolved apart")
	}
}

// A narrowing reads the set on its own, so a set's own override applies to the narrowed files it matches, and to no
// file outside the narrowing, as it would to a project extending the set. Two sets ruling one rule differently are
// refused, since the order of the list would decide which applied.
//
// Not parallel: it swaps settings_file's set files for its own sets through withSetFiles, which every test that reads a
// set would see.
func TestRulesFromKeepsTheSetsOwnOverridesWithinItsFiles(test *testing.T) {
	withSetFiles(test, map[string]string{
		"narrow": `{"rules": {"no-var": "error"}, "overrides": [` +
			`{"files": ["**/*.test.a"], "reason": "Tests declare fixtures.", "rules": {"no-var": "warn"}}]}`,
		"other": `{"rules": {"no-var": "warn"}}`,
	})
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"no-var": "off"},
		"overrides": [{"files": ["holdout/**"], "reason": "Measured as written.", "rulesFrom": ["cohere:narrow"]}]}`)},
	)
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	for path, want := range map[string]Severity{
		"holdout/primes.a":      SeverityError,
		"holdout/primes.test.a": SeverityWarn,
		"source/primes.test.a":  SeverityOff,
	} {
		if setting := loaded.Resolve(path).Rules["no-var"]; setting.Severity != want {
			test.Errorf("no-var is %v for %s, want %v", setting.Severity, path, want)
		}
	}

	conflicting := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"overrides": [{"files": ["holdout/**"],
		"reason": "Measured as written.", "rulesFrom": ["cohere:narrow", "cohere:other"]}]}`)},
	)
	refusedWith(test, filepath.Join(conflicting, "Cohere.ts"),
		`names cohere:narrow and cohere:other under "rulesFrom", and they configure "no-var" differently`)
}

// A key in force that rules what a narrowed key rules is dropped for the narrowed files, not turned off: left off
// beside the narrowed key, neither naming the registered rule exactly, the resolver would read the pair as nobody's
// decision and the set's rule would not run.
//
// Not parallel: withSetFiles, as above.
func TestRulesFromDropsAKeyThatRulesWhatANarrowedKeyRules(test *testing.T) {
	withSetFiles(test, map[string]string{"narrow": `{"rules": {"structure/consistency-no-enum": "error"}}`})
	directory := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{
		"rules": {"nexus/consistency-no-enum": "off"},
		"overrides": [{"files": ["holdout/**"], "reason": "Measured as written.", "rulesFrom": ["cohere:narrow"]}]}`)})
	loaded, loadForError := LoadFor(filepath.Join(directory, "Cohere.ts"), "", "", []string{"consistency-no-enum"})
	if loadForError != nil {
		test.Fatal(loadForError)
	}
	if !loaded.Resolve("holdout/primes.a").Enabled("consistency-no-enum") {
		test.Error("the narrowed set's rule did not run beside the project's other spelling of it")
	}
	if loaded.Resolve("source/primes.a").Enabled("consistency-no-enum") {
		test.Error("the project's off did not hold outside the narrowing")
	}
}

// What `rulesFrom` may name, and what it must say, refused at load with what was given and what is allowed.
func TestRulesFromIsRefusedForWhatItCannotRead(test *testing.T) {
	test.Parallel()
	block := func(rulesFrom string, reason string) string {
		return `{"overrides": [{"files": ["holdout/**"], ` + reason + `"rulesFrom": ` + rulesFrom + `}]}`
	}
	const reason = `"reason": "Measured as written.", `
	for name, check := range map[string]struct {
		settings string
		want     string
	}{
		"a name that is no house set": {
			block(`["./adamic.json"]`, reason),
			`names "./adamic.json" under "rulesFrom", which takes only the rule sets cohere carries, each named ` +
				`cohere:<name>: cohere:adamic, `,
		},
		"a house set cohere does not carry": {
			block(`["cohere:adamic", "cohere:nope"]`, reason),
			`names "cohere:nope" under "rulesFrom": reading lint config cohere:nope: cohere:nope is not a rule set ` +
				`cohere carries; the sets are cohere:adamic, `,
		},
		"no reason": {
			block(`["cohere:adamic"]`, ""),
			`narrows its files to cohere:adamic under "rulesFrom" and gives no reason`,
		},
		"an empty list": {
			block(`[]`, reason),
			`names no set under "rulesFrom"`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(
				test,
				map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(check.settings)},
			)
			refusedWith(test, filepath.Join(directory, "Cohere.ts"), check.want)
		})
	}
}

// A set composes other sets through `extends`, so a narrowing written in one is refused.
//
// Not parallel: withSetFiles, as above.
func TestRulesFromInASetIsRefused(test *testing.T) {
	withSetFiles(test, map[string]string{
		"adamic": `{"rules": {"no-var": "error"}}`,
		"narrowing": `{"overrides": [{"files": ["holdout/**"], "reason": "Measured as written.", ` +
			`"rulesFrom": ["cohere:adamic"]}]}`,
	})
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:narrowing"}`)},
	)
	refusedWith(test, filepath.Join(directory, "Cohere.ts"), `names "rulesFrom", and a rule set composes`)
}
