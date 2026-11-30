package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestArrayTypeStaysSilentOnUpstreamPassCases is the imported clean corpus, verbatim.
//
// All ninety-four of upstream's passing inputs with the options each carries, extracted from the
// clone's test file by parsing it with the TypeScript compiler rather than by reading it, so no
// escape sequence passed through a shell or a keyboard on the way here. Every one was additionally
// run through the installed 8.67.0 build driven by the ESLint 10.8.1 Linter API, which reported
// nothing on all ninety-four.
//
// The same source appears several times under different options, which is the point: this rule's
// verdict lives above the code as often as in it.
func TestArrayTypeStaysSilentOnUpstreamPassCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
	}{
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let a: (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let a: readonly (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array\"}",
			sourceText:    "let a: (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"generic\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"generic\"}",
			sourceText:    "let a: (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<number> = [];",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"generic\"}",
			sourceText:    "let a: number[] = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"generic\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<number> = [];",
		},
		{
			configuration: "{\"default\":\"array-simple\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let a: Array<number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"generic\"}",
			sourceText:    "let a: Array<number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"generic\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: Array<number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly (string | number)[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: Array<number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: Array<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: readonly number[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: ReadonlyArray<string | number> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: Array<bigint> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly bigint[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly (string | bigint)[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: Array<bigint> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: Array<string | bigint> = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: readonly bigint[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array-simple\"}",
			sourceText:    "let a: ReadonlyArray<string | bigint> = [];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let a = new Array();",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let a: { foo: Bar[] }[] = [];",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "function foo(a: Array<Bar>): Array<Bar> {}",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let yy: number[][] = [[4, 5], [6]];",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "\nfunction fooFunction(foo: Array<ArrayClass<string>>) {\n  return foo.map(e => e.foo);\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "\nfunction bazFunction(baz: Arr<ArrayClass<String>>) {\n  return baz.map(e => e.baz);\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let fooVar: Array<(c: number) => number>;",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "type fooUnion = Array<string | number | boolean>;",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "type fooIntersection = Array<string & number>;",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "\nnamespace fooName {\n  type BarType = { bar: string };\n  type BazType<T> = Arr<T>;\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "\ninterface FooInterface {\n  '.bar': { baz: string[] };\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let yy: number[][] = [[4, 5], [6]];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let ya = [[1, '2']] as [number, string][];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "\nfunction barFunction(bar: ArrayClass<String>[]) {\n  return bar.map(e => e.bar);\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "\nfunction bazFunction(baz: Arr<ArrayClass<String>>) {\n  return baz.map(e => e.baz);\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let barVar: ((c: number) => number)[];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "type barUnion = (string | number | boolean)[];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "type barIntersection = (string & number)[];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "\ninterface FooInterface {\n  '.bar': { baz: string[] };\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "type Unwrap<T> = T extends (infer E)[] ? E : T;",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let xx: Array<Array<number>> = [[1, 2], [3]];",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "type Arr<T> = Array<T>;",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "\nfunction fooFunction(foo: Array<ArrayClass<string>>) {\n  return foo.map(e => e.foo);\n}\n      ",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "\nfunction bazFunction(baz: Arr<ArrayClass<String>>) {\n  return baz.map(e => e.baz);\n}\n      ",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let fooVar: Array<(c: number) => number>;",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "type fooUnion = Array<string | number | boolean>;",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "type fooIntersection = Array<string & number>;",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "type Unwrap<T> = T extends Array<infer E> ? E : T;",
		},
		{
			configuration: "{\"default\":\"array\",\"readonly\":\"generic\"}",
			sourceText:    "let a: ReadonlyArray<number[]> = [[]];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: readonly Array<number>[] = [[]];",
		},
		{
			configuration: "{\"default\":\"generic\",\"readonly\":\"array\"}",
			sourceText:    "let a: Readonly = [];",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "const x: Readonly<string> = 'a';",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "type Generic<Array extends unknown[]> = { array: Array };",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "type Generic<ReadonlyArray> = { array: ReadonlyArray };",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "\ndeclare module '2' {\n  type Array<Y> = Y;\n  const y: Array<2>;\n}\n      ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: Array;",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let x: Array;",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let z: Array = [3, '4'];",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let z: Array = [3, '4'];",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunGiven(test, ArrayType,
				arrayTypeFile, testCase.sourceText,
				decodeArrayTypeOptions(test, testCase.configuration)))
		})
	}
}
