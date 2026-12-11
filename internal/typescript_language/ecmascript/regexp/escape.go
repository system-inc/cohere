package regexp

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/system-inc/cohere/modules/unicode_properties"
)

// escapeKind says what a backslash escape names, which is what decides how the
// rewrite may use it: a character may bound a range, a set cannot, and an
// assertion is not a character at all. Characters and property sets may be
// widened under `i`.
type escapeKind uint8

const (
	// escapeRune names one character.
	escapeRune escapeKind = iota
	// escapeSet names a set of characters: `\d`, `\w`, `\s` and their negations,
	// and a `\p{…}` property escape.
	escapeSet
	// escapeAssertion names a position rather than a character: `\b` and `\B`,
	// and only outside a character class.
	escapeAssertion
	// escapeBackreference names an earlier group: `\1`, `\k<name>`.
	escapeBackreference
)

// setKind tells apart the sets whose ECMAScript membership the rewrite has to
// spell out from the ones regexp2 already reads the same way.
type setKind uint8

const (
	setOther setKind = iota
	setWord
	setNonWord
	setProperty
)

// decodedEscape is one backslash escape read the way JavaScript reads it.
//
// width counts the bytes the escape spans after the backslash, which is not
// always the whole of what follows: a `\c` that no control letter completes is
// no escape at all under Annex B, and comes back as a backslash of width none,
// leaving the `c` to be read as the character it is.
type decodedEscape struct {
	kind      escapeKind
	set       setKind
	character rune
	width     int
	negated   bool
	property  string
}

// escapeContext is what an escape's meaning depends on besides its own text.
// A `\b` is a boundary out in the pattern and a backspace inside a character
// class; a `\1` is a backreference where a first group exists and an octal
// escape where none does; and `u` decides both which syntax is legal and, for
// several escapes, what the legal syntax means.
type escapeContext struct {
	unicode bool
	inClass bool
	groups  int
	named   bool
}

// syntaxCharacters is what `u` narrows an identity escape down to, alongside
// `/`. Without `u`, Annex B lets a backslash stand before nearly anything.
const syntaxCharacters = `^$\.*+?()[]{}|`

// decodeEscape reads the escape whose backslash ends at `index`, returning what it
// names. An escape JavaScript itself rejects comes back as an error rather than
// as text for regexp2 to judge, which reads a different syntax.
func decodeEscape(source string, index int, escaping escapeContext) (decodedEscape, error) {
	if index >= len(source) {
		return decodedEscape{}, fmt.Errorf(`%w: \ at the end of the pattern`, ErrorUnsupportedSyntax)
	}
	character, size := utf8.DecodeRuneInString(source[index:])

	switch character {
	case 'u':
		return decodeUnicodeEscape(source, index, size, escaping)
	case 'x':
		return decodeFixedHex(source, index, size, 2, escaping)
	case 'n':
		return decodedEscape{character: '\n', width: size}, nil
	case 'r':
		return decodedEscape{character: '\r', width: size}, nil
	case 't':
		return decodedEscape{character: '\t', width: size}, nil
	case 'f':
		return decodedEscape{character: '\f', width: size}, nil
	case 'v':
		return decodedEscape{character: '\v', width: size}, nil
	case 'c':
		return decodeControlEscape(source, index, size, escaping)
	case 'd', 'D', 's', 'S':
		return decodedEscape{kind: escapeSet, width: size}, nil
	case 'w':
		return decodedEscape{kind: escapeSet, set: setWord, width: size}, nil
	case 'W':
		return decodedEscape{kind: escapeSet, set: setNonWord, width: size}, nil
	case 'p', 'P':
		return decodePropertyEscape(source, index, size, escaping)
	case 'b':
		if escaping.inClass {
			// Inside a class a `\b` is a backspace, which is the one place the
			// two readings of the escape part ways.
			return decodedEscape{character: '\b', width: size}, nil
		}
		return decodedEscape{kind: escapeAssertion, width: size}, nil
	case 'B':
		if escaping.inClass {
			return identityEscape(character, size, escaping)
		}
		return decodedEscape{kind: escapeAssertion, width: size, negated: true}, nil
	case 'k':
		// `\k<name>` is read whole before this. What is left is a `\k` naming
		// nothing, which Annex B reads as the letter, but only in a pattern
		// that opens no named group, since one that does makes the reference
		// mandatory.
		if escaping.named {
			return decodedEscape{}, fmt.Errorf(`%w: \k naming no group`, ErrorUnsupportedSyntax)
		}
		return identityEscape(character, size, escaping)
	}

	if character >= '0' && character <= '9' {
		return decodeNumericEscape(source, index, escaping)
	}
	return identityEscape(character, size, escaping)
}

