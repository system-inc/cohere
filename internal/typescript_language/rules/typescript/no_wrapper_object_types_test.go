package typescript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const wrapperObjectFile = "/repository/source/Thing.ts"

// wrapperObjectScriptTsConfiguration is the typed harness's project with TypeScript's own module detection
// rather than `force`, so a file with no import or export is a script, as upstream's tester parses this
// rule's rows.
const wrapperObjectScriptTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "auto",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// runWrapperObjectTypesAsAScript runs the rule typed on a fixture its program reads as a script.
func runWrapperObjectTypesAsAScript(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return runWrapperObjectTypesOnFiles(test, map[string]string{wrapperObjectFile: sourceText}, wrapperObjectFile)
}

// runWrapperObjectTypesOnFiles runs the rule typed on one file of a program whose files without an import or
// export are scripts.
func runWrapperObjectTypesOnFiles(test *testing.T, files map[string]string, subjectFile string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, NoWrapperObjectTypes, files, subjectFile, func(directory string) {
		path := filepath.Join(directory, "tsconfig.json")
		if writeError := os.WriteFile(path, []byte(wrapperObjectScriptTsConfiguration), 0o644); writeError != nil {
			test.Fatalf("writing the script tsconfig: %v", writeError)
		}
	})
}

// The fixtures below are seeded from oxc's own pass and fail vectors rather than invented, which is
// the discipline that found a shipped false positive in this package. A porter's fixtures encode the
// porter's beliefs; the upstream corpus is the only source of cases independent of them.
//
// Every fixture runs typed, since the shadow guard asks the checker; through the untyped harness the
// rule declines every file and each clean fixture would pass having proven nothing.

func TestNoWrapperObjectTypesFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"BigInt", "export let value: BigInt;\n"},
		{"Boolean", "export let value: Boolean;\n"},
		{"Number", "export let value: Number;\n"},
		{"Object", "export let value: Object;\n"},
		{"String", "export let value: String;\n"},
		{"Symbol", "export let value: Symbol;\n"},
		// Nested positions, all from oxc's fail vector. A listener keyed to declarations rather than
		// to type references reaches none of these.
		{"inside a property type", "export let value: { property: Number };\n"},
		{"in a type alias", "export type MyType = Number;\n"},
		{"in a tuple", "export type MyType = [Number];\n"},
		{"in an assertion", "export const Value = 0 as Number;\n"},
		// `implements` is a type position even though `extends` is not, which is the distinction this
		// rule exists to get right.
		{"a class implementing it", "export class MyClass implements Number {}\n"},
		{"an interface extending it", "export interface MyInterface extends Number {}\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText),
				"bannedWrapperObjectType",
			)
		})
	}
}

// TestNoWrapperObjectTypesReportsEachWrapper pins that a type naming two wrappers reports twice.
//
// oxc lists `Number & String` in its fail vector without saying how many diagnostics it produces.
// One report for the whole annotation would leave the second name unfixed and the author would
// repair half the problem, so the count is asserted rather than assumed.
func TestNoWrapperObjectTypesReportsEachWrapper(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test,
		rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, "export type MyType = Number & String;\n"),
		"bannedWrapperObjectType", "bannedWrapperObjectType")
}

// TestNoWrapperObjectTypesReadsShadowsByScope pins that a shadow reaches only the references its scope
// holds, so the global name beside it still reports, and on the line it is written.
//
// A shadow guard collecting names across the whole file goes silent on all of these, which is the
// direction that hides findings rather than inventing them, and so the one a clean fixture never
// catches. Each row and its line is typescript-eslint 8.71.0's answer, replayed through its rule.
func TestNoWrapperObjectTypesReadsShadowsByScope(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantLine   int
	}{
		{"another alias's global", "export type Box<Symbol> = Symbol;\nexport type Other = Symbol;\n", 2},
		{
			"outside the function whose type parameter it is",
			"export function identity<String>(value: String): String {\n    return value;\n}\nexport let other: String;\n",
			4,
		},
		{"outside the block that declares it", "{\n    type Number = 0 | 1;\n}\nexport let value: Number;\n", 4},
		{
			"outside the namespace that declares it",
			"namespace Space {\n    export interface Number {\n        tag: string;\n    }\n}\nexport let value: Number;\n",
			6,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "bannedWrapperObjectType")
			if _, line, _ := result.Diagnostics[0].Location(); line != testCase.wantLine {
				test.Fatalf("expected the finding on line %d, got line %d", testCase.wantLine, line)
			}
		})
	}
}

