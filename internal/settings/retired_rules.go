package settings

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// retirement is why cohere no longer has a rule.
type retirement struct {
	// why says it in a few words, to stand after "it went because" or, for a renamed rule, "since".
	why string
	// renamedTo is the rule that does its work now, empty for one that simply went.
	renamedTo string
}

// networkServiceGraphQlWhy is why each rule about the GraphQL calls of Structure's NetworkService went.
const networkServiceGraphQlWhy = "it judged GraphQL calls through Structure's NetworkService, which no longer has them"

// retiredRules is every TypeScript rule a release of cohere since 0.2.1000 had and this one doesn't. A rule that leaves
// the registry, or is renamed, goes here in the same change. internal/rule_names/every_typescript_rule.txt keeps its
// name, and a test and the documentation's generator both fail until it is here, or until its line there is deleted by
// hand, which is right only for a rule no release ever had.
//
// A project named the rule when it was there and did nothing wrong, so its settings load without it and the run says
// so (RetiredRule). A name that was never a rule is a typo, which is still refused (refuseKeysReachingNoRule).
var retiredRules = map[string]retirement{
	"adamic/no-prototype-member-copy": {
		why: "it reported copies that lose nothing",
	},
	"base/boundary-no-global-container": {
		why: "it judged tsyringe's global container, which Base no longer uses",
	},
	"base/correctness-require-matching-provider-return": {
		why: "it judged tsyringe's `@Provider`, which Base no longer uses",
	},
	"base/correctness-require-orm-column-declare": {
		why: "TypeScript itself reports a decorated field that keeps its `declare`",
	},
	"nexus/boundary-no-product-name": {
		why: "each company decides which names to keep out of its own libraries",
	},
	"nexus/correctness-require-json-decode": {
		why:       "it judges `JSON.stringify` as well",
		renamedTo: "nexus/correctness-no-raw-json",
	},
	"nexus/correctness-require-literal-graphql": {
		why: "it judged the text given to Nexus's `gql`, which Nexus no longer has",
	},
	"structure/network-no-string-literal-query": {
		why: networkServiceGraphQlWhy,
	},
	"structure/network-require-hook-options-parameter": {
		why: networkServiceGraphQlWhy,
	},
	"structure/network-require-hook-request-suffix": {
		why: networkServiceGraphQlWhy,
	},
	"structure/network-require-hook-variables-type": {
		why: networkServiceGraphQlWhy,
	},
}

// RetiredTypeScriptRules is the names of every TypeScript rule cohere has retired since 0.2.1000, sorted.
func RetiredTypeScriptRules() []string {
	return slices.Sorted(maps.Keys(retiredRules))
}

// RenamedTo is the rule that does the work of name, a retired rule, now, or empty where none does.
func RenamedTo(name string) string {
	return retiredRules[name].renamedTo
}

// RetiredRule is a rule a settings file still names and cohere no longer has. The file is read as if it didn't, so
// every other setting in it holds, and the run reports each.
type RetiredRule struct {
	// File is the settings file, and Name the rule's key as the file writes it.
	File string
	Name string
	// Why is why the rule went, and RenamedTo the rule that does its work now, empty where none does.
	Why       string
	RenamedTo string
}

// withoutRetiredRules is layer with every key that names a retired rule taken out of its rules, its reasons, its
// departures and its overrides' rules, and those rules, each once, sorted by key. A set is ours, so it is given back
// as it is and refused for naming one. Load knows no registered names, so it can't tell a retired rule from one of
// today's and takes none out.
func withoutRetiredRules(layer settings_file.Layer, reach *ruleReach) (settings_file.Layer, []RetiredRule) {
	if reach.registeredNames == nil || settings_file.IsSet(layer.Path) {
		return layer, nil
	}
	retired := map[string]RetiredRule{}
	isRetired := func(key string) bool {
		if _, isKnown := retired[key]; isKnown {
			return true
		}
		// A key one of today's rules answers to configures that rule, whatever else it was once the name of.
		if IsLinterCheck(key) || len(reach.of(key)) > 0 {
			return false
		}
		for name, retirement := range retiredRules {
			if KeyReachesRule(key, name) {
				retired[key] = RetiredRule{
					File: layer.Path, Name: key, Why: retirement.why, RenamedTo: retirement.renamedTo,
				}
				return true
			}
		}
		return false
	}
	layer.Raw.Rules = withoutKeys(layer.Raw.Rules, isRetired)
	layer.Raw.Reasons = withoutKeys(layer.Raw.Reasons, isRetired)
	layer.Raw.Departures = withoutKeys(layer.Raw.Departures, isRetired)
	overrides := slices.Clone(layer.Raw.Overrides)
	for index := range overrides {
		// An override left with no rule stays, so a later one's number in a refusal is the number in the file.
		overrides[index].Rules = withoutKeys[json.RawMessage](overrides[index].Rules, isRetired)
	}
	layer.Raw.Overrides = overrides
	var found []RetiredRule
	for _, key := range slices.Sorted(maps.Keys(retired)) {
		found = append(found, retired[key])
	}
	return layer, found
}

// withoutKeys is entries less every key isLeftOut holds of, and entries itself where it holds of none.
func withoutKeys[Value any](entries map[string]Value, isLeftOut func(key string) bool) map[string]Value {
	kept := entries
	for key := range entries {
		if !isLeftOut(key) {
			continue
		}
		if len(kept) == len(entries) {
			kept = maps.Clone(entries)
		}
		delete(kept, key)
	}
	return kept
}
