package typescript

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const preferFunctionTypeFile = "/repository/source/FunctionTypes.ts"

func preferFunctionTypeCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// TestPreferFunctionTypeStaysSilent is upstream's five passing cases verbatim, re-measured against
// the installed 8.67.0 build with the file written exactly as this harness writes it.
//
// Each one is a distinct reason to decline: a second member, a supertype that is not Function, a
// construct signature beside a call signature, and a call signature with no annotated return type.
// Skipping any of them ships that class of false positive.
func TestPreferFunctionTypeStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []string{
		"interface Foo {\n  (): void;\n  bar: number;\n}\n",
		"type Foo = {\n  (): void;\n  bar: number;\n};\n",
		"function foo(bar: { (): string; baz: number }): string {\n  return bar();\n}\n",
		"interface Foo {\n  bar: string;\n}\ninterface Bar extends Foo {\n  (): void;\n}\n",
		"interface Foo {\n  bar: string;\n}\ninterface Bar extends Function, Foo {\n  (): void;\n}\n",
	}
	for index, sourceText := range cases {
		test.Run(preferFunctionTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, PreferFunctionType,
				preferFunctionTypeFile, sourceText))
		})
	}
}

// preferFunctionTypeFinding is one expected finding with every layer it can be wrong at.
//
// The two message ids describe different judgments, and the rendered text of each carries a second
// one: the ordinary message names whether the subject was an interface or a type literal, and the
// `this` message names the interface. The span separates a finding on the member from one on the
// `this` inside it.
type preferFunctionTypeFinding struct {
	wantSpan    string
	wantId      string
	wantMessage string

	// wantPosition is the byte offset the finding starts at, asserted only where the span text
	// cannot separate two candidates. The `this` message points at one of several `this` tokens and
	// every one of them slices to the same four characters, so a port reporting the last instead of
	// the first satisfies every span assertion. Zero means "not asserted", which is safe because no
	// finding in this rule can start at offset zero: it always points inside a declaration.
	wantPosition int

	// wantNoFix marks the findings upstream reports without a repair.
	wantNoFix bool
}

