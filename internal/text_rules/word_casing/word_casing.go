// Package word_casing spells a name's initialisms as words: each run of capitals in a name is cut into words, and
// each word keeps its first capital and lowers the rest, so userID reads userId and JSONEncoder reads JsonEncoder.
//
// cohere-go/consistency-no-uppercase-initialism reports a name word casing changes and suggests the name it gives where
// its words are certain, and cohere's initialisms codemod writes that same name, so the rename the codemod makes is the
// one the rule asks for. It lives in its own package, importing nothing heavier than policy and
// internal/text_rules/shouting, so a rule of either language reads it without linking the other's checker.
package word_casing

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/text_rules/shouting"
	"github.com/system-inc/cohere/policy"
)

// WordCased is name with each run of capitals spelled as words, each word's first capital kept and the rest lowered.
// When the run is followed by a lower-case letter, its last capital opens that next word and stays, so JSONEncoder
// becomes JsonEncoder and a run of two before a word, IPhone or TKey, is one capital and a word and stays as it is,
// unless that letter is the v of a version, a word of its own that takes the capital, so IPv4 becomes IpV4
// (opensVersion). A run followed by a lone s that ends the word is a plural initialism, so IDs becomes Ids, unless the
// run's last capital and the s spell a word of their own, a short word after an initialism, so JSONIs becomes JsonIs,
// or a listed initialism after a one-letter word or after listed initialisms, so IOs stays as it is and APIOs becomes
// ApiOs (isPluralEnding). What is left of a run is split into the initialisms policy/Initialisms.json lists when they
// spell it whole, so HTTPAPIKey becomes HttpApiKey, and is one word when they don't. A word Initialisms.json's
// spellings list is spelled as listed wherever the name writes it, so SQLite becomes Sqlite and `IOS` becomes IOs, as
// IOs is left, and a capital before a form that turns to lower case is a word of its own, so XOAuth1 stays as it is
// (spellingInRun). A name with no initialism comes back unchanged, which is how the rule knows there is nothing to
// report. cohere's initialisms codemod spells names with it, so the rename the codemod writes is the one the rule
// suggests.
func WordCased(name string) string {
	wordCasedName, _ := wordCase(name)
	return wordCasedName
}

// SuggestedName is WordCased's name, and whether its words are certain, so a rule suggests it and a codemod writes it
// only when they are. One step of the fold is a guess: a run of capitals before a lower-case letter gives its last
// capital to the next word, `DOProvider` reading `DO` and Provider, and the run before it could as well end with that
// capital, `DOP` and rovider. The split is certain where it is no guess: the part before the last capital is one
// capital or listed initialisms spelled whole (JSONEncoder), or the dictionary, policy/Words.txt, knows the next word
// with that capital and not without it (Provider and not rovider, Of and not a lone f). Where it knows both, ABCart's
// Cart and art, or neither, IDXfrob's xfrob and frob, the name word casing gives is a guess, and a finding names none
// rather than a wrong one. Three more readings are guesses: a run of five capitals or more read whole that the
// dictionary doesn't know, `IMAGEURL` (readsWholeCertainly); a run of three or more before a digit, AppleRootCAG2
// (endsBeforeADigitUncertainly); and a run after a name's one opening lower-case letter, fAQs
// (followsAnOpeningLetterUncertainly), each unless listed initialisms spell the run whole. A listed spelling is
// certain, so SQLite, whose fold alone would be SqLite, is Sqlite, and so is a version, HTTPv2 being HttpV2.
func SuggestedName(name string) (string, bool) {
	return wordCase(name)
}

