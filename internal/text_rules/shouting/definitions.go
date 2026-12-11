package shouting

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// An acronym a text spells out once passes everywhere in that text, before its definition or after: Retrieval Augmented
// Generation (`RAG`) teaches the reader what `RAG` means. nexus's findDefinedAcronyms, read the same way here, so a
// comment ESLint passes for its definition cohere passes too.

// definitionSkippableWords are the small words a spelled-out acronym may leave out: the "of" in Bureau of Labor
// Statistics (`BLS`). nexus's definitionSkippableWords, word for word.
var definitionSkippableWords = map[string]bool{
	"of": true, "and": true, "the": true, "for": true, "to": true, "in": true, "on": true, "a": true, "an": true,
	"with": true, "by": true, "at": true, "or": true,
}

var (
	// definitionAcronym is an acronym in parentheses, alone, with a plural's `s` allowed: `(RAG)`, `(LLMs)`.
	definitionAcronym = regexp.MustCompile(`\(\s*([A-Z]{2,})s?\s*\)`)
	// definitionWord is one word of the spelled-out words: letters and digits, with a possessive or a contraction kept
	// whole, so a hyphen or a slash between two parts makes each part its own word.
	definitionWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’]\p{L}+)*`)
)

// FindDefinedAcronyms is the acronyms text spells out, each of which passes everywhere in it. A definition inside code
// or quotes counts for nothing, since what is masked there is not the writer's prose.
func FindDefinedAcronyms(text string) map[string]bool {
	return definedAcronymsIn(maskCodeQuotesAndCommands(text))
}

// definedAcronymsIn is the acronyms a text defines, read from a copy with its code, quotes and commands already
// blanked.
//
// A definition is the spelled-out words, then the acronym alone in parentheses. The words are read back from the
// parenthesis to the sentence's last break, a stop, a colon or a bracket, across line breaks and a comment's gutter, so
// a definition a comment wrapped still counts.
func definedAcronymsIn(maskedText string) map[string]bool {
	// Every definition holds a parenthesis, and most comments hold none.
	if !strings.Contains(maskedText, "(") {
		return nil
	}
	var definedAcronyms map[string]bool
	for _, match := range definitionAcronym.FindAllStringSubmatchIndex(maskedText, -1) {
		acronym := maskedText[match[2]:match[3]]
		before := maskedText[:match[0]]
		sentence := before[strings.LastIndexAny(before, ".!?;:()[]")+1:]
		if !spellsOutAcronym(acronym, definitionWord.FindAllString(sentence, -1)) {
			continue
		}
		if definedAcronyms == nil {
			definedAcronyms = map[string]bool{}
		}
		definedAcronyms[acronym] = true
	}
	return definedAcronyms
}

// spellsOutAcronym reports whether an acronym's letters are, in order, the initials of the words that end at the
// parenthesis.
//
// The last word must give the last letter, and each letter before it comes from an earlier word, with only skippable
// small words allowed between two that give letters. A small word may give a letter too, so Department of Energy
// (`DOE`) reads its `of`. Letters compare without case. nexus's spellsOutAcronym, with each answer kept, so a sentence
// of small words before a long acronym is read once per letter and word rather than once per way to choose them.
func spellsOutAcronym(acronym string, words []string) bool {
	letters := strings.ToLower(acronym)
	type place struct{ letterIndex, wordIndex int }
	answers := map[place]bool{}
	// spellsThrough reports whether letters 0 through letterIndex can be read from the words, with words[wordIndex]
	// giving the last of them.
	var spellsThrough func(letterIndex int, wordIndex int) bool
	spellsThrough = func(letterIndex int, wordIndex int) bool {
		if answer, known := answers[place{letterIndex, wordIndex}]; known {
			return answer
		}
		answer := false
		if initialOf(words[wordIndex]) == rune(letters[letterIndex]) {
			answer = letterIndex == 0
			for previousIndex := wordIndex - 1; !answer && previousIndex >= 0; previousIndex-- {
				if spellsThrough(letterIndex-1, previousIndex) {
					answer = true
				}
				if !definitionSkippableWords[strings.ToLower(words[previousIndex])] {
					break
				}
			}
		}
		answers[place{letterIndex, wordIndex}] = answer
		return answer
	}
	return len(words) > 0 && spellsThrough(len(letters)-1, len(words)-1)
}

// initialOf is a word's first letter in lowercase.
func initialOf(word string) rune {
	initial, _ := utf8.DecodeRuneInString(word)
	return unicode.ToLower(initial)
}
