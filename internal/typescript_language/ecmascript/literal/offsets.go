// Package literal answers questions about the text a string literal holds, where the bytes on disk
// and the value the program receives are two different strings.
//
// Lifted out of `internal/rules/core/no_misleading_character_class.go`, where three rules reached
// past a package boundary for a private helper. Its second caller probed it against its own corpus
// before building on it and found a live defect, which is the argument for it having a home: a
// helper two rules deep in another rule's file is one nobody thinks to test independently.
package literal

import (
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/regex_syntax"
)

// CookedToRaw maps each byte offset in a cooked string onto its offset in the raw source.
//
// The returned slice has one more entry than the cooked string is long, so the end offset of the
// last character is addressable. A nil return means the two texts could not be walked together,
// which happens when the cooked value is not what this scanner would produce from the raw one.
//
// The raw text may be a string literal's body or a template literal's, and the two cook by the same
// rules except where a template's raw text carries a bare carriage return, which a string's cannot,
// so one walk serves both without being told which it holds.
//
// Only the escapes that can appear in the patterns this rule reads are decoded. Anything else falls
// through to the single-character case, and a mismatch there returns nil rather than a wrong answer.
func CookedToRaw(raw string, cooked string) []int {
	offsets := make([]int, 0, len(cooked)+1)
	rawIndex, cookedIndex := 0, 0

	for rawIndex < len(raw) && cookedIndex < len(cooked) {
		// A line continuation is a backslash and a line terminator, and ECMAScript defines both its
		// string value and its template value as the empty sequence, so it produces no cooked byte
		// and claims no offset. The cooked character after it points past it. Counting it as one
		// character, the way any other backslash escape is, shifted every offset after it by one.
		if continuation := lineContinuationWidth(raw, rawIndex); continuation > 0 {
			rawIndex += continuation
			continue
		}
		// A bare carriage return can only be a template's, where a string's would not have parsed,
		// and a template's value turns both CR and CRLF into a single LF. Compared byte for byte
		// against that LF it never matched, and CRLF spends two raw bytes on the one cooked byte.
		if raw[rawIndex] == '\r' {
			if cooked[cookedIndex] != '\n' {
				return nil
			}
			offsets = append(offsets, rawIndex)
			rawIndex++
			if rawIndex < len(raw) && raw[rawIndex] == '\n' {
				rawIndex++
			}
			cookedIndex++
			continue
		}
		var width int
		switch {
		case raw[rawIndex] == '\\' && rawIndex+1 < len(raw):
			width = escapeWidthInStringLiteral(raw, rawIndex)
		default:
			// A raw character carries its own UTF-8 width. Taking one byte here and comparing it
			// against a multi-byte cooked rune is what made every mapping fail: the two texts agree
			// and the comparison did not.
			_, runeWidth := utf8.DecodeRuneInString(raw[rawIndex:])
			if runeWidth == 0 {
				return nil
			}
			width = runeWidth
		}
		// Every cooked byte this raw token produced points back at the token's first byte, so a
		// span starting inside a decoded escape starts at the backslash.
		produced := cookedBytesProducedBy(raw[rawIndex:rawIndex+width], cooked[cookedIndex:])
		if produced == 0 {
			return nil
		}
		for count := 0; count < produced; count++ {
			offsets = append(offsets, rawIndex)
		}
		rawIndex += width
		cookedIndex += produced
	}
	if cookedIndex != len(cooked) {
		return nil
	}
	// The end offset is where the last cooked character ends, which is before any line continuation
	// trailing it: `'a  b\<newline>'` cooks to `a  b`, and its `b` ends at raw 4, not past the
	// continuation that produced nothing.
	end := rawIndex
	for rawIndex < len(raw) {
		continuation := lineContinuationWidth(raw, rawIndex)
		if continuation == 0 {
			break
		}
		rawIndex += continuation
	}
	// Leftover raw is not wrong on its own, which is why this is not simply `rawIndex != len(raw)`.
	// A surrogate pair spends twelve raw bytes on one four byte rune, so `[\uD83D\uDC4D]`
	// legitimately exhausts cooked with six raw bytes still to go, and the strict form rejects the
	// case this rule exists for. A trailing lone backslash is the one tail refused: it has nothing to
	// escape, so the texts cannot be the same literal's.
	//
	// Found by a mutation sweep in no-regex-spaces, which adopted this mapper and probed it against
	// its own corpus before building on it. The first form of this check was the strict one and it
	// broke two of this rule's own fixtures, which is how the distinction got measured.
	if rawIndex == len(raw)-1 && raw[rawIndex] == '\\' {
		return nil
	}
	offsets = append(offsets, end)
	return offsets
}

