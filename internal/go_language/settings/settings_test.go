package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

const (
	parallelRule = "cohere-go/performance-require-parallel-test"
	namingRule   = "cohere-go/consistency-no-abbreviated-identifier"
)

var knownRules = []string{parallelRule, namingRule}

// fixtureRoot is the directory every fixture below sits in, written once for the package by TestMain.
var fixtureRoot string

// rootFixtures are cohere-go roots, each a directory holding the named files.
var rootFixtures = map[string]map[string]string{
	"workspace": {"go.work": "go 1.27\n\nuse .\n", "go.mod": "module example.com/workspace\n\ngo 1.27\n"},
	"module":    {"go.mod": "module example.com/module\n\ngo 1.27\n"},
	"configured": {
		"go.work":   "go 1.27\n\nuse .\n",
		"go.mod":    "module example.com/configured\n\ngo 1.27\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"go": {"rules": {"` + parallelRule + `": "off"}}}`),
	},
}

// fileFixtures are settings files named by an explicit path, written to files/<name>.json.
var fileFixtures = map[string]string{
	// The TypeScript linter's keys, a top-level format among them, beside no go block.
	"no-go-block": `{"rules": {"no-debugger": "error"}, "format": {"tabWidth": 4}}`,

	"every-shape": `{
		"format": {"tabWidth": 4},
		"go": {"rules": {
			"` + parallelRule + `": ["warn", {"limit": 3}],
			"` + namingRule + `": "warning"
		}}
	}`,
	"empty-rules": `{"go": {"rules": {}}}`,
	"departures": `{"go": {
		"rules": {"` + parallelRule + `": ["error", {"limit": 3}]},
		"departures": {"` + parallelRule + `": "Our suites share one database."}
	}}`,

	"go-format":          `{"go": {"format": {}, "rules": {}}}`,
	"go-other-key":       `{"go": {"rules": {}, "severity": "error", "extends": "x"}}`,
	"go-not-object":      `{"go": []}`,
	"go-null":            `{"go": null}`,
	"go-without-rules":   `{"go": {}}`,
	"rules-not-object":   `{"go": {"rules": ["error"]}}`,
	"unknown-rule":       `{"go": {"rules": {"cohere-go/performance-require-paralel-test": "error"}}}`,
	"unknown-severity":   `{"go": {"rules": {"` + parallelRule + `": "fatal"}}}`,
	"capital-severity":   `{"go": {"rules": {"` + parallelRule + `": "Error"}}}`,
	"array-bad-severity": `{"go": {"rules": {"` + parallelRule + `": ["deny"]}}}`,
	"number-value":       `{"go": {"rules": {"` + parallelRule + `": 2}}}`,
	"null-value":         `{"go": {"rules": {"` + parallelRule + `": null}}}`,
	"empty-array":        `{"go": {"rules": {"` + parallelRule + `": []}}}`,
	"three-elements":     `{"go": {"rules": {"` + parallelRule + `": ["error", {}, {}]}}}`,
	"string-options":     `{"go": {"rules": {"` + parallelRule + `": ["error", "always"]}}}`,
	"null-options":       `{"go": {"rules": {"` + parallelRule + `": ["error", null]}}}`,
	"top-level-array":    `[{"go": {"rules": {}}}]`,
	"top-level-null":     `null`,
	"malformed":          `{"go": {"rules": {}}`,

	"departures-not-object":  `{"go": {"rules": {}, "departures": ["` + parallelRule + `"]}}`,
	"departures-null":        `{"go": {"rules": {}, "departures": null}}`,
	"departure-blank-reason": `{"go": {"rules": {}, "departures": {"` + parallelRule + `": " \t "}}}`,
	"departure-empty-reason": `{"go": {"rules": {}, "departures": {"` + parallelRule + `": ""}}}`,

	// An off and its reason, and an off with none (#v11k0g2).
	"off-with-reason": `{"go": {
		"rules": {"` + parallelRule + `": "off"},
		"reasons": {"` + parallelRule + `": "Our suites share one database."}
	}}`,
	"off-without-reason": `{"go": {"rules": {"` + parallelRule + `": "off"}}}`,

	"reasons-not-object":  `{"go": {"rules": {}, "reasons": ["` + parallelRule + `"]}}`,
	"reason-unknown-rule": `{"go": {"rules": {}, "reasons": {"cohere-go/performance-require-paralel-test": "Why."}}}`,
	"reason-blank": `{"go": {"rules": {"` + parallelRule + `": "off"},
		"reasons": {"` + parallelRule + `": " "}}}`,
	"reason-not-string": `{"go": {"rules": {"` + parallelRule + `": "off"},
		"reasons": {"` + parallelRule + `": 2}}}`,
	"reason-for-a-rule-on": `{"go": {"rules": {"` + parallelRule + `": "warn"},
		"reasons": {"` + parallelRule + `": "Why."}}}`,
	"reason-beside-departure": `{"go": {
		"rules": {"` + parallelRule + `": "off"},
		"departures": {"` + parallelRule + `": "Why."},
		"reasons": {"` + parallelRule + `": "Why."}
	}}`,
	"departure-not-string": `{"go": {"rules": {}, "departures": {"` + parallelRule + `": 2}}}`,

	// The platforms checked beside the ones the files name (#ntamp9e).
	"targets":           `{"go": {"rules": {}, "targets": ["wasip1/wasm", "freebsd/arm64"]}}`,
	"targets-not-list":  `{"go": {"rules": {}, "targets": "wasip1/wasm"}}`,
	"target-removing":   `{"go": {"rules": {}, "targets": ["!windows/amd64"]}}`,
	"target-not-pair":   `{"go": {"rules": {}, "targets": ["windows"]}}`,
	"target-duplicate":  `{"go": {"rules": {}, "targets": ["wasip1/wasm", "wasip1/wasm"]}}`,
	"target-not-string": `{"go": {"rules": {}, "targets": [2]}}`,
	"departure-unknown-rule": `{"go": {"rules": {},
		"departures": {"cohere-go/performance-require-paralel-test": "x"}}}`,
}

