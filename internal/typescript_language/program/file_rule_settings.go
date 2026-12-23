package program

import (
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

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

// RuleAsSevereFor answers from the file's resolution, as RuleOnFor does. A rule that is off is the least severe, so
// any rule that is on is as severe as one the configuration has off, run only to measure Adamic readiness.
func (ruleSettings fileRuleSettings) RuleAsSevereFor(ruleName string, thanRuleName string) bool {
	if !ruleSettings.graph.registersRule("RuleAsSevereFor", ruleName) ||
		!ruleSettings.graph.registersRule("RuleAsSevereFor", thanRuleName) ||
		ruleSettings.graph.LintConfiguration == nil {
		return false
	}
	status, setting := ruleSettings.resolution.StatusOf(ruleName)
	_, thanSetting := ruleSettings.resolution.StatusOf(thanRuleName)
	return status == settings.StatusEnabled && setting.Severity >= thanSetting.Severity
}

// RuleOffSomewhere answers from every file the program lints (Graph.ruleOffSomewhere).
func (ruleSettings fileRuleSettings) RuleOffSomewhere(ruleName string) (rule.RuleOff, bool) {
	if !ruleSettings.graph.registersRule("RuleOffSomewhere", ruleName) ||
		ruleSettings.graph.LintConfiguration == nil {
		return rule.RuleOff{}, true
	}
	return ruleSettings.graph.ruleOffSomewhere(ruleName)
}