// TestPreferFunctionTypeFires is upstream's eighteen reporting cases verbatim, with every finding's
// id, rendered text, span, and repaired source taken from the installed 8.67.0 build.
//
// The repair is half this rule and the corpus asserts it, so `wantOutput` is the specification
// rather than a convenience. Three findings carry no repair and say so.
func TestPreferFunctionTypeFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText   string
		wantFindings []preferFunctionTypeFinding
		wantOutput   string
	}{
		{
			sourceText: "interface Foo {\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = () => string;\n",
		},
		{
			sourceText: "export default interface Foo {\n  /** comment */\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
					wantNoFix:   true,
				},
			},
			wantOutput: "export default interface Foo {\n  /** comment */\n  (): string;\n}\n",
		},
		{
			sourceText: "interface Foo {\n  // comment\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "// comment\ntype Foo = () => string;\n",
		},
		{
			sourceText: "export interface Foo {\n  /** comment */\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "/** comment */\nexport type Foo = () => string;\n",
		},
		{
			sourceText: "export interface Foo {\n  // comment\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "// comment\nexport type Foo = () => string;\n",
		},
		{
			sourceText: "function foo(bar: { /* comment */ (s: string): number } | undefined): number {\n  return " +
				"bar('hello');\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(s: string): number",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "function foo(bar: /* comment */ ((s: string) => number) | undefined): number {\n  return " +
				"bar('hello');\n}\n",
		},
		{
			sourceText: "type Foo = {\n  (): string;\n};\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = () => string;\n",
		},
		{
			sourceText: "function foo(bar: { (s: string): number }): number {\n  return bar('hello');\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(s: string): number",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "function foo(bar: (s: string) => number): number {\n  return bar('hello');\n}\n",
		},
		{
			sourceText: "function foo(bar: { (s: string): number } | undefined): number {\n  return bar('hello');\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(s: string): number",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "function foo(bar: ((s: string) => number) | undefined): number {\n  return bar('hello');\n}\n",
		},
		{
			sourceText: "interface Foo extends Function {\n  (): void;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): void;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = () => void;\n",
		},
		{
			sourceText: "interface Foo<T> {\n  (bar: T): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(bar: T): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo<T> = (bar: T) => string;\n",
		},
		{
			sourceText: "interface Foo<T> {\n  (this: T): void;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(this: T): void;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo<T> = (this: T) => void;\n",
		},
		{
			sourceText: "type Foo<T> = { (this: string): T };\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(this: string): T",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo<T> = (this: string) => T;\n",
		},
		{
			sourceText: "interface Foo {\n  (arg: this): void;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan: "this",
					wantId:   "unexpectedThisOnFunctionOnlyInterface",
					wantMessage: "`this` refers to the function type 'Foo', did you intend to use a generic `this` " +
						"parameter like `<Self>(this: Self, ...) => Self` instead?",
					wantNoFix: true,
				},
			},
			wantOutput: "interface Foo {\n  (arg: this): void;\n}\n",
		},
		{
			sourceText: "interface Foo {\n  (arg: number): this | undefined;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan: "this",
					wantId:   "unexpectedThisOnFunctionOnlyInterface",
					wantMessage: "`this` refers to the function type 'Foo', did you intend to use a generic `this` " +
						"parameter like `<Self>(this: Self, ...) => Self` instead?",
					wantNoFix: true,
				},
			},
			wantOutput: "interface Foo {\n  (arg: number): this | undefined;\n}\n",
		},
		{
			sourceText: "// isn't actually valid ts but want to not give message saying it refers to " +
				"Foo.\ninterface Foo {\n  (): {\n    a: {\n      nested: this;\n    };\n    between: this;\n    b: " +
				"{\n      nested: string;\n    };\n  };\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan: "(): {\n    a: {\n      nested: this;\n    };\n    between: this;\n    b: {\n      " +
						"nested: string;\n    };\n  };",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "// isn't actually valid ts but want to not give message saying it refers to Foo.\ntype Foo " +
				"= () => {\n    a: {\n      nested: this;\n    };\n    between: this;\n    b: {\n      nested: " +
				"string;\n    };\n  };\n",
		},
		{
			sourceText: "type X = {} | { (): void; }\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): void;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type X = {} | (() => void)\n",
		},
		{
			sourceText: "type X = {} & { (): void; };\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): void;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type X = {} & (() => void);\n",
		},

		{
			// Measured, not imported. A `declare` modifier does not change the judgment or the repair, and the rebuilt
			// alias correctly drops it, which is what upstream produces.
			sourceText: "declare interface Foo {\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = () => string;\n",
		},
		{
			// Measured, not imported. A comment above the interface is not a comment on the member and must not be
			// moved. It survives here because it sits outside the declaration's token range; an earlier version of this
			// rule filtered on `node.Pos()`, which reaches back over leading trivia, and duplicated it.
			sourceText: "/** docs */\ninterface Foo {\n  (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "/** docs */\ntype Foo = () => string;\n",
		},
		{
			// Measured, not imported. Export, generics, and a moved comment at once. The comment goes above the
			// `export` because it cannot sit between `export` and `type`, and the type parameter list survives with its
			// closing angle bracket, which sits one byte past what the parameter list's own End reports.
			sourceText: "export interface Foo<T> {\n  // c\n  (a: T): T;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(a: T): T;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "// c\nexport type Foo<T> = (a: T) => T;\n",
		},
		{
			// Measured, not imported. A construct signature alone is reported and rewritten to a constructor type.
			// Upstream's corpus only writes a construct signature beside a call signature, where it is a passing case,
			// so nothing imported exercises the reporting half.
			sourceText: "interface Foo {\n  new (): string;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "new (): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = new () => string;\n",
		},
		{
			// Measured, not imported. An array type wraps, like a union and an intersection. The corpus writes the
			// other two and not this one, so the third arm of the wrapping test was unexercised.
			sourceText: "type X = { (): void }[];\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): void",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type X = (() => void)[];\n",
		},
		{
			// Measured, not imported. The call signature carries its own type parameters while the interface has none,
			// which is a different path through the alias rebuild than an interface with type parameters.
			sourceText: "interface Foo {\n  <T>(a: T): T;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "<T>(a: T): T;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = <T>(a: T) => T;\n",
		},
		{
			// Measured, not imported. No separator at all after the member. The semicolon strip has nothing to remove
			// and the alias still ends correctly.
			sourceText: "type Foo = {\n  (): string\n};\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "type Foo = () => string;\n",
		},
		{
			// Measured, not imported. An exported interface nested in a namespace, which is where most exported
			// interfaces in this tree actually live.
			sourceText: "namespace N {\n  export interface Foo {\n    (): string;\n  }\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string;",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "namespace N {\n  export type Foo = () => string;\n}\n",
		},
		{
			// Measured, not imported. The shape this rule actually finds in the tree, taken from the audit's first
			// violation site. A construct signature returning a type literal, exported. Every piece of the fixer is
			// exercised at once and the output is upstream's byte for byte.
			sourceText: "export interface UseEyeDropperOptions {\n  new (): {\n    open(): Promise<{ sRGBHex: " +
				"string }>;\n  };\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "new (): {\n    open(): Promise<{ sRGBHex: string }>;\n  };",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Interface only has a call signature, you should use a function type instead.",
				},
			},
			wantOutput: "export type UseEyeDropperOptions = new () => {\n    open(): Promise<{ sRGBHex: string " +
				"}>;\n  };\n",
		},
		{
			// Measured, and the one place this port deliberately differs from upstream. A member
			// separated by a comma is legal TypeScript, and upstream's fixer strips only a
			// semicolon, so it writes `type Foo = () => string,;`. Handed to the TypeScript parser
			// that is rejected with "';' expected", and a fix is applied with nobody watching.
			//
			// The finding is upstream's and reproduced; the repair is withheld. Rewriting the comma
			// to a semicolon would be the obvious improvement and is not taken, because it would be
			// a repair upstream never writes.
			sourceText: "type Foo = {\n  (): string,\n};\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:    "(): string,",
					wantId:      "functionTypeOverCallableType",
					wantMessage: "Type literal only has a call signature, you should use a function type instead.",
					wantNoFix:   true,
				},
			},
			wantOutput: "type Foo = {\n  (): string,\n};\n",
		},

		{
			// Measured, and it exists because a mutant reporting the last `this` instead of the
			// first survived every fixture: both tokens slice to the same four characters, so the
			// span text cannot tell them apart and only the offset can. Driven on the installed
			// 8.67.0 build, which reports at line 2 column 9, the first one.
			//
			// Upstream picks the first deliberately and says so at the line: several `this` types
			// in one signature would otherwise produce a pile of identical messages.
			sourceText: "interface Foo {\n  (arg: this, other: this): void;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:     "this",
					wantPosition: 24,
					wantId:       "unexpectedThisOnFunctionOnlyInterface",
					wantMessage: "`this` refers to the function type 'Foo', did you intend to use a generic `this` " +
						"parameter like `<Self>(this: Self, ...) => Self` instead?",
					wantNoFix: true,
				},
			},
			wantOutput: "interface Foo {\n  (arg: this, other: this): void;\n}\n",
		},
		{
			// The same discrimination with the two `this` types in different positions, one in a
			// parameter and one in the return annotation.
			sourceText: "interface Foo {\n  (arg: this): this;\n}\n",
			wantFindings: []preferFunctionTypeFinding{
				{
					wantSpan:     "this",
					wantPosition: 24,
					wantId:       "unexpectedThisOnFunctionOnlyInterface",
					wantMessage: "`this` refers to the function type 'Foo', did you intend to use a generic `this` " +
						"parameter like `<Self>(this: Self, ...) => Self` instead?",
					wantNoFix: true,
				},
			},
			wantOutput: "interface Foo {\n  (arg: this): this;\n}\n",
		},
	}
	for index, testCase := range cases {
		test.Run(preferFunctionTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile,
				testCase.sourceText)

			wantIds := make([]string, len(testCase.wantFindings))
			for position, want := range testCase.wantFindings {
				wantIds[position] = want.wantId
			}
			rule_testing.ExpectFindings(test, result, wantIds...)

			onDisk := strings.TrimSpace(testCase.sourceText) + "\n"
			anyFixExpected := false
			for position, want := range testCase.wantFindings {
				diagnostic := result.Diagnostics[position]

				gotSpan := onDisk[diagnostic.Range.Pos():diagnostic.Range.End()]
				if gotSpan != want.wantSpan {
					test.Fatalf("finding %d span: expected %q, got %q", position, want.wantSpan, gotSpan)
				}
				if want.wantPosition != 0 && diagnostic.Range.Pos() != want.wantPosition {
					test.Fatalf("finding %d position: expected %d, got %d", position, want.wantPosition,
						diagnostic.Range.Pos())
				}
				if diagnostic.Message.Id != want.wantId {
					test.Fatalf("finding %d id: expected %q, got %q", position, want.wantId,
						diagnostic.Message.Id)
				}
				if diagnostic.Message.Description != want.wantMessage {
					test.Fatalf("finding %d message: expected %q, got %q", position, want.wantMessage,
						diagnostic.Message.Description)
				}

				// Whether a finding carries a repair is its own judgment, and the repaired source
				// cannot see it: a declined repair and one writing the original bytes look alike.
				wantFixes := 1
				if want.wantNoFix {
					wantFixes = 0
				} else {
					anyFixExpected = true
				}
				if len(diagnostic.Fixes) != wantFixes {
					test.Fatalf("finding %d fixes: expected %d, got %d", position, wantFixes,
						len(diagnostic.Fixes))
				}
			}

			if anyFixExpected {
				rule_testing.ExpectFixedSource(test, result, strings.TrimSpace(testCase.wantOutput)+"\n")
			} else if strings.TrimSpace(testCase.wantOutput)+"\n" != onDisk {
				test.Fatalf("a case expecting no repair must expect the source unchanged")
			}
		})
	}
}

