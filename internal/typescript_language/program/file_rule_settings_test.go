package program_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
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

// settingsGuardOptions is what the guard may be told to look at.
type settingsGuardOptions struct {
	Looks bool `json:"looks"`
}

// A rule is told the options another runs with on its own file, read by that rule's decoder: an override's where one
// says otherwise there, and none where the file has the rule off or its options can't be read.
func TestARuleAsksWhichOptionsAnotherRunsWithOnItsFile(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	guard := rule.Rule[settingsGuardOptions]{
		Name:       settingsGuardName,
		NoListener: rule.NoListenerAnswersInRun,
		Run: func(ruleContext rule.Context, options rule.Given[settingsGuardOptions]) rule.Listeners {
			return nil
		},
	}
	entry, entryError := rule.EntryOf(rule.Registration[settingsGuardOptions]{
		Rule: guard, Decode: rule.DecodeOptionsInto[settingsGuardOptions](),
	})
	if entryError != nil {
		test.Fatal(entryError)
	}
	registry := settings.OptionsRegistry{settingsGuardName: {
		Unconfigured: entry.Unconfigured,
		Decode:       func(raw json.RawMessage) (rule.Bound, error) { return entry.Bind(raw, rule.OptionsBase{}) },
	}}
	set := func(severity settings.Severity, options ...string) settings.RuleSetting {
		setting := settings.RuleSetting{Severity: severity}
		for _, option := range options {
			setting.Options = append(setting.Options, json.RawMessage(option))
		}
		return setting
	}
	looks, looksAway := set(settings.SeverityError, `{"looks": true}`), set(settings.SeverityError, `{"looks": false}`)
	bare, off := set(settings.SeverityError), set(settings.SeverityOff)
	unreadable := set(settings.SeverityError, `{"looking": true}`)
	for _, row := range []struct {
		name             string
		guard, heldGuard settings.RuleSetting
		open, held       string
	}{
		{"an override with options of its own", looks, looksAway, "looks", "looks away"},
		{"options an override brings", bare, looks, "bare", "looks"},
		{"off by an override", looks, off, "looks", "not told"},
		{"on by an override", off, looks, "not told", "looks"},
		{"options it can't read", looks, unreadable, "looks", "not told"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			configuration := ruleSettingsConfiguration(root, false)
			configuration.Rules[settingsGuardName] = row.guard
			configuration.Overrides = []settings.Override{{
				Files: []string{settingsHeldPattern},
				Rules: map[string]settings.RuleSetting{settingsGuardName: row.heldGuard},
			}}
			graph := ruleSettingsGraph(test, root, configuration)
			graph.RuleOptions = registry
			for file, want := range map[string]string{"open.ts": row.open, "held/held.ts": row.held} {
				given, isTold := rule.RuleOptionsFor(rule.Context{
					RuleSettings: graph.RuleSettingsFor(configuration.Resolve(filepath.Join(root, file))),
				}, guard)
				options, isConfigured := given.Read()
				got := "looks away"
				switch {
				case !isTold:
					got = "not told"
				case !isConfigured:
					got = "bare"
				case options.Looks:
					got = "looks"
				}
				if got != want {
					test.Errorf("asked for the guard's options on %s: %s, want %s", file, got, want)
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
