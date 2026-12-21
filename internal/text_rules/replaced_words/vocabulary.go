package replaced_words

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/folder_words"
)

// Vocabulary is the file's entries in its order. A name is reported for the first entry one of its words holds.
type Vocabulary struct {
	Entries []*Entry
}

// InLanguage is the vocabulary's entries naming language, in their order, the vocabulary that language's rule reads.
func (vocabulary *Vocabulary) InLanguage(language Language) *Vocabulary {
	inLanguage := &Vocabulary{}
	for _, entry := range vocabulary.Entries {
		if slices.Contains(entry.Languages, language) {
			inLanguage.Entries = append(inLanguage.Entries, entry)
		}
	}
	return inLanguage
}

// Holds reports whether the name holds any replaced word's letters in any case, a whole-word entry's only where they
// could be a word of their own and an opening entry's only where they could open one, which every name Find reports
// does, since each of its words is a piece of it. It allocates nothing, so a rule asks it of every name before cutting
// one into words, and `format`, `platform` or `indoor` costs it no more than a name without the letters.
func (vocabulary *Vocabulary) Holds(name string) bool {
	for _, entry := range vocabulary.Entries {
		if entry.WholeWord {
			if holdsWholeFold(name, entry.Word) {
				return true
			}
			continue
		}
		if entry.OpensWord {
			if holdsOpeningFold(name, entry.Word) {
				return true
			}
			continue
		}
		if containsFold(name, entry.Word) {
			return true
		}
	}
	return false
}

// Find is the first of a name's words that holds a replaced word, the name cut into words as file_name_words.WordsOf
// cuts it, and false when none does.
func (vocabulary *Vocabulary) Find(name string) (Finding, bool) {
	if !vocabulary.Holds(name) {
		return Finding{}, false
	}
	return vocabulary.FindInWords(file_name_words.WordsOf(name))
}

// FindInWords is Find for a name already cut into words, as a file's name is (file_name_words.Words). A word of two or
// more capitals and nothing else is passed over (isCapitals). A whole-word entry is found only as a word itself, in
// any case, so `Orm` and `orm` say orm and `format` does not; an opening entry only at a word's start, so `Doorway`
// says `door` and `indoor` does not; any other entry is found inside a word. A name holding one of the entry's
// AllowedSegments is not read for that entry (allowsSegment), as an abbreviation's allowed segment exempts a name, so
// a `door` beside DoorDash's name in one name, `doorDashDoor`, goes unread too.
func (vocabulary *Vocabulary) FindInWords(words []string) (Finding, bool) {
	// The words spelled as one identifier, built on the first entry with allowed segments a word holds, since nearly
	// every name holds none.
	identifier := ""
	for _, word := range words {
		if isCapitals(word) {
			continue
		}
		for _, entry := range vocabulary.Entries {
			var holds bool
			switch {
			case entry.WholeWord:
				holds = strings.EqualFold(word, entry.Word)
			case entry.OpensWord:
				holds = len(word) >= len(entry.Word) && matchesFoldAt(word, 0, entry.Word)
			default:
				holds = containsFold(word, entry.Word)
			}
			if !holds {
				continue
			}
			if len(entry.AllowedSegments) > 0 {
				if identifier == "" {
					identifier = file_name_words.Identifier(words)
				}
				if allowsSegment(entry, identifier) {
					continue
				}
			}
			return Finding{Entry: entry, Word: word}, true
		}
	}
	return Finding{}, false
}

// InComments is the vocabulary's entries read in a comment's prose too (Entry.InComments), in their order, the
// vocabulary a rule's comment arm reads.
func (vocabulary *Vocabulary) InComments() *Vocabulary {
	inComments := &Vocabulary{}
	for _, entry := range vocabulary.Entries {
		if entry.InComments {
			inComments.Entries = append(inComments.Entries, entry)
		}
	}
	return inComments
}

// ProseFinding is a replaced word in a comment's prose: the finding, and the prose token holding it, as the text spells
// it and where it starts there, so a finding covers `doorName` whole as a name's finding covers the name.
type ProseFinding struct {
	Finding
	Token  string
	Offset int
}

