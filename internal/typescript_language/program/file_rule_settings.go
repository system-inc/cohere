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

// RuleLessSevereSomewhere compares ruleName's weakest severity over every file the program lints (Graph.weakestOf)
// with thanRuleName's in this file, where a rule that is off is the least severe, as RuleAsSevereFor has it.
func (ruleSettings fileRuleSettings) RuleLessSevereSomewhere(
	ruleName string,
	thanRuleName string,
) (rule.RuleWeakened, bool) {
	if !ruleSettings.graph.registersRule("RuleLessSevereSomewhere", ruleName) ||
		!ruleSettings.graph.registersRule("RuleLessSevereSomewhere", thanRuleName) ||
		ruleSettings.graph.LintConfiguration == nil {
		return rule.RuleWeakened{}, true
	}
	_, thanSetting := ruleSettings.resolution.StatusOf(thanRuleName)
	weakest := ruleSettings.graph.weakestOf(ruleName)
	if weakest.severity != settings.SeverityOff && weakest.severity >= thanSetting.Severity {
		return rule.RuleWeakened{}, false
	}
	return weakest.where, true
}
