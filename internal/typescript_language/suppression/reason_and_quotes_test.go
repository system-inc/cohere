package suppression

import "testing"

// TestDirectivesSplitTheReasonAndUnquoteRulesAsEsLintDoes holds two halves of the directive grammar to
// ESLint (#w2ytm3q). ESLint's `ConfigCommentParser` cuts the reason at the first whitespace, two or more
// dashes, whitespace (`/\s-{2,}\s/u`), searched in the comment's untrimmed text, and its
// `parseListConfig` trims each listed rule name and then drops one pair of matching quotes around it.
//
// cohere once cut at the first `--` anywhere and kept the quotes. The first silenced what ESLint
// reports, since `no-debugger--why` and `no-debugger --why` named `no-debugger` with a reason where
// ESLint reads a rule of that whole name, and the second was stricter, since a quoted name matched no
// rule.
//
// Every answer below is ESLint 10.8.1's, run through its Linter API with `no-debugger` on and a plugin
// rule named `p/a--b`, both reporting `debugger;`, and the reason is the justification ESLint recorded
// on the suppression. A reason is asserted only where ESLint suppressed, since only there does it
// record one.
func TestDirectivesSplitTheReasonAndUnquoteRulesAsEsLintDoes(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name string
		// source is a comment, then `debugger;` on the line debuggerLine.
		source       string
		debuggerLine int
		rule         string
		suppressed   bool
		reason       string
	}{
		// The separator.
		{"dashes glued to the rule", "/* eslint-disable no-debugger--why */\ndebugger;", 1, "no-debugger", false, ""},
		{
			"dashes glued to the reason",
			"/* eslint-disable no-debugger --why */\ndebugger;",
			1,
			"no-debugger",
			false,
			"",
		},
		{"a rule whose name holds two dashes", "/* eslint-disable p/a--b */\ndebugger;", 1, "p/a--b", true, ""},
		{
			"spaces around two dashes",
			"/* eslint-disable no-debugger -- why */\ndebugger;",
			1,
			"no-debugger",
			true,
			"why",
		},
		{"three dashes", "/* eslint-disable no-debugger --- why */\ndebugger;", 1, "no-debugger", true, "why"},
		{
			"tabs around the dashes",
			"/* eslint-disable no-debugger\t--\twhy */\ndebugger;",
			1,
			"no-debugger",
			true,
			"why",
		},
		{
			"no-break spaces around the dashes",
			"/* eslint-disable no-debugger \u00a0--\u00a0 why */\ndebugger;",
			1,
			"no-debugger",
			true,
			"why",
		},
		// U+0085 is not JavaScript whitespace, so this is one rule name that matches nothing.
		{
			"next-line characters around the dashes",
			"/* eslint-disable no-debugger\u0085--\u0085why */\ndebugger;",
			1,
			"no-debugger",
			false,
			"",
		},
		{
			"a second separator stays in the reason",
			"/* eslint-disable no-debugger -- why -- more */\ndebugger;",
			1,
			"no-debugger",
			true,
			"why -- more",
		},
		{
			"dashes then the block's closing space",
			"/* eslint-disable no-debugger -- */\ndebugger;",
			1,
			"no-debugger",
			true,
			"",
		},
		// The split searches the comment before it is trimmed, so dashes that end the comment with no
		// whitespace after them are part of the rule's name.
		{"dashes that end a block", "/* eslint-disable no-debugger --*/\ndebugger;", 1, "no-debugger", false, ""},
		{
			"dashes that end a line",
			"// eslint-disable-next-line no-debugger --\ndebugger;",
			1,
			"no-debugger",
			false,
			"",
		},
		{
			"dashes then a trailing space",
			"// eslint-disable-next-line no-debugger -- \ndebugger;",
			1,
			"no-debugger",
			true,
			"",
		},
		{"a glued reason and no rule", "// eslint-disable-next-line --why\ndebugger;", 1, "no-debugger", false, ""},
		// The quotes.
		{"double quotes", "/* eslint-disable \"no-debugger\" */\ndebugger;", 1, "no-debugger", true, ""},
		{"single quotes", "/* eslint-disable 'no-debugger' */\ndebugger;", 1, "no-debugger", true, ""},
		{"quotes around two dashes", "/* eslint-disable \"p/a--b\" */\ndebugger;", 1, "p/a--b", true, ""},
		{"double then single", "/* eslint-disable \"no-debugger' */\ndebugger;", 1, "no-debugger", false, ""},
		{"single then double", "/* eslint-disable 'no-debugger\" */\ndebugger;", 1, "no-debugger", false, ""},
		{"an opening quote alone", "/* eslint-disable \"no-debugger */\ndebugger;", 1, "no-debugger", false, ""},
		// The name is trimmed before the quotes come off and not after, so the spaces stay in it.
		{"spaces inside the quotes", "/* eslint-disable \" no-debugger \" */\ndebugger;", 1, "no-debugger", false, ""},
		// An empty name is dropped, which leaves none, and a directive naming none is a blanket.
		{"empty quotes", "/* eslint-disable \"\" */\ndebugger;", 1, "no-debugger", true, ""},
		{
			"a quoted name in a list, with a reason",
			"/* eslint-disable no-console, \"no-debugger\" -- why */\ndebugger;",
			1,
			"no-debugger",
			true,
			"why",
		},
		{
			"quotes on a next-line directive",
			"// eslint-disable-next-line 'no-debugger' -- why\ndebugger;",
			1,
			"no-debugger",
			true,
			"why",
		},
		{
			"quotes on a same-line directive",
			"debugger; // eslint-disable-line \"no-debugger\"",
			0,
			"no-debugger",
			true,
			"",
		},
		{
			"quotes in the reason stay",
			"/* eslint-disable \"no-debugger\" --- \"why\" */\ndebugger;",
			1,
			"no-debugger",
			true,
			"\"why\"",
		},
		// An enable that ESLint reads closes the block, so the `debugger;` after it is reported.
		{
			"quotes on an enable",
			"/* eslint-disable no-debugger */\n/* eslint-enable \"no-debugger\" */\ndebugger;",
			2,
			"no-debugger",
			false,
			"",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			index := buildText(testCase.source)
			finding := findingAt(offsetOfLine(testCase.source, testCase.debuggerLine))
			suppressedBy := index.SuppressedBy(testCase.rule, finding)
			if (suppressedBy >= 0) != testCase.suppressed {
				test.Fatalf("suppressed = %v, ESLint says %v", suppressedBy >= 0, testCase.suppressed)
			}
			if suppressedBy < 0 {
				return
			}
			if got := index.Directives()[suppressedBy].Reason; got != testCase.reason {
				test.Errorf("reason = %q, ESLint says %q", got, testCase.reason)
			}
		})
	}
}
