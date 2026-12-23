package program_test

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
)

// A guard is as severe as the rule that asks only where it is on for the file at a severity no lower than the asking
// rule's there: a warning can't stand in for an error, and a rule that is off can't stand in for anything, one the
// configuration has off among them. The file's overrides decide, and no other file's.
func TestARuleAsksWhetherAnotherIsAsSevereForItsFile(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	for _, row := range []struct {
		name          string
		guard         settings.Severity
		asker         settings.Severity
		heldGuard     settings.Severity
		open, heldToo bool
	}{
		{
			name: "both errors", guard: settings.SeverityError, asker: settings.SeverityError,
			heldGuard: settings.SeverityError, open: true, heldToo: true,
		},
		{
			name: "a warning beside an error", guard: settings.SeverityWarn, asker: settings.SeverityError,
			heldGuard: settings.SeverityError, open: false, heldToo: true,
		},
		{
			name: "an error lowered to a warning by an override", guard: settings.SeverityError,
			asker: settings.SeverityError, heldGuard: settings.SeverityWarn, open: true, heldToo: false,
		},
		{
			name: "both warnings", guard: settings.SeverityWarn, asker: settings.SeverityWarn,
			heldGuard: settings.SeverityError, open: true, heldToo: true,
		},
		{
			name: "the guard off", guard: settings.SeverityOff, asker: settings.SeverityWarn,
			heldGuard: settings.SeverityWarn, open: false, heldToo: true,
		},
		{
			name: "both off", guard: settings.SeverityOff, asker: settings.SeverityOff,
			heldGuard: settings.SeverityWarn, open: false, heldToo: true,
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			configuration := ruleSettingsConfiguration(root, false)
			configuration.Rules[settingsGuardName] = settings.RuleSetting{Severity: row.guard}
			configuration.Rules[settingsAskerName] = settings.RuleSetting{Severity: row.asker}
			configuration.Overrides = []settings.Override{{
				Files: []string{settingsHeldPattern},
				Rules: map[string]settings.RuleSetting{settingsGuardName: {Severity: row.heldGuard}},
			}}
			graph := ruleSettingsGraph(test, root, configuration)
			for file, want := range map[string]bool{"open.ts": row.open, "held/held.ts": row.heldToo} {
				answers := graph.RuleSettingsFor(configuration.Resolve(filepath.Join(root, file)))
				if got := answers.RuleAsSevereFor(settingsGuardName, settingsAskerName); got != want {
					test.Errorf("the guard is as severe for %s: %t, want %t", file, got, want)
				}
			}
		})
	}
}

// With no configuration loaded nothing has said any rule is on, so no rule is as severe as another.
func TestNoRuleIsAsSevereWithNoConfiguration(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	graph := ruleSettingsGraph(test, root, nil)
	if graph.RuleSettingsFor(settings.Resolved{}).RuleAsSevereFor(settingsGuardName, settingsAskerName) {
		test.Error("a rule was as severe as another with no configuration loaded")
	}
}
