package core

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/regex_pattern"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/regex_syntax"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// NoControlRegexOptions is cohere's option surface for a rule ESLint gives none. Upstream's schema is
// `[]`, so the option element loads through the `allowedEscapes` extension in option_schema.
type NoControlRegexOptions struct {
	// AllowedEscapes names control characters a pattern may write as a hexadecimal or unicode
	// escape, each entry one character from U+0000 to U+001F, as `"\u001b"` for the escape character.
	// A terminal protocol is built on `ESC` and `BEL`, so a pattern reading one matches them on purpose.
	AllowedEscapes []string `json:"allowedEscapes"`
}

// DecodeNoControlRegexOptions decodes the option object strictly and refuses an entry that is not
// one control character. An entry of two characters, or of a printable one, allows nothing the rule
// would report, so loading it would leave a config that reads as an allowance and does nothing.
func DecodeNoControlRegexOptions(raw []byte) (NoControlRegexOptions, error) {
	decoded, decodeOptionsError := rule.DecodeOptionsInto[NoControlRegexOptions]()(raw)
	if decodeOptionsError != nil {
		return NoControlRegexOptions{}, decodeOptionsError
	}
	for _, entry := range decoded.AllowedEscapes {
		characters := []rune(entry)
		if len(characters) != 1 || characters[0] > 0x1F {
			return NoControlRegexOptions{}, fmt.Errorf(
				"allowedEscapes lists %q, and each entry must be one control character from U+0000 to "+
					"U+001F, written in JSON as \"\\u001b\"", entry)
		}
	}
	return decoded, nil
}

// allowedEscapedControlCharacters is the set of control characters the options allow, by value.
func allowedEscapedControlCharacters(options rule.Given[NoControlRegexOptions]) map[uint32]bool {
	allowed := map[uint32]bool{}
	parsed, isParsed := options.Read()
	if !isParsed {
		return allowed
	}
	for _, entry := range parsed.AllowedEscapes {
		for _, character := range entry {
			allowed[uint32(character)] = true
		}
	}
	return allowed
}

// isAllowedEscape reports whether every control character a spelled character covers is allowed. A
// single character covers itself; a class range covers each code point from its lower endpoint to its
// upper one, so `[\x07-\x1b]` with `BEL` and `ESC` allowed still reports, since it matches the control
// characters between them as well.
func isAllowedEscape(allowed map[uint32]bool, character regex_pattern.Character) bool {
	upper := max(character.Value, min(character.Maximum, 0x1F))
	for value := character.Value; value <= upper; value++ {
		if !allowed[value] {
			return false
		}
	}
	return true
}

// NoControlRegex flags a control character spelled out inside a regular expression.
//
//	valid:   /x1f/
//	valid:   /\t/
//	valid:   /\0/
//	invalid: /\x1f/
//	invalid: /\u{1F}/u
//	invalid: the escape character written raw inside the slashes
//
// A control character in a pattern is almost always a typo for the text that spells it: somebody
// meant to match the two characters and wrote an escape instead. Matching a control code on purpose
// is rare enough that saying so explicitly is cheap.
//
// # The rule is about spelling, not about the code point
//
// Two spellings report: a hexadecimal or unicode escape, and the control character written raw, a
// literal byte from U+0000 to U+001F inside the literal. `\t` is U+0009, a control character by
// value, and is silent, as are `\0` and `\cA`. What is refused is a control code written out by its
// number or pasted in where no reader can see it, so the predicate is how the character was spelled
// rather than what it matches. A class range reports when either endpoint does, each judged by its
// own spelling, so `[\t-\x1f]` reports and `[\t-\n]` does not, and the finding names the range as
// it was written.
//
// That is why this uses `regex_pattern.Walk`, whose `CharacterKind` records the spelling. The shelf
// doc names this rule as the reason that field exists: a walk reporting only values cannot express
// the distinction and would flag every `\n` in the tree.
//
// The raw arm is upstream's: its `onCharacter` reports a character whose first source code point
// is the control character itself (`codePointAt(start) === cp`) beside the `\x` and `\u` spellings.
// A raw character escaped by a backslash is an identity escape, which upstream's test does not
// match either, so it stays silent. A raw character is named in the finding as `\x1b`, as upstream
// names it, since the byte itself would print as nothing.
//
// # Escapes a project allows
//
// `allowedEscapes` names control characters a pattern may spell out, which upstream has no way to
// say. A terminal protocol opens every sequence with `ESC` and closes some with `BEL`, so a parser for
// one writes `\x1b` and `\x07` because matching them is its job. An allowed character is dropped
// from the finding by value, so `/\x1b\x00/` with ESC allowed still reports and names only `\x00`.
// A class range is allowed only when every control character it covers is (isAllowedEscape).
// What the option allows is that escape: the same character written raw still reports, since the
// reason to allow ESC is a pattern that reads as `\x1b`, and a raw one reads as nothing.
//
// # One finding per pattern, not per character
//
// A pattern holding three control characters reports once and names all three. Upstream batches the
// same way, which is why its 57 failing inputs produce 34 diagnostics. A port reporting per
// character disagrees with the snapshot on every multi-character case while passing any fixture
// written from the input list alone.
var NoControlRegex = rule.Rule[NoControlRegexOptions]{
	Name: "no-control-regex",
	Run: func(ruleContext rule.Context, options rule.Given[NoControlRegexOptions]) rule.Listeners {
		allowed := allowedEscapedControlCharacters(options)
		return rule.Listeners{
			ast.KindRegularExpressionLiteral: func(node *ast.Node) {
				text := node.Text()

				pattern, flags := regex_syntax.PatternAndFlags(text)
				if pattern == "" {
					return
				}

				var spelled []string
				var raw []string
				regex_pattern.Walk(pattern, regex_syntax.ParseRegexFlags(flags),
					func(character regex_pattern.Character) bool {
						if !isReportedCharacter(character) {
							return true
						}
						written := pattern[character.Start:character.End]
						if isWrittenRaw(character) {
							raw = append(raw, visibleControlCharacters(written))
							return true
						}
						if !isAllowedEscape(allowed, character) {
							spelled = append(spelled, written)
						}
						return true
					})

				if len(spelled) == 0 && len(raw) == 0 {
					return
				}

				// Pos() sits before leading trivia, so the literal's start is derived from its end.
				// Reading Pos() directly puts the finding on whatever comment precedes the literal,
				// which is a line a suppressing directive cannot reach.
				literalStart := node.End() - len(text)

				// The whole literal rather than one character, because the finding is about the
				// pattern and the characters it names may be far apart inside it.
				ruleContext.ReportRange(core.NewTextRange(literalStart, node.End()), rule.Message{
					Id:          "noControlRegex",
					Description: controlRegexDescription(spelled, raw),
				})
			},
		}
	},
}

