// Package directives is the grammar of suppression comments, and the short list of rules whose
// findings are about those comments.
//
// It lives on the shared shelf rather than inside `internal/typescript_language/suppression` because two kinds of
// reader need the same answer to "is this comment a directive": the suppression index, which decides
// what a directive silences, and a rule that reports on directives themselves
// (`@eslint-community/eslint-comments/require-description`). Rule packages may only import the
// shelf, so the grammar sits here and the suppression index imports it, which keeps the two readers
// agreeing by construction rather than by a copied list.
package directives

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/text"
)

// Directive spellings cohere honors, with identical grammar.
//
// `cohere-disable` is what new code writes. `eslint-disable` keeps working because hundreds of them
// already exist across the codebase this tool gates, written by the linter this replaces, and rewriting
// that corpus is not worth what it would cost. So both forms work, in all three shapes, with no
// migration. `oxlint-disable` is honored on the same reasoning, since oxlint is the gate actually being
// replaced.
//
// `verify-disable` is honored too, and for a smaller reason than the other two: it is what this tool
// was called before it was called Cohere, and a directive already written under the old name should
// not start failing because the binary was renamed. New code writes `cohere-disable`.
//
// Honoring the old spellings is not deference to the old tools. It is refusing to make a mechanical
// rename the price of switching linters, the same reasoning that keeps a rule enabled by giving it
// a narrow escape hatch, applied one level up to the tool itself.
//
// The grammar does not vary by spelling, so nothing downstream of parsing knows which one it read.
// That is the property that keeps this from becoming several code paths that drift.
//
// Whitespace in this grammar is JavaScript's, because ESLint's is: it trims with
// `String.prototype.trim` and ends the directive word at `\s`. Go's `strings.TrimSpace` counts the
// next-line character (`U+0085`) as space and the byte order mark (`U+FEFF`) as not, and JavaScript does
// the reverse, so a Go trim read 15 of 19 comments holding one of them, a no-break space after the
// word included, differently from ESLint (#z4nssqs, found by @system_adamic's stream P2).
const (
	// DirectiveCohere is the spelling new code should use.
	DirectiveCohere = "cohere-disable"

	// DirectiveVerify is what this tool's directives were called before the rename to Cohere.
	DirectiveVerify = "verify-disable"

	// DirectiveEslint is the spelling the existing corpus uses. Permanent, not transitional.
	DirectiveEslint = "eslint-disable"

	// DirectiveOxlint is the spelling of the gate Cohere replaces.
	DirectiveOxlint = "oxlint-disable"
)

// disableDirectives is every honored disable spelling.
var disableDirectives = []string{DirectiveCohere, DirectiveVerify, DirectiveEslint, DirectiveOxlint}

// enableDirectives closes a block, one per disable spelling.
var enableDirectives = []string{"cohere-enable", "verify-enable", "eslint-enable", "oxlint-enable"}

// spellingTails is what follows the tool's name in each spelling, once each: `-disable` and `-enable`.
var spellingTails = tailsOf(slices.Concat(disableDirectives, enableDirectives))

func tailsOf(spellings []string) []string {
	tails := []string{}
	for _, spelling := range spellings {
		tail := spelling[max(strings.LastIndexByte(spelling, '-'), 0):]
		if !slices.Contains(tails, tail) {
			tails = append(tails, tail)
		}
	}
	return tails
}

// MayHold reports whether a file's text holds an honored spelling's tail anywhere, in a comment or not. False means the
// file holds no directive and no range written as a line comment, so its comments need not be found.
func MayHold(sourceText string) bool {
	return slices.ContainsFunc(spellingTails, func(tail string) bool { return strings.Contains(sourceText, tail) })
}

// Scope is the span a disable directive covers.
type Scope int

const (
	// ScopeNextLine silences the line after the comment.
	ScopeNextLine Scope = iota

	// ScopeSameLine silences the line the comment sits on.
	ScopeSameLine

	// ScopeFile silences from the comment's own line to a matching enable, or to the end of the file.
	ScopeFile
)

// Disable is one parsed disable directive.
type Disable struct {
	Scope Scope

	// Rules are the rule names the comment named. Empty means blanket.
	Rules []string

	// Reason is the text after the first whitespace, two or more dashes, whitespace, trimmed. Empty
	// means the author did not say why.
	Reason string
}

