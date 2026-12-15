package printing

import "testing"

// formatIgnoreReadings are comment texts and the directive each holds, or none: both words, every scope, the
// reason after a colon, and the near misses that are prose rather than a directive.
var formatIgnoreReadings = []struct {
	text     string
	ignore   FormatIgnore
	isIgnore bool
}{
	{text: "cohere-format-ignore", ignore: FormatIgnore{Scope: FormatIgnoreNext}, isIgnore: true},
	{text: " cohere-format-ignore ", ignore: FormatIgnore{Scope: FormatIgnoreNext}, isIgnore: true},
	{text: "\u00a0cohere-format-ignore\ufeff\n", ignore: FormatIgnore{Scope: FormatIgnoreNext}, isIgnore: true},
	{
		text:     " cohere-format-ignore: the letters laid out as an alphabet grid ",
		ignore:   FormatIgnore{Scope: FormatIgnoreNext, Reason: "the letters laid out as an alphabet grid"},
		isIgnore: true,
	},
	{text: "cohere-format-ignore:keep", ignore: FormatIgnore{Scope: FormatIgnoreNext, Reason: "keep"}, isIgnore: true},
	{text: "cohere-format-ignore:", ignore: FormatIgnore{Scope: FormatIgnoreNext}, isIgnore: true},
	{text: "cohere-format-ignore-start", ignore: FormatIgnore{Scope: FormatIgnoreStart}, isIgnore: true},
	{
		text:     " cohere-format-ignore-end: generated ",
		ignore:   FormatIgnore{Scope: FormatIgnoreEnd, Reason: "generated"},
		isIgnore: true,
	},
	{text: "prettier-ignore", ignore: FormatIgnore{Scope: FormatIgnoreNext, Prettier: true}, isIgnore: true},
	{
		text:     " prettier-ignore laid out by hand ",
		ignore:   FormatIgnore{Scope: FormatIgnoreNext, Reason: "laid out by hand", Prettier: true},
		isIgnore: true,
	},
	{
		text:     "prettier-ignore: laid out by hand",
		ignore:   FormatIgnore{Scope: FormatIgnoreNext, Reason: "laid out by hand", Prettier: true},
		isIgnore: true,
	},
	{text: "prettier-ignore-start", ignore: FormatIgnore{Scope: FormatIgnoreStart, Prettier: true}, isIgnore: true},
	{text: "prettier-ignore-end", ignore: FormatIgnore{Scope: FormatIgnoreEnd, Prettier: true}, isIgnore: true},
	{text: "cohere-format-ignore keep"},
	{text: "cohere-format-ignored"},
	{text: "cohere-format-ignore-starts"},
	{text: "prettier-ignore-attribute"},
	{text: "prettier-ignored"},
	{text: "keep: cohere-format-ignore"},
	{text: "cohere-format"},
	{text: ""},
}

func TestParseFormatIgnoreReadsEitherWordsWithTheirReason(test *testing.T) {
	test.Parallel()
	for _, reading := range formatIgnoreReadings {
		ignore, isIgnore := ParseFormatIgnore(reading.text)
		if isIgnore != reading.isIgnore || ignore != reading.ignore {
			test.Errorf("ParseFormatIgnore(%q) = %+v, %t, want %+v, %t",
				reading.text, ignore, isIgnore, reading.ignore, reading.isIgnore)
		}
		if IsFormatIgnore(reading.text) != (reading.isIgnore && reading.ignore.Scope == FormatIgnoreNext) {
			test.Errorf("IsFormatIgnore(%q) = %t, and it covers the next node only for a next-node directive",
				reading.text, IsFormatIgnore(reading.text))
		}
	}
}

