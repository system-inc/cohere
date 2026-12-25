package nexus

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// apiKeyJudge judges the keys of one Api against one another.
type apiKeyJudge struct {
	siblings []apiKey
	// holds is what the key judged holds. It is asked only once an answer turns on it, since it is the checker's work.
	holds func() apiFunctionKind
}

// apiKeyMessage is what the rule says of a key of an Api whose keys are siblings, and whether it says anything.
func apiKeyMessage(text string, siblings []apiKey, holds func() apiFunctionKind) (rule.Message, bool) {
	judge := apiKeyJudge{siblings: siblings, holds: holds}
	mistake, isMistaken := judge.mistakeOf(text)
	if !isMistaken {
		return rule.Message{}, false
	}
	handle, values := mistake.say(judge.freeNames(mistake))
	values["name"] = text
	return rule.Message{Id: handle.Id, Description: handle.Render(values)}, true
}

// mistakeOf is the first thing wrong with a key, and whether anything is.
func (judge apiKeyJudge) mistakeOf(text string) (apiKeyMistake, bool) {
	if !file_name_words.IsPascalCase(text) {
		return casingMistake(text), true
	}
	if !apiKeyPattern.MatchString(text) {
		// Two capitals side by side are the initialism rule's to report, or, where no word casing changes them, Nexus's
		// to refuse.
		return apiKeyMistake{}, false
	}
	words := apiKeyWord.FindAllString(text, -1)
	switch judge.holds() {
	case apiHoldsWrite:
		return writeKeyMistake(text, words)
	case apiHoldsRead:
		return judge.readKeyMistake(text, words)
	}
	return apiKeyMistake{}, false
}

// acceptedNames is the names that mend a mistake, each one the rule itself accepts and no rule on words reports. A name
// with a mistake of its own is followed to the names that mend that: `readShelves` cased is ReadShelves, which is
// Shelves. It ends, since each mistake's names are a step nearer: cased, which casedApiKey makes sure of, shorter by
// `Read` or `List`, or opening with a verb.
func (judge apiKeyJudge) acceptedNames(mistake apiKeyMistake) []string {
	var accepted []string
	for _, name := range mistake.names {
		if further, isMistaken := judge.mistakeOf(name); isMistaken {
			accepted = append(accepted, judge.acceptedNames(further)...)
			continue
		}
		if !isApiKeyToldItsWords(name) {
			accepted = append(accepted, name)
		}
	}
	return accepted
}

// freeNames is the accepted names of a mistake that the Api has no key of already.
func (judge apiKeyJudge) freeNames(mistake apiKeyMistake) []string {
	return slices.DeleteFunc(judge.acceptedNames(mistake), judge.isTaken)
}

// isTaken reports whether the Api has a key of that name.
func (judge apiKeyJudge) isTaken(name string) bool {
	return slices.ContainsFunc(judge.siblings, func(sibling apiKey) bool { return sibling.text == name })
}

// readKeyMistake is what is wrong with a read's key: it goes on after `Read` or `List`. What follows is its name,
// unless it opens with one of apiKeyNoNames.
func (judge apiKeyJudge) readKeyMistake(text string, words []string) (apiKeyMistake, bool) {
	rest := strings.TrimPrefix(text, words[0])
	if !slices.Contains(apiKeyReadVerbs, words[0]) || !apiKeyPattern.MatchString(rest) {
		// It opens with another word, or nothing follows the verb but a number.
		return apiKeyMistake{}, false
	}
	var names []string
	if !slices.Contains(apiKeyNoNames, words[1]) {
		names = []string{rest}
	}
	mistake := apiKeyMistake{names: names}
	mistake.say = func(free []string) (policy.MessageHandle, map[string]string) {
		if len(free) > 0 {
			return apiKeyReadGoesOnText, map[string]string{"suggestedName": free[0]}
		}
		if accepted := judge.acceptedNames(apiKeyMistake{names: names}); len(accepted) > 0 {
			return apiKeyReadGoesOnTakenText, map[string]string{"suggestedName": accepted[0]}
		}
		return apiKeyReadGoesOnUnnamedText, map[string]string{}
	}
	return mistake, true
}
