package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// irregularWhitespaceFile is where the fixtures pretend to live. A .tsx name because the corpus
// carries JSX cases, and a .ts fixture parses `<div>` as a type assertion rather than an element,
// which would make a JSX case pass by finding nothing at all.
const irregularWhitespaceFile = "/repository/source/IrregularWhitespace.tsx"

// boolOf exists because the options are pointers and Go has no address-of for a literal.
// The pointer is to a local copy, so nothing the caller passed is reachable through it.
func boolOf(value bool) *bool {
	held := value
	return &held
}

// The rows that stay from oxc's corpus, which this file once carried whole.
//
// The vendored ESLint corpus compares the place and message id of every ESLint row for this rule,
// and that holds nearly all of oxc's rows as well. What it cannot hold stays here: oxc's variants
// that turn a skip off for a regular expression and for a template, and JSX text, which ESLint's
// corpus parses as TypeScript and so never runs.
//
// Every case states oxc's defaults explicitly rather than inheriting ours. oxc and ESLint disagree
// on three of the five defaults, and this rule follows ESLint because that is what this tree's
// resolved config asks for on every file. Passing oxc's values explicitly is what lets upstream's
// counts reproduce exactly instead of being quietly reinterpreted under different defaults.
//
// Every irregular character below is written as a codepoint escape. The characters are invisible, so
// a literal would be unreviewable in a diff, would not survive a copy and paste, and would trip this
// very rule on the file that tests it.

func TestNoIrregularWhitespaceFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    NoIrregularWhitespaceOptions
		findings   int
	}{
		{"var any = /\u3000/, other = /\u200b/;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(false),
			SkipJsxText:   boolOf(true),
		}, 2},
		{"var any = `\u3000`, other = `\u200b`;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(false),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(true),
		}, 2},
		{"<div>\u3000</div>;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(false),
		}, 1},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, NoIrregularWhitespace,
				irregularWhitespaceFile, testCase.sourceText, testCase.options)

			wanted := make([]string, testCase.findings)
			for index := range wanted {
				wanted[index] = "noIrregularWhitespace"
			}
			rule_testing.ExpectFindings(test, result, wanted...)
		})
	}
}

// The clean rows no ESLint row holds: a hashbang under skipComments, a regular expression and a
// template with skipRegExps and skipTemplates on, and JSX text under skipJsxText, which the corpus
// never runs. The JSX rows hold a one-byte and a three-byte character, since the skip excuses a
// range of text and the range has to cover the whole character.
func TestNoIrregularWhitespaceStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    NoIrregularWhitespaceOptions
	}{
		{"#!/usr/bin/env\u200bnode", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(true),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(true),
		}},
		{"<div>\x0b</div>;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(true),
		}},
		{"<div>\u3000</div>;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(true),
		}},
		{"var any = /\u3000/, other = /\x0b/;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(true),
		}},
		{"var any = `\u3000`, other = `\x0b`;", NoIrregularWhitespaceOptions{
			SkipComments:  boolOf(false),
			SkipStrings:   boolOf(true),
			SkipTemplates: boolOf(true),
			SkipRegExps:   boolOf(true),
			SkipJsxText:   boolOf(true),
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunWithOptions(test, NoIrregularWhitespace,
				irregularWhitespaceFile, testCase.sourceText, testCase.options))
		})
	}
}

// The second Tester block, which does not snapshot and which the extractor reports as empty.
//
// Both cases cover the two paths that carry no node: a zero width space inside a line comment, and
// one inside a hashbang. Their diagnostic counts are stated nowhere upstream, so these two are read
// from the code rather than from a snapshot, which is the reason the block exists at all.
func TestNoIrregularWhitespaceCoversTheUnsnapshottedBlock(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			"a zero width space in a line comment",
			"export const ZERO_SPACE = String.fromCharCode(0x200b) // '\u200b'",
		},
		{"a zero width space in a hashbang", "#!/usr/bin/env\u200bnode"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunWithOptions(test, NoIrregularWhitespace,
				irregularWhitespaceFile, testCase.sourceText,
				NoIrregularWhitespaceOptions{SkipComments: boolOf(false)}),
				"noIrregularWhitespace")
		})
	}
}

// Cases written from reading our code rather than upstream's, covering discriminations the imported
// corpus leaves untested.
//
// Three of the twenty-four characters have no failing case anywhere upstream. U+1680 appears nowhere
// in the rule file at all, in either direction, and U+0085 and U+180E appear only as passing cases
// inside strings, which pass trivially for a rule that reports nothing. So a port could omit all
// three from its set and still pass every imported case. U+180E is the sharpest: it is the character
// oxc adds by hand on top of its parser predicate, and the one character the near-miss helper in
// this tree omits, so taking the set from the wrong source drops it silently.
func TestNoIrregularWhitespaceCoversCharactersUpstreamNeverFails(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"an ogham space mark, which upstream tests in neither direction", "var any \u1680 = 1;"},
		{"a next line character, which upstream only tests inside a string", "var any \u0085 = 1;"},
		{
			"a mongolian vowel separator, the character a scanner predicate omits",
			"var any \u180e = 1;",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile, testCase.sourceText),
				"noIrregularWhitespace")
		})
	}
}

// A regular space and a tab are the two characters this rule exists to permit.
//
// Trivial to state and load-bearing to assert. The nearest helper in this tree treats both as
// whitespace, along with newline and carriage return, so a rule built on it reports every line of
// every file. Nothing in the imported corpus fails if all four leak into the set, because upstream
// never wrote a case for code containing an ordinary space; every clean case it does have would go
// red, but only once somebody ran them.
func TestNoIrregularWhitespaceAllowsOrdinaryWhitespace(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"const first = 1;\n\tconst second = 2;\r\nconst third = 3;\n"))
}

