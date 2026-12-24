package rule_testing

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// guardedSettings answers the rule under test from the fixture's guards, for the fixture's file. That it asks only
// about the guards it declares is the Context's to check (rule.Context.asksAbout).
type guardedSettings struct {
	guards   Guards
	options  GuardOptions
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
	setting, than := settings.guards.settingOf(ruleName), GuardOnEverywhere
	if thanRuleName != settings.subject.Name {
		than = settings.guards.settingOf(thanRuleName)
	} else if own, set := settings.guards[thanRuleName]; set {
		than = own
	}
	return setting != GuardOffHere && severityHere(setting) >= severityHere(than)
}

// RuleBoundFor is ruleName as the fixture's options bound it, and the zero Bound where the fixture set it off for its
// file.
func (settings guardedSettings) RuleBoundFor(ruleName string) rule.Bound {
	if !settings.RuleOnFor(ruleName) {
		return rule.Bound{}
	}
	return settings.options.boundOf(ruleName)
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

// RuleOffSomewhere is where the fixture set ruleName off: GuardElsewhereFile, the fixture's own file, or nowhere.
func (settings guardedSettings) RuleOffSomewhere(ruleName string) (rule.RuleOff, bool) {
	switch settings.guards.settingOf(ruleName) {
	case GuardOnHereOffElsewhere:
		return rule.RuleOff{
			File: GuardElsewhereFile, OverrideFiles: []string{GuardElsewhereFile}, OverrideIn: GuardSettingsFile,
		}, true
	case GuardOffHere:
		return rule.RuleOff{
			File: settings.fileName, OverrideFiles: []string{settings.fileName}, OverrideIn: GuardSettingsFile,
		}, true
	}
	return rule.RuleOff{}, false
}
