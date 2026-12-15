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

// guardProbe reports at the top of its file what it was told about the guard: `OnFor` or `OffFor`, then
// `OnEverywhere` or `OffSomewhere`. It reads the checker when it has one, so a typed run proves the harness handed the
// guards to a rule that has a program too.
var guardProbe = rule.Rule[rule.NoOptions]{
	Name:       "probe-asks-about-a-guard",
	NoListener: rule.NoListenerAnswersInRun,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		report := func(messageId string) {
			ruleContext.ReportRange(core.NewTextRange(0, 0), rule.Message{Id: messageId, Description: messageId})
		}
		if ruleContext.RuleOnFor(guardProbeName) {
			report("OnFor")
		} else {
			report("OffFor")
		}
		if ruleContext.RuleOnEverywhere(guardProbeName) {
			report("OnEverywhere")
		} else {
			report("OffSomewhere")
		}
		return nil
	},
}

// A fixture's guards reach the rule under test through both harnesses, each way: a guard on everywhere answers on
// to both questions, one on here and off elsewhere answers on for the file and off everywhere, and one off here
// answers off to both. Without guards the rule is told every rule is off, as a Context built by hand reads.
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
			wantIds: []string{"OnFor", "OnEverywhere"},
		},
		{
			name:    "on here, off elsewhere",
			guards:  Guards{guardProbeName: GuardOnHereOffElsewhere},
			wantIds: []string{"OnFor", "OffSomewhere"},
		},
		{
			name:    "off here",
			guards:  Guards{guardProbeName: GuardOffHere},
			wantIds: []string{"OffFor", "OffSomewhere"},
		},
		{name: "no guards", guards: nil, wantIds: []string{"OffFor", "OffSomewhere"}},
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
