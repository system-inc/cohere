package typescript_literal

import (
	"testing"
)

// unrun is the end of the reason for every kind that would need running to know its value.
const unrun = "cohere reads its settings without running them, so write the value itself"

// modulePath is the one module the settings type is imported from.
const modulePath = "@system-inc/cohere/CohereConfiguration"

// importLine is the one import, without its line break.
const importLine = "import type { CohereConfigurationInterface } from '" + modulePath + "';"

// importMessage is how the reasons about the import name the one import the file holds.
const importMessage = "`import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';`"

// refusalCase is a file Read refuses, and the whole error text it refuses with.
type refusalCase struct {
	name   string
	source string
	want   string
}

func runRefusalCases(test *testing.T, testCases []refusalCase) {
	test.Helper()
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			got, readError := Read(testCase.source)
			if readError == nil {
				test.Fatalf("Read accepted the file and gave %s, want the error\n  %s", got, testCase.want)
			}
			if readError.Error() != testCase.want {
				test.Errorf("Read refused with\n  %s\nwant\n  %s", readError.Error(), testCase.want)
			}
		})
	}
}

func TestReadRefusesBadStatements(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{
			"a decorator before the export",
			header + "@decorator\nexport default {} satisfies CohereConfigurationInterface;\n",
			"line 3, column 1: a decorator or modifier before `export default`: write " +
				"`export default { ... } satisfies CohereConfigurationInterface;` with nothing before it",
		},
		{
			"a syntax error",
			settings("{ a: }"),
			"line 3, column 21: Expression expected.",
		},
		{
			"another statement",
			header + "const a = 1;\nexport default {}" + footer,
			"line 3, column 1: a statement other than the import and the `export default`: " +
				"cohere reads the settings without running them, so move the value into the object",
		},
		{
			"a second import",
			header + importLine + "\nexport default {}" + footer,
			"line 3, column 1: a second import: the file imports only " + importMessage + " so remove this one",
		},
		{
			"an import of another name",
			"import type { Other } from '@system-inc/cohere/CohereConfiguration';\nexport default {}" + footer,
			"line 1, column 1: an import of something else: the file imports only " +
				importMessage +
				" so write exactly that",
		},
		{
			"an import from another module",
			"import type { CohereConfigurationInterface } from './elsewhere';\nexport default {}" + footer,
			"line 1, column 1: an import of something else: the file imports only " +
				importMessage +
				" so write exactly that",
		},
		{
			"an import that is not type-only",
			"import { CohereConfigurationInterface } from '" + modulePath + "';\nexport default {}" + footer,
			"line 1, column 1: an import of something else: the file imports only " +
				importMessage +
				" so write exactly that",
		},
		{
			"a renamed import",
			"import type { CohereConfigurationInterface as Settings } from '" +
				modulePath +
				"';\nexport default {}" +
				footer,
			"line 1, column 1: an import of something else: the file imports only " +
				importMessage +
				" so write exactly that",
		},
		{
			"an import with a second name",
			"import type { CohereConfigurationInterface, Other } from '" +
				modulePath +
				"';\nexport default {}" +
				footer,
			"line 1, column 1: an import of something else: the file imports only " +
				importMessage +
				" so write exactly that",
		},
		{
			"an import with only a side effect",
			"import '@system-inc/cohere/CohereConfiguration';\nexport default {}" + footer,
			"line 1, column 1: an import of something else: the file imports only " +
				importMessage +
				" so write exactly that",
		},
		{
			"export equals",
			header + "export = {}" + footer,
			"line 3, column 1: an `export =`: write `export default { ... } satisfies CohereConfigurationInterface;` instead",
		},
		{
			"no export default",
			header,
			"line 3, column 1: no `export default`: write `export default { ... } satisfies CohereConfigurationInterface;`",
		},
		{
			"two export defaults",
			settings("{}") + "export default {}" + footer,
			"line 4, column 1: a second `export default`: the file holds one settings object, so merge them into the first",
		},
		{
			"no import",
			"export default {}" + footer,
			"line 1, column 1: no import: write " + importMessage + " above the settings so the file type-checks",
		},
	})
}

