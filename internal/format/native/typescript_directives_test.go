package native

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// freedDirectives are texts whose formatting would bring a TypeScript directive to code a line in between keeps it from
// (#p7p4dwt), and where that directive is. Prettier formats every one, and the type error in the first five is hidden.
var freedDirectives = []struct {
	name      string
	source    string
	directive string
	line      int
	column    int
}{
	{"a no-break space before a line comment", "// @ts-ignore\n\u00a0// words\nexport const a: number = 'a';\n",
		"@ts-ignore", 1, 1},
	{"a no-break space before a disable comment",
		"// @ts-ignore\n\u00a0// cohere-disable-next-line no-var -- why\nexport const a: number = 'a';\n",
		"@ts-ignore", 1, 1},
	{"a line that holds only a no-break space", "// @ts-ignore\n\u00a0\nexport const a: number = 'a';\n",
		"@ts-ignore", 1, 1},
	{"an ideographic space before a line comment",
		"// @ts-expect-error: soon\n\u3000// words\nexport const a: number = 'a';\n", "@ts-expect-error", 1, 1},
	{"the second directive of two", "// @ts-ignore\nfirst('a');\nif(a) {\n    // @ts-ignore\n    \u00a0// words\n" +
		"    second('b');\n}\n", "@ts-ignore", 4, 5},
	{"two block comments on one line of arguments",
		"first(\n    a, /* @ts-ignore */\n    /* one */ /* two */\n    b,\n);\nsecond('b');\n", "@ts-ignore", 2, 8},
	// TypeScript doesn't read a directive behind a no-break space, and formatting would write that as a plain one.
	{"a directive TypeScript doesn't read", "/**\n\u00a0* @ts-ignore */\nexport const a: number = 'a';\n",
		"@ts-ignore", 1, 1},
	{"an arrow function's parenthesis", "first(\n    // @ts-ignore\n\u00a0// words\n    (\n        // one\n" +
		"        one,\n    ) => one,\n);\n", "@ts-ignore", 2, 5},
}

func TestFormattingThatWouldBringATypeScriptDirectiveToCodeIsRefused(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	for _, fixture := range freedDirectives {
		// A byte order mark and CRLF line endings move no line, and TypeScript reads past both.
		for _, source := range []string{fixture.source, strings.ReplaceAll(fixture.source, "\n", "\r\n")} {
			formatted, formatError := formatter.Format("a.ts", source)
			var freed FreedDirectiveError
			if !errors.As(formatError, &freed) || formatted != "" {
				test.Errorf("%s: %q formats to %q (%v), want it refused", fixture.name, source, formatted, formatError)
				continue
			}
			want := FreedDirectiveError{Directive: fixture.directive, Line: fixture.line, Column: fixture.column}
			if freed != want {
				test.Errorf("%s: %q is refused for %+v, want %+v", fixture.name, source, freed, want)
			}
		}
	}
}

// keptDirectives are texts whose directives stand over after formatting what they stood over before, or nothing.
var keptDirectives = map[string]string{
	"a directive that reaches its code already":  "// @ts-ignore\n// words\n\nexport const a:number = 'a'\n",
	"a block comment that stays between":         "// @ts-ignore\n/* words */\nexport const a:number = 'a'\n",
	"a no-break space after a block comment":     "// @ts-ignore\n/* words */\u00a0\nexport const a:number = 'a'\n",
	"a no-break space under other code":          "// @ts-ignore\nfirst('a')\n\u00a0// words\nsecond('b')\n",
	"a no-break space at the end of a block":     "if(a) {\n    first('a')\n    // @ts-ignore\n\u00a0// words\n}\n",
	"a no-break space at the end of the file":    "first('a')\n// @ts-ignore\n\u00a0// words\n",
	"a string that spells one":                   "first('@ts-ignore')\n\u00a0// words\nsecond('b')\n",
	"a comment between a condition and its arms": "const a = b // @ts-ignore\n/* words */\n? 'c'\n: 'd'\n",
	"a block comment that opens a switch":        "switch(a) { // @ts-ignore\n/* words */\ncase 1:\nfirst()\n}\n",
}

