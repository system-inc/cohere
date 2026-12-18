package driver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// `--print-configuration` answers what runs on a file, rule by registered rule, in ESLint's shape, so a parity
// check can diff the two linters (#mnmx9s4). The cases are the ones a key listing gets wrong: an
// override turning a rule off for one path, a rule nobody configured, and a core rule configured only
// through its typescript-eslint twin's key.
func TestPrintConfigResolvesEveryRegisteredRuleForAFile(test *testing.T) {
	test.Parallel()
	lintConfiguration := &settings.Configuration{
		Root: "/repository",
		Rules: map[string]settings.RuleSetting{
			"max-classes-per-file": {
				Severity: settings.SeverityError,
				Options:  []json.RawMessage{json.RawMessage(`{"ignoreExpressions":true}`)},
			},
			"@typescript-eslint/no-invalid-this": {Severity: settings.SeverityError},
			"no-var":                             {Severity: settings.SeverityWarn},
		},
		Overrides: []settings.Override{{
			Files: []string{"**/*.Test.ts"},
			Rules: map[string]settings.RuleSetting{"no-var": {Severity: settings.SeverityOff}},
		}},
	}

	printed := func(path string) map[string][]json.RawMessage {
		return resolvedConfigRules(lintConfiguration.Resolve(path))
	}

	sourceFile := printed("/repository/source/Thing.ts")
	if got := sourceFile["max-classes-per-file"]; len(got) != 2 ||
		string(got[0]) != "2" ||
		compacted(test, got[1]) != `{"ignoreExpressions":true}` {
		test.Errorf("max-classes-per-file printed as %s, want [2, {\"ignoreExpressions\":true}]", got)
	}
	if got := sourceFile["no-var"]; len(got) != 1 || string(got[0]) != "1" {
		test.Errorf("no-var printed as %s, want [1]", got)
	}
	// The core rule has no key of its own and runs through its twin's, as the resolver decides.
	if got := sourceFile["no-invalid-this"]; len(got) != 1 || string(got[0]) != "2" {
		test.Errorf("core no-invalid-this printed as %s, want [2] through its twin's key", got)
	}
	if _, printedAtAll := sourceFile["no-debugger"]; printedAtAll {
		test.Error("a rule nobody configured was printed")
	}

	testFile := printed("/repository/source/Thing.Test.ts")
	if got := testFile["no-var"]; len(got) != 1 || string(got[0]) != "0" {
		test.Errorf("no-var on a test file printed as %s, want [0] from the override", got)
	}
}

// compacted renders a JSON element without the indentation the printer adds.
func compacted(test *testing.T, raw json.RawMessage) string {
	test.Helper()
	var buffer bytes.Buffer
	if compactError := json.Compact(&buffer, raw); compactError != nil {
		test.Fatal(compactError)
	}
	return buffer.String()
}

