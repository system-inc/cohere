//go:build cohere_rules

package driver

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
)

// Exercise the relint path used after fixes and by stdin. The same directive is dead with its
// rule selected, untouched without that rule, and live when a debugger is planted under it.
func TestFixRelintRemovesOnlyDeadDisableNames(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct {
		name, source, fixed string
		rules               []rule.Entry
	}{
		{
			"dead",
			"// cohere-disable-next-line no-debugger\nconst a = 1;\n",
			"const a = 1;\n",
			[]rule.Entry{rule_testing.EntryOf(test, core.NoDebugger)},
		},
		{
			"unselected",
			"// cohere-disable-next-line no-debugger\nconst a = 1;\n",
			"// cohere-disable-next-line no-debugger\nconst a = 1;\n",
			[]rule.Entry{rule_testing.EntryOf(test, core.NoSelfCompare)},
		},
		{
			"live",
			"// cohere-disable-next-line no-debugger\ndebugger;\n",
			"// cohere-disable-next-line no-debugger\ndebugger;\n",
			[]rule.Entry{rule_testing.EntryOf(test, core.NoDebugger)},
		},
		{
			"live over several lines",
			"/* cohere-disable-next-line no-debugger --\n * the stop is wanted here */\ndebugger;\n",
			"/* cohere-disable-next-line no-debugger --\n * the stop is wanted here */\ndebugger;\n",
			[]rule.Entry{rule_testing.EntryOf(test, core.NoDebugger)},
		},
		{
			"blanket with skipped type-aware rule",
			"/* cohere-disable */\nconst a = 1;\n",
			"/* cohere-disable */\nconst a = 1;\n",
			[]rule.Entry{
				rule_testing.EntryOf(test, core.NoDebugger),
				rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{Name: "test-type-aware", NeedsTypeChecker: true}),
			},
		},
		{
			"mixed",
			"// cohere-disable-next-line no-self-compare, no-debugger -- needed\ndebugger;\n",
			"// cohere-disable-next-line no-debugger -- needed\ndebugger;\n",
			[]rule.Entry{rule_testing.EntryOf(test, core.NoDebugger), rule_testing.EntryOf(test, core.NoSelfCompare)},
		},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			proposals, proposalsError := newRelinter(&program.Graph{}, fixture.rules, noCrash(test)).proposals(
				"/Probe.ts",
				fixture.source,
			)
			if proposalsError != nil {
				test.Fatal(proposalsError)
			}
			wantProposals := 0
			if fixture.source != fixture.fixed {
				wantProposals = 1
			}
			if len(proposals) != wantProposals {
				test.Fatalf("got %d initial proposals, want %d", len(proposals), wantProposals)
			}
			fixed, fixTextError := edit.FixText(
				"/Probe.ts",
				fixture.source,
				func(fileName, text string) ([]edit.Proposal, error) {
					return newRelinter(&program.Graph{}, fixture.rules, noCrash(test)).proposals(fileName, text)
				},
				2,
			)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			if fixed.Text != fixture.fixed {
				test.Fatalf("fixed %q, want %q", fixed.Text, fixture.fixed)
			}
		})
	}
}

// The relint path reports a directive naming a rule the config turns off for its file, as the walk does
// (#4a6bg51), so the two agree on every pass. Each quiet shape follows a removed one: a rule the config
// never mentions, and a twin spelling keyed off while the rule it names applies to the file and is skipped
// here because it reads types, so the directive may be live for it.
func TestFixRelintRemovesADirectiveNamingAnOffRule(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {
		"no-debugger": "off",
		"no-restricted-properties": "off",
		"test-type-aware": "error",
		"plugin/test-type-aware": "off"
	}}`)})
	configuration, loadError := settings.Load(filepath.Join(root, "Cohere.ts"))
	if loadError != nil {
		test.Fatal(loadError)
	}
	// The type-aware rule's twin spelling, declared, as the driver sets it from the registry.
	graph := &program.Graph{
		LintConfiguration: configuration,
		RuleAliases:       map[string]string{"plugin/test-type-aware": "test-type-aware"},
	}
	rules := []rule.Entry{
		rule_testing.EntryOf(test, core.NoDebugger),
		rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{Name: "test-type-aware", NeedsTypeChecker: true}),
	}
	fileName := filepath.Join(root, "Probe.ts")
	for _, fixture := range []struct {
		name, source, fixed string
	}{
		{
			"a registered rule turned off",
			"// cohere-disable-next-line no-debugger\ndebugger;\n",
			"debugger;\n",
		},
		{
			"a rule the config never mentions",
			"// cohere-disable-next-line plugin/never-mentioned\nconst a = 1;\n",
			"// cohere-disable-next-line plugin/never-mentioned\nconst a = 1;\n",
		},
		{
			"a rule cohere does not register, turned off",
			"// eslint-disable-next-line no-restricted-properties -- stale\nconst a = 1;\n",
			"const a = 1;\n",
		},
		{
			"a twin spelling keyed off, naming a type-aware rule this pass skips",
			"// cohere-disable-next-line plugin/test-type-aware\nconst a = 1;\n",
			"// cohere-disable-next-line plugin/test-type-aware\nconst a = 1;\n",
		},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			fixed, fixTextError := edit.FixText(
				fileName,
				fixture.source,
				func(fileName, text string) ([]edit.Proposal, error) {
					return newRelinter(graph, rules, noCrash(test)).proposals(fileName, text)
				},
				2,
			)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			if fixed.Text != fixture.fixed {
				test.Fatalf("fixed %q, want %q", fixed.Text, fixture.fixed)
			}
		})
	}
}
