package typescript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noBaseToStringFile names the fixture file.
const noBaseToStringFile = "/repository/source/Stringify.ts"

// noBaseToStringCaseName numbers a row so a failure names which one.
func noBaseToStringCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// asTheTypedNoBaseToStringHarnessWroteIt transforms a fixture the way RunTyped transforms its input.
//
// rule_testing/program.go writes each fixture as strings.TrimSpace(contents)+"\n", so the file on
// disk is offset from the string in the Go literal above it, and a span sliced from the literal is
// shifted at both ends.
func asTheTypedNoBaseToStringHarnessWroteIt(text string) string {
	return strings.TrimSpace(text) + "\n"
}

// decodeNoBaseToStringOptionsForTest routes a fixture through the rule's own decoder.
//
// This rule has the one option surface in the batch where the default is not a zero value:
// ignoredTypeNames defaults to four builtin type names, so a decoder that returned an empty slice
// for an absent key would silently start reporting on Error, RegExp, URL and URLSearchParams. Only
// a fixture routed through the decoder can see that.
func decodeNoBaseToStringOptionsForTest(test *testing.T, raw string) NoBaseToStringOptions {
	test.Helper()
	decoded, decodeNoBaseToStringOptionsError := DecodeNoBaseToStringOptions(json.RawMessage(raw))
	if decodeNoBaseToStringOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", raw, decodeNoBaseToStringOptionsError)
	}
	return decoded
}

// runNoBaseToString runs one case, with or without options.
func runNoBaseToString(test *testing.T, sourceText string, options string) rule_testing.Result {
	test.Helper()
	if options == "" {
		return rule_testing.RunTyped(test, NoBaseToString, noBaseToStringFile, sourceText)
	}
	return rule_testing.RunTypedWithOptions(test, NoBaseToString, noBaseToStringFile, sourceText,
		decodeNoBaseToStringOptionsForTest(test, options))
}

// TestNoBaseToStringStaysSilentOnUpstreamPassCases keeps the one row of upstream's clean list the docs
// read as this rule's clean example.
//
// TestCohereAgreesWithEsLintsCorpora (internal/lint/registry) replays all two hundred and
// twenty-three of upstream's passing rows from typescript-eslint 8.71.0 and agrees on every one, so
// they are proven there: every step of the type walk, through unions, intersections, tuples, arrays
// and a type parameter's constraint, has its clean row in the corpus. The four that shadow `String`
// with a declaration of their own are also TestNoBaseToStringReadsStringByScope's script rows.
func TestNoBaseToStringStaysSilentOnUpstreamPassCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    string
	}{
		{sourceText: "'' + 1;", options: ""},
	}
	for index, testCase := range cases {
		test.Run(noBaseToStringCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runNoBaseToString(test, testCase.sourceText, testCase.options))
		})
	}
}

