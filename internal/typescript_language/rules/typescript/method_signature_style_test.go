package typescript

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const methodSignatureStyleFile = "/repository/source/Thing.ts"

// methodSignatureStyleCaseName numbers a row so a failure names which one, since many rows differ
// only in the option above them or in one modifier.
func methodSignatureStyleCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// decodeMethodSignatureStyleOptions runs a configuration through the real decoder rather than
// building the options struct directly.
//
// The decoder holds the only default in this rule and reads a bare JSON string rather than an
// object, which is the one line with no upstream counterpart. An empty configuration is the bare
// `"error"` case, which the config layer turns into no options, and it reaches the rule the same
// way here.
func decodeMethodSignatureStyleOptions(test *testing.T, configuration string) rule.Given[MethodSignatureStyleOptions] {
	test.Helper()

	if configuration == "" {
		// A rule configured as a bare `"error"` is handed no options, not an empty struct. Handing
		// it none here is what puts the rule's own fallback under test rather than the decoder's.
		return rule.Given[MethodSignatureStyleOptions]{}
	}
	options, decodeMethodSignatureStyleOptionsError := DecodeMethodSignatureStyleOptions([]byte(configuration))
	if decodeMethodSignatureStyleOptionsError != nil {
		test.Fatalf("could not decode %s: %v", configuration, decodeMethodSignatureStyleOptionsError)
	}
	return rule.Configured(options)
}

// TestMethodSignatureStyleStaysSilentOnUpstreamPassCases is the imported clean corpus.
//
// All twenty-four of upstream's passing inputs with the option each carries, extracted from the
// clone's test file by parsing it with the TypeScript compiler rather than by reading it, so no
// escape sequence passed through a shell or a keyboard on the way here. Every one was additionally
// run through the installed 8.67.0 build, which reported nothing on all twenty-four.
func TestMethodSignatureStyleStaysSilentOnUpstreamPassCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
	}{
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f: (a: string) => number;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  ['f']: (a: boolean) => void;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f: <T>(a: T) => T;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  ['f']: <T extends {}>(a: T, b: T) => T;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  'f!': </* a */ T>(/* b */ x: any /* c */) => void;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  get f(): number;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  set f(value: number): void;\n}\n    ",
		},
		{
			configuration: "",
			sourceText:    "type Test = { readonly f: (a: string) => number };",
		},
		{
			configuration: "",
			sourceText:    "type Test = { ['f']?: (a: boolean) => void };",
		},
		{
			configuration: "",
			sourceText:    "type Test = { readonly f?: <T>(a?: T) => T };",
		},
		{
			configuration: "",
			sourceText:    "type Test = { readonly ['f']?: <T>(a: T, b: T) => T };",
		},
		{
			configuration: "",
			sourceText:    "type Test = { get f(): number };",
		},
		{
			configuration: "",
			sourceText:    "type Test = { set f(value: number): void };",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  f(a: string): number;\n}\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  ['f'](a: boolean): void;\n}\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  f<T>(a: T): T;\n}\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  ['f']<T extends {}>(a: T, b: T): T;\n}\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  'f!'</* a */ T>(/* b */ x: any /* c */): void;\n}\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { f(a: string): number };\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { ['f']?(a: boolean): void };\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { f?<T>(a?: T): T };\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { ['f']?<T>(a: T, b: T): T };\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { get f(): number };\n      ",
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { set f(value: number): void };\n      ",
		},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunGiven(test, MethodSignatureStyle,
				methodSignatureStyleFile, testCase.sourceText,
				decodeMethodSignatureStyleOptions(test, testCase.configuration)))
		})
	}
}

