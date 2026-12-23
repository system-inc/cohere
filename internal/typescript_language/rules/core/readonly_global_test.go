package core

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// globalWriteFile is the file each row writes, a script, as ESLint's own rows for these names are.
const globalWriteFile = "Case.ts"

// runGlobalWrite runs one rule, with no options, over a script in a project that has the libraries named.
func runGlobalWrite(
	test *testing.T,
	subject rule.Bound,
	libraries string,
	declared map[string]string,
	sourceText string,
) rule_testing.Result {
	test.Helper()
	files := map[string]string{
		globalWriteFile: sourceText,
		"tsconfig.json": `{
	"compilerOptions": {
		"strict": true, "target": "ES2022", "lib": [` + libraries + `], "moduleDetection": "auto", "types": []
	},
	"include": ["**/*.ts"]
}`,
	}
	maps.Copy(files, declared)
	return rule_testing.RunTypedVerbatimFilesBound(test, subject, files, globalWriteFile)
}

// Both rules report a write to a global the program may not set, and neither reports one it may. Which it is comes
// from the types: the global's own declaration, then the interface of the global object.
//
// ESLint gives every row its same answer, asked of 10.8.1 with a browser's globals, but for the two the names say
// and the ones a project declares, which ESLint is never told of.
func TestAWriteToAGlobalReportsUnlessTheTypesLetItBeSet(test *testing.T) {
	test.Parallel()

	const page = `"ES2022", "DOM"`
	const worker = `"ES2022", "WebWorker"`
	cases := []struct {
		name       string
		libraries  string
		declared   map[string]string
		sourceText string
		isReported bool
	}{
		{name: "a page's handler", libraries: page, sourceText: "onload = null;"},
		{name: "a page's accessor with a setter", libraries: page, sourceText: "location = '/';"},
		{name: "a page's readonly property", libraries: page, sourceText: "window = 1;", isReported: true},
		{name: "a page's method", libraries: page, sourceText: "fetch = 1;", isReported: true},
		{name: "a page's constructor", libraries: page, sourceText: "Event = 1;", isReported: true},
		{name: "a name of the language's own", libraries: page, sourceText: "Array = 1;", isReported: true},
		// `Window` leaves `name` open, and the library declares the global itself as a const
		{name: "a page's name", libraries: page, sourceText: "name = 'x';", isReported: true},
		// ESLint's table calls these two read-only. A page does set both, and `Window` says it may
		{name: "opener, which ESLint reports", libraries: page, sourceText: "opener = null;"},
		{name: "status, which ESLint reports", libraries: page, sourceText: "status = 'x';"},

		{name: "a worker's handler", libraries: worker, sourceText: "onmessage = null;"},
		{name: "a worker's readonly property", libraries: worker, sourceText: "location = 1;", isReported: true},
		{name: "a page's handler with no page", libraries: `"ES2022"`, sourceText: "onclose = null;"},

		{
			name:       "Node's process, a global of no interface",
			libraries:  `"ES2022"`,
			declared:   map[string]string{"node.d.ts": "declare var process: { exitCode: number };"},
			sourceText: "process = 1;",
			isReported: true,
		},
		{
			name:       "a project's own name, which the library's const still decides",
			libraries:  page,
			declared:   map[string]string{"own.ts": "export {};\ndeclare global { var name: string; }"},
			sourceText: "name = 'x';",
			isReported: true,
		},
		{
			name:      "a project's own global, open on its own Window member",
			libraries: page,
			declared: map[string]string{
				"own.d.ts": "declare var flags: string;\ninterface Window { flags: string; }",
			},
			sourceText: "flags = 'x';",
		},
		{
			name:      "a project's own global, readonly on its own Window member",
			libraries: page,
			declared: map[string]string{
				"own.d.ts": "declare var flags: string;\ninterface Window { readonly flags: string; }",
			},
			sourceText: "flags = 'x';",
			isReported: true,
		},
		{
			name:      "a project's own global, a method on its own Window member",
			libraries: page,
			declared: map[string]string{
				"own.d.ts": "declare var track: () => void;\ninterface Window { track(): void; }",
			},
			sourceText: "track = () => {};",
			isReported: true,
		},
		{
			name:      "a declared function, whatever Window says",
			libraries: page,
			declared: map[string]string{
				"own.d.ts": "declare function track(): void;\ninterface Window { track: () => void; }",
			},
			sourceText: "track = () => {};",
			isReported: true,
		},
		{
			name:      "a declared class, whatever Window says",
			libraries: page,
			declared: map[string]string{
				"own.d.ts": "declare class Tracker {}\ninterface Window { Tracker: typeof Tracker; }",
			},
			sourceText: "Tracker = 1;",
			isReported: true,
		},
		{
			name:      "a declared enum, whatever Window says",
			libraries: page,
			declared: map[string]string{
				"own.d.ts": "declare enum Mode { On }\ninterface Window { Mode: typeof Mode; }",
			},
			sourceText: "Mode = 1;",
			isReported: true,
		},
		{
			name:       "a global the program's own source declares",
			libraries:  page,
			declared:   map[string]string{"own.ts": "export {};\ndeclare global { var counter: number; }"},
			sourceText: "counter = 1;",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			for _, subject := range []struct {
				bound     rule.Bound
				messageId string
			}{
				{rule_testing.EntryOf(test, NoGlobalAssign).Unconfigured, "noGlobalAssign"},
				{rule_testing.EntryOf(test, NoImplicitGlobals).Unconfigured, "assignmentToReadonlyGlobal"},
			} {
				result := runGlobalWrite(
					test, subject.bound, testCase.libraries, testCase.declared, testCase.sourceText)
				if testCase.isReported {
					rule_testing.ExpectFindings(test, result, subject.messageId)
				} else {
					rule_testing.ExpectClean(test, result)
				}
			}
		})
	}
}