func TestADirectiveThatComesToNoCodeRefusesNothing(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	for name, source := range keptDirectives {
		formatted, formatError := formatter.Format("a.ts", source)
		if formatError != nil || formatted == source {
			test.Errorf("%s: %q formats to %q (%v), want it formatted", name, source, formatted, formatError)
		}
	}
}

// directiveSources are ordinary code cut where a line may end, so a directive and a comment under it can stand in each
// gap.
var directiveSources = map[string][]string{
	"statement": {"a();", "b();", "const c = 1;"},
	"object":    {"const o = {", "a: 1,", "b: 2,", "};", "d();"},
	"class":     {"class A {", "a = 1;", "b() {", "return 1;", "}", "}"},
	"arguments": {"foo(", "a,", "b(", "c,", "),", ");", "d();"},
	"array":     {"const a = [", "1,", "{ a: 1 },", "];"},
	"if":        {"if(a) {", "b();", "}", "else if(c) {", "d();", "}", "else {", "}"},
	"cuddled":   {"if (a) {", "b();", "} else if (c) {", "d();", "} else {", "}"},
	"chain":     {"const x = a", ".b()", ".c((d) => {", "return d;", "})", ".e();"},
	"binary":    {"const x =", "a &&", "b ||", "c;"},
	"ternary":   {"const x = a", "? b", ": c;"},
	"union":     {"type A =", "| 'b'", "| 'c';", "let z: A;"},
	"interface": {"interface A {", "a: string;", "b(): void;", "}"},
	"function":  {"function f(", "a: string,", "b: number,", ") {", "return a;", "}"},
	"import":    {"import {", "a,", "b,", "} from 'c';", "a();"},
	"switch":    {"switch(a) {", "case 1:", "b();", "break;", "default:", "c();", "}"},
	"try":       {"try {", "a();", "}", "catch(e) {", "b();", "}", "finally {", "c();", "}"},
	"jsx":       {"const x = (", "<div", "a={1}", "b='c'", ">", "<b>", "{c}", "</b>", "</div>", ");"},
	"arrow":     {"const f = (", "a,", ") =>", "g(a);"},
	"decorator": {"@A", "class B {", "@C()", "d = 1;", "}"},
	"return":    {"function f() {", "return (", "a &&", "b", ");", "}"},
}

// A project never goes red over a directive with ordinary comments and plain blanks under it: in every gap of ordinary
// code, on a line of its own or at the end of one, it formats.
func TestADirectiveAboveOrdinaryCommentsRefusesNothing(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	checked, inBraces := 0, 0
	for name, lines := range directiveSources {
		for gap := range len(lines) + 1 {
			for _, input := range directivesInGap(lines, gap) {
				_, formatError := formatter.Format("a.tsx", input)
				var freed FreedDirectiveError
				if errors.As(formatError, &freed) {
					test.Errorf("%s: %q is refused: %v", name, input, formatError)
				}
				if formatError != nil {
					// No place for a comment.
					continue
				}
				checked++
				if strings.Contains(input, "{/*") {
					inBraces++
				}
			}
		}
	}
	if checked < 4000 || inBraces < 500 {
		test.Errorf("only %d rows formatted, %d of them in braces, so the gaps are no longer being cut", checked,
			inBraces)
	}
}

// directivesInGap is lines with a directive in the gap before lines[gap], each way one is written, and under it nothing
// or each kind of comment.
func directivesInGap(lines []string, gap int) []string {
	var inputs []string
	for _, directive := range []string{"// @ts-ignore", "/* @ts-expect-error */", "{/* @ts-ignore */}"} {
		for _, under := range []string{
			"", "/* w */", "/* w */ ", "// w", "\n// w\n", "\n/* w */\n", "/**\n * w\n */", "// w\n/* x */",
			"/* x */\n// w",
		} {
			if strings.HasPrefix(directive, "{") && under != "" {
				if strings.Contains(under, "//") {
					continue
				}
				under = "{" + under + "}"
			}
			var below []string
			if under != "" {
				below = append(below, under)
			}
			below = append(below, lines[gap:]...)
			inputs = append(inputs, strings.Join(slices.Concat(lines[:gap], []string{directive}, below), "\n")+"\n")
			if gap > 0 {
				trailing := lines[gap-1] + " " + directive
				inputs = append(inputs,
					strings.Join(slices.Concat(lines[:gap-1], []string{trailing}, below), "\n")+"\n")
			}
		}
	}
	return inputs
}

