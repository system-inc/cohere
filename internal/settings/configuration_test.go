package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheThreeHundredThirtySixCase is the finding that produced this package.
//
// `consistency-require-type-suffix` fired 336 times across
// `packages/catalog/source/api/graphql/generated/`, which the gate cohere replaces correctly
// stays silent on. If this test ever passes in the wrong direction, those 336 come back.
func TestTheThreeHundredThirtySixCase(test *testing.T) {
	test.Parallel()
	configuration := &Configuration{
		Rules: map[string]RuleSetting{
			"consistency-require-type-suffix": {Severity: SeverityError},
		},
		Overrides: []Override{{
			Files: []string{"**/generated/**/*.{ts,tsx}"},
			Rules: map[string]RuleSetting{
				"consistency-require-type-suffix": {Severity: SeverityOff},
			},
		}},
	}

	generated := configuration.Resolve("packages/catalog/source/api/graphql/generated/GraphQlOperations.ts")
	if generated.Enabled("consistency-require-type-suffix") {
		test.Fatal("the rule is still enabled inside generated/, which is the 336 findings")
	}

	// The other half, and the one a too-broad override would break silently: the rule must still run
	// everywhere else. An override that disabled it globally would pass the assertion above.
	authored := configuration.Resolve("packages/catalog/source/components/buttons/Button.tsx")
	if !authored.Enabled("consistency-require-type-suffix") {
		test.Fatal("the override leaked outside generated/, disabling the rule on authored code")
	}
}

// TestDoubleStarCrossesDirectoriesAndStarDoesNot is the distinction that decides whether an
// approximation loses findings.
//
// Treating `**` as `*` makes the generated override miss every nested file. Treating `*` as
// crossing slashes makes `modules/*` swallow a whole subtree and scope rules off files nobody
// excluded. The first is loud, the second is invisible.
func TestDoubleStarCrossesDirectoriesAndStarDoesNot(test *testing.T) {
	test.Parallel()
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/generated/**/*.ts", "a/b/generated/c/d/File.ts", true},
		{"**/generated/**/*.ts", "generated/File.ts", true},
		{"**/generated/**/*.ts", "a/generated/File.ts", true},
		{"**/generated/**/*.ts", "a/b/File.ts", false},
		{"**/generated/**/*.ts", "a/generated/c/File.tsx", false},

		{"modules/*", "modules/inventory", true},
		{"modules/*", "modules/inventory/Deep.ts", false},
		{"modules/**", "modules/inventory/Deep.ts", true},
		{"modules/**", "modules", true},

		{"*.ts", "File.ts", true},
		{"*.ts", "nested/File.ts", false},
	}

	for _, testCase := range cases {
		if got := Match(testCase.pattern, testCase.path); got != testCase.want {
			test.Errorf("Match(%q, %q) = %v, want %v", testCase.pattern, testCase.path, got, testCase.want)
		}
	}
}

// TestBraceExpansion covers `*.{ts,tsx}`, which is in the live configuration. A matcher that ignored braces
// would match neither extension while looking like it worked.
func TestBraceExpansion(test *testing.T) {
	test.Parallel()
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/generated/**/*.{ts,tsx}", "a/generated/b/File.ts", true},
		{"**/generated/**/*.{ts,tsx}", "a/generated/b/File.tsx", true},
		{"**/generated/**/*.{ts,tsx}", "a/generated/b/File.js", false},
		{"*.{ts,tsx}", "File.tsx", true},
		{"{a,b}/*.ts", "b/File.ts", true},
		{"{a,b}/*.ts", "c/File.ts", false},
		// Nested alternation, and an unbalanced brace that must not crash.
		{"{a,{b,c}}/File.ts", "c/File.ts", true},
		{"{unclosed/File.ts", "{unclosed/File.ts", true},
	}

	for _, testCase := range cases {
		if got := Match(testCase.pattern, testCase.path); got != testCase.want {
			test.Errorf("Match(%q, %q) = %v, want %v", testCase.pattern, testCase.path, got, testCase.want)
		}
	}
}

