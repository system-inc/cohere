package typescript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

const unsafeFunctionFile = "/repository/source/Thing.ts"

// Every fixture runs typed, since the shadow guard asks the checker; through the untyped harness the
// rule declines every file and each clean fixture would pass having proven nothing.

// scriptTsConfiguration is the typed harness's project with TypeScript's own module detection rather
// than `force`, so a file with no import or export is a script, as typescript-eslint's tester parses a
// row that sets no source type of its own.
const scriptTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "auto",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// runTypedAsAScript runs a rule typed on one fixture its program reads as a script.
func runTypedAsAScript(
	test *testing.T,
	subject rule.Rule[rule.NoOptions],
	fileName string,
	sourceText string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{fileName: sourceText}, fileName,
		func(directory string) {
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(scriptTsConfiguration), 0o644); writeError != nil {
				test.Fatalf("writing the script tsconfig: %v", writeError)
			}
		})
}

func TestNoUnsafeFunctionTypeFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a variable annotation", "export let handler: Function;\n"},
		{"a parameter annotation", "export function run(callback: Function) {\n    return callback;\n}\n"},
		{"a return annotation", "export function make(): Function {\n    return () => {};\n}\n"},
		{"a property annotation", "export interface Thing {\n    handler: Function;\n}\n"},
		// A heritage clause is a different node kind from a type reference, so a rule listening only
		// for annotations would pass every case above and miss both of these.
		{"an interface extending it", "export interface Thing extends Function {}\n"},
		{"a class implementing it", "export class Thing implements Function {}\n"},
		// Nested inside another type, which a listener keyed to declarations rather than to type
		// references would not reach.
		{"inside an array type", "export let handlers: Function[];\n"},
		{"inside a union", "export let handler: Function | undefined;\n"},
		{"as a type argument", "export let handlers: Array<Function>;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTyped(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText),
				"bannedFunctionType",
			)
		})
	}
}

func TestNoUnsafeFunctionTypeStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// The decision is "is this the global Function type", and the way to get it wrong is to match
		// the identifier anywhere it appears. Each of these contains the word in a position that is
		// not the banned type.
		{"an explicit signature", "export let handler: () => void;\n"},
		{"a parameterised signature", "export let handler: (input: string) => number;\n"},
		{"a name that merely contains it", "export let handler: FunctionLike;\n"},
		{"a property named function-ish", "export const Settings = { Function: true };\n"},
		{"a string containing the word", "export const Message = 'Function';\n"},
		// `Function` as a value rather than a type. The rule is about type positions, and a listener
		// keyed to identifiers rather than to type nodes would fire on all of these.
		{"a call to the constructor", "export const Made = Function('return 1');\n"},
		{"a static method call", "export const Bound = Function.prototype.bind;\n"},
		{"an instanceof check", "export const IsFunction = (value: unknown) => value instanceof Function;\n"},
		// A qualified name. `Foo.Function` is a member of some namespace and has nothing to do with
		// the global type, and the TypeName of that reference is not an identifier. Without the
		// identifier-kind check the rule reads the trailing name and fires, which is a false positive
		// on a type the author owns. This fixture is the only thing pinning that check: mutation
		// testing found it surviving with the rest of the pair in place.
		{"a qualified name ending in Function", "export let handler: Foo.Function;\n"},
		{"a namespaced import member", "import * as ns from './ns.ts';\nexport let handler: ns.Function;\n"},
		// The shadowing guard. A `Function` the file declares is the author's type, not the global.
		{"a locally declared interface", "interface Function {\n    tag: string;\n}\nexport let handler: Function;\n"},
		{"a locally declared type alias", "type Function = (input: string) => void;\nexport let handler: Function;\n"},
		{"a locally declared class", "class Function {\n    tag = 'x';\n}\nexport let handler: Function;\n"},
		// An enum shadows too, measured with the checker rather than assumed: an enum declares a
		// value and a type of the same name, so the annotation resolves to the enum rather than to
		// the global.
		{"a locally declared enum", "enum Function {\n    A,\n}\nexport let handler: Function;\n"},
		// oxc's own passing test case, and it was a false positive here until oxc's fixtures were
		// read: the annotation inside the block names the block's alias.
		{"a block-scoped type alias", "{\n    type Function = () => void;\n    let value: Function;\n}\n"},
		{"a generic signature", "export let value: <T>(input: T) => T;\n"},
		// A type parameter shadows as a declaration does, `infer` included, and so does an import.
		// The file-wide walk this replaced counted none of them and reported each; every row here
		// replayed clean through typescript-eslint 8.71.0's rule.
		{"a type parameter of an alias", "export type Box<Function> = Function;\n"},
		{
			"an infer declaration",
			"export type Unwrap<Value> = Value extends Array<infer Function> ? Function : never;\n",
		},
		{
			"a type parameter of a function",
			"export function identity<Function>(value: Function): Function {\n    return value;\n}\n",
		},
		{"a type parameter of a class", "export class Holder<Function> {\n    held?: Function;\n}\n"},
		{"a type parameter of an interface", "export interface Wrapper<Function> {\n    held: Function;\n}\n"},
		{"a mapped type's key", "export type Mapped = { [Function in \"a\" | \"b\"]: Function };\n"},
		{"an imported name", "import { Function } from \"./elsewhere\";\nexport let handler: Function;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.RunTyped(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText),
			)
		})
	}
}

