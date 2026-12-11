package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// controlRegexFile is where the fixtures pretend to live.
const controlRegexFile = "/repository/source/ControlRegex.ts"

// The corpus is oxc's, copied rather than rewritten.
//
// That file carries five Tester blocks, and four of them call `.test()` rather than
// `.test_and_snapshot()`. Reading only the last one, which is what a porter opening the file sees,
// imports 34 of 57 failing cases and silently drops the rest. The extractor counts the blocks first
// for exactly this reason.
//
// Only the regex-literal cases are taken here. Upstream's corpus is roughly half `new RegExp(...)`
// calls, and this port watches the literal form only; the constructor arm is a separate surface with
// its own discrimination and porting half of it silently would be worse than declining it.
func TestNoControlRegexFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a hex escape", "export const r = /\\x1f/;"},
		{"a hex escape among other characters", "export const r = /\\x1fFOO\\x00/;"},
		{"two in one pattern report once", "export const r = /FOO\\x1fFOO\\x1f/;"},
		{"inside a named group", "export const r = /(?<a>\\x1f)/;"},
		// The `u` flag is what makes this a code-point escape rather than a `\u` followed by
		// literal braces, which is the pass case directly below.
		{"a braced unicode escape under the u flag", "export const r = /\\u{1F}/u;"},
		{"the same with more flags", "export const r = /\\u{1F}/ugi;"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText),
				"noControlRegex")
		})
	}
}

// The clean cases are the whole discrimination, and the flag pair is the sharpest.
//
// `/\u{1F}/` and `/\u{1F}/u` are the same six characters and only the second reports. Without the
// flag those braces are literal, so the pattern matches a `u` repeated once, and nothing in it is a
// control character at all. A rule reading the source text for `\u` would report both.
//
// The named escapes are the other half: `\t`, `\n`, `\r`, `\f`, `\v` are all control characters by
// value and none is reported, because the rule objects to spelling a code out by number rather than
// to the code point being present.
func TestNoControlRegexStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"text that merely looks like an escape", "export const r = /x1f/;"},
		{"a braced unicode escape without the u flag", "export const r = /\\u{1F}/;"},
		{"the same with an unrelated flag", "export const r = /\\u{1F}/g;"},
		{"a space escape under the u flag", "export const r = /\\u{20}/u;"},
		{"a tab", "export const r = /\\t/;"},
		{"a newline", "export const r = /\\n/g;"},
		{"the line-ending alternatives", "export const r = /\\r\\n|\\r|\\n/;"},
		{"a form feed", "export const r = /\\f/;"},
		{"a vertical tab", "export const r = /\\v/;"},
		{"a null written as itself", "export const r = /\\0\\t\\n\\r/;"},
		{"tabs in a quantified class", "export const r = /[\\n\\t]+/g;"},
		{"a leading tab class", "export const r = /^\\t+/;"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText))
		})
	}
}

// A case written because somebody read our code rather than upstream's.
//
// Upstream batches every control character in one pattern into a single diagnostic, which is why
// its 57 failing inputs produce 34. Its corpus proves the batching only indirectly, through a
// snapshot count a porter has to go and read. This asserts it directly: three escapes, one finding.
func TestNoControlRegexReportsOncePerPattern(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test,
		rule_testing.Run(test, NoControlRegex, controlRegexFile, "export const r = /\\x01\\x02\\x03/;"),
		"noControlRegex")
}

