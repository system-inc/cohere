package nexus

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// staticRegistrationFixture is a project holding Nexus's Test under its alias, its members' types as Nexus declares
// them, with the file under judgment added by each test.
var staticRegistrationFixture = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/source/*": ["./nexus/source/*"] }
	},
	"include": ["**/*.ts"]
}`,
	"nexus/source/testing/Test.ts": `
export interface TestContext { log(message: string): void; }
export interface TestCaseOptionsInterface { readonly skip?: string; readonly concurrent?: boolean; }
export interface TestGroupOptionsInterface { readonly skip?: string; readonly concurrent?: boolean; }
export interface TestTableRowInterface { readonly name: string; }
export type TestCaseBodyType = (testContext: TestContext) => void | Promise<void>;
export type TestHookType = () => void | Promise<void>;
export interface TestInterface {
    readonly group: {
        (name: string, body: () => void): void;
        (name: string, options: TestGroupOptionsInterface, body: () => void): void;
    };
    readonly case: {
        (name: string, body: TestCaseBodyType): void;
        (name: string, options: TestCaseOptionsInterface, body: TestCaseBodyType): void;
    };
    readonly table: {
        <Row extends TestTableRowInterface>(name: string, rows: readonly Row[], body: (testContext: TestContext, row: Row) => void): void;
        <Row extends TestTableRowInterface>(name: string, options: TestCaseOptionsInterface, rows: readonly Row[], body: (testContext: TestContext, row: Row) => void): void;
    };
    readonly cases: {
        <Row extends TestTableRowInterface>(name: string, rows: readonly Row[], body: (testContext: TestContext, row: Row) => void): void;
        <Row extends TestTableRowInterface>(name: string, options: TestCaseOptionsInterface, rows: readonly Row[], body: (testContext: TestContext, row: Row) => void): void;
    };
    readonly groups: {
        <Row extends TestTableRowInterface>(name: string, rows: readonly Row[], body: (row: Row) => void): void;
        <Row extends TestTableRowInterface>(name: string, options: TestGroupOptionsInterface, rows: readonly Row[], body: (row: Row) => void): void;
    };
    readonly benchmark: (name: string, body: (benchmark: { loop(): boolean }) => void) => void;
    readonly beforeAll: (hook: TestHookType) => void;
    readonly afterAll: (hook: TestHookType) => void;
    readonly beforeEach: (hook: TestHookType) => void;
    readonly beforeEachWithContext: (hook: (testContext: TestContext) => void) => void;
    readonly afterEach: (hook: TestHookType) => void;
}
export const Test: TestInterface = {} as TestInterface;`,
	"nexus/source/testing/Testing.ts": `export { Test } from '@nexus/source/testing/Test';`,
	"nexus/source/testing/Rows.ts":    `export const rows = [{ name: 'empty' }];`,
}

// staticRegistrationImport is the import every judged file starts with, unless a test is about the import.
const staticRegistrationImport = "import { Test } from '@nexus/source/testing/Test';\n"

// runStaticRegistration runs the rule on one test file of the fixture, holding the source given.
func runStaticRegistration(test *testing.T, source string) rule_testing.Result {
	test.Helper()
	files := maps.Clone(staticRegistrationFixture)
	files["source/Parse.Test.ts"] = source
	return rule_testing.RunTypedFiles(test, TestingRequireStaticRegistration, files, "source/Parse.Test.ts")
}

// expectStaticRegistrationFinding holds a result to one finding with the id given, on the text given.
func expectStaticRegistrationFinding(test *testing.T, result rule_testing.Result, id string, on string) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, id)
	diagnostic := result.Diagnostics[0]
	if got := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]; got != on {
		test.Errorf("finding sits on %q, want %q", got, on)
	}
}

// Rule 1: a registration inside a loop, an `if`, a helper function, a callback or a case body, or one that is not a
// statement of its own, registers only as the file runs, and is reported on its callee, hooks as much as cases.
func TestTestingRequireStaticRegistrationReportsANestedRegistration(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"a loop":                    `for(const each of ['a', 'b']) { Test.case('reads', function() {}); }`,
		"an if":                     `if(Math.random() > 0.5) { Test.case('reads', function() {}); }`,
		"a helper function":         `function register(): void { Test.case('reads', function() {}); }`,
		"a callback":                `['a'].forEach(function() { Test.case('reads', function() {}); });`,
		"a case body":               `Test.case('outer', function() { Test.case('reads', function() {}); });`,
		"a loop in a group body":    `Test.group('parse', function() { for(const each of ['a']) { Test.case('reads', function() {}); } });`,
		"no statement of its own":   `const registered = Test.case('reads', function() {});`,
		"a group body passed first": `Test.group('parse', function() { Test.case('reads', function() {}); }, undefined as never);`,
	}
	for name, body := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, staticRegistrationImport+body)
			ids := result.MessageIds()
			found := false
			for index, id := range ids {
				if id != testingRequireStaticRegistrationNestedId {
					continue
				}
				found = true
				diagnostic := result.Diagnostics[index]
				if got := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]; got != "Test.case" {
					test.Errorf("finding sits on %q, want %q", got, "Test.case")
				}
			}
			if !found {
				test.Fatalf("no %s finding, got %v", testingRequireStaticRegistrationNestedId, ids)
			}
		})
	}

	result := runStaticRegistration(test, staticRegistrationImport+
		`for(const each of ['a']) { Test.beforeEach(function() {}); }`)
	expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationNestedId, "Test.beforeEach")
	want := "`Test.beforeEach` is called where it registers only as the file runs, so its cases can't be found by " +
		"reading the file. Call it as a statement at the module's top level or directly in a `Test.group` or " +
		"`Test.groups` body, never in a loop, an `if`, a helper, a callback or a case body, and give values that " +
		"vary to `Test.cases` or `Test.groups` as rows."
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// Rule 1: every registration at the module's top level, or directly in a group body, is silent: a group given
// options, a group nested in a group, an arrow body, and each hook and a benchmark beside the cases.
func TestTestingRequireStaticRegistrationLeavesARegistrationWhereTheFileLoads(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationImport+`
Test.beforeAll(function() {});
Test.afterAll(function() {});
Test.case('reads at the top', function() {});
Test.group('parse', function() {
    Test.beforeEach(function() {});
    Test.beforeEachWithContext(function(testContext) {});
    Test.afterEach(function() {});
    Test.case('reads in a group', function() {});
    Test.table('reads each form', [{ name: 'empty' }], function() {});
    Test.benchmark('a parse', function(benchmark) { while(benchmark.loop()) {} });
    Test.group('nested', { concurrent: true }, () => {
        Test.case('reads in a nested group', function() {});
    });
});`))
}

// Rule 2: a group, case, table or benchmark named by a computed value is reported on the name.
func TestTestingRequireStaticRegistrationReportsAComputedName(test *testing.T) {
	test.Parallel()

	cases := map[string][2]string{
		"a variable":              {`const name = 'reads'; Test.case(name, function() {});`, "name"},
		"a template with a value": {"const kind = 'a'; Test.case(`reads ${kind}`, function() {});", "`reads ${kind}`"},
		"a concatenation": {
			`Test.group('parse ' + 'all', function() { Test.case('reads', function() {}); });`,
			`'parse ' + 'all'`,
		},
		"a table": {
			`const name = 'reads'; Test.table(name, [{ name: 'empty' }], function() {});`,
			"name",
		},
		"a benchmark": {`const name = 'a parse'; Test.benchmark(name, function() {});`, "name"},
	}
	for name, given := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, staticRegistrationImport+given[0])
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationNameId, given[1])
		})
	}

	result := runStaticRegistration(test, staticRegistrationImport+
		`const name = 'reads'; Test.case(name, function() {});`)
	want := "`Test.case` is named by a value computed as the file runs. Write its name out as a string literal, so " +
		"every case can be found without running the file, and give values that vary to `Test.cases` or " +
		"`Test.groups` as rows."
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// Rule 2: a string literal and a template with no substitution are written out, and so is one in parentheses. A
// hook has no name, so its first argument is never read as one.
func TestTestingRequireStaticRegistrationLeavesALiteralName(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationImport+
		"const hook = function(): void {};\n"+
		"Test.case('reads', function() {});\n"+
		"Test.case(`reads a template`, function() {});\n"+
		"Test.case(('reads in parentheses'), function() {});\n"+
		"Test.beforeAll(hook);\n"))
}

// Rule 3: a table's rows that are not written out are reported on the rows, with options given before them or not:
// rows a call builds, a `let`, a const another statement assigns to, a const declared in another file, a const inside
// a function, and a let bound over a top-level const. A const is reported, too, when the file writes through it, with
// a mutating method or an assignment to an element, its length or a row, or hands it where the rule does not follow:
// an argument to another call, an alias, a spread, or a property of an object.
func TestTestingRequireStaticRegistrationReportsComputedRows(test *testing.T) {
	test.Parallel()

	cases := map[string][2]string{
		"a mapped array": {
			`Test.table('reads each form', ['a'].map(function(name) { return { name }; }), function() {});`,
			"['a'].map(function(name) { return { name }; })",
		},
		"a let": {
			`let rows = [{ name: 'empty' }]; Test.table('reads each form', rows, function() {});`,
			"rows",
		},
		"a let after options": {
			`let rows = [{ name: 'empty' }]; Test.table('reads each form', { skip: 'later' }, rows, function() {});`,
			"rows",
		},
		"a const pushed onto":        {"rows.push({ name: 'full' });", "rows"},
		"a const sorted":             {"rows.sort();", "rows"},
		"a const's element assigned": {"rows[0] = { name: 'full' };", "rows"},
		"a const's length assigned":  {"rows.length = 0;", "rows"},
		"a const's row renamed":      {"rows[0].name = 'full';", "rows"},
		"a const's element deleted":  {"delete rows[0];", "rows"},
		"a const handed to a helper": {"helper(rows);", "rows"},
		"a const spread into a call": {"spreadHelper(...rows);", "rows"},
		"a const read through a member it does not know": {
			"(rows as unknown as { renameAll(): void }).renameAll();",
			"rows",
		},
		"a const aliased":           {"const others = rows;", "rows"},
		"a const spread":            {"const others = [...rows];", "rows"},
		"a const held by an object": {"const held = { rows };", "rows"},
		"a reassigned const": {
			`const rows = [{ name: 'empty' }]; rows = [{ name: 'full' }];
