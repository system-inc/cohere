package nexus

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/replaced_words"
	"github.com/system-inc/cohere/internal/text_rules/verb_words"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// apiKeyConjunctions are the words that say a write's key is two functions.
var apiKeyConjunctions = []string{"Or", "And"}

// apiKeyPattern is what Nexus holds a key to when its file loads: words of a capital and then at least one small letter
// or digit. It refuses `XPost`, whose first word is one capital alone, which UpperCamelCase allows.
var apiKeyPattern = regexp.MustCompile(`^(?:[A-Z][a-z0-9]+)+$`)

// apiKeyWord is one word of a key that fits apiKeyPattern, the digits after its letters with it.
var apiKeyWord = regexp.MustCompile(`[A-Z][a-z0-9]+`)

// apiKeyReadVerbs are the verbs a read is named by, each alone: one thing, or many.
var apiKeyReadVerbs = []string{"Read", "List"}

// apiKeyMistake is the first thing wrong with a key of an Api whose keys are siblings, and whether anything is. What
// the key holds is asked only once its casing passes, since the answer is the checker's work.
func apiKeyMistake(text string, siblings []apiKey, holds func() apiFunctionKind) (rule.Message, bool) {
	if !file_name_words.IsPascalCase(text) {
		if suggestion, isSpelled := casedApiKey(text); isSpelled {
			return renderedApiKeyMessage(apiKeyCasingText, text, suggestion), true
		}
		return renderedApiKeyMessage(apiKeyCasingUnspelledText, text), true
	}
	if !apiKeyPattern.MatchString(text) {
		// Two capitals side by side are the initialism rule's to report, or, where no word casing changes them, Nexus's
		// to refuse. So every name suggested below is one Nexus takes.
		return rule.Message{}, false
	}
	words := apiKeyWord.FindAllString(text, -1)
	switch holds() {
	case apiHoldsWrite:
		return writeKeyMistake(text, words)
	case apiHoldsRead:
		return readKeyMistake(text, words, siblings)
	}
	return rule.Message{}, false
}

// isApiKeyToldItsWords reports whether a key holds an abbreviation or a word we have replaced, which
// nexus/consistency-no-abbreviated-identifier and nexus/consistency-no-replaced-word report. `Msg` is told it is an
// abbreviation, and to be told that it is no verb as well would be two findings for one word. It leaves out what those
// rules leave out: a prefix behind a capital, `PropOrder`, and a replaced word in a key no identifier could spell.
func isApiKeyToldItsWords(text string) bool {
	if finding, isAbbreviated := findAbbreviation(text, false); isAbbreviated && !isCapitalizedPrefix(finding, text) {
		return true
	}
	_, isReplaced := replaced_words.Policy.Find(text)
	return isReplaced && scanner.IsIdentifierText(text, core.LanguageVariantStandard)
}

// casedApiKey is a key in UpperCamelCase, FormCancel for `Form_Cancel`, `form-cancel` and `formCancel`, its initialisms
// spelled as words, and whether that is certain and a key Nexus takes: `x_post` gets no name, since Nexus refuses
// XPost.
func casedApiKey(text string) (string, bool) {
	separated := strings.Map(func(character rune) rune {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return character
		}
		return '_'
	}, text)
	suggestion, isCertain := word_casing.SuggestedName(constantNameToPascalCase(separated))
	return suggestion, isCertain && apiKeyPattern.MatchString(suggestion)
}

// writeKeyMistake is what is wrong with a write's key: two functions in one, or a first word that is no verb. Where the
// first word is a verb's form or a verb run together and the last word is a verb itself, `BackupDelete`, either may be
// what the function does, so both names are told.
func writeKeyMistake(text string, words []string) (rule.Message, bool) {
	for _, word := range words[1:] {
		if slices.Contains(apiKeyConjunctions, word) {
			return rule.Message{
				Id:          apiKeyTwoFunctionsText.Id,
				Description: apiKeyTwoFunctionsText.Render(map[string]string{"name": text, "word": word}),
			}, true
		}
	}
	rest := strings.TrimPrefix(text, words[0])
	reading := verb_words.Read(strings.ToLower(words[0]), apiWriteVerbs())
	suggestions := make([]string, 0, len(reading.Words))
	for _, word := range reading.Words {
		suggestions = append(suggestions, abbreviation.Capitalize(word))
	}
	switch reading.Kind {
	case verb_words.RunTogether, verb_words.OtherForm:
		verb := strings.Join(suggestions, "")
		if last := words[len(words)-1]; len(words) > 1 &&
			verb_words.IsVerbAlone(strings.ToLower(last), apiWriteVerbs()) {
			return rule.Message{
				Id: apiKeyVerbLastText.Id,
				Description: apiKeyVerbLastText.Render(map[string]string{
					"name": text, "lastVerb": last, "lastVerbName": last + strings.TrimSuffix(text, last),
					"firstVerb": verb, "firstVerbName": verb + rest,
				}),
			}, true
		}
		if reading.Kind == verb_words.RunTogether {
			return renderedApiKeyMessage(apiKeyRunTogetherText, text, verb+rest), true
		}
		return renderedApiKeyMessage(apiKeyOtherFormText, text, verb+rest), true
	case verb_words.NoVerb:
		return renderedApiKeyMessage(apiKeyNoVerbText, text), true
	case verb_words.Misspelled:
		if len(suggestions) == 1 {
			return renderedApiKeyMessage(apiKeyMisspelledText, text, suggestions[0]+rest), true
		}
		return renderedApiKeyMessage(apiKeyMisspelledEitherText, text, suggestions[0]+rest, suggestions[1]+rest), true
	}
	return rule.Message{}, false
}

// readKeyMistake is what is wrong with a read's key: it goes on after `Read` or `List`, and what follows is its name.
func readKeyMistake(text string, words []string, siblings []apiKey) (rule.Message, bool) {
	name := strings.TrimPrefix(text, words[0])
	if !slices.Contains(apiKeyReadVerbs, words[0]) || !apiKeyPattern.MatchString(name) {
		// It opens with another word, or nothing follows the verb but a number.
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