// no-implicit-globals reports the whole assignment around a read-only global, wherever it stands, and leaves an
// update that also reads to no-global-assign. Each row's answer and span is ESLint 10.8.1's.
func TestNoImplicitGlobalsReportsTheAssignmentToAReadonlyGlobal(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		// reported is the text of each finding, none where the rule stays silent
		reported []string
	}{
		{"Array = 1;", []string{"Array = 1"}},
		{"(Array) = 1;", []string{"(Array) = 1"}},
		{"for (Array in {});", []string{"for (Array in {});"}},
		{"for (Array of []);", []string{"for (Array of []);"}},
		{"[Array] = [];", []string{"[Array] = []"}},
		{"[...Array] = [];", []string{"[...Array] = []"}},
		{"({Array} = {});", []string{"{Array} = {}"}},
		{"({a: Array} = {});", []string{"{a: Array} = {}"}},
		{"[Array, Object] = [];", []string{"[Array, Object] = []", "[Array, Object] = []"}},
		// ESLint gives one name with a default two findings that say the same thing, where this gives one
		{"[Array = 2] = [];", []string{"[Array = 2] = []"}},
		{"for ([Array = 2] of []);", []string{"for ([Array = 2] of []);"}},
		{"const read = Array = 1; export {};", []string{"Array = 1"}},
		{"export {}; (() => { Array = 1; })();", []string{"Array = 1"}},
		{"'use strict'; Array = 1;", []string{"Array = 1"}},

		{"Array += 1;", nil},
		{"Array++;", nil},
		{"--Array;", nil},
		{"Array ||= 1;", nil},
		{"[Array.from] = [];", nil},
		{"globalThis.Array = 1;", nil},
		{"export {}; let taken; taken = Array;", nil},
		{"export {}; ((Array) => { Array = 1; })();", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			subject := rule_testing.EntryOf(test, NoImplicitGlobals).Unconfigured
			result := runGlobalWrite(test, subject, `"ES2022"`, nil, testCase.sourceText)
			reported := []string{}
			for _, finding := range result.Diagnostics {
				if finding.Message.Id != "assignmentToReadonlyGlobal" {
					test.Errorf("reported %s", finding.Message.Id)
				}
				reported = append(reported, testCase.sourceText[finding.Range.Pos():finding.Range.End()])
			}
			if len(reported) != len(testCase.reported) {
				test.Fatalf("reported %q, want %q", reported, testCase.reported)
			}
			for index, text := range testCase.reported {
				if reported[index] != text {
					test.Errorf("reported %q, want %q", reported[index], text)
				}
			}
		})
	}
}

// A script that declares a global's name itself is reported for the declaration and not for the writes after it,
// as ESLint 10.8.1 has it. A declaration in another scope is not the script's.
func TestNoImplicitGlobalsReportsAGlobalTheScriptDeclaresOnce(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		messages   []string
	}{
		{"var Array = 1; Array = 2;", []string{"globalNonLexicalBinding"}},
		{"Array = 2; var Array;", []string{"globalNonLexicalBinding"}},
		{"function Array() {} Array = 2;", []string{"globalNonLexicalBinding"}},
		{"let Array = 1; Array = 2;", nil},
		{"class Array {} Array = 2;", nil},
		{"interface Array<T> {} Array = 2;", nil},
		{"{ let Array; } Array = 2;", []string{"assignmentToReadonlyGlobal"}},
		{
			"function f() { var Array; } Array = 2;",
			[]string{"globalNonLexicalBinding", "assignmentToReadonlyGlobal"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			subject := rule_testing.EntryOf(test, NoImplicitGlobals).Unconfigured
			result := runGlobalWrite(test, subject, `"ES2022"`, nil, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.messages...)
		})
	}
}
