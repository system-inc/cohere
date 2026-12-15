package program

import "github.com/system-inc/cohere/internal/settings"

// fileRuleSettings is RuleSettingsFor's answer for one file.
type fileRuleSettings struct {
	graph      *Graph
	resolution settings.Resolved
}

// RuleOnFor answers from the file's resolution, never from the rules the walk selected for it.
func (ruleSettings fileRuleSettings) RuleOnFor(ruleName string) bool {
	if !ruleSettings.graph.registersRule("RuleOnFor", ruleName) || ruleSettings.graph.LintConfiguration == nil {
		return false
	}
	return ruleSettings.resolution.Enabled(ruleName)
}

// RuleOnEverywhere answers from every file the program lints (Graph.lintedResolutions).
func (ruleSettings fileRuleSettings) RuleOnEverywhere(ruleName string) bool {
	if !ruleSettings.graph.registersRule("RuleOnEverywhere", ruleName) ||
		ruleSettings.graph.LintConfiguration == nil {
		return false
	}
	return ruleSettings.graph.ruleOnEverywhere(ruleName)
}
