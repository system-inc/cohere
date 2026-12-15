package printing

import (
	"strings"
	"unicode/utf8"

	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

/*
 * A format-ignore directive is a comment that has a printer print what it covers as written: the next node,
 * or in markdown everything between a start and an end. cohere's words are cohere-format-ignore and its -start
 * and -end, each spelled in its language's comment and each free to carry its reason after a colon:
 * `// cohere-format-ignore: the letters laid out as an alphabet grid`. Prettier's prettier-ignore, -start and
 * -end are honored beside them for this release, and the printers rewrite each to cohere's words, so a
 * repository moves by running the formatter (#ft27ahs).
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

// formatIgnoreWords and prettierIgnoreWords are the directive in cohere's words and in Prettier's.
const (
	formatIgnoreWords   = "cohere-format-ignore"
	prettierIgnoreWords = "prettier-ignore"
)

// FormatIgnore is one directive as a comment wrote it.
type FormatIgnore struct {
	Scope FormatIgnoreScope

	// Reason is the text after the directive's colon, trimmed, or "" when it gives none. In Prettier's words the
	// colon may be left out, since a reason written after a bare prettier-ignore is a reason all the same.
	Reason string

	// Prettier is a directive written in Prettier's words, which the printers rewrite to cohere's.
	Prettier bool
}

// ParseFormatIgnore reads text, a comment's text inside its delimiters, as a directive of any scope. It is
// false for every other comment, among them a directive word run on into another word (`prettier-ignore-attribute`)
// and cohere's words followed by text with no colon, which is prose that happens to begin with them.
func ParseFormatIgnore(text string) (FormatIgnore, bool) {
	body := ecmascripttext.TrimWhitespace(text)
	ignore := FormatIgnore{Scope: FormatIgnoreNext}
	rest, isCohere := strings.CutPrefix(body, formatIgnoreWords)
	if !isCohere {
		rest, ignore.Prettier = strings.CutPrefix(body, prettierIgnoreWords)
		if !ignore.Prettier {
			return FormatIgnore{}, false
		}
	}
	if afterStart, isStart := strings.CutPrefix(rest, "-start"); isStart {
		ignore.Scope, rest = FormatIgnoreStart, afterStart
	} else if afterEnd, isEnd := strings.CutPrefix(rest, "-end"); isEnd {
		ignore.Scope, rest = FormatIgnoreEnd, afterEnd
	}
	first, _ := utf8.DecodeRuneInString(rest)
	switch {
	case rest == "":
	case first == ':':
		ignore.Reason = ecmascripttext.TrimWhitespace(rest[1:])
	case ignore.Prettier && ecmascripttext.IsWhitespace(first):
		ignore.Reason = ecmascripttext.TrimWhitespace(rest)
	default:
		return FormatIgnore{}, false
	}
	return ignore, true
}

// IsFormatIgnore says whether text, a comment's text inside its delimiters, is a directive covering the next
// node, in either words and with or without a reason. It is what every printer but markdown honors.
func IsFormatIgnore(text string) bool {
	ignore, isIgnore := ParseFormatIgnore(text)
	return isIgnore && ignore.Scope == FormatIgnoreNext
}

// Directive is the directive in cohere's words, with its reason after a colon when it has one.
func (ignore FormatIgnore) Directive() string {
	directive := formatIgnoreWords
	switch ignore.Scope {
	case FormatIgnoreStart:
		directive += "-start"
	case FormatIgnoreEnd:
		directive += "-end"
	}
	if ignore.Reason != "" {
		directive += ": " + ignore.Reason
	}
	return directive
}