// needlessIgnores are format-ignore directives over code the formatter prints the same, and the TypeScript directive
// that would reach the code if one were taken out, or none.
var needlessIgnores = []struct {
	name     string
	fileName string
	source   string
	frees    string
}{
	{"right under one", "a.ts", "// @ts-ignore\n/* cohere-format-ignore: why */\nexport const a: number = 'a';\n",
		"@ts-ignore"},
	{"under one, with other lines between", "a.ts",
		"// @ts-expect-error: soon\n\n// words\n/* cohere-format-ignore: why */\n// words\nexport const a: number = 'a';\n",
		"@ts-expect-error"},
	{"a JSX child", "a.tsx", "const a = (\n    <p>\n        {/* @ts-ignore */}\n" +
		"        {/* cohere-format-ignore: why */}\n        <b c={1} />\n    </p>\n);\n", "@ts-ignore"},
	{"a JavaScript file", "a.js", "// @ts-ignore\n/* cohere-format-ignore: why */\nexport const a = b.c;\n",
		"@ts-ignore"},
	{"a reason that names a directive", "a.ts",
		"// @ts-ignore\n/* cohere-format-ignore: a @ts-ignore is above */\nexport const a: number = 'a';\n",
		"@ts-ignore"},
	{"a reason that names a directive, above another", "a.ts",
		"/* cohere-format-ignore: a @ts-ignore is below */\nexport const b = 1;\n// @ts-ignore\nexport const a: number = 'a';\n",
		""},
	{"a line comment, which TypeScript looks past already", "a.ts",
		"// @ts-ignore\n// cohere-format-ignore: why\nexport const a: number = 'a';\n", ""},
	{"another block comment still between", "a.ts",
		"// @ts-ignore\n/* words */\n/* cohere-format-ignore: why */\nexport const a: number = 'a';\n", ""},
	{"code still between", "a.ts",
		"// @ts-ignore\nexport const b = 1;\n/* cohere-format-ignore: why */\nexport const a: number = 'a';\n", ""},
	{"beside its code", "a.ts", "// @ts-ignore\n/* cohere-format-ignore: why */ export const a: number = 'a';\n", ""},
}

// `--fix` leaves a needless format-ignore that keeps a TypeScript directive from code, and its finding says which.
func TestANeedlessIgnoreThatKeepsATypeScriptDirectiveFromCodeStays(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	for _, fixture := range needlessIgnores {
		findings, findingsError := formatter.IgnoreFindings(fixture.fileName, fixture.source)
		if findingsError != nil || len(findings) != 1 || findings[0].Kind != IgnoreOverFormattedNode ||
			findings[0].Frees != fixture.frees {
			test.Errorf("%s: %q gives %+v (%v), want one needless ignore that frees %q", fixture.name, fixture.source,
				findings, findingsError, fixture.frees)
		}
		written, writeError := formatter.WithoutDeadIgnores(fixture.fileName, fixture.source)
		if stays := written == fixture.source; writeError != nil || stays != (fixture.frees != "") {
			test.Errorf("%s: %q is written as %q (%v)", fixture.name, fixture.source, written, writeError)
		}
	}
}

// One needless ignore that stays doesn't keep the next from going.
func TestANeedlessIgnoreThatStaysKeepsNoOtherFromGoing(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	stays := "// @ts-ignore\n/* cohere-format-ignore: why */\nexport const a: number = 'a';\n"
	written, writeError := formatter.WithoutDeadIgnores("a.ts",
		stays+"// cohere-format-ignore: why\nexport const b = 1;\n")
	if want := stays + "export const b = 1;\n"; writeError != nil || written != want {
		test.Errorf("written as %q (%v), want %q", written, writeError, want)
	}
}
