package rule_testing

import (
	"fmt"
	"slices"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// guardedSettings answers the rule under test from the fixture's guards, for the fixture's file.
type guardedSettings struct {
	guards   Guards
	subject  rule.Traits
	fileName string
}

// RuleOnFor reports whether the fixture set ruleName on for its file.
func (settings guardedSettings) RuleOnFor(ruleName string) bool {
	return settings.asked(ruleName) != GuardOffHere
}

// RuleAsSevereFor reports whether the fixture set ruleName on for its file and no less severe there than thanRuleName:
// the rule under test, at an error unless the fixture's guards set it too, or another of its guards. A name that is
// neither panics, so a rule that misspells its own fails its fixtures.
func (settings guardedSettings) RuleAsSevereFor(ruleName string, thanRuleName string) bool {
	setting, than := settings.asked(ruleName), GuardOnEverywhere
	if thanRuleName != settings.subject.Name {
		than = settings.asked(thanRuleName)
	} else if own, set := settings.guards[thanRuleName]; set {
		than = own
	}
	return setting != GuardOffHere && severityHere(setting) >= severityHere(than)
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
	switch settings.asked(ruleName) {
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

// asked is the fixture's setting for ruleName, which the rule under test must declare among its guards.
func (settings guardedSettings) asked(ruleName string) GuardSetting {
	if !slices.Contains(settings.subject.Guards, ruleName) {
		// Invariant: a rule declares every guard it asks about, so `--verbose` names each trust it withdraws, and the
		// panic fails the fixture of a rule that asks about one it left out.
		panic(fmt.Sprintf("%s asked about %q, which it doesn't declare among its Guards", settings.subject.Name,
			ruleName))
	}
	return settings.guards.settingOf(ruleName)
}