// TestEveryIgnorePatternBehaves runs an ignore list built from the shapes a project's list carries: a
// top-level folder with a `**` suffix, a dot directory at any depth, a nested worktree directory, a data
// directory and a file-suffix glob.
//
// Each shape fails differently when the matcher is wrong, so one of each is here rather than the one a
// reader thinks of first.
func TestEveryIgnorePatternBehaves(test *testing.T) {
	test.Parallel()
	ignore := []string{
		"test-fixtures/planted/**", "node_modules/**", "static/**", "**/.cache/**",
		"**/.parcel-cache/**", "**/.turbo/**", "**/.serverless/**", "**/out/**",
		"**/coverage/**", "**/*.bundle.js", ".idea/**", ".editor/worktrees/**",
		"data/**", "sandbox/**",
	}

	excluded := []string{
		"node_modules/lodash/index.d.ts",
		"test-fixtures/planted/Violation.ts",
		"packages/catalog/.cache/types/route.ts",
		"apps/kiosk/out/bundle.ts",
		"scripts/Indexer.bundle.js",
		"data/snapshots/shelf.ts",
		".editor/worktrees/scratch/File.ts",
	}
	for _, path := range excluded {
		if !MatchAny(ignore, path) {
			test.Errorf("%q should be ignored by the list but is not", path)
		}
	}

	// The half that matters more: authored source must not be swept up by an ignore pattern.
	kept := []string{
		"packages/catalog/source/components/buttons/Button.tsx",
		"modules/inventory/suppliers/SupplierAdapter.ts",
		"app/(shop-layout)/shop/aisles/page.tsx",
		"packages/catalog/source/utilities/Data.ts",
	}
	for _, path := range kept {
		if MatchAny(ignore, path) {
			test.Errorf("%q is authored source and must not be ignored", path)
		}
	}
}

// TestLaterOverridesWin pins the precedence both ESLint and oxlint use. Getting this backwards makes
// cohere disagree with the gate about which rules were supposed to run, which is the thing that
// blocks an honest acceptance diff.
func TestLaterOverridesWin(test *testing.T) {
	test.Parallel()
	configuration := &Configuration{
		Rules: map[string]RuleSetting{"a-rule": {Severity: SeverityError}},
		Overrides: []Override{
			{Files: []string{"modules/**"}, Rules: map[string]RuleSetting{"a-rule": {Severity: SeverityOff}}},
			{
				Files: []string{"modules/inventory/**"},
				Rules: map[string]RuleSetting{"a-rule": {Severity: SeverityError}},
			},
		},
	}

	if configuration.Resolve("modules/other/File.ts").Enabled("a-rule") {
		test.Fatal("the first override should have disabled the rule under modules/")
	}
	if !configuration.Resolve("modules/inventory/File.ts").Enabled("a-rule") {
		test.Fatal("the later override should have re-enabled the rule under modules/inventory/")
	}
}

// An override that re-states a rule with a bare severity keeps the options already in force for the
// file, as ESLint does and as a bare severity across `extends` already did. Found on api: its TS-file
// override `"prefer-const": "error"` dropped the Nexus tier's ignoreReadBeforeAssign in cohere only, so
// the two linters judged prefer-const differently on every TS file (#na0hgjz). An override that writes
// its own options still replaces them.
func TestABareSeverityInAnOverrideKeepsTheOptionsInForce(test *testing.T) {
	test.Parallel()
	inherited := []json.RawMessage{json.RawMessage(`{"ignoreReadBeforeAssign":true}`)}
	written := []json.RawMessage{json.RawMessage(`{"destructuring":"all"}`)}
	configuration := &Configuration{
		Rules: map[string]RuleSetting{"prefer-const": {Severity: SeverityError, Options: inherited}},
		Overrides: []Override{
			{Files: []string{"**/*.ts"}, Rules: map[string]RuleSetting{"prefer-const": {Severity: SeverityError}}},
			{
				Files: []string{"modules/written/**"},
				Rules: map[string]RuleSetting{"prefer-const": {Severity: SeverityError, Options: written}},
			},
		},
	}

	if options := configuration.Resolve("modules/File.ts").RawOptionsFor(
		"prefer-const",
	); len(options) != 1 || string(options[0]) != string(inherited[0]) {
		test.Errorf("a bare severity in an override dropped the options in force: got %s", options)
	}
	if options := configuration.Resolve("modules/written/File.ts").RawOptionsFor(
		"prefer-const",
	); len(options) != 1 || string(options[0]) != string(written[0]) {
		test.Errorf("an override's own options did not replace the ones in force: got %s", options)
	}
	if options := configuration.Resolve("modules/File.js").RawOptionsFor(
		"prefer-const",
	); len(options) != 1 || string(options[0]) != string(inherited[0]) {
		test.Errorf("a file no override matches lost its options: got %s", options)
	}
}

