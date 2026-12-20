package yaml

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/format/yaml/unist"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// formatFixtures reach the printer's branches: every node type, comments in every slot they attach to,
// flow collections that break, each block scalar header, the quote choices, prettier-ignore, document
// markers and directives. Each is formatted by the port, the Go parser and the printer, and compared with
// what the embedded Prettier printed for it, under every option set below.
var formatFixtures = []string{
	// Empty and trivial files.
	"",
	"\n",
	"\n\n\n",
	"a",
	"a\n",
	"  a  \n",
	"# c",
	"# c\n",
	"#",
	"---",
	"---\n",
	"...",
	"...\n",

	// Plain scalars, single and multi-line, and their whitespace.
	"a b  c",
	"a:    b",
	"a: b   c  ",
	"a: b\tc",
	"a:\n  b\n  c",
	"a: b\n  c\n\n  d",
	"a: b\n\n\n  c",
	"- a\n  b",
	"a\n b\n  c",
	"a: 'x'\nb: c\n",
	"a: é\nb: 🍐 x\nc: 中文 中文",
	"a: \u00a0b",
	"key: value # c",
	"a: b\n   c   \n   d",
	"a: 1\nb: 2.5\nc: true\nd: null\ne: ~",
	"a: -1\nb: .inf",

	// Quotes: which quote, escapes, embedded quotes, and multi-line quoted scalars.
	`"a"`,
	`'a'`,
	`a: "b"`,
	`a: 'b'`,
	`"a'b"`,
	`'a"b'`,
	`"a\"b"`,
	`'a''b'`,
	`"a\nb"`,
	`'a\b'`,
	`"a\"b'c"`,
	`'a''b"c'`,
	`"a\\"`,
	`"\""`,
	`"\\\""`,
	`''''`,
	`""`,
	`''`,
	"\"a\n  b\"",
	"'a\n\n  b'",
	"\"a \\\n  b\"",
	"a: \"multi\n  line  \n  text\"",
	"- 'x''y'\n- \"x'y\"",
	`"a\tb"`,
	`"\u263A"`,

	// Block scalars: style, chomping, explicit indentation, indicator comments, trailing lines.
	"a: |\n  x\n  y\n",
	"a: >\n  x\n  y\n",
	"a: |-\n  x\n",
	"a: |+\n  x\n",
	"a: >-\n  x\n",
	"a: >+\n  x\n\n",
	"a: |2\n   x\n  y\n",
	"a: |1\n  x\n",
	"a: >2-\n   x\n",
	"a: |+\n  x\n\nb: c",
	"a: |\n  x\n\n\nb: c",
	"a: |\n  x\n\n\n",
	"a: | # c\n  x\n",
	"a: >- # c\n  x\n  y",
	"|\n  x\n",
	">\n  x\n\n  y\n",
	"- |\n  x\n- y",
	"a:\n  b: |2\n     x\n    y",
	"a: >\n  a\n    b\n  c\n",
	"a: |\nb: c",
	"a: |\n",
	"a: >\n\n  x\n",
	"a: |+\n  x\n\n\n",
	"- |+\n  x\n\n",
	"a:\n  - |-\n    x\n  - >+\n    y\n\nb: c",
	"a: |\n  x  \n  y\t\n",
	"a: >\n  x\n\n\n  y\n",
	"a: |\n    x\n  y\n",
	"a: >\n  é 🍐\n  中文\n",
	"--- |\n  x\n",
	"--- >-\n  x\n...\n",
	"a: |\n  x\n# c\n",
	"a: |\n  x\n\n# c\n",
	"a: |+\n  x\n# c\n",
	"- >\n  long folded text that goes on and on\n  and on\n",

	// Anchors, aliases, tags.
	"a: &x 1\nb: *x",
	"*x : a",
	"&a a: b",
	"!!str a",
	"!t &a b",
	"&a !t b",
	"!!map\na: b",
	"&a\n- b",
	"a: !!seq\n- b",
	"a: &x\n  b: c",
	"a: !t\n  - b",
	"--- !t\na: b",
	"!!set\n? a\n? b",
	"? a\n? b",
	"a: !!str",
	"a: &x",
	"- !t\n- &a\n- *a",
	"a: !<tag:x> b",
	"a: !local b",
	"[*a, &b c, !t d]",
	"{*a : b, &c d: e}",
	"a: !t # c\n  b",
	"a: &x # c\n  # d\n  b: c",
	"!t\n# c\nb",

	// Comments in every slot: leading, trailing, middle, end, head, indicator, document.
	"# c\na: b",
	"a: b # c",
	"a: # c\n  b",
	"a:\n  # c\n  b",
	"a:\n  - b\n  # c\n",
	"a:\n  b: c\n  # d",
	"a: b\n# c",
	"a: b\n\n# c",
	"a:\n  b: c\n\n# d",
	"# c\n---\na: b",
	"--- # c\na",
	"a\n... # c",
	"a: b\n# c\nd: e",
	"a: b\n\n\nc: d",
	"- a # c\n- b",
	"- # c\n  a",
	"- # c",
	"a: # c",
	"? a # c\n: b",
	"? a\n# c\n: b",
	"a: # c\n  - b",
	"a:\n  - b # c\n  - c",
	"- a\n  # c\n- b",
	"- - a\n  # c\n- b",
	"a:\n  b:\n    c: d\n    # e\n  # f\n# g",
	"# a\n\n# b\n\nc: d",
	"a: b # c\n# d",
	"a: [b] # c",
	"a: {b: c} # d",
	"a:\n  # b\n\n  # c\n  d: e",
	"%YAML 1.2 # c\n---\na",
	"# c\n%YAML 1.2\n---\na",
	"a:\n- b\n# c\n\n# d",
	"a: b\n  # c",
	"? # c\n  a\n: b",
	"key: # c\n  value",
	"a: !t # c\n  - b",

	// prettier-ignore.
	"# prettier-ignore\na:   [1,   2]\nb:   [1,  2]",
	"a:\n  # prettier-ignore\n  b:   {c:   d}\n  e:   {f:   g}",
	"# prettier-ignore\n---\na:   [b,   c]",
	"- # prettier-ignore\n  a:   [b,   c]",
	"#  prettier-ignore  \nkey  :  value",
	"# prettier-ignore\na: |\n    x   \n",
	"a: 1\n# prettier-ignore\nb:    [1,   2]   \n\nc:   3",

	// Flow collections: empty, nested, long enough to break, comments and empty lines inside.
	"[a, b, c]",
	"{a: 1, b: 2}",
	"[]",
	"{}",
	"[ ]",
	"{ }",
	"a: []",
	"a: {}",
	"[a, b, ]",
	"{a, b}",
	"{a: }",
	"[a: b]",
	"{? a}",
	"{: b}",
	"[? a : b]",
	"[a: b, c: d]",
	"{a: [1, 2], b: {c: d}}",
	"[[a], [b, [c]]]",
	"[{a: b}, {c: d}]",
	"[\n  a,\n\n  b\n]",
	"[\n  a\n  # c\n]",
	"{\n  a: b,\n  # c\n}",
	"[a, # c\n b]",
	"{a: 1, # c\n b: 2}",
	"a: [] # c",
	"[a\n b]",
	"{a: b\n c}",
	"[\"a\", 'b']",
	"key: [aaaaaaaa, bbbbbbbbb, cccccccccc, dddddddddd, eeeeeeeeee, ffffffffff, gggggggggg, hhhhhhhhhh, iiiiiiiiii, jjjjjjjjjj]",
	"key: {aaaaaaaa: 1, bbbbbbbbb: 2, cccccccccc: 3, dddddddddd: 4, eeeeeeeeee: 5, ffffffffff: 6, gggggggggg: 7, hh: 8}",
	"- [aaaaaaaa, bbbbbbbbb, cccccccccc, dddddddddd, eeeeeeeeee]\n- {a: [bbbbbbbbbbbbbbbbbb, cccccccccccccccccc]}",
	"[a, b]: c",
	"{a: b}: c",
	"? [a, b]\n: c",
	"a: [b,\n\n  c, d]",
	"{a: b, c: }",
	"{a, b: c, }",
	"[a, {b: c}, ]",
	"a: {\n}",
	"a: [\n  # c\n]",
	"a: {\n  # c\n}",
	"a: { } # c\n",
	"{a: [b]}: c",
	"[,]",

	// Mapping items: explicit and implicit keys, empty keys and values, long keys.
	"? a\n: b",
	"? - a\n: b",
	"? |\n  a\n: b",
	"? a\n",
	": b",
	"? \n: ",
	":",
	"? a\n  b\n: c",
	"? !t a\n: b",
	"a:\n  # c\n  b",
	"a: !!map\n  b: c",
	"a: &x\n  - b",
	"a:\n  b:\n    c:\n      d: e",
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa: b",
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:\n  - b",
	"\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\": b",
	"a: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	"a: bbbbbbbbbbbbbbbbbbbbbbbbbbb cccccccccccccccccccccccccc dddddddddddddddddddddddddddddd eeeeeeeeeeeeeeeeeeee fffffffffffff",
	"a: \"bbbbbbbbbbbbbbbbbbbbbbbbbbb cccccccccccccccccccccccccc dddddddddddddddddddddddd eeeeeeeeeeeeeeeeeeee fffffffffffff\"",
	"a: b\n  c",
	"a b: c",
	"a:b: c",
	"a:\n  b",
	"a:\n\n  b",
	"a: \n  - b\n  - c",
	"a:\n- b\n- c",
	"a:\n  -\n  - b",
	"? a\n: - b\n  - c",
	"? a\n: |\n  b",
	"*a :",
	"*a : b",
	"? *a\n: b",
	"&a a:",
	"{*a : b}",
	"a: [b]\nc: {d: e}",
	"? a\n: b\n? c\n: d",
	"a: &x b\nc: *x\n",
	"!!set\n? aaaaaaaa\n? b",
	"? \"a\n  b\"\n: c",
	"'a\n  b': c",

	// Sequences.
	"- a\n- b",
	"- - a\n  - b",
	"- a: b\n  c: d",
	"-\n  a",
	"- ",
	"-",
	"- - - a",
	"- a\n\n- b",
	"- a\n\n\n- b",
	"-   a\n-   b",
	"- [a]\n- {b: c}",
	"- ? a\n  : b",
	"- &a\n  - b",
	"- !t\n  a: b",
	"a:\n  - b\n  -\n    - c",

	// Documents, markers and directives.
	"---\na\n---\nb",
	"a\n...\n---\nb",
	"%YAML 1.2\n---\na",
	"%TAG ! tag:x,2000:\n---\n!a b",
	"---\n---",
	"--- a",
	"a\n--- # c\nb",
	"a\n...\n# c\n---\nb",
	"%YAML 1.2\n---\na\n...\n%YAML 1.2\n---\nb",
	"a\n...\n",
	"---\na\n...\n",
	"--- # c\n",
	"---\n# c\n",
	"a\n---\n",
	"---\n...\n---\n...\n",
	"# c\n---\n# d\n...",
	"%FOO bar baz\n---\na",
	"---\n- a\n---\n- b\n...\n",
	"a\n---\n\n\nb",
	"--- !!map\na: b\n--- !!seq\n- c",

	// Edges: an empty last flow item, end comments on a value, end comments after an empty line, a
	// document's own trailing comment, blank and whitespace-only block scalars, tabs inside folded text.
	"{a: 1, : }",
	"[a, : ]",
	"{ : }",
	"[ : ]",
	"{a, :}",
	"a: []\n  # c",
	"a: {}\n  # c\n",
	"a:\n  # c",
	"a: b\n  # c\nd: e",
	"a:\n  - b\n\n  # c",
	"a:\n  b: c\n\n  # d\ne: f",
	"- a\n\n  # c\n- b",
	"a: b\n... # c\n---\nc",
	"a\n... # c\n",
	"--- a\n... # c\n--- b",
	"a: |\n  \n\nb: c",
	"a: |\n   \n",
	"a: >\n\n\n",
	"- |\n\n- b",
	"a: >\n  x\t y\n",
	"a: >\n  x\t y\n  z\n",
	"a: |\n  x\n\n\n\nb: c",
	"- |\n  x\n\n\n- y",
	"a:\n  b: |\n    x\n\n\n  c: d",
	"a: [] # c\n  # d",
	"a: !t []\n  # c",
	"? a\n  b\n: # c",
	"\"a\n  b\": # c",

	// Line endings, byte order marks, tabs, non-ASCII and astral characters.
	"a: b\r\nc: d\r\n",
	"a: |\r\n  x\r\n  y\r\n",
	"\ufeffa: b\n",
	"a: b\rc: d",
	"a:\tb",
	"- é\n- 中文\n- 🍐🍐",
	"\"é 🍐\": '中'",
	"a: \"\u2028\"",
	"a: |\n  🍐 x\n  中\n",
	"a: >\n  aaaa bbbb 中文 cccc 🍐 dddd eeee ffff gggg hhhh\n",
}

