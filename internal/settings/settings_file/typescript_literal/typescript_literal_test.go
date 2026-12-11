package typescript_literal

import (
	"testing"
)

// header is the one import every settings file holds, followed by a blank line, so the first line after it is line 3.
const header = "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n"

// footer closes an export default with the one type the literal satisfies.
const footer = " satisfies CohereConfigurationInterface;\n"

// settings is a settings file whose export default holds the literal, on line 3.
func settings(literal string) string {
	return header + "export default " + literal + footer
}

func TestReadAcceptsEveryForm(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
		want   string
	}{
		{"an empty object", settings("{}"), `{}`},
		{
			"the documented example",
			header + "// comments anywhere\nexport default {\n" +
				"    extends: ['cohere:system-inc/structure'],\n" +
				"    rules: { 'no-debugger': 'Error' },\n" +
				"    ignorePatterns: [{ pattern: 'data/**', reason: 'Recorded fixtures.', kind: 'Input' }],\n" +
				"} satisfies CohereConfigurationInterface;\n",
			`{"extends":["cohere:system-inc/structure"],"rules":{"no-debugger":"Error"},` +
				`"ignorePatterns":[{"pattern":"data/**","reason":"Recorded fixtures.","kind":"Input"}]}`,
		},
		{"key order is source order", settings("{ z: 1, a: 2, m: 3 }"), `{"z":1,"a":2,"m":3}`},
		{
			"nested objects and arrays",
			settings("{ a: { b: [1, [2, { c: [] }]], d: {} } }"),
			`{"a":{"b":[1,[2,{"c":[]}]],"d":{}}}`,
		},
		{
			"single and double quoted strings",
			settings(`{ a: 'one', b: "two", 'c': 'three', "d": "four" }`),
			`{"a":"one","b":"two","c":"three","d":"four"}`,
		},
		{
			"a key that is not a name",
			settings(`{ 'no-debugger': 'Error', "a b": 1 }`),
			`{"no-debugger":"Error","a b":1}`,
		},
		{
			"a no-substitution template",
			settings("{ a: `plain`, b: `two\nlines` }"),
			"{\"a\":\"plain\",\"b\":\"two\\nlines\"}",
		},
		{"an escaped quote", settings(`{ a: 'it\'s', b: "say \"hi\"" }`), `{"a":"it's","b":"say \"hi\""}`},
		{"an escaped newline and tab", settings(`{ a: "\n", b: '\t', c: "\\" }`), `{"a":"\n","b":"\t","c":"\\"}`},
		{"unicode escapes are cooked", settings(`{ a: 'é', b: '\x41', c: '\u{1F600}' }`), `{"a":"é","b":"A","c":"😀"}`},
		{"accented and unicode text", settings(`{ a: 'é', b: '日本語 ✓' }`), `{"a":"é","b":"日本語 ✓"}`},
		{"html characters stay as written", settings(`{ a: '<a & b>' }`), `{"a":"<a & b>"}`},
		{
			"json numbers",
			settings("{ a: 120, b: 0.5, c: 1e3, d: 2.5E-2, e: 0, f: 1e+3 }"),
			`{"a":120,"b":0.5,"c":1e3,"d":2.5E-2,"e":0,"f":1e+3}`,
		},
		{"a negative number", settings("{ a: -4, b: - 2.5, c: -0 }"), `{"a":-4,"b":-2.5,"c":-0}`},
		{"booleans and null", settings("{ a: true, b: false, c: null }"), `{"a":true,"b":false,"c":null}`},
		{"trailing commas", settings("{ a: [1, 2,], b: { c: 1, }, }"), `{"a":[1,2],"b":{"c":1}}`},
		{
			"comments between every token",
			"/* top */ import /* a */ type /* b */ { /* c */ CohereConfigurationInterface /* d */ } " +
				"/* e */ from /* f */ " +
				"'@system-inc/cohere/CohereConfiguration' /* g */ ; // h\n" +
				"export /* i */ default /* j */ { // k\n" +
				"    /* l */ a /* m */ : /* n */ [ /* o */ 1 /* p */ , // q\n" +
				"    -/* r */ 2 /* s */ , ] /* t */ , /* u */\n" +
				"    'b' : /* v */ 'x' // w\n" +
				"} /* x */ satisfies /* y */ CohereConfigurationInterface /* z */ ;\n// end\n",
			`{"a":[1,-2],"b":"x"}`,
		},
		{
			"no semicolon after the export",
			header + "export default { a: 1 } satisfies CohereConfigurationInterface\n",
			`{"a":1}`,
		},
		{
			"windows line endings",
			"import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\r\n\r\nexport default {\r\n    a: 1,\r\n} satisfies CohereConfigurationInterface;\r\n",
			`{"a":1}`,
		},
		{
			"the import after the export",
			"export default { a: 1 } satisfies CohereConfigurationInterface;\n" + header,
			`{"a":1}`,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			got, readError := Read(testCase.source)
			if readError != nil {
				test.Fatalf("Read refused a valid file: %v", readError)
			}
			if string(got) != testCase.want {
				test.Errorf("Read gave\n  %s\nwant\n  %s", got, testCase.want)
			}
		})
	}
}

func TestReadIsDeterministic(test *testing.T) {
	test.Parallel()
	source := settings("{ z: [1, { y: 2, x: 3 }], a: 'b', m: { q: null } }")
	first, firstError := Read(source)
	if firstError != nil {
		test.Fatal(firstError)
	}
	for range 20 {
		again, againError := Read(source)
		if againError != nil {
			test.Fatal(againError)
		}
		if string(again) != string(first) {
			test.Fatalf("Read gave %s once and %s again", first, again)
		}
	}
}