// TestPreferFunctionTypeKeepsTheExport pins the modifier this repair rebuilds rather than copies.
//
// Swept after `consistent-indexed-object-style` shipped an interface-to-alias repair that replaced
// the declaration from its first modifier and rebuilt only `type <name> = `, unexporting six
// interfaces. This one replaces the same span and survives because it writes `export ` back
// explicitly. `declare` is dropped, as upstream's installed build drops it; a type alias emits
// nothing either way, so that is a spelling and not a meaning. Both outputs are byte-identical to
// upstream's.
func TestPreferFunctionTypeKeepsTheExport(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		want       string
	}{
		{"export declare interface Foo<T> {\n  (a: T): void;\n}\n", "export type Foo<T> = (a: T) => void;\n"},
		{"/** Doc. */\nexport interface Foo {\n  (): void;\n}\n", "/** Doc. */\nexport type Foo = () => void;\n"},
	}
	for _, testCase := range cases {
		result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile, testCase.sourceText)
		rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
		rule_testing.ExpectFixedSource(test, result, testCase.want)
	}
}

// TestPreferFunctionTypeKeepsATypeParameterListWrittenOnePerLine is trpc's mutationOptions.ts,
// reduced. A list written one parameter per line ends in a trailing comma and a newline before its
// `>`, and the alias used to be cut one byte past the last parameter, at the comma, so the fix read
// `type Options<TDef, TFlags extends object = {}, = ...` and did not parse (TS1139, #kq9vtva).
// Upstream slices from the name through the list's own closing bracket, so the comma and the newline
// survive into the alias, as they do here.
func TestPreferFunctionTypeKeepsATypeParameterListWrittenOnePerLine(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		want       string
	}{
		{
			"export interface Options<\n  TDef,\n  TFlags extends object = {},\n> {\n  <TContext = unknown>(opts?: " +
				"TDef): TContext;\n}\n",
			"export type Options<\n  TDef,\n  TFlags extends object = {},\n> = <TContext = unknown>(opts?: TDef) => " +
				"TContext;\n",
		},
		{
			"interface Options<T,> {\n  (value: T): void;\n}\n",
			"type Options<T,> = (value: T) => void;\n",
		},
	}
	for _, testCase := range cases {
		result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile, testCase.sourceText)
		rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
		rule_testing.ExpectFixedSource(test, result, testCase.want)
	}
}