// TestOneFilesOverridesDoNotLeakIntoTheNext guards a real aliasing bug: sharing the base rule map
// across files makes the first override permanent for every file resolved afterward.
func TestOneFilesOverridesDoNotLeakIntoTheNext(test *testing.T) {
	test.Parallel()
	configuration := &Configuration{
		Rules: map[string]RuleSetting{"a-rule": {Severity: SeverityError}},
		Overrides: []Override{{
			Files: []string{"**/generated/**"},
			Rules: map[string]RuleSetting{"a-rule": {Severity: SeverityOff}},
		}},
	}

	configuration.Resolve("src/generated/File.ts")
	if !configuration.Resolve("src/authored/File.ts").Enabled("a-rule") {
		test.Fatal("resolving a generated file disabled the rule for a later authored file")
	}
}

// TestIgnoredFileRunsNoRulesAndSaysWhy proves exclusion is reportable rather than merely silent. A
// file skipped by ignorePatterns and a file with no findings are identical output otherwise.
func TestIgnoredFileRunsNoRulesAndSaysWhy(test *testing.T) {
	test.Parallel()
	configuration := &Configuration{
		Rules:          map[string]RuleSetting{"a-rule": {Severity: SeverityError}},
		IgnorePatterns: []string{"node_modules/**"},
	}

	resolved := configuration.Resolve("node_modules/thing/index.ts")
	if !resolved.Ignored {
		test.Fatal("an ignored path did not resolve as ignored")
	}
	if resolved.IgnoredBy != "node_modules/**" {
		test.Fatalf("the excluding pattern was not reported: %q", resolved.IgnoredBy)
	}
	if resolved.Enabled("a-rule") {
		test.Fatal("a rule ran on an ignored file")
	}
}

// TestAnIgnoreNamingTheTypeCheckKeepsItAndAPlainOneDoesNot holds the ruling of #cxeq6jw: a plain ignore is
// never checked at all, an entry with `"check": "Types"` keeps the type check for its paths, and where both match
// a path the explicit one wins, in either order, and is the one named as excluding it.
func TestAnIgnoreNamingTheTypeCheckKeepsItAndAPlainOneDoesNot(test *testing.T) {
	test.Parallel()
	for _, entries := range [][]IgnoreEntry{
		{{Pattern: "legacy/**"}, {Pattern: "legacy/models/**", Check: IgnoreCheckTypes}},
		{{Pattern: "legacy/models/**", Check: IgnoreCheckTypes}, {Pattern: "legacy/**"}},
	} {
		configuration := &Configuration{
			Rules:          map[string]RuleSetting{"a-rule": {Severity: SeverityError}},
			IgnorePatterns: IgnorePatternsFrom(entries),
			IgnoreEntries:  entries,
		}

		plain := configuration.Resolve("legacy/Old.ts")
		if !plain.Ignored || plain.TypesOnly {
			test.Errorf("%v: a file only the plain entry matches resolved %+v, want never checked",
				IgnorePatternsFrom(entries), plain)
		}

		both := configuration.Resolve("legacy/models/Model.ts")
		if !both.Ignored || !both.TypesOnly {
			test.Errorf("%v: a file both entries match resolved %+v, want ignored and type-checked",
				IgnorePatternsFrom(entries), both)
		}
		if both.IgnoredBy != "legacy/models/**" {
			test.Errorf("%v: a file both entries match names %q as excluding it, want the entry keeping types",
				IgnorePatternsFrom(entries), both.IgnoredBy)
		}
		if both.Enabled("a-rule") {
			test.Errorf("%v: a rule ran on a file an entry keeping types matched", IgnorePatternsFrom(entries))
		}

		if authored := configuration.Resolve("source/Authored.ts"); authored.Ignored || authored.TypesOnly {
			test.Errorf("%v: a file no entry matches resolved %+v, want checked as any other file is",
				IgnorePatternsFrom(entries), authored)
		}
	}

	// A configuration built from patterns alone has no entry to keep types.
	patternsAlone := &Configuration{IgnorePatterns: []string{"legacy/**"}}
	if resolved := patternsAlone.Resolve("legacy/Old.ts"); !resolved.Ignored || resolved.TypesOnly {
		test.Errorf("a pattern with no entry resolved %+v, want ignored and never checked", resolved)
	}
}

