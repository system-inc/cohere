package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestNoBaseToStringFiresOnUpstreamFailCases is the imported failing corpus, verbatim, with the span
// and the rendered message of every finding asserted.
//
// The message is the reason this table asserts text rather than ids. Upstream interpolates two
// values into it, the source text of the offending expression and a three-valued certainty, and the
// corpus records both per case rather than recording line numbers. So the certainty is stated data
// here, not something recovered: fifty-one findings say the value may stringify uselessly and
// forty-three say it will, and no message id assertion can tell those apart.
//
// Both ids are represented, seventy-seven for a plain stringification and seventeen for an array
// join, because joining an array of objects has the same defect through a different door.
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
			sourceText: "\ndeclare const x: unknown;\nx.toString();\n      ",
			options:    "{\"checkUnknown\": true}",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ndeclare const x: unknown;\nx.toLocaleString();\n      ",
			options:    "{\"checkUnknown\": true}",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ndeclare const x: unknown;\n'' + x;\n      ",
			options:    "{\"checkUnknown\": true}",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ndeclare const x: unknown;\nString(x);\n      ",
			options:    "{\"checkUnknown\": true}",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ndeclare const x: unknown;\n'' += x;\n      ",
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
			sourceText: "`${{}})`;",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"{}"},
			wantMessages: []string{
				"'{}' will use Object's default stringification format ('[object Object]') when stringified.",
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
			sourceText: "({}).toLocaleString();",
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
			sourceText: "String({});",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"{}"},
			wantMessages: []string{
				"'{}' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "'' += {};",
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
			sourceText: "\nlet someObjectOrString = Math.random() ? { a: true } : 'text';\nsomeObjectOrString.toLocaleString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"someObjectOrString"},
			wantMessages: []string{
				"'someObjectOrString' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nlet someObjectOrString = Math.random() ? { a: true } : 'text';\nsomeObjectOrString + '';\n      ",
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
			sourceText: "\nlet someObjectOrObject = Math.random() ? { a: true, b: true } : { a: true };\nsomeObjectOrObject.toLocaleString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"someObjectOrObject"},
			wantMessages: []string{
				"'someObjectOrObject' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nlet someObjectOrObject = Math.random() ? { a: true, b: true } : { a: true };\nsomeObjectOrObject + '';\n      ",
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
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const foo: string | Foo;\n`${foo}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"foo"},
			wantMessages: []string{
				"'foo' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\nclass Bar {\n  bar: string;\n}\ndeclare const foo: Bar | Foo;\n`${foo}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"foo"},
			wantMessages: []string{
				"'foo' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\nclass Bar {\n  bar: string;\n}\ndeclare const foo: Bar & Foo;\n`${foo}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"foo"},
			wantMessages: []string{
				"'foo' will use Object's default stringification format ('[object Object]') when stringified.",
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
			sourceText: "\nconst array = [{}, {}];\narray.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array will use Object's default stringification format ('[object Object]') when stringified.",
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
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string | Foo)[];\narray.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string & Foo) | (string | Foo)[];\narray.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\nclass Bar {\n  bar: string;\n}\ndeclare const array: Foo[] & Bar[];\narray.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: string[] | Foo[];\narray.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array may use Object's default stringification format ('[object Object]') when stringified.",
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
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, Foo];\ntuple.join('');\n      ",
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
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, string] | [Foo, Foo];\ntuple.join('');\n      ",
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
			sourceText: "\nconst array = ['string', { foo: 'bar' }];\narray.join('');\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"Using `join()` for array may use Object's default stringification format ('[object Object]') when stringified.",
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
			sourceText: "\nString([{}, {}]);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"[{}, {}]"},
			wantMessages: []string{
				"'[{}, {}]' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nconst array = [{}, {}];\nString(array);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass A {\n  a: string;\n}\nString([new A(), 'str']);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"[new A(), 'str']"},
			wantMessages: []string{
				"'[new A(), 'str']' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string | Foo)[];\nString(array);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string & Foo) | (string | Foo)[];\nString(array);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\nclass Bar {\n  bar: string;\n}\ndeclare const array: Foo[] & Bar[];\nString(array);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: string[] | Foo[];\nString(array);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, Foo];\nString(tuple);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, Foo];\nString(tuple);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo | string, string];\nString(tuple);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, string] | [Foo, Foo];\nString(tuple);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, string] & [Foo, Foo];\nString(tuple);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nconst array = ['string', { foo: 'bar' }];\nString(array);\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  return String(array);\n}\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ndeclare const a:\n  | {\n      [Symbol.toPrimitive](): string;\n    }\n  | {\n      other: true;\n    };\n\n`${a}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"a"},
			wantMessages: []string{
				"'a' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ndeclare const a:\n  | {\n      valueOf(): string;\n    }\n  | {\n      other: true;\n    };\n\n`${a}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"a"},
			wantMessages: []string{
				"'a' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\n[{}, {}].toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"[{}, {}]"},
			wantMessages: []string{
				"'[{}, {}]' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nconst array = [{}, {}];\narray.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass A {\n  a: string;\n}\n[new A(), 'str'].toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"[new A(), 'str']"},
			wantMessages: []string{
				"'[new A(), 'str']' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string | Foo)[];\narray.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string & Foo) | (string | Foo)[];\narray.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\nclass Bar {\n  bar: string;\n}\ndeclare const array: Foo[] & Bar[];\narray.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: string[] | Foo[];\narray.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, Foo];\ntuple.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, Foo];\ntuple.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo | string, string];\ntuple.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, string] | [Foo, Foo];\ntuple.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, string] & [Foo, Foo];\ntuple.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nconst array = ['string', { foo: 'bar' }];\narray.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  return array.toString();\n}\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\n`${[{}, {}]}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"[{}, {}]"},
			wantMessages: []string{
				"'[{}, {}]' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nconst array = [{}, {}];\n`${array}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass A {\n  a: string;\n}\n`${[new A(), 'str']}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"[new A(), 'str']"},
			wantMessages: []string{
				"'[new A(), 'str']' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string | Foo)[];\n`${array}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: (string & Foo) | (string | Foo)[];\n`${array}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\nclass Bar {\n  bar: string;\n}\ndeclare const array: Foo[] & Bar[];\n`${array}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const array: string[] | Foo[];\n`${array}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, Foo];\n`${tuple}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, Foo];\n`${tuple}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo | string, string];\n`${tuple}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [string, string] | [Foo, Foo];\n`${tuple}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nclass Foo {\n  foo: string;\n}\ndeclare const tuple: [Foo, string] & [Foo, Foo];\n`${tuple}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"tuple"},
			wantMessages: []string{
				"'tuple' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\nconst array = ['string', { foo: 'bar' }];\n`${array}`;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  return `${array}`;\n}\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array"},
			wantMessages: []string{
				"'array' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  array[0].toString();\n}\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"array[0]"},
			wantMessages: []string{
				"'array[0]' may use Object's default stringification format ('[object Object]') when stringified.",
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
			sourceText: "\ntype Bar = Record<string, string>;\ndeclare const foo: Bar | string;\nfoo.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"foo"},
			wantMessages: []string{
				"'foo' may use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  return array;\n}\nfoo([{ foo: 'foo' }]).join();\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"foo([{ foo: 'foo' }])"},
			wantMessages: []string{
				"Using `join()` for foo([{ foo: 'foo' }]) will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Bar = Record<string, string>;\nfunction foo<T extends string | Bar>(array: T[]) {\n  return array;\n}\nfoo([{ foo: 'foo' }, 'bar']).join();\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"foo([{ foo: 'foo' }, 'bar'])"},
			wantMessages: []string{
				"Using `join()` for foo([{ foo: 'foo' }, 'bar']) may use Object's default stringification format ('[object Object]') when stringified.",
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
		{
			sourceText: "\ndeclare const v: { foo: string }[][];\nv.join();\n      ",
			options:    "",
			wantIds:    []string{"baseArrayJoin"},
			wantSpans:  []string{"v"},
			wantMessages: []string{
				"Using `join()` for v will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ninterface Dog extends Animal {}\n\ndeclare const labrador: Dog;\nlabrador.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"labrador"},
			wantMessages: []string{
				"'labrador' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ninterface A extends B {}\ninterface B extends A {}\n\ndeclare const a: A;\na.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"a"},
			wantMessages: []string{
				"'a' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ninterface Base {}\ninterface Left extends Base {}\ninterface Right extends Base {}\ninterface Diamond extends Left, Right {}\n\ndeclare const d: Diamond;\nd.toString();\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"d"},
			wantMessages: []string{
				"'d' will use Object's default stringification format ('[object Object]') when stringified.",
			},
		},
		{
			sourceText: "\ntype Mapped = { [K in 'toString']: () => string };\ndeclare const x: Mapped;\n'' + x;\n      ",
			options:    "",
			wantIds:    []string{"baseToString"},
			wantSpans:  []string{"x"},
			wantMessages: []string{
				"'x' will use Object's default stringification format ('[object Object]') when stringified.",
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
