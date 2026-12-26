package settings

import "maps"

// ruleReach is which registered rules each config key configures, by the resolver's own test, each
// key asked once.
//
// Each asks the whole registry, and a project's layers name the same keys again and again, so a fresh scan for each
// asking was once most of what a run spent outside its phases (#kgv1pry). A key reaches the same rules every time it
// is asked, so each is asked once for all the loads of one project. They run on one goroutine, so a plain map does,
// and each configuration they make keeps a copy of its own (ownCopy).
type ruleReach struct {
	registeredNames []string
	byKey           map[string]map[string]bool
}

func newRuleReach(registeredNames []string) *ruleReach {
	return &ruleReach{registeredNames: registeredNames, byKey: map[string]map[string]bool{}}
}

// of is the registered rules key configures.
func (reach *ruleReach) of(key string) map[string]bool {
	if reached, found := reach.byKey[key]; found {
		return reached
	}
	reached := map[string]bool{}
	for _, registered := range reach.registeredNames {
		if KeyReachesRule(key, registered) {
			reached[registered] = true
		}
	}
	reach.byKey[key] = reached
	return reached
}

// ownCopy is reach with a memo of its own, for a configuration to keep. A configuration asks its own under a lock of
// its own, so two sharing one memo would write it at once.
func (reach *ruleReach) ownCopy() *ruleReach {
	return &ruleReach{registeredNames: reach.registeredNames, byKey: maps.Clone(reach.byKey)}
}

// sameRuling reports whether two differently spelled keys configure a registered rule in common, as
// inheritedRules.settingOf says of the keys of a chain.
func (reach *ruleReach) sameRuling(left string, right string) bool {
	leftReached := reach.of(left)
	for registered := range reach.of(right) {
		if leftReached[registered] {
			return true
		}
	}
	return false
}

// reachesEvery reports whether key reaches every registered rule inherited reaches, so that inherited
// can be removed without leaving any rule it configured unconfigured.
func (reach *ruleReach) reachesEvery(key string, inherited string) bool {
	reached := reach.of(key)
	for registered := range reach.of(inherited) {
		if !reached[registered] {
			return false
		}
	}
	return true
}