// TestAnUnconfiguredRuleDoesNotRun keeps adding a rule to the registry from silently enabling it
// across the whole tree.
func TestAnUnconfiguredRuleDoesNotRun(test *testing.T) {
	test.Parallel()
	configuration := &Configuration{Rules: map[string]RuleSetting{"known": {Severity: SeverityError}}}

	if configuration.Resolve("File.ts").Enabled("never-configured") {
		test.Fatal("a rule the config never mentions was treated as enabled")
	}
}

// TestBothRuleShapesLoad covers the 173 bare severities and the 9 that carry options.
func TestBothRuleShapesLoad(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, ".oxlintrc.json")
	contents := `{
		"rules": {
			"plain-rule": "error",
			"disabled-rule": "off",
			"configured-rule": ["error", {"ignoreRestArgs": true}]
		},
		"reasons": {"disabled-rule": "a fixture's off"},
		"ignorePatterns": ["dist/**"],
		"overrides": [{"files": ["**/generated/**/*.{ts,tsx}"], "rules": {"plain-rule": "off"}}]
	}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}

	loaded, loadError := Load(path)
	if loadError != nil {
		test.Fatalf("loading: %v", loadError)
	}

	if loaded.Rules["plain-rule"].Severity != SeverityError {
		test.Fatal("a bare severity did not load as error")
	}
	if loaded.Rules["disabled-rule"].Severity != SeverityOff {
		test.Fatal("an off rule did not load as off")
	}
	if loaded.Rules["configured-rule"].Severity != SeverityError {
		test.Fatal("a [severity, options] rule did not load its severity")
	}
	if len(loaded.Rules["configured-rule"].Options) == 0 {
		test.Fatal("a rule's options were dropped, which is how a rule ends up guarding nothing")
	}
	if len(loaded.Rules["plain-rule"].Options) != 0 {
		test.Fatal("a bare rule invented options it was never given")
	}
	if len(loaded.Overrides) != 1 || len(loaded.IgnorePatterns) != 1 {
		test.Fatalf("overrides or ignorePatterns did not load: %+v", loaded)
	}
}

// TestAnUnreadableConfigIsAnErrorNotAnEmptyConfiguration is the loudness guard. An empty config lints
// everything with nothing configured, which looks exactly like a clean run.
func TestAnUnreadableConfigIsAnErrorNotAnEmptyConfiguration(test *testing.T) {
	test.Parallel()
	if _, loadError := Load(filepath.Join(test.TempDir(), "absent.json")); loadError == nil {
		test.Fatal("a missing config file loaded successfully")
	}

	directory := test.TempDir()
	path := filepath.Join(directory, "broken.json")
	if writeError := os.WriteFile(path, []byte("{not json"), 0o644); writeError != nil {
		test.Fatalf("writing: %v", writeError)
	}
	if _, loadError := Load(path); loadError == nil {
		test.Fatal("a malformed config loaded successfully")
	}
}

// TestAnUnknownSeverityIsRefused keeps a typo from silently disabling a rule tree-wide.
func TestAnUnknownSeverityIsRefused(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, "config.json")
	if writeError := os.WriteFile(path, []byte(`{"rules":{"a-rule":"errrror"}}`), 0o644); writeError != nil {
		test.Fatalf("writing: %v", writeError)
	}
	if _, loadError := Load(path); loadError == nil {
		test.Fatal("an unknown severity was accepted, which would disable the rule silently")
	}
}

// TestUnimplementedTopLevelKeyIsRefused proves the front-door guard fires.
//
// `encoding/json` drops an unlisted key with no error, so before this guard a config could declare
// something and have it do nothing while every check passed. Three keys were in that state at once:
// `plugins`, `jsPlugins` and `settings`. None was found by a mechanism -- `plugins` surfaced while
// someone investigated why 40 rules ran on zero files, and the other two only because that
// investigation prompted a read of the whole file.
//
// The fixture uses a key nobody would add by accident, so a future config gaining a real key does
// not make this test wrong. What it asserts is the mechanism, not a particular key.
func TestUnimplementedTopLevelKeyIsRefused(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")
	contents := `{"rules": {"a-rule": "error"}, "notAKeyThisLoaderKnows": {"anything": 1}}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}

	_, loadError := Load(path)
	if loadError == nil {
		test.Fatal("a config declaring an unimplemented top-level key loaded successfully, so the key " +
			"was discarded silently and whatever it configures would never take effect")
	}
	if !strings.Contains(loadError.Error(), "notAKeyThisLoaderKnows") {
		test.Errorf("the error does not name the offending key, so a reader cannot act on it: %v", loadError)
	}

	// The control. The same config without the key must load, or the test above passes for the
	// wrong reason and this guard would reject every config equally.
	controlPath := filepath.Join(directory, "control.json")
	if writeError := os.WriteFile(controlPath, []byte(`{"rules": {"a-rule": "error"}}`), 0o644); writeError != nil {
		test.Fatalf("writing the control config: %v", writeError)
	}
	if _, loadError := Load(controlPath); loadError != nil {
		test.Fatalf("the control config failed to load, so the guard rejects more than it should: %v", loadError)
	}
}

