package rule_testing

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// guardProbeName is the guard the probe asks about.
const guardProbeName = "probe-guard"

// guardProbeRuleName is the probe's own name, which it compares the guard's severity with.
const guardProbeRuleName = "probe-asks-about-a-guard"

// guardProbe reports at the top of its file what it was told about the guard: `OnFor` or `OffFor`, then `AsSevere` or
// `LessSevere`, then `OnEverywhere` or `OffSomewhere`. It reads the checker when it has one, so a typed run proves the
// harness handed the guards to a rule that has a program too.
var guardProbe = rule.Rule[rule.NoOptions]{
	Name:       guardProbeRuleName,
	NoListener: rule.NoListenerAnswersInRun,
	Guards:     []string{guardProbeName},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		report := func(messageId string) {
			ruleContext.ReportRange(core.NewTextRange(0, 0), rule.Message{Id: messageId, Description: messageId})
		}
		if ruleContext.RuleOnFor(guardProbeName) {
			report("OnFor")
		} else {
			report("OffFor")
		}
		if ruleContext.RuleAsSevereFor(guardProbeName, guardProbeRuleName) {
			report("AsSevere")
		} else {
			report("LessSevere")
		}
		if where, off := ruleContext.RuleOffSomewhere(guardProbeName); off {
			report("OffSomewhere " + where.Where())
		} else {
			report("OnEverywhere")
		}
		return nil
	},
}

// A fixture's guards reach the rule under test through both harnesses, each way: a guard on everywhere answers on
// to both questions, one on here and off elsewhere answers on for the file and off somewhere, naming the other file,
// one that warns here is on to both and less severe than the rule under test, and one off here answers off to both,
// naming the fixture's own. Without guards the rule is told every rule is off,
// with no settings loaded to say where, as a Context built by hand reads.
func TestAFixturesGuardsReachTheRuleBothWays(test *testing.T) {
	test.Parallel()
	source := "export const value = 1;\n"
	for _, row := range []struct {
		name    string
		guards  Guards
		wantIds []string
	}{
		{
			name:    "on everywhere",
			guards:  Guards{guardProbeName: GuardOnEverywhere},
			wantIds: []string{"OnFor", "AsSevere", "OnEverywhere"},
		},
		{
			name:    "warns here",
			guards:  Guards{guardProbeName: GuardWarnsHere},
			wantIds: []string{"OnFor", "LessSevere", "OnEverywhere"},
		},
		{
			name:   "on here, off elsewhere",
			guards: Guards{guardProbeName: GuardOnHereOffElsewhere},
			wantIds: []string{"OnFor", "AsSevere", "OffSomewhere `elsewhere/Elsewhere.ts` by the override for " +
				"`elsewhere/Elsewhere.ts` in `Cohere.ts`"},
		},
		{
			name:   "off here",
			guards: Guards{guardProbeName: GuardOffHere},
			wantIds: []string{"OffFor", "LessSevere", "OffSomewhere `value.ts` by the override for `value.ts` in " +
				"`Cohere.ts`"},
		},
		{
			name:   "no guards",
			guards: nil,
			wantIds: []string{"OffFor", "LessSevere", "OffSomewhere every file, since no settings were loaded to " +
				"turn it on"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			results := map[string]Result{}
			if row.guards == nil {
				results["parsed"] = Run(test, guardProbe, "value.ts", source)
				results["typed"] = RunTyped(test, guardProbe, "value.ts", source)
			} else {
				unconfigured := rule.Given[rule.NoOptions]{}
				results["parsed"] = RunGuarded(test, guardProbe, "value.ts", source, unconfigured, row.guards)
				results["typed"] = RunTypedFilesGuarded(
					test,
					guardProbe,
					map[string]string{"value.ts": source},
					"value.ts",
					unconfigured,
					row.guards,
				)
			}
			for harness, result := range results {
				if got := result.MessageIds(); !reflect.DeepEqual(got, row.wantIds) {
					test.Errorf("the %s harness told the rule %v, want %v", harness, got, row.wantIds)
				}
			}
		})
	}
}

