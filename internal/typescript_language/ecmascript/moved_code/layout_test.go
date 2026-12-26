package moved_code

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// marked is the layout of a source of a page and the places marked `§` in it, which are taken out of it.
func marked(test *testing.T, source string) (*Layout, []int) {
	test.Helper()
	var places []int
	pieces := strings.Split(source, "§")
	text := pieces[0]
	for _, piece := range pieces[1:] {
		places = append(places, len(text))
		text += piece
	}
	const fileName = tspath.RootedFilePath("/repository/View.tsx")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: fileName,
		PathKey:  tspath.PathKey(fileName),
	}, text, core.EnsureScriptKindFromFileName(fileName))
	if len(sourceFile.Diagnostics()) != 0 {
		test.Fatalf("the source doesn't parse: %s\n%s", sourceFile.Diagnostics()[0].String(), text)
	}
	return LayoutOf(sourceFile), places
}

// TestFindGivesTheSamePlace marks one place in a source, and where it is once formatted.
func TestFindGivesTheSamePlace(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, before, formatted string }{
		{"a word", "if(a) { §debugger; }\n", "if(a) {\n    §debugger;\n}\n"},
		{"behind a number that loses its end", "a(1.0, §b);\n", "a(\n    1,\n    §b,\n);\n"},
		{"in a chain", "a.b().§c();\n", "a\n    .b()\n    .§c();\n"},
		{"in names with a point between", "a.b.§c;\n", "a\n    .b\n    .§c;\n"},
		{"a quote that changes", "a(b, §\"c\");\n", "a(\n    b,\n    §'c',\n);\n"},
		{"a quote that is taken away", "a({ b: 1, §'c': 2 });\n", "a({\n    b: 1,\n    §c: 2,\n});\n"},
		{"the second of two brackets", "a(b, [§[c]]);\n", "a(b, [\n    §[c],\n]);\n"},
		{"parentheses that are taken away", "a = §(b + c);\n", "a =\n    §b + c;\n"},
		{"parentheses with others added around them", "a = () => §(b, c);\n", "a = () => (\n    §(b, c)\n);\n"},
		{"another sign behind parentheses that are added", "a = () => §-b;\n", "a = () => (\n    §-b\n);\n"},
		{"parentheses around an arrow whose parameter gets some", "a(§(b => b));\n", "a(\n    (§b) => b,\n);\n"},
		{"a brace behind words of a page", "a = <p>b §{c}</p>;\n",
			"a = (\n    <p>\n        b{' '}\n        §{c}\n    </p>\n);\n"},
		{"behind a blank in quotes", "a = <p>{b}{\"  \"}§{c}</p>;\n",
			"a = (\n    <p>\n        {b}\n        {'  '}\n        §{c}\n    </p>\n);\n"},
		{"behind another expression in quotes", "a = <p>{'-'}§{c}</p>;\n",
			"a = (\n    <p>\n        {'-'}\n        §{c}\n    </p>\n);\n"},
		{"a blank in a template", "a = [b, `${§' '}`];\n", "a = [\n    b,\n    `${§' '}`,\n];\n"},
		{"behind a comment that passed a word", "if(a) {\n} /* [ */\nelse §[b][0]();\n",
			"if(a) {\n} else\n    /* [ */\n    §[b][0]();\n"},
		{"a sign right behind a word", "a§(b);\n", "a§(\n    b,\n);\n"},
		{"parentheses in a call that are taken away", "a(§(b + c));\n", "a(\n    §b + c,\n);\n"},
		{"the parenthesis of a comparison", "if§(b === c) { d; }\n", "if§(b === c) {\n    d;\n}\n"},
		{"the parenthesis of a shift", "if§(b >> c) { d; }\n", "if§(b >> c) {\n    d;\n}\n"},
		{"a name that gets a value", "a; §b = c;\n", "a;\n§b = c;\n"},
		{"an arrow left as it is", "§b => c;\n", "§b => c;\n"},
		{"a bracket around an arrow left as it is", "a(§[b => c]);\n", "a(\n    §[b => c],\n);\n"},
		{"in a block that starts the file", "{ §a; }\n", "{\n    §a;\n}\n"},
		{"an empty text of a page", "a = <p>{§''}{b}</p>;\n", "a = (\n    <p>\n        {§''}\n        {b}\n    " +
			"</p>\n);\n"},
		{"a text of a page that starts with a blank", "a = <p>{§' b'}</p>;\n",
			"a = (\n    <p>\n        {§' b'}\n    </p>\n);\n"},
		{"the last sign", "if(a) { b(); §}\n", "if(a) {\n    b();\n§}\n"},
		{"a comment that says what another does", "a; /* b */ §/* b */\n", "a;\n/* b */\n§/* b */\n"},
		{"a comment that changed places", "a; §/* b */ // c\n", "a; // c\n§/* b */\n"},
		{"a comment whose blanks changed", "a; // c\n§/* b\n   d */\n", "§/* b\nd */\na; // c\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			layout, before := marked(test, row.before)
			formatted, want := marked(test, row.formatted)
			if !layout.IsSameCode(formatted) {
				test.Error("the two aren't the same code")
			}
			if got := layout.Find(formatted, before[0]); got != want[0] {
				test.Errorf("it is found at %q, want %q", formatted.text[got:], formatted.text[want[0]:])
			}
		})
	}
}