// controlRegexDescription says what the pattern holds: the control characters spelled out by number,
// then those written raw, each in its own sentence since the two call for different fixes.
func controlRegexDescription(spelled []string, raw []string) string {
	var sentences []string
	if len(spelled) > 0 {
		sentences = append(sentences, fmt.Sprintf(
			"This regular expression spells out the control character %s. A control code written by "+
				"number is almost always a typo for the text that spells it, and matching one on purpose "+
				"is rare enough to be worth saying explicitly.", strings.Join(spelled, ", ")))
	}
	if len(raw) > 0 {
		subject := "This regular expression"
		if len(spelled) > 0 {
			subject = "It also"
		}
		sentences = append(sentences, fmt.Sprintf(
			"%s holds the control character %s written raw, which reads as nothing in review. Write it "+
				"as an escape, and allow that escape in allowedEscapes if the pattern matches it on "+
				"purpose.", subject, strings.Join(raw, ", ")))
	}
	return strings.Join(sentences, " ")
}

// isWrittenRaw reports whether a reported character holds a control code written as itself, a
// literal byte from U+0000 to U+001F in the pattern, at either endpoint of a class range. Such a
// character is named in the raw sentence and no allowance covers it.
func isWrittenRaw(character regex_pattern.Character) bool {
	if character.Kind == regex_pattern.KindSymbol && character.Value <= 0x1F {
		return true
	}
	return character.IsRange && character.MaximumKind == regex_pattern.KindSymbol && character.Maximum <= 0x1F
}

// visibleControlCharacters writes each control byte in a span as `\x1b`, upstream's spelling in its
// message, so a raw character names itself in the finding rather than printing as nothing. A
// control character is one byte in UTF-8, so a byte below U+0020 is never part of a longer rune.
func visibleControlCharacters(span string) string {
	var builder strings.Builder
	for index := 0; index < len(span); index++ {
		if span[index] <= 0x1F {
			fmt.Fprintf(&builder, "\\x%02x", span[index])
			continue
		}
		builder.WriteByte(span[index])
	}
	return builder.String()
}

// isReportedCharacter reports whether a character, or either endpoint of a class range, is a
// control code the rule refuses. Each endpoint is judged by its own spelling, as upstream's
// `onCharacter` is called once per endpoint, so `[\t-\x1f]` reports for its upper endpoint though
// its lower one is a named escape.
func isReportedCharacter(character regex_pattern.Character) bool {
	if isReportedSpelling(character.Value, character.Kind) {
		return true
	}
	return character.IsRange && isReportedSpelling(character.Maximum, character.MaximumKind)
}

// isReportedSpelling reports whether one written character is a control code spelled the way the
// rule refuses.
//
// Two conditions, each excluding a real case rather than being defensive. The value has to be in
// the control range. The spelling has to be a hexadecimal or unicode escape, or the character
// written raw, so a named escape like `\t`, the null written as `\0`, a control letter like `\cA`
// and a raw character after a backslash are all silent though each is a control character by value.
// A `\x` or `\u` that is not followed by digits is an identity escape of the letter, whose value is
// past the control range, so the kind alone is enough once the value is.
func isReportedSpelling(value uint32, kind regex_pattern.CharacterKind) bool {
	if value > 0x1F {
		return false
	}
	switch kind {
	case regex_pattern.KindSymbol, regex_pattern.KindHexadecimalEscape, regex_pattern.KindUnicodeEscape:
		return true
	}
	return false
}