// A rule may compare a guard with itself, at whatever severity the fixture gives it, or with another of its guards, and
// a rule that is off is as severe as none, itself off or not.
func TestAGuardIsComparedAsSevereAsTheFixtureSaysTheOtherIs(test *testing.T) {
	test.Parallel()
	const second = "probe-second-guard"
	for _, row := range []struct {
		name    string
		than    string
		guard   GuardSetting
		thanSet GuardSetting
		want    bool
	}{
		{"an error beside the rule at a warning", guardProbeRuleName, GuardOnEverywhere, GuardWarnsHere, true},
		{"two warnings, one the rule's own", guardProbeRuleName, GuardWarnsHere, GuardWarnsHere, true},
		{"a warning beside the rule at an error", guardProbeRuleName, GuardWarnsHere, GuardOnEverywhere, false},
		{"both off", guardProbeRuleName, GuardOffHere, GuardOffHere, false},
		{"a warning beside another guard at an error", second, GuardWarnsHere, GuardOnEverywhere, false},
		{"a warning beside another guard at a warning", second, GuardWarnsHere, GuardWarnsHere, true},
		{"an error off for another file beside an error", second, GuardOnHereOffElsewhere, GuardOnEverywhere, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			probe := guardProbe
			probe.Guards = []string{guardProbeName, second}
			guards := Guards{guardProbeName: row.guard, row.than: row.thanSet}
			settings := guards.forFixture(rule.Bind(probe, rule.Given[rule.NoOptions]{}).Traits, "value.ts", nil)
			if got := settings.RuleAsSevereFor(guardProbeName, row.than); got != row.want {
				test.Errorf("the guard is as severe: %t, want %t", got, row.want)
			}
		})
	}
}

// guardProbeOptions is what the guard may be told to look at.
type guardProbeOptions struct {
	Looks bool
}

// A rule is told the options a guard runs with in the type the guard declares, a bare severity's as none, and nothing
// at all where the guard is off, no settings say anything, or another rule goes by its name with options of its own.
func TestARuleIsToldTheOptionsAGuardRunsWith(test *testing.T) {
	test.Parallel()
	guard := rule.Rule[guardProbeOptions]{Name: guardProbeName}
	looking := rule.Bind(guard, rule.Configured(guardProbeOptions{Looks: true}))
	for _, row := range []struct {
		name    string
		setting GuardSetting
		bound   rule.Bound
		want    string
	}{
		{"options written", GuardOnEverywhere, looking, "looks: true, configured: true, told: true"},
		{"options written, at a warning", GuardWarnsHere, looking, "looks: true, configured: true, told: true"},
		{"a bare severity", GuardOnEverywhere, rule.Bind(guard, rule.Given[guardProbeOptions]{}),
			"looks: false, configured: false, told: true"},
		{"off here", GuardOffHere, looking, "looks: false, configured: false, told: false"},
		{"options of another type", GuardOnEverywhere,
			rule.Bind(rule.Rule[rule.NoOptions]{Name: guardProbeName}, rule.Given[rule.NoOptions]{}),
			"looks: false, configured: false, told: false"},
		{"no settings", "", looking, "looks: false, configured: false, told: false"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			asking := rule.Context{Asking: &guardProbeTraits}
			if row.setting != "" {
				asking.RuleSettings = Guards{guardProbeName: row.setting}.forFixture(guardProbeTraits, "value.ts",
					GuardOptions{guardProbeName: row.bound})
			}
			given, isTold := rule.RuleOptionsFor(asking, guard)
			options, isConfigured := given.Read()
			got := fmt.Sprintf("looks: %t, configured: %t, told: %t", options.Looks, isConfigured, isTold)
			if got != row.want {
				test.Errorf("the rule was told %q, want %q", got, row.want)
			}
		})
	}
}

// guardProbeTraits is what the probe declares of itself.
var guardProbeTraits = rule.Bind(guardProbe, rule.Given[rule.NoOptions]{}).Traits

