package shouting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"

	"github.com/system-inc/cohere/policy"
)

// The shouting vocabulary, read from cohere's policy/Shouting.json rather than written here as code.
//
// It is data because three languages read it. The TypeScript rule and cohere-go's rule read it through this
// package, and cohere-swift compiles in the same bytes (policy.SwiftFiles), so an acronym added to the file
// quiets all three at once, as the abbreviation vocabulary does (#2cqemcd). Each group carries its reason with it,
// so the file can be pruned by someone who was not there when an entry was earned.
//
// What stays in Go is the judgment: the shape tests in isShoutedToken and the masks that hide code. The file is
// decoded with the standard library alone, as the rest of this package is, since cohere-go links it and must
// not pull in the TypeScript checker.

// vocabularyFile is the file's shape. Unknown keys are refused when it is read, so a misspelled group is a startup
// failure rather than a list that silently allows nothing.
type vocabularyFile struct {
	About                 string           `json:"about"`
	Allowed               []allowedGroup   `json:"allowed"`
	ShoutedTwoLetterWords twoLetterWordSet `json:"shoutedTwoLetterWords"`
}

// allowedGroup is one group of words that are never shouting, with the reason the group earns its place.
type allowedGroup struct {
	Reason string   `json:"reason"`
	Tokens []string `json:"tokens"`
}

// twoLetterWordSet is the two-letter words that are shouting in capitals.
type twoLetterWordSet struct {
	Reason string   `json:"reason"`
	Words  []string `json:"words"`
}

// allowedUppercaseTokens are every allowed group's words, which are never shouting whatever their shape:
// acronyms, file names and ISO 4217 currency codes. shoutedTwoLetterWords are the short words the vowel test
// cannot judge. Both are policy's file, read once. An invalid file panics at startup, which is the loud failure:
// a vocabulary read wrongly would make the rules quietly judge differently than they appear to.
var allowedUppercaseTokens, shoutedTwoLetterWords = mustLoadVocabulary(policy.ShoutingFile())

// IsAllowedToken reports whether an allowed group of policy/Shouting.json names token, the list of words spelled in
// capitals that every engine reads. cohere-go/consistency-no-uppercase-initialism splits a run of capitals into these,
// so `HTTPAPI` reads as `HTTP` and `API`.
func IsAllowedToken(token string) bool {
	return allowedUppercaseTokens[token]
}

// IsShoutedTwoLetterWord reports whether shoutedTwoLetterWords names word, a short English word such as `IS` or `TO`
// that is no initialism, so `JSONIs` ends in the word Is rather than a plural.
func IsShoutedTwoLetterWord(word string) bool {
	return shoutedTwoLetterWords[word]
}

// vocabularyWord is the shape every listed word has: what the token pattern can match, so a word the rules could
// never see is refused instead of listed.
var vocabularyWord = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func mustLoadVocabulary(data []byte) (map[string]bool, map[string]bool) {
	allowed, twoLetterWords, loadError := loadVocabulary(data)
	if loadError != nil {
		// Invariant: the file is embedded and its loader is tested, so a refusal here is a broken build of policy,
		// and running with a vocabulary read wrongly would quietly judge shouting differently than the rules appear to.
		panic(fmt.Sprintf("policy/Shouting.json: %v", loadError))
	}
	return allowed, twoLetterWords
}

func loadVocabulary(data []byte) (map[string]bool, map[string]bool, error) {
	var file vocabularyFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(&file); decodeError != nil {
		return nil, nil, decodeError
	}
	if trailingError := decoder.Decode(&struct{}{}); !errors.Is(trailingError, io.EOF) {
		return nil, nil, errors.New("there is more after the JSON value")
	}
	if len(file.Allowed) == 0 {
		return nil, nil, errors.New("no allowed group, so every acronym with a vowel would read as shouting")
	}
	allowed := map[string]bool{}
	for index, group := range file.Allowed {
		if group.Reason == "" || len(group.Tokens) == 0 {
			return nil, nil, fmt.Errorf("allowed group %d needs a reason and at least one token", index)
		}
		for _, token := range group.Tokens {
			if !vocabularyWord.MatchString(token) {
				return nil, nil, fmt.Errorf("allowed group %d lists %q, which is not an uppercase word", index, token)
			}
			allowed[token] = true
		}
	}
	if file.ShoutedTwoLetterWords.Reason == "" || len(file.ShoutedTwoLetterWords.Words) == 0 {
		return nil, nil, errors.New("shoutedTwoLetterWords needs a reason and at least one word")
	}
	twoLetterWords := map[string]bool{}
	for _, word := range file.ShoutedTwoLetterWords.Words {
		if len(word) != 2 || !vocabularyWord.MatchString(word) {
			return nil, nil, fmt.Errorf(
				"shoutedTwoLetterWords lists %q, which is not a two-letter uppercase word",
				word,
			)
		}
		twoLetterWords[word] = true
	}
	return allowed, twoLetterWords, nil
}
