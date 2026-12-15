package rule_testing

import (
	"fmt"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// GuardSetting is how a fixture's configuration has another rule, as the rule under test asks about it through
// rule.Context.RuleOnFor and RuleOnEverywhere.
type GuardSetting string

const (
	// GuardOnEverywhere is a rule on for the fixture's file and for every other file the program lints.
	GuardOnEverywhere GuardSetting = "OnEverywhere"

	// GuardOnHereOffElsewhere is a rule on for the fixture's file and off for some other linted file, by an
	// override there: RuleOnFor answers on and RuleOnEverywhere off.
	GuardOnHereOffElsewhere GuardSetting = "OnHereOffElsewhere"

	// GuardOffHere is a rule off for the fixture's file, by an override or at the top: both answer off.
	GuardOffHere GuardSetting = "OffHere"
)

// Guards is the settings a fixture hands the rule under test about other rules, by name. It is the rule.RuleSettings
// the walk would hand the rule for the fixture's file under a configuration that set each named rule that way, so a
// rule whose trust hangs on a guard can be fixtured with the guard on and off (#m9vy9pw).
//
// A name the fixture did not set panics, the way the walk panics under a test binary on a name the registry does not
// hold: a fixture says how every guard its rule asks about is set, so a misspelled guard fails the fixture rather than
// reading as a guard that is never on.
type Guards map[string]GuardSetting

// RuleOnFor reports whether the fixture set ruleName on for its file.
func (guards Guards) RuleOnFor(ruleName string) bool {
	setting := guards.settingOf(ruleName)
	return setting == GuardOnEverywhere || setting == GuardOnHereOffElsewhere
}

// RuleOnEverywhere reports whether the fixture set ruleName on for every linted file.
func (guards Guards) RuleOnEverywhere(ruleName string) bool {
	return guards.settingOf(ruleName) == GuardOnEverywhere
}

// settingOf is the setting the fixture gave ruleName.
func (guards Guards) settingOf(ruleName string) GuardSetting {
	setting, set := guards[ruleName]
	if !set {
		// Invariant: a fixture sets every guard its rule asks about, so an unset name is a misspelling in the rule
		// or the fixture, and the panic fails the test that ran it.
		panic(fmt.Sprintf("the rule asked about %q, which the fixture's guards do not set", ruleName))
	}
	return setting
}

// RunGuarded is RunGiven for a rule that asks about other rules, told what guards says of each. No case it runs is
// captured for the docs: the docs show a case's source and options, and a verdict that turns on a guard set by the
// fixture would read there as the rule contradicting itself.
func RunGuarded[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options rule.Given[Options],
	guards Guards,
) Result {
	test.Helper()
	return runParsed(test, rule.Bind(subject, options), fileName, sourceText, nil, guards)
}

// RunTypedFilesGuarded is RunTypedFilesGiven for a rule that asks about other rules, told what guards says of each.
// One file is a map of one. Not captured for the docs, for RunGuarded's reason.
func RunTypedFilesGuarded[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	options rule.Given[Options],
	guards Guards,
) Result {
	test.Helper()
	bindAt := func(string) (rule.Bound, *capturedRun) { return rule.Bind(subject, options), nil }
	return runTypedFiles(test, bindAt, files, subjectFileName, nil, fixtureForm{}, guards)
}
