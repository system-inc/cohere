// Package word_casing spells a name's initialisms as words: each run of capitals in a name is cut into words, and
// each word keeps its first capital and lowers the rest, so userID reads userId and JSONEncoder reads JsonEncoder.
//
// cohere-go/consistency-no-uppercase-initialism reports a name word casing changes and suggests the name it gives,
// and cohere's initialisms codemod writes that same name, so the rename the codemod makes is the one the rule asks
// for. It lives in its own package, importing nothing heavier than policy and internal/text_rules/shouting, so a rule
// of either language reads it without linking the other's checker.
package word_casing

import (
	"unicode"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/text_rules/shouting"
	"github.com/system-inc/cohere/policy"
)

// WordCased is name with each run of capitals spelled as words, each word's first capital kept and the rest lowered.
// When the run is followed by a lower-case letter, its last capital opens that next word and stays, so JSONEncoder
// becomes JsonEncoder and a run of two before a word, IPv4 or TKey, is one capital and a word and stays as it is. A
// run followed by a lone s that ends the word is a plural initialism, so IDs becomes Ids, unless the run's last capital
// and the s spell a word of their own, a short word after an initialism, so JSONIs becomes JsonIs, or a listed
// initialism after a one-letter word, so IOs stays as it is (isPluralEnding). What is left of a run
// is split into the initialisms policy/Initialisms.json lists when they spell it whole, so HTTPAPIKey becomes
// HttpApiKey, and is one word when they don't. A name with no initialism comes back unchanged, which is how the rule
// knows there is nothing to report. cohere's initialisms codemod spells names with it, so the rename the codemod
// writes is the one the rule suggests.
func WordCased(name string) string {
	// A run of one capital lowers nothing, since the walk lowers from the run's second capital on, so a name whose
	// capitals all stand alone comes back as it is. Nearly every name is one, and this answers it without the rune
	// copy and the string built back from it.
	if hasLoneCapitalsOnly(name) {
		return name
	}
	runes := []rune(name)
	start := 0
	for start < len(runes) {
		if !unicode.IsUpper(runes[start]) {
			start++
			continue
		}
		end := start
		for end < len(runes) && unicode.IsUpper(runes[end]) {
			end++
		}
		lowered := end
		if end < len(runes) && unicode.IsLower(runes[end]) && !isPluralEnding(runes, start, end) {
			lowered = end - 1
		}
		// Each word of the run keeps its first capital and lowers the rest.
		wordStart := start
		for _, length := range wordLengths(runes[start:lowered]) {
			for index := wordStart + 1; index < wordStart+length; index++ {
				runes[index] = unicode.ToLower(runes[index])
			}
			wordStart += length
		}
		start = end
	}
	return string(runes)
}

// wordLengths is the lengths of run's words: the listed initialisms it splits into, or the whole run as one word when
// they don't spell it whole.
func wordLengths(run []rune) []int {
	if lengths := initialismsOf(run); lengths != nil {
		return lengths
	}
	return []int{len(run)}
}

// initialismsOf is the lengths of the initialisms policy/Initialisms.json lists that spell run whole, the longest that
// fits taken at each place, so a listed HTTPS stays whole rather than HTTP and a lone S. It is nil when some place
// starts no listed initialism of two or more capitals, so a run the list can't spell whole is never cut at a guess.
func initialismsOf(run []rune) []int {
	var lengths []int
	for start := 0; start < len(run); {
		length := len(run) - start
		for length >= 2 && !policy.Initialisms.Has(string(run[start:start+length])) {
			length--
		}
		if length < 2 {
			return nil
		}
		lengths = append(lengths, length)
		start += length
	}
	return lengths
}

// hasLoneCapitalsOnly is whether name is ASCII with no two capitals side by side. Only an ASCII name is read here,
// where a byte is a rune and a capital is `A` to `Z`, exactly what unicode.IsUpper calls upper case below
// utf8.RuneSelf; a name with any other byte goes to WordCased's walk, which reads its runes.
func hasLoneCapitalsOnly(name string) bool {
	previousIsCapital := false
	for index := range len(name) {
		if name[index] >= utf8.RuneSelf {
			return false
		}
		isCapital := 'A' <= name[index] && name[index] <= 'Z'
		if isCapital && previousIsCapital {
			return false
		}
		previousIsCapital = isCapital
	}
	return true
}

// isPluralEnding is whether the lower-case letter at end, right after the run of capitals from start, is an s that
// makes the run a plural initialism: an s that ends its word, at the end of the name or before a rune that is no
// lower-case letter, as URLsToFetch's s is. The run's last capital and the s are a word of their own instead, so the
// run is no plural, in two shapes, each only where the whole run is no listed initialism:
//
//   - a short word the shouting vocabulary names, after a run of listed initialisms, as in JSONIs, where Is is the
//     word after JSON;
//   - a listed initialism after one capital, which is a one-letter word, as in IOs, where I and OS are the words of
//     iOS (Kirk's ruling on #npb05mq: each word takes one capital, so two capitals touch only after a one-letter
//     word).
//
// Where both readings fit, APIs or UIs, the run is the plural, and IDs is one, since DS is no listed initialism.
func isPluralEnding(runes []rune, start int, end int) bool {
	if runes[end] != 's' || (end+1 < len(runes) && unicode.IsLower(runes[end+1])) {
		return false
	}
	if initialismsOf(runes[start:end]) != nil {
		return true
	}
	shortWord := string([]rune{runes[end-1], unicode.ToUpper(runes[end])})
	isWordAfterInitialisms := shouting.IsShoutedTwoLetterWord(shortWord) && initialismsOf(runes[start:end-1]) != nil
	isInitialismAfterOneLetterWord := policy.Initialisms.Has(shortWord) && end-1-start == 1
	return !isWordAfterInitialisms && !isInitialismAfterOneLetterWord
}
