package schema

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	// Aliased: the Cohere.ts loader is package settings too, and this one reads only its go block.
	"github.com/system-inc/cohere/internal/go_language"
	go_settings "github.com/system-inc/cohere/internal/go_language/settings"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/option_schema"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// moduleRoot is the directory the generated paths are relative to: go test runs in the package's own
// directory, three below it.
func moduleRoot(test *testing.T) string {
	test.Helper()
	return filepath.Join("..", "..", "..")
}

// catalogs are the rule names each language registers, as the generator hands them to Build: Go's from its registry,
// Swift's from swift_language/Rules.json.
func catalogs(test *testing.T) RuleCatalogs {
	test.Helper()
	swiftRegistry, readError := os.ReadFile(filepath.Join(moduleRoot(test), "swift_language", "Rules.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	swiftNames, swiftNamesError := SwiftRuleNames(swiftRegistry)
	if swiftNamesError != nil {
		test.Fatal(swiftNamesError)
	}
	return RuleCatalogs{TypeScript: registry.Names(), Go: go_language.RuleNames(), Swift: swiftNames}
}

func built(test *testing.T) map[string][]byte {
	test.Helper()
	files, buildError := Build(catalogs(test))
	if buildError != nil {
		test.Fatal(buildError)
	}
	return files
}

// TestTheCommittedFilesAreCurrent: the reference and the type declarations in schema/ are what Build produces now.
// A rule renamed, a key added to the loader, a format option added: each changes Build's output, and the
// committed files must follow.
func TestTheCommittedFilesAreCurrent(test *testing.T) {
	test.Parallel()
	for path, contents := range built(test) {
		committed, readError := os.ReadFile(filepath.Join(moduleRoot(test), path))
		if readError != nil {
			test.Fatalf("%s: %v; run go run ./internal/settings/schema/tools/generate", path, readError)
		}
		if !bytes.Equal(committed, contents) {
			test.Errorf("%s is stale; run go run ./internal/settings/schema/tools/generate", path)
		}
	}
}

// writeSettings writes files into a fresh directory and returns the path of its Cohere.ts. A file given as Cohere.ts is
// the object it holds, JSON as the fixtures write it, which is written as the Cohere.ts a project keeps.
func writeSettings(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	for name, contents := range files {
		if name == settings_file.FileName {
			contents = settings_fixture.CohereTypeScript(contents)
		}
		path := filepath.Join(root, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return filepath.Join(root, "Cohere.ts")
}

// keyFixtures is a settings file using each top-level key, valid as the loader reads it. departures needs
// a base the rule departs from, and extends one to extend.
var keyFixtures = map[string]map[string]string{
	"extends": {
		"Base.json": `{"rules": {}}`,
		"Cohere.ts": `{"extends": ["cohere:typescript", "./Base.json"]}`,
	},
	"rules": {"Cohere.ts": `{"rules": {"no-debugger": "error", "eqeqeq": ["error", "always"]}}`},
	"departures": {
		"Base.json": `{"rules": {"no-debugger": "warn"}}`,
		"Cohere.ts": `{"extends": "./Base.json", "rules": {"no-debugger": "error"}, "departures": {"no-debugger": "A debugger statement never ships here."}}`,
	},
	"reasons": {
		"Cohere.ts": `{"rules": {"no-continue": "off"}, "reasons": {"no-continue": "Style, with no bug class behind it."}}`,
	},
	"overrides": {
		"Cohere.ts": `{"overrides": [{"files": ["**/*.test.ts"], "rules": {"no-debugger": "off"}, "reason": "fixtures"}]}`,
	},
	"ignorePatterns": {"Cohere.ts": `{"ignorePatterns": ["dist/**"]}`},
	"cohere":         {"Cohere.ts": `{"cohere": "^1.0.0"}`},
	"project":        {"Cohere.ts": `{"project": "Library"}`},
	"runtimes": {
		"tsconfig.json": `{}`,
		"Cohere.ts":     `{"runtimes": ` + examples["runtimes"] + `}`,
	},
	"plugins":   {"Cohere.ts": `{"plugins": ["react"]}`},
	"jsPlugins": {"Cohere.ts": `{"jsPlugins": ["./rules.js"]}`},
	"settings":  {"Cohere.ts": `{"settings": {"better-tailwindcss": {"callees": ["cn"]}}}`},
	"output":    {"Cohere.ts": `{"output": {"phases": true}}`},
	"go":        {"Cohere.ts": `{"go": ` + examples["go"] + `}`},
	FormatKey:   {"Cohere.ts": `{"format": {"tabWidth": 4}}`},
	SwiftKey: {
		"Package.swift": "// swift-tools-version:6.0\n",
		"Cohere.ts":     `{"swift": {"rules": {"cohere-swift/file-length": "error"}}}`,
	},
}

// TestTheSchemaHasExactlyTheKeysTheLoaderAccepts is the test the schema exists for, in both directions,
// against the loader's behavior rather than its tables. Every key the Nexus schema names loads; a key it
// lacks is refused; the project schema names the same keys. Its `format` is optional and decides outside
// our tiers, and in a chain extending a cohere:system-inc set the formatter refuses it, which a schema
// cannot see, so the description says so.
func TestTheSchemaHasExactlyTheKeysTheLoaderAccepts(test *testing.T) {
	test.Parallel()
	schemas := builtSettingsSchemas(test)
	nexusKeys, schemaKeysError := SchemaKeys(schemas.Nexus)
	if schemaKeysError != nil {
		test.Fatal(schemaKeysError)
	}
	projectKeys, schemaKeysError := SchemaKeys(schemas.Project)
	if schemaKeysError != nil {
		test.Fatal(schemaKeysError)
	}

	for _, key := range nexusKeys {
		fixture, present := keyFixtures[key]
		if !present {
			test.Errorf("the schema names %q and the test has no settings file using it; add one to keyFixtures", key)
			continue
		}
		if _, loadError := settings.Load(writeSettings(test, fixture)); loadError != nil {
			test.Errorf("the schema names %q and the loader refuses a file using it: %v", key, loadError)
		}
	}

	// The reverse: a key no schema names is refused, and every key the loader's own tables accept is in
	// the Nexus schema.
	for _, unknown := range []string{"env", "globals", "excludedFiles", "formatting", "$schema"} {
		if _, loadError := settings.Load(
			writeSettings(test, map[string]string{"Cohere.ts": `{"` + unknown + `": {}}`}),
		); loadError == nil {
			test.Errorf("the loader accepts %q, which no schema names", unknown)
		}
	}
	var loaderKeys []string
	for _, key := range settings_file.TopLevelKeys() {
		loaderKeys = append(loaderKeys, key.Name)
	}
	if strings.Join(loaderKeys, ",") != strings.Join(nexusKeys, ",") {
		test.Errorf("loader keys %v, Nexus schema keys %v", loaderKeys, nexusKeys)
	}

	if strings.Join(projectKeys, ",") != strings.Join(nexusKeys, ",") {
		test.Errorf("project schema keys %v, want the Nexus schema's: %v", projectKeys, nexusKeys)
	}
	outsider := filepath.Dir(
		writeSettings(test, map[string]string{"Cohere.ts": `{"format": {"tabWidth": 2}}`}),
	)
	if resolution, resolveError := format_options.Resolve(
		outsider,
	); resolveError != nil || resolution.Options.TabWidth != 2 {
		test.Errorf(
			"an outsider's format block did not decide (%+v, %v), so the project schema is wrong to name format",
			resolution.Options,
			resolveError,
		)
	}
	ours := filepath.Dir(writeSettings(test, map[string]string{
		"Cohere.ts": `{"extends": "cohere:system-inc/structure", "format": {"tabWidth": 2}}`,
	}))
	if _, resolveError := format_options.Resolve(ours); resolveError == nil {
		test.Error(
			"a format block in a chain extending cohere:system-inc/structure resolved, so the description is wrong to say it is refused",
		)
	}
}

// TestTheGoExampleLoadsInCohereGo: the TypeScript loader only leaves the go block alone, so the block the
// reference documents is held to the loader that reads it, knowing the rule the example names.
func TestTheGoExampleLoadsInCohereGo(test *testing.T) {
	test.Parallel()
	path := writeSettings(test, keyFixtures["go"])
	knownRules := []string{"cohere-go/performance-require-parallel-test"}
	if _, loadError := go_settings.Load(filepath.Dir(path), path, knownRules, nil); loadError != nil {
		test.Errorf("the reference's go example is refused by cohere-go: %v", loadError)
	}
}

// goBlockRule is the one rule the go blocks below name, and the one cohere-go is told it knows.
const goBlockRule = "cohere-go/performance-require-parallel-test"

// goBlocks are go blocks of every shape cohere-go accepts and every shape it refuses. Each is judged by
// both the language and the published schema, and neither verdict is written here, so the list needs no
// upkeep beyond a new shape. A rule name the language does not know is left out on purpose: the schema leaves
// names open, since cohere-go's registry is not the one this package lists, and the language refuses them.
var goBlocks = []string{
	`{"rules": {}}`,
	`{"rules": {"` + goBlockRule + `": "error"}}`,
	`{"rules": {"` + goBlockRule + `": "warn"}}`,
	`{"rules": {"` + goBlockRule + `": "warning"}}`,
	`{"rules": {"` + goBlockRule + `": "off"}}`,
	`{"rules": {"` + goBlockRule + `": ["error"]}}`,
	`{"rules": {"` + goBlockRule + `": ["warn", {}]}}`,
	`{"rules": {"` + goBlockRule + `": ["off", {"limit": 3}]}}`,
	`{"rules": {}, "departures": {}}`,
	`{"rules": {"` + goBlockRule + `": ["error", {"limit": 3}]}, "departures": {"` + goBlockRule + `": "why"}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": " a reason padded "}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": "\ufeff"}}`,

	`{}`,
	`[]`,
	`null`,
	`"error"`,
	`{"format": {}, "rules": {}}`,
	`{"rules": {}, "severity": "error"}`,
	`{"rules": []}`,
	`{"rules": null}`,
	`{"rules": {"` + goBlockRule + `": "fatal"}}`,
	`{"rules": {"` + goBlockRule + `": "Error"}}`,
	`{"rules": {"` + goBlockRule + `": "allow"}}`,
	`{"rules": {"` + goBlockRule + `": "deny"}}`,
	`{"rules": {"` + goBlockRule + `": ["deny"]}}`,
	`{"rules": {"` + goBlockRule + `": [2]}}`,
	`{"rules": {"` + goBlockRule + `": 2}}`,
	`{"rules": {"` + goBlockRule + `": true}}`,
	`{"rules": {"` + goBlockRule + `": null}}`,
	`{"rules": {"` + goBlockRule + `": {}}}`,
	`{"rules": {"` + goBlockRule + `": []}}`,
	`{"rules": {"` + goBlockRule + `": ["error", {}, {}]}}`,
	`{"rules": {"` + goBlockRule + `": ["error", "always"]}}`,
	`{"rules": {"` + goBlockRule + `": ["error", null]}}`,
	`{"rules": {"` + goBlockRule + `": ["error", [{}]]}}`,
	`{"departures": {"` + goBlockRule + `": "why"}}`,
	`{"rules": {}, "departures": []}`,
	`{"rules": {}, "departures": null}`,
	`{"rules": {}, "departures": "why"}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": ""}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": " \t\n "}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": "\u00a0\u3000\u2028"}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": "\u0085"}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": 2}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": null}}`,
	`{"rules": {}, "departures": {"` + goBlockRule + `": ["why"]}}`,
}

// TestTheGoSchemaAcceptsExactlyWhatCohereGoAccepts: every go block above is read by
// internal/go_language/settings and validated against the go block of the published schema, and the two
// verdicts must agree in both directions, so an editor never passes a block the language refuses (`{}` once
// did, before the schema required rules) or flags one it reads.
func TestTheGoSchemaAcceptsExactlyWhatCohereGoAccepts(test *testing.T) {
	test.Parallel()
	goSchema := compiledGoSchema(test)
	for _, block := range goBlocks {
		path := writeSettings(test, map[string]string{"Cohere.ts": `{"go": ` + block + `}`})
		_, loadError := go_settings.Load(filepath.Dir(path), path, []string{goBlockRule}, nil)
		schemaError := goSchema.Validate([]json.RawMessage{json.RawMessage(block)})
		switch {
		case loadError != nil && schemaError == nil:
			test.Errorf("the schema accepts the go block %s, and the language refuses it: %v", block, loadError)
		case loadError == nil && schemaError != nil:
			test.Errorf("the schema refuses the go block %s, and the language reads it: %v", block, schemaError)
		}
	}
}

// compiledGoSchema compiles the published project schema's go block with internal/typescript_language/option_schema,
// the repository's in-process validator. That validator is a draft-04 subset held to ajv 6, and the published schema is
// 2020-12, so one keyword is translated: prefixItems becomes draft-04's tuple, items as a list, which means the same
// thing. The validator ignores a keyword it does not know, and an untranslated one reads as permissive, so a keyword
// this misses fails the refusal half of the test above rather than hiding there. The block is wrapped as the one
// element of a list, since Validate checks an option list.
func compiledGoSchema(test *testing.T) *option_schema.Schema {
	test.Helper()
	var published struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if decodeError := json.Unmarshal(builtSettingsSchemas(test).Project, &published); decodeError != nil {
		test.Fatal(decodeError)
	}
	goBlock, present := published.Properties["go"]
	if !present {
		test.Fatal("the project schema has no go block")
	}
	wrapped, encodeError := json.Marshal(map[string]any{
		"type":            "array",
		"items":           []any{draftFourTuples(test, goBlock)},
		"additionalItems": false,
	})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	compiled, compileError := option_schema.Compile(wrapped)
	if compileError != nil {
		test.Fatalf("compiling the go block of the published schema: %v", compileError)
	}
	return compiled
}

// draftFourTuples rewrites every prefixItems in a 2020-12 schema as draft-04's items list. The schema is read as
// raw text, so each object and array is decoded only as far as its members, and a decode that fails fails the
// test. A schema that also writes items beside prefixItems means something draft-04 says differently, so it stops.
func draftFourTuples(test *testing.T, value json.RawMessage) json.RawMessage {
	test.Helper()
	trimmed := bytes.TrimSpace(value)
	if len(trimmed) == 0 {
		return value
	}
	switch trimmed[0] {
	case '{':
		members := map[string]json.RawMessage{}
		if decodeError := json.Unmarshal(trimmed, &members); decodeError != nil {
			test.Fatalf("reading a schema node's members: %v\n%s", decodeError, trimmed)
		}
		_, hasPrefixItems := members["prefixItems"]
		if _, hasItems := members["items"]; hasPrefixItems && hasItems {
			test.Fatalf("a schema node writes both prefixItems and items, which this translation does not "+
				"carry over: %s", trimmed)
		}
		translated := make(map[string]json.RawMessage, len(members))
		for key, member := range members {
			if key == "prefixItems" {
				key = "items"
			}
			translated[key] = draftFourTuples(test, member)
		}
		encoded, encodeError := json.Marshal(translated)
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		return encoded
	case '[':
		var elements []json.RawMessage
		if decodeError := json.Unmarshal(trimmed, &elements); decodeError != nil {
			test.Fatalf("reading a schema list's elements: %v\n%s", decodeError, trimmed)
		}
		translated := make([]json.RawMessage, len(elements))
		for index, element := range elements {
			translated[index] = draftFourTuples(test, element)
		}
		encoded, encodeError := json.Marshal(translated)
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		return encoded
	}
	return value
}

// TestTheLoaderTablesAgreeWithItsTypes: parsedTopLevelKeys and overrideKeys are the loader's refusal
// lists, and RawConfiguration and RawOverride are what it decodes; the schema reads the types, so the lists must
// name the same keys.
func TestTheLoaderTablesAgreeWithItsTypes(test *testing.T) {
	test.Parallel()
	var decoded []string
	for _, key := range settings_file.TopLevelKeys() {
		if key.Field != nil {
			decoded = append(decoded, key.Name)
		}
	}
	sort.Strings(decoded)
	if strings.Join(decoded, ",") != strings.Join(settings_file.ParsedTopLevelKeyNames(), ",") {
		test.Errorf(
			"RawConfiguration decodes %v, parsedTopLevelKeys names %v",
			decoded,
			settings_file.ParsedTopLevelKeyNames(),
		)
	}
	var overrideFields []string
	for _, field := range settings_file.OverrideFields() {
		overrideFields = append(overrideFields, field.Name)
	}
	sort.Strings(overrideFields)
	if strings.Join(overrideFields, ",") != strings.Join(settings_file.OverrideKeyNames(), ",") {
		test.Errorf("rawOverride decodes %v, overrideKeys names %v", overrideFields, settings_file.OverrideKeyNames())
	}
}

// TestTheOverrideSchemaHasExactlyTheKeysTheLoaderAccepts: each override key the schema names loads, and
// one it lacks is refused.
func TestTheOverrideSchemaHasExactlyTheKeysTheLoaderAccepts(test *testing.T) {
	test.Parallel()
	var schema struct {
		Defs struct {
			Override struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"override"`
		} `json:"$defs"`
	}
	if decodeError := json.Unmarshal(builtSettingsSchemas(test).Project, &schema); decodeError != nil {
		test.Fatal(decodeError)
	}
	fixtures := map[string]string{
		"files":     `"files": ["**/*.ts"]`,
		"rules":     `"rules": {"no-debugger": "off"}`,
		"reason":    `"reason": "why"`,
		"rulesFrom": `"rulesFrom": ["cohere:adamic"], "reason": "why"`,
	}
	for key := range schema.Defs.Override.Properties {
		fixture, present := fixtures[key]
		if !present {
			test.Errorf("the override schema names %q and the test has no block using it", key)
			continue
		}
		block := `{` + fixture + `}`
		if key != "files" {
			block = `{"files": ["**/*.ts"], ` + fixture + `}`
		}
		if _, loadError := settings.Load(
			writeSettings(test, map[string]string{"Cohere.ts": `{"overrides": [` + block + `]}`}),
		); loadError != nil {
			test.Errorf("the override schema names %q and the loader refuses it: %v", key, loadError)
		}
	}
	if len(schema.Defs.Override.Properties) != len(fixtures) {
		test.Errorf(
			"the override schema names %d keys, the test knows %d",
			len(schema.Defs.Override.Properties),
			len(fixtures),
		)
	}
	if _, loadError := settings.Load(writeSettings(
		test,
		map[string]string{"Cohere.ts": `{"overrides": [{"files": ["**/*.ts"], "excludedFiles": ["x.ts"]}]}`},
	)); loadError == nil {
		test.Error("the loader accepts an override's excludedFiles, which the schema does not name")
	}
}

// TestTheFormatSchemaHasExactlyTheKeysTheFormatterAccepts: every format option the Nexus schema names
// resolves in a Nexus tier, and one it lacks is refused.
func TestTheFormatSchemaHasExactlyTheKeysTheFormatterAccepts(test *testing.T) {
	test.Parallel()
	var schema struct {
		Properties map[string]struct {
			Properties map[string]struct {
				Type string   `json:"type"`
				Enum []string `json:"enum"`
			} `json:"properties"`
		} `json:"properties"`
	}
	if decodeError := json.Unmarshal(builtSettingsSchemas(test).Nexus, &schema); decodeError != nil {
		test.Fatal(decodeError)
	}
	options := schema.Properties[FormatKey].Properties
	if len(options) != len(format_options.BlockKeys) {
		test.Errorf(
			"the format schema names %d options, the formatter's table %d",
			len(options),
			len(format_options.BlockKeys),
		)
	}
	for name, option := range options {
		value := map[string]string{"integer": `4`, "boolean": `true`, "array": `["pnpm-lock.yaml"]`}[option.Type]
		if option.Type == "string" {
			value = `"value"`
			if len(option.Enum) > 0 {
				value = `"` + option.Enum[0] + `"`
			}
		}
		root := filepath.Dir(writeSettings(test, map[string]string{
			"NexusCohere.jsonc": `{"format": {"` + name + `": ` + value + `}}`,
			"Cohere.ts":         `{"extends": "./NexusCohere.jsonc"}`,
		}))
		if _, resolveError := format_options.Resolve(root); resolveError != nil {
			test.Errorf("the format schema names %q and the formatter refuses it: %v", name, resolveError)
		}
	}
	root := filepath.Dir(writeSettings(test, map[string]string{
		"NexusCohere.jsonc": `{"format": {"quoteProps": "as-needed"}}`,
		"Cohere.ts":         `{"extends": "./NexusCohere.jsonc"}`,
	}))
	if _, resolveError := format_options.Resolve(root); resolveError == nil {
		test.Error("the formatter accepts quoteProps, which the format schema does not name")
	}
}

// TestTheRulesAreTheRegistrys: the schema offers exactly the registered rule names, so a rename under
// the registry reaches editors at the next generation rather than never.
func TestTheRulesAreTheRegistrys(test *testing.T) {
	test.Parallel()
	var schema struct {
		Defs struct {
			Rules struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"rules"`
		} `json:"$defs"`
	}
	if decodeError := json.Unmarshal(builtSettingsSchemas(test).Project, &schema); decodeError != nil {
		test.Fatal(decodeError)
	}
	var offered []string
	for name := range schema.Defs.Rules.Properties {
		offered = append(offered, name)
	}
	sort.Strings(offered)
	registered := append([]string(nil), registry.Names()...)
	sort.Strings(registered)
	if strings.Join(offered, ",") != strings.Join(registered, ",") {
		test.Errorf("the schema offers %d rules, the registry has %d", len(offered), len(registered))
	}
}

// TestTheSeveritiesAreTheLoaders: each spelling the schema allows is one parseSeverity accepts, in any
// case, and a spelling outside them is refused.
func TestTheSeveritiesAreTheLoaders(test *testing.T) {
	test.Parallel()
	for _, spelling := range settings.SeveritySpellings {
		for _, variant := range []string{
			spelling,
			strings.ToUpper(spelling),
			strings.ToUpper(spelling[:1]) + spelling[1:],
		} {
			if parseSeverityError := settings.ParseSeverity(variant); parseSeverityError != nil {
				test.Errorf("the schema allows %q and the loader refuses it: %v", variant, parseSeverityError)
			}
		}
	}
	for _, refused := range []string{"fatal", "on", "0", "2", "errors"} {
		if parseSeverityError := settings.ParseSeverity(refused); parseSeverityError == nil {
			test.Errorf("the loader accepts %q, which the schema does not allow", refused)
		}
	}
}

// TestEveryExampleIsJson: the reference's examples are copied into real files, so each must parse.
func TestEveryExampleIsJson(test *testing.T) {
	test.Parallel()
	for _, key := range settings_file.TopLevelKeys() {
		example, present := examples[key.Name]
		if !present {
			test.Errorf("the reference has no example for %q", key.Name)
			continue
		}
		if !json.Valid([]byte(example)) {
			test.Errorf("the example for %q is not JSON: %s", key.Name, example)
		}
	}
	if len(examples) != len(settings_file.TopLevelKeys()) {
		test.Errorf("%d examples for %d keys", len(examples), len(settings_file.TopLevelKeys()))
	}
}

// TestEveryDescriptionNamesAKeyThatExists: prose for a key the loader no longer accepts is refused too.
func TestEveryDescriptionNamesAKeyThatExists(test *testing.T) {
	test.Parallel()
	accepted := map[string]bool{}
	for _, key := range settings_file.TopLevelKeys() {
		accepted[key.Name] = true
	}
	for key := range topLevelDescriptions {
		if !accepted[key] {
			test.Errorf("topLevelDescriptions describes %q, which the loader does not accept", key)
		}
	}
	fields := map[string]bool{}
	for _, field := range settings_file.OverrideFields() {
		fields[field.Name] = true
	}
	for key := range overrideDescriptions {
		if !fields[key] {
			test.Errorf("overrideDescriptions describes %q, which an override does not accept", key)
		}
	}
	options := map[string]bool{}
	for _, option := range format_options.BlockKeys {
		options[option.Name] = true
		if formatDescriptions[option.Name] == "" {
			test.Errorf("format option %q has no description", option.Name)
		}
	}
	for key := range formatDescriptions {
		if !options[key] {
			test.Errorf("formatDescriptions describes %q, which the format block does not accept", key)
		}
	}
}

// TestEveryCarriedSetFitsTheSchema: the rule sets cohere carries are settings files too. Each names only
// keys the project schema allows, except the Nexus tier's set, which holds the format block and fits the
// Nexus schema.
func TestEveryCarriedSetFitsTheSchema(test *testing.T) {
	test.Parallel()
	schemas := builtSettingsSchemas(test)
	nexusKeys, nexusKeysError := SchemaKeys(schemas.Nexus)
	if nexusKeysError != nil {
		test.Fatal(nexusKeysError)
	}
	projectKeys, projectKeysError := SchemaKeys(schemas.Project)
	if projectKeysError != nil {
		test.Fatal(projectKeysError)
	}
	allowed := func(keys []string) map[string]bool {
		set := map[string]bool{}
		for _, key := range keys {
			set[key] = true
		}
		return set
	}
	setNames, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		test.Fatal(setNamesError)
	}
	for _, name := range setNames {
		contents, sourceContentsError := settings_chain.SourceContents(name)
		if sourceContentsError != nil {
			test.Fatal(sourceContentsError)
		}
		var keys map[string]json.RawMessage
		if decodeError := json.Unmarshal(contents, &keys); decodeError != nil {
			test.Fatalf("%s: %v", name, decodeError)
		}
		schemaKeys := allowed(projectKeys)
		if name == format_options.NexusTierSetName {
			schemaKeys = allowed(nexusKeys)
			if _, present := keys[FormatKey]; !present {
				test.Errorf("%s is the Nexus tier and holds no format block", name)
			}
		}
		for key := range keys {
			if !schemaKeys[key] {
				test.Errorf("%s names %q, which its schema does not allow", name, key)
			}
		}
	}
}

// TestTheDocumentedSetupsWork: the reference opens with two setups, the carried set alone and a tier of
// one's own. Both must load and say how to format, or the first thing a reader copies fails.
func TestTheDocumentedSetupsWork(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"the carried set": {
			"Cohere.ts": `{"extends": "` +
				format_options.NexusTierSetName +
				`", "rules": {"no-debugger": "error"}, "ignorePatterns": ["dist/**"]}`,
		},
		"a tier of one's own": {
			"Cohere.ts": `{"extends": "./` +
				settings_file.NexusFileName +
				`", "rules": {"no-debugger": "error"}}`,
			settings_file.NexusFileName: `{"format": ` + examples[FormatKey] + `}`,
		},
	} {
		path := writeSettings(test, files)
		if _, loadError := settings.Load(path); loadError != nil {
			test.Errorf("%s: the loader refuses it: %v", name, loadError)
		}
		if _, resolveError := format_options.Resolve(filepath.Dir(path)); resolveError != nil {
			test.Errorf("%s: the formatter refuses it: %v", name, resolveError)
		}
	}
}