func TestReadRefusesBadSatisfies(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{
			"no satisfies",
			header + "export default {};\n",
			"line 3, column 16: an `export default` with no `satisfies`: " +
				"write `satisfies CohereConfigurationInterface` after the object so a typo is caught where it is typed",
		},
		{
			"a plain value with no satisfies",
			header + "export default 42;\n",
			"line 3, column 16: an `export default` with no `satisfies`: " +
				"write `satisfies CohereConfigurationInterface` after the object so a typo is caught where it is typed",
		},
		{
			"a call with no satisfies",
			header + "export default settings();\n",
			"line 3, column 16: a call: " + unrun,
		},
		{
			"satisfies of another type",
			header + "export default {} satisfies Other;\n",
			"line 3, column 29: a `satisfies` of another type: write `satisfies CohereConfigurationInterface`",
		},
		{
			"satisfies with type arguments",
			header + "export default {} satisfies CohereConfigurationInterface<string>;\n",
			"line 3, column 29: type arguments on `CohereConfigurationInterface`: write `satisfies CohereConfigurationInterface` with none",
		},
		{
			"an array in place of the object",
			header + "export default [] satisfies CohereConfigurationInterface;\n",
			"line 3, column 16: settings that are not an object: write `{ ... }` before `satisfies`",
		},
		{
			"a cast on the whole object",
			header + "export default {} as const satisfies CohereConfigurationInterface;\n",
			"line 3, column 16: settings that are not an object: write `{ ... }` before `satisfies`",
		},
		{
			"an identifier in place of the object",
			header + "export default settings;\n",
			"line 3, column 16: an identifier: " + unrun,
		},
	})
}

func TestReadRefusesCasts(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{
			"an as cast",
			settings("{ a: 'x' as string }"),
			"line 3, column 21: a cast: it bypasses the type check, so remove it and write the value itself",
		},
		{
			"as const",
			settings("{ a: ['x'] as const }"),
			"line 3, column 21: a cast: it bypasses the type check, so remove it and write the value itself",
		},
		{
			"a satisfies inside",
			settings("{ a: 'x' satisfies string }"),
			"line 3, column 21: a cast: it bypasses the type check, so remove it and write the value itself",
		},
		{
			"parentheses",
			settings("{ a: (1) }"),
			"line 3, column 21: a parenthesized expression: remove the parentheses and write the value itself",
		},
		{
			"a non-null assertion",
			settings("{ a: b! }"),
			"line 3, column 21: a non-null assertion: it bypasses the type check, so remove the `!`",
		},
	})
}

func TestReadRefusesSpreadsAndMembers(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{
			"an optional key",
			settings("{ a?: 1 }"),
			"line 3, column 18: a key with a modifier, a type or a `?` or `!` after it: write `name: value` and " +
				"nothing more",
		},
		{
			"a definite key",
			settings("{ a!: 1 }"),
			"line 3, column 18: a key with a modifier, a type or a `?` or `!` after it: write `name: value` and " +
				"nothing more",
		},
		{
			"a modifier on a key",
			settings("{ public a: 1 }"),
			"line 3, column 18: a key with a modifier, a type or a `?` or `!` after it: write `name: value` and " +
				"nothing more",
		},
		{
			"async on a key",
			settings("{ async a: 1 }"),
			"line 3, column 18: a key with a modifier, a type or a `?` or `!` after it: write `name: value` and " +
				"nothing more",
		},
		{
			"a spread element",
			settings("{ a: [...b] }"),
			"line 3, column 22: a spread element: cohere reads its settings without running them, so write the items themselves",
		},
		{
			"a spread property",
			settings("{ ...a }"),
			"line 3, column 18: a spread property: cohere reads its settings without running them, so write the properties themselves",
		},
		{
			"a shorthand property",
			settings("{ rules }"),
			"line 3, column 18: a shorthand property: write `name: value` with the value itself",
		},
		{
			"a computed key",
			settings("{ [x]: 1 }"),
			"line 3, column 18: a computed key: write the key as a name or a string",
		},
		{
			"a numeric key",
			settings("{ 1: 2 }"),
			"line 3, column 18: a numeric key: write the key as a string such as '120'",
		},
		{
			"a method",
			settings("{ a() {} }"),
			"line 3, column 18: a method: write `name: value` with a plain value",
		},
		{
			"a getter",
			settings("{ get a() { return 1 } }"),
			"line 3, column 18: an accessor: write `name: value` with a plain value",
		},
		{
			"a setter",
			settings("{ set a(value) {} }"),
			"line 3, column 18: an accessor: write `name: value` with a plain value",
		},
		{
			"an array hole",
			settings("{ a: [1, , 2] }"),
			"line 3, column 25: an empty slot in an array: write the value, or null",
		},
	})
}