// formatVariants are the option sets every fixture runs under: our defaults (tabWidth 4, single quotes,
// printWidth 120), narrow (printWidth 40, tabWidth 2, double quotes), tabs, and the less common
// settings the printer reads (no bracket spacing, no trailing comma, CRLF).
var formatVariants = func() []format_options.Options {
	defaults := format_testing.StandardForPrinterTests()
	narrow := format_testing.StandardForPrinterTests()
	narrow.PrintWidth, narrow.TabWidth, narrow.SingleQuote = 40, 2, false
	tabs := format_testing.StandardForPrinterTests()
	tabs.UseTabs, tabs.SingleQuote, tabs.PrintWidth, tabs.EndOfLine = true, false, 40, "cr"
	other := format_testing.StandardForPrinterTests()
	other.PrintWidth, other.BracketSpacing, other.TrailingComma, other.EndOfLine = 40, false, "none", "crlf"
	return []format_options.Options{defaults, narrow, tabs, other}
}()

// normalizeInput is what Prettier's core does to a file before parsing: remove a byte order mark and
// normalize line endings to \n.
func normalizeInput(text string) (string, bool) {
	hasByteOrderMark := strings.HasPrefix(text, "\ufeff")
	withoutByteOrderMark := strings.TrimPrefix(text, "\ufeff")
	normalized := strings.ReplaceAll(strings.ReplaceAll(withoutByteOrderMark, "\r\n", "\n"), "\r", "\n")
	return normalized, hasByteOrderMark
}

