package printing

import "testing"

// formatIgnoreReadings are comment texts and the directive each holds, or none: every scope, the reason after a
// colon, and the near misses that are prose rather than a directive, Prettier's prettier-ignore among them.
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
	{text: "cohere-format-ignore keep"},
	{text: "cohere-format-ignored"},
	{text: "cohere-format-ignore-starts"},
	{text: "prettier-ignore"},
	{text: " prettier-ignore laid out by hand "},
	{text: "prettier-ignore: laid out by hand"},
	{text: "prettier-ignore-start"},
	{text: "prettier-ignore-end"},
	{text: "keep: cohere-format-ignore"},
	{text: "cohere-format"},
	{text: ""},
}

func TestParseFormatIgnoreReadsCohereWordsWithTheirReason(test *testing.T) {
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