// TestMethodSignatureStyleFiresOnUpstreamFailCases is the imported reporting corpus.
//
// Thirty-eight inputs carrying fifty-nine findings between them, of which ten produce no unattended
// repair: four are `readonly` properties offered as suggestions instead, five have a `this` return
// type that a function type cannot express, and one sits inside a module declaration.
//
// Four things are asserted per row. The ids say which direction ran. The spans say where the finding
// points, which is the whole member. The applied source says what the fix pass will write
// unattended. And the suggestion, where there is one, says what a human accepting it would get,
// which is the only way to see a repair the fix pass never applies.
func TestMethodSignatureStyleFiresOnUpstreamFailCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantIds       []string
		wantSpans     []string
		wantFixed     string
		wantSuggested []string
	}{
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f(a: string): number;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f(a: string): number;"},
			wantFixed:     "\ninterface Test {\n  f: (a: string) => number;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  ['f'](a: boolean): void;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"['f'](a: boolean): void;"},
			wantFixed:     "\ninterface Test {\n  ['f']: (a: boolean) => void;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f<T>(a: T): T;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f<T>(a: T): T;"},
			wantFixed:     "\ninterface Test {\n  f: <T>(a: T) => T;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  ['f']<T extends {}>(a: T, b: T): T;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"['f']<T extends {}>(a: T, b: T): T;"},
			wantFixed:     "\ninterface Test {\n  ['f']: <T extends {}>(a: T, b: T) => T;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  'f!'</* a */ T>(/* b */ x: any /* c */): void;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"'f!'</* a */ T>(/* b */ x: any /* c */): void;"},
			wantFixed:     "\ninterface Test {\n  'f!': </* a */ T>(/* b */ x: any /* c */) => void;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ntype Test = { f(a: string): number };\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f(a: string): number"},
			wantFixed:     "\ntype Test = { f: (a: string) => number };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ntype Test = { ['f']?(a: boolean): void };\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"['f']?(a: boolean): void"},
			wantFixed:     "\ntype Test = { ['f']?: (a: boolean) => void };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ntype Test = { f?<T>(a?: T): T };\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f?<T>(a?: T): T"},
			wantFixed:     "\ntype Test = { f?: <T>(a?: T) => T };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ntype Test = { ['f']?<T>(a: T, b: T): T };\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"['f']?<T>(a: T, b: T): T"},
			wantFixed:     "\ntype Test = { ['f']?: <T>(a: T, b: T) => T };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  f: (a: string) => number;\n}\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"f: (a: string) => number;"},
			wantFixed:     "\ninterface Test {\n  f(a: string): number;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  ['f']: (a: boolean) => void;\n}\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"['f']: (a: boolean) => void;"},
			wantFixed:     "\ninterface Test {\n  ['f'](a: boolean): void;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  f: <T>(a: T) => T;\n}\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"f: <T>(a: T) => T;"},
			wantFixed:     "\ninterface Test {\n  f<T>(a: T): T;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  ['f']: <T extends {}>(a: T, b: T) => T;\n}\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"['f']: <T extends {}>(a: T, b: T) => T;"},
			wantFixed:     "\ninterface Test {\n  ['f']<T extends {}>(a: T, b: T): T;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  'f!': </* a */ T>(/* b */ x: any /* c */) => void;\n}\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"'f!': </* a */ T>(/* b */ x: any /* c */) => void;"},
			wantFixed:     "\ninterface Test {\n  'f!'</* a */ T>(/* b */ x: any /* c */): void;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { f: (a: string) => number };\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"f: (a: string) => number"},
			wantFixed:     "\ntype Test = { f(a: string): number };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { ['f']?: (a: boolean) => void };\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"['f']?: (a: boolean) => void"},
			wantFixed:     "\ntype Test = { ['f']?(a: boolean): void };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { f?: <T>(a?: T) => T };\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"f?: <T>(a?: T) => T"},
			wantFixed:     "\ntype Test = { f?<T>(a?: T): T };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ntype Test = { ['f']?: <T>(a: T, b: T) => T };\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"['f']?: <T>(a: T, b: T) => T"},
			wantFixed:     "\ntype Test = { ['f']?<T>(a: T, b: T): T };\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "type Test = { readonly f: (a: string) => number };",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"readonly f: (a: string) => number"},
			wantFixed:     "",
			wantSuggested: []string{"type Test = { f(a: string): number };"},
		},
		{
			configuration: "\"method\"",
			sourceText:    "type Test = { readonly f?: <T>(a?: T) => T };",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"readonly f?: <T>(a?: T) => T"},
			wantFixed:     "",
			wantSuggested: []string{"type Test = { f?<T>(a?: T): T };"},
		},
		{
			configuration: "\"method\"",
			sourceText:    "type Test = { readonly ['f']?: <T>(a: T, b: T) => T };",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"readonly ['f']?: <T>(a: T, b: T) => T"},
			wantFixed:     "",
			wantSuggested: []string{"type Test = { ['f']?<T>(a: T, b: T): T };"},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Test {\n  readonly f: (a: string) => number;\n}\n      ",
			wantIds:       []string{"errorProperty"},
			wantSpans:     []string{"readonly f: (a: string) => number;"},
			wantFixed:     "",
			wantSuggested: []string{"\ninterface Test {\n  f(a: string): number;\n}\n      "},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Foo {\n  semi(arg: string): void;\n  comma(arg: string): void,\n  none(arg: string): void\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod"},
			wantSpans:     []string{"semi(arg: string): void;", "comma(arg: string): void,", "none(arg: string): void"},
			wantFixed:     "\ninterface Foo {\n  semi: (arg: string) => void;\n  comma: (arg: string) => void,\n  none: (arg: string) => void\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "\"method\"",
			sourceText:    "\ninterface Foo {\n  semi: (arg: string) => void;\n  comma: (arg: string) => void,\n  none: (arg: string) => void\n}\n      ",
			wantIds:       []string{"errorProperty", "errorProperty", "errorProperty"},
			wantSpans: []string{
				"semi: (arg: string) => void;",
				"comma: (arg: string) => void,",
				"none: (arg: string) => void",
			},
			wantFixed:     "\ninterface Foo {\n  semi(arg: string): void;\n  comma(arg: string): void,\n  none(arg: string): void\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Foo {\n  x(\n    args: Pick<\n      Bar,\n      'one' | 'two' | 'three'\n    >,\n  ): Baz;\n  y(\n    foo: string,\n    bar: number,\n  ): void;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod"},
			wantSpans: []string{
				"x(\n    args: Pick<\n      Bar,\n      'one' | 'two' | 'three'\n    >,\n  ): Baz;",
				"y(\n    foo: string,\n    bar: number,\n  ): void;",
			},
			wantFixed:     "\ninterface Foo {\n  x: (\n    args: Pick<\n      Bar,\n      'one' | 'two' | 'three'\n    >,\n  ) => Baz;\n  y: (\n    foo: string,\n    bar: number,\n  ) => void;\n}\n      ",
			wantSuggested: []string{"", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Foo {\n  foo(): one;\n  foo(): two;\n  foo(): three;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod"},
			wantSpans:     []string{"foo(): one;", "foo(): two;", "foo(): three;"},
			wantFixed:     "\ninterface Foo {\n  foo: (() => one) & (() => two) & (() => three);\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Foo {\n  foo(bar: string): one;\n  foo(bar: number, baz: string): two;\n  foo(): three;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod"},
			wantSpans:     []string{"foo(bar: string): one;", "foo(bar: number, baz: string): two;", "foo(): three;"},
			wantFixed:     "\ninterface Foo {\n  foo: ((bar: string) => one) & ((bar: number, baz: string) => two) & (() => three);\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Foo {\n  [foo](bar: string): one;\n  [foo](bar: number, baz: string): two;\n  [foo](): three;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod"},
			wantSpans: []string{
				"[foo](bar: string): one;",
				"[foo](bar: number, baz: string): two;",
				"[foo](): three;",
			},
			wantFixed:     "\ninterface Foo {\n  [foo]: ((bar: string) => one) & ((bar: number, baz: string) => two) & (() => three);\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Foo {\n  [foo](bar: string): one;\n  [foo](bar: number, baz: string): two;\n  [foo](): three;\n  bar(arg: string): void;\n  bar(baz: number): Foo;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod", "errorMethod", "errorMethod"},
			wantSpans: []string{
				"[foo](bar: string): one;",
				"[foo](bar: number, baz: string): two;",
				"[foo](): three;",
				"bar(arg: string): void;",
				"bar(baz: number): Foo;",
			},
			wantFixed:     "\ninterface Foo {\n  [foo]: ((bar: string) => one) & ((bar: number, baz: string) => two) & (() => three);\n  bar: ((arg: string) => void) & ((baz: number) => Foo);\n}\n      ",
			wantSuggested: []string{"", "", "", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\n        declare global {\n          namespace jest {\n            interface Matchers<R, T> {\n              // Add overloads specific to the DOM\n              toHaveProp<K extends keyof DomPropsOf<T>>(name: K, value?: DomPropsOf<T>[K]): R;\n              toHaveProps(props: Partial<DomPropsOf<T>>): R;\n            }\n          }\n        }\n      ",
			wantIds:       []string{"errorMethod", "errorMethod"},
			wantSpans: []string{
				"toHaveProp<K extends keyof DomPropsOf<T>>(name: K, value?: DomPropsOf<T>[K]): R;",
				"toHaveProps(props: Partial<DomPropsOf<T>>): R;",
			},
			wantFixed:     "",
			wantSuggested: []string{"", ""},
		},
		{
			configuration: "",
			sourceText:    "\ntype Foo = {\n  foo(): one;\n  foo(): two;\n  foo(): three;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod"},
			wantSpans:     []string{"foo(): one;", "foo(): two;", "foo(): three;"},
			wantFixed:     "\ntype Foo = {\n  foo: (() => one) & (() => two) & (() => three);\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\ndeclare const Foo: {\n  foo(): one;\n  foo(): two;\n  foo(): three;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod", "errorMethod"},
			wantSpans:     []string{"foo(): one;", "foo(): two;", "foo(): three;"},
			wantFixed:     "\ndeclare const Foo: {\n  foo: (() => one) & (() => two) & (() => three);\n}\n      ",
			wantSuggested: []string{"", "", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface MyInterface {\n  methodReturningImplicitAny();\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"methodReturningImplicitAny();"},
			wantFixed:     "\ninterface MyInterface {\n  methodReturningImplicitAny: () => any;\n}\n      ",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f(value: number): this;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f(value: number): this;"},
			wantFixed:     "",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  foo(): this;\n  foo(): Promise<this>;\n}\n      ",
			wantIds:       []string{"errorMethod", "errorMethod"},
			wantSpans:     []string{"foo(): this;", "foo(): Promise<this>;"},
			wantFixed:     "",
			wantSuggested: []string{"", ""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f(value: number): this | undefined;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f(value: number): this | undefined;"},
			wantFixed:     "",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f(value: number): Promise<this>;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f(value: number): Promise<this>;"},
			wantFixed:     "",
			wantSuggested: []string{""},
		},
		{
			configuration: "",
			sourceText:    "\ninterface Test {\n  f(value: number): Promise<this | undefined>;\n}\n      ",
			wantIds:       []string{"errorMethod"},
			wantSpans:     []string{"f(value: number): Promise<this | undefined>;"},
			wantFixed:     "",
			wantSuggested: []string{""},
		},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, MethodSignatureStyle,
				methodSignatureStyleFile, testCase.sourceText,
				decodeMethodSignatureStyleOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)

			for index, wantSpan := range testCase.wantSpans {
				reported :=
					testCase.sourceText[result.Diagnostics[index].Range.Pos():result.Diagnostics[index].Range.End()]
				if reported != wantSpan {
					test.Errorf("finding %d covers %q, want %q", index, reported, wantSpan)
				}
			}

			for index, wantSuggested := range testCase.wantSuggested {
				diagnostic := result.Diagnostics[index]
				if wantSuggested == "" {
					if len(diagnostic.Suggestions) != 0 {
						test.Errorf("finding %d offers %d suggestions, want none",
							index, len(diagnostic.Suggestions))
					}
					continue
				}
				if len(diagnostic.Suggestions) != 1 || len(diagnostic.Suggestions[0].Fixes) != 1 {
					test.Fatalf("finding %d does not carry exactly one single-fix suggestion", index)
				}
				fix := diagnostic.Suggestions[0].Fixes[0]
				rewritten := testCase.sourceText[:fix.Range.Pos()] + fix.Text +
					testCase.sourceText[fix.Range.End():]
				if rewritten != wantSuggested {
					test.Errorf("finding %d's suggestion produces:\n  %q\nwant:\n  %q",
						index, rewritten, wantSuggested)
				}
			}

			if testCase.wantFixed == "" {
				for index, diagnostic := range result.Diagnostics {
					if len(diagnostic.Fixes) != 0 {
						test.Errorf("finding %d carries %d fixes, want none because upstream withholds the repair",
							index, len(diagnostic.Fixes))
					}
				}
				return
			}
			rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
		})
	}
}