// TestNoWrapperObjectTypesReadsAGlobalAugmentationAsTheWrapper pins that `declare global` adds to the
// wrapper rather than shadowing it.
//
// The augmentation is a declaration of this file, so asking the checker whether the name resolves to one
// went silent on the use outside the block, which upstream reports. Inside the block upstream's scope
// holds the declaration and stays silent, and a plain module-level interface still shadows. Each answer
// and line is typescript-eslint 8.71.0's, replayed through its rule.
func TestNoWrapperObjectTypesReadsAGlobalAugmentationAsTheWrapper(test *testing.T) {
	test.Parallel()

	augmentation := "declare global {\n    interface Symbol {\n        x: 1;\n    }\n"
	clean := []struct {
		name       string
		sourceText string
	}{
		{
			"a use inside the block",
			augmentation + "    interface Holder {\n        held: Symbol;\n    }\n}\nexport {};\n",
		},
		{"a declaration inside the block", augmentation + "    let held: Symbol;\n}\nexport {};\n"},
		{"a module-level interface", "interface Symbol {\n    x: 1;\n}\nexport let value: Symbol;\n"},
	}
	for _, testCase := range clean {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText))
		})
	}

	fires := []struct {
		name       string
		sourceText string
		wantLine   int
	}{
		{"a use outside the block", augmentation + "}\nexport let value: Symbol;\n", 6},
		{
			"a use inside a block that declares no shadow",
			"declare global {\n    interface Holder {\n        held: Symbol;\n    }\n}\nexport {};\n",
			3,
		},
		{
			"a use outside an ambient module's interface",
			"declare module \"elsewhere\" {\n    interface Symbol {\n        x: 1;\n    }\n}\nexport let value: Symbol;\n",
			6,
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "bannedWrapperObjectType")
			if _, line, _ := result.Diagnostics[0].Location(); line != testCase.wantLine {
				test.Fatalf("expected the finding on line %d, got line %d", testCase.wantLine, line)
			}
		})
	}
}

// TestNoWrapperObjectTypesReadsAnotherFilesGlobalAsTheWrapper pins that only this file's declarations
// shadow.
//
// Another file's global `interface Symbol`, a script's or a `declare global` block's, merges into the
// symbol this file's annotation resolves to, so counting every source file's declarations would go
// silent here. Upstream lints one file with one scope, which holds no `Symbol` of the file's own, and
// typescript-eslint 8.71.0 reports the annotation at 1:19, replayed through its rule on the file alone.
func TestNoWrapperObjectTypesReadsAnotherFilesGlobalAsTheWrapper(test *testing.T) {
	test.Parallel()

	const declaringFile = "/repository/source/a.ts"
	const subjectFile = "/repository/source/b.ts"
	for _, testCase := range []struct {
		name          string
		declaringText string
	}{
		{"a script's interface", "interface Symbol {\n    x: 1;\n}\n"},
		{
			"a module's global augmentation",
			"declare global {\n    interface Symbol {\n        x: 1;\n    }\n}\nexport {};\n",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runWrapperObjectTypesOnFiles(test, map[string]string{
				declaringFile: testCase.declaringText,
				subjectFile:   "export let value: Symbol;\n",
			}, subjectFile)
			rule_testing.ExpectFindings(test, result, "bannedWrapperObjectType")
			if _, line, column := result.Diagnostics[0].Location(); line != 1 || column != 19 {
				test.Fatalf("expected the finding at 1:19, got %d:%d", line, column)
			}
		})
	}
}