// formatFullStack is Format as native.Formatter calls it: the byte order mark removed and line endings
// normalized before, the mark restored after.
func formatFullStack(
	fileName string,
	input string,
	options format_options.Options,
	proseWrap string,
	textToDoc printing.TextToDoc,
) (string, error) {
	text, hasByteOrderMark := normalizeInput(input)
	formatted, formatWithProseWrapError := formatWithProseWrap(fileName, text, options, proseWrap, textToDoc)
	if formatWithProseWrapError != nil {
		return "", formatWithProseWrapError
	}
	if hasByteOrderMark {
		formatted = "\ufeff" + formatted
	}
	return formatted, nil
}

// parseFixture is the tree Format prints for text: the Go parser's, with root.comments deleted as
// parser-yaml.js deletes them.
func parseFixture(test testing.TB, text string) *unist.Node {
	test.Helper()
	root, parseError := parse(text, nil)
	if parseError != nil {
		test.Fatal(parseError)
	}
	return root
}

// formatFixturesKeptByTheFork are the fixtures whose fork answer keeps a node as written after a prettier-ignore,
// which cohere reads as an ordinary comment and so formats (#ft27ahs): each is compared, under every variant, with
// the fork's answer with the nodes named here put as ours prints them (oracle_testing.Answer.WithKeptNodesFormatted),
// and everything else must match it byte for byte. The fork keeps a mapping's entries from the one after the
// comment to the mapping's end, so a kept text may hold more than one entry.
var formatFixturesKeptByTheFork = map[string]func(options format_options.Options) []oracle_testing.KeptNode{
	"# prettier-ignore\na:   [1,   2]\nb:   [1,  2]": func(options format_options.Options) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{{
			Kept:      withEndOfLine("a:   [1,   2]\nb:   [1,  2]", options),
			Formatted: withEndOfLine("a: [1, 2]\nb: [1, 2]", options),
		}}
	},
	"a:\n  # prettier-ignore\n  b:   {c:   d}\n  e:   {f:   g}": func(
		options format_options.Options,
	) []oracle_testing.KeptNode {
		braces := func(inside string) string {
			if options.BracketSpacing {
				return "{ " + inside + " }"
			}
			return "{" + inside + "}"
		}
		return []oracle_testing.KeptNode{{
			Kept: withEndOfLine("b:   {c:   d}\n  e:   {f:   g}", options),
			Formatted: withEndOfLine(
				"b: "+braces("c: d")+"\n"+strings.Repeat(" ", options.TabWidth)+"e: "+braces("f: g"),
				options,
			),
		}}
	},
	"# prettier-ignore\n---\na:   [b,   c]": func(format_options.Options) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{{Kept: "a:   [b,   c]", Formatted: "a: [b, c]"}}
	},
	"- # prettier-ignore\n  a:   [b,   c]": func(format_options.Options) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{{Kept: "a:   [b,   c]", Formatted: "a: [b, c]"}}
	},
	"#  prettier-ignore  \nkey  :  value": func(format_options.Options) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{{Kept: "key  :  value", Formatted: "key: value"}}
	},
	// The fork kept the block scalar's lines indented as written, which under a tab width of four is also how ours
	// indents them.
	"# prettier-ignore\na: |\n    x   \n": func(options format_options.Options) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{{
			Kept:      withEndOfLine("a: |\n    x", options),
			Formatted: withEndOfLine("a: |\n"+strings.Repeat(" ", options.TabWidth)+"x", options),
		}}
	},
	"a: 1\n# prettier-ignore\nb:    [1,   2]   \n\nc:   3": func(format_options.Options) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{{Kept: "b:    [1,   2]", Formatted: "b: [1, 2]"}}
	},
}