// TestAGoBlockIsLeftToCohereGo: one Cohere.jsonc serves a repository holding both a tsconfig and
// a go.mod, so the TypeScript loader accepts cohere-go's block and reads none of its rules as its own.
func TestAGoBlockIsLeftToCohereGo(test *testing.T) {
	test.Parallel()
	path := filepath.Join(test.TempDir(), "Cohere.jsonc")
	contents := `{"rules": {"a-rule": "error"}, "go": {"rules": {"cohere-go/a-go-rule": ["warn", {"limit": 3}]}}}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}
	loaded, loadError := Load(path)
	if loadError != nil {
		test.Fatalf("a config with a go block was refused, so a repository holding both languages cannot lint "+
			"its TypeScript: %v", loadError)
	}
	if _, read := loaded.Rules["cohere-go/a-go-rule"]; read {
		test.Error("the go block's rule was read as a TypeScript rule")
	}
	if loaded.Rules["a-rule"].Severity != SeverityError {
		test.Errorf("the TypeScript rule beside the go block is %+v, want error", loaded.Rules["a-rule"])
	}
}

// TestIgnoredKeyWithoutAReasonIsRefused is the guard on the guard.
//
// The escape hatch for an unimplemented key is to record it as deliberately ignored. That hatch is
// only worth anything if using it costs a sentence of justification -- otherwise the fix for this
// error is to add a name to a map, which is the same silence with one more step.
//
// The map is package state rather than a parameter, so this exercises the check by adding an entry
// with an empty reason and removing it again. That is a mutation of shared state in a test, and it
// is done here rather than by restructuring the maps because the alternative is threading a
// parameter through `Load` for the sole benefit of this assertion.
// Not parallel: it adds an entry to the package's ignoredTopLevelKeys map, which Load reads for every
// top-level key it does not parse.
func TestIgnoredKeyWithoutAReasonIsRefused(test *testing.T) {
	const key = "keyRecordedWithNoReason"
	ignoredTopLevelKeys[key] = ""
	test.Cleanup(func() { delete(ignoredTopLevelKeys, key) })

	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")
	contents := `{"rules": {"a-rule": "error"}, "keyRecordedWithNoReason": true}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}

	_, loadError := Load(path)
	if loadError == nil {
		test.Fatal("a key listed as ignored with no reason loaded successfully; an entry with no " +
			"reason says only that somebody wanted the config to load")
	}
	if !strings.Contains(loadError.Error(), "no reason") {
		test.Errorf("the error does not say the reason is what is missing: %v", loadError)
	}
}

// TestEveryIgnoredKeyCarriesAReason holds the map itself to the standard the guard enforces.
//
// The test above proves an empty reason is refused at load time, which only helps if someone
// actually loads a config carrying that key. This asserts the invariant directly, so an entry added
// with no reason fails immediately rather than whenever a config happens to use it.
func TestEveryIgnoredKeyCarriesAReason(test *testing.T) {
	test.Parallel()
	if len(ignoredTopLevelKeys) == 0 {
		test.Fatal("no ignored keys are recorded, so this test asserts nothing")
	}
	for key, reason := range ignoredTopLevelKeys {
		if strings.TrimSpace(reason) == "" {
			test.Errorf("ignored key %q carries no reason", key)
		}
	}
}

