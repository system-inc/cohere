package printing

import (
	"strings"

	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

/*
 * A format-ignore directive is a comment that has a printer print what it covers as written: the next node,
 * or in markdown everything between a start and an end. The words are cohere-format-ignore and its -start and
 * -end, each spelled in its language's comment and each free to carry its reason after a colon:
 * `// cohere-format-ignore: the letters laid out as an alphabet grid`. Any other comment, a prettier-ignore
 * among them, is formatted as a comment and leaves the node after it to be formatted.
 *
 * Every printer reads a directive here, from its comment's text with JavaScript's whitespace trimmed at either
 * end as every upstream recognizer trimmed it, so no printer keeps a spelling of its own that could drift.
 */

// FormatIgnoreScope is what a directive covers: the next node, or the start or end of a range.
type FormatIgnoreScope string

const (
	// FormatIgnoreNext covers the node after the directive.
	FormatIgnoreNext FormatIgnoreScope = "Next"
	// FormatIgnoreStart opens a range printed as written, which only markdown honors.
	FormatIgnoreStart FormatIgnoreScope = "Start"
	// FormatIgnoreEnd closes the range FormatIgnoreStart opened.
	FormatIgnoreEnd FormatIgnoreScope = "End"
)

// FormatIgnoreWords are the words every directive begins with, which a scope's suffix and a reason may follow.
const FormatIgnoreWords = "cohere-format-ignore"

// FormatIgnore is one directive as a comment wrote it.
type FormatIgnore struct {
	Scope FormatIgnoreScope

	// Reason is the text after the directive's colon, trimmed, or "" when it gives none.
	Reason string
}

// ParseFormatIgnore reads text, a comment's text inside its delimiters, as a directive of any scope. It is
// false for every other comment, among them the directive word run on into another word
// (`cohere-format-ignored`) and the word followed by text with no colon, which is prose that happens to begin
// with it.
func ParseFormatIgnore(text string) (FormatIgnore, bool) {
	rest, isIgnore := strings.CutPrefix(ecmascripttext.TrimWhitespace(text), FormatIgnoreWords)
	if !isIgnore {
		return FormatIgnore{}, false
	}
	ignore := FormatIgnore{Scope: FormatIgnoreNext}
	if afterStart, isStart := strings.CutPrefix(rest, "-start"); isStart {
		ignore.Scope, rest = FormatIgnoreStart, afterStart
	} else if afterEnd, isEnd := strings.CutPrefix(rest, "-end"); isEnd {
		ignore.Scope, rest = FormatIgnoreEnd, afterEnd
	}
	if afterColon, hasReason := strings.CutPrefix(rest, ":"); hasReason {
		ignore.Reason = ecmascripttext.TrimWhitespace(afterColon)
	} else if rest != "" {
		return FormatIgnore{}, false
	}
	return ignore, true
}

// IsFormatIgnore says whether text, a comment's text inside its delimiters, is a directive covering the next
// node, with or without a reason. It is what every printer but markdown honors.
func IsFormatIgnore(text string) bool {
	ignore, isIgnore := ParseFormatIgnore(text)
	return isIgnore && ignore.Scope == FormatIgnoreNext
}

// IgnoreComment is a directive comment as its printer's parse found it: the bytes of the comment in the text the
// printer was handed, and what it says. Each printer lists the directives it honors this way, in the order of the
// text, so the format phase can judge each one (native.Formatter.IgnoreFindings): a reason it lacks, and whether
// the node it covers prints the same without it.
type IgnoreComment struct {
	Start int
	End   int
	FormatIgnore
}
