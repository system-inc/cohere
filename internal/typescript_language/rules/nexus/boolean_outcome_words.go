package nexus

import (
	"strings"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
)

// The names nexus/consistency-no-boolean-outcome reads, each by its words (file_name_words.WordsOf), so a flag is known
// however the boolean name rule has its owner ask the question: `success`, `isSuccessful` and `hasSucceeded` say one
// thing.

// outcomeFlagWords are the words that say how something went, by the word a flag's name opens with, empty for a flag
// that is the word alone. A flag's name is these and nothing more, so `hasUploadFailed` and `isLoadingError`, which
// say it of a part, are state.
//
// `has` takes no noun: `hasError` says a thing holds an error, as a form's field and React's error boundary do. `ok`
// is here though it is the fetch Response's field too, because the rule reads declarations and never a property read.
var outcomeFlagWords = map[string]map[string]bool{
	"":    booleanVerbSet("success succeeded successful ok failed"),
	"is":  booleanVerbSet("success succeeded successful ok error failure failed"),
	"was": booleanVerbSet("success succeeded successful ok error failure failed"),
	"has": booleanVerbSet("succeeded failed"),
	"did": booleanVerbSet("succeed fail"),
}

// resultCompanionNames turn a flag into a result envelope rather than ordinary state. They are whole names:
// `lastMessage` and `maximumValue` are ordinary fields.
var resultCompanionNames = map[string]bool{
	"error": true, "errors": true, "message": true, "value": true,
	"result": true, "reason": true, "data": true,
}

// resultErrorWords and resultErrorDetailWords make a companion of a longer name: one that ends in an error,
// `uploadError`, and one that says what an error or a failure tells, `errorMessage` and `failureReason`.
var (
	resultErrorWords       = booleanVerbSet("error errors failure failures")
	resultErrorDetailWords = booleanVerbSet("message messages reason reasons code codes detail details")
)

// isBooleanOutcomeFlagName reports a name that says how something went, as a question or plainly.
func isBooleanOutcomeFlagName(name string) bool {
	words := file_name_words.WordsOf(name)
	switch len(words) {
	case 1:
		return outcomeFlagWords[""][strings.ToLower(words[0])]
	case 2:
		return outcomeFlagWords[strings.ToLower(words[0])][strings.ToLower(words[1])]
	}
	return false
}

// isResultCompanionName reports a name for what an operation gave back or why it failed.
func isResultCompanionName(name string) bool {
	if resultCompanionNames[name] {
		return true
	}
	words := file_name_words.WordsOf(name)
	if len(words) < 2 {
		return false
	}
	last := strings.ToLower(words[len(words)-1])
	if last == "error" || last == "errors" {
		return true
	}
	return resultErrorDetailWords[last] && resultErrorWords[strings.ToLower(words[len(words)-2])]
}

// isErrorFlagName reports a flag that says error, `isError`.
func isErrorFlagName(name string) bool {
	words := file_name_words.WordsOf(name)
	return isBooleanOutcomeFlagName(name) && strings.EqualFold(words[len(words)-1], "error")
}

// isErrorCompanionName reports a companion that says what went wrong, by its name alone.
func isErrorCompanionName(name string) bool {
	switch name {
	case "message", "value", "result", "data":
		return false
	}
	return isResultCompanionName(name)
}

// isResultEnvelopeName reports what an API's envelope sends whichever way a request went, so one that is always there
// is no sign of a thing. None is a companion either. They are whole names: `couponCode` is true of a coupon.
// `messages` is the envelope's only beside its `errors`, as Cloudflare's is, since alone it is what a conversation
// holds. names are those of every field beside it.
func isResultEnvelopeName(name string, names map[string]bool) bool {
	return name == "code" || name == "statusCode" || (name == "messages" && names["errors"])
}

// booleanOutcomeNameKind is what a shape's own name says of it, or its function's for a return type.
type booleanOutcomeNameKind int

const (
	// booleanOutcomeNameNone is a name that says nothing here, or no name.
	booleanOutcomeNameNone booleanOutcomeNameKind = iota

	// booleanOutcomeNameResult is a name ending in Result or Outcome, which says the shape is how something went.
	booleanOutcomeNameResult

	// booleanOutcomeNameState is a name ending in State, Context, ContextValue, Properties or Props, or a React hook's,
	// which says the shape is what something is now.
	booleanOutcomeNameState
)

// booleanOutcomeNameKindOf reads the last word of a shape's name, before the words that only say what kind of
// declaration it is, `UploadStateInterface` and `SaveResultOutputSchema` among them.
func booleanOutcomeNameKindOf(name string, roleWords map[string]bool) booleanOutcomeNameKind {
	words := file_name_words.WordsOf(name)
	for len(words) > 0 && roleWords[strings.ToLower(words[len(words)-1])] {
		words = words[:len(words)-1]
	}
	if len(words) == 0 {
		return booleanOutcomeNameNone
	}
	switch strings.ToLower(words[len(words)-1]) {
	case "result", "outcome":
		return booleanOutcomeNameResult
	case "state", "context", "properties", "props":
		return booleanOutcomeNameState
	case "value":
		if len(words) > 1 && strings.EqualFold(words[len(words)-2], "context") {
			return booleanOutcomeNameState
		}
	}
	return booleanOutcomeNameNone
}

// isHookAnswerName reports a type's name that opens with the word Use and goes on, `UseUploadResult`, which is what a
// React hook answers or the hook's own type. `UserResult` opens with another word, and `UseCaseResult` is a use case's.
func isHookAnswerName(name string) bool {
	words := file_name_words.WordsOf(name)
	return len(words) > 1 && words[0] == "Use" && words[1] != "Case" &&
		!booleanOutcomeTypeRoleWords[strings.ToLower(words[1])]
}
