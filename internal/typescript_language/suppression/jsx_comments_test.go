package suppression

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
)

// commentTexts is the text of each comment.
func commentTexts(sourceText string, comments []commentSpan) []string {
	texts := make([]string, len(comments))
	for index, comment := range comments {
		texts[index] = sourceText[comment.position:comment.end]
	}
	return texts
}

// The comments of a JSX file are those its tree holds: none in the text of an element or in an attribute's string, and
// each one beside them whatever they hold. Every source but one names a directive, or its tree isn't asked.
func TestCommentsOfAJsxFile(test *testing.T) {
	test.Parallel()
	const line = "// eslint-disable-line a"
	const block = "/* eslint-disable-line b */"
	for _, fixture := range []struct {
		name, source string
		want         []string
	}{
		{"a line comment as text", "const a = <p>" + line + "</p>;\n", nil},
		{"a block comment as text", "const a = <p>" + block + "</p>;\n", nil},
		{"text of a fragment", "const a = <>" + block + "</>;\n", nil},
		{"text after an element", "const a = <p><b />" + block + "</p>;\n", nil},
		{"text after braces", "const a = <p>{b}" + block + "</p>;\n", nil},
		{"an attribute's string", "const a = <p title='" + block + "' />;\n", nil},
		{"an attribute's string holding a backslash", "const a = <p title='\\' /> " + block + ";\n", []string{block}},
		{"braces with nothing else", "const a = <p>{" + block + "}</p>;\n", []string{block}},
		{"braces after an expression", "const a = <p>{b " + block + "}</p>;\n", []string{block}},
		{"braces after an apostrophe", "const a = <p>Don't {" + block + "}</p>;\n", []string{block}},
		{"braces after a closing tag", "const a = <p><b>c</b> {" + block + "}</p>;\n", []string{block}},
		{"braces after spread attributes", "const a = <p><b {...c} /> {" + block + "}</p>;\n", []string{block}},
		{"in the tag", "const a = <p " + block + ">b</p>;\n", []string{block}},
		{"in the closing tag", "const a = <p>b</p " + block + ">;\n", []string{block}},
		{"in a tag of its own", "const a = <br " + block + " />;\n", []string{block}},
		{"after the element", "const a = <p>`</p>; " + line + "\n", []string{line}},
		{"after type arguments", "const a = <b.C<string>>Don't</b.C>; " + line + "\n", []string{line}},
		{"a string", "const a = '" + line + "'; " + block + "\n", []string{block}},
		{"a template", "const a = `" + line + " ${b " + block + "} " + line + "`;\n", []string{block}},
		{"a regular expression", "const a = /['\"]/; " + line + "\n", []string{line}},
		{"a regular expression holding what opens a comment", "const a = /[/*]/; " + line + "\n", []string{line}},
		{"an empty file but for a comment", line, []string{line}},
		{"with no directive's word", "const a = 1; // one\n", nil},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			got := commentTexts(fixture.source, commentsOf(parseNamed("/repository/View.tsx", fixture.source)))
			if !slices.Equal(got, fixture.want) {
				test.Errorf("%q holds the comments %q, want %q", fixture.source, got, fixture.want)
			}
		})
	}
}

// A JSX file that doesn't parse is read as text, so a directive it honors while whole is honored while it is being
// written. The tree of this one ends the element's text at the end of the file.
func TestCommentsOfAJsxFileThatDoesNotParse(test *testing.T) {
	test.Parallel()
	source := "const a = <div>\n    <p>one\n// eslint-disable-next-line a\nb();\n"
	sourceFile := parseNamed("/repository/View.tsx", source)
	if len(sourceFile.Diagnostics()) == 0 || len(comment_ranges.Of(sourceFile)) != 0 {
		test.Fatal("the source parses, or its tree holds the comment, so this proves nothing")
	}
	if directives := Build(sourceFile).Directives(); len(directives) != 1 {
		test.Errorf("%d directives, want 1", len(directives))
	}
}

// A plain JavaScript file is parsed as JSX, and its tree holds the comments its text does: whatever its JSDoc says,
// which the parser makes nodes of, and in every kind of token that can hold a comment's opening.
func TestCommentsOfAPlainJavaScriptFile(test *testing.T) {
	test.Parallel()
	const line = "// eslint-disable-line a"
	const next = "/* eslint-disable-next-line b */\n"
	for name, source := range map[string]string{
		"code":                         "const a = b / c; " + line + "\n" + next + "d(/e\\/'/, `${f}'`, '//');\n",
		"a hashbang":                   "#!/usr/bin/env node\n" + next + "a();\n",
		"a type definition":            "/** @typedef {{ a: string }} B it's one */\n" + next + "c();\n",
		"a definition with no code":    "/**\n * @typedef {object} A\n * @property {string} b it's one\n */\n" + next,
		"a callback":                   "/** @callback A\n * @param {string} b it's one\n */\n" + next + "c();\n",
		"an import":                    "/** @import { A } from './a' it's one */\n" + next + "c();\n",
		"an overload":                  "/** @overload\n * @param {string} a it's */\nfunction b(a) {} " + line + "\n",
		"parameters":                   "/** @param {A} a it's\n * @returns {c} */\nfunction b(a) { " + next + "}\n",
		"a cast":                       "const a = /** @type {B} */ (c(" + next + "d)); " + line + "\n",
		"a satisfied type":             "/** @satisfies {A} it's */\nconst b = { " + next + "c }; " + line + "\n",
		"a class":                      "/** @template A it's\n * @implements {B} */\nclass C { " + next + "d() {} }\n",
		"an exported object":           "module.exports = { " + next + "a: 1 }; " + line + "\n",
		"an exported function":         "exports.a = function () { " + next + "b(); }; " + line + "\n",
		"an exported value":            "module.exports.b = " + next + "c; " + line + "\n",
		"an exported arrow":            "/** @type {A} */\nexports.a = (b " + next + ") => { " + next + "c(); };\n",
		"a satisfied cast":             "const a = /** @satisfies {A} */ (b(" + next + "c)); " + line + "\n",
		"a satisfied export":           "/** @satisfies {A} */\nmodule.exports = { " + next + "b }; " + line + "\n",
		"a returned cast":              "function a() {\n/** @type {A} it's */\nreturn b(" + next + "c); }\n",
		"a typed member":               "class A { /** @type {B} it's */ c = d(" + next + "e); " + line + "\n}\n",
		"a typed parameter":            "function a(/** @type {B} it's */ c = d(" + next + "e)) {} " + line + "\n",
		"a typed function":             "/** @type {A} it's */\nconst b = function (c) { " + next + "d(); };\n",
		"a function with its this":     "/** @this {A} it's */\nfunction b(c = d(" + next + "e)) { " + next + "}\n",
		"a class that extends":         "/** @extends {A<B>} it's */\nclass C extends A { " + next + "d() {} }\n",
		"a method that overrides":      "class A extends B { /** @override it's */ c() { " + next + "d(); } }\n",
		"a member":                     "class A { /** @private it's */ b = 1; " + line + "\n}\n",
		"a directive in documentation": "/**\n * eslint-disable a\n * @typedef {string} B\n */\nc(); " + line + "\n",
	} {
		sourceFile := parseNamed("/repository/Plain.js", source)
		if len(sourceFile.Diagnostics()) != 0 {
			test.Errorf("%s: the source doesn't parse", name)
		}
		got := commentTexts(source, commentsOf(sourceFile))
		if want := commentTexts(source, scanComments(source)); !slices.Equal(got, want) {
			test.Errorf("%s: %q holds the comments %q, want %q", name, source, got, want)
		}
	}
}