// TestPluginsIsParsedRatherThanIgnored records that one of the three dropped keys is now implemented.
//
// `plugins` was discarded, then recorded as deliberately ignored, and is now parsed and acted on.
// Each of those is a different state and only the last is correct, so this asserts the current one
// rather than leaving the transition implicit. It also documents why `plugins` is absent from the
// known-dirty control below: it left that population by being fixed.
func TestPluginsIsParsedRatherThanIgnored(test *testing.T) {
	test.Parallel()
	if !parsedTopLevelKeys["plugins"] {
		test.Error("`plugins` is not parsed; it was implemented under #0ympke3 and a config declaring " +
			"it would be refused rather than honoured")
	}
	if _, ignored := ignoredTopLevelKeys["plugins"]; ignored {
		test.Error("`plugins` is recorded as deliberately ignored AND parsed; one of the two is stale " +
			"and a reader cannot tell which describes the behaviour")
	}
}

// TestTheThreeRealKeysWouldHaveBeenCaught is the known-dirty control.
//
// The refusal test above uses a synthetic key, which proves the mechanism and not that it would have
// caught the defect that motivated it. This runs the guard against the three keys that were actually
// being discarded from the live config -- `plugins`, `jsPlugins` and `settings` -- with each one
// temporarily removed from the ignored set, so a reader can see the guard produce the finding rather
// than trust that it would have.
//
// Without a control like this, the guard and a guard that fires only on names nobody uses look
// identical from a green suite.
// Not parallel: its subtests delete entries from the package's ignoredTopLevelKeys map, which Load reads
// for every top-level key it does not parse.
func TestTheThreeRealKeysWouldHaveBeenCaught(test *testing.T) {
	// `plugins` and `settings` were two of these and are no longer: each is implemented now, so it is
	// parsed rather than ignored and the decay guard below correctly refused to keep testing it
	// (`settings` since #gj5nm6e, read for better-tailwindcss). Removed here rather than by weakening
	// the guard, which is the whole point of the guard.
	for _, key := range []string{"jsPlugins"} {
		// Not parallel: each one deletes and restores an entry in the package's ignoredTopLevelKeys map, so
		// two at once would write the same map.
		test.Run(key, func(test *testing.T) {
			reason, recorded := ignoredTopLevelKeys[key]
			if !recorded {
				test.Fatalf("%q is no longer recorded as ignored, so this control is testing a key "+
					"that is not the one that was being dropped; either it was implemented, in "+
					"which case remove it from this list, or the entry was deleted", key)
			}
			delete(ignoredTopLevelKeys, key)
			test.Cleanup(func() { ignoredTopLevelKeys[key] = reason })

			directory := test.TempDir()
			path := filepath.Join(directory, "Cohere.jsonc")
			contents := `{"rules": {"a-rule": "error"}, "` + key + `": ["something"]}`
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatalf("writing the config: %v", writeError)
			}

			_, loadError := Load(path)
			if loadError == nil {
				test.Fatalf("a config declaring %q loaded successfully with the key unaccounted for; "+
					"this is the exact state the live config was in and nothing reported it", key)
			}
			if !strings.Contains(loadError.Error(), key) {
				test.Errorf("the error does not name %q: %v", key, loadError)
			}
		})
	}
}