// TestPreferFunctionTypeLeavesAnInterfaceMergingWithTheLibraryAlone pins cohere's one difference
// from upstream, in both directions.
//
// A call-only or construct-only interface merging with lib's, or with an installed package's, is
// silent, and the row carries the type alias upstream's repair writes with the duplicate identifier,
// TS2300, TypeScript gives it. A module's own interface of a lib name and a global interface of a
// name no lib declares still report and repair, and their aliases compile. Upstream reads syntax
// only, so it reports every row here.
func TestPreferFunctionTypeLeavesAnInterfaceMergingWithTheLibraryAlone(test *testing.T) {
	test.Parallel()

	cases := []libraryMergeCase{
		{
			reason:         "a script's global interface adds a call signature to lib's StringConstructor",
			script:         true,
			sourceText:     "interface StringConstructor {\n    (value?: unknown): string;\n}\n",
			repaired:       "type StringConstructor = (value?: unknown) => string;\n",
			repairedErrors: []string{"TS2300"},
		},
		{
			reason: "an interface inside declare global adds a construct signature to lib's MapConstructor",
			sourceText: "export {};\n\ndeclare global {\n    interface MapConstructor {\n" +
				"        new <K, V>(): Map<K, V>;\n    }\n}\n",
			repaired:       "export {};\n\ndeclare global {\n    type MapConstructor = new <K, V>() => Map<K, V>;\n}\n",
			repairedErrors: []string{"TS2300"},
		},
		{
			reason:    "an interface inside declare global adds a call signature to an installed package's NodeJS.Hook",
			installed: true,
			sourceText: "export {};\n\ndeclare global {\n    namespace NodeJS {\n        interface Hook {\n" +
				"            (name: string): void;\n        }\n    }\n}\n",
			repaired: "export {};\n\ndeclare global {\n    namespace NodeJS {\n" +
				"        type Hook = (name: string) => void;\n    }\n}\n",
			repairedErrors: []string{"TS2300"},
		},
		{
			reason:      "a module's own interface of a lib name merges with nothing",
			sourceText:  "export interface MapConstructor {\n    new <K, V>(): Map<K, V>;\n}\n",
			wantIds:     []string{"functionTypeOverCallableType"},
			repaired:    "export type MapConstructor = new <K, V>() => Map<K, V>;\n",
			ruleRepairs: true,
		},
		{
			reason:      "a script's global interface of a name no lib declares",
			script:      true,
			sourceText:  "interface Formatter {\n    (value: unknown): string;\n}\n",
			wantIds:     []string{"functionTypeOverCallableType"},
			repaired:    "type Formatter = (value: unknown) => string;\n",
			ruleRepairs: true,
		},
	}
	for index, testCase := range cases {
		test.Run(preferFunctionTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			expectLibraryMergeCase(test, rule.Bind(PreferFunctionType, rule.Given[rule.NoOptions]{}), testCase)
		})
	}
}

