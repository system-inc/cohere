package rule_testing

import (
	"fmt"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// GuardSetting is how a fixture's configuration has another rule, as the rule under test asks about it through
// rule.Context.RuleOnFor, RuleAsSevereFor, RuleOnEverywhere and RuleOffSomewhere. The rule under test is at an error
// unless the guards set it by its own name, and so is a guard that is on, unless it is GuardWarnsHere. The options a
// guard runs with are GuardOptions'.
type GuardSetting string

const (
	// GuardOnEverywhere is a rule on for the fixture's file and for every other file the program lints.
	GuardOnEverywhere GuardSetting = "OnEverywhere"

	// GuardOnHereOffElsewhere is a rule on for the fixture's file and off for some other linted file, by an
	// override there: RuleOnFor answers on and RuleOnEverywhere off. RuleOffSomewhere names that file as
	// GuardElsewhereFile, turned off by an override naming it in GuardSettingsFile.
	GuardOnHereOffElsewhere GuardSetting = "OnHereOffElsewhere"

	// GuardWarnsHere is a rule on for every file the program lints and only a warning for the fixture's, so it is on
	// to both questions and not as severe as a rule at an error.
	GuardWarnsHere GuardSetting = "WarnsHere"

	// GuardOffHere is a rule off for the fixture's file, by an override or at the top: both answer off.
	// RuleOffSomewhere names the fixture's file, turned off by an override naming it in GuardSettingsFile.
	GuardOffHere GuardSetting = "OffHere"
)

// GuardElsewhereFile is the linted file a GuardOnHereOffElsewhere guard is off for, and GuardSettingsFile the
// settings file whose override turns a guard off, as RuleOffSomewhere names them to the rule under test.
const (
	GuardElsewhereFile = "elsewhere/Elsewhere.ts"
	GuardSettingsFile  = "Cohere.ts"
)

// Guards is the settings a fixture hands the rule under test about other rules, by name: the rule.RuleSettings the
// walk would hand the rule for the fixture's file under a configuration that set each named rule that way, so a
// rule whose trust hangs on a guard can be fixtured with the guard on and off (#m9vy9pw).
//
// A name the fixture did not set panics, the way the walk panics under a test binary on a name the registry does not
// hold: a fixture says how every guard its rule asks about is set, so a misspelled guard fails the fixture rather than
// reading as a guard that is never on. A name the rule doesn't declare among its rule.Traits.Guards panics whatever the
// fixture sets (rule.Context.asksAbout).
type Guards map[string]GuardSetting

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

// GuardOptions is the options a fixture's guards run with, as the rule under test asks for them through
// rule.RuleOptionsFor: each guard by its name, bound to its options as rule.Bind or a registered rule's own decoder
// (rule.Entry.Bind) binds it. A guard on for a bare severity is bound with none.
type GuardOptions map[string]rule.Bound

// boundOf is ruleName as the fixture bound it. A guard that is on and that the fixture gave no options panics, for the
// reason settingOf does: a fixture says everything its rule asks.
func (options GuardOptions) boundOf(ruleName string) rule.Bound {
	bound, given := options[ruleName]
	if !given {
		// Invariant: a fixture binds every guard its rule asks the options of, so a missing one is the fixture's
		// mistake, and the panic fails the test that ran it.
		panic(fmt.Sprintf("the rule asked which options %q runs with, which the fixture's GuardOptions do not say",
			ruleName))
	}
	return bound
}

// forFixture is guards as the rule.RuleSettings handed to the rule under test, subject, for the fixture's file,
// fileName. options is what the guards run with, nil for a rule that doesn't ask.
func (guards Guards) forFixture(subject rule.Traits, fileName string, options GuardOptions) rule.RuleSettings {
	return guardedSettings{guards: guards, options: options, subject: subject, fileName: fileName}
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
	bound := rule.Bind(subject, options)
	return runParsed(test, bound, fileName, sourceText, nil, guards.forFixture(bound.Traits, fileName, nil), nil)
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
	return RunTypedFilesGuardedWithOptions(test, subject, files, subjectFileName, options, guards, nil)
}

// RunTypedFilesGuardedWithOptions is RunTypedFilesGuarded for a rule that also asks which options another runs with
// (rule.RuleOptionsFor), told them by guardOptions.
func RunTypedFilesGuardedWithOptions[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	options rule.Given[Options],
	guards Guards,
	guardOptions GuardOptions,
) Result {
	test.Helper()
	bound := rule.Bind(subject, options)
	bindAt := func(string) (rule.Bound, *capturedRun) { return bound, nil }
	return runTypedFiles(test, bindAt, files, subjectFileName, nil, fixtureForm{},
		guards.forFixture(bound.Traits, subjectFileName, guardOptions))
}

// RunTypedVerbatimFilesGuarded is RunTypedVerbatimFilesBound for a rule that asks about other rules, told what guards
// and guardOptions say of each, so an upstream corpus's rows can be run with the rules set beside one another.
func RunTypedVerbatimFilesGuarded(
	test *testing.T,
	subject rule.Bound,
	files map[string]string,
	subjectFileName string,
	guards Guards,
	guardOptions GuardOptions,
) Result {
	test.Helper()
	bindAt := func(string) (rule.Bound, *capturedRun) { return subject, nil }
	return runTypedFiles(test, bindAt, files, subjectFileName, nil, fixtureForm{verbatim: true},
		guards.forFixture(subject.Traits, subjectFileName, guardOptions))
}