// TestKeepsAsksWhereCodeStandsFromItsComment marks a comment and the code it covers in each source.
func TestKeepsAsksWhereCodeStandsFromItsComment(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, before, formatted string
		want                    bool
	}{
		{"both stay", "§// a\n§b( c );\n", "// a\nb(c);\n", true},
		{"both move down", "d(); e();\n§// a\n§b;\n", "d();\ne();\n// a\nb;\n", true},
		{"the code moves on", "§// a\nif(c) { §b; }\n", "// a\nif(c) {\n    b;\n}\n", false},
		{"the comment moves on", "if(§b) { §// a\n}\n", "if(b) {\n    // a\n}\n", false},
		{"a comment of two lines gets a third", "§/* a\n b */\n§c;\n", "/* a\n\nb */\nc;\n", true},
		{"a word is gone", "§// a\n§b; c;\n", "// a\nb;\n", false},
		{"another comment is gone", "§// a\n§b; // c\n", "// a\nb;\n", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			layout, places := marked(test, row.before)
			formatted, _ := marked(test, row.formatted)
			comment, code := places[0], places[1]
			if strings.HasPrefix(layout.text[code:], "/") {
				comment, code = code, comment
			}
			if got := layout.Keeps(formatted, comment, code); got != row.want {
				test.Errorf("the comment keeps its code: %t, want %t", got, row.want)
			}
		})
	}
}

// TestCarryFindsWhatACommentCoversAfterARepair marks a comment and its code, and in the repaired text each comment that
// may be the one, with each place behind it that may be that code.
func TestCarryFindsWhatACommentCoversAfterARepair(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, before, fixed string }{
		{"a repair above it", "a; b;\n§// c\nd(§e);\n", "a;\nb;\n§// c\nd(§e);\n"},
		{"a repair of it", "a;\n§// c\nd(e, §'f' + g);\nh;\n", "a;\n§// c\n§d(§e, `§f${§g}`);\nh;\n"},
		{"a repair behind it", "§// c\nd(§e, 'f' + g);\n", "§// c\nd(§e, `f${g}`);\n"},
		{"a repair in front of it", "§// c\nd('f' + g, §e);\n", "§// c\nd(`f${g}`, §e);\n"},
		{"a name taken out of the comment", "// a\n§// c g, h\nd(§e);\n", "// a\n§// c h\nd(§e);\n"},
		{"a name taken out of it, and a comment above it gone", "a; // f\n§// c, h\nd(§e);\n",
			"a;\n§// c\nd(§e);\n"},
		{"a name taken out of it, and a comment below it gone", "§// c, h\nd(§e);\na; // f\n",
			"§// c\nd(§e);\na;\n"},
		{"names taken out of it on both sides", "a; // f\n§// c g, h, i -- j\nd(§e);\n",
			"a;\n§// c h -- j\nd(§e);\n"},
		{"the first of two that say the same is gone", "// c\na;\n§// c\nd(§e);\n", "a;\n§// c\nd(§e);\n"},
		{"it says less, and another says what it did", "// c h\na;\n§// c h\nd(§e);\n// f\n",
			"// c h\na;\n§// c\nd(§e);\n"},
		{"a repair of its code, and another that says the same", "// c\na;\n§// c\nd(§e);\n",
			"// c\na;\n§// c\n§b(§f);\n"},
		{"that, and a comment gone", "§// c\n§a;\n// c\nd;\n// f\n", "§// c\n§b;\n§// c\n§e;\n"},
		{"a comment written anew", "a;\n§/* c */\nd(§e);\n", "a;\n§// g\nd(§e);\n"},
		{"a comment written anew, and another gone", "a; // f\n§/* c */\nd(§e);\n", "a;\n// g\nd(e);\n"},
		{"another that starts as it does and says more", "a; // f\n§// c h\nd(§e);\n// c i\nd(e);\n",
			"a;\n§// c\nd(§e);\n// c i\nd(e);\n"},
		{"another that says a word of it", "a; // f\n// h\nd(b);\n§// c h\nd(§e);\n",
			"a;\n// h\nd(b);\n§// c h\n§d(§g);\n"},
		{"an empty comment beside it", "a; // f\n//\nb;\n§// c\nd(§e);\n", "a;\n//\nb;\n§// c\n§d(§g);\n"},
		{"two empty comments", "a;\n§//\nd(§e);\n// c\n", "a;\n§//\nd(§e);\n"},
		{"the comment is gone", "a; // f\n§// c\nd(§e);\n", "a; // f\nd(e);\n"},
		{"the code is gone", "§// c\n§d;", "// c"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			layout, before := marked(test, row.before)
			fixed, want := marked(test, row.fixed)
			var got []int
			for _, carried := range layout.Carry(fixed, before[0], before[1]) {
				got = append(append(got, carried.Comment), carried.Positions...)
			}
			if !slices.Equal(got, want) {
				test.Errorf("the comment and its code are at %v, want %v", got, want)
			}
		})
	}
}

// TestHasCommentIsWhetherTheTextIsThereStill: two comments joined into one are neither of the two.
func TestHasCommentIsWhetherTheTextIsThereStill(test *testing.T) {
	test.Parallel()
	layout, places := marked(test, "a; §// b\n§// c\n")
	joined, _ := marked(test, "a; // b // c\n")
	first, _ := marked(test, "a; //   b\n")
	if layout.HasComment(joined, places[0]) || !layout.HasComment(first, places[0]) ||
		layout.HasComment(first, places[1]) {
		test.Error("want the first comment found where it stands alone, and neither where they are joined")
	}
}