func TestDirectiveSpellsTheIgnoreInCohereWords(test *testing.T) {
	test.Parallel()
	directives := []struct {
		ignore FormatIgnore
		want   string
	}{
		{ignore: FormatIgnore{Scope: FormatIgnoreNext, Prettier: true}, want: "cohere-format-ignore"},
		{
			ignore: FormatIgnore{Scope: FormatIgnoreNext, Reason: "laid out by hand", Prettier: true},
			want:   "cohere-format-ignore: laid out by hand",
		},
		{ignore: FormatIgnore{Scope: FormatIgnoreStart}, want: "cohere-format-ignore-start"},
		{
			ignore: FormatIgnore{Scope: FormatIgnoreEnd, Reason: "generated"},
			want:   "cohere-format-ignore-end: generated",
		},
	}
	for _, directive := range directives {
		if spelled := directive.ignore.Directive(); spelled != directive.want {
			test.Errorf("%+v spells %q, want %q", directive.ignore, spelled, directive.want)
		}
		// What Directive spells reads back as the same directive in cohere's words.
		read, isIgnore := ParseFormatIgnore(directive.ignore.Directive())
		cohere := directive.ignore
		cohere.Prettier = false
		if !isIgnore || read != cohere {
			test.Errorf("%q reads back as %+v, %t, want %+v", directive.ignore.Directive(), read, isIgnore, cohere)
		}
	}
}

func TestRewritePrettierIgnoreSpellsItInCohereWordsKeepingTheReason(test *testing.T) {
	test.Parallel()
	rewrites := []struct {
		text   string
		scopes []FormatIgnoreScope
		want   string
	}{
		{text: " prettier-ignore ", scopes: []FormatIgnoreScope{FormatIgnoreNext}, want: " cohere-format-ignore "},
		{
			text:   " prettier-ignore laid out by hand",
			scopes: []FormatIgnoreScope{FormatIgnoreNext},
			want:   " cohere-format-ignore: laid out by hand",
		},
		{
			text:   "prettier-ignore:   keep\n",
			scopes: []FormatIgnoreScope{FormatIgnoreNext},
			want:   "cohere-format-ignore: keep\n",
		},
		{
			text:   " prettier-ignore-end ",
			scopes: []FormatIgnoreScope{FormatIgnoreNext, FormatIgnoreStart, FormatIgnoreEnd},
			want:   " cohere-format-ignore-end ",
		},
		// A scope the printer does not honor keeps its words.
		{
			text:   " prettier-ignore-start ",
			scopes: []FormatIgnoreScope{FormatIgnoreNext},
			want:   " prettier-ignore-start ",
		},
		// cohere's words, and any comment that is no directive, print as written.
		{
			text:   " cohere-format-ignore:keep ",
			scopes: []FormatIgnoreScope{FormatIgnoreNext},
			want:   " cohere-format-ignore:keep ",
		},
		{
			text:   " prettier-ignore-attribute ",
			scopes: []FormatIgnoreScope{FormatIgnoreNext},
			want:   " prettier-ignore-attribute ",
		},
	}
	for _, rewrite := range rewrites {
		rewritten := RewritePrettierIgnore(rewrite.text, rewrite.scopes...)
		if rewritten != rewrite.want {
			test.Errorf("RewritePrettierIgnore(%q, %v) = %q, want %q",
				rewrite.text, rewrite.scopes, rewritten, rewrite.want)
		}
		// What it writes, written again, stays.
		if again := RewritePrettierIgnore(rewritten, rewrite.scopes...); again != rewritten {
			test.Errorf("RewritePrettierIgnore(%q) = %q, and it is not stable", rewritten, again)
		}
	}
	comments := map[string]string{
		"// prettier-ignore keep":     "// cohere-format-ignore: keep",
		"/* prettier-ignore */":       "/* cohere-format-ignore */",
		"/*prettier-ignore*/":         "/*cohere-format-ignore*/",
		"// prettier-ignore-start":    "// prettier-ignore-start",
		"# prettier-ignore":           "# prettier-ignore",
		"/* prettier-ignore unclosed": "/* prettier-ignore unclosed",
	}
	for source, want := range comments {
		if rewritten := RewritePrettierIgnoreInComment(source); rewritten != want {
			test.Errorf("RewritePrettierIgnoreInComment(%q) = %q, want %q", source, rewritten, want)
		}
	}
}