// TestMain seals the machine's Go configuration (own_go_cache.Seal) before the fixtures are written and the tests run,
// as every test package's does, so a go any test here starts reads no runner's cache program, flags or go env file
// (#v0ncj77). It writes the fixtures once, and removes them once every test is done with them.
func TestMain(suite *testing.M) {
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		// Ignored: standard error is the only place left to say it, and the test binary exits next.
		fmt.Fprintf(os.Stderr, "sealing the Go configuration: %v\n", goCacheError)
		os.Exit(1)
	}
	root, createError := os.MkdirTemp("", "go-language-settings-")
	if createError != nil {
		// Ignored: standard error is the only place left to say it, and the test binary exits next.
		fmt.Fprintf(os.Stderr, "creating the fixture directory: %v\n", createError)
		os.Exit(1)
	}
	fixtureRoot = root
	writeError := writeFixtures()
	code := 1
	if writeError != nil {
		// Ignored: standard error is the only place left to say it, and the test binary exits next.
		fmt.Fprintf(os.Stderr, "writing the fixtures: %v\n", writeError)
	} else {
		code = suite.Run()
	}
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	if removeError := os.RemoveAll(root); removeError != nil {
		// Ignored: standard error is the only place left to say it, and the test binary exits next.
		fmt.Fprintf(os.Stderr, "removing the fixture directory %s: %v\n", root, removeError)
	}
	os.Exit(code)
}

func writeFixtures() error {
	files := map[string]string{}
	for directory, contents := range rootFixtures {
		for name, text := range contents {
			files[filepath.Join(directory, name)] = text
		}
	}
	for name, text := range fileFixtures {
		files[filepath.Join("files", name+".json")] = text
	}
	for relative, text := range files {
		path := filepath.Join(fixtureRoot, relative)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			return makeError
		}
		if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}

func filePath(name string) string {
	return filepath.Join(fixtureRoot, "files", name+".json")
}

// requireEveryRuleAtError holds a defaults result to its promise: every known rule present, at error, with
// no options.
func requireEveryRuleAtError(test *testing.T, loaded Settings) {
	test.Helper()
	if len(loaded.Rules) != len(knownRules) {
		test.Errorf("got %d rules, want every known rule (%d)", len(loaded.Rules), len(knownRules))
	}
	for _, name := range knownRules {
		setting, present := loaded.Rules[name]
		if !present || setting.Severity != SeverityError || setting.Options != nil {
			test.Errorf("rule %s is %+v (present %t), want error with no options", name, setting, present)
		}
	}
}

