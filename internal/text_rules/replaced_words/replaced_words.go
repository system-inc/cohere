// Package replaced_words is the words we have replaced, read from cohere's policy/ReplacedWords.json, and the one
// reading of a name against them: which word of the name holds a word we have replaced (#rdj544w).
//
// A replaced word is not an abbreviation. An abbreviation is short for one spelling, and is judged only as a whole
// camelCase word, so `Buffer` never reads as `Buf`. A replaced word is a word we stopped using, along with
// every word built on it, so it is read inside any word of a name: `refetchTickets`, `isRefetching`, `fetchedAt`,
// `fetcher` and `prefetch-helpers.ts` each hold `fetch`. Its finding says what we write instead, in the
// entry's own message, and never calls the word an abbreviation.
//
// An entry marked whole-word is read as an abbreviation is, only as a whole word of the name, for a word whose
// letters sit inside our ordinary words: `OrmAdapter`, `userOrm` and `UserOrm.ts` say orm, and `format`,
// `platform`, `normalize` and `transformer` never do. An entry marked opening a word is found only where it opens one,
// for a word our ordinary words end on: `door`, `doorway`, `doorName` and `DoorKeeper` say `door`, and `indoor`,
// `outdoor` and `backdoor` never do.
//
// A word of two or more capitals and nothing else is never read. It spells another system's constant, as
// `GIT_NO_LAZY_FETCH` and `FETCH_HEAD` are git's, or an initialism, as file_name_words.Identifier keeps one whole.
//
// Each entry names the languages it is read in, since a word we replaced in one language's code can be an
// ordinary word in another's: fetch is the platform's function in TypeScript and git's verb in Go. Each language's
// rule reads its own vocabulary, TypeScript, Go or Swift, the entries naming that language, so one name is judged
// alike wherever the three read the same entry.
//
// nexus/consistency-no-replaced-word and cohere-go/consistency-no-replaced-word read it, for a declared name and for
// a file's name, and cohere-swift/consistency-no-replaced-word reads a port of it over the same file compiled in.
// Where a name sits, and whose it is, is each rule's to decide; this package reads only letters.
package replaced_words

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/policy"
)

// vocabularyFile is the file's shape. Unknown keys are refused when it is read, so a misspelled key is a startup
// failure rather than an entry that silently says nothing.
type vocabularyFile struct {
	About         string  `json:"about"`
	ReplacedWords []Entry `json:"replacedWords"`
}

// Entry is one replaced word.
type Entry struct {
	// Word is the replaced word, lowercase letters a to z.
	Word string `json:"word"`
	// Message is what a finding says after naming the word: what we write instead, and why.
	Message string `json:"message"`
	// Reason is why the word is replaced, for the next reader of the file. No finding prints it.
	Reason string `json:"reason"`
	// WholeWord says the word is found only as a whole word of a name, never inside one, for a word whose letters
	// sit inside ordinary words, as orm's do in `format` and `platform`. Absent, it is false, and the word is read
	// inside any word, as fetch is.
	WholeWord bool `json:"wholeWord"`
	// OpensWord says the word is found only where it opens a word of a name, as the whole word or the start of a longer
	// one, for a word ordinary words end on, as `door` is in `indoor` and `backdoor`. Absent, it is false. An entry
	// sets it or WholeWord, never both.
	OpensWord bool `json:"opensWord"`
	// AllowedSegments are proper nouns holding the word, in policy/Abbreviations.json's shape and read as its are, and
	// closing a word too (abbreviation.HoldsClosedAllowedSegment), against the name spelled as one identifier
	// (file_name_words.Identifier): a name holding one is not read for this entry. `DoorDash` and `doorDash` keep
	// `DoorDashApi`, `doorDashApi` and `DoorDashClient.ts` from saying `door`, and `DoorDashboard` still says it, since
	// neither closes a word there.
	AllowedSegments []abbreviation.AllowedSegment `json:"allowedSegments"`
	// Languages are the languages whose rule reads the entry, at least one, each once.
	Languages []Language `json:"languages"`
	// InComments says each of those rules reads the word in a comment's prose too, not only in a name, for a word that
	// names nothing but the retired idea in any sentence of ours, as `door` does. Absent, it is false: fetch in "fetch
	// the file" is ordinary English, so a comment saying it says nothing.
	InComments bool `json:"inComments"`
}

// Language is a language whose rule reads an entry, spelled as the file spells it.
type Language string

const (
	// LanguageTypeScript is read by nexus/consistency-no-replaced-word.
	LanguageTypeScript Language = "TypeScript"
	// LanguageGo is read by cohere-go/consistency-no-replaced-word.
	LanguageGo Language = "Go"
	// LanguageSwift is read by cohere-swift/consistency-no-replaced-word, through its port of this package.
	LanguageSwift Language = "Swift"
)

// languages are the languages an entry may name.
var languages = []Language{LanguageTypeScript, LanguageGo, LanguageSwift}

// Finding is a name's word holding a replaced word.
type Finding struct {
	// Entry is the replaced word the name holds.
	Entry *Entry
	// Word is the name's own word holding it, as the name spells it: `Refetching` in `isRefetching`.
	Word string
}