// decodeUnicodeEscape reads `\uXXXX`, or `\u{X…}` where the `u` flag spells it.
func decodeUnicodeEscape(source string, index int, size int, escaping escapeContext) (decodedEscape, error) {
	if escaping.unicode && strings.HasPrefix(source[index+size:], "{") {
		end := strings.IndexByte(source[index+size:], '}')
		if end < 0 {
			return decodedEscape{}, fmt.Errorf(`%w: \u{ that no } closes`, ErrorUnsupportedSyntax)
		}
		value, parseError := strconv.ParseUint(source[index+size+1:index+size+end], 16, 32)
		if parseError != nil || value > unicode.MaxRune {
			return decodedEscape{}, fmt.Errorf(`%w: \u{…} naming no character`, ErrorUnsupportedSyntax)
		}
		return decodedEscape{character: rune(value), width: size + end + 1}, nil
	}
	return decodeFixedHex(source, index, size, 4, escaping)
}

// decodeFixedHex reads the fixed-width hexadecimal escapes, `\xXX` and
// `\uXXXX`. Without `u`, one that no hex digits complete is not an error but an
// identity escape, so `/\x/` matches an `x`, and under `index` an `X` as well.
func decodeFixedHex(source string, index int, size int, digits int, escaping escapeContext) (decodedEscape, error) {
	start := index + size
	if start+digits <= len(source) {
		if value, parseError := strconv.ParseUint(source[start:start+digits], 16, 32); parseError == nil {
			return decodedEscape{character: rune(value), width: size + digits}, nil
		}
	}
	if escaping.unicode {
		return decodedEscape{}, fmt.Errorf(`%w: \%.1s naming no character`, ErrorUnsupportedSyntax, source[index:])
	}
	character, _ := utf8.DecodeRuneInString(source[index:])
	return decodedEscape{character: character, width: size}, nil
}

// decodeControlEscape reads `\cX`, the control character an ASCII letter names.
func decodeControlEscape(source string, index int, size int, escaping escapeContext) (decodedEscape, error) {
	if letter := index + size; letter < len(source) {
		character := source[letter]
		// Annex B widens the letter a character class takes to a digit or an
		// underscore, which is the one place the two productions differ.
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			!escaping.unicode && escaping.inClass && (character >= '0' && character <= '9' || character == '_') {
			return decodedEscape{character: rune(character % 32), width: size + 1}, nil
		}
	}
	if escaping.unicode {
		return decodedEscape{}, fmt.Errorf(`%w: \c naming no control character`, ErrorUnsupportedSyntax)
	}
	// Annex B: with no control letter after it the backslash is not an escape
	// at all and stands for itself, leaving the `c` to be read on its own.
	return decodedEscape{character: '\\', width: 0}, nil
}

// decodePropertyEscape reads `\p{…}` and `\P{…}`, which name a set out of
// Unicode's tables. Only the `u` flag spells them; without it `.NET` would still
// read a property where JavaScript reads the letter.
func decodePropertyEscape(source string, index int, size int, escaping escapeContext) (decodedEscape, error) {
	if !escaping.unicode {
		return identityEscape(rune(source[index]), size, escaping)
	}
	if !strings.HasPrefix(source[index+size:], "{") {
		return decodedEscape{}, fmt.Errorf(`%w: \%.1s naming no property`, ErrorUnsupportedSyntax, source[index:])
	}
	end := strings.IndexByte(source[index+size:], '}')
	if end < 0 {
		return decodedEscape{}, fmt.Errorf(`%w: \%.1s{ that no } closes`, ErrorUnsupportedSyntax, source[index:])
	}
	// The name belongs to the escape: `\p{Script=Greek}`. Taking it along keeps
	// the walk from reading the letters in it as text and widening them.
	name := source[index+size+1 : index+size+end]
	if _, ok := unicode_properties.Lookup(name); !ok {
		return decodedEscape{}, fmt.Errorf("%w: unknown Unicode property %q", ErrorUnsupportedSyntax, name)
	}
	return decodedEscape{
		kind:     escapeSet,
		set:      setProperty,
		width:    size + end + 1,
		property: name,
		negated:  source[index] == 'P',
	}, nil
}