// A comment between the name and the brace, where no node starts or ends, is written above the alias as one inside the
// braces is, and one in the signature stays in it.
func TestPreferFunctionTypeKeepsACommentBetweenTokensThatAreNoNodes(test *testing.T) {
	test.Parallel()
	for sourceText, want := range map[string]string{
		"interface Reader<Book> /* reads one */ {\n  (book: Book): string;\n}\n": "/* reads one */\n" +
			"type Reader<Book> = (book: Book) => string;\n",
		"interface Reader<Book> // reads one\n{\n  (book: Book): string;\n}\n": "// reads one\n" +
			"type Reader<Book> = (book: Book) => string;\n",
		"interface Reader {\n  (book: string) /* its title */ : string;\n}\n": "type Reader = " +
			"(book: string) /* its title */  => string;\n",
	} {
		result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile, sourceText)
		rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
		rule_testing.ExpectFixedSource(test, result, want)
	}
}

// A comment is written once, in the order it stood, and never takes in the code behind it. A colon in one is no
// return type's.
func TestPreferFunctionTypeKeepsEachCommentAndTheDeclaration(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct{ source, want string }{
		"a line comment behind the member": {
			"interface Reader {\n  (book: string): string; // reads one\n}\n",
			"// reads one\ntype Reader = (book: string) => string;\n"},
		"a line comment behind the member of an exported one": {
			"export interface Reader {\n  (book: string): string; // reads one\n}\n",
			"// reads one\nexport type Reader = (book: string) => string;\n"},
		"a line comment behind the member of a global one": {
			"declare global {\n  interface Reader {\n    (book: string): string; // reads one\n  }\n}\nexport {};\n",
			"declare global {\n  // reads one\ntype Reader = (book: string) => string;\n}\nexport {};\n"},
		"a line comment behind the member of a type literal": {
			"type Reader = {\n  (book: string): string; // reads one\n};\n",
			"type Reader = // reads one\n(book: string) => string;\n"},
		"a line comment behind the member of a type in a union": {
			"type Reader = { (book: string): string; // reads one\n} | undefined;\n",
			"type Reader = // reads one\n((book: string) => string) | undefined;\n"},
		"a block comment behind the member": {
			"interface Reader {\n  (book: string): string; /* reads one */\n}\n",
			"/* reads one */ type Reader = (book: string) => string;\n"},
		"a block comment behind the member of an exported one": {
			"export interface Reader {\n  (book: string): string; /* reads one */\n}\n",
			"/* reads one */\nexport type Reader = (book: string) => string;\n"},
		"several comments": {
			"interface Reader {\n  // reads one\n  /* and another */\n  (book: string): string; /* aloud */\n}\n",
			"// reads one\n/* and another */\n/* aloud */ type Reader = (book: string) => string;\n"},
		"a comment in the type parameters": {
			"interface Reader<Book /* any kind */> {\n  (book: Book): string;\n}\n",
			"type Reader<Book /* any kind */> = (book: Book) => string;\n"},
		"a comment in the type parameters of an exported one": {
			"export interface Reader /* reads one */ <\n  Book, // any kind\n> {\n  (book: Book): string;\n}\n",
			"export type Reader /* reads one */ <\n  Book, // any kind\n> = (book: Book) => string;\n"},
		"a comment between the name and the braces": {
			"interface Reader /* reads one */ {\n  (book: string): string;\n}\n",
			"/* reads one */\ntype Reader = (book: string) => string;\n"},
		"a colon in a comment behind the return type's": {
			"interface Reader {\n  (): /* pages: all */ string;\n}\n",
			"type Reader = () => /* pages: all */ string;\n"},
		"a colon in a line comment behind the return type's": {
			"interface Reader {\n  (): // pages: all\n    string;\n}\n",
			"type Reader = () => // pages: all\n    string;\n"},
		"a colon in a comment in front of the return type's": {
			"interface Reader {\n  (book: string, /* book: any */) /* pages: all */: string;\n}\n",
			"type Reader = (book: string, /* book: any */) /* pages: all */ => string;\n"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile, testCase.source)
			rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
			rule_testing.ExpectFixedSource(test, result, testCase.want)
		})
	}
}

