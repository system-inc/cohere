package markdown

import (
	"fmt"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// The proseWrap oracle. Every corpus prints with proseWrap "preserve", where a line break returns before
// whitespace.js reaches its CJK and Korean rules, and format_options.Options does not carry the option. So
// these fixtures hold the port, with proseWrap "always" and "never", to what the fork's bundles printed
// with the same setting.
//
// They run under our default options alone (#1mcvp3r). The test once ran formatFixtures too, under preserve as
// well and under every option set, 2,160 answers: 56 mutants planted in the printer found that preserve over
// formatFixtures recorded exactly TestFormatFixturesMatchOracle's 609 answers, and that formatFixtures under
// always and never, preserve over these fixtures, and the narrow and tabs option sets caught nothing that these
// fixtures under always and never with the defaults, or TestFormatFixturesMatchOracle, did not.

// proseWrapOracle answers as the fork formatted markdown with a proseWrap of its own: its bundle's
// prettier.format on the text at fixture.md with parser "markdown", the proseWrap and the options' printWidth,
// tabWidth, useTabs and singleQuote. Its answers are recorded (see oracle_testing).
type proseWrapOracle struct {
	golden *oracle_testing.Golden
}

func newProseWrapOracle(test *testing.T) *proseWrapOracle {
	test.Helper()
	return &proseWrapOracle{golden: oracle_testing.Open(test, test.Name())}
}

// format is the recorded answer for text, keyed by everything the fork was passed: the text, the file path,
// the parser, the options and the proseWrap.
func (oracle *proseWrapOracle) format(
	text string,
	options format_options.Options,
	proseWrap string,
) oracle_testing.Answer {
	return oracle.golden.Answer(
		oracle_testing.Key("proseWrap", text, "fixture.md", "markdown", fmt.Sprintf("%+v", options), proseWrap),
	)
}

// proseWrapFixtures are prose the always and never branches print differently from preserve: long
// lines to wrap, breaks to join, and the CJK, Korean and punctuation rules between them. The last is the one
// whose output the fork rewrites on a second pass (see unsettledProseWrapFixtures).
var proseWrapFixtures = []string{
	"a b c d e f g h i j k l m n o p q r s t u v w x y z a b c d e f g h i j k l m n o p q r s t u v w x y z",
	"a\nb\nc", "a  \nb", "# a\nb", "a\n=\nb", "- a\n  b\n- c", "> a\n> b", "[a\nb](c)", "[[a\nb]]",
	"| a\nb |", "`a\nb`", "*a\nb*", "a\n- b", "a\n> b", "a\n# b", "a\n1. b", "a\n+ b", "a\n10) b",
	"a\n-\nb", "a\n    ===", "[a\nb]\n\n[a b]: c", "[x][a\nb]\n\n[a b]: c", "![a\nb]\n\n[a b]: c",
	"中文\n中文", "中文\nabc", "abc\n中文", "한국어\n한국어", "한국어\n中文", "中文\n한국어", "中文。\n中文",
	"中文\n。中文", "a\n한국어", "中文\n：中文", "中文\n(abc)", "(abc)\n中文", "中文 abc 中文\nabc 中文",
	"中文abc中文\nabc中文", "中文 abc 中文 abc\n中文", "これはひどい……\nなんと", "ア〜\nエの中から",
	":::\n句子句子句子\n:::", "汉字\n汉字\n汉字", "中文 中文\n中文", "中文\u3000中文\n中文", "a\u3000b\nc",
	"[中文\n中文](a)", "中文" + strings.Repeat("中文", 40), strings.Repeat("abc 中文 ", 20),
	"*a*\nb", "a\n*b*", "**中文**\nabc", "`a`\n中文", "a[^1]\nb\n\n[^1]: c\nd", "[^1]: a\n  b",
	"> <!-- prettier-ignore -->\n> - a\n>   - b\n>\n> c",
}

// unsettledProseWrapFixtures are the inputs whose fork output the fork itself rewrites, so the port, which prints as
// the fork does, rewrites it on a second pass too. Their second pass is held to the fork's own, recorded beside the
// first in <test>SecondPass.json, so a change to it in either direction fails, settling included. One whose
// recorded second pass settles everywhere fails too, so the list only shrinks.
var unsettledProseWrapFixtures = map[string]bool{
	// Under proseWrap always, the blank quoted line after the ignored list prints twice, so each pass adds one.
	"> <!-- prettier-ignore -->\n> - a\n>   - b\n>\n> c": true,
}

// proseWrapFixturesKeepingMarkers are the fixtures, by proseWrap, whose emphasis markers the fork rewrites and
// ours keeps as written (#ztfxyw0): each differs from the fork's answer by markers alone, and keeps the input's
// (see markdown_testing.Compare).
var proseWrapFixturesKeepingMarkers = map[string]bool{
	"always, *a\nb*": true,
	"always, *a*\nb": true,
	"always, a\n*b*": true,
	"never, *a\nb*":  true,
	"never, *a*\nb":  true,
	"never, a\n*b*":  true,
}

// proseWrapFixturesInCohereWords are the fixtures, by proseWrap, whose fork answer holds a prettier-ignore, which ours
// prints as cohere-format-ignore (#ft27ahs) and otherwise as the fork does (see markdown_testing.Compare). An
// unsettled one's second pass was recorded for the fork's first output, so it is asked for under that text and
// compared so spelled too.
var proseWrapFixturesInCohereWords = map[string]bool{
	"always, > <!-- prettier-ignore -->\n> - a\n>   - b\n>\n> c": true,
	"never, > <!-- prettier-ignore -->\n> - a\n>   - b\n>\n> c":  true,
}

func TestProseWrapFixturesMatchOracle(test *testing.T) {
	test.Parallel()
	oracle := newProseWrapOracle(test)
	forkAgain := &proseWrapOracle{golden: oracle_testing.Open(test, test.Name()+"SecondPass")}
	unsettled := map[string]bool{}
	options := format_options.Default()
	for _, proseWrap := range []string{"always", "never"} {
		for _, input := range proseWrapFixtures {
			expected := oracle.format(input, options, proseWrap)
			if expected.Refused() {
				test.Fatalf("the oracle failed on %q: %v", input, expected)
			}
			actual, formatWithProseWrapError := formatWithProseWrap(input, options, proseWrap, nil)
			if formatWithProseWrapError != nil {
				test.Errorf("%s, %q: %v", proseWrap, input, formatWithProseWrapError)
				continue
			}
			departures := markdown_testing.Departures{
				KeepsMarkers:  proseWrapFixturesKeepingMarkers[proseWrap+", "+input],
				InCohereWords: proseWrapFixturesInCohereWords[proseWrap+", "+input],
			}
			if compareError := markdown_testing.Compare(expected, input, actual, departures); compareError != nil {
				test.Errorf("%s, %q: %v", proseWrap, input, compareError)
				continue
			}
			// Formatted output formats to itself, or every run rewrites what the last one wrote.
			again, againError := formatWithProseWrap(actual, options, proseWrap, nil)
			if unsettledProseWrapFixtures[input] {
				// Ours matched the fork's first output in cohere's words, so the fork's own is the text its second
				// pass was recorded for.
				recordedFor := actual
				if departures.InCohereWords {
					recordedFor = *expected.Output
				}
				want := forkAgain.format(recordedFor, options, proseWrap)
				if departures.InCohereWords {
					var wordsError error
					if want, wordsError = want.InCohereWords(); wordsError != nil {
						test.Errorf("%s, %q: formatted again: %v", proseWrap, input, wordsError)
						continue
					}
				}
				unsettled[input] = unsettled[input] || !want.Is(actual)
				if (againError != nil) != want.Refused() || againError == nil && !want.Is(again) {
					test.Errorf("%s, %q: formatted again (%v), not as the fork formats it again: %s",
						proseWrap, input, againError, want.Against(again))
				}
			} else if againError != nil || again != actual {
				test.Errorf("%s, %q: formatted again (%v): %s", proseWrap, input, againError,
					differential.FirstDifference(actual, again))
			}
		}
	}
	// Only a clean run judges the list: an input whose first pass differed never reached its second.
	for input := range unsettledProseWrapFixtures {
		if !test.Failed() && !unsettled[input] {
			test.Errorf("the fork formats %q to itself on a second pass, so take it out of unsettledProseWrapFixtures",
				input)
		}
	}
}
