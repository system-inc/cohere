package javascript

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// javaScriptReadAsTyped are JavaScript files TypeScript's grammar, or its reading of JSDoc comments, finds types in
// where there are none (#ac18der), and what each formats to: the Prettier fork's answer to each under the standard
// options, from the bundles the goldens are pinned to.
var javaScriptReadAsTyped = []struct {
	fileName string
	input    string
	output   string
}{
	{"a.js", "f(a < b, c > (d));\n", "f(a < b, c > d);\n"},
	{"a.mjs", "const x = a < b > (c);\n", "const x = a < b > c;\n"},
	{"a.cjs", "x = [a<b,c>(d+1)];\n", "x = [a < b, c > d + 1];\n"},
	{"a.jsx", "x = a<b,c>`d`;\n", "((x = a < b), c > `d`);\n"},
	{"a.js", "x = new A<B>(c);\n", "x = new A() < B > c;\n"},
	{"a.js", "a<p>h(<b><i>x</i></b>);\n",
		"a <\n    p >\n    h(\n        <b>\n            <i>x</i>\n        </b>,\n    );\n"},
	// A hashbang, and a comment's stars in a string, are left alone.
	{"a.js", "#!/usr/bin/env node\nf(a<b, c>(d));\n", "#!/usr/bin/env node\nf(a < b, c > d);\n"},
	{"a.js", "const s = '/** @type {a} */';\nf(a<b, c>(d)); // done\n",
		"const s = '/** @type {a} */';\nf(a < b, c > d); // done\n"},
	// JSDoc beside a comparison stays a comment, two that touch among it, and a cast keeps its parentheses.
	{"a.js", "/** @param {string} name */\nconst s = f(a<b, c>(name));\n",
		"/** @param {string} name */\nconst s = f(a < b, c > name);\n"},
	{"a.js", "/**\n * One.\n *//**\n * @type {string}\n */\nconst s = f(a<b, c>(d));\n",
		"/**\n * One.\n *//**\n * @type {string}\n */\nconst s = f(a < b, c > d);\n"},
	{"a.js", "/** @import { T } from \"t\" */\nf(a<b, c>(d));\n",
		"/** @import { T } from \"t\" */\nf(a < b, c > d);\n"},
	{"a.js", "const two = /** @type {number} */ (f(a<b, c>(d)));\n",
		"const two = /** @type {number} */ (f(a < b, c > d));\n"},
	// A pragma counts only ahead of the file's code.
	{"a.js", "f();\n// @flow\nf<string>(a);\n", "f();\n// @flow\nf < string > a;\n"},
	// What reads like TypeScript and is JavaScript: accessor, and TypeScript's words as names.
	{"a.js", "class A {\n    accessor b = f(a<b, c>(d));\n    declare;\n    readonly = this.b;\n}\n",
		"class A {\n    accessor b = f(a < b, c > d);\n    declare;\n    readonly = this.b;\n}\n"},
	{"a.js", "type = f(a<b, c>(d));\n", "type = f(a < b, c > d);\n"},
	{"a.js", "x = a.this;\nf(a<b, c>(d));\n", "x = a.this;\nf(a < b, c > d);\n"},
	{"a.js", "x = { this: 1 };\nf(a<b, c>(d));\n", "x = { this: 1 };\nf(a < b, c > d);\n"},
	{"a.js", "class A {\n    this() {\n        return f(a<b, c>(d));\n    }\n}\n",
		"class A {\n    this() {\n        return f(a < b, c > d);\n    }\n}\n"},
	// A file whose only types are in its comments.
	{"a.js", "/**\n * @template T\n * @implements {B<T>}\n */\nclass A {\n" +
		"    /** @readonly @private @type {T} */\n    b = f(a<b, c>(d));\n}\n",
		"/**\n * @template T\n * @implements {B<T>}\n */\nclass A {\n" +
			"    /** @readonly @private @type {T} */\n    b = f(a < b, c > d);\n}\n"},
	{"a.js", "/**\n * @overload\n * @param {string} a\n */\nfunction g(a) {\n    return f(a<b, c>(d));\n}\n",
		"/**\n * @overload\n * @param {string} a\n */\nfunction g(a) {\n    return f(a < b, c > d);\n}\n"},
	// JSDoc in a .jsx file, with no comparison near it.
	{"a.jsx", "/** @param {string} name */\nconst  View = () => <b>one</b>;\n",
		"/** @param {string} name */\nconst View = () => <b>one</b>;\n"},
	{"a.jsx", "/** @import { a } from \"b\" */\nconst  one = 1;\n",
		"/** @import { a } from \"b\" */\nconst one = 1;\n"},
	{"a.jsx", "/** @typedef {string} Name */\nconst  one = 1;\n", "/** @typedef {string} Name */\nconst one = 1;\n"},
	{"a.jsx", "const  two = /** @type {number} */ (one);\n", "const two = /** @type {number} */ (one);\n"},
}

