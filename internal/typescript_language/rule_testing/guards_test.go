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
// `LessSevere`, then `AsSevereEverywhere` or what the settings do and where. It reads the checker when it has one, so a
// typed run proves the harness handed the guards to a rule that has a program too.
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
		weakened, isLess := ruleContext.RuleLessSevereSomewhere(guardProbeName)
		if ruleContext.RuleAsSevereEverywhere(guardProbeName) == isLess {
			report("the two questions about every file disagree")
		}
		if isLess {
			report(weakened.Said("it"))
		} else {
			report("AsSevereEverywhere")
		}
		return nil
	},
}

// A fixture's guards reach the rule under test through both harnesses, each way: a guard on everywhere is as severe
// here and everywhere, one off or warning elsewhere is as severe here alone and names the other file, one that warns
// here is less severe to both questions and names the fixture's own, as one off here does. A rule under test that only
// warns itself trusts a guard that warns, and never one that is off. Without guards the rule is told every rule is
// off, with no settings loaded to say where, as a Context built by hand reads.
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
			wantIds: []string{"OnFor", "AsSevere", "AsSevereEverywhere"},
		},
		{
			name:   "warns here",
			guards: Guards{guardProbeName: GuardWarnsHere},
			wantIds: []string{"OnFor", "LessSevere", "only warn with it for `value.ts` by the override for " +
				"`value.ts` in `Cohere.ts`"},
		},
		{
			name:    "warns here, as the rule does",
			guards:  Guards{guardProbeName: GuardWarnsHere, guardProbeRuleName: GuardWarnsHere},
			wantIds: []string{"OnFor", "AsSevere", "AsSevereEverywhere"},
		},
		{
			name:   "on here, off elsewhere",
			guards: Guards{guardProbeName: GuardOnHereOffElsewhere},
			wantIds: []string{"OnFor", "AsSevere", "turn it off for `elsewhere/Elsewhere.ts` by the override for " +
				"`elsewhere/Elsewhere.ts` in `Cohere.ts`"},
		},
		{
			name:   "on here, off elsewhere, and the rule only warns",
			guards: Guards{guardProbeName: GuardOnHereOffElsewhere, guardProbeRuleName: GuardWarnsHere},
			wantIds: []string{"OnFor", "AsSevere", "turn it off for `elsewhere/Elsewhere.ts` by the override for " +
				"`elsewhere/Elsewhere.ts` in `Cohere.ts`"},
		},
		{
			name:   "on here, warns elsewhere",
			guards: Guards{guardProbeName: GuardOnHereWarnsElsewhere},
			wantIds: []string{"OnFor", "AsSevere", "only warn with it for `elsewhere/Elsewhere.ts` by the override " +
				"for `elsewhere/Elsewhere.ts` in `Cohere.ts`"},
		},
		{
			name:    "on here, warns elsewhere, and the rule only warns",
			guards:  Guards{guardProbeName: GuardOnHereWarnsElsewhere, guardProbeRuleName: GuardWarnsHere},
			wantIds: []string{"OnFor", "AsSevere", "AsSevereEverywhere"},
		},
		{
			name:   "off here",
			guards: Guards{guardProbeName: GuardOffHere},
			wantIds: []string{"OffFor", "LessSevere", "turn it off for `value.ts` by the override for `value.ts` in " +
				"`Cohere.ts`"},
		},
		{
			name:   "no guards",
			guards: nil,
			wantIds: []string{"OffFor", "LessSevere", "turn it off for every file, since no settings were loaded to " +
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
			settings := guards.forFixture(rule.Bind(probe, rule.Given[rule.NoOptions]{}).Traits, "value.ts")
			if got := settings.RuleAsSevereFor(guardProbeName, row.than); got != row.want {
				test.Errorf("the guard is as severe: %t, want %t", got, row.want)
			}
		})
	}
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
	for name, asks := range map[string]func(asking rule.Context){
		"RuleOnFor":       func(asking rule.Context) { asking.RuleOnFor(guardProbeName) },
		"RuleAsSevereFor": func(asking rule.Context) { asking.RuleAsSevereFor(guardProbeName, guardProbeRuleName) },
		"RuleAsSevereFor's second rule": func(asking rule.Context) {
			asking.RuleAsSevereFor("probe-declared-guard", guardProbeName)
		},
		"RuleAsSevereEverywhere":  func(asking rule.Context) { asking.RuleAsSevereEverywhere(guardProbeName) },
		"RuleLessSevereSomewhere": func(asking rule.Context) { asking.RuleLessSevereSomewhere(guardProbeName) },
	} {
		undeclared := rule.Rule[rule.NoOptions]{
			Name:       guardProbeRuleName,
			NoListener: rule.NoListenerAnswersInRun,
			Guards:     []string{"probe-declared-guard"},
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
					Guards{guardProbeName: GuardOnEverywhere, "probe-declared-guard": GuardOnEverywhere})
			})
		})
		test.Run(name+", no guards", func(test *testing.T) {
			test.Parallel()
			requirePanic(test, func() { Run(test, undeclared, "value.ts", "export const value = 1;\n") })
		})
	}
}
