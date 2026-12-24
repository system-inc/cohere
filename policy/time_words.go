package policy

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// TimeWords.json is the vocabulary nexus/consistency-require-time-unit reads a number's name by: the words that say a
// name is a time, where in the name each says it, whether it is a span or a moment, and the units a name may say
// instead. It is data rather than code so a word joins or leaves as a decision about how we name time, in one place.
// TypeScript alone reads it, so cohere-swift compiles in no copy.
//
//go:embed TimeWords.json
var timeWordsFile []byte

// TimeKind is what a time name holds, and so what its finding asks for in place of a bare number.
type TimeKind string

const (
	// TimeKindDuration is a span: a timeout, a delay, an age.
	TimeKindDuration TimeKind = "Duration"

	// TimeKindInstant is a moment: when something was created, or when it expires.
	TimeKindInstant TimeKind = "Instant"

	// TimeKindEither is a word said of both, so the name alone tells neither: `startTime` is a moment, and `loadTime` a
	// span.
	TimeKindEither TimeKind = "Either"
)

// TimePosition is where in a name a time word says the name is a time.
type TimePosition string

const (
	// TimePositionEnding is a word that says it as the name's last word, as `retryDelay` and `createdAt` end, or
	// several that say it together as its last words, as `retryAfter` ends.
	TimePositionEnding TimePosition = "Ending"

	// TimePositionOpening is a word that says it as the name's first word, as `elapsedTime` opens, or several that say
	// it together as its first words, as `expiresAfter` opens.
	TimePositionOpening TimePosition = "Opening"
)

// TimeWord is one word that says a name is a time: the word, lowercase, where in the name it says so, and what it
// holds. It may be several words with a space between, `retry after`, where none says it alone. UnitExample,
// where a word has one, is a name that says its unit, for a time whose number is often a count a schema reads, as a
// person's age in years is: its finding offers that name beside the Duration.
type TimeWord struct {
	Word        string       `json:"word"`
	Position    TimePosition `json:"position"`
	Kind        TimeKind     `json:"kind"`
	UnitExample string       `json:"unitExample,omitempty"`
}

// TimeUnitWord is one unit a name may say after In, lowercase, as `timeoutInMilliseconds` says milliseconds.
type TimeUnitWord struct {
	Word string `json:"word"`
}

// TimeWords is the embedded file, read once. An invalid file panics at startup, since a vocabulary read wrongly would
// let the rule report a name that is no time or miss every time while its tests reported it clean.
var TimeWords = mustLoadTimeWords(timeWordsFile)

func mustLoadTimeWords(data []byte) TimeWordsVocabulary {
	vocabulary, loadError := loadTimeWords(data)
	if loadError != nil {
		// Invariant: the file is embedded and its loader is tested, so a refusal here is a broken build of policy,
		// and running with no vocabulary would be a rule that silently reports nothing.
		panic(fmt.Sprintf("TimeWords.json: %v", loadError))
	}
	return vocabulary
}

// loadTimeWords reads the file, refusing an unknown key, an empty list, a word that is not lowercase letters, a
// position or kind it doesn't define, a word listed twice in one position, and a unit example that is no camelCase
// name, since each would read as something other than meant.
func loadTimeWords(data []byte) (TimeWordsVocabulary, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var vocabulary TimeWordsVocabulary
	if decodeError := decoder.Decode(&vocabulary); decodeError != nil {
		return TimeWordsVocabulary{}, decodeError
	}
	if len(vocabulary.Words) == 0 {
		return TimeWordsVocabulary{}, fmt.Errorf("words is empty, so the rule would read no name as a time")
	}
	if len(vocabulary.Units) == 0 {
		return TimeWordsVocabulary{}, fmt.Errorf("units is empty, so no name could say its unit")
	}
	vocabulary.endings = make(map[string]TimeWord)
	vocabulary.openings = make(map[string]TimeWord)
	for _, entry := range vocabulary.Words {
		words := strings.Split(entry.Word, " ")
		if slices.ContainsFunc(words, func(word string) bool { return !isLowercaseLetters(word) }) {
			return TimeWordsVocabulary{}, fmt.Errorf("%q is not lowercase letters, with one space between words",
				entry.Word)
		}
		if entry.Kind != TimeKindDuration && entry.Kind != TimeKindInstant && entry.Kind != TimeKindEither {
			return TimeWordsVocabulary{}, fmt.Errorf("%q has kind %q, which is not Duration, Instant or Either",
				entry.Word, entry.Kind)
		}
		if entry.UnitExample != "" && !isCamelCaseLetters(entry.UnitExample) {
			return TimeWordsVocabulary{}, fmt.Errorf("%q has unit example %q, which is no camelCase name of letters",
				entry.Word, entry.UnitExample)
		}
		var listed map[string]TimeWord
		switch entry.Position {
		case TimePositionEnding:
			listed = vocabulary.endings
		case TimePositionOpening:
			listed = vocabulary.openings
		default:
			return TimeWordsVocabulary{}, fmt.Errorf("%q has position %q, which is neither Ending nor Opening",
				entry.Word, entry.Position)
		}
		if _, found := listed[entry.Word]; found {
			return TimeWordsVocabulary{}, fmt.Errorf("%q appears twice as an %s word", entry.Word, entry.Position)
		}
		listed[entry.Word] = entry
	}
	vocabulary.units = make(map[string]bool, len(vocabulary.Units))
	for _, entry := range vocabulary.Units {
		if !isLowercaseLetters(entry.Word) {
			return TimeWordsVocabulary{}, fmt.Errorf("unit %q is not lowercase letters", entry.Word)
		}
		if vocabulary.units[entry.Word] {
			return TimeWordsVocabulary{}, fmt.Errorf("unit %q appears twice", entry.Word)
		}
		vocabulary.units[entry.Word] = true
	}
	return vocabulary, nil
}

// isCamelCaseLetters is whether name is ASCII letters opening with a lowercase one, the shape of a name a message
// offers in place of the one it reports.
func isCamelCaseLetters(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for index := 0; index < len(name); index++ {
		character := name[index]
		if (character < 'a' || character > 'z') && (character < 'A' || character > 'Z') {
			return false
		}
	}
	return true
}
