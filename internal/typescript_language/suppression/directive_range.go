package suppression

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
)

// A range is what a `disable` comment with no `-line` in it covers: the code from the comment to the first `enable`
// after it that names the rule or names none, or to the end of the file. Each rule's range ends by itself, so an
// `enable` for one rule leaves the others silenced. That is ESLint's reading (apply-disable-directives.js).
//
// ESLint counts from where each comment starts. So does this where code shares the comment's line. A comment with its
// line to itself takes the whole line instead: a finding at the start of its indented line, or on the `enable` itself,
// is silenced here and not by ESLint.

// enableSpan is one enable directive, with the rules it names and the zero-based line it starts on.
type enableSpan struct {
	position int
	// rangeEnd is the first offset no longer silenced by the ranges it ends.
	rangeEnd int
	line     int
	rules    []string
}

// giveRangesTheirEnables gives each range the enables after it, which end it.
func giveRangesTheirEnables(found []*Directive, comments []commentSpan, sourceText string, lineOf func(int) int) {
	isRange := func(directive *Directive) bool { return directive.Kind == KindFile }
	if !slices.ContainsFunc(found, isRange) {
		return
	}
	enables := enablesAmong(comments, sourceText, lineOf)
	for _, directive := range found {
		if !isRange(directive) {
			continue
		}
		first := slices.IndexFunc(enables, func(enable enableSpan) bool { return enable.position > directive.Position })
		if first >= 0 {
			directive.enables = enables[first:]
		}
	}
}

// enablesAmong finds the comments that end a range, in source order.
func enablesAmong(comments []commentSpan, sourceText string, lineOf func(offset int) int) []enableSpan {
	found := []enableSpan{}
	for _, comment := range comments {
		names, isEnable := directives.ParseEnable(sourceText[comment.position:comment.end])
		if !isEnable {
			continue
		}
		found = append(found, enableSpan{
			position: comment.position,
			rangeEnd: rangeEndOf(sourceText, comment),
			line:     lineOf(comment.position),
			rules:    names,
		})
	}
	return found
}

// rangeStartOf is where the range that comment opens starts: at the comment where code stands before it on its line,
// and otherwise at the start of the line.
func rangeStartOf(sourceText string, comment commentSpan) int {
	if before, _ := besideOnItsLines(sourceText, comment); before != "" {
		return comment.position
	}
	return strings.LastIndexByte(sourceText[:comment.position], '\n') + 1
}

// rangeEndOf is where the ranges that comment ends stop: at the comment where code follows it on its line, and
// otherwise past the end of the line it starts on.
func rangeEndOf(sourceText string, comment commentSpan) int {
	if _, after := besideOnItsLines(sourceText, comment); after != "" {
		return comment.position
	}
	lineLength := strings.IndexByte(sourceText[comment.position:], '\n')
	if lineLength < 0 {
		return len(sourceText) + 1
	}
	return comment.position + lineLength + 1
}

// besideOnItsLines is what stands before a comment on its first line and after it on its last, without the blanks
// around it, and without the braces that hold the comment in JSX.
func besideOnItsLines(sourceText string, comment commentSpan) (before string, after string) {
	before = sourceText[strings.LastIndexByte(sourceText[:comment.position], '\n')+1 : comment.position]
	after, _, _ = strings.Cut(sourceText[comment.end:], "\n")
	before, after = strings.TrimFunc(before, text.IsWhitespace), strings.TrimFunc(after, text.IsWhitespace)
	if inBraces, isHeld := strings.CutPrefix(after, "}"); before == "{" && isHeld {
		return "", strings.TrimLeftFunc(inBraces, text.IsWhitespace)
	}
	return before, after
}

// coversOffset is whether this directive silences a finding of ruleName that starts at a byte offset, on that offset's
// zero-based line.
func (directive *Directive) coversOffset(ruleName string, offset int, line int) bool {
	if directive.Kind != KindFile {
		return directive.Covers(ruleName, line)
	}
	return offset >= directive.rangeStart && directive.Names(ruleName) &&
		!directive.endsFor(ruleName, func(enable enableSpan) bool { return enable.rangeEnd <= offset })
}

// coversTheFile is whether this directive silences a finding of ruleName about the file itself. A range does when it
// covers the file's first byte, or opens anywhere on the first line, as after `'use client';`, and goes on past it.
//
// Where code stands before the comment, ESLint reports such a finding, one of unicode-bom or of consistent-return about
// a whole program. A file's name stands neither before nor after a comment, so here all of them stay silenced.
func (directive *Directive) coversTheFile(ruleName string) bool {
	if directive.coversOffset(ruleName, 0, 0) {
		return true
	}
	return directive.Covers(ruleName, 0) &&
		!directive.endsFor(ruleName, func(enable enableSpan) bool { return enable.line == 0 })
}

// endsFor is whether one of the enables that isPassed answers yes to ends this range for ruleName. The enables are in
// source order, so the first it answers no to is where the asking ends.
func (directive *Directive) endsFor(ruleName string, isPassed func(enable enableSpan) bool) bool {
	for _, enable := range directive.enables {
		if !isPassed(enable) {
			return false
		}
		if len(enable.rules) == 0 || slices.ContainsFunc(enable.rules, func(named string) bool {
			return directive.Spells(named, ruleName)
		}) {
			return true
		}
	}
	return false
}