// TestNoConfigurationRunsEveryRuleAtErrorAndSaysWhere: the note names the file that makes the root a root, and the
// path a config would take, so a missing config never reads as a configured clean tree.
func TestNoConfigurationRunsEveryRuleAtErrorAndSaysWhere(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		root     string
		manifest string
	}{
		{root: "workspace", manifest: "go.work"},
		{root: "module", manifest: "go.mod"},
	} {
		test.Run(testCase.root, func(test *testing.T) {
			test.Parallel()
			root := filepath.Join(fixtureRoot, testCase.root)
			loaded, loadError := Load(root, "", knownRules, nil)
			if loadError != nil {
				test.Fatalf("loading with no config: %v", loadError)
			}
			requireEveryRuleAtError(test, loaded)
			want := "config: no Cohere.ts beside " + testCase.manifest + ", so every rule ran at " +
				"error; put one at " + filepath.Join(root, "Cohere.ts") + " to change that"
			if loaded.Note != want {
				test.Errorf("note is %q, want %q", loaded.Note, want)
			}
		})
	}
}

// TestTheConfigurationBesideTheRootIsRead: with no path named, the file beside go.work decides, and a read config
// carries no note.
func TestTheConfigurationBesideTheRootIsRead(test *testing.T) {
	test.Parallel()
	loaded, loadError := Load(filepath.Join(fixtureRoot, "configured"), "", knownRules, nil)
	if loadError != nil {
		test.Fatalf("loading the root's config: %v", loadError)
	}
	if loaded.Rules[parallelRule].Severity != SeverityOff {
		test.Errorf("%s is %+v, want off as the root's config says", parallelRule, loaded.Rules[parallelRule])
	}
	if loaded.Rules[namingRule].Severity != SeverityError {
		test.Errorf("%s is %+v, want error, since the config does not mention it", namingRule,
			loaded.Rules[namingRule])
	}
	if loaded.Note != "" {
		test.Errorf("note is %q, want none when a go block was read", loaded.Note)
	}
}

// TestAnExplicitPathWinsAndIsNeverReplacedByTheDefaults: a named file is read in place of the root's, and a
// named file that is missing is an error rather than a run at the defaults.
func TestAnExplicitPathWinsAndIsNeverReplacedByTheDefaults(test *testing.T) {
	test.Parallel()
	root := filepath.Join(fixtureRoot, "configured")

	named := filePath("no-go-block")
	loaded, loadError := Load(root, named, knownRules, nil)
	if loadError != nil {
		test.Fatalf("loading the named config: %v", loadError)
	}
	if !strings.Contains(loaded.Note, named) {
		test.Errorf("note is %q, want it to name the file the flag named, %s, over the root's", loaded.Note, named)
	}

	missing := filePath("absent")
	if _, missingError := Load(root, missing, knownRules, nil); missingError == nil {
		test.Errorf("a named config that does not exist loaded, so the run would go on at the defaults")
	} else if !strings.Contains(missingError.Error(), missing) ||
		!strings.Contains(missingError.Error(), "never replaced by the defaults") {
		test.Errorf("the refusal %q does not name %s and say the defaults are not used", missingError, missing)
	}
}

// TestAFileWithNoGoBlockRunsEveryRuleAtError: the TypeScript linter's keys, a top-level format among them,
// are not this loader's to refuse, and the note names the file that has no go block.
func TestAFileWithNoGoBlockRunsEveryRuleAtError(test *testing.T) {
	test.Parallel()
	path := filePath("no-go-block")
	loaded, loadError := Load(fixtureRoot, path, knownRules, nil)
	if loadError != nil {
		test.Fatalf("a file with the TypeScript linter's keys and no go block was refused: %v", loadError)
	}
	requireEveryRuleAtError(test, loaded)
	want := "config: " + path + " has no go block, so every rule ran at error"
	if loaded.Note != want {
		test.Errorf("note is %q, want %q", loaded.Note, want)
	}
}