// decodeNumericEscape reads an escape a digit opens, which is a backreference,
// a NUL, or one of Annex B's legacy octal escapes depending on the digits, on
// where it sits, and on how many groups the pattern opens.
func decodeNumericEscape(source string, index int, escaping escapeContext) (decodedEscape, error) {
	if source[index] == '0' && !isDecimalDigit(source, index+1) {
		return decodedEscape{character: 0, width: 1}, nil
	}
	// A number no group answers to is not a backreference at all, and Annex B
	// reads the same text as an escaped character instead. Inside a class there
	// is no backreference to read in the first place.
	if source[index] != '0' && !escaping.inClass {
		if value, width := decimalEscape(source, index); value <= escaping.groups {
			return decodedEscape{kind: escapeBackreference, width: width}, nil
		}
	}
	if escaping.unicode {
		return decodedEscape{}, fmt.Errorf(`%w: \%.1s`, ErrorUnsupportedSyntax, source[index:])
	}
	if character, width := decodeLegacyOctal(source, index); width > 0 {
		return decodedEscape{character: character, width: width}, nil
	}
	// `\8` and `\9`, which no octal escape spells.
	return decodedEscape{character: rune(source[index]), width: 1}, nil
}

// decimalEscape reads the whole run of digits a backreference is numbered with,
// counting past what any pattern could hold rather than overflowing.
func decimalEscape(source string, index int) (int, int) {
	const tooMany = 1 << 20
	value, width := 0, 0
	for isDecimalDigit(source, index+width) {
		if value < tooMany {
			value = value*10 + int(source[index+width]-'0')
		}
		width++
	}
	return value, width
}

// decodeLegacyOctal reads the octal escape Annex B keeps for a pattern without
// `u`, which spans up to three digits and never overruns one byte.
func decodeLegacyOctal(source string, index int) (rune, int) {
	if source[index] < '0' || source[index] > '7' {
		return 0, 0
	}
	digits := 3
	if source[index] > '3' {
		digits = 2
	}
	value, width := rune(source[index]-'0'), 1
	for width < digits && index+width < len(source) && source[index+width] >= '0' && source[index+width] <= '7' {
		value = value*8 + rune(source[index+width]-'0')
		width++
	}
	return value, width
}

// identityEscape reads a backslash standing before a character that carries no
// escape of its own. Annex B lets it stand before nearly anything; `u` narrows
// it to the characters a pattern would otherwise read as syntax.
func identityEscape(character rune, size int, escaping escapeContext) (decodedEscape, error) {
	if escaping.unicode &&
		!strings.ContainsRune(syntaxCharacters, character) &&
		character != '/' &&
		(!escaping.inClass || character != '-') {
		return decodedEscape{}, fmt.Errorf(`%w: \%c`, ErrorUnsupportedSyntax, character)
	}
	return decodedEscape{character: character, width: size}, nil
}

func isDecimalDigit(source string, index int) bool {
	return index < len(source) && source[index] >= '0' && source[index] <= '9'
}

// countGroups reads how many capturing groups a pattern opens and whether any
// of them is named, which is what a `\1` and a `\k` are read against.
func countGroups(source string) (int, bool) {
	count, named := 0, false
	inClass := false
	for index := 0; index < len(source); {
		switch source[index] {
		case '\\':
			_, size := utf8.DecodeRuneInString(source[index+1:])
			index += 1 + size
			continue
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '(':
			if inClass {
				break
			}
			rest := source[index+1:]
			switch {
			case !strings.HasPrefix(rest, "?"):
				count++
			case strings.HasPrefix(rest, "?<") && !strings.HasPrefix(rest, "?<=") && !strings.HasPrefix(rest, "?<!"):
				count++
				named = true
			}
		}
		_, size := utf8.DecodeRuneInString(source[index:])
		index += size
	}
	return count, named
}