Test.table('reads each form', rows, function() {});`,
			"rows",
		},
		"a const holding a call": {
			`const rows = ['a'].map(function(name) { return { name }; });
Test.table('reads each form', rows, function() {});`,
			"rows",
		},
		"a const from another file": {
			`import { rows } from '@nexus/source/testing/Rows';
Test.table('reads each form', rows, function() {});`,
			"rows",
		},
	}
	for name, given := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := given[0]
			if !strings.Contains(source, "Test.table") {
				// A use of a const that changes it, or hands it where the rule does not follow, between the const
				// and the table that reads it.
				source = "function helper(rows: { name: string }[]): void { rows.length; }\n" +
					"function spreadHelper(...rows: { name: string }[]): void { rows.length; }\n" +
					"const rows: { name: string }[] = [{ name: 'empty' }];\n" + source +
					"\nTest.table('reads each form', rows, function() {});"
			}
			result := runStaticRegistration(test, staticRegistrationImport+source)
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationRowsId, given[1])
		})
	}

	// A const declared inside a function is not the file's: the table there is reported for its place and its rows.
	result := runStaticRegistration(test, staticRegistrationImport+`export function register(): void {
    const rows = [{ name: 'empty' }];
    Test.table('reads each form', rows, function() {});
}`)
	rule_testing.ExpectFindings(test, result, testingRequireStaticRegistrationNestedId,
		testingRequireStaticRegistrationRowsId)

	// A let bound over a top-level const of the same name is the let, so its rows are reported too.
	result = runStaticRegistration(test, staticRegistrationImport+`const rows = [{ name: 'empty' }];
