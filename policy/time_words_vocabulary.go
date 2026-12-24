package policy

import "strings"

// TimeWordsVocabulary is TimeWords.json, read and checked.
type TimeWordsVocabulary struct {
	About string         `json:"about"`
	Words []TimeWord     `json:"words"`
	Units []TimeUnitWord `json:"units"`

	// endings, openings and units are the lists as sets, built when the file is read, so a lookup does not walk them.
	endings  map[string]TimeWord
	openings map[string]TimeWord
	units    map[string]bool
}

// Ending is the entry a name of these words, lowercase, ends in, and false when its end says no time. The longest one
// answers, so an entry of several words decides before one of its last word alone.
func (vocabulary TimeWordsVocabulary) Ending(words []string) (TimeWord, bool) {
	for start := range words {
		if entry, found := vocabulary.endings[strings.Join(words[start:], " ")]; found {
			return entry, true
		}
	}
	return TimeWord{}, false
}

// Opening is the entry a name of these words, lowercase, opens with, and false when its opening says no time. The
// longest one answers, so `expiresIn` is read by both its words.
func (vocabulary TimeWordsVocabulary) Opening(words []string) (TimeWord, bool) {
	for end := len(words); end > 0; end-- {
		if entry, found := vocabulary.openings[strings.Join(words[:end], " ")]; found {
			return entry, true
		}
	}
	return TimeWord{}, false
}

// IsUnit is whether word, lowercase, is a unit a name may say after In.
func (vocabulary TimeWordsVocabulary) IsUnit(word string) bool {
	return vocabulary.units[word]
}