// TestPluginDeclarationEnablesItsRules is the mechanism, on a config naming none of them.
func TestPluginDeclarationEnablesItsRules(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")
	contents := `{"plugins": ["react"], "rules": {"some-named-rule": "error"}}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}

	loaded, loadError := Load(path)
	if loadError != nil {
		test.Fatalf("loading: %v", loadError)
	}

	// A react rule nobody named must now be enabled, at warn.
	setting, enabled := loaded.Rules["react/no-children-prop"]
	if !enabled {
		test.Fatal("declaring the react plugin did not enable react/no-children-prop, which the real " +
			"oxlint binary reports on a tree whose config never names it")
	}
	if setting.Severity != SeverityWarn {
		test.Errorf("react/no-children-prop resolved at severity %v, want warn: `warn_correctness` "+
			"inserts Warn and reporting it louder than the gate does is a divergence", setting.Severity)
	}

	// A typescript rule must not be, since that plugin is not declared. Without this the test
	// passes for a resolver that enables everything.
	if _, enabled := loaded.Rules["typescript/no-extra-non-null-assertion"]; enabled {
		test.Error("a typescript rule was enabled by a config declaring only react, so the plugin " +
			"filter is not discriminating")
	}

	// Core rules arrive whatever is declared, because `ESLINT` is an empty bitflag upstream.
	if _, enabled := loaded.Rules["no-const-assign"]; !enabled {
		test.Error("no-const-assign was not enabled; core correctness rules are contributed " +
			"unconditionally and upstream states there is no way to disable them")
	}
}

// TestAnExplicitLineBeatsAPluginDefault pins the precedence.
//
// An explicit entry is a decision and a default is not. Getting this backwards would let a plugin
// declaration silently re-enable a rule someone deliberately turned off, which is the loudest way
// this feature could go wrong.
func TestAnExplicitLineBeatsAPluginDefault(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")
	contents := `{"plugins": ["react"], "rules": {"react/no-children-prop": "off"}, "reasons": {"react/no-children-prop": "turned off on purpose"}}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}

	loaded, loadError := Load(path)
	if loadError != nil {
		test.Fatalf("loading: %v", loadError)
	}
	if loaded.Rules["react/no-children-prop"].Severity != SeverityOff {
		test.Error("a plugin default overrode an explicit `off`, so declaring a plugin would silently " +
			"re-enable rules somebody decided to disable")
	}
}

// TestTheFormatBlockLoadsAndAnUnknownKeyBesideItStillDoesNot: the formatter's options live in the
// same file as the rules, under "format", and the linter must load around them. Accepting that one key
// must not loosen the guard, so an unknown key next to it is still refused and still named.
func TestTheFormatBlockLoadsAndAnUnknownKeyBesideItStillDoesNot(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")

	accepted := `{"rules": {"a-rule": "error"}, "format": {"printWidth": 120, "tabWidth": 4}}`
	if writeError := os.WriteFile(path, []byte(accepted), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}
	if _, loadError := Load(path); loadError != nil {
		test.Fatalf("a config carrying the formatter's options did not load: %v", loadError)
	}

	refused := `{"rules": {"a-rule": "error"}, "format": {"printWidth": 120}, "formatter": {}}`
	if writeError := os.WriteFile(path, []byte(refused), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}
	_, loadError := Load(path)
	if loadError == nil {
		test.Fatal("an unknown top-level key beside \"format\" loaded, so accepting format loosened the guard")
	}
	if !strings.Contains(loadError.Error(), "formatter") {
		test.Errorf("the refusal does not name the unknown key: %v", loadError)
	}
}

// A settings file says why beside what it sets (#jxjbf8z): a Cohere.jsonc with line and block comments and trailing
// commas loads as the same file without them would, through every source of its chain, a Nexus tier it extends among
// them.
func TestASettingsFileWithCommentsLoads(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	tier := filepath.Join(directory, "NexusCohere.jsonc")
	path := filepath.Join(directory, "Cohere.jsonc")
	for file, contents := range map[string]string{
		tier: "{\n\t// the tier's own\n\t\"rules\": {\"tier-rule\": \"error\",},\n}\n",
		path: "{\n\t\"extends\": \"./NexusCohere.jsonc\", /* the tier above */\n\t\"rules\": {\n\t\t// off until it " +
			"reads the generated files\n\t\t\"disabled-rule\": \"off\",\n\t},\n\t\"reasons\": {\"disabled-rule\": " +
			"\"a fixture's off\",},\n}\n",
	} {
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	loaded, loadError := Load(path)
	if loadError != nil {
		test.Fatalf("a settings file with comments didn't load: %v", loadError)
	}
	if loaded.Rules["disabled-rule"].Severity != SeverityOff || loaded.Rules["tier-rule"].Severity != SeverityError {
		test.Errorf("loaded %+v, want the file's off and its tier's error", loaded.Rules)
	}
}
