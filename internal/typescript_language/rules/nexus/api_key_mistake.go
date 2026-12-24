package nexus

import (
	"slices"
	"strings"
	"unicode"

	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/verb_words"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// apiKeyConjunctions are the words that say a write's key is two functions.
var apiKeyConjunctions = []string{"Or", "And"}

// apiKeyReadVerbs are the verbs a read is named by, each alone: one thing, or many.
var apiKeyReadVerbs = []string{"Read", "List"}

// apiKeyMistake is the first thing wrong with a key of an Api whose keys are siblings, and whether anything is. What
// the key holds is asked only once its casing passes, since the answer is the checker's work.
func apiKeyMistake(text string, siblings []apiKey, holds func() apiFunctionKind) (rule.Message, bool) {
	if !isUpperCamelCaseName(text) {
		if suggestion, isSpelled := casedApiKey(text); isSpelled {
			return renderedApiKeyMessage(apiKeyCasingText, text, suggestion), true
		}
		return renderedApiKeyMessage(apiKeyCasingUnspelledText, text), true
	}
	if word_casing.WordCased(text) != text || file_name_words.OpensOnListedBrand(text) {
		return rule.Message{}, false
	}
	words := file_name_words.WordsOf(text)
	switch holds() {
	case apiHoldsWrite:
		return writeKeyMistake(text, words)
	case apiHoldsRead:
		return readKeyMistake(text, words, siblings)
	}
	return rule.Message{}, false
}

// casedApiKey is a key in UpperCamelCase, FormCancel for `Form_Cancel`, `form-cancel` and `formCancel`, its initialisms
// spelled as words, and whether that is certain.
func casedApiKey(text string) (string, bool) {
	separated := strings.Map(func(character rune) rune {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return character
		}
		return '_'
	}, text)
	suggestion, isCertain := word_casing.SuggestedName(upperCamelCaseSuggestion(separated))
	return suggestion, isCertain && isUpperCamelCaseName(suggestion)
}

// writeKeyMistake is what is wrong with a write's key: two functions in one, or a first word that is no verb.
func writeKeyMistake(text string, words []string) (rule.Message, bool) {
	for _, word := range words[min(1, len(words)):] {
		if slices.Contains(apiKeyConjunctions, word) {
			return rule.Message{
				Id:          apiKeyTwoFunctionsText.Id,
				Description: apiKeyTwoFunctionsText.Render(map[string]string{"name": text, "word": word}),
			}, true
		}
	}
	if len(words) == 0 {
		return rule.Message{}, false
	}
	rest, opensWithWord := strings.CutPrefix(text, words[0])
	if !opensWithWord {
		// The key opens on a letter English has no word with, so there is no word to judge.
		return rule.Message{}, false
	}
	reading := verb_words.Read(strings.ToLower(words[0]), booleanCommandVerbs)
	suggestions := make([]string, 0, len(reading.Words))
	for _, word := range reading.Words {
		suggestions = append(suggestions, abbreviation.Capitalize(word))
	}
	switch reading.Kind {
	case verb_words.RunTogether:
		return renderedApiKeyMessage(apiKeyRunTogetherText, text, strings.Join(suggestions, "")+rest), true
	case verb_words.OtherForm:
		return renderedApiKeyMessage(apiKeyOtherFormText, text, suggestions[0]+rest), true
	case verb_words.NoVerb:
		return renderedApiKeyMessage(apiKeyNoVerbText, text), true
	case verb_words.Misspelled:
		switch len(suggestions) {
		case 0:
			return renderedApiKeyMessage(apiKeyMisspelledUnnamedText, text), true
		case 1:
			return renderedApiKeyMessage(apiKeyMisspelledText, text, suggestions[0]+rest), true
		}
		return renderedApiKeyMessage(apiKeyMisspelledEitherText, text, suggestions[0]+rest, suggestions[1]+rest), true
	}
	return rule.Message{}, false
}

// readKeyMistake is what is wrong with a read's key: it goes on after `Read` or `List`, and what follows is its name.
func readKeyMistake(text string, words []string, siblings []apiKey) (rule.Message, bool) {
	if len(words) == 0 || !slices.Contains(apiKeyReadVerbs, words[0]) {
		return rule.Message{}, false
	}
	name, opensWithVerb := strings.CutPrefix(text, words[0])
	if !opensWithVerb || !file_name_words.IsPascalCase(name) {
		// Nothing follows the verb, or a number does, or the key opens on a letter English has no word with.
		return rule.Message{}, false
	}
	isTaken := slices.ContainsFunc(siblings, func(sibling apiKey) bool { return sibling.text == name })
	if isTaken {
		return renderedApiKeyMessage(apiKeyReadGoesOnTakenText, text, name), true
	}
	return renderedApiKeyMessage(apiKeyReadGoesOnText, text, name), true
}

// renderedApiKeyMessage renders one of the rule's messages for a key, with the one or two names it suggests.
func renderedApiKeyMessage(text policy.MessageHandle, name string, suggestions ...string) rule.Message {
	values := map[string]string{"name": name}
	for index, placeholder := range []string{"suggestedName", "otherName"} {
		if index < len(suggestions) {
			values[placeholder] = suggestions[index]
		}
	}
	return rule.Message{Id: text.Id, Description: text.Render(values)}
}