export function register(): void {
    let rows = [{ name: 'full' }];
    Test.table('reads each form', rows, function() {});
}`)
	rule_testing.ExpectFindings(test, result, testingRequireStaticRegistrationNestedId,
		testingRequireStaticRegistrationRowsId)

	result = runStaticRegistration(test, staticRegistrationImport+
		`let rows = [{ name: 'empty' }]; Test.table('reads each form', rows, function() {});`)
	want := "`Test.table`'s rows are computed as the file runs. Write them out as an array literal where it is " +
		"registered, or in a const at the module's top level, so each of its rows can be found without running the " +
		"file."
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// Rule 3: rows written out are silent: an array literal, after options, through `as const`, `satisfies` and
// parentheses, and a const at the file's top level holding one, exported or not, read by tables at the top level and
// in a group body, and read through its members, `forms.length`, `forms[0]`, `forms.map(...)`, `forms.filter(...)` and
// `forms.slice()`, and by a type query.
// Another binding of the same name assigned in a function is not the const.
func TestTestingRequireStaticRegistrationLeavesLiteralRows(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationImport+`
const forms = [{ name: 'empty' }, { name: 'full' }];
export const constantForms = [{ name: 'empty' }] as const;
const checkedForms = ([{ name: 'empty' }] satisfies { name: string }[]);
export function reset(): void { let forms: { name: string }[] = []; forms = [{ name: 'later' }]; forms.length; }
const formCount = forms.length;
const formNames = forms.map(function(form) { return form.name; });
const emptyForms = forms.filter(function(form) { return form.name === 'empty'; });
const formCopy = forms.slice();
const firstForm = forms[0]?.name;
type FormType = (typeof forms)[number];
Test.table('reads each form', [{ name: 'empty' }, { name: 'full' }], function() {});
Test.table('reads each skipped form', { skip: 'later' }, [{ name: 'empty' }], function() {});
Test.table('reads each constant form', [{ name: 'empty' }] as const, function() {});
Test.table('reads each checked form', [{ name: 'empty' }] satisfies { name: string }[], function() {});
Test.table('reads each enclosed form', ([{ name: 'empty' }]), function() {});
Test.table('reads each named form', forms, function() {});
Test.table('reads each named constant form', constantForms, function() {});
Test.group('parse', function() {
    Test.table('reads each named checked form', checkedForms, function() {});
    Test.table('reads each named skipped form', { skip: 'later' }, forms, function() {});
});`))
}

// staticRegistrationRowsReadBy is a file holding a rows const, the use given, and a table reading the const.
func staticRegistrationRowsReadBy(use string) string {
	return staticRegistrationImport + "const rows: { name: string }[] = [{ name: 'empty' }];\n" + use +
		"\nTest.table('reads each form', rows, function() {});"
}

// Rule 3: a member that hands its callback the array reads a const when the callback is written inline and declares
// fewer parameters than the array's place, so none of them can be bound to it.
func TestTestingRequireStaticRegistrationLeavesACallbackThatCannotReachTheRows(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"a map whose function takes the row":                `const names = rows.map(function(row) { return row.name; });`,
		"a forEach whose arrow takes the row and its index": `rows.forEach((row, index) => { row.name.at(index); });`,
		"a reduce whose function takes three parameters": `const total = rows.reduce(function(count, row, index) {
    return count + row.name.length + index;
}, 0);`,
	}
	for name, use := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationRowsReadBy(use)))
		})
	}
}

// Rule 3: a member that hands its callback the array refuses a const when the callback may be handed it: one that
// declares the array's parameter, whether it writes through it or not, since the rule does not follow a parameter's
// use, one passed by name, and a function expression reading `arguments`, whose third entry is the array.
func TestTestingRequireStaticRegistrationReportsACallbackThatMayReachTheRows(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"a forEach whose function pushes through the array's parameter": `rows.forEach(function(row, index, array) {
    array.push({ name: 'full' });
});`,
		"a forEach whose function declares the array's parameter, " +
			"refused unread since the rule does not prove non-use": `rows.forEach(function(row, index, array) {
    row.name.at(index);
});`,
		"a reduce whose function takes the array as its fourth parameter": `rows.reduce(function(count, row, index, array) {
    array.length = 0;
    return count;
}, 0);`,
		"a forEach given a callback by name": `function clear(row: { name: string }, index: number, array: { name: string }[]): void {
    array.length = index;
}
rows.forEach(clear);`,
		"a forEach whose function reads arguments": `rows.forEach(function(row) {
    arguments[2].length = 0;
});`,
	}
	for name, use := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, staticRegistrationRowsReadBy(use))
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationRowsId, "rows")
		})
	}
}

// Rule 4: a group body holding anything but registrations and the declarations it may hold is reported on the
// statement: a const, a let, a class, an enum, a call that does work, an if and a loop of its own.
func TestTestingRequireStaticRegistrationReportsWorkInAGroupBody(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"a const":   `const parser = { read: 1 };`,
		"a let":     `let count = 0;`,
		"a class":   `class Parser {}`,
		"an enum":   `enum Kind { Sunlight }`,
		"a call":    `console.log('registering');`,
		"an if":     `if(Math.random() > 0.5) {}`,
		"a loop":    `for(const each of ['a']) {}`,
		"an import": `void import('@nexus/source/testing/Test');`,
	}
	for name, statement := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, staticRegistrationImport+
				"Test.group('parse', function() {\n    "+statement+"\n    Test.case('reads', function() {});\n});")
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationGroupBodyId, statement)
		})
	}

	result := runStaticRegistration(test, staticRegistrationImport+
		"Test.group('parse', { concurrent: true }, () => {\n    const parser = { read: 1 };\n    Test.case('reads', function() {});\n});")
	expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationGroupBodyId,
		"const parser = { read: 1 };")
	want := "A `Test.group` or `Test.groups` body only registers its cases, hooks and groups, beside the " +
		"functions and types they use. Work here runs once as the file registers, and every case shares what it " +
		"makes, unseen by a per-case cache and racing under `{ concurrent: true }`. Move immutable data to the " +
		"module's top level, a per-case fixture into a function the cases call, and an expensive shared one into " +
		"`Test.beforeAll` with a module-level `let`."
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// Rule 4: a group body holding registrations, function declarations, interfaces and type aliases is silent, and so
// is the work done at the top level and in a case body.
func TestTestingRequireStaticRegistrationLeavesAGroupBodyThatOnlyRegisters(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationImport+`
const forms = ['empty', 'full'];
let shared: { read: number } | undefined;
Test.group('parse', function() {
    interface ParserInterface { readonly read: number; }
    type FormType = 'Empty' | 'Full';
    function parser(): ParserInterface { return { read: forms.length }; }
    function form(): FormType { return 'Empty'; }
    Test.beforeAll(function() { shared = parser(); });
    Test.case('reads', function() { const made = parser(); made.read; form(); shared; });
    Test.group('nested', function() {
        Test.case('reads in a nested group', function() {});
    });
});`))
}

// Test is known by where it resolves: an alias, a namespace import and a top-level const alias each reach it, so each
// file's loop is reported.
func TestTestingRequireStaticRegistrationFollowsTheBindingToItsModule(test *testing.T) {
	test.Parallel()

	cases := map[string][2]string{
		"an alias": {`import { Test as T } from '@nexus/source/testing/Test';