// IsScreamingWord reports a name in screaming case rather than spelling an initialism: capitals and digits, opening
// with a capital, with no lower-case letter and no underscore, holding a run of three capitals or more that neither
// listed initialisms nor a listed spelling's written form spell whole. `PORT`, `RED`, `IMAGEURL`, `TTS` and `DOS` are
// shouted words. `JSON`, `APIURL` and `APIOS` are listed initialisms, `OKLCH` and `IOS` listed spellings, and `DB`, a
// run of two, is one initialism or two one-letter words, never a shouted word, so each of those spells an initialism
// (the ruling on #asg9zrq). nexus/consistency-no-uppercase-initialism leaves a screaming word to
// nexus/consistency-no-screaming-snake-case as it leaves `MAX_RETRY_COUNT`, so no name is told its casing by both.
func IsScreamingWord(name string) bool {
	isScreaming := false
	for start := 0; start < len(name); {
		character := name[start]
		switch {
		case '0' <= character && character <= '9' && start > 0:
			start++
			continue
		case character < 'A' || character > 'Z':
			return false
		}
		end := start
		for end < len(name) && 'A' <= name[end] && name[end] <= 'Z' {
			end++
		}
		run := name[start:end]
		if len(run) >= 3 && initialismsOf([]rune(run)) == nil && !isListedSpellingWritten(run) {
			isScreaming = true
		}
		start = end
	}
	return isScreaming
}

// isListedSpellingWritten reports whether run is the written form of a spelling policy/Initialisms.json lists, as
// `OKLCH` is.
func isListedSpellingWritten(run string) bool {
	for _, spelling := range policy.Initialisms.SpellingsLongestFirst() {
		if spelling.Written == run {
			return true
		}
	}
	return false
}

// OpensWithListedWord reports whether name, which opens with a capital, opens with initialisms policy/Initialisms.json
// lists or with a word its spellings list, in capitals or as we spell it: HTTPClient, UiState, OAuthConfig. Capitals
// are read only where listed initialisms spell the whole run, so nothing is read in UIDValidity's `UID`, nor in
// OStream, whose S opens Stream.
func OpensWithListedWord(name string) bool {
	runes := []rune(name)
	for _, spelling := range policy.Initialisms.SpellingsLongestFirst() {
		if holdsWordAt(runes, 0, spelling.Written) || holdsWordAt(runes, 0, spelling.Spelled) {
			return true
		}
	}
	end := 0
	for end < len(runes) && unicode.IsUpper(runes[end]) {
		end++
	}
	if end == 1 {
		for end < len(runes) && unicode.IsLower(runes[end]) {
			end++
		}
		return policy.Initialisms.Has(strings.ToUpper(string(runes[:end])))
	}
	if end > 0 && end < len(runes) && unicode.IsLower(runes[end]) && !isPluralEnding(runes, 0, end) &&
		!opensVersion(runes, 0, end) {
		end--
	}
	return initialismsOf(runes[:end]) != nil
}

// wordCase is WordCased's walk, and whether every split it made is certain (SuggestedName).
func wordCase(name string) (string, bool) {
	// A run of one capital lowers nothing, since the walk lowers from the run's second capital on, so a name whose
	// capitals all stand alone comes back as it is. Nearly every name is one, and this answers it without the rune
	// copy and the string built back from it. A listed spelling's written form holds two capitals side by side, so no
	// such name holds one.
	if hasLoneCapitalsOnly(name) {
		return name, true
	}
	runes := []rune(name)
	isCertain := true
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
		// A listed spelling that opens inside the run ends the run there: what is before it is a run followed by a
		// capital, and the spelling is written as listed.
		if at, spelled, found := spellingInRun(runes, start, end); found {
			isCertain = isCertain && readsWholeCertainly(runes[start:at])
			lowerWords(runes, start, at)
			copy(runes[at:], spelled)
			start = at + len(spelled)
			continue
		}
		lowered := end
		if end < len(runes) && unicode.IsLower(runes[end]) && !isPluralEnding(runes, start, end) {
			if opensVersion(runes, start, end) {
				runes[end] = unicode.ToUpper(runes[end])
			} else {
				lowered = end - 1
				isCertain = isCertain && opensNextWordCertainly(runes, start, end)
			}
		}
		isCertain = isCertain && readsWholeCertainly(runes[start:lowered]) &&
			!endsBeforeADigitUncertainly(runes, start, end) && !followsAnOpeningLetterUncertainly(runes, start, lowered)
		lowerWords(runes, start, lowered)
		start = end
	}
	return string(runes), isCertain
}