// TestEveryAcceptedShapeLoads: a bare severity, warn and warning alike, and an array with an options object,
// whose bytes reach the rule as written. An empty rules object is a config read, so it carries no note.
func TestEveryAcceptedShapeLoads(test *testing.T) {
	test.Parallel()
	loaded, loadError := Load(fixtureRoot, filePath("every-shape"), knownRules, nil)
	if loadError != nil {
		test.Fatalf("loading every accepted shape: %v", loadError)
	}
	parallel := loaded.Rules[parallelRule]
	if parallel.Severity != SeverityWarning {
		test.Errorf("%s has severity %q, want warning from \"warn\"", parallelRule, parallel.Severity)
	}
	var compacted bytes.Buffer
	if compactError := json.Compact(&compacted, parallel.Options); compactError != nil ||
		compacted.String() != `{"limit":3}` {
		test.Errorf("%s has options %s, want {\"limit\": 3}", parallelRule, parallel.Options)
	}
	naming := loaded.Rules[namingRule]
	if naming.Severity != SeverityWarning || naming.Options != nil {
		test.Errorf("%s is %+v, want warning with no options", namingRule, naming)
	}
	if loaded.Note != "" {
		test.Errorf("note is %q, want none when a go block was read", loaded.Note)
	}

	empty, emptyError := Load(fixtureRoot, filePath("empty-rules"), knownRules, nil)
	if emptyError != nil {
		test.Fatalf("loading an empty rules object: %v", emptyError)
	}
	requireEveryRuleAtError(test, empty)
	if empty.Note != "" {
		test.Errorf("note is %q, want none when a go block was read", empty.Note)
	}

	for spelled, want := range map[string]Severity{
		`"error"`: SeverityError, `"warn"`: SeverityWarning, `"warning"`: SeverityWarning, `"off"`: SeverityOff,
		`["error"]`: SeverityError, `["off", {}]`: SeverityOff,
	} {
		setting, settingError := parseRuleSetting(json.RawMessage(spelled))
		if settingError != nil || setting.Severity != want {
			test.Errorf("%s read as %+v (%v), want %s", spelled, setting, settingError, want)
		}
	}
}

// TestADeparturesObjectLoads: each departure's reason reaches the settings as written, keyed by its rule, and a
// file that gives none carries none.
func TestADeparturesObjectLoads(test *testing.T) {
	test.Parallel()
	loaded, loadError := Load(fixtureRoot, filePath("departures"), knownRules, nil)
	if loadError != nil {
		test.Fatalf("loading a departures object: %v", loadError)
	}
	if len(loaded.Departures) != 1 || loaded.Departures[parallelRule] != "Our suites share one database." {
		test.Errorf("departures read as %v, want %s's reason alone", loaded.Departures, parallelRule)
	}
	if loaded.Rules[parallelRule].Severity != SeverityError {
		test.Errorf("%s is %+v, want error beside its departure", parallelRule, loaded.Rules[parallelRule])
	}
	none, noneError := Load(fixtureRoot, filePath("every-shape"), knownRules, nil)
	if noneError != nil {
		test.Fatalf("loading a file with no departures: %v", noneError)
	}
	if len(none.Departures) != 0 {
		test.Errorf("a file with no departures read as %v", none.Departures)
	}
}

// TestTheSeveritySpellingsAreTheLoaders: the schema offers SeveritySpellings, so each must load and a
// spelling outside them, the TypeScript loader's extra ones and a capitalized one among them, must not.
func TestTheSeveritySpellingsAreTheLoaders(test *testing.T) {
	test.Parallel()
	for _, spelling := range SeveritySpellings {
		if _, severityError := parseSeverity(json.RawMessage(`"` + spelling + `"`)); severityError != nil {
			test.Errorf("the schema offers %q and the loader refuses it: %v", spelling, severityError)
		}
	}
	for _, refused := range []string{"allow", "deny", "Error", "fatal", ""} {
		if _, severityError := parseSeverity(json.RawMessage(`"` + refused + `"`)); severityError == nil {
			test.Errorf("the loader accepts %q, which the schema does not offer", refused)
		}
	}
}