// TestMethodSignatureStylePreservesEverythingInsideTheSignature is the type-safety fixture.
//
// This rule rebuilds a signature, which is the shape that lost type information twice in this
// project: one rewrite stranded a type annotation and widened eight declarations, and another
// dropped a return annotation it could not see from the parameter list.
//
// It is safe because it copies rather than re-renders. The parameter list is spliced as raw source
// from its opening parenthesis to its closing one, and the type parameter list is copied whole, so
// nothing inside either has to be enumerated to survive. These rows are what proves it: a generic
// constraint, an optional parameter, a rest parameter, a default, and a comment written between the
// parentheses all reach the rewritten source unchanged.
//
// Every expectation is what the installed 8.67.0 build produced, and each rewrite was additionally
// checked through the TypeScript compiler to confirm the member's type is identical before and
// after.
func TestMethodSignatureStylePreservesEverythingInsideTheSignature(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantFixed     string
		reason        string
	}{
		{
			configuration: "",
			sourceText:    "interface I { m<T extends object>(a: T): T; }",
			wantFixed:     "interface I { m: <T extends object>(a: T) => T; }",
			reason:        "a generic parameter with its constraint",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(a?: string): void; }",
			wantFixed:     "interface I { m: (a?: string) => void; }",
			reason:        "an optional parameter",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(...a: string[]): void; }",
			wantFixed:     "interface I { m: (...a: string[]) => void; }",
			reason:        "a rest parameter",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(a: string, b?: number): void; }",
			wantFixed:     "interface I { m: (a: string, b?: number) => void; }",
			reason:        "a mix of required and optional",
		},
		{
			configuration: "",
			sourceText:    "interface I { m?(a: string): void; }",
			wantFixed:     "interface I { m?: (a: string) => void; }",
			reason:        "an optional MEMBER, which moves onto the key",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(/* c */ a: string): void; }",
			wantFixed:     "interface I { m: (/* c */ a: string) => void; }",
			reason:        "a comment written inside the parameter list",
		},
		{
			configuration: "",
			sourceText:    "interface I { [k](a: string): void; }",
			wantFixed:     "interface I { [k]: (a: string) => void; }",
			reason:        "a computed key",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(a: string); }",
			wantFixed:     "interface I { m: (a: string) => any; }",
			reason:        "an absent return type becomes an explicit any",
		},
		{
			configuration: "",
			sourceText:    "type T = { m(a: string): void, n: number };",
			wantFixed:     "type T = { m: (a: string) => void, n: number };",
			reason:        "a comma delimiter, which a semicolon would break",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(a: { b: string }): void; }",
			wantFixed:     "interface I { m: (a: { b: string }) => void; }",
			reason:        "an inline object type in a parameter",
		},
		{
			configuration: "",
			sourceText:    "interface I { m<T, U>(a: T, b: U): [T, U]; }",
			wantFixed:     "interface I { m: <T, U>(a: T, b: U) => [T, U]; }",
			reason:        "two type parameters and a tuple return",
		},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, MethodSignatureStyle,
				methodSignatureStyleFile, testCase.sourceText,
				decodeMethodSignatureStyleOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, "errorMethod")
			rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
		})
	}
}

