package policy

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Initialisms.json is the initialisms cohere-go/consistency-no-uppercase-initialism splits a run of capitals in a name
// at, so the rename it suggests for HTTPAPIKey is HttpApiKey, read through internal/text_rules/word_casing. It decides
// that split, and whether a listed initialism's capital and a lone s after one capital are that initialism after a
// one-letter word, IOs, rather than a plural. It never decides what is shouting, which policy/Shouting.json does with
// a list kept to the words every reader knows. Nothing in Swift reads it, so it is not among SwiftFiles.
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
// capital, which is all a run the rule splits can hold, and an initialism listed twice.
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
	return vocabulary, nil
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