// TestEveryBadShapeIsRefusedByName: each refusal names the file and the key, so the fix is one edit.
func TestEveryBadShapeIsRefusedByName(test *testing.T) {
	test.Parallel()
	for name, fragments := range map[string][]string{
		"go-format":          {`"format"`, "gofmt"},
		"go-other-key":       {`"extends", "severity"`, `takes "rules"`},
		"go-not-object":      {"the go block is not an object"},
		"go-null":            {"the go block is not an object"},
		"go-without-rules":   {"no rules object"},
		"rules-not-object":   {"rules is not an object"},
		"unknown-rule":       {`"cohere-go/performance-require-paralel-test"`, "not a rule cohere-go knows"},
		"unknown-severity":   {parallelRule, `"fatal"`},
		"capital-severity":   {parallelRule, `"Error"`},
		"array-bad-severity": {parallelRule, `"deny"`},
		"number-value":       {parallelRule, "is 2"},
		"null-value":         {parallelRule, "is null"},
		"empty-array":        {parallelRule, "empty array"},
		"three-elements":     {parallelRule, "3 elements"},
		"string-options":     {parallelRule, `"always"`, "not an object"},
		"null-options":       {parallelRule, "null", "not an object"},
		"top-level-array":    {"the top level is not an object"},
		"top-level-null":     {"the top level is not an object"},
		"malformed":          {"unexpected end of JSON input"},

		"departures-not-object":  {"departures is", "not an object"},
		"departures-null":        {"departures is null", "not an object"},
		"departure-unknown-rule": {`"cohere-go/performance-require-paralel-test"`, "not a rule cohere-go knows"},
		"departure-blank-reason": {parallelRule, "blank reason"},
		"departure-empty-reason": {parallelRule, "blank reason"},
		"departure-not-string":   {parallelRule, "is 2", "not a reason written as a string"},

		"reasons-not-object":      {"reasons is", "not an object"},
		"reason-unknown-rule":     {`"cohere-go/performance-require-paralel-test"`, "not a rule cohere-go knows"},
		"reason-blank":            {parallelRule, "give no reason"},
		"reason-not-string":       {parallelRule, "is 2", "not a sentence written as a string"},
		"reason-for-a-rule-on":    {parallelRule, "do not turn off"},
		"reason-beside-departure": {parallelRule, `both "reasons" and "departures"`},

		"targets-not-list":  {`"wasip1/wasm"`, "not a list of `GOOS/GOARCH` pairs"},
		"target-removing":   {`"!windows/amd64"`, "taking a platform away"},
		"target-not-pair":   {`"windows"`, "not a `GOOS/GOARCH` pair"},
		"target-duplicate":  {`"wasip1/wasm"`, "twice"},
		"target-not-string": {"2", "not a `GOOS/GOARCH` pair written as a string"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			path := filePath(name)
			_, loadError := Load(fixtureRoot, path, knownRules, nil)
			if loadError == nil {
				test.Fatalf("%s loaded, and it should be refused", fileFixtures[name])
			}
			for _, fragment := range append([]string{path}, fragments...) {
				if !strings.Contains(loadError.Error(), fragment) {
					test.Errorf("the refusal %q does not say %q", loadError, fragment)
				}
			}
		})
	}
}

// ourModule and outsideModule are module paths on either side of our_tiers.ModulePrefix.
const (
	ourModule     = "github.com/system-inc/example"
	outsideModule = "example.com/outside"
)

// TestAnOffSaysWhyInsideOurTiers: in a root governing a module of ours, an off with no reason is refused, naming the
// rule and the module that made the root ours, and an off with its reason loads, the reason keyed by its rule. Outside
// our tiers the same unexplained off loads, with no reason held (#v11k0g2). In a workspace of two modules, one ours,
// the block governs both, so the module of ours holds its every off to a reason.
func TestAnOffSaysWhyInsideOurTiers(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name        string
		fixture     string
		modulePaths []string
		refused     bool
	}{
		{name: "ours, no reason", fixture: "off-without-reason", modulePaths: []string{ourModule}, refused: true},
		{name: "ours, a reason", fixture: "off-with-reason", modulePaths: []string{ourModule}},
		{name: "outside, no reason", fixture: "off-without-reason", modulePaths: []string{outsideModule}},
		{name: "outside, a reason", fixture: "off-with-reason", modulePaths: []string{outsideModule}},
		{name: "no module read, no reason", fixture: "off-without-reason"},
		{name: "a workspace with one of ours, no reason", fixture: "off-without-reason",
			modulePaths: []string{outsideModule, ourModule}, refused: true},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			loaded, loadError := Load(fixtureRoot, filePath(testCase.fixture), knownRules, testCase.modulePaths)
			if testCase.refused {
				if loadError == nil {
					test.Fatalf("an off with no reason loaded in a root governing %v", testCase.modulePaths)
				}
				for _, fragment := range []string{parallelRule, ourModule, `"reasons"`} {
					if !strings.Contains(loadError.Error(), fragment) {
						test.Errorf("the refusal %q does not say %q", loadError, fragment)
					}
				}
				return
			}
			if loadError != nil {
				test.Fatalf("loading: %v", loadError)
			}
			if loaded.Rules[parallelRule].Severity != SeverityOff {
				test.Errorf("%s is %+v, want off", parallelRule, loaded.Rules[parallelRule])
			}
			want := ""
			if testCase.fixture == "off-with-reason" {
				want = "Our suites share one database."
			}
			if got := loaded.OffReasons[parallelRule]; got != want {
				test.Errorf("the reason held for %s is %q, want %q", parallelRule, got, want)
			}
		})
	}
}