// While a declaration is half written it is reported, and no fix is built from a token that isn't there.
func TestPreferFunctionTypeLeavesABrokenDeclarationAsItIs(test *testing.T) {
	test.Parallel()
	for name, sourceText := range map[string]string{
		"no end of the type parameters": "interface Reader<Book {\n  (book: Book): string;\n}\n",
		"an arrow for the colon":        "interface Reader {\n  (book: string) => string;\n}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile, sourceText)
			rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
		})
	}
}

// A comment that silences something goes by lines, which the rewrite moves, so a declaration with one inside is only
// reported. One outside stays where it is, and the rewrite is made.
func TestPreferFunctionTypeMovesNoCommentThatSilencesSomething(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a disable behind the member": "  (book: any): string; // cohere-disable-line no-explicit-any\n",
		"a disable for the next line behind it": "  (book: any): string; // cohere-disable-next-line " +
			"no-explicit-any\n",
		"a disable above the member": "  // cohere-disable-next-line no-explicit-any\n  (book: any): " +
			"string;\n",
		"a disable in ESLint's words": "  (book: any): string; // eslint-disable-line no-explicit-any\n",
		"a disable among the parameters": "  (book: any, // cohere-disable-line no-explicit-any\n    count: " +
			"any): string;\n",
		"an expected type error behind":          "  (book: string): string; // @ts-expect-error -- none\n",
		"an ignored type error above the member": "  // @ts-ignore\n  (book: Missing): string;\n",
	} {
		for _, declaration := range []string{"interface Reader {\n" + source + "}\n", "type Reader = " +
			"{\n" + source + "};\n"} {
			test.Run(name+", "+declaration[:strings.IndexByte(declaration, ' ')], func(test *testing.T) {
				test.Parallel()
				result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile, declaration)
				rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			})
		}
	}
}

