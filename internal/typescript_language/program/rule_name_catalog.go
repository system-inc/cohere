package program

// ruleNameCatalog answers whether a rule name a suppression comment wrote exists anywhere cohere can
// see: a registered rule, an alias a registered rule declares, or a key in the config at any severity (a
// decision recorded about a rule cohere has not ported yet still proves the rule exists).
//
// "Exists" is by the whole name, as RuleSpelling matches one: a plugin prefix on a known name is not a
// spelling of it unless a rule declares it or the config keys it (#gkw218q). A looser test would stay
// silent on a directive that silences nothing, which is the case this exists to report.
type ruleNameCatalog struct {
	names map[string]bool

	// registeredByBareName maps a registered rule's name without its plugin prefix to the full name,
	// so a directive written under a stale prefix (`structure/x` for `nexus/x`) can be told what it
	// probably meant.
	registeredByBareName map[string]string
}

func (catalog *ruleNameCatalog) exists(name string) bool {
	return catalog.names[name]
}