// ParseDisable reads one comment's full source text, delimiters included, as a disable directive.
//
// The grammar, identical for every honored spelling:
//
//	<tool>-disable[-next-line|-line] [rule[, rule...]] [-- reason]
//
// Everything after the directive word is optional. No rules means blanket. No reason means the
// author did not say why, which is recorded rather than rejected.
func ParseDisable(commentText string) (Disable, bool) {
	body, reason := splitReason(stripCommentMarkers(commentText))

	rest, found := splitDirective(body)
	if !found {
		return Disable{}, false
	}

	scope, rest, valid := splitScope(rest)
	if !valid {
		return Disable{}, false
	}
	if scope == ScopeFile && isLineComment(commentText) {
		return Disable{}, false
	}

	return Disable{
		Scope:  scope,
		Rules:  parseRuleNames(text.TrimWhitespace(rest)),
		Reason: reason,
	}, true
}

// ParseEnable reads one comment's full source text as an enable directive, returning the rule names
// it closes. No names closes every open block.
func ParseEnable(commentText string) (rules []string, found bool) {
	if isLineComment(commentText) {
		return nil, false
	}
	body, _ := splitReason(stripCommentMarkers(commentText))

	for _, directive := range enableDirectives {
		if !strings.HasPrefix(body, directive) {
			continue
		}
		rest := body[len(directive):]
		// Same anchoring rule as a disable: the directive has to be the whole word.
		if !endsWord(rest) {
			continue
		}
		return parseRuleNames(text.TrimWhitespace(rest)), true
	}
	return nil, false
}

// OpensWithDisable reports whether a comment's body, its delimiters stripped and its leading whitespace trimmed, opens
// with an honored disable spelling, in any scope.
//
// A prefix test, looser than ParseDisable: `eslint-disabled` passes, and so does a range disable written as a line
// comment, which silences nothing. It is for a reader deciding whether moving code past a comment could move what a
// suppression covers, where reading prose as a suppression costs a fix and missing a suppression silences the wrong
// line. Reading the list here keeps that reader honoring the spellings the suppression index honors.
func OpensWithDisable(body string) bool {
	for _, directive := range disableDirectives {
		if strings.HasPrefix(body, directive) {
			return true
		}
	}
	return false
}

// LineCommentRange is a range directive written as a line comment, `// cohere-disable no-var` or
// `// eslint-enable`, which is no directive at all: a range opens and closes only in a block comment
// (isLineComment). It does nothing, so it is read to be reported, never silently passed over (#4yvrfnk).
type LineCommentRange struct {
	// Word is the directive word as written, such as `cohere-disable` or `eslint-enable`.
	Word string

	// Enable is whether the word closes a range rather than opening one.
	Enable bool

	// Rules are the names the comment wrote. Empty means every rule.
	Rules []string
}

// ParseLineCommentRange reads one comment's full source text as a range directive written as a line
// comment, in any honored spelling.
//
// Only a comment shaped like a directive counts: the word, then nothing, or names each of one word, then an
// optional reason. A name holding whitespace is no rule's name, so the comment is a sentence that opens with
// the word, and stays prose as isLineComment rules:
// `// eslint-disable + a banner keep this file as it is.` is not one.
func ParseLineCommentRange(commentText string) (LineCommentRange, bool) {
	if !isLineComment(commentText) {
		return LineCommentRange{}, false
	}
	body, _ := splitReason(stripCommentMarkers(commentText))

	word, rest, enable, found := splitRangeWord(body)
	if !found {
		return LineCommentRange{}, false
	}
	rules := parseRuleNames(text.TrimWhitespace(rest))
	for _, name := range rules {
		if strings.IndexFunc(name, text.IsWhitespace) >= 0 {
			return LineCommentRange{}, false
		}
	}
	return LineCommentRange{Word: word, Enable: enable, Rules: rules}, true
}