// TestNoWrapperObjectTypesReportsWhereUpstreamsLookupLooksPast pins two findings upstream does not make,
// both cohere's on purpose.
//
// typescript-eslint 8.71.0 is clean on each, replayed through its rule. Its `isReferenceToGlobalFunction`
// takes the first reference of the name that the annotation's scope holds, not the annotation's own: in
// the first that is the initializer's write to the value `Number`, and in the second the true branch's
// `Number`, which resolves to the `infer`. Neither is what the annotation names. A value declares no type,
// and an `infer` reaches only the true branch, so both annotations are lib's wrapper, as the checker says.
// Neither shape is a row of typescript-eslint's corpus.
func TestNoWrapperObjectTypesReportsWhereUpstreamsLookupLooksPast(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantLine   int
		wantColumn int
	}{
		{
			"a value with an initializer",
			"let Number = 1;\nexport let value: Number;\nexport const Held = Number;\n",
			2,
			19,
		},
		{
			"an infer name reused in the false branch",
			"export type Unwrap<Value> = Value extends Array<infer Number> ? Number : Number;\n",
			1,
			74,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "bannedWrapperObjectType")
			_, line, column := result.Diagnostics[0].Location()
			if line != testCase.wantLine || column != testCase.wantColumn {
				test.Fatalf("expected the finding at %d:%d, got %d:%d",
					testCase.wantLine, testCase.wantColumn, line, column)
			}
		})
	}
}

// TestNoWrapperObjectTypesReadsAScriptsGlobals pins the script's top level as the global scope upstream
// reads it as.
//
// There `type Number = 0 | 1` duplicates lib's `Number`, and the checker resolves the annotation to
// lib's, so asking it alone reported typescript-eslint 8.71.0's own row 69f28152ebf6, the first case
// here verbatim. A declaration in a block is still a block's, which the last case holds. Each answer is
// 8.71.0's, replayed through its rule with a script's source type.
func TestNoWrapperObjectTypesReadsAScriptsGlobals(test *testing.T) {
	test.Parallel()

	clean := []struct {
		name       string
		sourceText string
	}{
		{"typescript-eslint's script alias row", "\ntype Number = 0 | 1;\nlet value: Number;\n    "},
		{"an enum", "enum Number {\n    A,\n}\nlet value: Number;\n"},
		{"a class", "class Number {}\nlet value: Number;\n"},
		{
			"a reference in a function",
			"type String = \"a\";\nfunction make() {\n    let value: String;\n    return value;\n}\n",
		},
		{
			"typescript-eslint's type parameter row",
			"\ntype T<Symbol> = Symbol;\ntype U<UU> = UU extends T<infer Function> ? Function : never;\n    ",
		},
	}
	for _, testCase := range clean {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runWrapperObjectTypesAsAScript(test, testCase.sourceText))
		})
	}

	fires := []struct {
		name       string
		sourceText string
	}{
		{"no declaration", "let value: Number;\n"},
		{"a declaration in a block", "{\n    type Number = 0 | 1;\n}\nlet value: Number;\n"},
		// Cohere's favour, ruled so: a value does not shadow a type. The `var` merges into lib's
		// global `Number` and declares no type, so the annotation is lib's wrapper. typescript-eslint
		// 8.71.0 is silent here, replayed with a script's source type, since its `findVariable` counts
		// a variable of any meaning, and so was this rule's guard before scope.IsGlobalName, which
		// counted every declaration of this file the merged symbol held.
		{"a script's top-level var", "var Number = 1;\nlet value: Number;\n"},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runWrapperObjectTypesAsAScript(test, testCase.sourceText),
				"bannedWrapperObjectType")
		})
	}
}

// TestNoWrapperObjectTypesFixesToThePrimitive proves what the fix actually writes.
//
// A fix is the one part of a rule that rewrites source, so a wrong range or wrong text changes
// something else silently. Each wrapper maps to its own primitive, and getting that mapping wrong
// would produce code that compiles and means something different.
func TestNoWrapperObjectTypesFixesToThePrimitive(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantSource string
	}{
		{"Number", "export let value: Number;\n", "export let value: number;\n"},
		{"String", "export let value: String;\n", "export let value: string;\n"},
		{"BigInt", "export let value: BigInt;\n", "export let value: bigint;\n"},
		{"Boolean", "export let value: Boolean;\n", "export let value: boolean;\n"},
		{"Object", "export let value: Object;\n", "export let value: object;\n"},
		{"Symbol", "export let value: Symbol;\n", "export let value: symbol;\n"},
		// The fix replaces only the name, leaving the rest of the annotation intact.
		{
			"inside a property type",
			"export let value: { property: Number };\n",
			"export let value: { property: number };\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFixedSource(test,
				rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText),
				testCase.wantSource)
		})
	}
}