func TestReadRefusesCodeInPlaceOfValues(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{"undefined", settings("{ a: undefined }"), "line 3, column 21: an identifier: " + unrun},
		{"an identifier", settings("{ a: b }"), "line 3, column 21: an identifier: " + unrun},
		{"a call", settings("{ a: f() }"), "line 3, column 21: a call: " + unrun},
		{"new", settings("{ a: new F() }"), "line 3, column 21: a `new` expression: " + unrun},
		{"a conditional", settings("{ a: true ? 1 : 2 }"), "line 3, column 21: a conditional: " + unrun},
		{"a binary expression", settings("{ a: 1 + 2 }"), "line 3, column 21: a binary expression: " + unrun},
		{
			"a template with substitutions",
			settings("{ a: `x${1}` }"),
			"line 3, column 21: a template with substitutions: write a plain string instead",
		},
		{
			"a regular expression",
			settings("{ a: /x/ }"),
			"line 3, column 21: a regular expression: write it as a string",
		},
		{"an arrow function", settings("{ a: () => 1 }"), "line 3, column 21: a function: " + unrun},
		{"a function", settings("{ a: function () {} }"), "line 3, column 21: a function: " + unrun},
		{
			"a plus sign",
			settings("{ a: +1 }"),
			"line 3, column 21: an operator before a value: " + unrun,
		},
		{
			"a minus before a name",
			settings("{ a: -b }"),
			"line 3, column 21: an operator before a value: " + unrun,
		},
		{
			"a big integer",
			settings("{ a: 1n }"),
			"line 3, column 21: a value that is not plain data: write a string, number, true, false, null, array or object",
		},
	})
}

func TestReadRefusesNumbersJsonRejects(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{
			"hexadecimal",
			settings("{ a: 0x10 }"),
			"line 3, column 21: the number `0x10` is not a JSON number: write it as a decimal number such as 120 or 0.5",
		},
		{
			"a separator",
			settings("{ a: 1_000 }"),
			"line 3, column 21: the number `1_000` is not a JSON number: write it as a decimal number such as 120 or 0.5",
		},
		{
			"no leading digit",
			settings("{ a: .5 }"),
			"line 3, column 21: the number `.5` is not a JSON number: write it as a decimal number such as 120 or 0.5",
		},
		{
			"no trailing digit",
			settings("{ a: 5. }"),
			"line 3, column 21: the number `5.` is not a JSON number: write it as a decimal number such as 120 or 0.5",
		},
		{
			"a negative hexadecimal",
			settings("{ a: -0x10 }"),
			"line 3, column 22: the number `0x10` is not a JSON number: write it as a decimal number such as 120 or 0.5",
		},
	})
}

func TestReadRefusesDuplicateKeys(test *testing.T) {
	test.Parallel()
	runRefusalCases(test, []refusalCase{
		{
			"a name and a string that match",
			header + "export default {\n    a: 1,\n    b: 2,\n    'a': 3,\n}" + footer,
			"line 6, column 5: the key `a` is written twice in this object, first on line 4: JSON keeps only the last value, so keep one",
		},
		{
			"a repeat in a nested object",
			header + "export default {\n    rules: {\n        'no-debugger': 'Error',\n" +
				"        'no-debugger': 'Off',\n    },\n}" + footer,
			"line 6, column 9: the key `no-debugger` is written twice in this object, first on line 5: JSON keeps only the last value, so keep one",
		},
	})
}

func TestReadAcceptsTheSameKeyInDifferentObjects(test *testing.T) {
	test.Parallel()
	got, readError := Read(settings("{ a: { a: 1 }, b: { a: 2 }, c: [{ a: 3 }, { a: 4 }] }"))
	if readError != nil {
		test.Fatal(readError)
	}
	want := `{"a":{"a":1},"b":{"a":2},"c":[{"a":3},{"a":4}]}`
	if string(got) != want {
		test.Errorf("Read gave %s, want %s", got, want)
	}
}