// splitRangeWord finds the bare disable word or an enable word at the start of a comment body, as a whole
// word. `-line` and `-next-line` follow a disable word with no space, so they are not the bare word, and a
// comment holding one is a directive ParseDisable reads.
func splitRangeWord(body string) (word string, rest string, enable bool, found bool) {
	for _, candidate := range disableDirectives {
		if strings.HasPrefix(body, candidate) && endsWord(body[len(candidate):]) {
			return candidate, body[len(candidate):], false, true
		}
	}
	for _, candidate := range enableDirectives {
		if strings.HasPrefix(body, candidate) && endsWord(body[len(candidate):]) {
			return candidate, body[len(candidate):], true, true
		}
	}
	return "", "", false, false
}

// The scope words of the directives honored here, in ESLint's vocabulary.
//
// Normalized to the `eslint-` spelling because that is the vocabulary upstream's
// `require-description` `ignore` option speaks, and because the grammar does not vary by spelling:
// `cohere-disable-next-line` and `eslint-disable-next-line` are the same directive to every reader.
const (
	ScopeWordDisable         = "eslint-disable"
	ScopeWordDisableLine     = "eslint-disable-line"
	ScopeWordDisableNextLine = "eslint-disable-next-line"
	ScopeWordEnable          = "eslint-enable"
)

// Recognize reports whether a comment is a directive the suppression index acts on, and which one.
//
// The input is one comment's full source text, delimiters included. The answer is the same parse
// the suppression index builds from, so a comment Recognize accepts is a comment that suppresses or
// closes a suppression in a real run, in any honored spelling.
func Recognize(commentText string) (scopeWord string, honored bool) {
	if parsed, isDisable := ParseDisable(commentText); isDisable {
		switch parsed.Scope {
		case ScopeNextLine:
			return ScopeWordDisableNextLine, true
		case ScopeSameLine:
			return ScopeWordDisableLine, true
		case ScopeFile:
			return ScopeWordDisable, true
		}
	}
	if _, isEnable := ParseEnable(commentText); isEnable {
		return ScopeWordEnable, true
	}
	return "", false
}

// splitDirective finds an honored directive word at the start of the comment body.
//
// Anchored at the start on purpose. A directive has to be the first thing in its comment to count,
// or every sentence that mentions one becomes a suppression. This codebase contains exactly such
// sentences, including one inside a lint rule's own documentation that reads "opt out explicitly
// with an eslint-disable."
func splitDirective(body string) (rest string, found bool) {
	for _, candidate := range disableDirectives {
		if strings.HasPrefix(body, candidate) {
			return body[len(candidate):], true
		}
	}
	return "", false
}

// splitScope reads the scope suffix and returns what follows it.
//
// The order of these cases is load-bearing and is the highest-consequence bug available in this
// file. `-next-line` must be tested before the bare form, or every next-line directive in the
// corpus reads as a file-level disable, each one silencing every rule for the remainder of its
// file, with nothing in the output saying so. Go's switch does not fall through, but the cases are
// still written longest-first so the ordering is visible to a reader rather than incidental.
func splitScope(rest string) (scope Scope, remainder string, valid bool) {
	switch {
	case strings.HasPrefix(rest, "-next-line"):
		return ScopeNextLine, rest[len("-next-line"):], endsWord(rest[len("-next-line"):])
	case strings.HasPrefix(rest, "-line"):
		return ScopeSameLine, rest[len("-line"):], endsWord(rest[len("-line"):])
	case endsWord(rest):
		// The bare, file-level form.
		return ScopeFile, rest, true
	}

	// The directive is a prefix of a longer word: `eslint-disable-nonsense`, or `eslint-disabled`.
	// Prose that merely contains a directive word must not silence a rule.
	return ScopeFile, "", false
}

