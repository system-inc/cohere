package settings

import (
	"maps"
	"slices"
)

// inheritedRules is what the layers below one wrote, frozen before it writes anything, and which of their keys
// configure each registered rule, so the entry a key inherits from is found by the rules it reaches rather than by
// comparing it with every key below.
type inheritedRules struct {
	settings map[string]RuleSetting
	byRule   map[string][]string
	reach    *ruleReach
}

// newInheritedRules is rules as they are now.
func newInheritedRules(rules map[string]RuleSetting, reach *ruleReach) inheritedRules {
	inherited := inheritedRules{settings: maps.Clone(rules), byRule: map[string][]string{}, reach: reach}
	for key := range rules {
		for registered := range reach.of(key) {
			inherited.byRule[registered] = append(inherited.byRule[registered], key)
		}
	}
	return inherited
}

// settingOf finds the entry an earlier layer wrote for the same ruling as name, and says whether name replaces that
// entry outright.
//
// The same key is always the same ruling. A different spelling is the same ruling when the two keys reach a
// registered rule in common, so a project cannot step around the ruling it extends by spelling the key differently.
// That is decided by the registry rather than by the names. `nexus/x` and `x` look like one ruling and are, when only
// `x` is registered. `@typescript-eslint/no-invalid-this` and `no-invalid-this` look the same way and are two rules, a
// core rule and its typescript-eslint twin; they still share a ruling, because the resolver lets the qualified key
// configure the core rule when no key names it exactly (#hprjh4s). Without registered names only the same key matches.
func (inherited inheritedRules) settingOf(name string) (string, RuleSetting, bool, bool) {
	if setting, found := inherited.settings[name]; found {
		return name, setting, true, true
	}
	var matches []string
	for registered := range inherited.reach.of(name) {
		matches = append(matches, inherited.byRule[registered]...)
	}
	if len(matches) == 0 {
		return "", RuleSetting{}, false, false
	}
	// The first by name, so two spellings in one base resolve the same way on every run.
	inheritedName := slices.Min(matches)
	return inheritedName, inherited.settings[inheritedName], true, inherited.reach.reachesEvery(name, inheritedName)
}