for(const each of ['a']) { T.case('reads', function() {}); }`, "T.case"},
		"a namespace import": {`import * as Testing from '@nexus/source/testing/Test';
for(const each of ['a']) { Testing.Test.case('reads', function() {}); }`, "Testing.Test.case"},
		"a const alias": {`import { Test } from '@nexus/source/testing/Test';
const Suite = Test;
for(const each of ['a']) { Suite.case('reads', function() {}); }`, "Suite.case"},
	}
	for name, given := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, given[0])
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationNestedId, given[1])
		})
	}
}

// Test is known at either of its folders: `source/test`, and `source/testing`, its name before Nexus renamed it
// (#m0t). A project whose Nexus has only one of them has a computed name reported, through a namespace import too,
// and a written-out name left, so neither spelling passes with nothing judged.
func TestTestingRequireStaticRegistrationFindsTestInEitherFolder(test *testing.T) {
	test.Parallel()

	for _, folder := range []string{"test", "testing"} {
		test.Run(folder, func(test *testing.T) {
			test.Parallel()
			module := "@nexus/source/" + folder + "/Test"
			run := func(source string) rule_testing.Result {
				files := map[string]string{}
				for path, content := range staticRegistrationFixture {
					files[strings.Replace(path, "nexus/source/testing/", "nexus/source/"+folder+"/", 1)] =
						strings.ReplaceAll(content, "@nexus/source/testing/", "@nexus/source/"+folder+"/")
				}
				files["source/Parse.Test.ts"] = source
				return rule_testing.RunTypedFiles(test, TestingRequireStaticRegistration, files, "source/Parse.Test.ts")
			}

			computed := run("import { Test } from '" + module + "';\n" +
				"const name = 'reads'; Test.case(name, function() {});")
			expectStaticRegistrationFinding(test, computed, testingRequireStaticRegistrationNameId, "name")

			namespace := run("import * as Testing from '" + module + "';\n" +
				"const name = 'reads'; Testing.Test.case(name, function() {});")
			expectStaticRegistrationFinding(test, namespace, testingRequireStaticRegistrationNameId, "name")

			rule_testing.ExpectClean(test, run("import { Test } from '"+module+"';\n"+
				"Test.case('reads', function() {});"))
		})
	}
}

// An object named Test is someone else's: one in a file that never imports Nexus's, and one bound over Nexus's in a
// file that does. A file that imports Test only as a type, or from another module, is left too.
func TestTestingRequireStaticRegistrationLeavesAnotherTest(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"a local object": `const Test = { case: function(name: string, body: () => void): void { body(); } };
for(const each of ['a']) { Test.case(each, function() {}); }`,
		"a shadowing parameter": staticRegistrationImport +
			`type SuiteType = { case: (name: string, body: () => void) => void };