// endsWord reports whether the directive word just read is a whole word: the comment ends, or
// JavaScript whitespace follows, as ESLint's `(?:\s|$)` after the word has it. A no-break space or a
// byte order mark ends the word, and the next-line character does not.
//
// Every scope needs it, not only the bare form. ESLint 10.8.1 reads none of these as a directive,
// measured: `eslint-disable-next-line, no-console`, `eslint-disable-next-lineno-console`, and
// `eslint-disable-lines no-console`. Without the check the first named `no-console` and the last
// named a rule `s no-console`, each suppressing what ESLint reports.
func endsWord(rest string) bool {
	if rest == "" {
		return true
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return text.IsWhitespace(first)
}

// splitReason separates a comment's directive from the ` -- reason` that may follow it, each trimmed.
//
// The separator is ESLint's, `/\s-{2,}\s/u` in `ConfigCommentParser`: whitespace, two or more dashes,
// whitespace, and the first match wins. Dashes touching either neighbor are text, so `a--b` is one
// rule name and `no-debugger --why` names a rule of that whole spelling, each matching nothing, as in
// ESLint (#w2ytm3q). Cutting at the first `--` anywhere read both as `no-debugger` with a reason, which
// silenced what ESLint reports.
//
// The search runs on the comment before it is trimmed, as ESLint's does, because the whitespace that
// closes the separator may be the comment's last character: `/* eslint-disable foo -- */` has a
// separator and `// eslint-disable-next-line foo --` does not, so there `foo --` is the rule's name.
func splitReason(value string) (directive string, reason string) {
	if start, end, found := reasonSeparator(value); found {
		return text.TrimWhitespace(value[:start]), text.TrimWhitespace(value[end:])
	}
	return text.TrimWhitespace(value), ""
}

// NamesSpan is where a disable directive's rule names stand in its comment's full text, delimiters included: from the
// first name's first byte to just past the last thing written before the reason, or before the comment's end. False for
// a comment that is no disable directive, or one that names no rule.
//
// The names are found by the parser's own steps, in the text the parser reads, which for a star-continued block is its
// lines joined into one with each line's `*` left out, and mapped back to the comment as written. A reader that
// rewrites a directive, the unused-disable fix, replaces these bytes and no others, so the directive's word, the
// reason, and the stars that open the lines around them stay as they are. One that searched the raw comment would miss
// the reason in `/* eslint-disable a\n *-- why */`, which the parser reads as `a -- why`, and would take the word for a
// name in `/*\n * eslint-disable a */`.
func NamesSpan(commentText string) (start int, end int, found bool) {
	body, offsets := stripCommentMarkersMapped(commentText, true)
	if separator, _, hasReason := reasonSeparator(body); hasReason {
		body = body[:separator]
	}
	// A comment that opens with no directive leaves no rest, and so no names.
	rest, _ := splitDirective(strings.TrimLeftFunc(body, text.IsWhitespace))
	_, rest, isWholeWord := splitScope(rest)
	names := strings.TrimLeftFunc(rest, text.IsWhitespace)
	if !isWholeWord || names == "" {
		return 0, 0, false
	}
	// names is the end of body, so its length says where it starts there.
	first := len(body) - len(names)
	last := first + len(text.TrimWhitespace(names)) - 1
	return offsets[first], offsets[last] + 1, true
}

// reasonSeparator finds the separator splitReason cuts at in a comment's untrimmed text between its
// delimiters: the byte offset of its first whitespace character and the offset just past its last.
//
// A hand scan rather than a regular expression, since every comment in every file passes through here,
// and the greedy dash run is exact: past the run the next character is not a dash, so a shorter run
// could not be followed by whitespace either.
func reasonSeparator(value string) (start int, end int, found bool) {
	for index := 0; index < len(value); {
		character, width := utf8.DecodeRuneInString(value[index:])
		dashes := index + width
		if text.IsWhitespace(character) {
			for dashes < len(value) && value[dashes] == '-' {
				dashes++
			}
			if dashes-(index+width) >= 2 && dashes < len(value) {
				after, afterWidth := utf8.DecodeRuneInString(value[dashes:])
				if text.IsWhitespace(after) {
					return index, dashes + afterWidth, true
				}
			}
		}
		index += width
	}
	return 0, 0, false
}

// parseRuleNames splits a comma-separated rule list, dropping empties.
//
// The corpus writes multi-rule lines: `nexus/consistency-require-type-suffix,
// nexus/consistency-no-abbreviated-identifier` on one comment. Splitting on comma rather than
// whitespace matters because that is what the corpus and ESLint both do: a whitespace split reads
// two rules as one unknown name, which matches nothing and silences nothing while looking like it
// silenced something.
//
// Each name is trimmed and then loses one pair of matching quotes, ESLint's `parseListConfig`, so
// `"no-debugger"` and `'no-debugger'` both name `no-debugger` (#w2ytm3q). The order is ESLint's too:
// `" no-debugger "` keeps its inner spaces and names nothing, and `""` is empty once unquoted and
// dropped, which leaves a directive naming no rule, a blanket, as ESLint reads it.
func parseRuleNames(list string) []string {
	if list == "" {
		return nil
	}
	names := []string{}
	for _, part := range strings.Split(list, ",") {
		if name := unquoteRuleName(text.TrimWhitespace(part)); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// unquoteRuleName removes one pair of matching quotes, `"` or `'`, from around a trimmed name.
//
// ESLint's `/^(?<quote>['"]?)(?<ruleId>.*)\k<quote>$/su`: mismatched quotes, or a quote at one end
// alone, leave the name as written.
func unquoteRuleName(name string) string {
	if len(name) >= 2 && (name[0] == '"' || name[0] == '\'') && name[len(name)-1] == name[0] {
		return name[1 : len(name)-1]
	}
	return name
}

// isLineComment reports whether a comment is the `//` form.
//
// A file-scope disable and an enable are directives only in a block comment. That is ESLint's
// grammar, measured on 10.8.1: `// eslint-disable no-console` neither silences `no-console` nor is
// read as a directive, and `// eslint-enable` closes nothing, while the same text in `/* */` does
// both. Only `-line` and `-next-line` work as line comments.
//
// A `//` form that counted would make a directive of prose: a build script can carry
// `// eslint-disable + a banner keep this file as it is.`, a sentence about a
// generated file, which would read as a file-wide disable. A sentence that silently disables a
// whole file is the gap cohere exists to close, and the parity doctrine is never worse than ESLint.
func isLineComment(commentText string) bool {
	return strings.HasPrefix(commentText, "//")
}

// stripCommentMarkers removes `//`, `/*`, `*/`, and any `*` continuation markers.
//
// A block comment spanning lines carries `*` at the start of each continuation line, and a
// suppression's reason often wraps. Joining those into one line before parsing is what lets a
// wrapped reason parse as a reason rather than as a truncated one. JSX `{/* ... */}` arrives here
// already unwrapped by the scanner, which returns the comment span rather than the braces.
func stripCommentMarkers(commentText string) string {
	body, _ := stripCommentMarkersMapped(commentText, false)
	return body
}

// stripCommentMarkersMapped is stripCommentMarkers, and with mapped set also the offset in commentText
// of each byte it returns. The space that joins two lines stands for no byte of the comment, so it maps
// to the line break it replaces.
//
// One function for both, so the text NamesSpan searches is the text the parser reads by
// construction, and the parser, which runs on every comment, pays for no offsets.
func stripCommentMarkersMapped(commentText string, mapped bool) (string, []int) {
	if strings.HasPrefix(commentText, "//") {
		return commentText[2:], spanOffsets(mapped, 2, len(commentText))
	}

	innerStart := len(commentText) - len(strings.TrimPrefix(commentText, "/*"))
	inner := strings.TrimSuffix(commentText[innerStart:], "*/")
	if !strings.Contains(inner, "\n") {
		return inner, spanOffsets(mapped, innerStart, innerStart+len(inner))
	}

	joined := strings.Builder{}
	var offsets []int
	lineStart := innerStart
	for index, line := range strings.Split(inner, "\n") {
		if index > 0 {
			joined.WriteByte(' ')
			offsets = append(offsets, spanOffsets(mapped, lineStart-1, lineStart)...)
		}
		trimmed := text.TrimWhitespace(line)
		content := strings.TrimPrefix(trimmed, "*")
		leading := len(line) - len(strings.TrimLeftFunc(line, text.IsWhitespace))
		contentStart := lineStart + leading + len(trimmed) - len(content)
		joined.WriteString(content)
		offsets = append(offsets, spanOffsets(mapped, contentStart, contentStart+len(content))...)
		lineStart += len(line) + 1
	}
	return joined.String(), offsets
}

// spanOffsets is the offsets from start up to end, or nil when no map was asked for.
func spanOffsets(mapped bool, start int, end int) []int {
	if !mapped {
		return nil
	}
	offsets := make([]int, 0, end-start)
	for offset := start; offset < end; offset++ {
		offsets = append(offsets, offset)
	}
	return offsets
}