// unsafeFunctionPlacedCase is a source that reports once, and the line and column it reports at.
type unsafeFunctionPlacedCase struct {
	name       string
	sourceText string
	wantLine   int
	wantColumn int
}

// expectOneUnsafeFunctionAt asserts a run reported once, at the case's place.
func expectOneUnsafeFunctionAt(test *testing.T, result rule_testing.Result, testCase unsafeFunctionPlacedCase) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, "bannedFunctionType")
	_, line, column := result.Diagnostics[0].Location()
	if line != testCase.wantLine || column != testCase.wantColumn {
		test.Fatalf("expected the finding at %d:%d, got %d:%d", testCase.wantLine, testCase.wantColumn, line, column)
	}
}

// TestNoUnsafeFunctionTypeReadsShadowsByScope pins that a shadow reaches only the references its scope
// holds, so the global `Function` beside it still reports.
//
// The file-wide walk this replaced skipped the whole file on any declared `Function`, so it went silent
// on every one of these, the direction a clean fixture never catches. Each place is typescript-eslint
// 8.71.0's answer, replayed through its rule.
func TestNoUnsafeFunctionTypeReadsShadowsByScope(test *testing.T) {
	test.Parallel()

	for _, testCase := range []unsafeFunctionPlacedCase{
		{"another alias's global", "export type Box<Function> = Function;\nexport type Other = Function;\n", 2, 21},
		{
			"outside the function whose type parameter it is",
			"export function identity<Function>(value: Function): Function {\n    return value;\n}\n" +
				"export let other: Function;\n",
			4,
			19,
		},
		{
			"outside the block that declares it",
			"{\n    type Function = () => void;\n}\nexport let handler: Function;\n",
			4,
			21,
		},
		{
			"outside the namespace that declares it",
			"namespace Space {\n    export interface Function {\n        tag: string;\n    }\n}\n" +
				"export let handler: Function;\n",
			6,
			21,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectOneUnsafeFunctionAt(test,
				rule_testing.RunTyped(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText), testCase)
		})
	}
}