// keptFixturesTheForkRewritesAgain are the fixtures of formatFixturesKeptByTheFork whose fork output the fork
// rewrites on a second pass, recorded beside the first in <test>SecondPass.json for the fork's own first output. The
// fork keeps the entries after the comment with the indentation of their source while the comment takes the new one,
// so under a tab width other than the source's they no longer start at one column with the entry before them and
// the output does not parse; under the source's own it keeps them again. Ours formats those entries and formats to
// itself (#ft27ahs), and each is held to that (keptSecondPass).
var keptFixturesTheForkRewritesAgain = map[string]bool{
	"a:\n  # prettier-ignore\n  b:   {c:   d}\n  e:   {f:   g}": true,
}

// keptSecondPass is what is wrong with ours, the port's output for a fixture of keptFixturesTheForkRewritesAgain,
// formatted again under options, or "" when nothing is: ours formats to itself, and the fork's second pass of its
// own first output, forkSecondPass, is a refusal, or with nodes put as ours prints them (KeptNode), ours.
func keptSecondPass(
	forkSecondPass oracle_testing.Answer,
	ours string,
	options format_options.Options,
	nodes []oracle_testing.KeptNode,
) string {
	again, againError := formatFullStack("fixture.yaml", ours, options, "preserve", nil)
	if againError != nil || again != ours {
		return fmt.Sprintf("formatted again (%v): %s", againError, differential.FirstDifference(ours, again))
	}
	if forkSecondPass.Refused() {
		return ""
	}
	withKeptNodesFormatted, keptError := forkSecondPass.WithKeptNodesFormatted(nodes)
	if keptError != nil {
		return fmt.Sprintf("the fork's second pass %v", keptError)
	}
	if !withKeptNodesFormatted.Is(ours) {
		return "the fork's second pass, its kept nodes as ours prints them, is not ours: " +
			withKeptNodesFormatted.Against(ours)
	}
	return ""
}