// lineContinuationWidth returns how many raw bytes the line continuation starting at index spans,
// or zero when there is none there.
//
// A line continuation is a backslash followed by any one line terminator sequence, in a string and
// a template alike: LF, CR, CRLF, U+2028 or U+2029. CRLF is one sequence, so its backslash takes
// both bytes, and the two separators are three bytes each in UTF-8.
func lineContinuationWidth(raw string, index int) int {
	if raw[index] != '\\' || index+1 >= len(raw) {
		return 0
	}
	switch raw[index+1] {
	case '\n':
		return 2
	case '\r':
		if index+2 < len(raw) && raw[index+2] == '\n' {
			return 3
		}
		return 2
	}
	if strings.HasPrefix(raw[index+1:], "\u2028") || strings.HasPrefix(raw[index+1:], "\u2029") {
		return 1 + len("\u2028")
	}
	return 0
}

// escapeWidthInStringLiteral returns how many raw bytes a backslash escape occupies.
func escapeWidthInStringLiteral(raw string, index int) int {
	switch raw[index+1] {
	case 'u':
		if index+2 < len(raw) && raw[index+2] == '{' {
			closing := strings.IndexByte(raw[index+3:], '}')
			if closing >= 0 {
				return 3 + closing + 1
			}
			return 2
		}
		if index+5 < len(raw) && regex_syntax.AllHexDigits(raw[index+2:index+6]) {
			return 6
		}
		return 2
	case 'x':
		if index+3 < len(raw) && regex_syntax.IsHexDigit(raw[index+2]) &&
			regex_syntax.IsHexDigit(raw[index+3]) {
			return 4
		}
		return 2
	case '0', '1', '2', '3', '4', '5', '6', '7':
		// A legacy octal escape, which sloppy-mode source may still carry and which upstream's
		// corpus uses deliberately: `"[ \\ufe\60f]"` spells the `0` of a variation selector as
		// `\60` so that the escape only appears after the string is cooked. Up to three digits, and
		// a leading digit above three caps the run at two.
		width := 2
		limit := 3
		if raw[index+1] > '3' {
			limit = 2
		}
		for width < limit+1 && index+width < len(raw) && raw[index+width] >= '0' &&
			raw[index+width] <= '7' {
			width++
		}
		return width
	}
	// A backslash before anything else escapes that one character, and the character may be several
	// bytes. `\👍` is five raw bytes producing four cooked ones, and returning two here desynced the
	// walk on every case upstream wrote to exercise exactly this.
	_, runeWidth := utf8.DecodeRuneInString(raw[index+1:])
	if runeWidth == 0 {
		return 2
	}
	return 1 + runeWidth
}

// cookedBytesProducedBy returns how many bytes of the remaining cooked text one raw token produced.
//
// The comparison is by value rather than by rule: whatever the token decodes to must be a prefix of
// what is left, and if it is not, the walk has lost sync and the caller declines. Deciding it this
// way rather than by re-deriving each escape's meaning keeps this from becoming a second, subtly
// different string-literal decoder living next to the parser's.
func cookedBytesProducedBy(rawToken string, remainingCooked string) int {
	if rawToken == "" || remainingCooked == "" {
		return 0
	}
	if rawToken[0] != '\\' {
		_, width := utf8.DecodeRuneInString(remainingCooked)
		if width == 0 || width > len(rawToken) || rawToken[:width] != remainingCooked[:width] {
			return 0
		}
		return width
	}
	// A decoded escape produces one rune, whose encoded width is what it contributed.
	_, width := utf8.DecodeRuneInString(remainingCooked)
	if width == 0 {
		return 0
	}
	return width
}