// TestNoUnsafeFunctionTypeReadsAGlobalAugmentationAsTheGlobal pins that `declare global` adds to the
// global `Function` rather than shadowing it.
//
// The augmentation is a declaration of this file, so asking the checker whether the name resolves to one
// goes silent on the use outside the block, which upstream reports. Inside the block upstream's scope
// holds the declaration and stays silent. Each answer and place is typescript-eslint 8.71.0's.
func TestNoUnsafeFunctionTypeReadsAGlobalAugmentationAsTheGlobal(test *testing.T) {
	test.Parallel()

	augmentation := "declare global {\n    interface Function {\n        tag: string;\n    }\n"
	for _, testCase := range []struct {
		name       string
		sourceText string
	}{
		{
			"a use inside the block",
			augmentation + "    interface Holder {\n        held: Function;\n    }\n}\nexport {};\n",
		},
		{"a declaration inside the block", augmentation + "    let held: Function;\n}\nexport {};\n"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.RunTyped(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText))
		})
	}

	for _, testCase := range []unsafeFunctionPlacedCase{
		{"a use outside the block", augmentation + "}\nexport let handler: Function;\n", 6, 21},
		{
			"a use inside a block that declares no shadow",
			"declare global {\n    interface Holder {\n        held: Function;\n    }\n}\nexport {};\n",
			3,
			15,
		},
		{
			"a use outside an ambient module's interface",
			"declare module \"elsewhere\" {\n    interface Function {\n        tag: string;\n    }\n}\n" +
				"export let handler: Function;\n",
			6,
			21,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectOneUnsafeFunctionAt(test,
				rule_testing.RunTyped(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText), testCase)
		})
	}
}

// TestNoUnsafeFunctionTypeReadsAScriptsGlobals pins a script's top level as the global scope upstream reads
// it as.
//
// There `type Function = () => void` duplicates lib's `Function` (TS2300), and the checker resolves the
// annotation to lib's, so asking it alone reports a type the author declared. A declaration in a block is
// still a block's. Each answer and place is typescript-eslint 8.71.0's, replayed with a script's source
// type.
func TestNoUnsafeFunctionTypeReadsAScriptsGlobals(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
	}{
		{"an alias", "type Function = () => void;\nlet handler: Function;\n"},
		{"an interface", "interface Function {\n    tag: string;\n}\nlet handler: Function;\n"},
		{"an enum", "enum Function {\n    A,\n}\nlet handler: Function;\n"},
		{"a class", "class Function {}\nlet handler: Function;\n"},
		{
			"a reference in a function",
			"type Function = () => void;\nfunction make() {\n    let handler: Function;\n    return handler;\n}\n",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				runTypedAsAScript(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText))
		})
	}

	for _, testCase := range []unsafeFunctionPlacedCase{
		{"no declaration", "let handler: Function;\n", 1, 14},
		{"a declaration in a block", "{\n    type Function = () => void;\n}\nlet handler: Function;\n", 4, 14},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectOneUnsafeFunctionAt(test,
				runTypedAsAScript(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText), testCase)
		})
	}
}

// TestNoUnsafeFunctionTypeReportsWhereUpstreamsLookupLooksPast pins two findings upstream does not make,
// both cohere's on purpose.
//
// typescript-eslint 8.71.0 is clean on each, replayed through its rule. Its `isReferenceToGlobalFunction`
// takes the first reference of the name that the annotation's scope holds, not the annotation's own: in
// the first that is the initializer's write to the value `Function`, and in the second the true branch's
// `Function`, which resolves to the `infer`. Neither is what the annotation names. A value declares no
// type, and an `infer` reaches only the true branch, so both annotations are lib's `Function`, as the
// checker says. Neither shape is a row of typescript-eslint's corpus.
func TestNoUnsafeFunctionTypeReportsWhereUpstreamsLookupLooksPast(test *testing.T) {
	test.Parallel()

	for _, testCase := range []unsafeFunctionPlacedCase{
		{"a value with an initializer", "let Function = 1;\nexport let handler: Function;\n", 2, 21},
		{
			"an infer name reused in the false branch",
			"export type Unwrap<Value> = Value extends Array<infer Function> ? Function : Function;\n",
			1,
			78,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectOneUnsafeFunctionAt(test,
				rule_testing.RunTyped(test, NoUnsafeFunctionType, unsafeFunctionFile, testCase.sourceText), testCase)
		})
	}
}
