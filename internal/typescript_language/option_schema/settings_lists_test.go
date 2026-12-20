package option_schema

import (
	"encoding/json"
	"testing"
)

// The settings lists are exactly the declared ones, each with its reason, for the reason Extensions are: each is a
// decision to accept a shape upstream refuses.
func TestSettingsListsAreExactlyTheDeclaredOnes(test *testing.T) {
	test.Parallel()
	if len(SettingsLists) != 1 {
		test.Fatalf("there are %d settings lists, and exactly 1 is declared", len(SettingsLists))
	}
	for _, list := range SettingsLists {
		if list.Reason == "" {
			test.Errorf("%s's settings list %q carries no reason", list.Plugin, list.Key)
		}
	}
}

// better-tailwindcss's settings may write entryPoint as a list, each candidate held to upstream's schema, while a
// rule's own option element takes entryPoint as upstream does, one path (#e9cv52v).
func TestEntryPointIsAListInSettingsAlone(test *testing.T) {
	test.Parallel()
	const ruleName = "better-tailwindcss/no-unknown-classes"
	list := json.RawMessage(`{"entryPoint": ["./source/theme/styles/theme.css", "./app/_theme/styles/theme.css"]}`)
	single := json.RawMessage(`{"entryPoint": "./app/_theme/styles/theme.css"}`)

	if checkError := CheckSettings("better-tailwindcss", ruleName, list); checkError != nil {
		test.Errorf("settings' list of candidates was refused: %v", checkError)
	}
	if checkError := CheckSettings("better-tailwindcss", ruleName, single); checkError != nil {
		test.Errorf("settings' one path was refused: %v", checkError)
	}
	if checkError := Check(ruleName, []json.RawMessage{list}); checkError == nil {
		test.Error("a rule's own option element took entryPoint as a list, which upstream's schema refuses")
	}
	if checkError := CheckSettings("another-plugin", ruleName, list); checkError == nil {
		test.Error("a plugin no settings list names took entryPoint as a list")
	}
	wrongCandidate := json.RawMessage(`{"entryPoint": ["./a.css", 7]}`)
	if checkError := CheckSettings("better-tailwindcss", ruleName, wrongCandidate); checkError == nil {
		test.Error("a candidate upstream's schema refuses was taken")
	}
	emptyList := json.RawMessage(`{"entryPoint": []}`)
	if checkError := CheckSettings("better-tailwindcss", ruleName, emptyList); checkError == nil {
		test.Error("an empty list was taken, though it names nothing")
	}
}
