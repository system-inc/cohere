package nexus

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/internal/text_rules/replaced_words"
	"github.com/system-inc/cohere/internal/text_rules/verb_words"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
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

// apiKeyNoNames are the words that open no name of a thing, so `ReadById` and `ListAll` say how or how many and not
// what. They are the language's small words, a closed list. `About` and `Outside` aren't on it, since each as often
// opens a thing's name, `OutsideTemperature`.
var apiKeyNoNames = []string{
	"Above", "After", "Against", "All", "Among", "Any", "Around", "At", "Before", "Behind", "Below", "Between", "By",
	"During", "For", "From", "In", "Into", "Many", "Me", "Mine", "My", "Near", "Of", "On", "One", "Over", "Per",
	"Since", "Through", "To", "Under", "Until", "Via", "With", "Within", "Without",
}

// apiKeyMistake is what is wrong with a key: the names that would mend it, the likelier first, as far as the key says
// them, and what to say when none of them, one or two can be told.
type apiKeyMistake struct {
	names []string
	// say is the message's text and values when names are the ones that can be told, at most two.
	say func(names []string) (policy.MessageHandle, map[string]string)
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

// casingMistake is a key that isn't UpperCamelCase. Its name is told only where it is one, and where more than the
// casing changes the message says so.
func casingMistake(text string) apiKeyMistake {
	cased, isSpelled := casedApiKey(text)
	mistake := apiKeyMistake{say: func(names []string) (policy.MessageHandle, map[string]string) {
		switch {
		case len(names) != 1:
			return apiKeyCasingUnspelledText, map[string]string{}
		case names[0] != cased:
			return apiKeyCasingRenamedText, map[string]string{"suggestedName": names[0]}
		}
		return apiKeyCasingText, map[string]string{"suggestedName": names[0]}
	}}
	if isSpelled {
		mistake.names = []string{cased}
	}
	return mistake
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

// writeKeyMistake is what is wrong with a write's key: two functions in one, or a first word that is no verb.
//
// `Or` and `And` join two functions only between two verbs, `SaveAndClose`, since further on they are part of a thing's
// name, `PrintBlackAndWhite`.
func writeKeyMistake(text string, words []string) (apiKeyMistake, bool) {
	isVerb := func(word string) bool { return verb_words.IsVerbAlone(strings.ToLower(word), apiWriteVerbs()) }
	if len(words) > 2 && slices.Contains(apiKeyConjunctions, words[1]) && isVerb(words[2]) {
		return unnamedApiKeyMistake(apiKeyTwoFunctionsText, map[string]string{"word": words[1]}), true
	}
	first := strings.ToLower(words[0])
	reading := verb_words.Read(first, apiWriteVerbs())
	if reading.Kind == verb_words.MayBeVerb || (len(words) > 1 && saysHowVerbIsDone(first, words[1], reading)) {
		return apiKeyMistake{}, false
	}
	last := strings.ToLower(words[len(words)-1])
	switch {
	case reading.Kind == verb_words.NoVerb:
		return unnamedApiKeyMistake(apiKeyNoVerbText, nil), true
	case reading.Kind == verb_words.Misspelled:
		return misspelledKeyMistake(text, words[0], reading), true
	case reading.Kind == verb_words.RunTogether && len(reading.Words) > 0:
		names := verbNamesOf(text, words[0], reading)
		return namedApiKeyMistake(names, apiKeyRunTogetherText, apiKeyNoVerbText), true
	case len(words) > 1 && (apiWriteVerbs()[last] || (strings.HasSuffix(first, "s") && isVerb(last))):
		return verbLastKeyMistake(text, words, reading), true
	case reading.Kind == verb_words.RunTogether, len(words) > 1 && verb_words.IsThing(first):
		// A thing with more words after it is most often a longer thing, `MeetingRoom`, and says no verb. A verb and a
		// small word that no dictionary has as one verb, `Timeout`, are a thing too.
		return unnamedApiKeyMistake(apiKeyNoVerbText, nil), true
	}
	names := verbNamesOf(text, words[0], reading)
	return namedApiKeyMistake(names, apiKeyOtherFormText, apiKeyOtherFormUnnamedText), true
}

// saysHowVerbIsDone reports whether a key's first word, which is no verb, is a quality right before a verb,
// `DeepClone`, so that the key opens with what it does after all. A quality that is a verb's form too, `forced`, needs
// a verb of apiWriteVerbs behind it, `ForcedRefresh`, since those leave out the ones that as often name a thing: in
// `CancelledOrder` the order is what was cancelled.
func saysHowVerbIsDone(first string, next string, reading verb_words.Reading) bool {
	verb := strings.ToLower(next)
	isVerb := apiWriteVerbs()[verb] ||
		(reading.Kind == verb_words.NoVerb && verb_words.IsVerbAlone(verb, apiWriteVerbs()))
	return isVerb && verb_words.IsQuality(first)
}

// verbNamesOf is the key with its first word as the verb it was read as: one name where the word is a form of a verb or
// a verb run together, one for each verb it may be a slip of, and none where the reading has no verb to give.
func verbNamesOf(text string, first string, reading verb_words.Reading) []string {
	rest := strings.TrimPrefix(text, first)
	words := make([]string, 0, len(reading.Words))
	for _, word := range reading.Words {
		words = append(words, abbreviation.Capitalize(word))
	}
	if len(words) == 0 {
		return nil
	}
	if reading.Kind == verb_words.RunTogether {
		return []string{strings.Join(words, "") + rest}
	}
	for index := range words {
		words[index] += rest
	}
	return words
}

// verbLastKeyMistake is a key whose first word is a verb's form or a thing like `Timeout` and whose last is one of
// apiWriteVerbs, which leave out the verbs that as often name a thing, so `CancelledOrder` isn't one. After a form in
// `-s` any verb will do, since that is most often a plural, `ShelvesClear`.
//
// Where the first is a thing by itself, the last is what the function does, so `MeetingCancel` is CancelMeeting. A verb
// and a small word run together never come here, `CleanupReport`, since the two are the verb. Of any other either may
// be, `NotesUpdate`, so both names are told.
func verbLastKeyMistake(text string, words []string, reading verb_words.Reading) apiKeyMistake {
	last := words[len(words)-1]
	lastVerbName := last + strings.TrimSuffix(text, last)
	if verb_words.IsThing(strings.ToLower(words[0])) {
		return namedApiKeyMistake([]string{lastVerbName}, apiKeyVerbLastAloneText, apiKeyNoVerbText)
	}
	mistake := namedApiKeyMistake(append([]string{lastVerbName}, verbNamesOf(text, words[0], reading)...),
		apiKeyVerbLastAloneText, apiKeyOtherFormUnnamedText)
	sayFewer := mistake.say
	mistake.say = func(names []string) (policy.MessageHandle, map[string]string) {
		if len(names) < 2 {
			return sayFewer(names)
		}
		return apiKeyVerbLastText, map[string]string{
			"lastVerb": last, "lastVerbName": names[0],
			"firstVerb": abbreviation.Capitalize(reading.Words[0]), "firstVerbName": names[1],
		}
	}
	return mistake
}

// misspelledKeyMistake is a key whose first word is one slip from a verb, or from two.
func misspelledKeyMistake(text string, first string, reading verb_words.Reading) apiKeyMistake {
	mistake := namedApiKeyMistake(
		verbNamesOf(text, first, reading), apiKeyMisspelledText, apiKeyMisspelledUnnamedText)
	sayFewer := mistake.say
	mistake.say = func(names []string) (policy.MessageHandle, map[string]string) {
		if len(names) < 2 {
			return sayFewer(names)
		}
		return apiKeyMisspelledEitherText, map[string]string{"suggestedName": names[0], "otherName": names[1]}
	}
	return mistake
}

// namedApiKeyMistake is a mistake told by named where a name can be, and by unnamed where none can.
func namedApiKeyMistake(names []string, named policy.MessageHandle, unnamed policy.MessageHandle) apiKeyMistake {
	return apiKeyMistake{names: names, say: func(names []string) (policy.MessageHandle, map[string]string) {
		if len(names) == 0 {
			return unnamed, map[string]string{}
		}
		return named, map[string]string{"suggestedName": names[0]}
	}}
}

// unnamedApiKeyMistake is a mistake no name can be told for.
func unnamedApiKeyMistake(handle policy.MessageHandle, values map[string]string) apiKeyMistake {
	return apiKeyMistake{say: func([]string) (policy.MessageHandle, map[string]string) {
		told := map[string]string{}
		maps.Copy(told, values)
		return handle, told
	}}
}
