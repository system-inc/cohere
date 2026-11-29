package typescript

import (
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"

	esregexp "github.com/system-inc/cohere/internal/typescript_language/ecmascript/regexp"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// switchExhaustivenessFile is the fixture name every case in these tests runs under.
//
// A TypeScript extension is required rather than incidental: nearly every case declares a union
// type or an enum, so a `.js` name would make most of these parse errors rather than rule inputs.
const switchExhaustivenessFile = "switchExhaustiveness.ts"

// TestSwitchExhaustivenessCheckStaysSilent carries forty-nine of tsgolint's fifty-four valid cases.
//
// Extracted from tsgolint's own test file by parsing it with go/ast rather than by transcribing it,
// because a fixture written by hand encodes the same belief as the port and would pass for exactly
// the reason the code would be wrong. Every source string and every option value below came out of
// that parse.
//
// Five of upstream's valid cases are excluded, and TestSwitchExhaustivenessCheckExclusionsAreStated
// names each one and why, so that this is a stated trim rather than a quiet one.
//
// The set is more pointed than its size suggests, because the options are half the corpus: the same
// switch appears here as silent and in the invalid table as reporting, differing only in which
// option was set. A port that ignored options entirely would fail both tables rather than neither.
func TestSwitchExhaustivenessCheckStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    rule.Given[SwitchExhaustivenessCheckOptions]
	}{
		{"upstream valid 0 [defaults]",
			`
type Day =
  | 'Monday'
  | 'Tuesday'
  | 'Wednesday'
  | 'Thursday'
  | 'Friday'
  | 'Saturday'
  | 'Sunday';

const day = 'Monday' as Day;
let result = 0;

switch (day) {
  case 'Monday': {
    result = 1;
    break;
  }
  case 'Tuesday': {
    result = 2;
    break;
  }
  case 'Wednesday': {
    result = 3;
    break;
  }
  case 'Thursday': {
    result = 4;
    break;
  }
  case 'Friday': {
    result = 5;
    break;
  }
  case 'Saturday': {
    result = 6;
    break;
  }
  case 'Sunday': {
    result = 7;
    break;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 1 [defaults]",
			`
type Num = 0 | 1 | 2;

function test(value: Num): number {
  switch (value) {
    case 0:
      return 0;
    case 1:
      return 1;
    case 2:
      return 2;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 2 [defaults]",
			`
type Bool = true | false;

function test(value: Bool): number {
  switch (value) {
    case true:
      return 1;
    case false:
      return 0;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 3 [defaults]",
			`
type Mix = 0 | 1 | 'two' | 'three' | true;

function test(value: Mix): number {
  switch (value) {
    case 0:
      return 0;
    case 1:
      return 1;
    case 'two':
      return 2;
    case 'three':
      return 3;
    case true:
      return 4;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 4 [defaults]",
			`
type A = 'a';
type B = 'b';
type C = 'c';
type Union = A | B | C;

function test(value: Union): number {
  switch (value) {
    case 'a':
      return 1;
    case 'b':
      return 2;
    case 'c':
      return 3;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 5 [defaults]",
			`
const A = 'a';
const B = 1;
const C = true;

type Union = typeof A | typeof B | typeof C;

function test(value: Union): number {
  switch (value) {
    case 'a':
      return 1;
    case 1:
      return 2;
    case true:
      return 3;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 6 [considerDefault=true]",
			`
type Day =
  | 'Monday'
  | 'Tuesday'
  | 'Wednesday'
  | 'Thursday'
  | 'Friday'
  | 'Saturday'
  | 'Sunday';

const day = 'Monday' as Day;
let result = 0;

switch (day) {
  case 'Monday': {
    result = 1;
    break;
  }
  default: {
    result = 42;
  }
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				ConsiderDefaultExhaustiveForUnions: type_checking.Reference(true),
			})},
		{"upstream valid 7 [defaults]",
			`
const day = 'Monday' as string;
let result = 0;

switch (day) {
  case 'Monday': {
    result = 1;
    break;
  }
  case 'Tuesday': {
    result = 2;
    break;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 8 [defaults]",
			`
enum Enum {
  A,
  B,
}

function test(value: Enum): number {
  switch (value) {
    case Enum.A:
      return 1;
    case Enum.B:
      return 2;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 9 [defaults]",
			`
type ObjectUnion = { a: 1 } | { b: 2 };

function test(value: ObjectUnion): number {
  switch (value.a) {
    case 1:
      return 1;
  }
}
    `,
			rule.Given[SwitchExhaustivenessCheckOptions]{}},
		{"upstream valid 10 [allowDefault=true, requireDefault=true]",
			`
declare const value: number;
switch (value) {
  case 0:
    return 0;
  case 1:
    return 1;
  default:
    return -1;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 11 [allowDefault=false, requireDefault=false]",
			`
declare const value: string;
switch (value) {
  case 'foo':
    return 0;
  case 'bar':
    return 1;
  default:
    return -1;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 12 [allowDefault=false, requireDefault=false]",
			`
declare const value: number;
switch (value) {
  case 0:
    return 0;
  case 1:
    return 1;
  default:
    return -1;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 13 [allowDefault=false, requireDefault=false]",
			`
declare const value: bigint;
switch (value) {
  case 0:
    return 0;
  case 1:
    return 1;
  default:
    return -1;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 14 [allowDefault=false, requireDefault=false]",
			`
declare const value: symbol;
const foo = Symbol('foo');
switch (value) {
  case foo:
    return 0;
  default:
    return -1;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 15 [allowDefault=false, requireDefault=false]",
			`
declare const value: 0 | 1 | number;
switch (value) {
  case 0:
    return 0;
  case 1:
    return 1;
  default:
    return -1;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 16 [allowDefault=false, requireDefault=true]",
			`
declare const value: 'literal';
switch (value) {
  case 'literal':
    return 0;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 17 [allowDefault=false, requireDefault=true]",
			`
declare const value: null;
switch (value) {
  case null:
    return 0;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 18 [allowDefault=false, requireDefault=true]",
			`
declare const value: undefined;
switch (value) {
  case undefined:
    return 0;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 19 [allowDefault=false, requireDefault=true]",
			`
declare const value: null | undefined;
switch (value) {
  case null:
    return 0;
  case undefined:
    return 0;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 20 [allowDefault=false, requireDefault=true]",
			`
declare const value: 'literal' & { _brand: true };
switch (value) {
  case 'literal':
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 21 [allowDefault=false, requireDefault=true]",
			`
declare const value: ('literal' & { _brand: true }) | 1;
switch (value) {
  case 'literal':
    break;
  case 1:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 22 [allowDefault=false, requireDefault=true]",
			`
declare const value: (1 & { _brand: true }) | 'literal' | null;
switch (value) {
  case 'literal':
    break;
  case 1:
    break;
  case null:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 23 [allowDefault=true, requireDefault=false]",
			`
declare const value: '1' | '2' | number;
switch (value) {
  case '1':
    break;
  case '2':
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 24 [allowDefault=true, requireDefault=false]",
			`
declare const value: '1' | '2' | number;
switch (value) {
  case '1':
    break;
  case '2':
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 25 [allowDefault=false, requireDefault=false]",
			`
declare const value: '1' | '2' | number;
switch (value) {
  case '1':
    break;
  case '2':
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 26 [allowDefault=true, requireDefault=false]",
			`
declare const value: '1' | '2' | (number & { foo: 'bar' });
switch (value) {
  case '1':
    break;
  case '2':
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 27 [allowDefault=true, requireDefault=true]",
			`
declare const value: '1' | '2' | number;
switch (value) {
  case '1':
    break;
  case '2':
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 28 [allowDefault=true, considerDefault=true, requireDefault=false]",
			`
declare const value: number | null | undefined;
switch (value) {
  case null:
    break;
  case undefined:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				ConsiderDefaultExhaustiveForUnions:  type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 29 [allowDefault=false, considerDefault=true, requireDefault=false]",
			`
declare const value: '1' | '2' | number;
switch (value) {
  case '1':
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				ConsiderDefaultExhaustiveForUnions:  type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 30 [allowDefault=true, requireDefault=false]",
			`
declare const value: (string & { foo: 'bar' }) | '1';
switch (value) {
  case '1':
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 31 [allowDefault=false, requireDefault=true]",
			`
const a = Symbol('a');
declare const value: typeof a | 2;
switch (value) {
  case a:
    break;
  case 2:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 32 [allowDefault=false, requireDefault=false]",
			`
declare const value: string | number;
switch (value) {
  case 1:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 33 [allowDefault=true, requireDefault=false]",
			`
declare const value: string | number;
switch (value) {
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 34 [allowDefault=false, requireDefault=true]",
			`
declare const value: string | number;
switch (value) {
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 35 [allowDefault=false, requireDefault=false]",
			`
declare const value: number;
declare const a: number;
switch (value) {
  case a:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 36 [allowDefault=true, requireDefault=false]",
			`
declare const value: bigint;
switch (value) {
  case 10n:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 37 [allowDefault=true, requireDefault=false]",
			`
declare const value: symbol;
const a = Symbol('a');
switch (value) {
  case a:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 38 [allowDefault=true, requireDefault=true]",
			`
declare const value: symbol;
const a = Symbol('a');
switch (value) {
  case a:
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 39 [allowDefault=true, requireDefault=true]",
			`
const a = Symbol('a');
declare const value: typeof a | string;
switch (value) {
  case a:
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 40 [allowDefault=true, considerDefault=true, requireDefault=true]",
			`
const a = Symbol('a');
declare const value: typeof a | string;
switch (value) {
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				ConsiderDefaultExhaustiveForUnions:  type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 41 [allowDefault=false, considerDefault=true, requireDefault=true]",
			`
declare const value: boolean | 1;
switch (value) {
  case 1:
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
				ConsiderDefaultExhaustiveForUnions:  type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(true),
			})},
		{"upstream valid 42 [allowDefault=true, requireDefault=false]",
			`
declare const value: boolean | 1;
switch (value) {
  case 1:
    break;
  case true:
    break;
  case false:
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 43 [allowDefault=true, requireDefault=false]",
			`
enum Aaa {
  Foo,
  Bar,
}
declare const value: Aaa | 1;
switch (value) {
  case 1:
    break;
  case Aaa.Foo:
    break;
  case Aaa.Bar:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(true),
				RequireDefaultForNonUnion:           type_checking.Reference(false),
			})},
		{"upstream valid 44 [considerDefault=true, requireDefault=true]",
			`
declare const literal: 'a' | 'b';
switch (literal) {
  case 'a':
    break;
  case 'b':
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				ConsiderDefaultExhaustiveForUnions: type_checking.Reference(true),
				RequireDefaultForNonUnion:          type_checking.Reference(true),
			})},
		{"upstream valid 45 [considerDefault=true]",
			`
declare const literal: 'a' | 'b';
switch (literal) {
  case 'a':
    break;
  default:
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				ConsiderDefaultExhaustiveForUnions: type_checking.Reference(true),
			})},
		{"upstream valid 46 [allowDefault=false]",
			`
declare const literal: 'a' | 'b';
switch (literal) {
  case 'a':
    break;
  case 'b':
    break;
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
			})},
		{"upstream valid 47 [considerDefault=true]",
			`
enum MyEnum {
  Foo = 'Foo',
  Bar = 'Bar',
  Baz = 'Baz',
}

declare const myEnum: MyEnum;

switch (myEnum) {
  case MyEnum.Foo:
    break;
  case MyEnum.Bar:
    break;
  default: {
    break;
  }
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				ConsiderDefaultExhaustiveForUnions: type_checking.Reference(true),
			})},
		{"upstream valid 48 [considerDefault=true]",
			`
declare const value: boolean;
switch (value) {
  case false:
    break;
  default: {
    break;
  }
}
      `,
			rule.Configured(SwitchExhaustivenessCheckOptions{
				ConsiderDefaultExhaustiveForUnions: type_checking.Reference(true),
			})},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedGiven(
				test, SwitchExhaustivenessCheck, switchExhaustivenessFile, testCase.sourceText, testCase.options,
			))
		})
	}
}

// TestSwitchExhaustivenessCheckResolvesAnEnumAcrossAModuleBoundary is upstream's one case that a
// single-file harness cannot pose at all.
//
// The discriminant's type is `A.B`, a namespaced enum declared in another file, and the single case
// covers `A.B.C` while `A.B.D` is missing. Answering that needs the import resolved, the namespace
// entered, and the enum's members enumerated through the checker, so a finding here proves cross-file
// type resolution rather than a lucky local guess.
//
// Dropped instead, it would have been the quietest kind of loss: the file still parses, the switch
// still looks like every other switch in the table, and nothing would have been red.
func TestSwitchExhaustivenessCheckResolvesAnEnumAcrossAModuleBoundary(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedFiles(test, SwitchExhaustivenessCheck, map[string]string{
		// Byte for byte tsgolint's own fixture module at
		// internal/rules/fixtures/switch-exhaustiveness-check.ts, which its test file imports by
		// that path.
		"switch-exhaustiveness-check.ts": `
export namespace A {
  export enum B {
    C,
    D,
  }
}
`,
		switchExhaustivenessFile: `
        import { A } from './switch-exhaustiveness-check';
        declare const foo: A.B;
        switch (foo) {
          case A.B.C: {
            break;
          }
        }
      `,
	}, switchExhaustivenessFile)

	rule_testing.ExpectFindings(test, result, "switchIsNotExhaustive")
}

// TestSwitchExhaustivenessCheckReadsTheDefaultCaseComment replays the comment that stands in for a
// default clause through typescript-eslint 8.71.0 (#6esg2nx).
//
// tsgolint declared `defaultCaseCommentPattern` and never read it, and this test used to pin that
// no-op, as the tripwire for the day the option came alive. It came alive here, ported from 8.71's
// getCommentDefaultCase, so the tripwire is now the replay: the first six rows are every row in
// upstream's v8.71.0 test file that carries a comment or the pattern, the six tsgolint skipped, and
// the rest are edge rows for each shape the comment lookup has to get right. Each was run through the
// installed rule on a typed scratch project and the findings written here, id and span.
func TestSwitchExhaustivenessCheckReadsTheDefaultCaseComment(test *testing.T) {
	test.Parallel()

	cases := []struct {
		options string
		code    string
		want    []string
	}{
		{
			"{\"requireDefaultForNonUnion\":true}",
			"\ndeclare const value: number;\nswitch (value) {\n  case 0:\n    break;\n  case 1:\n    break;\n  // no default\n}\n      ",
			nil,
		},
		{
			"{\"considerDefaultExhaustiveForUnions\":true}",
			"\ndeclare const value: 'a' | 'b';\nswitch (value) {\n  case 'a':\n    break;\n  // no default\n}\n      ",
			nil,
		},
		{
			"{\"considerDefaultExhaustiveForUnions\":true,\"defaultCaseCommentPattern\":\"^skip\\\\sdefault\"}",
			"\ndeclare const value: 'a' | 'b';\nswitch (value) {\n  case 'a':\n    break;\n  // skip default\n}\n      ",
			nil,
		},
		{
			"{\"allowDefaultCaseForExhaustiveSwitch\":false}",
			"\ndeclare const myValue: 'a' | 'b';\nswitch (myValue) {\n  case 'a':\n    return 'a';\n  case 'b':\n    return 'b';\n  // no default\n}\n      ",
			[]string{"dangerousDefaultCase // no default"},
		},
		{
			"{\"considerDefaultExhaustiveForUnions\":false}",
			"\ndeclare const literal: 'a' | 'b' | 'c';\n\nswitch (literal) {\n  case 'a':\n    break;\n  // no default\n}\n      ",
			[]string{"switchIsNotExhaustive literal"},
		},
		{
			"{\"considerDefaultExhaustiveForUnions\":false,\"defaultCaseCommentPattern\":\"^skip\\\\sdefault\"}",
			"\ndeclare const literal: 'a' | 'b' | 'c';\n\nswitch (literal) {\n  case 'a':\n    break;\n  // skip default\n}\n      ",
			[]string{"switchIsNotExhaustive literal"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // no default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // No Default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  /* no default */\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break; // no default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0: {\n    break;\n    // no default\n  }\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // no default\n  // something else\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // something else\n  // no default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  // no default\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  // no default\n  case 0:\n    break;\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // no default here\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"^skip\\\\sdefault\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // skip default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"^skip\\\\sdefault\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // no default\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"^skip\\\\sdefault\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // SKIP default\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"considerDefaultExhaustiveForUnions\":true}",
			"declare const literal: 'a' | 'b';\nswitch (literal) {\n  case 'a':\n    break;\n  // no default\n}",
			nil,
		},
		{
			"{}",
			"declare const literal: 'a' | 'b';\nswitch (literal) {\n  case 'a':\n    break;\n  // no default\n}",
			[]string{"switchIsNotExhaustive literal"},
		},
		{
			"{\"allowDefaultCaseForExhaustiveSwitch\":false}",
			"declare const literal: 'a' | 'b';\nswitch (literal) {\n  case 'a':\n    break;\n  case 'b':\n    break;\n  // no default\n}",
			[]string{"dangerousDefaultCase // no default"},
		},
		{
			"{\"allowDefaultCaseForExhaustiveSwitch\":false}",
			"declare const literal: 'a' | 'b';\nswitch (literal) {\n  case 'a':\n    break;\n  case 'b':\n    break;\n  default:\n    break;\n  // no default\n}",
			[]string{"dangerousDefaultCase default:\n    break;"},
		},
		{
			"{\"allowDefaultCaseForExhaustiveSwitch\":false}",
			"declare const literal: 'a' | 'b';\nswitch (literal) {\n  case 'a':\n    break;\n  case 'b':\n    break;\n  /* no default */\n}",
			[]string{"dangerousDefaultCase /* no default */"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  //no default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  /**\n   * no default\n   */\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  /*\n    no default\n  */\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n  // no default\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // skip\n}",
			nil,
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n}\n// no default",
			[]string{"switchIsNotExhaustive v"},
		},
		{
			"{\"requireDefaultForNonUnion\":true}",
			"declare const v: number;\ndeclare const w: number;\nswitch (v) {\n  case 0:\n    switch (w) {\n      case 1:\n        break;\n      // no default\n    }\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		// #7mztrdd: the pattern is read as JavaScript reads it, `new RegExp(pattern, 'u')`. RE2 refuses a
		// lookahead, so this pattern compiled to nothing and the comment never counted. In Node,
		// new RegExp("^no default(?= because)", "u") tests true on "no default because exhaustive".
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"^no default(?= because)\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // no default because exhaustive\n}",
			nil,
		},
		// #7mztrdd: the control for the row above. In Node the same pattern tests false on
		// "no default since exhaustive", so the switch still reports.
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"^no default(?= because)\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // no default since exhaustive\n}",
			[]string{"switchIsNotExhaustive v"},
		},
		// #7mztrdd: a lookbehind, which RE2 refuses too. In Node, new RegExp("(?<=^intentionally )no default$", "u")
		// tests true on "intentionally no default".
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"(?<=^intentionally )no default$\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // intentionally no default\n}",
			nil,
		},
		// #7mztrdd: JavaScript's `\s` takes U+00A0. In Node, new RegExp("^skip\\sdefault", "u") tests true on
		// "skip\u00a0default".
		{
			"{\"requireDefaultForNonUnion\":true,\"defaultCaseCommentPattern\":\"^skip\\\\sdefault\"}",
			"declare const v: number;\nswitch (v) {\n  case 0:\n    break;\n  // skip\u00a0default\n}",
			nil,
		},
	}
	if len(cases) != 35 {
		test.Fatalf(
			"%d rows, and 35 were written: 31 replayed through 8.71.0 and 4 pattern rows checked in Node",
			len(cases),
		)
	}

	for _, testCase := range cases {
		test.Run(testCase.options+" "+testCase.code, func(test *testing.T) {
			test.Parallel()

			var options SwitchExhaustivenessCheckOptions
			if unmarshalOptionsError := rule.UnmarshalOptions(
				[]byte(testCase.options),
				&options,
			); unmarshalOptionsError != nil {
				test.Fatalf("decoding %s: %v", testCase.options, unmarshalOptionsError)
			}
			// The harness writes the file trimmed, so positions are in the trimmed text.
			source := strings.TrimSpace(testCase.code) + "\n"
			result := rule_testing.RunTypedWithOptions(
				test,
				SwitchExhaustivenessCheck,
				switchExhaustivenessFile,
				source,
				options,
			)
			var got []string
			for _, diagnostic := range result.Diagnostics {
				got = append(got, diagnostic.Message.Id+" "+source[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(got, " | ") != strings.Join(testCase.want, " | ") {
				test.Fatalf("reported %q, typescript-eslint reports %q", got, testCase.want)
			}
		})
	}
}

// TestSwitchExhaustivenessCheckShipsNoRepairs pins the absence of fixes and suggestions.
//
// This is the one rule in the tsgolint family whose repair would write new code (adding a missing
// `case` clause rather than deleting or rewriting an existing one), so the porting brief expected
// repairs here and warned that `rule_testing` applies fixes but not suggestions. It ships neither.
// `buildAddMissingCasesMessage` is declared and never called, every one of upstream's expected
// suggestion outputs is commented out under `TODO(port): add support for suggestions`, and
// `checkSwitchNoUnionDefaultCase` carries `// TODO(port): missing suggestion` at the report site.
//
// Asserted rather than assumed, because "no repairs" is the kind of claim that stays true by
// accident until a sync makes it false. If a later tsgolint implements them, a rule that suddenly
// rewrites source would otherwise land here unannounced, and the whole imported corpus would
// stay green while it did, since every case in it asserts message ids only.
func TestSwitchExhaustivenessCheckShipsNoRepairs(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(
		test, SwitchExhaustivenessCheck, switchExhaustivenessFile, `
declare const literal: 'a' | 'b' | 'c';
switch (literal) {
  case 'a':
    break;
}
`)

	rule_testing.ExpectFindings(test, result, "switchIsNotExhaustive")

	for _, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 0 {
			test.Fatalf(
				"tsgolint ships no fixes for this rule, but %q proposed %d",
				diagnostic.Message.Id,
				len(diagnostic.Fixes),
			)
		}
		if len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"tsgolint ships no suggestions for this rule, but %q proposed %d",
				diagnostic.Message.Id,
				len(diagnostic.Suggestions),
			)
		}
	}
}

// TestSwitchExhaustivenessCheckReportsTheDiscriminantNotTheStatement asserts the span.
//
// `upstream.Adapt` was passing raw `node.Loc`, which includes leading trivia, so an indented
// finding began at the end of the previous line and carried a newline and the indentation into its
// rendered text. Fixed in 8bdd70b, and invisible to every message-id fixture in these tests: the id
// and the count are both correct either way, and only slicing the source with the finding's own
// range shows it. It reaches a user as a caret pointing at the wrong line.
//
// The anchor matters as much as the trim. Two of this rule's three checks report on
// `node.Expression`, the discriminant, not on the switch statement and not on the case clause. A
// port that reported the statement would produce a finding spanning the entire switch body, which
// no id assertion could see, so this pins the exact text.
func TestSwitchExhaustivenessCheckReportsTheDiscriminantNotTheStatement(test *testing.T) {
	test.Parallel()

	const sourceText = `
declare const someDiscriminant: 'a' | 'b';
function run() {
  switch (someDiscriminant) {
    case 'a':
      break;
  }
}
`

	result := rule_testing.RunTyped(
		test,
		SwitchExhaustivenessCheck,
		switchExhaustivenessFile,
		sourceText,
	)
	rule_testing.ExpectFindings(test, result, "switchIsNotExhaustive")

	// The harness trims the source before writing it, so offsets are against the trimmed text.
	trimmed := strings.TrimSpace(sourceText)
	finding := result.Diagnostics[0]
	reported := trimmed[finding.Range.Pos():finding.Range.End()]

	if reported != "someDiscriminant" {
		test.Fatalf("expected the finding to span the discriminant, got %q", reported)
	}
}

// TestSwitchExhaustivenessCheckReportsTheDefaultClauseForADangerousDefault pins the other anchor.
//
// `checkSwitchUnnecessaryDefaultCase` reports on the default clause rather than on the
// discriminant, so this rule has two distinct report anchors and an id assertion cannot tell them
// apart. Pinning only the discriminant would leave the second one free to point anywhere.
//
// The span is the clause including its body, not just the `default` keyword, because upstream
// reports the whole `CaseOrDefaultClause` node.
func TestSwitchExhaustivenessCheckReportsTheDefaultClauseForADangerousDefault(test *testing.T) {
	test.Parallel()

	const sourceText = `
declare const literal: 'a' | 'b';
switch (literal) {
  case 'a':
    break;
  case 'b':
    break;
  default:
    break;
}
`

	result := rule_testing.RunTypedWithOptions(
		test, SwitchExhaustivenessCheck, switchExhaustivenessFile, sourceText,
		SwitchExhaustivenessCheckOptions{AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false)},
	)
	rule_testing.ExpectFindings(test, result, "dangerousDefaultCase")

	trimmed := strings.TrimSpace(sourceText)
	finding := result.Diagnostics[0]
	reported := trimmed[finding.Range.Pos():finding.Range.End()]

	if !strings.HasPrefix(reported, "default:") {
		test.Fatalf("expected the finding to start at the default clause, got %q", reported)
	}
	if strings.Contains(reported, "case 'a'") {
		test.Fatalf("the finding span reached back over the earlier cases: %q", reported)
	}
}

// TestSwitchExhaustivenessCheckDeclaresItNeedsTheChecker pins the declarations and the nil guard.
//
// The standing advice is that a type-aware listener opens with `if ctx.TypeChecker == nil { return }`.
// While this rule was adapted that could not be followed: the listener was upstream's vendored code,
// and editing it was exactly what would have turned a future re-sync from a diff into a merge, so
// the declaration `upstream.Adapt` set unconditionally was the only guard available. Absorbing the
// rule made the listener ours to edit and made the nil case reachable, so both halves are asserted.
//
// The vacuous direction is the dangerous one and it is worse for this rule than for its siblings.
// Handed no checker the rule does not panic, it reports nothing, and forty-nine of the
// ninety-seven imported cases these tests carry are clean cases, which would all still pass. Half the
// suite would keep proving something and half would be proving nothing, which reads as a healthy
// suite.
func TestSwitchExhaustivenessCheckDeclaresItNeedsTheChecker(test *testing.T) {
	test.Parallel()

	if !SwitchExhaustivenessCheck.NeedsTypeChecker {
		test.Fatal(
			"the rule must declare NeedsTypeChecker: without a checker it reports nothing rather than failing, so every clean fixture would pass vacuously",
		)
	}

	// The guard the absorption made possible. Driving the listener with a checker-less Context must
	// return before `getSwitchMetadata` reaches the checker, and this is the only path that reaches
	// that branch, since registration always supplies one.
	typed := rule_testing.RunTyped(test, SwitchExhaustivenessCheck, switchExhaustivenessFile,
		"declare const day: 'a' | 'b';\nswitch (day) {\n  case 'a':\n    break;\n}\n")
	if len(typed.Diagnostics) != 1 {
		test.Fatalf("the typed harness found %d findings, want one", len(typed.Diagnostics))
	}

	listeners := SwitchExhaustivenessCheck.Run(
		rule.Context{SourceFile: typed.SourceFile},
		rule.Given[SwitchExhaustivenessCheckOptions]{},
	)
	listener, hasListener := listeners[ast.KindSwitchStatement]
	if !hasListener {
		test.Fatal("the rule stopped listening on switch statements")
	}
	for _, statement := range typed.SourceFile.Statements.Nodes {
		if statement.Kind == ast.KindSwitchStatement {
			listener(statement)
		}
	}
}

// TestSwitchExhaustivenessCheckOptionsBindFromCamelCaseJson pins the decoder.
//
// The registration uses `rule.DecodeOptionsInto` on upstream's own struct, which works only because
// `encoding/json` matches field names case-insensitively: nothing in this tree declares that
// `allowDefaultCaseForExhaustiveSwitch` should reach `AllowDefaultCaseForExhaustiveSwitch`, and
// upstream's struct carries no JSON tags. That is a property of the standard library, so it is
// measured here rather than trusted.
//
// The distinction that makes this worth a test rather than a comment is the default. Two of the
// three live options default to a value that is not the zero value, so the fields must stay
// pointers: a plain `bool` could not separate "the user wrote false" from "the user wrote nothing",
// and `allowDefaultCaseForExhaustiveSwitch` defaults to true. Flattening them would silently invert
// that option for every user who did not set it.
func TestSwitchExhaustivenessCheckOptionsBindFromCamelCaseJson(test *testing.T) {
	test.Parallel()

	decode := rule.DecodeOptionsInto[SwitchExhaustivenessCheckOptions]()

	decoded, decodeError := decode(
		[]byte(`{"allowDefaultCaseForExhaustiveSwitch":false,"requireDefaultForNonUnion":true}`),
	)
	if decodeError != nil {
		test.Fatalf("decoding options: %v", decodeError)
	}

	if decoded.AllowDefaultCaseForExhaustiveSwitch == nil || *decoded.AllowDefaultCaseForExhaustiveSwitch {
		test.Fatal("allowDefaultCaseForExhaustiveSwitch did not bind to false")
	}
	if decoded.RequireDefaultForNonUnion == nil || !*decoded.RequireDefaultForNonUnion {
		test.Fatal("requireDefaultForNonUnion did not bind to true")
	}
	// The unset option must stay nil rather than becoming false, because the rule's own defaulting
	// block reads exactly that distinction and `considerDefaultExhaustiveForUnions` happens to
	// default to false only by coincidence of it being the safer direction.
	if decoded.ConsiderDefaultExhaustiveForUnions != nil {
		test.Fatal("an option nobody configured must stay nil so the rule can apply its own default")
	}

	// And the option that binds and then does nothing, which is the trap this rule carries. It must
	// still decode cleanly, because refusing it would reject configs upstream accepts.
	withPattern, decodeError := decode([]byte(`{"defaultCaseCommentPattern":"^skip"}`))
	if decodeError != nil {
		test.Fatalf("decoding the inert option: %v", decodeError)
	}
	if withPattern.DefaultCaseCommentPattern == nil {
		test.Fatal("defaultCaseCommentPattern did not bind")
	}
}

// TestSwitchExhaustivenessCheckExclusionsAreStated names every upstream case these tests do not
// carry, so that the trim is a decision on the record rather than a silent shortfall.
//
// Nine of upstream's hundred and six cases are excluded, in two groups, and neither group is a
// judgment of mine about what matters.
//
// Six are tsgolint's own `Skip: true` cases, every one of them a `DefaultCaseCommentPattern` case
// marked `TODO(port): add support for DefaultCaseCommentPattern`. The feature exists here now
// (#6esg2nx), and those six are carried, from typescript-eslint 8.71.0's test file and replayed
// through its rule, in TestSwitchExhaustivenessCheckReadsTheDefaultCaseComment rather than here.
//
// Three need `noUncheckedIndexedAccess`, which changes `x[0]` on a `string[]` from `string` to
// `string | undefined` and is therefore the entire point of those cases. `rule_testing`'s tsconfig is a
// hardcoded constant with no per-test override, so under our config the discriminant is plain
// `string`, no undefined member is ever missing, and all three would assert the opposite of
// upstream while looking like ordinary passes. That is exactly the shape the porting brief warns
// about, arriving through a compiler flag rather than through `lib`. Dropping them is the honest
// answer; keeping them under a config that changes their meaning is the failure this whole exercise
// exists to prevent.
//
// The three are recorded here as source rather than as prose so a later reader can restore them
// the moment `rule_testing` grows a per-test tsconfig, and so the claim that they behave differently
// under our config is checkable rather than asserted. Each one is run below: upstream expects the
// first two to be silent and the third to report, and under our tsconfig the first two are silent
// for the wrong reason and the third is silent outright.
func TestSwitchExhaustivenessCheckExclusionsAreStated(test *testing.T) {
	test.Parallel()

	// Upstream's invalid case: with noUncheckedIndexedAccess, `x[0]` is `string | undefined`, the
	// switch covers only `'hi'`, and `undefined` is a missing branch. Without the flag the
	// discriminant is plain `string`, which contains a non-literal type and has no missing literal
	// branches at all, so nothing reports.
	reportsOnlyUnderNoUncheckedIndexedAccess := rule_testing.RunTyped(
		test, SwitchExhaustivenessCheck, switchExhaustivenessFile, `
function foo(x: string[]) {
  switch (x[0]) {
    case 'hi':
      break;
  }
}
`)

	rule_testing.ExpectClean(test, reportsOnlyUnderNoUncheckedIndexedAccess)

	// Upstream's first valid case for the same flag passes here too, and that is the quiet half of
	// the danger: it is silent for a different reason than upstream's. With the flag, `x[0]` is
	// `string | undefined` and `case undefined` is what covers the undefined member. Without it,
	// `x[0]` is plain `string`, there is no undefined member to cover, and the `case undefined` arm
	// is doing nothing. Carried into the table above it would have looked like one more imported
	// case while proving nothing about the behavior it was written for.
	rule_testing.ExpectClean(test, rule_testing.RunTyped(
		test, SwitchExhaustivenessCheck, switchExhaustivenessFile, `
function foo(x: string[]) {
  switch (x[0]) {
    case 'hi':
      break;
    case undefined:
      break;
  }
}
`))

	// Upstream's second valid case is the loud half, and it is the one that justifies this whole
	// test existing rather than a paragraph of prose.
	//
	// Upstream expects silence. Under our tsconfig it reports. With the flag, `const a = x[0]` is
	// `string | undefined`, the `typeof a === 'string'` early return narrows `a` to `undefined` at
	// the switch, and `case a` therefore covers the `undefined` member of `y`. Without the flag `a`
	// is plain `string`, the early return narrows it to `never`, `case a` covers nothing, and the
	// `undefined` member of `string | undefined` is reported missing.
	//
	// So this case does not merely prove something different under our config, it asserts the exact
	// opposite of upstream. Dropped into the valid table unchanged it would have been a red test
	// telling a true story badly; dropped into the invalid table it would have been a green test
	// encoding a behavior upstream does not have. Measured rather than reasoned about, and recorded
	// here in the direction our harness actually produces.
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(
		test, SwitchExhaustivenessCheck, switchExhaustivenessFile, `
function foo(x: string[], y: string | undefined) {
  const a = x[0];
  if (typeof a === 'string') {
    return;
  }
  switch (y) {
    case 'hi':
      break;
    case a:
      break;
  }
}
`), "switchIsNotExhaustive")
}

// TestSwitchExhaustivenessCheckNamesTheMissingBranches pins the message text against
// typescript-eslint's, measured on the installed 8.67.0 build for every kind of member a switch can
// miss (#21011kd). tsgolint rendered the bare sentence for all seven; the list is what a reader acts on.
func TestSwitchExhaustivenessCheckNamesTheMissingBranches(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{"string literals", "declare const day: 'a' | 'b' | 'c';\nswitch (day) { case 'a': break; }\n", `"b" | "c"`},
		{"number literals", "declare const count: 1 | 2 | 3;\nswitch (count) { case 1: break; }\n", `2 | 3`},
		{"a boolean", "declare const flag: boolean;\nswitch (flag) { case true: break; }\n", `false`},
		{
			"enum members",
			"enum Color { Red, Green, Blue }\ndeclare const color: Color;\nswitch (color) { case Color.Red: break; }\n",
			`Color.Green | Color.Blue`,
		},
		{
			"null and undefined",
			"declare const maybe: 'x' | null | undefined;\nswitch (maybe) { case 'x': break; }\n",
			`undefined | null`,
		},
		{
			"a unique symbol",
			"const first: unique symbol = Symbol('first');\nconst second: unique symbol = Symbol('second');\ndeclare const token: typeof first | typeof second;\nswitch (token) { case first: break; }\n",
			`typeof second`,
		},
		{
			"an optional property",
			"declare const optional: { kind?: 'p' | 'q' };\nswitch (optional.kind) { case 'p': break; }\n",
			`undefined | "q"`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, SwitchExhaustivenessCheck, switchExhaustivenessFile, testCase.source)
			rule_testing.ExpectFindings(test, result, "switchIsNotExhaustive")
			want := "Switch is not exhaustive. Cases not matched: " + testCase.want
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Fatalf("message: expected %q, got %q", want, got)
			}
		})
	}
}

// TestSwitchExhaustivenessCheckCommentPatternKeepsTheBound: a pattern from a config, which cannot set matchTimeout,
// keeps esregexp.MatchTimeout, and only a set matchTimeout replaces it. A short match settles before regexp2's clock
// first ticks, so the rule's other tests pass even when every config's pattern is left with no bound at all; this
// reads the bound off the compiled pattern instead.
func TestSwitchExhaustivenessCheckCommentPatternKeepsTheBound(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name         string
		matchTimeout time.Duration
		want         time.Duration
	}{
		{"a config's pattern keeps esregexp.MatchTimeout", 0, esregexp.MatchTimeout},
		{"a test's bound replaces it", time.Nanosecond, time.Nanosecond},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			commentPattern := commentPatternFor(SwitchExhaustivenessCheckOptions{
				DefaultCaseCommentPattern: type_checking.Reference("^skip$"),
				matchTimeout:              testCase.matchTimeout,
			})
			if commentPattern == nil {
				test.Fatal("a valid pattern compiled to nil")
			}
			if got := commentPattern.Unwrap().MatchTimeout; got != testCase.want {
				test.Errorf("compiled with MatchTimeout %s, want %s", got, testCase.want)
			}
		})
	}
}

// TestSwitchExhaustivenessCheckReportsNoCommentWhoseMatchOverran: a user's pattern whose match overruns the time
// bound (#7mztrdd) is no answer. It may spare a missing default, and must not be reported as the dangerous default
// case it would be had it matched. The overrun is noted, so the run names it as a gap (#s4dy4e0). `(a|aa)+$`
// against a long run of `a` backtracks past the bound, which is pulled in to a nanosecond, so the match stops at
// regexp2's first tick rather than after esregexp.MatchTimeout. A run that took as long as MatchTimeout overran by
// MatchTimeout rather than by the bound handed it, and fails.
func TestSwitchExhaustivenessCheckReportsNoCommentWhoseMatchOverran(test *testing.T) {
	test.Parallel()
	source := `
declare const myBoolean: boolean;

switch (myBoolean) {
  case true:
  case false: {
    break;
  }
  // ` + strings.Repeat("a", 64) + `b
}
`
	began := time.Now()
	result := rule_testing.RunTypedWithOptions(test, SwitchExhaustivenessCheck, switchExhaustivenessFile, source,
		SwitchExhaustivenessCheckOptions{
			AllowDefaultCaseForExhaustiveSwitch: type_checking.Reference(false),
			RequireDefaultForNonUnion:           type_checking.Reference(false),
			DefaultCaseCommentPattern:           type_checking.Reference("(a|aa)+$"),
			matchTimeout:                        time.Nanosecond,
		})
	// Timing assertion: a match that overran by esregexp.MatchTimeout cannot finish in under it, so this fails only
	// when the rule ran by MatchTimeout rather than the bound handed it, or when building the typed program, about a
	// second, took ten.
	if took := time.Since(began); took >= esregexp.MatchTimeout {
		test.Fatalf(
			"the run took %s, as long as esregexp.MatchTimeout, so the bound handed it was not the one it ran by",
			took,
		)
	}
	rule_testing.ExpectClean(test, result)
	if timedOut := rule.PatternTimedOutNotePrefix + "/(a|aa)+$/u"; result.Notes[timedOut] != 1 {
		test.Errorf("want %q noted once, got every note %v", timedOut, result.Notes)
	}
}
