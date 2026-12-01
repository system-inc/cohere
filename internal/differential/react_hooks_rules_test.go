package differential

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// reactHooksRules names exactly the react-hooks rules cohere registers (#a2sc8d3).
//
// A rule missing from the list fails without a sound: oxlint prints it `react(x)`, NormalizeRuleName
// keeps that as `react/x`, a rule cohere lacks, and every disagreement on it is excused as not-ported.
// A name the list holds and the registry does not would send the gate's `react(x)` to a rule cohere
// lacks under either spelling. So the list is held to the registry here, in both directions.
//
// The registry is read in a test rather than at run time because it links every rule package, and
// internal/differential and command/cohere-differential link none: reading it there would rebuild both
// on every rule edit, for a list that changes when a rule is ported. A test that links the registry
// reruns on exactly that edit, which is when the answer can change.
func TestTheReactHooksRulesAreTheOnesCohereRegisters(test *testing.T) {
	test.Parallel()
	registeredReactHooksRules := map[string]bool{}
	registeredReactRules := map[string]bool{}
	for _, name := range registry.Names() {
		if rule, isReactHooks := strings.CutPrefix(name, "react-hooks/"); isReactHooks {
			registeredReactHooksRules[rule] = true
		}
		if rule, isReact := strings.CutPrefix(name, "react/"); isReact {
			registeredReactRules[rule] = true
		}
	}
	// An empty registry would agree with an empty list, and with nothing else.
	if len(registeredReactHooksRules) == 0 {
		test.Fatal("the registry holds no react-hooks rule, so there is nothing to hold the list to")
	}

	for rule := range registeredReactHooksRules {
		if !reactHooksRules[rule] {
			test.Errorf(
				"react-hooks/%s is registered and missing from reactHooksRules, so the gate's react(%s) reads as not-ported",
				rule, rule,
			)
		}
	}
	for rule := range reactHooksRules {
		if !registeredReactHooksRules[rule] {
			test.Errorf("reactHooksRules holds %s, and cohere registers no react-hooks/%s", rule, rule)
		}
	}

	// NormalizeRuleName's react arm decides by the rule's own name, which holds only while no name is
	// in both plugins: a name in both would send the gate's react rule to the react-hooks one.
	for rule := range registeredReactHooksRules {
		if registeredReactRules[rule] {
			test.Errorf("react/%s and react-hooks/%s are both registered, so react(%s) names either", rule, rule, rule)
		}
	}
}
