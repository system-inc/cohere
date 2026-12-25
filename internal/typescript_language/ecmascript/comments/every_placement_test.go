package comments

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
)

// Each comment is found once, whatever stands between it and the code, by both finders. A slash that begins no comment
// gives none.
func TestACommentIsFoundBehindEverySeparator(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name       string
		sourceText string
		wantCount  int
	}{
		{"separated by a space", "const a = 1; // trailing\n", 1},
		{"separated by a tab", "const a = 1;\t// trailing\n", 1},
		{"separated by a newline", "const a = 1;\n// leading\nconst b = 2;\n", 1},
		{"separated by a carriage return and newline", "const a = 1;\r\n// leading\r\nconst b = 2;\r\n", 1},
		{"no separator at all", "const a = 1;// trailing\n", 1},
		{"separated by a no-break space", "const a = 1;\u00a0// trailing\n", 1},
		{"indented with an ideographic space", "const a = 1;\n\u3000// leading\nconst b = 2;\n", 1},
		{"separated by a zero width space", "const a = 1; \u200b /* trailing */\n", 1},
		{"separated by a zero width space from a value", "const a =\u200b/* one */ 1;\n", 1},
		{"separated by a next line character from a value", "const a =\u0085/* one */ 'b';\n", 1},
		{"separated by a line separator", "const a = 1;\u2028// leading\u2028const b = 2;\n", 1},
		{"after a byte order mark", "\ufeff// first line\nconst a = 1;\n", 1},
		{"on the line under a byte order mark", "\ufeff\r\n/* first */\r\nconst a = 1;\r\n", 1},
		{"block comment with no separator", "const a = 1;/* trailing */\n", 1},
		{"comment at position zero", "// first line\nconst a = 1;\n", 1},
		{"two comments on one line", "const a = 1; /* one */ /* two */\n", 2},
		{"no comments at all", "const a = 1;\nconst b = 2;\n", 0},

		// Pasting from a web page, or Option and Space on a Mac, writes blanks that are not ASCII.
		{"behind a non-breaking space", "const a = 1;\n\u00a0// leading\nconst b = 2;\n", 1},
		{"behind an ideographic space", "const a = 1;\u3000/* trailing */\nconst b = 2;\n", 1},
		{"behind a byte order mark", "\ufeff// leading\nconst a = 1;\n", 1},

		// The line that names what runs a script is no comment, and hides none.
		{"comment after a shebang", "#!/usr/bin/env -S pnpm tsx\n\n/* module comment */\nconst a = 1;\n", 1},
		{"line comment after a shebang", "#!/usr/bin/env node\n// leading\nconst a = 1;\n", 1},

		{"a division is not a comment", "const a = 6 / 2;\n", 0},
		{"a division by a name outside ASCII is not a comment", "const \u00e9 = 6;\nconst a = \u00e9 / \u00e9;\n", 0},
		{"a regex literal is not a comment", "const a = /abc/.test(b);\n", 0},
		{"a regex containing a slash", "const a = /a\\/b/.test(c);\n", 0},
		{"a string containing two slashes", "const a = 'http://example.com';\n", 0},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			for name, find := range finders {
				if found := find(parseSourceForTest(test, testCase.sourceText)); len(found) != testCase.wantCount {
					test.Errorf("%s finds %d comments, want %d", name, len(found), testCase.wantCount)
				}
			}
		})
	}
}

// placedComment is one comment a placement fixture expects: its text, and the zero-based line and byte column it
// starts at.
type placedComment struct {
	text   string
	line   int
	column int
}