// FindInProse is each replaced word in a comment's prose, text masked first so code and quotes are blanked, one
// finding for each token holding one, in the text's order. A token is a run of ASCII letters, digits and underscores,
// the shape a name takes in a sentence, so `front-door` is two tokens and `DoorDash's` reads as `DoorDash`. Each
// token is read as Find reads a name: an opening entry only where it opens a word, an allowed segment against the
// token's identifier spelling, and a word in capitals passed over, so `indoor`, `DoorDashClient` and `DOOR` say
// nothing and `doors` and `Doorway` say `door`.
func (vocabulary *Vocabulary) FindInProse(text string) []ProseFinding {
	var findings []ProseFinding
	start := -1
	for index := 0; index <= len(text); index++ {
		if index < len(text) && isTokenCharacter(text[index]) {
			if start < 0 {
				start = index
			}
			continue
		}
		if start < 0 {
			continue
		}
		token := text[start:index]
		tokenStart := start
		start = -1
		if !vocabulary.Holds(token) {
			continue
		}
		if finding, found := vocabulary.FindInWords(file_name_words.WordsOf(token)); found {
			findings = append(findings, ProseFinding{Finding: finding, Token: token, Offset: tokenStart})
		}
	}
	return findings
}

// isTokenCharacter reports whether a character continues a prose token: an ASCII letter, a digit or an underscore.
func isTokenCharacter(character byte) bool {
	return isLetter(character) || ('0' <= character && character <= '9') || character == '_'
}

// allowsSegment reports whether a name, spelled as one identifier (file_name_words.Identifier), holds one of the
// entry's allowed segments, read as policy/Abbreviations.json's are and closing a word too
// (abbreviation.HoldsClosedAllowedSegment), so `DoorDashboard` holds none. The identifier spelling is the one the
// abbreviation file rules read segments against, so `DoorDashApi`, `doorDashApi`, `door_dash_api` and `DoorDashApi.ts`
// each read as one listed spelling of DoorDash.
func allowsSegment(entry *Entry, identifier string) bool {
	for _, allowed := range entry.AllowedSegments {
		if abbreviation.HoldsClosedAllowedSegment(identifier, allowed.Segment) {
			return true
		}
	}
	return false
}

// isCapitals reports whether a word is two or more ASCII capitals and nothing else, the spelling of another system's
// constant or of an initialism.
func isCapitals(word string) bool {
	if len(word) < 2 {
		return false
	}
	for index := range len(word) {
		if word[index] < 'A' || word[index] > 'Z' {
			return false
		}
	}
	return true
}

// containsFold reports whether text holds word, a lowercase ASCII word, with each of text's letters in either case.
func containsFold(text string, word string) bool {
	for start := 0; start+len(word) <= len(text); start++ {
		if matchesFoldAt(text, start, word) {
			return true
		}
	}
	return false
}

// holdsWholeFold reports whether text holds word, a lowercase ASCII word, in either case, where
// file_name_words.WordsOf could cut it out as a word of its own: each end is the text's end, a character that is no
// letter, or a turn of case (folder_words.IsCaseBoundary). `OrmAdapter`, `userOrm` and `orm_rows` hold orm whole, and
// `format`, `platform` and `transformer` do not. A turn of case inside the letters is not asked, so the answer may be
// yes where WordsOf would cut the letters apart, which only costs Find a look.
func holdsWholeFold(text string, word string) bool {
	for start := 0; start+len(word) <= len(text); start++ {
		if !matchesFoldAt(text, start, word) {
			continue
		}
		end := start + len(word)
		closesWord := end == len(text) || !isLetter(text[end]) || folder_words.IsCaseBoundary(text, end)
		if opensWordAt(text, start) && closesWord {
			return true
		}
	}
	return false
}

// holdsOpeningFold reports whether text holds word, a lowercase ASCII word, in either case, where
// file_name_words.WordsOf would open a word on it (opensWordAt), whatever follows. `doorName`, `Doorway`, `HTTPDoor`
// and `door_rows` hold `door` opening a word, and `indoor`, `outdoor` and `backdoor` do not.
func holdsOpeningFold(text string, word string) bool {
	for start := 0; start+len(word) <= len(text); start++ {
		if matchesFoldAt(text, start, word) && opensWordAt(text, start) {
			return true
		}
	}
	return false
}

// opensWordAt reports whether file_name_words.WordsOf opens a word at start: the text's start, after a character that
// is no letter, or at a turn of case (folder_words.IsCaseBoundary).
func opensWordAt(text string, start int) bool {
	return start == 0 || !isLetter(text[start-1]) || folder_words.IsCaseBoundary(text, start)
}

// matchesFoldAt reports whether text holds word, a lowercase ASCII word, at start, with each of text's letters in
// either case.
func matchesFoldAt(text string, start int, word string) bool {
	for offset := range len(word) {
		character := text[start+offset]
		if character >= 'A' && character <= 'Z' {
			character += 'a' - 'A'
		}
		if character != word[offset] {
			return false
		}
	}
	return true
}

// isLetter reports whether a character is an ASCII letter, the only character file_name_words.WordsOf keeps in a word.
func isLetter(character byte) bool {
	return ('a' <= character && character <= 'z') || ('A' <= character && character <= 'Z')
}
