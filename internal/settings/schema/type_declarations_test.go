package schema

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/schema/schema_files"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

var quotedName = regexp.MustCompile(`'([^']*)'`)

// declaredNames are the string literals of one exported union in the generated declaration, in the order written.
func declaredNames(test *testing.T, declaration string, typeName string) []string {
	test.Helper()
	_, afterName, found := strings.Cut(declaration, "export type "+typeName+" =")
	if !found {
		test.Fatalf("the declaration has no export type %s", typeName)
	}
	union, _, closed := strings.Cut(afterName, ";\n")
	if !closed {
		test.Fatalf("the declaration's %s is not closed", typeName)
	}
	var names []string
	for _, match := range quotedName.FindAllStringSubmatch(union, -1) {
		names = append(names, match[1])
	}
	return names
}

// TestEachRuleNameUnionIsItsCatalog: CohereRuleName, CohereGoRuleName and CohereSwiftRuleName name exactly the rules
// their registries hold, so a rule added to a registry without regenerating fails here and not in a project's editor.
func TestEachRuleNameUnionIsItsCatalog(test *testing.T) {
	test.Parallel()
	declaration := string(built(test)[schema_files.TypeDeclarations])
	registered := catalogs(test)
	for typeName, catalog := range map[string][]string{
		// The linter's own checks are named under the rules beside the registry's.
		"CohereRuleName":      append(append([]string(nil), registered.TypeScript...), linterCheckNames...),
		"CohereGoRuleName":    registered.Go,
		"CohereSwiftRuleName": registered.Swift,
	} {
		if len(catalog) == 0 {
			test.Fatalf("%s was checked against an empty catalog", typeName)
		}
		expected := append([]string(nil), catalog...)
		sort.Strings(expected)
		if declared := declaredNames(test, declaration, typeName); !slices.Equal(declared, expected) {
			test.Errorf(
				"%s names %d rules, and its registry holds %d; run go run ./internal/settings/schema/tools/generate",
				typeName,
				len(declared),
				len(expected),
			)
		}
	}
}

// declarationDiagnostics type-checks a project's Cohere.ts against the generated declaration, laid where a project's
// node_modules holds it, and returns the 1-based line of each diagnostic in Cohere.ts. The project is written to a
// temporary directory, since module resolution reads node_modules from the disk.
func declarationDiagnostics(test *testing.T, cohereSource string) []int {
	test.Helper()
	root := test.TempDir()
	for name, contents := range map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "es2022", "module": "esnext", ` +
			`"moduleResolution": "bundler", "noEmit": true }, "files": ["Cohere.ts"] }`,
		"Cohere.ts": cohereSource,
		filepath.Join("node_modules", "@system-inc", "cohere", "package.json"): `{ "name": "@system-inc/cohere" }`,
		filepath.Join("node_modules", "@system-inc", "cohere", "CohereConfiguration.d.ts"): string(
			built(test)[schema_files.TypeDeclarations],
		),
	} {
		fileName := filepath.Join(root, name)
		if createError := os.MkdirAll(filepath.Dir(fileName), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(fileName, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the project: %v", buildError)
	}
	var lines []int
	for _, diagnostic := range graph.AllDiagnostics(context.Background()) {
		if diagnostic.File() == nil || filepath.Base(diagnostic.File().FileName().AsString()) != "Cohere.ts" {
			test.Fatalf("a diagnostic outside Cohere.ts, code TS%d", diagnostic.Code())
		}
		lines = append(lines, 1+strings.Count(cohereSource[:diagnostic.Loc().Pos()], "\n"))
	}
	return lines
}

// cohereSource is a Cohere.ts that writes every top-level key. A key in replacements is written as given, or left out
// when its value is empty, and a key the file does not write is added, so a case changes one key and never repeats one.
func cohereSource(test *testing.T, replacements map[string]string) string {
	test.Helper()
	registered := catalogs(test)
	keys := []string{
		"extends", "cohere", "project", "runtimes", "plugins", "jsPlugins", "settings", "output", "rules", "reasons",
		"departures", "overrides", "ignorePatterns", "format", "go", "swift",
	}
	values := map[string]string{
		"extends": `['cohere:system-inc/structure', './NexusCohere.ts']`,
		"cohere":  `'^1.0.0'`,
		"project": `'Library'`,
		"runtimes": `{ WebBrowser: { configuration: './TypeScriptWebBrowser.jsonc', ` +
			`roots: [{ directive: 'use client' }] }, Node: { configuration: './TypeScriptNode.jsonc', ` +
			`roots: ['**/*.Test.ts', 'Cohere.ts'] } }`,
		"plugins":    `['react']`,
		"jsPlugins":  `['./rules/index.js']`,
		"settings":   `{ 'better-tailwindcss': { entryPoint: './app/theme.css' } }`,
		"output":     `{ phases: true }`,
		"rules":      `{ '` + registered.TypeScript[0] + `': ['Error', { a: 1 }], 'no-debugger': 'off' }`,
		"reasons":    `{ 'no-debugger': 'Debugging builds keep it.' }`,
		"departures": `{ '` + registered.TypeScript[0] + `': 'The standard value is too strict here.' }`,
		"overrides": `[{ files: ['**/*.Test.ts'], rules: { 'no-debugger': 'off' }, reason: 'Tests print.', ` +
			`rulesFrom: ['cohere:react'] }]`,
		"ignorePatterns": `['dist/**', { pattern: 'data/**', reason: 'Exports.', kind: 'Input', check: 'Types' }]`,
		"format":         `{ printWidth: 120, singleQuote: true, trailingComma: 'all' }`,
		"go": `{ rules: { '` + registered.Go[0] + `': ['warn', {}] }, reasons: {}, departures: {}, ` +
			`targets: ['linux/amd64'] }`,
		"swift": `{ rules: { '` + registered.Swift[0] + `': 'warning' } }`,
	}
	for key, value := range replacements {
		if _, written := values[key]; !written {
			keys = append(keys, key)
		}
		values[key] = value
	}
	lines := []string{
		`import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';`,
		``,
		`export default {`,
	}
	for _, key := range keys {
		if values[key] != "" {
			lines = append(lines, "    "+key+": "+values[key]+",")
		}
	}
	return strings.Join(append(lines, `} satisfies CohereConfigurationInterface;`, ``), "\n")
}

