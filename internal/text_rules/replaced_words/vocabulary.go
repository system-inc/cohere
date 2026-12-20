package replaced_words

import (
	"strings"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/folder_words"
)

// Vocabulary is the file's entries in its order. A name is reported for the first entry one of its words holds.
type Vocabulary struct {
	Entries []*Entry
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
// says door and `indoor` does not; any other entry is found inside a word. A word that, with the words after it, spells
// one of the entry's OtherSystemNames is another system's name, and is passed over for that entry.
func (vocabulary *Vocabulary) FindInWords(words []string) (Finding, bool) {
	for index, word := range words {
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
			if holds && !spellsOtherSystemName(words[index:], entry.OtherSystemNames) {
				return Finding{Entry: entry, Word: word}, true
			}
		}
	}
	return Finding{}, false
}

// spellsOtherSystemName reports whether words, from their first, spell one of names, each lowercase letters, in any
// case and whole: a run of words joined, from the first, ends exactly where the name does, so `Door` `Dash` and
// `doordash` spell doordash and `Door` `Dashboard` does not.
func spellsOtherSystemName(words []string, names []string) bool {
	for _, name := range names {
		length := 0
		for _, word := range words {
			if length+len(word) > len(name) || !matchesFoldAt(word, 0, name[length:length+len(word)]) {
				break
			}
			length += len(word)
			if length == len(name) {
				return true
			}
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
// and `door_rows` hold door opening a word, and `indoor`, `outdoor` and `backdoor` do not.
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
