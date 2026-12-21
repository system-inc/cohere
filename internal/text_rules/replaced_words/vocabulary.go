package replaced_words

import (
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
)

// Vocabulary is the file's entries in its order. A name is reported for the first entry one of its words holds.
type Vocabulary struct {
	Entries []*Entry
}

// Holds reports whether the name holds any replaced word's letters in any case, which every name Find reports does,
// since each of its words is a piece of it. It allocates nothing, so a rule asks it of every name before cutting one
// into words.
func (vocabulary *Vocabulary) Holds(name string) bool {
	for _, entry := range vocabulary.Entries {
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
// more capitals and nothing else is passed over (isCapitals), and each entry is found inside a word, in any case.
func (vocabulary *Vocabulary) FindInWords(words []string) (Finding, bool) {
	for _, word := range words {
		if isCapitals(word) {
			continue
		}
		for _, entry := range vocabulary.Entries {
			if containsFold(word, entry.Word) {
				return Finding{Entry: entry, Word: word}, true
			}
		}
	}
	return Finding{}, false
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