// withEndOfLine is text with each line break written as options' endOfLine, as Format writes every line break.
func withEndOfLine(text string, options format_options.Options) string {
	switch options.EndOfLine {
	case "crlf":
		return strings.ReplaceAll(text, "\n", "\r\n")
	case "cr":
		return strings.ReplaceAll(text, "\n", "\r")
	}
	return text
}

// unsettledFixtures are the inputs whose fork output the fork itself rewrites, so Format, which prints as the fork
// does, rewrites it on a second pass too. Their second pass is held to the fork's own, recorded beside the first in
// <test>SecondPass.json, so a change to it in either direction fails, settling included. One whose recorded
// second pass settles everywhere fails too, so the list only shrinks.
var unsettledFixtures = map[string]bool{
	// The mapping is indented anew but the block scalar keeps its indentation indicator, so its text no longer sits
	// where `|2` says and the output does not parse.
	"a:\n  b: |2\n     x\n    y": true,
	// A comment alone in an empty flow sequence prints after a lone comma, which does not parse.
	"a: [\n  # c\n]": true,
	// A comment alone in an empty flow mapping prints after a lone comma, which does not parse.
	"a: {\n  # c\n}": true,
	// The yaml-test-suite's M5DY, Spec Example 2.11: the second key, a flow sequence, drops its `?` and prints as an
	// implicit key on the line after the first pair's explicit `?` and `:`, which the fork's parser refuses on a second
	// pass ("Map comment with trailing content" at 5:1).
	"? - Detroit Tigers\n  - Chicago cubs\n:\n  - 2001-07-23\n\n" +
		"? [ New York Yankees,\n    Atlanta Braves ]\n: [ 2001-07-02, 2001-08-12,\n    2001-08-14 ]\n": true,
}

