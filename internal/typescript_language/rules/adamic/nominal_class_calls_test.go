package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * uncheckedCalls, proven on a package laid out as pnpm installs one: its files in the store under
 * node_modules/.pnpm, and node_modules/<name> a link to them, as drizzle-orm sits in a Base project. The
 * package declares a builder whose `on()` takes each column at its widest type argument, as drizzle-orm
 * 0.45.4's index builders do, so a column with its own argument is a typeArgumentsDiffer finding there.
 */

// tablesStore is where the fake `tables` package's files sit in the store.
const tablesStore = "node_modules/.pnpm/tables@1.0.0/node_modules/tables"

// tablesDeclarations is the fake package's main file: a builder class's method, a namespace's class's method,
// and the functions that hand each out, with a reference that brings tablesAmbient into the program.
const tablesDeclarations = `/// <reference path="./ambient.d.ts" />
export declare class Column<Data> {
	readonly name: string;
	readonly sample: Data;
}
export declare class Index {
	readonly name: string;
}
export declare class IndexBuilderOn {
	on(...columns: [Column<unknown>, ...Column<unknown>[]]): Index;
}
export declare function index(name: string): IndexBuilderOn;
export declare namespace builders {
	class UniqueOn {
		on(...columns: [Column<unknown>, ...Column<unknown>[]]): Index;
	}
}
export declare function unique(): builders.UniqueOn;
`

// tablesAmbient is the fake package's second file, a script declaring the module `fake-orm` by name, as a
// package can declare a module it ships no folder for. Its declarations sit in the package's file, so the package
// they answer for is `tables`, read from the file's path, and their names start inside the module's body:
// `Builder.on`, with no `fake-orm` in it.
const tablesAmbient = `declare module 'fake-orm' {
	import type { Column } from 'tables';
	export class Builder {
		on(...columns: Column<unknown>[]): void;
	}
	export function builder(): Builder;
}
`

// lookAlike is tablesDeclarations' builder as another file declares it, with the same names.
const lookAlike = `import type { Column, Index } from 'tables';
export declare class IndexBuilderOn {
	on(...columns: [Column<unknown>, ...Column<unknown>[]]): Index;
}
export declare function index(name: string): IndexBuilderOn;
`

// tablesFiles is the fake package in the store, a second package declaring the same builder, and a source file
// of the program's own declaring it too.
var tablesFiles = map[string]string{
	tablesStore + "/package.json":            `{ "name": "tables", "type": "module", "types": "index.d.ts" }`,
	tablesStore + "/index.d.ts":              tablesDeclarations,
	tablesStore + "/ambient.d.ts":            tablesAmbient,
	"node_modules/other-tables/package.json": `{ "name": "other-tables", "type": "module", "types": "index.d.ts" }`,
	"node_modules/other-tables/index.d.ts":   lookAlike,
	"LocalTables.ts":                         lookAlike,
}

// tablesCaller declares the columns every case hands a builder.
const tablesCaller = `import { builders, Column, index, unique } from 'tables';
declare const name: Column<string>;
declare const age: Column<number>;
`

// tablesOptions names the fake package's three `on()` declarations.
var tablesOptions = NominalClassOptions{UncheckedCalls: []NominalClassUncheckedCall{
	{Package: "tables", Declaration: "IndexBuilderOn.on"},
	{Package: "tables", Declaration: "builders.UniqueOn.on"},
	{Package: "tables", Declaration: "Builder.on"},
}}

// ambientCaller hands a column to the builder tablesAmbient's module declares.
const ambientCaller = `import type { Column } from 'tables';
import { builder } from 'fake-orm';
declare const name: Column<string>;
export const byName = builder().on(name);`