func TestJavaScriptIsNeverReadAsTyped(test *testing.T) {
	test.Parallel()
	options := format_testing.StandardForPrinterTests()
	for _, fixture := range javaScriptReadAsTyped {
		formatted, formatError := FormatJavaScript(fixture.fileName, fixture.input, options, nil)
		if formatError != nil || formatted != fixture.output {
			test.Errorf("%s %q formats to\n%s(%v), want\n%s",
				fixture.fileName, fixture.input, formatted, formatError, fixture.output)
			continue
		}
		again, againError := FormatJavaScript(fixture.fileName, formatted, options, nil)
		if againError != nil || again != formatted {
			test.Errorf("%s %q formats again to\n%s(%v)", fixture.fileName, formatted, again, againError)
		}
	}
}

// Types a JavaScript file really holds are refused as the file's own fault. So is a typed call in a Flow file, or in
// one no JavaScript parser reads, since as two comparisons it would be another program.
func TestJavaScriptWithTypesIsRefused(test *testing.T) {
	test.Parallel()
	for _, input := range []string{
		"const a: number = f(b<c, d>(e));\n",
		"// @flow\nf<string>(a);\n",
		"#!/usr/bin/env node\n/* @noflow */\nf<string>(a);\n",
		// No JavaScript, though no type is written out in them, so the call may well be a typed one.
		"import type { T } from 't';\nf<T>(a);\n",
		"import { type T } from 't';\nf<T>(a);\n",
		"import type B = require('b');\nf<string>(a);\n",
		"import B = require('b');\nf<string>(a);\n",
		"export type { T } from 't';\nf<string>(a);\n",
		"export { type T } from 't';\nf<string>(a);\n",
		"export as namespace B;\nf<string>(a);\n",
		"declare const b;\nf<string>(a);\n",
		"declare function g();\nf<string>(a);\n",
		"abstract class A {}\nf<string>(a);\n",
		"class A extends B {\n    override b = f<string>(a);\n}\n",
		"class A {\n    private b = f<string>(a);\n}\n",
		"class A {\n    readonly b = f<string>(a);\n}\n",
		"class A implements B {\n    b = f<string>(a);\n}\n",
		"class A {\n    b!: T;\n    c = f<string>(a);\n}\n",
		"class A {\n    b!;\n    c = f<string>(a);\n}\n",
		"let b!;\nf<string>(a);\n",
		"class A {\n    b?;\n    c = f<string>(a);\n}\n",
		"class A {\n    [key: string];\n    b = f<string>(a);\n}\n",
		"class A {\n    b();\n    b() {\n        f<string>(a);\n    }\n}\n",
		"class A {\n    constructor(private b) {\n        f<string>(a);\n    }\n}\n",
		"function g();\nfunction g() {\n    f<string>(a);\n}\n",
		"function g(b?) {\n    return f<string>(b);\n}\n",
		"function g(this, b) {\n    f<string>(a);\n}\n",
	} {
		formatted, formatError := FormatJavaScript("a.js", input, format_testing.StandardForPrinterTests(), nil)
		if !printing.IsSyntax(formatError) {
			test.Errorf("%q formats to %q (%v), want a refusal marked as one of syntax", input, formatted, formatError)
		}
	}
}