// Both finders find each comment where it is, wherever a comment is commonly written.
//
// Each fixture is a file holding a comment in every placement of one kind: leading and trailing a statement, dangling
// in an empty body or list, between decorators, after a trailing comma, and inside JSX.
func TestBothFindersPlaceEachComment(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name       string
		scriptKind core.ScriptKind
		sourceText string
		want       []placedComment
	}{
		{
			name:       "around a decorated class",
			scriptKind: core.ScriptKindTS,
			sourceText: strings.Join([]string{
				"// leading the file",
				"import { Injectable, Logged } from './injection'; // trailing an import",
				"",
				"/** The service, documented. */",
				"@Injectable() // trailing a decorator",
				"/* between decorators */",
				"@Logged()",
				"export class Service {",
				"    // leading a member",
				"    constructor(/* no parameters */) {}",
				"",
				"    run(): void {",
				"        /* dangling in an empty body */",
				"    }",
				"",
				"    @Logged() /* between a decorator and its method */ stop(): void {}",
				"",
				"    names = [",
				"        'first', // after the first element",
				"        'second', // after a trailing comma",
				"    ];",
				"}",
				"// after the last statement",
				"",
			}, "\n"),
			want: []placedComment{
				{"// leading the file", 0, 0},
				{"// trailing an import", 1, 50},
				{"/** The service, documented. */", 3, 0},
				{"// trailing a decorator", 4, 14},
				{"/* between decorators */", 5, 0},
				{"// leading a member", 8, 4},
				{"/* no parameters */", 9, 16},
				{"/* dangling in an empty body */", 12, 8},
				{"/* between a decorator and its method */", 15, 14},
				{"// after the first element", 18, 17},
				{"// after a trailing comma", 19, 18},
				{"// after the last statement", 22, 0},
			},
		},
		{
			name:       "inside JSX",
			scriptKind: core.ScriptKindTSX,
			sourceText: strings.Join([]string{
				"export function Card(properties: { title: string }) {",
				"    return (",
				"        <section>",
				"            {/* an empty expression container */}",
				"            <span title={properties.title /* trailing an attribute value */}>{properties.title}</span>",
				"            {",
				"                // a line comment alone in a container",
				"            }",
				"            <input /* between a tag name and its end */ />",
				"        </section>",
				"    ); // trailing the return",
				"}",
				"",
			}, "\n"),
			want: []placedComment{
				{"/* an empty expression container */", 3, 13},
				{"/* trailing an attribute value */", 4, 42},
				{"// a line comment alone in a container", 6, 16},
				{"/* between a tag name and its end */", 8, 19},
				{"// trailing the return", 10, 7},
			},
		},
		{
			name:       "dangling in empty lists and bodies",
			scriptKind: core.ScriptKindTS,
			sourceText: strings.Join([]string{
				"#!/usr/bin/env node",
				"/* after a shebang */",
				"enum Empty { /* no members */ }",
				"interface Nothing {",
				"    // no members either",
				"}",
				"const call = run(/* no arguments */);",
				"const pair: [first: string /* the key */, second: number] = ['a', 1];",
				"switch (call) {",
				"    case 1: {",
				"        // falls through",
				"    }",
				"    default: /* the rest */",
				"}",
			}, "\n"),
			want: []placedComment{
				{"/* after a shebang */", 1, 0},
				{"/* no members */", 2, 13},
				{"// no members either", 4, 4},
				{"/* no arguments */", 6, 17},
				{"/* the key */", 7, 27},
				{"// falls through", 10, 8},
				{"/* the rest */", 12, 13},
			},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			for name, find := range finders {
				found := find(parseSourceForTestAs(test, testCase.sourceText, testCase.scriptKind))
				got := make([]placedComment, len(found))
				for index, comment := range found {
					got[index] = placedComment{
						text: comment.Text, line: comment.StartLine, column: comment.StartColumn,
					}
				}
				if !slices.Equal(got, testCase.want) {
					test.Errorf("%s finds\n%+v, want\n%+v", name, got, testCase.want)
				}
			}
		})
	}
}

// Places the scan misses, and a person may well write in, are found in a file that parses.
func TestAllFindsACommentBetweenTokensThatAreNoNodes(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"if(a) {} else if /* one */ (b) {}\n",
		"class A<B> /* one */ { c = 1; }\n",
		"interface A<B> /* one */ { c: B }\n",
		"const a = new B<C> /* one */ (d);\n",
		"type A = {\n    /* one */\n    [B in C]: D;\n};\n",
		"function a() { return /* one */; }\n",
		"try { a(); } catch /* one */ (b) { c(); }\n",
		"switch(a) { default /* one */ : b(); }\n",
		"import * /* one */ as a from 'b';\n",
	} {
		for _, kind := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX} {
			sourceFile := parseSourceForTestAs(test, source, kind)
			if got := All(sourceFile); len(got) != 1 || got[0].Text != "/* one */" {
				test.Errorf("%q holds %+v, want /* one */ alone", source, got)
			}
			if got := scanned(sourceFile); len(got) != 0 {
				test.Errorf("the scan finds %+v in %q, so the row shows nothing of the tree", got, source)
			}
		}
	}
}

// Each comment of a mapped type is found where it stands, those between its braces and its brackets too.
func TestAllFindsEveryCommentOfAMappedType(test *testing.T) {
	test.Parallel()
	sourceFile := parseSourceForTest(test, "type Test = {\n  // 1\n  [Key in // 2\n    | 'a' // 3\n    | 'b' // 4\n"+
		"  ]: string; // 5\n  // 6\n};\n")
	var got []placedComment
	for _, comment := range All(sourceFile) {
		got = append(got, placedComment{text: comment.Text, line: comment.StartLine, column: comment.StartColumn})
	}
	want := []placedComment{
		{"// 1", 1, 2}, {"// 2", 2, 10}, {"// 3", 3, 10}, {"// 4", 4, 10}, {"// 5", 5, 13}, {"// 6", 6, 2},
	}
	if !slices.Equal(got, want) {
		test.Errorf("the comments are\n%+v, want\n%+v", got, want)
	}
}

// While a file is half written its comments are still found.
func TestAllFindsTheCommentsOfAFileWithASyntaxError(test *testing.T) {
	test.Parallel()
	sourceFile := parseSourceForTest(test,
		"// one\nconst a = ; // two\nfunction b( { /* three */ }\nc('// no', /* four */);\n// five\n")
	if len(sourceFile.Diagnostics()) == 0 {
		test.Fatal("the file parses, so this proves nothing")
	}
	got := []string{}
	for _, comment := range All(sourceFile) {
		got = append(got, comment.Text)
	}
	if want := []string{"// one", "// two", "/* three */", "/* four */", "// five"}; !slices.Equal(got, want) {
		test.Errorf("the comments are %q, want %q", got, want)
	}
}
