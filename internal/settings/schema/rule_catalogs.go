package schema

import (
	"encoding/json"
	"fmt"
)

// RuleCatalogs are the rule names each language registers, handed to Build by the program that owns the registries,
// so this package reads no language's registry itself. The TypeScript names fill the JSON schema's rules and the
// declaration's CohereRuleName, and Go's and Swift's fill the declaration's names for the go and swift blocks.
type RuleCatalogs struct {
	TypeScript []string
	Go         []string
	Swift      []string
}

// SwiftRuleNames reads the rule names out of swift_language/Rules.json, cohere-swift's registry as data, which a Swift
// test holds to the registry itself.
func SwiftRuleNames(registry []byte) ([]string, error) {
	var entries []struct {
		Name string `json:"name"`
	}
	if unmarshalError := json.Unmarshal(registry, &entries); unmarshalError != nil {
		return nil, fmt.Errorf(
			"schema: reading the Swift rule names from swift_language/Rules.json: %w",
			unmarshalError,
		)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	return names, nil
}