// A guard that is on and whose options the fixture did not say panics, naming it.
func TestAGuardWithoutTheFixturesOptionsPanics(test *testing.T) {
	test.Parallel()
	defer func() {
		if recovered := fmt.Sprint(recover()); !strings.Contains(recovered, guardProbeName) {
			test.Errorf("asking for options no fixture gave recovered %v, want a panic naming %q", recovered,
				guardProbeName)
		}
	}()
	asking := rule.Context{
		Asking:       &guardProbeTraits,
		RuleSettings: Guards{guardProbeName: GuardOnEverywhere}.forFixture(guardProbeTraits, "value.ts", nil),
	}
	rule.RuleOptionsFor(asking, rule.Rule[guardProbeOptions]{Name: guardProbeName})
}

// A guard the fixture did not set panics, naming it, so a misspelled guard fails its fixture.
func TestAGuardTheFixtureDidNotSetPanics(test *testing.T) {
	test.Parallel()
	defer func() {
		recovered := recover()
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), guardProbeName) {
			test.Errorf("asking about an unset guard recovered %v, want a panic naming %q", recovered, guardProbeName)
		}
	}()
	RunGuarded(
		test,
		guardProbe,
		"value.ts",
		"export const value = 1;\n",
		rule.Given[rule.NoOptions]{},
		Guards{"probe-guard-misspelled": GuardOnEverywhere},
	)
}

// Each question about a guard the rule doesn't declare among its Guards panics, naming the rule and the guard, in a
// fixture that sets the guard and in one that sets none, so the list the findings key and `--verbose` read can't fall
// behind what any rule with a fixture asks (#pkjhz78).
func TestAGuardTheRuleDoesNotDeclarePanics(test *testing.T) {
	test.Parallel()
	const declaredName = "probe-declared-guard"
	for name, asks := range map[string]func(asking rule.Context){
		"RuleOnFor":       func(asking rule.Context) { asking.RuleOnFor(guardProbeName) },
		"RuleAsSevereFor": func(asking rule.Context) { asking.RuleAsSevereFor(guardProbeName, guardProbeRuleName) },
		"RuleAsSevereFor's second rule": func(asking rule.Context) {
			asking.RuleAsSevereFor(declaredName, guardProbeName)
		},
		"RuleOnEverywhere": func(asking rule.Context) { asking.RuleOnEverywhere(guardProbeName) },
		"RuleOffSomewhere": func(asking rule.Context) { asking.RuleOffSomewhere(guardProbeName) },
		"RuleOptionsFor": func(asking rule.Context) {
			rule.RuleOptionsFor(asking, rule.Rule[guardProbeOptions]{Name: guardProbeName})
		},
	} {
		undeclared := rule.Rule[rule.NoOptions]{
			Name:       guardProbeRuleName,
			NoListener: rule.NoListenerAnswersInRun,
			Guards:     []string{declaredName},
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				asks(ruleContext)
				return nil
			},
		}
		requirePanic := func(test *testing.T, run func()) {
			test.Helper()
			defer func() {
				recovered := fmt.Sprint(recover())
				if !strings.Contains(recovered, guardProbeName) || !strings.Contains(recovered, guardProbeRuleName) {
					test.Errorf("asking about an undeclared guard recovered %v, want a panic naming %q and %q",
						recovered, guardProbeRuleName, guardProbeName)
				}
			}()
			run()
		}
		test.Run(name+", guards set", func(test *testing.T) {
			test.Parallel()
			requirePanic(test, func() {
				RunGuarded(test, undeclared, "value.ts", "export const value = 1;\n", rule.Given[rule.NoOptions]{},
					Guards{guardProbeName: GuardOnEverywhere, declaredName: GuardOnEverywhere})
			})
		})
		test.Run(name+", no guards", func(test *testing.T) {
			test.Parallel()
			requirePanic(test, func() { Run(test, undeclared, "value.ts", "export const value = 1;\n") })
		})
	}
}
