package registry

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
)

// projectConfigurationPath is the settings package's project fixture: the sets cohere carries that a
// Structure app extends, with the app's own ignores and an override on top. The sets decide whether a
// registered rule ever runs, and this reads them through the chain a real project extends. It is read from
// that package's testdata rather than copied here, so the two tests that read it can't drift apart.
func projectConfigurationPath() string {
	return filepath.Join("..", "..", "settings", "testdata", "project", "Cohere.ts")
}

// A rule's fixture proves it works. The config decides whether it runs, and nothing else connects
// the two: `rule_testing` never reads `Cohere.jsonc`, so a rule can pass both directions of its own
// pair and be inert on every real file.
//
// That happened. The first `@next/next` rule registered as `next-no-assign-module-variable` while
// the config said `nextjs/no-assign-module-variable`, which resolves on a `/` boundary to
// `no-assign-module-variable`. The names did not match, the rule ran on nothing, and its tests were
// green. Only the coverage line caught it, and only because a second sentence happened to print.
//
// This is the mechanical version: every registered rule must be a name the project's chain of sets can
// resolve, or be listed below as deliberately not enabled.
func TestEveryRegisteredRuleIsReachableFromTheSets(test *testing.T) {
	test.Parallel()

	loaded, loadError := settings.Load(projectConfigurationPath())
	if loadError != nil {
		test.Fatalf("loading the project config: %v", loadError)
	}
	resolved := loaded.Resolve("app/Probe.tsx")

	// Rules cohere implements that the sets deliberately leave unconfigured. Each needs a reason,
	// because an entry here silences the guard for that rule permanently, and the reverse check below
	// fails an entry the config has since configured or that names no rule.
	//
	// It held 70 more until #sycrdr6 found every one of them configured or naming nothing, so silencing
	// nothing while reading as if it did. Their enabling-cost counts and porting notes are archived
	// verbatim on #e4cn6wq (deliberately-not-enabled-archive.md); the decisions themselves live in the
	// sets' reasons and departures.
	//
	// The last one, @typescript-eslint/no-deprecated, left when its fix waves took every consumer to 0
	// and cohere:typescript turned it on (#hc1qnze).
	deliberatelyNotEnabled := map[string]string{
		"nexus/correctness-no-load-time-work": "On at error only in the sets that judge Nexus, Phi's nexus-project " +
			"and Structure from their own roots (library_sets.Ons), and named in no consumer set: Kirk asked it of " +
			"the libraries' own code, and no consuming project yet (#kxbck69).",
		"nexus/boundary-no-product-name": "Named only in the sets that judge Nexus, Base and Structure from " +
			"their own roots (library_sets.Ons and Offs), and in no consumer set: a shared library names no product, " +
			"and a product's own project names it freely (#4de1x11, Kirk on #1ddjmw7).",
		"react-hooks/config": "Judges the React Compiler's module type table, which a build hands the compiler as a " +
			"function and cohere has no way to read, and the compiler's own default table holds no mistake, so " +
			"nothing a project writes makes it report (#bkq2skx).",
		"react/forbid-dom-props": "Reports only the props a project's own list names, and no set gives a list, so a " +
			"project turns it on beside its list (#bkq2skx).",
		"react/forbid-elements": "Reports only the elements a project's own list names, and no set gives a list, so " +
			"a project turns it on beside its list (#bkq2skx).",
	}

	rules := All()
	if len(rules) == 0 {
		test.Fatal("the registry is empty, so this test proves nothing")
	}

	var unreachable []string
	for _, subject := range rules {
		if _, excused := deliberatelyNotEnabled[subject.Name]; excused {
			continue
		}
		// `StatusOf` rather than `Enabled`, because Enabled collapses two different worlds into
		// one false. A rule the config turns off is a decision somebody made and recorded; a rule
		// the config never mentions is a wiring gap. Twelve rules landed deliberately unenabled
		// tonight, each honouring a standing `off`, and this guard was reporting three of them as
		// running on nothing alongside genuine gaps. That is a false positive on correct work, and
		// a guard that cries wolf on the right answer gets ignored on the wrong one.
		status, _ := resolved.StatusOf(subject.Name)
		if status == settings.StatusUnconfigured {
			unreachable = append(unreachable, subject.Name)
		}
	}

	// An exemption is a claim about the world, and the world moves, so each is checked rather than trusted.
	// One that names no registered rule matches nothing and silences nothing it says it does; one the sets
	// now configure is a decision the sets have already made. Either way the entry outlived its
	// premise. The last one found was import-require-path-alias: keyed by a name no rule has had since the
	// naming scheme, its reason checked against an oxlint plugin that left with the gate, and the check
	// skipped silently once the plugin was gone (#sycrdr6).
	registered := map[string]bool{}
	for _, subject := range rules {
		registered[subject.Name] = true
	}
	var staleExemptions []string
	for name := range deliberatelyNotEnabled {
		if !registered[name] {
			staleExemptions = append(staleExemptions, name+": no registered rule has this name")
			continue
		}
		if status, _ := resolved.StatusOf(name); status != settings.StatusUnconfigured {
			staleExemptions = append(staleExemptions, name+": the sets configure it")
		}
	}
	sort.Strings(staleExemptions)
	if len(staleExemptions) > 0 {
		test.Errorf("%d entries in deliberatelyNotEnabled no longer hold, so remove each one:\n  %s",
			len(staleExemptions), strings.Join(staleExemptions, "\n  "))
	}

	if len(unreachable) > 0 {
		test.Errorf(
			"%d registered rules are not mentioned by the project config or any set it extends, so they run on "+
				"nothing and nobody has said whether they should: %v\n"+
				"a rule whose name the config cannot resolve passes its own fixtures and lints no "+
				"files. A rule the config explicitly turns off is not this: that is a decision, and "+
				"it is reported separately by the run itself as scoped off",
			len(unreachable), unreachable,
		)
	}
}