// TestTheGoBlocksTargetsLoadInTheOrderWritten: the targets a go block lists load as written, each `GOOS/GOARCH`, for
// build selection to check beside the platforms the files name (#ntamp9e), and a block without them names none.
func TestTheGoBlocksTargetsLoadInTheOrderWritten(test *testing.T) {
	test.Parallel()
	loaded, loadError := Load(fixtureRoot, filePath("targets"), knownRules, nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	if !slices.Equal(loaded.Targets, []string{"wasip1/wasm", "freebsd/arm64"}) {
		test.Errorf("the targets loaded as %v, want wasip1/wasm and freebsd/arm64 as written", loaded.Targets)
	}
	empty, emptyError := Load(fixtureRoot, filePath("empty-rules"), knownRules, nil)
	if emptyError != nil {
		test.Fatal(emptyError)
	}
	if len(empty.Targets) != 0 {
		test.Errorf("a block with no targets loaded %v", empty.Targets)
	}
}

// A root holding the retired CohereSettings.json and no Cohere.jsonc is refused by name, never run on the defaults,
// which would be green over the settings the file meant.
func TestARetiredSettingsFileAloneIsRefused(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	files := map[string]string{"go.mod": "module example.com/retired\n", "CohereSettings.json": "{}"}
	for name, contents := range files {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	_, loadError := Load(root, "", knownRules, nil)
	if !errors.Is(loadError, settings_file.ErrorRetired) ||
		!strings.Contains(loadError.Error(), "CohereSettings.json is no longer read; rename it Cohere.jsonc") {
		test.Fatalf("loading beside a lone CohereSettings.json gave %v, want its refusal", loadError)
	}
}

// The go block of a Cohere.ts that says why in comments, with trailing commas, reads as it would without them
// (#jxjbf8z), for Load and for ReadTargets alike.
func TestAGoBlockWithCommentsIsRead(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	contents := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n\t// the go block\n\tgo: {\n\t\trules: {'" + parallelRule +
		"': 'off',}, /* why: a fixture */\n\t\treasons: {'" + parallelRule +
		"': \"a fixture's off\",},\n\t\ttargets: ['linux/amd64',],\n\t},\n} satisfies CohereConfigurationInterface;\n"
	for name, text := range map[string]string{"go.mod": "module example.com/commented\n\ngo 1.27\n",
		"Cohere.ts": contents} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	loaded, loadError := Load(root, "", knownRules, nil)
	if loadError != nil {
		test.Fatalf("a go block with comments didn't load: %v", loadError)
	}
	if loaded.Rules[parallelRule].Severity != SeverityOff {
		test.Errorf("%s is %+v, want off as the commented block says", parallelRule, loaded.Rules[parallelRule])
	}
	targets, targetsError := ReadTargets(root, "")
	if targetsError != nil || !slices.Equal(targets, []string{"linux/amd64"}) {
		test.Errorf("the targets read as %q (%v), want linux/amd64", targets, targetsError)
	}
}

// A root holding both of the settings file's names is refused before cohere-go reads either, as the driver refuses it,
// so the Go child never reads Cohere.ts alone while a Cohere.jsonc beside it says other settings (#znqn563).
func TestARootHoldingBothSettingsNamesIsRefused(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{
		"go.mod":       "module example.com/both\n",
		"Cohere.jsonc": `{"go": {"rules": {}}}`,
		"Cohere.ts":    "export default {};\n",
	} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if _, loadError := Load(root, "", nil, nil); !errors.Is(loadError, settings_file.ErrorBothSettingsFiles) {
		test.Errorf("Load gave %v, want a refusal wrapping ErrorBothSettingsFiles", loadError)
	}
	if _, targetsError := ReadTargets(root, ""); !errors.Is(targetsError, settings_file.ErrorBothSettingsFiles) {
		test.Errorf("ReadTargets gave %v, want a refusal wrapping ErrorBothSettingsFiles", targetsError)
	}
}

// writeRepositoryTree writes files, by slash path below root, and a `.git` directory at root, which makes it a
// repository's root to the resolver of the governing settings.
func writeRepositoryTree(test *testing.T, root string, files map[string]string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Join(root, ".git"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// A Go root below its repository's root is governed by the Cohere.ts at the repository's root, as the format walk and
// the census read it (#r1wsj43): its go block's rules and targets are the root's, the placed packages read from its
// directory, and every folder's names on the way up are candidates a replay watches, with a `.git` in each folder
// between. With none at the repository's root the defaults say where one would go.
func TestAGoRootBelowItsRepositorysRootReadsTheRootsGoBlock(test *testing.T) {
	test.Parallel()
	repository := test.TempDir()
	writeRepositoryTree(test, repository, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"go": {"rules": {"` + parallelRule + `": "off"}, "targets": ["linux/amd64"]}}`,
		),
		"tools/bench/go.mod": "module example.com/bench\n\ngo 1.27\n",
	})
	module := filepath.Join(repository, "tools", "bench")
	loaded, loadError := Load(module, "", knownRules, nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	if loaded.Rules[parallelRule].Severity != SeverityOff || loaded.File != filepath.Join(repository, "Cohere.ts") {
		test.Errorf("%s is %+v read from %s, want off as the repository root's Cohere.ts says", parallelRule,
			loaded.Rules[parallelRule], loaded.File)
	}
	if targets, targetsError := ReadTargets(module, ""); targetsError != nil ||
		!slices.Equal(targets, []string{"linux/amd64"}) {
		test.Errorf("the targets read as %q (%v), want the repository root's linux/amd64", targets, targetsError)
	}
	candidates, candidatesError := Candidates(module)
	if candidatesError != nil {
		test.Fatal(candidatesError)
	}
	for _, directory := range []string{module, filepath.Join(repository, "tools"), repository} {
		for _, name := range settings_file.FileNames {
			if !slices.Contains(candidates, filepath.Join(directory, name)) {
				test.Errorf("the candidates do not name %s: %v", filepath.Join(directory, name), candidates)
			}
		}
	}
	// A `.git` created in a folder between would make it the repository whose settings govern the module.
	for _, directory := range []string{module, filepath.Join(repository, "tools")} {
		if !slices.Contains(candidates, filepath.Join(directory, ".git")) {
			test.Errorf("the candidates do not name %s: %v", filepath.Join(directory, ".git"), candidates)
		}
	}

	unsettled := test.TempDir()
	writeRepositoryTree(test, unsettled, map[string]string{"bench/go.mod": "module example.com/bench\n\ngo 1.27\n"})
	defaulted, defaultedError := Load(filepath.Join(unsettled, "bench"), "", knownRules, nil)
	if defaultedError != nil {
		test.Fatal(defaultedError)
	}
	requireEveryRuleAtError(test, defaulted)
	want := "config: no Cohere.ts at the root of the repository go.mod is in, so every rule ran at error; put " +
		"one at " + filepath.Join(unsettled, "Cohere.ts") + " to change that"
	if defaulted.Note != want {
		test.Errorf("note is %q, want %q", defaulted.Note, want)
	}
}

// A Cohere.ts beside a go.mod below its repository's root is a plain folder's, refused by name by every reader of the
// go block, never read for its rules while the repository's root says others (#r1wsj43).
func TestAGoRootsOwnCohereTsBelowItsRepositorysRootIsRefused(test *testing.T) {
	test.Parallel()
	repository := test.TempDir()
	writeRepositoryTree(test, repository, map[string]string{
		"Cohere.ts":          settings_fixture.CohereTypeScript(`{"go": {"rules": {}}}`),
		"tools/go.mod":       "module example.com/tools\n\ngo 1.27\n",
		"tools/Cohere.ts":    settings_fixture.CohereTypeScript(`{"go": {"rules": {"` + parallelRule + `": "off"}}}`),
		"tools/sub/Thing.go": "package sub\n",
	})
	tools := filepath.Join(repository, "tools")
	if _, loadError := Load(tools, "", knownRules, nil); !errors.Is(loadError, settings_file.ErrorPlainFolderSettings) {
		test.Errorf("Load gave %v, want the refusal of tools/Cohere.ts", loadError)
	}
	if _, targetsError := ReadTargets(tools, ""); !errors.Is(targetsError, settings_file.ErrorPlainFolderSettings) {
		test.Errorf("ReadTargets gave %v, want the refusal of tools/Cohere.ts", targetsError)
	}
}
