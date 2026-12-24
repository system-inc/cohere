package rule

// RuleOptionsFor is the options asked, another rule, runs with on this file: the settings' own for the file, its
// overrides included, as asked's own decoder reads them. A rule that leaves a finding to a second one asks it beside
// Context.RuleAsSevereFor, since that one may be on and told not to look at the place.
//
// It is false where asked is off for the file, so its options say nothing there, and it fails closed as
// Context.RuleOnFor does. The options it gives for a bare severity are unconfigured, as asked's own Run is handed them.
//
// It takes the rule rather than its name so the options come back in the type asked declares, checked by the compiler
// as Registration checks a decoder. A method can't have a type of its own, so it is a function.
func RuleOptionsFor[Options any](ruleContext Context, asked Rule[Options]) (Given[Options], bool) {
	if !ruleContext.asksAbout(asked.Name) || ruleContext.RuleSettings == nil {
		return Given[Options]{}, false
	}
	options, isGiven := ruleContext.RuleSettings.RuleBoundFor(asked.Name).options.(Given[Options])
	return options, isGiven
}