// secondPass is what is wrong with expected, the fork's output for input, which the port's agreed with,
// formatted again under options and proseWrap, or "" when nothing is: formatted output formats to itself, or every
// run rewrites what the last one wrote. An input in unsettledList is held instead to the fork's own second pass,
// which forkAgain answers from its recording: the same text, or a refusal on both sides, Format's a syntax error.
// unsettledAsListed says the fork's second pass did not settle.
func secondPass(
	unsettledList map[string]bool,
	input string,
	expected string,
	options format_options.Options,
	proseWrap string,
	forkAgain func() oracle_testing.Answer,
) (wrong string, unsettledAsListed bool) {
	again, againError := formatFullStack("fixture.yaml", expected, options, proseWrap, nil)
	if !unsettledList[input] {
		if againError != nil || again != expected {
			return fmt.Sprintf("formatted again (%v): %s", againError, differential.FirstDifference(expected, again)),
				false
		}
		return "", false
	}
	want := forkAgain()
	unsettledAsListed = !want.Is(expected)
	switch {
	case want.Refused() && againError != nil:
		if !printing.IsSyntax(againError) {
			return fmt.Sprintf("formatted again, refused as the fork refuses it, but not as syntax: %v", againError),
				unsettledAsListed
		}
	case (againError != nil) != want.Refused() || againError == nil && !want.Is(again):
		return fmt.Sprintf("formatted again (%v), not as the fork formats it again: %s", againError,
			want.Against(again)), unsettledAsListed
	}
	return "", unsettledAsListed
}

// requireUnsettled fails for each input of unsettledList the comparison asked about whose recorded second pass in
// the fork settled every time, so a fix upstream shrinks the list rather than leaving an entry that no longer holds.
func requireUnsettled(test *testing.T, unsettledList map[string]bool, inputs []string, unsettled map[string]bool) {
	test.Helper()
	// Only a clean run judges the list: an input whose first pass differed never reached its second.
	if test.Failed() {
		return
	}
	for _, input := range inputs {
		if unsettledList[input] && !unsettled[input] {
			test.Errorf("the fork formats %q to itself on a second pass, so take it out of the unsettled list", input)
		}
	}
}

