package typescript

import (
	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// switchExhaustivenessCheckSilentCases are the rows TestSwitchExhaustivenessCheckStaysSilent runs, described there.
var switchExhaustivenessCheckSilentCases = []struct {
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
