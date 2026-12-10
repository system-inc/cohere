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
	// A terminal protocol is built on ESC and BEL, so a pattern reading one matches them on purpose.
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
// upper one, so `[\x07-\x1b]` with BEL and ESC allowed still reports, since it matches the control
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
//
// A control character in a pattern is almost always a typo for the text that spells it: somebody
// meant to match the two characters and wrote an escape instead. Matching a control code on purpose
// is rare enough that saying so explicitly is cheap.
//
// # The rule is about spelling, not about the code point
//
// A raw control byte and its escape are the same character, and only the escape reports. `\t` is
// U+0009, a control character by value, and is silent. What is refused is writing a control code out
// by its number, so the predicate is how the character was spelled rather than what it matches.
//
// That is why this uses `regex_pattern.Walk`, whose `CharacterKind` records the spelling. The shelf
// doc names this rule as the reason that field exists: a walk reporting only values cannot express
// the distinction and would flag every `\n` in the tree.
//
// A raw control byte pasted into a pattern is silent too, matching upstream. That looks like an
// omission and is theirs; reproducing it keeps the differential clean, and arguing to change it is a
// separate question from porting it.
//
// # Escapes a project allows
//
// `allowedEscapes` names control characters a pattern may spell out, which upstream has no way to
// say. A terminal protocol opens every sequence with ESC and closes some with BEL, so a parser for
// one writes `\x1b` and `\x07` because matching them is its job. An allowed character is dropped
// from the finding by value, so `/\x1b\x00/` with ESC allowed still reports and names only `\x00`.
// A class range is allowed only when every control character it covers is (isAllowedEscape).
// The rule reports only a hexadecimal or unicode escape, so what the option allows is that escape.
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
				regex_pattern.Walk(pattern, regex_syntax.ParseRegexFlags(flags),
					func(character regex_pattern.Character) bool {
						if isSpelledControlCharacter(pattern, character) && !isAllowedEscape(allowed, character) {
							spelled = append(spelled, pattern[character.Start:character.End])
						}
						return true
					})

				if len(spelled) == 0 {
					return
				}

				// Pos() sits before leading trivia, so the literal's start is derived from its end.
				// Reading Pos() directly puts the finding on whatever comment precedes the literal,
				// which is a line a suppressing directive cannot reach.
				literalStart := node.End() - len(text)

				// The whole literal rather than one character, because the finding is about the
				// pattern and the characters it names may be far apart inside it.
				ruleContext.ReportRange(core.NewTextRange(literalStart, node.End()), rule.Message{
					Id: "noControlRegex",
					Description: fmt.Sprintf(
						"This regular expression spells out the control character %s. A control code "+
							"written by number is almost always a typo for the text that spells it, "+
							"and matching one on purpose is rare enough to be worth saying "+
							"explicitly.", strings.Join(spelled, ", ")),
				})
			},
		}
	},
}

// isSpelledControlCharacter reports whether a character is a control code written out by number.
//
// Three conditions, each excluding a real case rather than being defensive. The value has to be in
// the control range. The spelling has to be a hexadecimal or unicode escape, so a named escape like
// `\t` is silent even though it is a control character by value. And the null character written as
// `\0` is excluded by kind, since that is the character written as itself rather than as a number.
func isSpelledControlCharacter(pattern string, character regex_pattern.Character) bool {
	if character.Value > 0x1F {
		return false
	}

	// The spelling decides, and it subsumes the null case rather than needing an arm for it: `\0`
	// trims to `0`, which is neither prefix, so the character written as itself is excluded by the
	// same test that excludes `\t`. A `KindNull` check here compiled and changed no fixture, which
	// is how it was found to be unreachable rather than by reading.
	trimmed := strings.TrimLeft(pattern[character.Start:character.End], "\\")
	return strings.HasPrefix(trimmed, "x") || strings.HasPrefix(trimmed, "u")
}