// compareFormat formats every input with Prettier and with the port, Format from the text, under each of
// variants, and reports each difference. Where Prettier fails, Format must fail too, with an error
// printing.IsSyntax recognizes. Prettier's answers are golden's, recorded (see oracle_testing) so no JavaScript
// runs here, and its second passes forkAgainGolden's; a test that compares in subtests opens both once and
// shares them, so each golden is held to every answer across all of them.
func compareFormat(
	test *testing.T,
	golden *oracle_testing.Golden,
	forkAgainGolden *oracle_testing.Golden,
	variants []format_options.Options,
	inputs []string,
) int {
	test.Helper()
	failures, compared, oracleFailures := 0, 0, 0
	unsettled := map[string]bool{}
	for variantIndex, options := range variants {
		formatter := golden.Formatter(options)
		forkAgain := forkAgainGolden.Formatter(options)
		for _, input := range inputs {
			expected := formatter.Format("fixture.yaml", input)
			fullStack, fullStackError := formatFullStack("fixture.yaml", input, options, "preserve", nil)
			if expected.Refused() {
				// Prettier cannot format it; Format must refuse it too.
				oracleFailures++
				if fullStackError == nil || !printing.IsSyntax(fullStackError) {
					failures++
					test.Errorf(
						"variant %d, %q: the oracle failed (%v) but Format gave %q, %v",
						variantIndex,
						input,
						expected,
						fullStack,
						fullStackError,
					)
				}
				continue
			}
			compared++
			// The fork's first output, which its second pass was recorded for.
			recordedFor := expected.Output
			if keptNodes, isKept := formatFixturesKeptByTheFork[input]; isKept {
				var keptError error
				if expected, keptError = expected.WithKeptNodesFormatted(keptNodes(options)); keptError != nil {
					failures++
					test.Errorf("variant %d, %q: %v", variantIndex, input, keptError)
					continue
				}
			}
			if fullStackError != nil {
				failures++
				test.Errorf("variant %d, %q: Format: %v", variantIndex, input, fullStackError)
			} else if !expected.Is(fullStack) {
				failures++
				test.Errorf("variant %d, %q: Format: %s", variantIndex, input, expected.Against(fullStack))
			} else if keptFixturesTheForkRewritesAgain[input] {
				forkSecondPass := forkAgain.Format("fixture.yaml", *recordedFor)
				keptNodes := formatFixturesKeptByTheFork[input](options)
				if wrong := keptSecondPass(forkSecondPass, fullStack, options, keptNodes); wrong != "" {
					failures++
					test.Errorf("variant %d, %q: %s", variantIndex, input, wrong)
				}
			} else if wrong, unsettledAsListed := secondPass(
				unsettledFixtures,
				input,
				fullStack,
				options,
				"preserve",
				func() oracle_testing.Answer { return forkAgain.Format("fixture.yaml", *recordedFor) },
			); wrong != "" {
				failures++
				test.Errorf("variant %d, %q: %s", variantIndex, input, wrong)
			} else if unsettledAsListed {
				unsettled[input] = true
			}
		}
	}
	requireUnsettled(test, unsettledFixtures, inputs, unsettled)
	test.Logf(
		"%d comparisons over %d fixtures and %d option sets: %d differ; %d oracle failures (syntax errors)",
		compared,
		len(inputs),
		len(variants),
		failures,
		oracleFailures,
	)
	return failures
}

func TestFormatFixturesMatchOracle(test *testing.T) {
	test.Parallel()
	compareFormat(test, oracle_testing.Open(test, test.Name()), oracle_testing.Open(test, test.Name()+"SecondPass"),
		formatVariants, formatFixtures)
}