// The fixture goes through the command, in process, including settings validation and the TypeScript program.
// A module local and a nonmatching override are controls against over-reporting the file's context.
func TestPrintConfigExplainsAFile(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	settings := `{"extends":"./Base.json","settings":{"better-tailwindcss":{"entryPoint":"./theme.css","attributes":["className"],"callees":["cn"]}},"rules":{"no-var":"warn","better-tailwindcss/no-unknown-classes":"error","nexus/require-await":"error","nexus/no-use-before-define":"warn","nexus/logical-assignment-operators":"error","nexus/no-implicit-coercion":"error","nexus/max-classes-per-file":["error",2]},"departures":{"no-var":"migration"},"overrides":[{"files":["Thing.ts"],"rules":{"no-var":"off"},"reason":"generated fixture"},{"files":["Other.ts"],"rules":{"no-var":"error","better-tailwindcss/no-unknown-classes":"off"},"reason":"other files"}]}`
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"ESNext","lib":["ES2022"],"strict":true},"include":["**/*.ts"]}`,
		"Globals.d.ts":  "declare const projectGlobal: string;\n",
		"Thing.ts":      "export const thing = projectGlobal;\n",
		"Other.ts":      "const other = projectGlobal;\n",
		"theme.css":     "@import 'tailwindcss';\n",
		"Base.json":     `{"extends":"cohere:adamic","rules":{"no-var":"error"}}`,
		"Cohere.ts":     settings_fixture.CohereTypeScript(settings),
	})
	run := func(file string) ([]byte, int) {
		test.Helper()
		// The view as asked, so not runCohereInProcess, which adds --verbose.
		output, code := runInProcess(test, root, nil, "--print-configuration", file)
		return []byte(output), code
	}
	output, code := run("Thing.ts")
	if code != 0 {
		test.Fatalf("print-configuration: exit %d\n%s", code, output)
	}
	var doc map[string]json.RawMessage
	if decodeError := json.Unmarshal(output, &doc); decodeError != nil {
		test.Fatalf("JSON: %v\n%s", decodeError, output)
	}
	previous := -1
	for _, section := range []string{"settings", "languageOptions", "overrides", "departures", "ruleAliases", "rules"} {
		position := bytes.Index(output, []byte("\n  \""+section+"\": "))
		if position < 0 {
			test.Errorf("missing section %s", section)
		} else if position <= previous {
			test.Errorf("section %s out of order", section)
		}
		previous = position
	}
	// The settings are read whole: a key printed beyond these in a plugin's settings fails the decode, and a
	// plugin beyond this one fails the comparison.
	type tailwindSettings struct {
		EntryPoint          string
		Attributes, Callees []string
	}
	var printedSettings map[string]tailwindSettings
	settingsDecoder := json.NewDecoder(bytes.NewReader(doc["settings"]))
	settingsDecoder.DisallowUnknownFields()
	wantSettings := map[string]tailwindSettings{
		"better-tailwindcss": {EntryPoint: "./theme.css", Attributes: []string{"className"}, Callees: []string{"cn"}},
	}
	if decodeError := settingsDecoder.Decode(&printedSettings); decodeError != nil {
		test.Errorf("settings: %v", decodeError)
	} else if !reflect.DeepEqual(printedSettings, wantSettings) {
		test.Errorf("settings = %s, want %+v", doc["settings"], wantSettings)
	}
	var language struct {
		SourceType, Target, Tsconfig string
		Globals                      map[string][]string
	}
	if decodeError := json.Unmarshal(doc["languageOptions"], &language); decodeError != nil {
		test.Error(decodeError)
	}
	if language.SourceType != "module" ||
		language.Target != "es2022" ||
		language.Tsconfig != filepath.Join(root, "tsconfig.json") {
		test.Errorf("language options = %+v", language)
	}
	if got := language.Globals["projectGlobal"]; !reflect.DeepEqual(
		got,
		[]string{filepath.Join(root, "Globals.d.ts")},
	) {
		test.Errorf("projectGlobal declarations = %v", got)
	}
	if _, ok := language.Globals["thing"]; ok {
		test.Error("module local printed as global")
	}
	var overrides []struct {
		Index        int
		Files        []string
		Reason, File string
		Rules        map[string][]json.RawMessage
	}
	if decodeError := json.Unmarshal(doc["overrides"], &overrides); decodeError != nil {
		test.Error(decodeError)
	}
	if len(overrides) != 1 {
		test.Errorf("overrides = %s", doc["overrides"])
	} else if overrides[0].Index != 0 ||
		overrides[0].Reason != "generated fixture" ||
		overrides[0].File != filepath.Join(root, "Cohere.ts") ||
		!reflect.DeepEqual(overrides[0].Files, []string{"Thing.ts"}) ||
		!reflect.DeepEqual(overrides[0].Rules["no-var"], []json.RawMessage{json.RawMessage("0")}) {
		test.Errorf("matched override = %+v", overrides[0])
	}
	var departures map[string]struct{ File, Reason string }
	if decodeError := json.Unmarshal(doc["departures"], &departures); decodeError != nil {
		test.Error(decodeError)
	}
	if len(departures) != 1 ||
		departures["no-var"].Reason != "migration" ||
		departures["no-var"].File != filepath.Join(root, "Cohere.ts") {
		test.Errorf("departures = %s", doc["departures"])
	}
	var rules map[string][]json.RawMessage
	var aliases map[string]string
	if decodeError := json.Unmarshal(doc["rules"], &rules); decodeError != nil {
		test.Error(decodeError)
	}
	if decodeError := json.Unmarshal(doc["ruleAliases"], &aliases); decodeError != nil {
		test.Error(decodeError)
	}
	for _, name := range []string{
		"require-await",
		"no-use-before-define",
		"logical-assignment-operators",
		"no-implicit-coercion",
		"max-classes-per-file",
	} {
		if len(rules[name]) == 0 ||
			!reflect.DeepEqual(rules["nexus/"+name], rules[name]) ||
			aliases["nexus/"+name] != name {
			test.Errorf(
				"alias nexus/%s = %s -> %q, core = %s",
				name,
				rules["nexus/"+name],
				aliases["nexus/"+name],
				rules[name],
			)
		}
	}
	if got := rules["no-var"]; len(got) != 1 || string(got[0]) != "0" {
		test.Errorf("resolved no-var = %s", got)
	}
	if again, code := run("Thing.ts"); code != 0 || !bytes.Equal(output, again) {
		test.Errorf("unstable repeat: exit %d", code)
	}
	other, code := run("Other.ts")
	if code != 0 {
		test.Fatalf("other file: exit %d\n%s", code, other)
	}
	var otherDoc struct {
		Settings        map[string]json.RawMessage
		LanguageOptions struct{ SourceType string }
	}
	if decodeError := json.Unmarshal(other, &otherDoc); decodeError != nil {
		test.Error(decodeError)
	}
	if len(otherDoc.Settings) != 0 || otherDoc.LanguageOptions.SourceType != "script" {
		test.Errorf("other file's settings/sourceType = %+v", otherDoc)
	}
	helpText, _ := runInProcess(test, test.TempDir(), nil, "--help")
	for _, phrase := range []string{"plugin package versions", "parser names", "settings.react"} {
		if !strings.Contains(helpText, phrase) {
			test.Errorf("help does not explain %s", phrase)
		}
	}
	// The real lint path refuses React settings; inspection must refuse them too, never print them.
	bad := strings.Replace(settings, `"settings":{`, `"settings":{"react":{"version":"19.2"},`, 1)
	if writeError := os.WriteFile(
		filepath.Join(root, "Cohere.ts"),
		[]byte(settings_fixture.CohereTypeScript(bad)),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	if output, code := run("Thing.ts"); code == 0 || !bytes.Contains(output, []byte(`"react"`)) {
		test.Errorf("unread React settings were not refused: exit %d\n%s", code, output)
	}
}

// A reader not known to the command must work just like today's readers, without registering global
// test state. Its split also supplies an off rule's key, which must not leak into this file's settings.
func TestPrintConfigSettingsReaders(test *testing.T) {
	test.Parallel()
	base := rule.OptionsBase{Settings: map[string]json.RawMessage{
		"future-plugin": json.RawMessage(`{"read":"yes","off":"no"}`),
		"unregistered":  json.RawMessage(`{"ignored":true}`),
	}}
	registrations := []rule.SettingsRegistration{{
		Namespaces: []string{"future-plugin", "future-alias"},
		Split: func(raw []byte) (map[string]json.RawMessage, error) {
			var keys map[string]json.RawMessage
			if decodeError := json.Unmarshal(raw, &keys); decodeError != nil {
				return nil, decodeError
			}
			return map[string]json.RawMessage{
				"future/read": json.RawMessage(`{"read":` + string(keys["read"]) + `}`),
				"future/off":  json.RawMessage(`{"off":` + string(keys["off"]) + `}`),
			}, nil
		},
	}}
	resolved := settings.Resolved{Rules: map[string]settings.RuleSetting{
		"future/read": {Severity: settings.SeverityWarn},
		"future/off":  {Severity: settings.SeverityOff},
	}}
	fileSettings, settingsForFileError := settingsForFile(base, resolved, registrations)
	if settingsForFileError != nil {
		test.Fatal(settingsForFileError)
	}
	if len(fileSettings) != 1 || string(fileSettings["future-plugin"]) != `{"read":"yes"}` {
		test.Errorf("registered settings = %s", fileSettings)
	}
	resolved.Rules["future/read"] = settings.RuleSetting{Severity: settings.SeverityOff}
	fileSettings, settingsForFileError = settingsForFile(base, resolved, registrations)
	if settingsForFileError != nil || len(fileSettings) != 0 {
		test.Errorf("settings without a reader = %s, %v", fileSettings, settingsForFileError)
	}
}

// The inherited twin lies outside the old five-name list. A scoped twin and the child diagnostic
// exercise per-file resolution; replacing the inherited twin with its core name removes the alias.
func TestPrintConfigAliasesAndUnusedDisable(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	base := `{"extends":"cohere:adamic","rules":{"@typescript-eslint/no-invalid-this":"error"}}`
	settingsText := `{"extends":"./Base.json","rules":{"unused-disable":"error"},"overrides":[{"files":["Other.ts"],"rules":{"unused-disable":"off","nexus/no-debugger":"error"},"reason":"fixture exception"}]}`
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"ESNext","lib":["ES2022"]},"include":["*.ts"]}`,
		"Thing.ts":      "export const thing = 1;\n",
		"Other.ts":      "export const other = 2;\n",
		"Base.json":     base,
		"Cohere.ts":     settings_fixture.CohereTypeScript(settingsText),
	})
	read := func(file string) (map[string]string, printedUnusedDisable) {
		test.Helper()
		// The view as asked, so not runCohereInProcess, which adds --verbose.
		output, code := runInProcess(test, root, nil, "--print-configuration", file)
		if code != 0 {
			test.Fatalf("print-configuration: exit %d\n%s", code, output)
		}
		var doc struct {
			RuleAliases   map[string]string
			UnusedDisable *int `json:"unusedDisable"`
			Rules         map[string][]json.RawMessage
		}
		if decodeError := json.Unmarshal([]byte(output), &doc); decodeError != nil {
			test.Fatal(decodeError)
		}
		return doc.RuleAliases, printedUnusedDisable{severity: doc.UnusedDisable, rules: doc.Rules}
	}
	// unused-disable is printed on its own key, never among the rules, since --rules lists only registered
	// rules and a parity check would read an entry there as a rule cohere has no implementation for.
	checkSeverity := func(printed printedUnusedDisable, want settings.Severity) {
		test.Helper()
		if printed.severity == nil || *printed.severity != int(want) {
			test.Errorf("unusedDisable = %v, want %d", printed.severity, want)
		}
		if _, listed := printed.rules[settings.UnusedDisable]; listed {
			test.Errorf("unused-disable is listed among the rules, where --rules cannot answer for it")
		}
	}
	aliases, rules := read("Thing.ts")
	if aliases["@typescript-eslint/no-invalid-this"] != "no-invalid-this" ||
		!reflect.DeepEqual(rules.rules["@typescript-eslint/no-invalid-this"], rules.rules["no-invalid-this"]) {
		test.Errorf(
			"inherited twin alias = %v, rules = %s / %s",
			aliases,
			rules.rules["@typescript-eslint/no-invalid-this"],
			rules.rules["no-invalid-this"],
		)
	}
	for _, absent := range []string{
		"nexus/require-await",
		"nexus/no-use-before-define",
		"nexus/logical-assignment-operators",
		"nexus/no-implicit-coercion",
		"nexus/max-classes-per-file",
		"nexus/no-debugger",
	} {
		if _, ok := aliases[absent]; ok {
			test.Errorf("unconfigured alias %s printed", absent)
		}
		if _, ok := rules.rules[absent]; ok {
			test.Errorf("unconfigured alias rule %s printed", absent)
		}
	}
	checkSeverity(rules, settings.SeverityError)
	aliases, rules = read("Other.ts")
	if aliases["nexus/no-debugger"] != "no-debugger" {
		test.Errorf("scoped alias = %v", aliases)
	}
	checkSeverity(rules, settings.SeverityOff)
	// The default is asked of the child's resolver, so its next default change requires no print fix.
	for _, fixture := range []struct {
		level string
		want  settings.Severity
	}{
		{"warn", settings.SeverityWarn},
		{"", (settings.Resolved{}).UnusedDisableSeverity()},
	} {
		changed := strings.Replace(settingsText, `"unused-disable":"error"`, `"unused-disable":"warn"`, 1)
		if fixture.level == "" {
			changed = strings.Replace(settingsText, `"rules":{"unused-disable":"error"}`, `"rules":{}`, 1)
		}
		if writeError := os.WriteFile(
			filepath.Join(root, "Cohere.ts"),
			[]byte(settings_fixture.CohereTypeScript(changed)),
			0o644,
		); writeError != nil {
			test.Fatal(writeError)
		}
		_, rules = read("Thing.ts")
		checkSeverity(rules, fixture.want)
	}
	if writeError := os.WriteFile(
		filepath.Join(root, "Base.json"),
		[]byte(strings.Replace(base, "@typescript-eslint/no-invalid-this", "no-invalid-this", 1)),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	aliases, rules = read("Thing.ts")
	if _, ok := aliases["@typescript-eslint/no-invalid-this"]; ok {
		test.Errorf("removed twin still printed as alias: %v", aliases)
	}
	if _, ok := rules.rules["@typescript-eslint/no-invalid-this"]; ok {
		test.Error("removed twin still printed in rules")
	}
}

