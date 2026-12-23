package rule_testing

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// guardedSettings answers the rule under test from the fixture's guards, for the fixture's file. That it asks only
// about the guards it declares is the Context's to check (rule.Context.asksAbout).
type guardedSettings struct {
	guards   Guards
	subject  rule.Traits
	fileName string
}

// RuleOnFor reports whether the fixture set ruleName on for its file.
func (settings guardedSettings) RuleOnFor(ruleName string) bool {
	return settings.guards.settingOf(ruleName) != GuardOffHere
}

// RuleAsSevereFor reports whether the fixture set ruleName on for its file and no less severe there than thanRuleName:
// the rule under test, at an error unless the fixture's guards set it too, or another of its guards. A name that is
// neither panics, so a rule that misspells its own fails its fixtures.
func (settings guardedSettings) RuleAsSevereFor(ruleName string, thanRuleName string) bool {
	severity := severityHere(settings.guards.settingOf(ruleName))
	return severity != 0 && severity >= settings.severityOfAsker(thanRuleName)
}

// RuleLessSevereSomewhere is where the fixture gave ruleName its weakest severity, GuardElsewhereFile or the fixture's
// own file, when that is off or lower than thanRuleName's for the fixture's file.
func (settings guardedSettings) RuleLessSevereSomewhere(
	ruleName string,
	thanRuleName string,
) (rule.RuleWeakened, bool) {
	setting := settings.guards.settingOf(ruleName)
	file, weakest := settings.fileName, severityHere(setting)
	switch setting {
	case GuardOnHereOffElsewhere:
		file, weakest = GuardElsewhereFile, 0
	case GuardOnHereWarnsElsewhere:
		file, weakest = GuardElsewhereFile, 1
	}
	if weakest != 0 && weakest >= settings.severityOfAsker(thanRuleName) {
		return rule.RuleWeakened{}, false
	}
	return rule.RuleWeakened{
		Warns: weakest != 0, File: file, OverrideFiles: []string{file}, OverrideIn: GuardSettingsFile,
	}, true
}

// severityOfAsker is the severity, as severityHere has it, of the rule another is compared with: the rule under test,
// at an error unless the fixture's guards set it by its own name, or another of its guards.
func (settings guardedSettings) severityOfAsker(ruleName string) int {
	if ruleName != settings.subject.Name {
		return severityHere(settings.guards.settingOf(ruleName))
	}
	if own, set := settings.guards[ruleName]; set {
		return severityHere(own)
	}
	return severityHere(GuardOnEverywhere)
}

// severityHere orders the settings by how severe the rule is for the fixture's own file: off, a warning, an error.
func severityHere(setting GuardSetting) int {
	switch setting {
	case GuardOffHere:
		return 0
	case GuardWarnsHere:
		return 1
	}
	return 2
}