// TestFormatOracleCanFail proves the comparison sees a difference: the port's output for one input
// against the oracle's for another, while its output for the same input agrees.
func TestFormatOracleCanFail(test *testing.T) {
	test.Parallel()
	formatter := oracle_testing.Open(test, test.Name()).Formatter(format_testing.StandardForPrinterTests())
	expected := formatter.Format("fixture.yaml", "a: [b]")
	if expected.Refused() {
		test.Fatalf("the oracle failed: %v", expected)
	}
	text := "a: [b, c]"
	actual, printError := Print(parseFixture(test, text), text, format_testing.StandardForPrinterTests(), nil)
	if printError != nil {
		test.Fatal(printError)
	}
	if expected.Is(actual) {
		test.Fatalf("the comparison found no difference: both printed %q", actual)
	}
	same, sameError := Print(parseFixture(test, "a: [b]"), "a: [b]", format_testing.StandardForPrinterTests(), nil)
	if sameError != nil || !expected.Is(same) {
		test.Fatalf("the comparison refused the port's output for the same input (%v): %s", sameError,
			expected.Against(same))
	}
}

// TestPrintDocLeavesTheTrailingHardline checks the embedding contract: PrintDoc's doc ends in the
// hardline that upstream's textToDoc strips, and the caller strips it.
func TestPrintDocLeavesTheTrailingHardline(test *testing.T) {
	test.Parallel()
	text := "a: b\n"
	document, printDocError := PrintDoc(parseFixture(test, text), text, format_testing.StandardForPrinterTests(), nil)
	if printDocError != nil {
		test.Fatal(printDocError)
	}
	printed := docString(document)
	if printed != "a: b\n" {
		test.Fatalf("PrintDoc laid out is %q", printed)
	}
	if stripped := docString(stripTrailingHardline(document)); stripped != "a: b" {
		test.Fatalf("stripped, it is %q", stripped)
	}
	if strings.Contains(printed, "\r") {
		test.Fatal("a doc has no line endings of its own")
	}
}

// suiteDirectory holds the yaml-test-suite's cases, recorded from the package in the Prettier fork's
// node_modules (see package recorded), with the suite's MIT notices beside them: the 69 of its 402 that mutants
// planted across the three parsers and the printer need (#fje72wc), and M5DY, which unsettledFixtures names.
var suiteDirectory = filepath.Join("testdata", "yaml_test_suite")

// suiteInputs is every input of one part of the yaml-test-suite (cases_<n>.json), and each case's canonical
// form (canonical_<n>.json).
func suiteInputs(test *testing.T, cases string, part int) []string {
	test.Helper()
	read, _ := readInputs(test, cases, filepath.Join(suiteDirectory, fmt.Sprintf("canonical_%d.json", part)))
	inputs := make([]string, len(read))
	for index, input := range read {
		inputs[index] = input.Text
	}
	return inputs
}

// TestYamlTestSuiteMatchesOracle runs the suite through both sides under our default options. Inputs the
// oracle cannot format (the suite's error cases) must fail in the parser too. Each of the suite's parts
// is a subtest, and all of them read the one golden.
//
// The default alone, because the suite's breadth is its YAML, not its options: run under all four option
// sets, the other three caught only planted mutants in how the printer reads an option (end of line, bracket
// spacing, trailing comma, tab width), and the format fixtures under those sets caught every one (#1mcvp3r).
func TestYamlTestSuiteMatchesOracle(test *testing.T) {
	test.Parallel()
	parts, partsError := recorded.Parts(suiteDirectory, "cases_")
	if partsError != nil {
		test.Fatal(partsError)
	}
	golden := oracle_testing.Open(test, test.Name())
	forkAgainGolden := oracle_testing.Open(test, test.Name()+"SecondPass")
	for index, cases := range parts {
		test.Run(fmt.Sprintf("part_%d", index+1), func(test *testing.T) {
			test.Parallel()
			compareFormat(test, golden, forkAgainGolden, formatVariants[:1], suiteInputs(test, cases, index+1))
		})
	}
}