// A comment outside the declaration that silences its first or last line would silence more after the rewrite, or, with
// a comment of the member's put under it, nothing. One that silences another line, or a range, changes nothing.
func TestPreferFunctionTypeLeavesADeclarationWithASilencedEdge(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, around string
		isFixed      bool
	}{
		{"a disable right above", "// cohere-disable-next-line no-explicit-any\n%s\n", false},
		{"a disable in ESLint's words right above", "/* eslint-disable-next-line no-explicit-any */\n%s\n", false},
		{"a disable in front, on the line", "/* cohere-disable-line no-explicit-any */ %s\n", false},
		{"a disable behind, on the last line", "%s // cohere-disable-line no-explicit-any\n", false},
		{"an ignored type error above", "// @ts-ignore\n%s\n", false},
		{"an expected type error above words", "// @ts-expect-error\n\n// words\n%s\n", false},
		{"words above", "// words\n%s\n", true},
		{"a disable for the line before", "// cohere-disable-next-line no-var\nvar a = 1;\n%s\n", true},
		{"a range over it", "/* cohere-disable max-lines */\n%s\n", true},
		{"an ignored type error below", "%s\n// @ts-ignore\nconst a: string = 1;\n", true},
		{"a disable below", "%s\n// cohere-disable-next-line no-var\nvar a = 1;\n", true},
	} {
		for _, declaration := range []struct{ kind, source, fixed string }{
			{"interface", "interface Reader {\n  (book: string): string; // one\n}",
				"// one\ntype Reader = (book: string) => string;"},
			{"type", "type Reader = {\n  (book: string): string\n}", "type Reader = (book: string) => string"},
		} {
			test.Run(row.name+", "+declaration.kind, func(test *testing.T) {
				test.Parallel()
				result := rule_testing.Run(test, PreferFunctionType, preferFunctionTypeFile,
					strings.Replace(row.around, "%s", declaration.source, 1))
				rule_testing.ExpectFindings(test, result, "functionTypeOverCallableType")
				if !row.isFixed {
					rule_testing.ExpectNoRewrite(test, result.Diagnostics)
					return
				}
				rule_testing.ExpectFixedSource(test, result, strings.Replace(row.around, "%s", declaration.fixed, 1))
			})
		}
	}
}