// Policy is policy's file, read once. An invalid file panics at startup, which is the loud failure: a vocabulary read
// wrongly would quietly judge less than it appears to.
var Policy = mustLoad(policy.ReplacedWordsFile(), abbreviation.Policy)

// TypeScript, Go and Swift are Policy's entries each language's rule reads, in the file's order. Swift's is read here
// only to hold the port to it.
var (
	TypeScript = Policy.InLanguage(LanguageTypeScript)
	Go         = Policy.InLanguage(LanguageGo)
	Swift      = Policy.InLanguage(LanguageSwift)
)

// TypeScriptComments and GoComments are the entries each language's comment arm reads, those of its vocabulary read in
// a comment's prose too (Entry.InComments).
var (
	TypeScriptComments = TypeScript.InComments()
	GoComments         = Go.InComments()
)

func mustLoad(data []byte, abbreviations *abbreviation.Vocabulary) *Vocabulary {
	loaded, loadError := Load(data, abbreviations)
	if loadError != nil {
		// Invariant: the file is embedded and its test loads it, so a refusal here is a broken build, not a state any
		// run can recover from.
		panic(fmt.Sprintf("policy/ReplacedWords.json: %v", loadError))
	}
	return loaded
}

// Load reads a replaced-words file, refusing an unknown key and any entry the rule would read as something other than
// meant: a word that is not lowercase letters, an entry with no message, an entry read both whole and opening a word,
// an allowed segment that is not letters holding the word, which could never be read where the word is found, or that
// gives no reason, an entry naming no language, one it does not know or one twice, a word listed twice, and a word the
// abbreviation vocabulary holds, since one name would then be told two things about one word.
func Load(data []byte, abbreviations *abbreviation.Vocabulary) (*Vocabulary, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var file vocabularyFile
	if decodeError := decoder.Decode(&file); decodeError != nil {
		return nil, decodeError
	}
	loaded := &Vocabulary{}
	seen := map[string]bool{}
	for index := range file.ReplacedWords {
		entry := &file.ReplacedWords[index]
		// Letters alone, since a word is found by its letters inside a name's word, lowercased.
		if entry.Word == "" || strings.TrimLeft(entry.Word, "abcdefghijklmnopqrstuvwxyz") != "" {
			return nil, fmt.Errorf("entry %d (%q): the word must be present and lowercase letters, a to z", index,
				entry.Word)
		}
		if strings.TrimSpace(entry.Message) == "" {
			return nil, fmt.Errorf("entry %q: no message, so its finding would say nothing of what to write",
				entry.Word)
		}
		if entry.WholeWord && entry.OpensWord {
			return nil, fmt.Errorf("entry %q: whole word and opening a word are two readings, so it sets one",
				entry.Word)
		}
		for _, allowed := range entry.AllowedSegments {
			// Letters alone, since the name it is read against is spelled as an identifier, letters and nothing else.
			if strings.TrimLeft(allowed.Segment, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" ||
				!strings.Contains(strings.ToLower(allowed.Segment), entry.Word) {
				return nil, fmt.Errorf("entry %q: allowed segment %q must be letters holding the word", entry.Word,
					allowed.Segment)
			}
			if strings.TrimSpace(allowed.Reason) == "" {
				return nil, fmt.Errorf("entry %q: allowed segment %q gives no reason", entry.Word, allowed.Segment)
			}
		}
		// A language is named, since an entry no rule reads would look like vocabulary and judge nothing.
		if len(entry.Languages) == 0 {
			return nil, fmt.Errorf("entry %q: no languages, so no rule would read it", entry.Word)
		}
		for position, language := range entry.Languages {
			if !slices.Contains(languages, language) {
				return nil, fmt.Errorf("entry %q: language %q is none of %q", entry.Word, language, languages)
			}
			if slices.Contains(entry.Languages[:position], language) {
				return nil, fmt.Errorf("entry %q: language %q appears twice", entry.Word, language)
			}
		}
		if seen[entry.Word] {
			return nil, fmt.Errorf("entry %q appears twice", entry.Word)
		}
		seen[entry.Word] = true
		if abbreviations != nil && holdsAbbreviation(abbreviations, entry.Word) {
			return nil, fmt.Errorf("entry %q is also an abbreviation in policy/Abbreviations.json, so a name would "+
				"be told two things about one word", entry.Word)
		}
		loaded.Entries = append(loaded.Entries, entry)
	}
	return loaded, nil
}

// holdsAbbreviation reports whether the abbreviation vocabulary has an entry for the word, in any form.
func holdsAbbreviation(abbreviations *abbreviation.Vocabulary, word string) bool {
	if abbreviations.WholeByName[word] != nil {
		return true
	}
	for _, entries := range [][]*abbreviation.Entry{abbreviations.EarlyPrefixes, abbreviations.LatePrefixes,
		abbreviations.Suffixes, abbreviations.Segments} {
		for _, entry := range entries {
			if entry.Abbreviation == word {
				return true
			}
		}
	}
	return false
}