// TestMethodSignatureStyleDiscriminatesOnCasesUpstreamDoesNotWrite covers the rest.
//
// Each row was run through the installed 8.67.0 build and carries the verdict that build produced,
// so a row asserting silence asserts upstream's silence rather than this port's.
func TestMethodSignatureStyleDiscriminatesOnCasesUpstreamDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantIds       []string
		// withheld is whether the finding stands with neither a fix nor a suggestion.
		withheld bool
		reason   string
	}{
		{
			configuration: "",
			sourceText:    "interface I { m(): this; }",
			wantIds:       []string{"errorMethod"},
			withheld:      true,
			reason:        "a this return has no property spelling",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(): Promise<this>; }",
			wantIds:       []string{"errorMethod"},
			withheld:      true,
			reason:        "and neither does one nested inside a generic",
		},
		{
			configuration: "",
			sourceText:    "interface I { m(): void; }",
			wantIds:       []string{"errorMethod"},
			reason:        "a method with no parameters still reports",
		},
		{
			configuration: "\"method\"",
			sourceText:    "interface I { m: (a: string) => void; }",
			wantIds:       []string{"errorProperty"},
			reason:        "the method direction reports a function property",
		},
		{
			configuration: "\"method\"",
			sourceText:    "interface I { m: string; }",
			wantIds:       nil,
			reason:        "a non-function property is not this rule's business",
		},
		{
			configuration: "\"method\"",
			sourceText:    "interface I { readonly m: (a: string) => void; }",
			wantIds:       []string{"errorProperty"},
			reason:        "a readonly property reports with a suggestion, not a fix",
		},
		{
			configuration: "\"method\"",
			sourceText:    "interface I { m?: (a: string) => void; }",
			wantIds:       []string{"errorProperty"},
			reason:        "an optional function property reports",
		},
		{
			configuration: "",
			sourceText:    "declare module \"m\" { interface I { m(): void; } }",
			wantIds:       []string{"errorMethod"},
			withheld:      true,
			reason:        "a member inside a module reports with no repair",
		},
		{
			configuration: "",
			sourceText:    "interface I { get m(): string; }",
			wantIds:       nil,
			reason:        "a getter signature is a different node kind",
		},
		{
			configuration: "",
			sourceText:    "interface I { new (a: string): I; }",
			wantIds:       nil,
			reason:        "a construct signature is not a method signature",
		},
		{
			configuration: "",
			sourceText:    "interface I { (a: string): void; }",
			wantIds:       nil,
			reason:        "nor is a call signature",
		},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, MethodSignatureStyle,
				methodSignatureStyleFile, testCase.sourceText,
				decodeMethodSignatureStyleOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if testCase.withheld {
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			}
		})
	}
}

// TestMethodSignatureStyleDecoderResolvesTheStyle puts the one line with no upstream counterpart
// under test.
func TestMethodSignatureStyleDecoderResolvesTheStyle(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		wantStyle     MethodSignatureStyleSetting
	}{
		{"\"property\"", MethodSignatureStyleProperty},
		{"\"method\"", MethodSignatureStyleMethod},
		// An unrecognized spelling keeps the default rather than producing an empty style that
		// would match neither arm and silence the rule.
		{"\"nonsense\"", MethodSignatureStyleProperty},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			decoded, decodeMethodSignatureStyleOptionsError := DecodeMethodSignatureStyleOptions(
				[]byte(testCase.configuration),
			)
			if decodeMethodSignatureStyleOptionsError != nil {
				test.Fatalf("decoding %s: %v", testCase.configuration, decodeMethodSignatureStyleOptionsError)
			}
			if decoded.Style != testCase.wantStyle {
				test.Errorf("style resolved to %q, want %q", decoded.Style, testCase.wantStyle)
			}
		})
	}
}