// printedUnusedDisable is what TestPrintConfigAliasesAndUnusedDisable reads back: the child setting's own
// key, and the rules it must stay out of.
type printedUnusedDisable struct {
	severity *int
	rules    map[string][]json.RawMessage
}

// `--print-configuration` names the project's runtimes and whether the file asked about is one of each one's roots:
// by a glob, by the directive its prologue opens with, or by neither. A string that is no prologue directive, sitting
// below code, roots nothing (#zbed9xx).
func TestPrintConfigNamesTheRuntimesAFileRoots(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	settings := `{"extends":"cohere:adamic","runtimes":{` +
		`"WebBrowser":{"configuration":"tsconfig.json","roots":[{"directive":"use client"}]},` +
		`"Node":{"configuration":"tsconfig.json","roots":["tools/**"]}}}`
	tsconfig := `{"compilerOptions":{"target":"ES2022","module":"ESNext","lib":["ES2022"],"strict":true},` +
		`"include":["**/*.ts"]}`
	writeTree(test, root, map[string]string{
		"tsconfig.json":   tsconfig,
		"Client.ts":       "'use client';\nexport const client = 1;\n",
		"Late.ts":         "export const late = 1;\n'use client';\n",
		"tools/Script.ts": "export const script = 1;\n",
		"Cohere.ts":       settings_fixture.CohereTypeScript(settings),
	})
	rooted := func(file string) map[string]bool {
		test.Helper()
		output, code := runInProcess(test, root, nil, "--print-configuration", file)
		if code != 0 {
			test.Fatalf("print-configuration %s: exit %d\n%s", file, code, output)
		}
		var document struct {
			Runtimes []printedRuntime `json:"runtimes"`
		}
		if decodeError := json.Unmarshal([]byte(output), &document); decodeError != nil {
			test.Fatalf("JSON: %v\n%s", decodeError, output)
		}
		answers := map[string]bool{}
		for _, runtime := range document.Runtimes {
			if !strings.HasSuffix(runtime.Configuration, "/tsconfig.json") || len(runtime.Roots) != 1 {
				test.Errorf("%s printed as %+v", runtime.Name, runtime)
			}
			answers[runtime.Name] = runtime.Root
		}
		return answers
	}
	for file, want := range map[string]map[string]bool{
		"Client.ts":       {"Node": false, "WebBrowser": true},
		"Late.ts":         {"Node": false, "WebBrowser": false},
		"tools/Script.ts": {"Node": true, "WebBrowser": false},
	} {
		if got := rooted(file); !reflect.DeepEqual(got, want) {
			test.Errorf("%s roots %v, want %v", file, got, want)
		}
	}
}