// writeTables is writeAdamicSupport, then the link pnpm makes from node_modules/tables to the store.
func writeTables(test *testing.T) func(directory string) {
	return func(directory string) {
		writeAdamicSupport(test)(directory)
		link := filepath.Join(directory, "node_modules", "tables")
		store := filepath.Join(".pnpm", "tables@1.0.0", "node_modules", "tables")
		if linkError := os.Symlink(store, link); linkError != nil {
			test.Fatal(linkError)
		}
	}
}

// runTables runs nominal-class on Case.ts beside tablesFiles, under options when configured is true.
func runTables(test *testing.T, source string, options NominalClassOptions, configured bool) rule_testing.Result {
	test.Helper()
	files := map[string]string{"Case.ts": source}
	for name, contents := range tablesFiles {
		files[name] = contents
	}
	given := rule.Given[NominalClassOptions]{}
	if configured {
		given = rule.Configured(options)
	}
	return rule_testing.RunTypedFilesWithSetupGiven(test, NominalClass, files, "Case.ts", given, writeTables(test))
}

// TestNominalClassLeavesANamedDependencysArgumentsAlone: with the option, a column handed to the package's own
// `on()` is left alone however the callee is spelled at the call, and everything else is judged: the same
// builder declared by another package or by the program, a column the file widens elsewhere, and, with the
// option unset, the package's call itself.
func TestNominalClassLeavesANamedDependencysArgumentsAlone(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source     string
		configured bool
		spans      []string
	}{
		"the package's on()": {
			source:     tablesCaller + `export const byName = index('by_name').on(name, age);`,
			configured: true,
		},
		"the package's on() in a namespace": {
			source:     tablesCaller + `export const byAge = unique().on(age);`,
			configured: true,
		},
		"the package's on() through a renamed import": {
			source: `import { Column, index as makeIndex } from 'tables';
declare const name: Column<string>;
export const byName = makeIndex('by_name').on(name);`,
			configured: true,
		},
		"the package's on() in a module it declares by name": {
			source:     ambientCaller,
			configured: true,
		},
		"the package's on() in a module it declares by name with the option unset": {
			source: ambientCaller,
			spans:  []string{"name"},
		},
		"the package's on() with the option unset": {
			source: tablesCaller + `export const byName = index('by_name').on(name, age);
export const byAge = unique().on(age);`,
			spans: []string{"age", "age", "name"},
		},
		"another finding in the same file": {
			source: tablesCaller + `export const byName = index('by_name').on(name);
export const wide: Column<unknown> = age;
void builders;`,
			configured: true,
			spans:      []string{"age"},
		},
		"a look-alike on() of the program's own": {
			source: tablesCaller + `import { index as localIndex } from './LocalTables.ts';
export const byName = localIndex('by_name').on(name);
void index; void unique; void builders;`,
			configured: true,
			spans:      []string{"name"},
		},
		"a look-alike on() of another package": {
			source: tablesCaller + `import { index as otherIndex } from 'other-tables';
export const byName = otherIndex('by_name').on(name);
void index; void unique; void builders;`,
			configured: true,
			spans:      []string{"name"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runTables(test, fixture.source, tablesOptions, fixture.configured)
			if len(fixture.spans) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, repeated("typeArgumentsDiffer", len(fixture.spans))...)
			expectSpans(test, fixture.source, result, fixture.spans...)
		})
	}
}