// TestMethodSignatureStyleNilOptionsFallsBackToUpstreamDefault bypasses the decoder entirely.
func TestMethodSignatureStyleNilOptionsFallsBackToUpstreamDefault(test *testing.T) {
	test.Parallel()

	// `property` is the default, so a shorthand method reports and a function property does not.
	rule_testing.ExpectFindings(test, rule_testing.Run(test, MethodSignatureStyle,
		methodSignatureStyleFile, "interface I { m(a: string): void; }"), "errorMethod")
	rule_testing.ExpectClean(test, rule_testing.Run(test, MethodSignatureStyle,
		methodSignatureStyleFile, "interface I { m: (a: string) => void; }"))
}

// TestMethodSignatureStyleSurvivesMalformedSignatures is a crash fixture.
//
// The repair scans the raw source backwards for a parameter list's opening parenthesis and forwards
// for its closing one, and error recovery produces signatures with neither. The walk recovers per
// file rather than per rule, so one panic would cost every rule that file rather than one finding.
//
// There is no finding to assert; the assertion is that the run completes.
func TestMethodSignatureStyleSurvivesMalformedSignatures(test *testing.T) {
	test.Parallel()

	for name, sourceText := range map[string]string{
		"noParens":    "interface I { m: void; }",
		"unclosed":    "interface I { m(a: string): void;",
		"noName":      "interface I { (a: string): void; }",
		"emptyIface":  "interface I {}",
		"strayAngle":  "interface I { m<(a: string): void; }",
		"noBody":      "interface I",
		"emptyLit":    "type T = {};",
		"bareArrow":   "type T = { m: => void };",
		"halfGeneric": "interface I { m<T(a: T): T; }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.RunGiven(test, MethodSignatureStyle, methodSignatureStyleFile,
				sourceText, decodeMethodSignatureStyleOptions(test, "\"property\""))
			rule_testing.RunGiven(test, MethodSignatureStyle, methodSignatureStyleFile,
				sourceText, decodeMethodSignatureStyleOptions(test, "\"method\""))
		})
	}
}

