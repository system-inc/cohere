package javascript

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// lineCommentPairs are texts whose two line comments wait for the same line end, and what each formats to (#decpwp5).
// The fork writes each pair as one comment, the second no longer a comment of its own.
var lineCommentPairs = []struct {
	input  string
	output string
}{
	{input: "export const a = <b>one</b // note\n>; // cohere-disable-line x\n",
		output: "export const a = <b>one</b>; // note\n// cohere-disable-line x\n"},
	{input: "export const a = <a. // note\n// cohere-disable-next-line x\nb>one</a.b>;\n",
		output: "export const a = (\n    <a. // note\n    // cohere-disable-next-line x\n    b\n    >\n        one\n    </a.b>\n);\n"},
	{input: "const a // one\n= b + c; // two\nd;\n", output: "const a = b + c; // one\n// two\nd;\n"},
	{input: "type A = {\n    b // one\n    : c; // two\n    d: e;\n};\n",
		output: "type A = {\n    b: c; // one\n    // two\n    d: e;\n};\n"},
	{input: "class A {\n    b // one\n    = 1; // two\n}\n",
		output: "class A {\n    b = 1; // one\n    // two\n}\n"},
	{input: "const a = (b // one\n); // two\n", output: "const a = b; // one\n// two\n"},
	// A block comment ends itself, so one ahead of a line comment shares its line.
	{input: "const a = (b /* one */\n); // two\n", output: "const a = b /* one */; // two\n"},
	// Two on one node are apart already.
	{input: "a(); // one\n// two\nb();\n", output: "a(); // one\n// two\nb();\n"},
}

func TestTwoLineCommentsNeverShareALine(test *testing.T) {
	test.Parallel()
	for _, fixture := range lineCommentPairs {
		formatted, formatError := Format("a.tsx", fixture.input, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil || formatted != fixture.output {
			test.Errorf("%q formats to\n%s(%v), want\n%s", fixture.input, formatted, formatError, fixture.output)
		}
	}
}

// lineCommentSources are code whose tokens stand apart, so a comment can stand in each gap. The elements of
// jsxTagTokens join them.
var lineCommentSources = []string{
	"a ( b , c ) ; d ( ) ;",
	"a . b . c ( d ) . e ; f ;",
	"const a = b + c ; d ;",
	"const a = { b : 1 , c : 2 } ; d ;",
	"const a = [ 1 , 2 ] ; d ;",
	"const a = ( b ) => { c ; } ; d ;",
	"const a = ( b ) => c ; d ;",
	"if ( a ) { b ; } else { c ; } d ;",
	"class A extends B { c = 1 ; d ( ) { } } e ;",
	"import { a , b } from 'c' ; d ;",
	"const a = b ? c : d ; e ;",
	"type A = { b : c ; d : e } ; let f : A ;",
	"type A = 'b' | 'c' ; d ;",
	"function a ( ) { return b ; } c ;",
	"const a = ( b ) ; c ;",
	"const a = b as c ; d ;",
	"const a = `b${ c }` ; d ;",
	"for ( const a of b ) { c ; } d ;",
	"switch ( a ) { case 1 : b ; break ; } c ;",
}

// Two line comments in any two gaps of ordinary code are the same two once it's formatted, each still a comment of its
// own, whether each ends a line of code or stands on its own.
func TestTwoLineCommentsInAnyGapsStayTwo(test *testing.T) {
	test.Parallel()
	var sources [][]string
	for _, source := range lineCommentSources {
		sources = append(sources, strings.SplitAfter(source, " "))
	}
	for _, tokens := range jsxTagTokens {
		sources = append(sources, slices.Concat([]string{"const page = "}, tokens, []string{";", " q", "(", ")", ";"}))
	}
	checked := 0
	for _, tokens := range sources {
		for first := 1; first < len(tokens); first++ {
			for second := first; second < len(tokens); second++ {
				for _, before := range []string{" ", "\n"} {
					input := strings.Join(tokens[:first], "") + before + "// one\n" +
						strings.Join(tokens[first:second], "") + before + "// two\n" +
						strings.Join(tokens[second:], "")
					if !slices.Equal(commentWords(input), []string{"one", "two"}) {
						// No place for a comment.
						continue
					}
					formatted, formatError := Format("a.tsx", input, format_testing.StandardForPrinterTests(), nil)
					said := commentWords(formatted)
					// A comment may move past another where it is attached to code further on.
					slices.Sort(said)
					if formatError != nil || !slices.Equal(said, []string{"one", "two"}) {
						test.Errorf("%q formats to\n%s(%v), whose comments say %q", input, formatted, formatError, said)
					}
					checked++
				}
			}
		}
	}
	if checked < 4000 {
		test.Errorf("only %d rows held two comments, so the gaps are no longer being cut", checked)
	}
}

// commentWords is what each comment of a text says, in order, or nothing for a text that doesn't parse.
func commentWords(text string) []string {
	_, comments, _, parseError := estree.ParseTypeScriptFrom("a.tsx", text, nil, nil)
	if parseError != nil {
		return nil
	}
	var words []string
	for _, comment := range comments {
		words = append(words, strings.TrimSpace(comment.String("value")))
	}
	return words
}