// TestNoBaseToStringFiresOnUpstreamFailCases keeps the rows of upstream's failing list whose message
// the vendored corpus cannot read, with the span and the rendered message of every finding asserted.
//
// TestCohereAgreesWithEsLintsCorpora replays all ninety-four of upstream's failing rows and agrees on
// every finding's place and id. It compares ids and never the rendered text, and the text carries
// the certainty the type walk computes: "may" where a union's constituents disagree, "will" where
// none stringifies usefully. A walk that answered the wrong certainty would keep every place and id
// and pass the corpus, so each row here is one certainty decision with its sentence asserted:
//
//	may     unknown under checkUnknown, and an unconstrained type parameter under it
//	will    a plain object, and a parenthesized one whose name drops the parentheses
//	may     a union whose constituents disagree; will, one where none is useful
//	will    an intersection with no useful constituent
//	both    the join door: an array of objects, and one of a mixed union
//	both    a tuple with a useless element, and one with a mixed element
//	will    an intersection of tuples
//	may     a type parameter constrained to a mixed union, on the join door and on toString
//	both    the recursive aliases, which only terminate through the visited list
//
// The row concatenating an empty object onto a string is the docs' firing example.
func TestNoBaseToStringFiresOnUpstreamFailCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText   string
		options      string
		wantIds      []string
		wantSpans    []string
		wantMessages []string
	}{
		{
			sourceText: "\ndeclare const x: unknown;\n`${x})`;\n      ",
			options:    "{\"checkUnknown\": true}",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nfunction foo<T>(x: T) {\n  String(x);\n}\n      ",
			options:    "{\"checkUnknown\": true}",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "({}).toString();",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"{}"},
			wantMessages: []string{
				"'{}' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "'' + {};",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"{}"},
			wantMessages: []string{
				"'{}' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nlet someObjectOrString = Math.random() ? { a: true } : 'text';\nsomeObjectOrString.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"someObjectOrString"},
			wantMessages: []string{
				"'someObjectOrString' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nlet someObjectOrObject = Math.random() ? { a: true, b: true } : { a: true };\nsomeObjectOrObject.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"someObjectOrObject"},
			wantMessages: []string{
				"'someObjectOrObject' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ninterface A {}\ninterface B {}\nfunction test(intersection: A & B): string {\n  return `${intersection}`;\n}\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"intersection"},
			wantMessages: []string{
				"'intersection' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\n[{}, {}].join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"[{}, {}]"},
			wantMessages: []string{
				"Using `join()` for [{}, {}] will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass A {\n  a: string;\n}\n[new A(), 'str'].join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"[new A(), 'str']"},
			wantMessages: []string{
				"Using `join()` for [new A(), 'str'] may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, Foo];\ntuple.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"Using `join()` for tuple will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo | string, string];\ntuple.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"Using `join()` for tuple may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, string] & [Foo, Foo];\ntuple.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"Using `join()` for tuple will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  return array.join();\n}\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(value: T) {\n  value.toString();\n}\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"value"},
			wantMessages: []string{
				"'value' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Value = { foo: string } | Value[];\ndeclare const v: Value;\n\nString(v);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"v"},
			wantMessages: []string{
				"'v' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Value = ({ foo: string } | Value)[];\ndeclare const v: Value;\n\nString(v);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"v"},
			wantMessages: []string{
				"'v' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Value = [{ foo: string }, Value];\ndeclare const v: Value;\n\nString(v);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"v"},
			wantMessages: []string{
				"'v' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
	}
	for index, testCase := range cases {
		test.Run(noBaseToStringCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := runNoBaseToString(test, testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if len(result.Diagnostics) != len(testCase.wantSpans) {
				test.Fatalf("wanted %d findings, got %d", len(testCase.wantSpans), len(result.Diagnostics))
			}
			written := asTheTypedNoBaseToStringHarnessWroteIt(testCase.sourceText)
			for findingIndex, wantSpan := range testCase.wantSpans {
				reported := result.Diagnostics[findingIndex]
				gotSpan := written[reported.Range.Pos():reported.Range.End()]
				if gotSpan != wantSpan {
					test.Errorf("finding %d points at %q, wanted %q", findingIndex, gotSpan, wantSpan)
				}
				if reported.Message.Description != testCase.wantMessages[findingIndex] {
					test.Errorf("finding %d reads %q, wanted %q", findingIndex,
						reported.Message.Description, testCase.wantMessages[findingIndex])
				}
			}
		})
	}
}

// TestNoBaseToStringOnShapesUpstreamsCorpusDoesNotWrite covers two tests the imported cases cannot
// separate, both found by mutation.
//
// The first is the constrained type on the join arm. Upstream joins concrete arrays throughout its
// corpus and never a type parameter, so asking for the plain type instead of the constrained one is
// invisible to all three hundred and seventeen rows and then loses every finding on a generic array.
//
// The second is the local shadow of `String`. Upstream asks scope analysis whether any variable of
// that name is declared and treats "none" as the global, and scope.IsGlobalName answers the same question
// through the checker; TestNoBaseToStringReadsStringByScope holds the shapes that decision turns on.
//
// Measured against the installed 8.x build, one program per case, with controls in the same runs.
func TestNoBaseToStringOnShapesUpstreamsCorpusDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		why        string
		sourceText string
		wantIds    []string
	}{
		{
			name:       "join-on-constrained-parameter",
			why:        "a join on a TYPE PARAMETER constrained to an array of objects. The join arm asks for the CONSTRAINED type rather than the plain one, and upstream's corpus joins only concrete arrays, so reading the plain type survives every imported row and then goes silent on every generic array join",
			sourceText: "function f<T extends {}[]>(x: T) {\n  x.join(', ');\n}\n",
			wantIds:    []string{"baseArrayJoin"},
		},
		{
			name:       "join-on-plain-array",
			why:        "the concrete form of the row above, which the corpus does cover, kept beside it so the pair reads as one decision",
			sourceText: "declare const x: {}[];\nx.join(', ');\n",
			wantIds:    []string{"baseArrayJoin"},
		},
		{
			name:       "shadowed-string-call",
			why:        "a local function named String, which upstream declines because its scope lookup finds a declaration, and which scope.IsGlobalName finds as a declaration of this file. Dropping the test reports on every call to a user-defined String",
			sourceText: "function String(x: unknown) { return 'x'; }\ndeclare const o: {};\nString(o);\n",
			wantIds:    []string{},
		},
		{
			name:       "global-string-call",
			why:        "the control: the real global String, which reports",
			sourceText: "declare const o: {};\nString(o);\n",
			wantIds:    []string{"baseToString"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoBaseToString(test, testCase.sourceText, "")
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if len(result.Diagnostics) != len(testCase.wantIds) {
				test.Fatalf("wanted %d findings, got %d, on the case that covers: %s",
					len(testCase.wantIds), len(result.Diagnostics), testCase.why)
			}
		})
	}
}

// noBaseToStringScriptTsConfiguration is the typed harness's project with TypeScript's own module detection
// rather than `force`, so a file with no import or export is a script, as typescript-eslint's fixture
// project reads its rows.
const noBaseToStringScriptTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "auto",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// noBaseToStringOwnLibraryTsConfiguration is a project that brings its own globals in place of
// TypeScript's library, so a fixture can hand the rule a `Boolean` that declares nothing.
const noBaseToStringOwnLibraryTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"noLib": true,
		"types": []
	},
	"include": ["**/*.ts"]
}`

// noBaseToStringOwnLibrary is the least a program needs for its global types, with a `Boolean` that
// declares no coercion method of its own, where TypeScript's declares `valueOf`.
const noBaseToStringOwnLibrary = `interface Object {
    toString(): string;
    toLocaleString(): string;
    valueOf(): Object;
}
interface Function {}
interface CallableFunction {}
interface NewableFunction {}
interface IArguments {}
interface Boolean {}
interface Number {
    toString(): string;
}
interface String {
    toString(): string;
}
interface RegExp {}
interface Array<T> {
    length: number;
    [index: number]: T;
    join(separator?: string): string;
}
`

// runNoBaseToStringInProject runs the rule, unconfigured, on one file of a program built from the given
// tsconfig.
func runNoBaseToStringInProject(
	test *testing.T,
	configuration string,
	files map[string]string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, NoBaseToString, files, noBaseToStringFile,
		func(directory string) {
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
				test.Fatalf("writing the tsconfig: %v", writeError)
			}
		})
}

// TestNoBaseToStringReadsStringByScope pins whether `String(value)` calls the global, the way upstream's
// `findVariable` reads it: the global unless a declaration of this file's is in scope at the call.
//
// The script rows are the ones the checker alone answered wrong. A script's top level is the global
// scope, so a `const String` or `function String` there duplicates lib's (TS2300, TS2451) and the
// checker keeps lib's; the first four clean rows are typescript-eslint 8.71.0's own rows b959df131454,
// 3879dfa83c53, b28b2297fab1 and 31a295c6f625 verbatim, which it reported. Every answer and place here
// is 8.71.0's, replayed through its rule with the row's source type (#tp98te9), except the four rows
// under the comment in the table, where upstream is clean and cohere reports by choice.
func TestNoBaseToStringReadsStringByScope(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
		script     bool
		wantLine   int
	}{
		{"a script's const", "\nconst String = (value: unknown) => 'safe';\nString({});\n    ", true, 0},
		{
			"a script's const from a function",
			"\nconst String = (value: unknown) => 'safe';\nfunction f() {\n  String({});\n}\n    ",
			true,
			0,
		},
		{
			"a script's function from a function",
			"\nfunction String(value: unknown) {\n  return 'safe';\n}\nfunction f() {\n  String({});\n}\n    ",
			true,
			0,
		},
		{
			"a script's untyped function",
			"\nfunction String(value) {\n  return value;\n}\ndeclare const myValue: object;\nString(myValue);\n    ",
			true,
			0,
		},
		{"a script's var", "var String = (value: unknown) => 'safe';\nString({});\n", true, 0},
		{"a script's class", "class String {\n    constructor(value: unknown) {}\n}\nString({});\n", true, 0},
		{"a module's const", "const String = (value: unknown) => 'safe';\nString({});\n", false, 0},
		{
			"a parameter",
			"export function f(String: (value: unknown) => string) {\n    return String({});\n}\n",
			false,
			0,
		},
		{"an import", "import { String } from './elsewhere';\nString({});\n", false, 0},
		{"a script's global", "String({});\n", true, 1},
		{"a module's global", "String({});\nexport {};\n", false, 1},
		{
			"a script's global beside a block's const",
			"{\n    const String = (value: unknown) => 'safe';\n}\nString({});\n",
			true,
			4,
		},
		{
			"a module's global beside a block's const",
			"{\n    const String = (value: unknown) => 'safe';\n}\nString({});\nexport {};\n",
			false,
			4,
		},
		{
			"a global augmentation",
			"declare global {\n    var String: (value: unknown) => string;\n}\nString({});\nexport {};\n",
			false,
			4,
		},
		// A type declares no value, so the call beside it is still the runtime global and its
		// `[object Object]` a real bug. typescript-eslint 8.71.0 is clean on all four, since its
		// `findVariable` counts any definition, a type's included; cohere reports by choice. The script
		// interface is the one that once went silent here, since it merges with lib's `String` and so sat
		// in the file's locals, while the module's reported.
		{"a module's type alias", "type String = { tag: 1 };\nString({});\nexport {};\n", false, 2},
		{"a module's interface", "interface String {\n    tag: 1;\n}\nString({});\nexport {};\n", false, 4},
		{"a script's type alias", "type String = { tag: 1 };\nString({});\n", true, 2},
		{"a script's interface", "interface String {\n    tag: 1;\n}\nString({});\n", true, 4},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			var result rule_testing.Result
			if testCase.script {
				result = runNoBaseToStringInProject(test, noBaseToStringScriptTsConfiguration,
					map[string]string{noBaseToStringFile: testCase.sourceText})
			} else {
				result = runNoBaseToString(test, testCase.sourceText, "")
			}
			if testCase.wantLine == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "baseToString")
			if _, line, column := result.Diagnostics[0].Location(); line != testCase.wantLine || column != 8 {
				test.Fatalf("expected the finding at %d:8, got %d:%d", testCase.wantLine, line, column)
			}
		})
	}
}

// TestNoBaseToStringKeepsUpstreamsLiteralAndBooleanSkips pins the two carve-outs no other fixture can
// tell from the base question, each where typescript-eslint 8.71.0, replayed through its rule, answers
// differently without it (#yh6ppg1).
//
// A regular expression literal is skipped as a literal. With `ignoredTypeNames` emptied, `RegExp` has
// no coercion method but Object's, so the base question alone reports `${/a/}`; upstream's Literal skip
// does not, and a `RegExp` read from a variable still reports.
//
// A boolean is Always before any method is looked up. TypeScript's own `Boolean` declares `valueOf`,
// so the base question answers Always too, and only a program bringing its own library, here one whose
// `Boolean` declares nothing, can tell the two apart; upstream stays silent there while `{}` reports.
func TestNoBaseToStringKeepsUpstreamsLiteralAndBooleanSkips(test *testing.T) {
	test.Parallel()

	const noIgnoredNames = `{"ignoredTypeNames": []}`
	test.Run("a regular expression literal in a template", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, runNoBaseToString(test, "export const Text = `${/a/}`;\n", noIgnoredNames))
	})
	test.Run("a regular expression literal under String", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, runNoBaseToString(test, "export const Text = String(/a/);\n", noIgnoredNames))
	})
	test.Run("a regular expression read from a variable", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, runNoBaseToString(test,
			"const pattern = /a/;\nexport const Text = `${pattern}`;\n", noIgnoredNames), "baseToString")
	})

	ownLibrary := func(test *testing.T, sourceText string) rule_testing.Result {
		test.Helper()
		return runNoBaseToStringInProject(test, noBaseToStringOwnLibraryTsConfiguration, map[string]string{
			noBaseToStringFile:              sourceText,
			"/repository/source/globals.ts": noBaseToStringOwnLibrary,
		})
	}
	test.Run("a boolean whose Boolean declares nothing", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test,
			ownLibrary(test, "declare const flag: boolean;\nexport const Text = `${flag}`;\n"))
	})
	test.Run("booleans joined whose Boolean declares nothing", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test,
			ownLibrary(test, "declare const flags: boolean[];\nexport const Text = flags.join(', ');\n"))
	})
	test.Run("an object under the same library", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test,
			ownLibrary(test, "declare const thing: {};\nexport const Text = `${thing}`;\n"), "baseToString")
	})
}

// TestNoBaseToStringRequiresTheTypedHarness pins the checker guards.
//
// All three listeners start with a nil check, and the shim answers nil from a type query on a nil
// checker rather than panicking, so a rule missing those guards goes silent rather than crashing. A
// vacuous green is the more dangerous of the two failures because nothing announces it.
func TestNoBaseToStringRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	const sourceText = "declare const o: {};\n`${o}`;\n"
	rule_testing.ExpectClean(test, rule_testing.Run(test, NoBaseToString, noBaseToStringFile, sourceText))
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoBaseToString, noBaseToStringFile,
		sourceText), "baseToString")
}

// TestNoBaseToStringDecoderKeepsTheBuiltinIgnoredNames pins the one default in this batch that is
// not a zero value.
//
// ignoredTypeNames defaults to four builtin type names, so a decoder returning an empty slice for an
// absent key would start reporting on every Error, RegExp, URL and URLSearchParams in the tree. An
// explicitly empty list means the opposite and must be honored, which is why the wire field is a
// pointer: absent and empty are different configurations here.
func TestNoBaseToStringDecoderKeepsTheBuiltinIgnoredNames(test *testing.T) {
	test.Parallel()

	cases := []struct {
		raw              string
		wantCheckUnknown bool
		wantIgnored      []string
	}{
		{raw: `{}`, wantIgnored: []string{"Error", "RegExp", "URL", "URLSearchParams"}},
		{
			raw:              `{"checkUnknown": true}`,
			wantCheckUnknown: true,
			wantIgnored:      []string{"Error", "RegExp", "URL", "URLSearchParams"},
		},
		{raw: `{"ignoredTypeNames": ["MyError"]}`, wantIgnored: []string{"MyError"}},
		{raw: `{"ignoredTypeNames": []}`, wantIgnored: []string{}},
	}
	for _, testCase := range cases {
		test.Run(testCase.raw, func(test *testing.T) {
			test.Parallel()
			decoded := decodeNoBaseToStringOptionsForTest(test, testCase.raw)
			if decoded.CheckUnknown != testCase.wantCheckUnknown {
				test.Errorf("checkUnknown decoded to %v, wanted %v",
					decoded.CheckUnknown, testCase.wantCheckUnknown)
			}
			if len(decoded.IgnoredTypeNames) != len(testCase.wantIgnored) {
				test.Fatalf("ignoredTypeNames decoded to %v, wanted %v",
					decoded.IgnoredTypeNames, testCase.wantIgnored)
			}
			for index, wanted := range testCase.wantIgnored {
				if decoded.IgnoredTypeNames[index] != wanted {
					test.Errorf("ignoredTypeNames[%d] is %q, wanted %q",
						index, decoded.IgnoredTypeNames[index], wanted)
				}
			}
		})
	}
}

// TestNoBaseToStringFallsBackWhenHandedNilOptions covers the path a rule configured as a bare
// severity string takes.
//
// A rule named as "error" with no object is handed nil, which the type assertion in Run cannot
// satisfy, so the fallback is the only thing between that configuration and an empty ignored list.
// Every other fixture reaches the rule through the decoder and none can see this line.
func TestNoBaseToStringFallsBackWhenHandedNilOptions(test *testing.T) {
	test.Parallel()

	// An Error is ignored by default, so a fallback that lost the builtin names would report here.
	rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoBaseToString,
		noBaseToStringFile, "declare const e: Error;\n`${e}`;\n"))
	// And the control, so the silence above is a verdict rather than an inert rule.
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoBaseToString,
		noBaseToStringFile, "declare const o: {};\n`${o}`;\n"), "baseToString")
}