// TestNominalClassJudgesAPackagesFileTheTsconfigNames: a declaration file under node_modules that only the
// tsconfig reaches is the program's, not a package's, so its `on()` is judged whatever its path says. The
// compiler's record of the files it found by searching node_modules decides, never the path alone. The file
// declares globals, so no import resolves to it: on macOS a test's directory is under /tmp, a link, and an
// import resolved through the link's real path would load the file a second time, found by searching.
func TestNominalClassJudgesAPackagesFileTheTsconfigNames(test *testing.T) {
	test.Parallel()
	source := tablesCaller + `export const byName = vendoredIndex('by_name').on(name);
void index; void unique; void builders; void age;`
	files := map[string]string{
		"Case.ts": source,
		"node_modules/vendored/index.d.ts": `declare class IndexBuilderOn {
	on(...columns: [import('tables').Column<unknown>, ...import('tables').Column<unknown>[]]): import('tables').Index;
}
declare function vendoredIndex(name: string): IndexBuilderOn;
`,
	}
	for name, contents := range tablesFiles {
		files[name] = contents
	}
	options := NominalClassOptions{UncheckedCalls: []NominalClassUncheckedCall{
		{Package: "vendored", Declaration: "IndexBuilderOn.on"},
	}}
	result := rule_testing.RunTypedFilesWithSetupGiven(test, NominalClass, files, "Case.ts", rule.Configured(options),
		func(directory string) {
			writeTables(test)(directory)
			configuration := strings.Replace(adamicConfiguration, `"include": ["**/*.ts"]`,
				`"include": ["**/*.ts"], "files": ["node_modules/vendored/index.d.ts"]`, 1)
			if configuration == adamicConfiguration {
				test.Fatal("adamicConfiguration no longer names its include as this setup expects")
			}
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		})
	rule_testing.ExpectFindings(test, result, "typeArgumentsDiffer")
	expectSpans(test, source, result, "name")
}

// TestNominalClassOptionsRefuseAnEntryNamingNothing: an entry that names no package or no dotted declaration
// would match nothing and leave the rule judging what the author meant to leave, so decoding refuses it, and an
// unknown key, and accepts the shapes a package and its declarations are written in.
func TestNominalClassOptionsRefuseAnEntryNamingNothing(test *testing.T) {
	test.Parallel()
	for raw, want := range map[string]string{
		`{"uncheckedCalls": [{"package": "drizzle-orm", "declaration": "IndexBuilderOn.on"}]}`: "",
		`{"uncheckedCalls": [{"package": "@scope/name", "declaration": "on"}]}`:                "",
		`{"uncheckedCalls": [{"package": "a", "declaration": "$space.Inner_1.on"}]}`:           "",
		`{"uncheckedCalls": []}`: "",
		`{"uncheckedCalls": [{"declaration": "IndexBuilderOn.on"}]}`:                            `package ""`,
		`{"uncheckedCalls": [{"package": "drizzle-orm"}]}`:                                      `declaration ""`,
		`{"uncheckedCalls": [{"package": "drizzle-orm", "declaration": "IndexBuilderOn..on"}]}`: "not a dotted name",
		`{"uncheckedCalls": [{"package": "drizzle-orm", "declaration": "on()"}]}`:               "not a dotted name",
		`{"uncheckedCalls": [{"package": "drizzle-orm", "declaration": "1on"}]}`:                "not a dotted name",
		`{"uncheckedCalls": [{"package": "drizzle orm", "declaration": "on"}]}`:                 "not a package name",
		`{"uncheckedCalls": [{"package": "@scope", "declaration": "on"}]}`:                      "not a package name",
		`{"uncheckedCalls": [{"package": "scope/name", "declaration": "on"}]}`:                  "not a package name",
		`{"uncheckedCalls": [{"package": "@scope/name/deep", "declaration": "on"}]}`:            "not a package name",
		`{"uncheckedCalls": [{"package": "..", "declaration": "on"}]}`:                          "not a package name",
		`{"uncheckedCalls": [{"package": "a", "declaration": "on", "name": "on"}]}`:             `unknown field "name"`,
		`{"calls": []}`: `unknown field "calls"`,
	} {
		_, decodeError := DecodeNominalClassOptions([]byte(raw))
		switch {
		case want == "" && decodeError != nil:
			test.Errorf("%s was refused: %v", raw, decodeError)
		case want != "" && decodeError == nil:
			test.Errorf("%s decoded, want it refused for %s", raw, want)
		case want != "" && !strings.Contains(decodeError.Error(), want):
			test.Errorf("%s was refused with %v, want %s", raw, decodeError, want)
		}
	}
}