// TestMethodSignatureStyleLeavesAnInterfaceMergingWithTheLibraryAlone pins cohere's one difference
// from upstream, in both directions.
//
// A merging interface's members are silent, lib's or an installed package's, and the row carries the
// rewrite upstream's repair writes (or, inside `declare global`, where upstream reports without one,
// the property a reader following the finding would write) with the error TypeScript gives it. This
// checker files a function
// property beside lib's method as TS2300, a duplicate identifier; stock tsc, merging lib's declaration
// in the other order, files the same rewrite as TS2717. Either way the program stops compiling. A
// module's own interface of a lib name and a global interface of a name no lib declares still report
// and repair, and their repairs compile. Upstream reads syntax only, so it reports every row here.
//
// A type literal inside a member merging by name with lib's, the pattern parameter of a String.replace
// overload, is silent too, in both directions. Its rewrite compiles, but it changes which calls the
// overload accepts, so the property direction's rows carry a call that compiles against the method and
// fails against the property (TS2769). A type literal inside a module's own interface, or inside a
// member under a name lib does not declare, still reports. Those literals are parameters' types, whose
// callers may be in any file, so their repair is withheld (TestMethodSignatureStyleAsksWhatAParameterIsPassed).
func TestMethodSignatureStyleLeavesAnInterfaceMergingWithTheLibraryAlone(test *testing.T) {
	test.Parallel()

	// The parameters of the pattern's `[Symbol.replace]`, and of the overload's replacer, in a
	// String.replace overload whose replacer may return anything, where lib's must return a string.
	const replacerType = "(substring: string, ...args: any[]) => unknown"
	const replaceParameters = "string: string, replacer: " + replacerType

	// A pattern whose `[Symbol.replace]` takes only `'x'`, which a method's bivariant check accepts in
	// place of the overload's `string` and a function property's strict check refuses.
	const narrowPattern = "declare const pattern: { [Symbol.replace]: (string: 'x', replacer: " + replacerType +
		") => string };\n"

	cases := []struct {
		configuration string
		libraryMergeCase
	}{
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason:         "a script's global interface adds an overload to lib's ArrayConstructor",
				script:         true,
				sourceText:     "interface ArrayConstructor {\n    isArray(arg: unknown): arg is readonly unknown[];\n}\n",
				repaired:       "interface ArrayConstructor {\n    isArray: (arg: unknown) => arg is readonly unknown[];\n}\n",
				repairedErrors: []string{"TS2300"},
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason: "an interface inside declare global adds an overload to lib's JSON",
				sourceText: "export {};\n\ndeclare global {\n    interface JSON {\n" +
					"        stringify(value: unknown): string;\n    }\n}\n",
				repaired: "export {};\n\ndeclare global {\n    interface JSON {\n" +
					"        stringify: (value: unknown) => string;\n    }\n}\n",
				repairedErrors: []string{"TS2300"},
			},
		},
		{
			configuration: "\"method\"",
			libraryMergeCase: libraryMergeCase{
				reason:         "the method direction would put a method beside lib's function property",
				script:         true,
				sourceText:     "interface TypedPropertyDescriptor<T> {\n    get?: () => T;\n}\n",
				repaired:       "interface TypedPropertyDescriptor<T> {\n    get?(): T;\n}\n",
				repairedErrors: []string{"TS2300"},
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason:    "an interface inside declare global adds an overload to an installed package's NodeJS.Process",
				installed: true,
				sourceText: "export {};\n\ndeclare global {\n    namespace NodeJS {\n        interface Process {\n" +
					"            cwd(directory: string): string;\n        }\n    }\n}\n",
				repaired: "export {};\n\ndeclare global {\n    namespace NodeJS {\n        interface Process {\n" +
					"            cwd: (directory: string) => string;\n        }\n    }\n}\n",
				repairedErrors: []string{"TS2300"},
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason:      "a module's own interface of a lib name merges with nothing",
				sourceText:  "export interface ArrayConstructor {\n    isArray(arg: unknown): arg is readonly unknown[];\n}\n",
				wantIds:     []string{"errorMethod"},
				repaired:    "export interface ArrayConstructor {\n    isArray: (arg: unknown) => arg is readonly unknown[];\n}\n",
				ruleRepairs: true,
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason:      "a script's global interface of a name no lib declares",
				script:      true,
				sourceText:  "interface Widget {\n    draw(scale: number): void;\n}\n",
				wantIds:     []string{"errorMethod"},
				repaired:    "interface Widget {\n    draw: (scale: number) => void;\n}\n",
				ruleRepairs: true,
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason: "declare global of a name no lib declares reports, without upstream's module repair",
				sourceText: "export {};\n\ndeclare global {\n    interface Widget {\n" +
					"        draw(scale: number): void;\n    }\n}\n",
				wantIds: []string{"errorMethod"},
				repaired: "export {};\n\ndeclare global {\n    interface Widget {\n" +
					"        draw: (scale: number) => void;\n    }\n}\n",
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason: "a method signature in a type literal inside a script's overload of lib's String.replace",
				script: true,
				sourceText: "interface String {\n    replace(\n        searchValue: { [Symbol.replace](" +
					replaceParameters + "): string },\n        replacer: " + replacerType + ",\n    ): string;\n}\n\n" +
					narrowPattern +
					"const replaced: string = 'x'.replace(pattern, () => 1);\n",
				repaired: "interface String {\n    replace(\n        searchValue: { [Symbol.replace]: (" +
					replaceParameters + ") => string },\n" +
					"        replacer: " + replacerType + ",\n    ): string;\n}\n\n" +
					narrowPattern +
					"const replaced: string = 'x'.replace(pattern, () => 1);\n",
				repairedErrors: []string{"TS2769"},
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				reason: "a method signature in a type literal inside a declare global overload of lib's String.replace",
				sourceText: "export {};\n\ndeclare global {\n    interface String {\n        replace(\n" +
					"            searchValue: { [Symbol.replace](" + replaceParameters + "): string },\n" +
					"            replacer: " + replacerType + ",\n        ): string;\n    }\n}\n\n" +
					narrowPattern +
					"export const replaced: string = 'x'.replace(pattern, () => 1);\n",
				repaired: "export {};\n\ndeclare global {\n    interface String {\n        replace(\n" +
					"            searchValue: { [Symbol.replace]: (" + replaceParameters + ") => string },\n" +
					"            replacer: " + replacerType + ",\n        ): string;\n    }\n}\n\n" +
					narrowPattern +
					"export const replaced: string = 'x'.replace(pattern, () => 1);\n",
				repairedErrors: []string{"TS2769"},
			},
		},
		{
			configuration: "\"method\"",
			libraryMergeCase: libraryMergeCase{
				// The rewrite compiles and only widens what the overload accepts, which this harness's
				// checker cannot show as an error, since it does not read `@ts-expect-error`.
				reason: "the method direction would let a script's String.replace overload accept a narrower pattern",
				script: true,
				sourceText: "interface String {\n    replace(\n        searchValue: { [Symbol.replace]: (" +
					replaceParameters + ") => string },\n        replacer: " + replacerType + ",\n    ): string;\n}\n",
				repaired: "interface String {\n    replace(\n        searchValue: { [Symbol.replace](" +
					replaceParameters + "): string },\n        replacer: " + replacerType + ",\n    ): string;\n}\n",
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				// The outer method returns `this`, so its own finding carries no repair (upstream's
				// skipFix). The type literal's is withheld too: it is a parameter's type, and a method of
				// an exported interface can be called from any file. The `[Symbol.replace]` shape outside
				// a merge is TestMethodSignatureStyleAsksWhatAParameterIsPassed's, since lib's RegExp holds
				// it to its method form.
				reason: "a type literal inside a module's own interface method merges with nothing",
				sourceText: "export interface Text {\n    replace(\n" +
					"        searchValue: { m(x: string): string },\n" +
					"        replacer: " + replacerType + ",\n    ): this;\n}\n",
				wantIds: []string{"errorMethod", "errorMethod"},
				repaired: "export interface Text {\n    replace(\n" +
					"        searchValue: { m: (x: string) => string },\n" +
					"        replacer: " + replacerType + ",\n    ): this;\n}\n",
			},
		},
		{
			configuration: "",
			libraryMergeCase: libraryMergeCase{
				// Reported without a repair: the literal is a parameter's type, and a method of a global
				// interface can be called from any file.
				reason:     "a type literal inside a member the program adds to String under a name lib does not declare",
				script:     true,
				sourceText: "interface String {\n    replaceLater(searchValue: { m(x: string): string }): string;\n}\n",
				wantIds:    []string{"errorMethod"},
				repaired:   "interface String {\n    replaceLater(searchValue: { m: (x: string) => string }): string;\n}\n",
			},
		},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			expectLibraryMergeCase(test, rule.Bind(MethodSignatureStyle,
				decodeMethodSignatureStyleOptions(test, testCase.configuration)), testCase.libraryMergeCase)
		})
	}
}

// libraryMergeFile is where a library-merge row's source is written.
const libraryMergeFile = "/repository/source/Globals.ts"

// libraryMergeInstalledFile is where an installed row's source is written, under the fixture's root.
const libraryMergeInstalledFile = "source/Globals.ts"