// lowerWords spells the capitals from start to end as words: each word keeps its first capital and lowers the rest.
//
// Mutates: runes the capitals from start to end are lowered in place, the walk spelling the caller's copy.
func lowerWords(runes []rune, start int, end int) {
	wordStart := start
	for _, length := range wordLengths(runes[start:end]) {
		for index := wordStart + 1; index < wordStart+length; index++ {
			runes[index] = unicode.ToLower(runes[index])
		}
		wordStart += length
	}
}

// spellingInRun is where the first listed spelling opening inside the run of capitals from start to end begins, and
// its spelling of ours, the longest written form that fits at each place. A spelling fits where the name holds its
// written form whole and nothing lower-case follows, so SQLite is read in SQLiteAdapter and not in SQLiteral. A name
// already holding our spelling, Sqlite or IOs, needs no match here, since the fold leaves it as it is. A
// spelling opens after capitals of the same run only where its written form marks its own edge (marksItsOwnEdge), so
// the X of XOAuth1Credentials is a word of its own while `BIOS` is no B and `IOS`, nor `APIOS` an AP and `IOS`.
func spellingInRun(runes []rune, start int, end int) (int, []rune, bool) {
	for at := start; at < end; at++ {
		for _, spelling := range policy.Initialisms.SpellingsLongestFirst() {
			if holdsWordAt(runes, at, spelling.Written) && (at == start || marksItsOwnEdge(spelling.Written)) {
				return at, []rune(spelling.Spelled), true
			}
		}
	}
	return 0, nil, false
}

// marksItsOwnEdge reports whether a spelling's written form holds a lower-case letter, as OAuth's uth and SQLite's
// ite: the turn from capitals to lower case shows where the form's words lie, so capitals before it in the run can
// only be words of their own. A form in capitals alone, `IOS` or `OKLCH`, may as well be the tail of a longer
// initialism, `BIOS` or GPIOs, and opens only where the run does.
func marksItsOwnEdge(written string) bool {
	for _, character := range written {
		if unicode.IsLower(character) {
			return true
		}
	}
	return false
}

// holdsWordAt reports whether runes hold word from at, followed by the end of the name or by no lower-case letter.
func holdsWordAt(runes []rune, at int, word string) bool {
	index := at
	for _, character := range word {
		if index >= len(runes) || runes[index] != character {
			return false
		}
		index++
	}
	return index == len(runes) || !unicode.IsLower(runes[index])
}

// opensVersion reports whether the lower-case letter at end, right after the run of capitals from start, opens a
// version: a v followed by a digit, as in IPv4 and HTTPv2. A version is a word of its own, so the run before it keeps
// its last capital and the v takes one: IPv4 is IP and v4, IpV4, and UUIDv4 is UuidV4 (Kirk's ruling on #npb05mq). It
// is a rule and no listed spelling since any initialism takes a version, and a run of one capital is left, Av1 among
// the names whose capitals all stand alone.
func opensVersion(runes []rune, start int, end int) bool {
	return end-start >= 2 && runes[end] == 'v' && end+1 < len(runes) && unicode.IsDigit(runes[end+1])
}

// opensNextWordCertainly reports whether giving the last capital of the run from start to end to the lower-case word
// after it is certain (SuggestedName): the part before that capital is one capital, or listed initialisms spelled
// whole, or the dictionary knows the next word with the capital and not without it.
func opensNextWordCertainly(runes []rune, start int, end int) bool {
	wordEnd := end
	for wordEnd < len(runes) && unicode.IsLower(runes[wordEnd]) {
		wordEnd++
	}
	// One lower-case letter and digits after a run of two or more, as HTTPx2, are no word a person would give the
	// run's last capital to: nobody reading the name cuts HTTP. Only a v opens a version (opensVersion), so any
	// other such letter leaves the split a guess, and a guess gets no spelling.
	if end-start >= 2 && wordEnd-end == 1 && wordEnd < len(runes) && unicode.IsDigit(runes[wordEnd]) {
		return false
	}
	part := runes[start : end-1]
	if len(part) < 2 || initialismsOf(part) != nil {
		return true
	}
	rest := string(runes[end:wordEnd])
	opening := string(unicode.ToLower(runes[end-1])) + rest
	words := policy.KnownWords()
	// The dictionary lists every letter as a word, so a rest of one letter, IDOf's f, would always read as one, and the
	// run before it would always read whole. One letter after a run is no word of its own in a name.
	return words.Has(opening) && (len(rest) < 2 || !words.Has(rest))
}