// TestNoWrapperObjectTypesOffersNoFixForImplements pins the one place a fix is withheld.
//
// `class C implements number {}` does not compile, so replacing the name there would hand the author
// a repair that breaks the build. oxc makes the same distinction.
func TestNoWrapperObjectTypesOffersNoFixForImplements(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(
		test,
		NoWrapperObjectTypes,
		wrapperObjectFile,
		"export class MyClass implements Number {}\n",
	)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("expected one finding, got %d", len(result.Diagnostics))
	}
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("expected no fix on an implements clause, got %d", len(result.Diagnostics[0].Fixes))
	}
}

func TestNoWrapperObjectTypesStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"the primitive", "export let value: number;\n"},
		{"another primitive", "export let value: bigint;\n"},
		{"a name that merely contains it", "export let value: NumberLike;\n"},
		{"an unrelated type", "export let value: Other;\n"},
		{"a signature", "export let value: () => void;\n"},
		// The case that is easy to get backwards, and it is oxc's, not mine. A class extends a
		// *value*, and `Number` the value is a real constructor, so this is legal TypeScript that
		// means what it says. Only `implements` puts the name back in a type position.
		{"a class extending it", "export class MyClass extends Number {}\n"},
		// Wrapper names as values rather than types. The rule is about type positions.
		{"a variable named Number", "let Number;\nexport const Held = Number;\n"},
		{"a constructor call", "export const Made = String(1);\n"},
		// Shadowing, from oxc's pass vector. A file that declares its own `Number` has redefined the
		// name and the rule must not flag the author's own type.
		{"a shadowing type alias", "type Number = 0 | 1;\nexport let value: Number;\n"},
		{"a shadowing interface", "interface Number {\n    tag: string;\n}\nexport let value: Number;\n"},
		// An enum shadows too, and that was measured rather than assumed. An enum declares a value
		// and a type of the same name, so the annotation below resolves to the enum: asked through
		// the checker, `Number` here resolves to a declaration in this file, while without the enum
		// it resolves into a library declaration file. The shadow walk counted only interface, type
		// alias and class until it was lifted onto the shelf, so this was a false positive on a name
		// the author owns.
		{"a shadowing enum", "enum Number {\n    A,\n}\nexport let value: Number;\n"},
		// Nested shadowing. A top-level scan misses this, which was a real false positive in this
		// package before oxc's corpus was read.
		{"a block-scoped shadow", "{\n    type Number = 0 | 1;\n    let value: Number;\n}\n"},
		// A near-miss name that is not one of the six.
		{"a similarly-cased non-wrapper", "export let value: Never;\n"},
		{"a qualified name", "export let value: Foo.Number;\n"},
		// A type parameter shadows as a declaration does, `infer` included. The first is
		// typescript-eslint 8.71.0's own row 16c270efcd89 verbatim, which a shadow walk counting only
		// interfaces, aliases, classes and enums reported; every row here replayed clean through
		// 8.71.0's rule.
		{
			"typescript-eslint's type parameter row",
			"\ntype T<Symbol> = Symbol;\ntype U<UU> = UU extends T<infer Function> ? Function : never;\n    ",
		},
		{"a type parameter of an alias", "export type Box<Symbol> = Symbol;\n"},
		{
			"an infer declaration",
			"export type Unwrap<Value> = Value extends Array<infer Number> ? Number : never;\n",
		},
		{
			"a type parameter of a function",
			"export function identity<String>(value: String): String {\n    return value;\n}\n",
		},
		{"a type parameter of a class", "export class Holder<Boolean> {\n    held?: Boolean;\n}\n"},
		{"a type parameter of an interface", "export interface Wrapper<Object> {\n    held: Object;\n}\n"},
		{"a mapped type's key", "export type Mapped = { [Number in \"a\" | \"b\"]: Number };\n"},
		// An import is a declaration of this file too, wherever it points.
		{"an imported name", "import { Number } from \"./elsewhere\";\nexport let value: Number;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.RunTyped(test, NoWrapperObjectTypes, wrapperObjectFile, testCase.sourceText),
			)
		})
	}
}