// lineOf is the 1-based line of the first place source writes text.
func lineOf(test *testing.T, source string, text string) int {
	test.Helper()
	index := strings.Index(source, text)
	if index < 0 {
		test.Fatalf("the source does not write %q", text)
	}
	return 1 + strings.Count(source[:index], "\n")
}

// TestTheDeclarationAcceptsAProjectsCohereTs: a Cohere.ts that writes every top-level key, its rules named from each
// registry, type-checks clean against the generated declaration.
func TestTheDeclarationAcceptsAProjectsCohereTs(test *testing.T) {
	test.Parallel()
	if lines := declarationDiagnostics(test, cohereSource(test, nil)); len(lines) != 0 {
		test.Errorf("a valid Cohere.ts has diagnostics on lines %v", lines)
	}
}

// TestTheDeclarationAcceptsEveryKeyTheLoadersAccept: a key the loaders read beyond a registered rule's name
// type-checks, since a valid file refused by its own type check would be the type lying: the linter's own checks, a
// prefix and a slash before a rule's name, which configures the rule after the slash, and cohere-go's pipeline rules.
// A misspelling behind a prefix is still a type error.
func TestTheDeclarationAcceptsEveryKeyTheLoadersAccept(test *testing.T) {
	test.Parallel()
	accepted := cohereSource(test, map[string]string{
		"rules": `{ 'unused-disable': 'error', 'consistency-no-abbreviated-folder-name': 'off', ` +
			`'@typescript-eslint/no-debugger': 'off' }`,
		"go": `{ rules: { 'cohere-go/consistency-require-formatting': 'error' } }`,
	})
	if lines := declarationDiagnostics(test, accepted); len(lines) != 0 {
		test.Errorf("keys the loaders accept had diagnostics on lines %v", lines)
	}
	misspelled := cohereSource(test, map[string]string{"rules": `{ 'nexus/no-debuger': 'off' }`})
	wantLine := lineOf(test, misspelled, "'nexus/no-debuger'")
	if lines := declarationDiagnostics(test, misspelled); !slices.Equal(lines, []int{wantLine}) {
		test.Errorf("a misspelled rule behind a prefix on line %d had diagnostics on lines %v", wantLine, lines)
	}
}

// TestTheDeclarationRefusesAMisspelledRuleName: a rule name that is not one of the registry's is a type error, on the
// line that writes it, in the rules, in the reasons that name rules too, and in an override.
func TestTheDeclarationRefusesAMisspelledRuleName(test *testing.T) {
	test.Parallel()
	for _, replacements := range []map[string]string{
		{"rules": `{ 'no-debuger': 'off' }`},
		{"reasons": `{ 'no-debuger': 'A typo.' }`},
		{"overrides": `[{ files: ['a'], rules: { 'no-debuger': 'off' } }]`},
	} {
		source := cohereSource(test, replacements)
		wantLine := lineOf(test, source, "'no-debuger'")
		if lines := declarationDiagnostics(test, source); !slices.Equal(lines, []int{wantLine}) {
			test.Errorf("a misspelled rule on line %d had diagnostics on lines %v", wantLine, lines)
		}
	}
}

// TestTheDeclarationRefusesAMisspelledTopLevelKey: a key the loader does not read is a type error, on its line.
func TestTheDeclarationRefusesAMisspelledTopLevelKey(test *testing.T) {
	test.Parallel()
	source := cohereSource(test, map[string]string{"ignorePatern": `['dist/**']`})
	wantLine := lineOf(test, source, "ignorePatern")
	if lines := declarationDiagnostics(test, source); !slices.Equal(lines, []int{wantLine}) {
		test.Errorf("the misspelled key on line %d had diagnostics on lines %v", wantLine, lines)
	}
}

// TestTheDeclarationRefusesWhatTheSchemaRequires: an ignore entry with no pattern and a go block with no rules, each
// required by the schema, are type errors, so a required key is never rendered optional.
func TestTheDeclarationRefusesWhatTheSchemaRequires(test *testing.T) {
	test.Parallel()
	for _, replacements := range []map[string]string{
		{"ignorePatterns": `[{ reason: 'No pattern.' }]`},
		{"go": `{ reasons: {} }`},
	} {
		if lines := declarationDiagnostics(test, cohereSource(test, replacements)); len(lines) == 0 {
			test.Errorf("%v type-checks, and the schema requires the key it leaves out", replacements)
		}
	}
}
