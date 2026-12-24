package policy

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Initialisms.json is the initialisms cohere-go/consistency-no-uppercase-initialism splits a run of capitals in a name
// at, so the rename it suggests for HTTPAPIKey is HttpApiKey, read through internal/text_rules/word_casing. It decides
// that split, and whether a listed initialism's capital and a lone s after one capital or after listed initialisms are
// that initialism after those words, IOs and APIOs, rather than a plural. It also says which words and initialisms an
// `I` in front of a type's name is an interface prefix before (word_casing.OpensWithListedWord), IUiState, and which
// open with that I themselves, ISODate. It never decides what is shouting, which
// policy/Shouting.json does with a list kept to the words every reader knows. Nothing in Swift reads it, so it is not
// among SwiftFiles.
//
//go:embed Initialisms.json
var initialismsFile []byte

// Initialisms is the embedded file, read once. An invalid file panics at startup, since a list read wrongly would
// change every rename the rule suggests while its tests reported it right.
var Initialisms = mustLoadInitialisms(initialismsFile)

func mustLoadInitialisms(data []byte) InitialismVocabulary {
	vocabulary, loadError := loadInitialisms(data)
	if loadError != nil {
		// Invariant: the file is embedded and its loader is tested, so a refusal here is a broken build of policy.
		panic(fmt.Sprintf("Initialisms.json: %v", loadError))
	}
	return vocabulary
}

// loadInitialisms reads the file, refusing an unknown key, trailing data, a file that does not state what it decides,
// a group with no reason or no initialisms, an initialism that is not two or more capitals and digits opening with a
// capital, which is all a run the rule splits can hold, an initialism listed twice, and a spelling spellingRefusal
// refuses or one written twice.
func loadInitialisms(data []byte) (InitialismVocabulary, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var vocabulary InitialismVocabulary
	if decodeError := decoder.Decode(&vocabulary); decodeError != nil {
		return InitialismVocabulary{}, decodeError
	}
	if trailingError := decoder.Decode(&struct{}{}); !errors.Is(trailingError, io.EOF) {
		return InitialismVocabulary{}, errors.New("there is more after the JSON value")
	}
	if strings.TrimSpace(vocabulary.About) == "" {
		return InitialismVocabulary{}, errors.New("about is empty, and the file states what it decides")
	}
	if len(vocabulary.Groups) == 0 {
		return InitialismVocabulary{}, errors.New("no group, so the rule would split no run")
	}
	vocabulary.listed = map[string]bool{}
	for index, group := range vocabulary.Groups {
		if strings.TrimSpace(group.Reason) == "" || len(group.Initialisms) == 0 {
			return InitialismVocabulary{}, fmt.Errorf("group %d needs a reason and at least one initialism", index)
		}
		for _, initialism := range group.Initialisms {
			if !isInitialismSpelling(initialism) {
				return InitialismVocabulary{}, fmt.Errorf("group %d lists %q, which is not two or more capitals",
					index, initialism)
			}
			if vocabulary.listed[initialism] {
				return InitialismVocabulary{}, fmt.Errorf("%q is listed twice", initialism)
			}
			vocabulary.listed[initialism] = true
		}
	}
	written := map[string]bool{}
	var spellings []Spelling
	for index, group := range vocabulary.Spellings {
		if strings.TrimSpace(group.Reason) == "" || len(group.Words) == 0 {
			return InitialismVocabulary{}, fmt.Errorf("spelling group %d needs a reason and at least one word", index)
		}
		for _, spelling := range group.Words {
			if refusal := spellingRefusal(spelling); refusal != "" {
				return InitialismVocabulary{}, fmt.Errorf("spelling group %d: %q %s", index, spelling.Written, refusal)
			}
			if written[spelling.Written] {
				return InitialismVocabulary{}, fmt.Errorf("%q is spelled twice", spelling.Written)
			}
			written[spelling.Written] = true
			spellings = append(spellings, spelling)
		}
	}
	sort.SliceStable(spellings, func(left int, right int) bool {
		return len(spellings[left].Written) > len(spellings[right].Written)
	})
	vocabulary.spellingsLongestFirst = spellings
	return vocabulary, nil
}

// spellingRefusal is why a spelling is refused, or empty when it is not. Its written form is ASCII letters and digits
// opening with a capital and holding two capitals side by side, the only shape word casing would change, so a name
// whose capitals all stand alone never needs the list; our spelling of it differs from it only in case, so it
// replaces the written form letter for letter, and opens with the same capital.
func spellingRefusal(spelling Spelling) string {
	if !isLettersAndDigits(spelling.Written) || spelling.Written[0] < 'A' || spelling.Written[0] > 'Z' {
		return "is not letters and digits opening with a capital"
	}
	if !hasCapitalsSideBySide(spelling.Written) {
		return "holds no two capitals side by side, so word casing never changes it and listing it says nothing"
	}
	if !strings.EqualFold(spelling.Written, spelling.Spelled) || spelling.Spelled[0] != spelling.Written[0] {
		return "is spelled with other letters or another first capital, and a spelling changes only the case"
	}
	return ""
}

// isLettersAndDigits reports whether word is one or more `ASCII` letters and digits.
func isLettersAndDigits(word string) bool {
	if word == "" {
		return false
	}
	for index := range len(word) {
		character := word[index]
		isLetterOrDigit := (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9')
		if !isLetterOrDigit {
			return false
		}
	}
	return true
}

// hasCapitalsSideBySide reports whether word holds two `ASCII` capitals next to each other.
func hasCapitalsSideBySide(word string) bool {
	for index := 1; index < len(word); index++ {
		if word[index-1] >= 'A' && word[index-1] <= 'Z' && word[index] >= 'A' && word[index] <= 'Z' {
			return true
		}
	}
	return false
}

// isInitialismSpelling reports whether word is two or more `ASCII` capitals and digits opening with a capital.
func isInitialismSpelling(word string) bool {
	if len(word) < 2 || word[0] < 'A' || word[0] > 'Z' {
		return false
	}
	for index := 1; index < len(word); index++ {
		isCapitalOrDigit := (word[index] >= 'A' && word[index] <= 'Z') || (word[index] >= '0' && word[index] <= '9')
		if !isCapitalOrDigit {
			return false
		}
	}
	return true
}