// longestWholeInitialism is the most capitals a run the list can't spell whole is read as one initialism by.
// Initialisms run to four letters nearly always, `CSV` and `OCSP`, and the longer ones a name spells are listed,
// `ASCII` and `CDATA`, so a longer run is more likely words written together: Image and Url in `IMAGEURL`, Queue and
// Id in `QUEUEID`.
const longestWholeInitialism = 4

// readsWholeCertainly reports whether reading run, capitals word casing lowers, as the words wordLengths gives is
// certain (SuggestedName). It is, where listed initialisms spell the run whole, or the run is four capitals or fewer
// and so one initialism, or the dictionary knows the run as one word, `ALBUM` reading album. A longer run read whole
// is a guess: `IMAGEURL` could as well be Image and Url as Imageurl, and a finding names no spelling rather than a
// wrong one.
func readsWholeCertainly(run []rune) bool {
	if len(run) <= longestWholeInitialism || initialismsOf(run) != nil {
		return true
	}
	return policy.KnownWords().Has(strings.ToLower(string(run)))
}

// endsBeforeADigitUncertainly reports a run of three capitals or more, the list can't spell whole, right before a
// digit, as AppleRootCAG2's `CAG` before 2: its last capital and the digits may be a word of their own, a
// generation's G2, or the run's last letter, so CaG2 and Cag2 are equally likely and the split is a guess. A listed
// run before a digit, `SHA256`, is certain, and so is a run of two, `MD5`, which is one initialism or two one-letter
// words and either way spelled Md5.
func endsBeforeADigitUncertainly(runes []rune, start int, end int) bool {
	return end-start >= 3 && end < len(runes) && unicode.IsDigit(runes[end]) && initialismsOf(runes[start:end]) == nil
}

// followsAnOpeningLetterUncertainly reports a run of two capitals or more the list can't spell whole, which word
// casing lowers whole, right after a name's one opening lower-case letter, as fAQs's `AQ`: the letter may be the
// initialism's own, `FAQ` lowered at the name's start for camel case, or a word of its own, so fAqs is a guess. A
// listed run after the letter, aURL, is certain.
func followsAnOpeningLetterUncertainly(runes []rune, start int, lowered int) bool {
	return start == 1 && unicode.IsLower(runes[0]) && lowered-start >= 2 && initialismsOf(runes[start:lowered]) == nil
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
//     word), or after listed initialisms that spell the rest of the run whole, as in APIOs, an API operating system,
//     where API and OS are its words.
//
// Where both readings fit, APIs or UIs, the run is the plural, and IDs is one, since DS is no listed initialism. So is
// XYOs, where OS is listed but XY is neither one capital nor listed initialisms, and the run is safer read whole.
func isPluralEnding(runes []rune, start int, end int) bool {
	if runes[end] != 's' || (end+1 < len(runes) && unicode.IsLower(runes[end+1])) {
		return false
	}
	if initialismsOf(runes[start:end]) != nil {
		return true
	}
	shortWord := string([]rune{runes[end-1], unicode.ToUpper(runes[end])})
	isWordAfterInitialisms := shouting.IsShoutedTwoLetterWord(shortWord) && initialismsOf(runes[start:end-1]) != nil
	isInitialismAfterWords := policy.Initialisms.Has(shortWord) &&
		(end-1-start == 1 || initialismsOf(runes[start:end-1]) != nil)
	return !isWordAfterInitialisms && !isInitialismAfterWords
}