// A control character written raw reports as upstream's does, named as upstream names it. Go's `\x1b`
// in these source texts is the byte itself, so the literal holds the raw character rather than an
// escape. Each row's escaped twin is in TestNoControlRegexFires or the silent cases below.
//
// The raw cases name a longer constant than the others because the documentation shows a rule's
// shortest case as its example, and a raw character shows on that page as nothing.
func TestNoControlRegexReportsARawControlCharacter(test *testing.T) {
	test.Parallel()

	rawSentence := func(named string) string {
		return "This regular expression holds the control character " + named + " written raw, which " +
			"reads as nothing in review. Write it as an escape, and allow that escape in allowedEscapes " +
			"if the pattern matches it on purpose."
	}
	cases := []struct {
		name       string
		sourceText string
		want       string
	}{
		{"the escape character", "export const escapeSequence = /\x1b\\[/;", rawSentence("\\x1b")},
		{"a null", "export const escapeSequence = /a\x00b/;", rawSentence("\\x00")},
		{"a unit separator in a class", "export const escapeSequence = /[\x1fa]/;", rawSentence("\\x1f")},
		{"a range from a raw character", "export const escapeSequence = /[\x01-\\x1f]/;", rawSentence("\\x01-\\x1f")},
		// A tab is silent as `\t` and reports raw, because upstream compares the source code point
		// with the value and a raw tab is both.
		{"a raw tab", "export const escapeSequence = /a\tb/;", rawSentence("\\x09")},
		{"two raw characters", "export const escapeSequence = /\x07\x1b/;", rawSentence("\\x07, \\x1b")},
		{
			"a raw character beside an escape",
			"export const escapeSequence = /\\x1f\x1b/;",
			"This regular expression spells out the control character \\x1f. A control code written by " +
				"number is almost always a typo for the text that spells it, and matching one on purpose " +
				"is rare enough to be worth saying explicitly. It also holds the control character \\x1b " +
				"written raw, which reads as nothing in review. Write it as an escape, and allow that " +
				"escape in allowedEscapes if the pattern matches it on purpose.",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "noControlRegex")
			if got := result.Diagnostics[0].Message.Description; got != testCase.want {
				test.Errorf("message\n got: %s\nwant: %s", got, testCase.want)
			}
		})
	}
}

// The near look-alikes of a raw character that stay silent, each beside a row above that fires: a
// raw character escaped by a backslash is an identity escape whose first code point is the
// backslash, the control letter form `\cA` names U+0001 by letter rather than number, and a raw
// character in a string handed to RegExp is the constructor surface this port does not read.
func TestNoControlRegexStaysSilentBesideARawControlCharacter(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a raw escape character after a backslash", "export const escapeSequence = /\\\x1b/;"},
		{"a control letter", "export const escapeSequence = /\\cA/;"},
		{"a raw character in a string for the constructor", "export const escapeSequence = new RegExp('\x1b');"},
		{"a raw character in a comment beside a literal", "export const escapeSequence = /a/; // \x1b"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText))
		})
	}
}

// terminalEscapes is the allowance the Structure and Base sets configure: `ESC` and `BEL`.
const terminalEscapes = `{"allowedEscapes": ["\u001b", "\u0007"]}`

// runControlRegexWithOptions decodes raw through the rule's own decoder, so the fixtures exercise what a
// config loads rather than a struct built beside it.
func runControlRegexWithOptions(test *testing.T, raw string, sourceText string) rule_testing.Result {
	test.Helper()

	options, decodeNoControlRegexOptionsError := DecodeNoControlRegexOptions([]byte(raw))
	if decodeNoControlRegexOptionsError != nil {
		test.Fatalf("decoding %s: %v", raw, decodeNoControlRegexOptionsError)
	}
	return rule_testing.RunWithOptions(test, NoControlRegex, controlRegexFile, sourceText, options)
}

// A class range reports when either endpoint does, each judged by its own spelling, as upstream's
// `onCharacter` is called once per endpoint. The rows a lower-endpoint judgment misses are the ones
// whose lower endpoint is a named escape, a null, a control letter or a printable character. The
// range is named as it was written. ESLint's corpus holds no range row, so these are written here.
func TestNoControlRegexJudgesEachRangeEndpoint(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		named      string
	}{
		{"a named lower endpoint", "export const r = /[\\t-\\x1f]/;", "\\t-\\x1f"},
		{"a newline up to a unicode escape", "export const r = /[\\n-\\u001b]/;", "\\n-\\u001b"},
		{"a null lower endpoint", "export const r = /[\\0-\\x1f]/;", "\\0-\\x1f"},
		{"a control letter lower endpoint", "export const r = /[\\cA-\\x07]/;", "\\cA-\\x07"},
		{"a braced upper endpoint under the u flag", "export const r = /[\\t-\\u{1b}]/u;", "\\t-\\u{1b}"},
		{"a range beside a single character", "export const r = /[a\\t-\\x1fb]/;", "\\t-\\x1f"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "noControlRegex")
			want := "This regular expression spells out the control character " + testCase.named + ". A " +
				"control code written by number is almost always a typo for the text that spells it, and " +
				"matching one on purpose is rare enough to be worth saying explicitly."
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message\n got: %s\nwant: %s", got, want)
			}
		})
	}
}

