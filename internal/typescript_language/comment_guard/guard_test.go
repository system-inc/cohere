package comment_guard

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// parsed is source as a file of its own.
func parsed(source string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: "/repository/source/Thing.tsx",
		PathKey:  "/repository/source/Thing.tsx",
	}, source, core.ScriptKindTSX)
}

// replaced is the edits that write each second text of pairs over the first place its first one stands.
func replaced(test *testing.T, source string, pairs ...string) []rule.Fix {
	test.Helper()
	var fixes []rule.Fix
	for index := 0; index < len(pairs); index += 2 {
		start := strings.Index(source, pairs[index])
		if start < 0 {
			test.Fatalf("%q isn't in the source", pairs[index])
		}
		fixes = append(fixes, rule.Fix{
			Range: core.NewTextRange(start, start+len(pairs[index])),
			Text:  pairs[index+1],
		})
	}
	return fixes
}

// A fix that would delete a comment is held and names it, and one that writes every comment back is left alone.
func TestAFixThatWouldDeleteACommentIsHeld(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name, source string
		// edits is old and new text in turn.
		edits []string
		want  []string
	}{
		{"code that goes away whole", "debugger /* why */;\n", []string{"debugger /* why */;", ""},
			[]string{"/* why */"}},
		{"no comment in the file", "debugger;\n", []string{"debugger;", ""}, nil},
		{"a comment beside the change", "/* why */ use(1); // more\n", []string{"1", "2"}, nil},
		{"text of a string", "use('/* why */');\n", []string{"'/* why */'", "1"}, nil},
		{"text of a page", "use(<p>/* why */</p>);\n", []string{"<p>/* why */</p>", "1"}, nil},
		{"a comment on a page", "use(<p>{/* why */}</p>);\n", []string{"<p>{/* why */}</p>", "1"},
			[]string{"/* why */"}},
		{"written back elsewhere", "use(/* why */ 1);\n", []string{"use(/* why */ 1)", "/* why */ use(1)"}, nil},
		{"written back by another edit", "a();\nuse(/* why */ 1);\n",
			[]string{"/* why */ ", "", "a();", "/* why */ a();"}, nil},
		{"written back with other spacing", "/* a\n    b */ use(1);\n",
			[]string{"/* a\n    b */ use", "/* a\n  b */ go"}, nil},
		{"one of two equal ones", "use(/* a */ 1, /* a */ 2);\n",
			[]string{"/* a */ 1, /* a */ 2", "/* a */ 3"}, []string{"/* a */"}},
		{"one of two equal ones, the other moved", "use(/* a */ 1, /* a */ 2);\n",
			[]string{"/* a */ 1, /* a */ 2", "3, /* a */ 4"}, []string{"/* a */"}},
		{"written back with no spacing", "use(/* a b */ 1);\n", []string{"/* a b */ 1", "2 /*a b*/"}, nil},
		{"more slashes put before it", "// a\nuse(1);\n", []string{"// a", "//// a"}, []string{"// a"}},
		{"a line comment written where another edit clears the line", "// why\nuse(1); use(2);\n",
			[]string{"// why\n", "", "use(1);", "use(1); // why", " use(2);", ""}, nil},
		{"the whole function written back", "function a() { /* one */ var b = 1; // two\n return b; }\n",
			[]string{"{ /* one */ var b = 1; // two\n return b; }",
				"{ /* one */ let b = 1; // two\n return b; }"}, nil},
		{"the whole function, one lost", "function a() { /* one */ var b = 1; // two\n return b; }\n",
			[]string{"{ /* one */ var b = 1; // two\n return b; }", "{ let b = 1; // two\n return b; }"},
			[]string{"/* one */"}},
		{"the words of a comment changed", "/* why */ use(1);\n", []string{"why", "how"}, []string{"/* why */"}},

		{"code behind a line comment", "use(1, // why\n 2);\n", []string{"1, // why\n 2", "1, // why 2"},
			[]string{"// why"}},
		{"a line comment before what was there", "const a: // why\n Foo<number> = new Foo;\n",
			[]string{": // why\n Foo<number>", "", "new Foo;", "new Foo// why<number>();"}, []string{"// why"}},
		{"only the line ending behind it", "use(1); // why\nuse(2);\n", []string{"\nuse(2)", " use(2)"},
			[]string{"// why"}},
		{"a line comment that keeps its line", "use(1, // why\n 2);\n",
			[]string{"1, // why\n 2", "3, // why\n 4"}, nil},
		{"a block comment before what was there", "const a: /* why */ Foo<number> = new Foo;\n",
			[]string{": /* why */ Foo<number>", "", "new Foo;", "new Foo/* why */<number>();"}, nil},
		{"what stands below a line comment", "use(1); // why\ndebugger;\n", []string{"\ndebugger;", ""}, nil},
		{"a line comment moved to a line's end", "// why\nuse(1);\nuse(2);\n",
			[]string{"// why\n", "", "use(1);", "use(1); // why"}, nil},
		{"a line comment moved before code", "// why\nuse(1); use(2);\n",
			[]string{"// why\n", "", "use(1);", "use(1); // why"}, []string{"// why"}},

		{"a comment that shares its slash with the old text", "use(/a/, /* why */ 1);\n",
			[]string{"/a/, /* why */ 1", "/* why */ /a/, 1"}, nil},
		{"an address before the comment", "use(1); // why\n",
			[]string{"use(1); // why", "use('http://a'); // why"}, nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			guard := For(parsed(row.source), nil)
			fixes := replaced(test, row.source, row.edits...)
			judged := guard.Judge(rule.Diagnostic{Fixes: fixes})
			if !slices.Equal(judged.WouldDelete, row.want) {
				test.Errorf("held for %q, want %q", judged.WouldDelete, row.want)
			}
			if isHeld := len(judged.Fixes) == 0; isHeld != (len(row.want) > 0) {
				test.Errorf("the finding has %d edits after it was judged", len(judged.Fixes))
			}
		})
	}
}