// The byte order mark carve-out, in both directions.
//
// Upstream pins only the passing half, with a leading mark on a file that reports nothing. The
// failing half is the half a port gets wrong: a carve-out written as "skip U+FEFF" rather than "skip
// U+FEFF at offset zero" passes the imported case and then silently stops reporting the character
// everywhere else in the file.
func TestNoIrregularWhitespaceExcusesOnlyTheLeadingByteOrderMark(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"\ufeffconsole.log('hello BOM');"))

	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"console.log('hello');\ufeff"), "noIrregularWhitespace")
}

// A skipped literal excuses its own text and not the trivia in front of it.
//
// A node's Pos sits before its leading trivia, so excusing the span from Pos to End covers whatever
// whitespace and comments precede the literal. Under the default options that is directly wrong: the
// ideographic space here stands in code position, before the string begins, and skipStrings must not
// reach backwards over it. Upstream has no case for this because oxc never computes a skip region at
// all, so nothing on that side could have caught it.
func TestNoIrregularWhitespaceDoesNotExcuseTriviaBeforeASkippedLiteral(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"const value =\u3000'text';"), "noIrregularWhitespace")
}

// The interpolation inside a skipped template stays reportable.
//
// Upstream pins this with two failing cases under defaults that turn skipTemplates on, and it earns
// a case of our own because the two implementations reach it differently. oxc excuses the quasis one
// at a time and never sees the template expression as a unit, while this walks the tree and could
// excuse the whole span in a single line. That version passes every other template case here.
func TestNoIrregularWhitespaceReportsInsideASkippedTemplatesInterpolation(test *testing.T) {
	test.Parallel()

	skipTemplates := NoIrregularWhitespaceOptions{SkipTemplates: boolOf(true)}

	rule_testing.ExpectFindings(test, rule_testing.RunWithOptions(test, NoIrregularWhitespace,
		irregularWhitespaceFile, "`before ${\u3000 value} after`", skipTemplates),
		"noIrregularWhitespace")

	rule_testing.ExpectClean(test, rule_testing.RunWithOptions(test, NoIrregularWhitespace,
		irregularWhitespaceFile, "`before\u3000 ${value} after`", skipTemplates))
}

// The defaults this rule applies when the config says nothing, one option at a time.
//
// Every imported case states all five explicitly, so none of them can see what happens with no
// options at all. Four of the five defaults are Go's zero value and would survive the options block
// being deleted entirely; skipStrings is the one that would not, and it is the one where "the config
// said false" and "the config said nothing" mean opposite things.
func TestNoIrregularWhitespaceDefaults(test *testing.T) {
	test.Parallel()

	// skipStrings defaults to on, so a string stays quiet.
	rule_testing.ExpectClean(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"var any = '\u3000';"))

	// The other four default to off, so each of these reports.
	for _, sourceText := range []string{
		"// a comment holding \u3000",
		"var any = `\u3000`;",
		"var any = /\u3000/;",
		"var any = <div>\u3000</div>;",
	} {
		rule_testing.ExpectFindings(test, rule_testing.Run(test, NoIrregularWhitespace,
			irregularWhitespaceFile, sourceText), "noIrregularWhitespace")
	}
}

// A comment opener inside a string is not a comment, and a string is not excused by skipComments.
//
// This pins the reason the rule reads parser trivia rather than matching on a slash pair. The
// measured behavior of the shelf on this exact input is that it returns no comment at all, so the
// ideographic space here is inside a string and nothing else. Under skipComments with skipStrings
// off it must still report, which a rule finding its comments by scanning text would get wrong.
func TestNoIrregularWhitespaceDoesNotTreatACommentOpenerInAStringAsAComment(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test, rule_testing.RunWithOptions(test, NoIrregularWhitespace,
		irregularWhitespaceFile, "var s = '// not a comment \u3000';",
		NoIrregularWhitespaceOptions{SkipComments: boolOf(true), SkipStrings: boolOf(false)}),
		"noIrregularWhitespace")
}

// A multi-byte character standing immediately before an irregular one, with no byte between them.
//
// This exists for the guard rather than for the rule. The guard walks bytes and steps over a decoded
// character's width, and that arithmetic has to be exact: advancing one byte too far lands inside
// the following character, decodes the replacement rune instead of it, and the guard concludes the
// file holds nothing, which silently suppresses every finding in that file.
//
// Adjacency is the whole point and it is easy to lose. An earlier version of this case put a space
// between the two characters, and a mis-stepping guard landed back on that ASCII byte and recovered,
// so the case passed against the broken version and proved nothing. The two must share a boundary:
// an e-acute is two bytes and an ideographic space is three, so the irregular character begins
// exactly at the byte an off-by-one guard skips. Every other case in this file puts ASCII in front
// of its irregular character, where a mis-stepped index happens to land correctly.
func TestNoIrregularWhitespaceFindsAnIrregularCharacterAbuttingAMultiByteOne(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"const \u00e9\u3000x = 1;"), "noIrregularWhitespace")

	// A three-byte character abutting a three-byte one, so a guard mis-stepping by a different
	// amount is caught too.
	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoIrregularWhitespace, irregularWhitespaceFile,
		"const \u4e2d\u3000x = 1;"), "noIrregularWhitespace")
}