// A raw upper endpoint reports in the raw sentence, and the range is named with the raw byte made
// visible. The lower endpoint is a named escape, so only the upper one can be what reports.
func TestNoControlRegexReportsARawUpperEndpoint(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, NoControlRegex, controlRegexFile,
		"export const escapeSequence = /[\\t-\x1f]/;")
	rule_testing.ExpectFindings(test, result, "noControlRegex")
	want := "This regular expression holds the control character \\t-\\x1f written raw, which reads as " +
		"nothing in review. Write it as an escape, and allow that escape in allowedEscapes if the pattern " +
		"matches it on purpose."
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message\n got: %s\nwant: %s", got, want)
	}
	// The allowance names escapes, so a raw upper endpoint reports with every character it covers allowed.
	rule_testing.ExpectFindings(test,
		runControlRegexWithOptions(test, `{"allowedEscapes": ["\t", "\n", "\u000b", "\f", "\r", "\u000e", `+
			`"\u000f", "\u0010", "\u0011", "\u0012", "\u0013", "\u0014", "\u0015", "\u0016", "\u0017", `+
			`"\u0018", "\u0019", "\u001a", "\u001b", "\u001c", "\u001d", "\u001e", "\u001f"]}`,
			"export const escapeSequence = /[\\t-\x1f]/;"),
		"noControlRegex")
}

// A range whose endpoints are both spelled the ways the rule allows stays silent, each row beside the
// reporting one above that differs from it in the upper endpoint alone.
func TestNoControlRegexStaysSilentOnARangeOfNamedEndpoints(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a tab to a newline", "export const r = /[\\t-\\n]/;"},
		{"a newline to a carriage return", "export const r = /[\\n-\\r]/;"},
		{"a null to a tab", "export const r = /[\\0-\\t]/;"},
		{"a control letter to a control letter", "export const r = /[\\cA-\\cG]/;"},
		{"a backspace to a tab", "export const r = /[\\b-\\t]/;"},
		{"a tab to a printable hexadecimal escape", "export const r = /[\\t-\\x20]/;"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText))
		})
	}
}

// The allowance still covers a range by every control character it spans, now that the upper
// endpoint alone can make a range report: a range from a named escape to an allowed one is allowed
// when everything between is, and reports when anything between is not. Each reports with no options.
func TestNoControlRegexAllowsARangeReportedByItsUpperEndpoint(test *testing.T) {
	test.Parallel()

	sourceText := "export const r = /[\\t-\\x0a]/;"
	rule_testing.ExpectFindings(test,
		rule_testing.Run(test, NoControlRegex, controlRegexFile, sourceText),
		"noControlRegex")
	rule_testing.ExpectClean(test, runControlRegexWithOptions(test, `{"allowedEscapes": ["\t", "\n"]}`, sourceText))
	rule_testing.ExpectFindings(test,
		runControlRegexWithOptions(test, `{"allowedEscapes": ["\n"]}`, sourceText),
		"noControlRegex")
	rule_testing.ExpectFindings(test,
		runControlRegexWithOptions(test, terminalEscapes, "export const r = /[\\t-\\x1b]/;"),
		"noControlRegex")
}

// Every pattern here reports with no options, which is the baseline the allowance case beside it is
// read against: a row that stayed silent for another reason would prove nothing about the option.
func TestNoControlRegexAllowsANamedEscape(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a hex escape", "export const r = /\\x1b\\[/;"},
		{"a four-digit unicode escape", "export const r = /\\u001b\\[/;"},
		{"a braced unicode escape under the u flag", "export const r = /\\u{1b}\\[/u;"},
		{"the bell", "export const r = /\\x07/;"},
		{"both inside a negated class", "export const r = /[^\\x07\\x1b]*/;"},
		{"a terminal string sequence", "export const r = /\\x1b\\][^\\x07\\x1b]*(?:\\x07|\\x1b\\\\)/;"},
		{"a sticky key sequence", "export const r = /\\x1b+(O|\\[)(\\d+)?([a-zA-Z])/y;"},
		{"a range of one allowed escape", "export const r = /[\\x1b-\\x1b]/;"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.Run(test, NoControlRegex, controlRegexFile, testCase.sourceText),
				"noControlRegex")
			rule_testing.ExpectClean(test, runControlRegexWithOptions(test, terminalEscapes, testCase.sourceText))
		})
	}
}

// A range running past U+001F covers printable characters too, and those are no control character to
// allow, so a range from the last control character upward is allowed by that character alone.
func TestNoControlRegexAllowsARangeLeavingTheControlCharacters(test *testing.T) {
	test.Parallel()

	sourceText := "export const r = /[\\x1f-\\x20]/;"
	rule_testing.ExpectFindings(test,
		rule_testing.Run(test, NoControlRegex, controlRegexFile, sourceText),
		"noControlRegex")
	rule_testing.ExpectClean(test, runControlRegexWithOptions(test, `{"allowedEscapes": ["\u001f"]}`, sourceText))
}