// A rule names the very comments it takes out, so any other in the same edit still holds the fix.
func TestACommentTakenOutOnPurposeIsNamedByItsPlace(test *testing.T) {
	test.Parallel()

	const source = "/* old */ /* kept */ use(1);\n"
	fixes := replaced(test, source, "/* old */ /* kept */ ", "")
	old := core.NewTextRange(0, len("/* old */"))
	kept := core.NewTextRange(len("/* old */ "), len("/* old */ /* kept */"))
	for _, row := range []struct {
		name     string
		takesOut []core.TextRange
		want     []string
	}{
		{"both", []core.TextRange{old, kept}, nil},
		{"one", []core.TextRange{old}, []string{"/* kept */"}},
		{"a range around both", []core.TextRange{core.NewTextRange(0, len(source))},
			[]string{"/* old */", "/* kept */"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			guard := For(parsed(source), nil)
			judged := guard.Judge(rule.Diagnostic{Fixes: fixes, TakesOut: row.takesOut})
			if !slices.Equal(judged.WouldDelete, row.want) {
				test.Errorf("held for %q, want %q", judged.WouldDelete, row.want)
			}
		})
	}
}

// A suggestion is still offered, and names the comments it deletes. The rule's own suggestions stay as it made them.
func TestASuggestionSaysWhichCommentsItDeletes(test *testing.T) {
	test.Parallel()

	const source = "use(!!/* why */ ready);\n"
	reported := rule.Diagnostic{Suggestions: []rule.Suggestion{
		{Fixes: replaced(test, source, "!!/* why */ ready", "/* why */ ready")},
		{Fixes: replaced(test, source, "!!/* why */ ready", "ready")},
	}}
	guard := For(parsed(source), nil)
	judged := guard.Judge(reported)
	if len(judged.Suggestions) != 2 || len(judged.Suggestions[1].Fixes) != 1 {
		test.Fatalf("the suggestions became %v", judged.Suggestions)
	}
	if deletes := judged.Suggestions[0].Deletes; len(deletes) > 0 {
		test.Errorf("the first says it deletes %q, and it deletes none", deletes)
	}
	if deletes := judged.Suggestions[1].Deletes; !slices.Equal(deletes, []string{"/* why */"}) {
		test.Errorf("the second says it deletes %q", deletes)
	}
	if len(reported.Suggestions[1].Deletes) > 0 {
		test.Error("the rule's own suggestion was changed")
	}
}

// A suggestion that would put code behind a `//` comment isn't offered, since a person who takes it loses the code. One
// that takes the comment and leaves the code is.
func TestASuggestionThatHidesCodeIsNotOffered(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name, source string
		// edits is old and new text in turn.
		edits     []string
		isOffered bool
	}{
		{"the code moves up behind it", "if (!a) // why\n    a = b;\n",
			[]string{"if (!a) // why\n    a = b;", "// why a ??= b;"}, false},
		{"what separates them goes", "use(1); // why\nuse(2);\n", []string{"\nuse(2)", " use(2)"}, false},
		{"the comment moves before code that stays", "// why\nuse(1); use(2);\n",
			[]string{"// why\n", "", "use(1);", "use(1); // why"}, false},
		{"only the comment goes", "if (!a) // why\n    a = b;\n",
			[]string{"if (!a) // why\n    a = b;", "a ??= b;"}, true},
		{"the comment keeps its line", "if (!a) // why\n    a = b;\n",
			[]string{"if (!a) // why\n    a = b;", "// why\na ??= b;"}, true},
		{"a block comment", "if (!a) /* why */\n    a = b;\n",
			[]string{"if (!a) /* why */\n    a = b;", "/* why */ a ??= b;"}, true},
		{"another comment is written in its place", "if (!a) // why\n    a = b;\n",
			[]string{"if (!a) // why\n    a = b;", "// how\na ??= b;"}, true},
		{"another comment opens with the same words", "// a\nuse(1); // a b\n",
			[]string{"// a\nuse(1); // a b", "use(2); // a b"}, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			guard := For(parsed(row.source), nil)
			judged := guard.Judge(rule.Diagnostic{Suggestions: []rule.Suggestion{
				{Fixes: replaced(test, row.source, row.edits...)},
			}})
			if isOffered := len(judged.Suggestions) == 1; isOffered != row.isOffered {
				test.Errorf("offered: %t, want %t", isOffered, row.isOffered)
			}
		})
	}
}