export function register(Test: SuiteType): void { for(const each of ['a']) { Test.case(each, function() {}); } }`,
		"a const in a block": staticRegistrationImport + `{
    const Test = { case: function(name: string, body: () => void): void { body(); } };
    for(const each of ['a']) { Test.case(each, function() {}); }
}`,
		"a catch binding": staticRegistrationImport +
			`type SuiteType = { case: (name: string, body: () => void) => void };
try { JSON.parse('{'); } catch(Test) { for(const each of ['a']) { (Test as SuiteType).case(each, function() {}); } }`,
		"a function expression's own name": staticRegistrationImport + `export const register = function Test(): void {
    for(const each of ['a']) { Test.case(each, function() {}); }
};
Object.assign(register, { case: function(name: string, body: () => void): void { body(); } });`,
		"a type-only import": `import type { TestInterface } from '@nexus/source/testing/Test';
export function register(Test: TestInterface): void { for(const each of ['a']) { Test.case(each, function() {}); } }`,
		"a re-export": `import { Test } from '@nexus/source/testing/Testing';
for(const each of ['a']) { Test.case(each, function() {}); }`,
		"no import": `export function register(): void { for(const each of ['a']) { console.log(each); } }`,
	}
	for name, source := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runStaticRegistration(test, source))
		})
	}
}

// A call to one of Test's other members registers nothing, so it is judged by none of the four parts.
func TestTestingRequireStaticRegistrationLeavesAMemberThatRegistersNothing(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationImport+`
const members = Object.keys(Test);
for(const each of members) { Test.toString(); }
Test.group('parse', function() {
    Test.case('reads', function() { Test.toString(); });
});`))
}

// Each use of a name is judged by the scope it is read in: a parameter, a block's const, a catch binding or a
// function expression's own name bound over Test leaves the uses inside it, and Nexus's Test is still judged in a
// loop at the file's top level after it, so exactly one finding is made.
func TestTestingRequireStaticRegistrationJudgesEachScopeByItsOwnBinding(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"a parameter": `export function register(Test: SuiteType): void {
    for(const each of ['a']) { Test.case(each, function() {}); }
}`,
		"a const in a block": `{
    const Test: SuiteType = { case: function(name: string, body: () => void): void { body(); } };
    for(const each of ['a']) { Test.case(each, function() {}); }
}`,
		"a catch binding": `try { JSON.parse('{'); } catch(Test) {
    for(const each of ['a']) { (Test as SuiteType).case(each, function() {}); }
}`,
		"a function expression's own name": `export const register = function Test(): void {
    for(const each of ['a']) { Test.case(each, function() {}); }
};`,
	}
	for name, shadowing := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, staticRegistrationImport+
				"type SuiteType = { case: (name: string, body: () => void) => void };\n"+shadowing+
				"\nfor(const each of ['a']) { Test.case('reads', function() {}); }")
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationNestedId, "Test.case")
		})
	}
}

// Rule 3: a script's top-level const is a global another file reads without an import, and it is not written out in
// the file that reads it, so a table reading it is reported.
func TestTestingRequireStaticRegistrationReportsRowsFromAScript(test *testing.T) {
	test.Parallel()

	files := maps.Clone(staticRegistrationFixture)
	files["tsconfig.json"] = strings.Replace(files["tsconfig.json"], `"moduleDetection": "force",`, "", 1)
	files["source/Forms.ts"] = `const globalForms = [{ name: 'empty' }];`
	files["source/Parse.Test.ts"] = staticRegistrationImport +
		`Test.table('reads each form', globalForms, function() {});`
	result := rule_testing.RunTypedFiles(test, TestingRequireStaticRegistration, files, "source/Parse.Test.ts")
	expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationRowsId, "globalForms")
}

// Test.cases and Test.groups (#fx409cc, Nexus's rename of Test.table on Dec 16): each takes rows, which are judged as
// a table's were, and a groups body is a group's, run once for each row, so it may hold registrations and no work.
func TestTestingRequireStaticRegistrationJudgesCasesAndGroups(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runStaticRegistration(test, staticRegistrationImport+`
const forms = [{ name: 'empty' }, { name: 'full' }];
Test.cases('reads each form', [{ name: 'empty' }, { name: 'full' }], function() {});
Test.cases('reads each skipped form', { skip: 'later' }, forms, function() {});
Test.groups('each form', forms, function(row) {
    function read(): string { return row.name; }
    Test.beforeEach(function() {});
    Test.case('reads', function() { read(); });
    Test.cases('reads again', [{ name: 'again' }], function() {});
});
Test.groups('each skipped form', { skip: 'later' }, [{ name: 'empty' }], (row) => {
    Test.case('reads', function() { row.name; });
});`))

	for name, given := range map[string][2]string{
		"cases with rows from a call": {
			"Test.cases('reads each form', ['a'].map(function(name) { return { name }; }), function() {});",
			"['a'].map(function(name) { return { name }; })",
		},
		"groups with rows from a let": {
			"let rows = [{ name: 'empty' }];\nTest.groups('each form', rows, function() {});",
			"rows",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runStaticRegistration(test, staticRegistrationImport+given[0])
			expectStaticRegistrationFinding(test, result, testingRequireStaticRegistrationRowsId, given[1])
		})
	}

	work := runStaticRegistration(test, staticRegistrationImport+
		"Test.groups('each form', [{ name: 'empty' }], function(row) {\n    const parser = { read: row.name };\n"+
		"    Test.case('reads', function() { parser.read; });\n});")
	expectStaticRegistrationFinding(test, work, testingRequireStaticRegistrationGroupBodyId,
		"const parser = { read: row.name };")

	nested := runStaticRegistration(test, staticRegistrationImport+
		"for(const each of ['a']) { Test.groups('each form', [{ name: each }], function() {}); }")
	expectStaticRegistrationFinding(test, nested, testingRequireStaticRegistrationNestedId, "Test.groups")

	// A loop in a groups body is work there, and the case it registers registers only as the file runs.
	loopInBody := runStaticRegistration(test, staticRegistrationImport+
		"Test.groups('each form', [{ name: 'empty' }], function(row) {\n"+
		"    for(const each of ['a']) { Test.case(each, function() { row.name; }); }\n});")
	rule_testing.ExpectFindings(test, loopInBody, testingRequireStaticRegistrationGroupBodyId,
		testingRequireStaticRegistrationNestedId, testingRequireStaticRegistrationNameId)

	message := runStaticRegistration(test, staticRegistrationImport+
		"let rows = [{ name: 'empty' }];\nTest.cases('reads each form', rows, function() {});")
	expectStaticRegistrationFinding(test, message, testingRequireStaticRegistrationRowsId, "rows")
	want := "`Test.cases`'s rows are computed as the file runs. Write them out as an array literal where it is " +
		"registered, or in a const at the module's top level, so each of its rows can be found without running the " +
		"file."
	if got := message.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}