// The look-alikes: a control character the options do not name still reports beside one they do, and
// the finding names only the one that is not allowed.
func TestNoControlRegexStillReportsWhatIsNotAllowed(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		options    string
		sourceText string
		named      string
	}{
		{"a null beside an allowed escape", terminalEscapes, "export const r = /\\x1b\\x00/;", "\\x00"},
		{"a unit separator in an allowed class", terminalEscapes, "export const r = /[\\x07\\x1b\\x1f]/;", "\\x1f"},
		// A range is named whole, as its written span, since its interior was never written down.
		{"a range from null", terminalEscapes, "export const r = /[\\x00-\\x1f]/;", "\\x00-\\x1f"},
		{"a range from an allowed escape", terminalEscapes, "export const r = /[\\x1b-\\x1f]/;", "\\x1b-\\x1f"},
		{"a range between the allowed ones", terminalEscapes, "export const r = /[\\x07-\\x1b]/;", "\\x07-\\x1b"},
		{"a range past the control characters", terminalEscapes, "export const r = /[\\x1b-\\x20]/;", "\\x1b-\\x20"},
		{
			"the bell when only escape is allowed",
			`{"allowedEscapes": ["\u001b"]}`,
			"export const r = /\\x1b\\x07/;",
			"\\x07",
		},
		{"an empty allowance", `{"allowedEscapes": []}`, "export const r = /\\x1b/;", "\\x1b"},
		{"an empty object", `{}`, "export const r = /\\u001b/;", "\\u001b"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runControlRegexWithOptions(test, testCase.options, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "noControlRegex")
			want := "This regular expression spells out the control character " + testCase.named + ". A " +
				"control code written by number is almost always a typo for the text that spells it, and " +
				"matching one on purpose is rare enough to be worth saying explicitly."
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message\n got: %s\nwant: %s", got, want)
			}
		})
	}
}

// The allowance names an escape, so the same character written raw still reports with it set. The
// baseline is the escaped form going clean under the same options, which proves the options loaded.
func TestNoControlRegexReportsARawAllowedCharacter(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test,
		runControlRegexWithOptions(test, terminalEscapes, "export const escapeSequence = /\\x1b\\[/;"))

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a raw escape character", "export const escapeSequence = /\x1b\\[/;"},
		{"a raw bell in a class", "export const escapeSequence = /[^\x07]*/;"},
		{"a raw escape character beside its allowed escape", "export const escapeSequence = /\\x1b|\x1b/;"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				runControlRegexWithOptions(test, terminalEscapes, testCase.sourceText),
				"noControlRegex")
		})
	}
}

// An entry is one control character or the config is refused, since anything else allows nothing the
// rule reports and would read as an allowance that does nothing.
func TestNoControlRegexDecodesOnlyControlCharacters(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name    string
		raw     string
		refused bool
	}{
		{"an empty object", `{}`, false},
		{"an empty list", `{"allowedEscapes": []}`, false},
		{"escape and bell", terminalEscapes, false},
		{"the first control character", `{"allowedEscapes": ["\u0000"]}`, false},
		{"the last control character", `{"allowedEscapes": ["\u001f"]}`, false},
		{"the first character past the range", `{"allowedEscapes": [" "]}`, true},
		{"a letter", `{"allowedEscapes": ["x"]}`, true},
		{"delete, a control character outside the rule's range", `{"allowedEscapes": ["\u007f"]}`, true},
		{"an escape written as source text", `{"allowedEscapes": ["\\x1b"]}`, true},
		{"two control characters in one entry", `{"allowedEscapes": ["\u001b\u0007"]}`, true},
		{"an empty entry", `{"allowedEscapes": [""]}`, true},
		{"an entry that is not a string", `{"allowedEscapes": [27]}`, true},
		{"an unknown key", `{"allowedEscape": ["\u001b"]}`, true},
		{"a key in the wrong case", `{"AllowedEscapes": ["\u001b"]}`, true},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			_, decodeNoControlRegexOptionsError := DecodeNoControlRegexOptions([]byte(testCase.raw))
			if testCase.refused && decodeNoControlRegexOptionsError == nil {
				test.Errorf("%s decoded, and it names no single control character", testCase.raw)
			}
			if !testCase.refused && decodeNoControlRegexOptionsError != nil {
				test.Errorf("%s was refused: %v", testCase.raw, decodeNoControlRegexOptionsError)
			}
		})
	}
}
