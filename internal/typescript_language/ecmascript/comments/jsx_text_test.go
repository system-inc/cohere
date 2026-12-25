package comments

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
)

// The text of a JSX element is words on a page, never a comment, and a comment beside it is one.
func TestAllCommentsLeavesJsxTextAlone(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct{ name, source, want string }{
		{"opening the text", "const a = <p>// one</p>;\n", ""},
		{"opening the text on its own line", "const a = (\n    <p>\n        // one\n    </p>\n);\n", ""},
		{"a block opening the text", "const a = <p>/* one */</p>;\n", ""},
		{"after an element", "const a = <p><b />// one</p>;\n", ""},
		{"after an element's closing tag", "const a = <p><b>x</b>/* one */</p>;\n", ""},
		{"after braces", "const a = <p>{b}// one</p>;\n", ""},
		{"inside the text", "const a = <p>one // two</p>;\n", ""},
		{"in a fragment", "const a = <>// one</>;\n", ""},
		{"in braces", "const a = <p>one{/* two */}</p>;\n", "/* two */"},
		{"in braces after such text", "const a = <p>\n// one {/* two */}\n</p>;\n", "/* two */"},
		{"in braces after an expression", "const a = <p>{b /* two */}// one</p>;\n", "/* two */"},
		{"in the tag", "const a = <p /* two */>// one</p>;\n", "/* two */"},
		{"after the element", "const a = <p>// one</p>; // two\n", "// two"},
		{"between return and its semicolon", "function a() { return /* two */; }\n", "/* two */"},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			got := ""
			for _, comment := range All(parseSourceForTestAs(test, fixture.source, core.ScriptKindTSX)) {
				got += comment.Text
			}
			if got != fixture.want {
				test.Errorf("%q holds the comments %q, want %q", fixture.source, got, fixture.want)
			}
		})
	}
}

// No two comments of a file overlap, whatever its page says and while it is half written: a reader takes the text from
// the end of one to the start of the next.
func TestNoTwoCommentsOverlap(test *testing.T) {
	test.Parallel()
	words := []string{
		"// one", "/* one */", "/* one", "// one /* two */", "{/* one */}", "// one {/* two */}", "/* one {/* two */}",
		"{a /* one */} // two {/* three */}", "it's {/* one */} // two",
	}
	pages := []string{
		"const a = <p>WORDS</p>;\n",
		"const a = <p><b />WORDS</p>;\n",
		"const a = <p>\nWORDS\nWORDS\n</p>;\n",
		"const a = <>WORDS<b>WORDS</b>WORDS</>;\n",
	}
	broken := []string{
		"const a = <p>WORDS;\n",
		"const a = <p>\nWORDS\n<b>WORDS\n</p>;\nb(); WORDS\n",
		"const a = <p WORDS></p;\n",
		"const a = (<p>WORDS</p>\nconst b = WORDS\n",
		"function a( { WORDS\n return <p>\nWORDS\n",
	}
	check := func(page string, word string, wantsErrors bool) {
		source := strings.ReplaceAll(page, "WORDS", word)
		sourceFile := parseSourceForTestAs(test, source, core.ScriptKindTSX)
		if hasErrors := len(sourceFile.Diagnostics()) > 0; hasErrors != wantsErrors {
			test.Errorf("%q has syntax errors: %t, want %t", source, hasErrors, wantsErrors)
		}
		end := 0
		for _, comment := range All(sourceFile) {
			if comment.Range.Pos() < end {
				test.Errorf("%q: the comment %q starts before the one above it ends", source, comment.Text)
			}
			end = comment.Range.End()
		}
	}
	for _, word := range words {
		for _, page := range pages {
			check(page, word, false)
		}
		for _, page := range broken {
			check(page, word, true)
		}
	}
}

// Both finders read a comment alike, its kind and its lines with it, whether or not its file may hold JSX.
func TestBothFindersReadACommentAlike(test *testing.T) {
	test.Parallel()
	source := "// one\nconst a = 1; /* two\n   lines */ // three\r\n/** four */\nfunction b() {\n    // é five\n    c(); // six\n}\n"
	want := All(parseSourceForTestAs(test, source, core.ScriptKindTS))
	if len(want) != 6 {
		test.Fatalf("%d comments, want 6", len(want))
	}
	for name, find := range finders {
		for _, kind := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX} {
			if got := find(parseSourceForTestAs(test, source, kind)); !slices.Equal(got, want) {
				test.Errorf("%s gives %+v, want %+v", name, got, want)
			}
		}
	}
}

// A file that doesn't parse can hold a comment where its tree says text: a JSX file can't hold a type assertion, so the
// rest of the file after one is taken for an element's.
func TestAllFindsACommentAfterATypeAssertionInAJsxFile(test *testing.T) {
	test.Parallel()
	sourceFile := parseSourceForTestAs(test, "const a = <T>/* one */ b;\n", core.ScriptKindTSX)
	if len(sourceFile.Diagnostics()) == 0 {
		test.Fatal("the file parses, so this proves nothing")
	}
	if got := All(sourceFile); len(got) != 1 || got[0].Text != "/* one */" {
		test.Errorf("the comments are %+v, want /* one */ alone", got)
	}
}