// libraryMergeInstalledFiles is the program an installed row runs in: its source, and an installed
// package standing in for @types/node, whose global `NodeJS` namespace a program's `declare global`
// merges into. The tsconfig names the package in `types`, as a project using Node's types does, so the
// compiler finds it searching node_modules, and its `include` reaches only the source.
func libraryMergeInstalledFiles(sourceText string) map[string]string {
	return map[string]string{
		libraryMergeInstalledFile: sourceText,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"moduleDetection": "force", "types": ["node"] }, "include": ["source/**/*.ts"] }`,
		"node_modules/@types/node/index.d.ts": "declare namespace NodeJS {\n" +
			"    interface Process {\n        cwd(): string;\n    }\n" +
			"    interface ProcessEnv {\n        TZ?: string;\n    }\n" +
			"    interface Hook {\n        name: string;\n    }\n" +
			"}\n\ndeclare var process: NodeJS.Process;\n",
	}
}

// libraryMergeCase is one row pinning how a rule that rewrites an interface treats one that may merge
// with a library's declaration, the TypeScript library's or an installed package's
// (rule.MergesWithLibrary). method-signature-style, prefer-function-type, consistent-type-definitions
// and consistent-indexed-object-style share it, since the question and its proof are the same for
// each.
type libraryMergeCase struct {
	reason string

	// script is whether TypeScript reads the file as a script, whose top-level interfaces are global.
	script bool

	// installed is whether the source runs beside an installed package (libraryMergeInstalledFiles),
	// as a module.
	installed  bool
	sourceText string
	wantIds    []string

	// repaired is the rule's own repair when ruleRepairs is set, and otherwise what upstream's repair,
	// or a reader following the finding, writes. It carries repairedErrors and nothing else, while
	// sourceText compiles clean, so a silent row shows the finding could never be fixed honestly and
	// a repairing row shows its repair compiles.
	repaired       string
	ruleRepairs    bool
	repairedErrors []string
}

// expectLibraryMergeCase runs one row against the bound rule and type-checks both its source and its
// rewrite.
func expectLibraryMergeCase(test *testing.T, bound rule.Bound, testCase libraryMergeCase) {
	test.Helper()

	result := runLibraryMergeSource(test, bound, testCase, testCase.sourceText)
	rule_testing.ExpectFindings(test, result, testCase.wantIds...)
	if testCase.ruleRepairs {
		rule_testing.ExpectFixedSource(test, result, testCase.repaired)
	} else {
		rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	}

	if sourceErrors := libraryMergeTypeErrors(test, testCase, testCase.sourceText); len(sourceErrors) != 0 {
		test.Errorf("the source carries %v, want a program that compiles (%s)", sourceErrors, testCase.reason)
	}
	repairedErrors := libraryMergeTypeErrors(test, testCase, testCase.repaired)
	if !slices.Equal(repairedErrors, testCase.repairedErrors) {
		test.Errorf("the rewrite carries %v, want %v (%s):\n%s",
			repairedErrors, testCase.repairedErrors, testCase.reason, testCase.repaired)
	}
}

// runLibraryMergeSource runs a bound rule over one source, the row's or its rewrite, in the program
// the row names: a script, a module, or a module beside an installed package.
//
// Verbatim, since a row's text is exactly what is checked, and bound, since a script fixture has no
// other entry point taking options.
func runLibraryMergeSource(
	test *testing.T,
	bound rule.Bound,
	testCase libraryMergeCase,
	sourceText string,
) rule_testing.Result {
	test.Helper()
	switch {
	case testCase.installed && testCase.script:
		test.Fatalf("an installed row runs as a module, so it cannot also be a script (%s)", testCase.reason)
	case testCase.installed:
		return rule_testing.RunTypedVerbatimFilesBound(test, bound, libraryMergeInstalledFiles(sourceText),
			libraryMergeInstalledFile)
	case testCase.script:
		return rule_testing.RunTypedVerbatimScriptBound(test, bound, libraryMergeFile, sourceText)
	}
	return rule_testing.RunTypedVerbatimBound(test, bound, libraryMergeFile, sourceText)
}

// libraryMergeTypeErrors type-checks one source in the row's program and answers each error's code,
// `TS2717` and the like, in the checker's order.
//
// Read through the checker the harness hands a rule, so the program is the one the rule ran in.
func libraryMergeTypeErrors(test *testing.T, testCase libraryMergeCase, sourceText string) []string {
	test.Helper()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/type-check",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					for _, diagnostic := range ruleContext.TypeChecker.GetDiagnostics(
						context.Background(),
						ruleContext.SourceFile,
					) {
						ruleContext.ReportNode(node, rule.Message{Id: fmt.Sprintf("TS%d", diagnostic.Code())})
					}
				},
			}
		},
	}
	probed := runLibraryMergeSource(test, rule.Bind(probe, rule.Given[rule.NoOptions]{}), testCase, sourceText)
	return probed.MessageIds()
}

// TestMethodSignatureStyleAsksWhatAParameterIsPassed pins the check on a method signature in a type
// literal that is a parameter's declared type, in all three verdicts and at its scope.
//
// Each row is type-checked twice, with the member as the rule found it and as a property, both
// followed by the row's caller, a call another file could make. The method form must compile, and the
// property form carries exactly the row's propertyErrors: a silent row shows the repair would break a
// program, a repairing row shows its repair compiles, and a row reported without a repair shows what a
// caller elsewhere could pass that the rule cannot see from here. Every row was also replayed through
// tsc 6.0.3 under `--strict`, with the same errors.
func TestMethodSignatureStyleAsksWhatAParameterIsPassed(test *testing.T) {
	test.Parallel()

	const replacerType = "(substring: string, ...args: any[]) => unknown"
	const replaceMethod = "[Symbol.replace](string: string, replacer: " + replacerType + "): string"
	const replaceProperty = "[Symbol.replace]: (string: string, replacer: " + replacerType + ") => string"
	const runMethod = "function run(target: { m(x: string): void }): void {\n    target.m('a');\n}\n"
	const runProperty = "function run(target: { m: (x: string) => void }): void {\n    target.m('a');\n}\n"
	const narrowRunnerGlobal = "declare global {\n    interface NarrowRunner {\n        m(x: 'a'): void;\n    }\n}\n\n"

	cases := []struct {
		reason       string
		sourceText   string
		wantIds      []string
		propertyForm string

		// wantFixed is the rule's exact repair, or empty when the finding must carry none.
		wantFixed      string
		caller         string
		propertyErrors []string
	}{
		{
			reason: "lib's RegExp fits the method form and fails the property form",
			sourceText: "export function replaceWith(text: string, pattern: { " + replaceMethod + " }): string {\n" +
				"    return pattern[Symbol.replace](text, () => 1);\n}\n",
			propertyForm: "export function replaceWith(text: string, pattern: { " + replaceProperty +
				" }): string {\n    return pattern[Symbol.replace](text, () => 1);\n}\n",
			caller:         "export const replaced = replaceWith('x', /x/g);\n",
			propertyErrors: []string{"TS2345"},
		},
		{
			// The outer method returns `this`, so it reports without a repair, as upstream does.
			reason: "adamic's String.replace shape in a module's own interface, outside any lib merge",
			sourceText: "export interface Text {\n    replace(\n        searchValue: { " + replaceMethod + " },\n" +
				"        replacer: " + replacerType + ",\n    ): this;\n}\n",
			wantIds: []string{"errorMethod"},
			propertyForm: "export interface Text {\n    replace(\n        searchValue: { " + replaceProperty + " },\n" +
				"        replacer: " + replacerType + ",\n    ): this;\n}\n",
			caller:         "declare const text: Text;\nexport const replaced = text.replace(/x/g, () => 1);\n",
			propertyErrors: []string{"TS2345"},
		},
		{
			reason:         "a file-local function passed a literal whose member narrows the parameter",
			sourceText:     runMethod + "\nrun({ m(x: 'a') {} });\n\nexport {};\n",
			propertyForm:   runProperty + "\nrun({ m(x: 'a') {} });\n\nexport {};\n",
			propertyErrors: []string{"TS2322"},
		},
		{
			reason:       "a file-local function with no witness is repaired",
			sourceText:   runMethod + "\nrun({ m(x: string) {} });\n\nexport {};\n",
			wantIds:      []string{"errorMethod"},
			propertyForm: runProperty + "\nrun({ m(x: string) {} });\n\nexport {};\n",
			wantFixed:    runProperty + "\nrun({ m(x: string) {} });\n\nexport {};\n",
		},
		{
			// NarrowRunner fits `{ m(x: string): void }` and fails `{ m: (x: string) => void }` (TS2322,
			// replayed through tsc), as lib's RegExp does its literal. It is the program's own, which its
			// author can change, so it is no library witness, and nothing passes it to run. Its own `m`
			// reports too, without a repair, as upstream leaves a member inside a module declaration.
			reason:       "the program's own global interface that fits only the method form is no witness",
			sourceText:   narrowRunnerGlobal + runMethod + "\nrun({ m(x: string) {} });\n\nexport {};\n",
			wantIds:      []string{"errorMethod", "errorMethod"},
			propertyForm: narrowRunnerGlobal + runProperty + "\nrun({ m(x: string) {} });\n\nexport {};\n",
			wantFixed:    narrowRunnerGlobal + runProperty + "\nrun({ m(x: string) {} });\n\nexport {};\n",
		},
		{
			reason:         "an exported function with no witness is reported without a repair",
			sourceText:     "export " + runMethod,
			wantIds:        []string{"errorMethod"},
			propertyForm:   "export " + runProperty,
			caller:         "run({ m(x: 'a') {} });\n",
			propertyErrors: []string{"TS2322"},
		},
		{
			reason: "a file-local function also read once as a value is reported without a repair",
			sourceText: runMethod + "\nfunction register(handler: unknown): unknown {\n    return handler;\n}\n\n" +
				"run({ m(x: string) {} });\nregister(run);\n\nexport {};\n",
			wantIds: []string{"errorMethod"},
			propertyForm: runProperty + "\nfunction register(handler: unknown): unknown {\n    return handler;\n}\n\n" +
				"run({ m(x: string) {} });\nregister(run);\n\nexport {};\n",
		},
		{
			// lib's RegExp would be a witness here too, so asking the checker outside a parameter's type
			// would silence this row.
			reason:       "an ordinary method signature not in a parameter position is repaired as before",
			sourceText:   "export type Pattern = { " + replaceMethod + " };\n",
			wantIds:      []string{"errorMethod"},
			propertyForm: "export type Pattern = { " + replaceProperty + " };\n",
			wantFixed:    "export type Pattern = { " + replaceProperty + " };\n",
		},
	}
	for index, testCase := range cases {
		test.Run(methodSignatureStyleCaseName(index), func(test *testing.T) {
			test.Parallel()
			bound := rule.Bind(MethodSignatureStyle, decodeMethodSignatureStyleOptions(test, ""))
			result := rule_testing.RunTypedVerbatimBound(test, bound, libraryMergeFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if testCase.wantFixed != "" {
				rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
				// A finding whose repair is withheld beside one that is fixed offers nothing either.
				for index, found := range result.Diagnostics {
					if len(found.Suggestions) != 0 {
						test.Errorf("finding %d of a fixed row offers a suggestion: %+v", index, found.Suggestions)
					}
				}
			} else {
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			}

			typeChecked := libraryMergeCase{reason: testCase.reason}
			if methodErrors := libraryMergeTypeErrors(test, typeChecked,
				testCase.sourceText+testCase.caller); len(methodErrors) != 0 {
				test.Errorf("the method form carries %v, want a program that compiles (%s)",
					methodErrors, testCase.reason)
			}
			propertyErrors := libraryMergeTypeErrors(test, typeChecked, testCase.propertyForm+testCase.caller)
			if !slices.Equal(propertyErrors, testCase.propertyErrors) {
				test.Errorf("the property form carries %v, want %v (%s)",
					propertyErrors, testCase.propertyErrors, testCase.reason)
			}
		})
	}
}
