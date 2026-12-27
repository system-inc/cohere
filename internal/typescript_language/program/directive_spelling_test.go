package program_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A directive names a rule by its registered name, an alias the rule declares, or a key the configuration
// resolves onto it, and by no other plugin prefix (#gkw218q, G11 on #nr5nnna). Before, any `<prefix>/x` silenced
// core `x`, so `structure/require-await`, which no plugin has, silenced core require-await and nothing said so.
//
// Each shape walks one directive above a line the rule reports, through a real config, and says whether the
// finding is withheld, and how the directive's name reads: unknown and reported, a rule cohere doesn't run, or
// known. Each quiet shape follows a reported one, so a pair says what the spelling turns on.
func TestADirectiveNamesARuleOnlyByASpellingTheRuleOrConfigurationGives(test *testing.T) {
	test.Parallel()
	// Stands in for core require-await, with Nexus's twin declared, and reports every variable statement.
	requireAwait := rule.Rule[rule.NoOptions]{
		Name:    "require-await",
		Aliases: []string{"nexus/require-await"},
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableStatement: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "missingAwait", Description: "no await"})
			}}
		},
	}
	rules := rule_testing.EntriesOf(test, requireAwait)

	for _, shape := range []struct {
		name, directive, configuration string
		withheld                       bool
		unknown                        string
		unrun                          bool
	}{
		{
			name:          "a prefix of ours no rule declares, the reproduction",
			directive:     "structure/require-await",
			configuration: `{"rules": {"require-await": "error"}}`,
			unknown: "Definition for rule 'structure/require-await' was not found. A suppression naming it " +
				"silences nothing, so whatever it was written to allow is reported anyway or was never " +
				"reported at all. cohere registers this rule as 'require-await'. Correct the name, or take it " +
				"out, and the whole comment with it if it names nothing else.",
		},
		{
			name:          "the twin the rule declares",
			directive:     "nexus/require-await",
			configuration: `{"rules": {"require-await": "error"}}`,
			withheld:      true,
		},
		{
			name:          "a foreign prefix no rule declares and the config does not key",
			directive:     "@typescript-eslint/require-await",
			configuration: `{"rules": {"require-await": "error"}}`,
			unrun:         true,
		},
		{
			name:          "the rule's own name",
			directive:     "require-await",
			configuration: `{"rules": {"require-await": "error"}}`,
			withheld:      true,
		},
		{
			name:          "another foreign prefix, beside a config keying the first",
			directive:     "plugin/require-await",
			configuration: `{"rules": {"@typescript-eslint/require-await": "error"}}`,
			unrun:         true,
		},
		{
			name:          "a foreign prefix the config keys onto the rule",
			directive:     "@typescript-eslint/require-await",
			configuration: `{"rules": {"@typescript-eslint/require-await": "error"}}`,
			withheld:      true,
		},
	} {
		test.Run(shape.name, func(test *testing.T) {
			test.Parallel()
			source := "// eslint-disable-next-line " + shape.directive + " -- why\nconst a = 1;\n"
			directory := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"Cohere.ts":     settings_fixture.CohereTypeScript(shape.configuration),
				"main.ts":       source,
			})
			graph, buildError := program.Build(
				program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
			)
			if buildError != nil {
				test.Fatalf("building: %v", buildError)
			}
			var loadError error
			graph.LintConfiguration, loadError = settings.Load(filepath.Join(directory, "Cohere.ts"))
			if loadError != nil {
				test.Fatalf("loading the config: %v", loadError)
			}
			// As the driver sets them from the registry.
			graph.RegisteredRuleNames = []string{"require-await"}
			graph.RuleAliases = map[string]string{"nexus/require-await": "require-await"}
			result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
			if walkError != nil {
				test.Fatalf("walking: %v", walkError)
			}

			reported, unknown := 0, []string{}
			for _, diagnostic := range result.Diagnostics {
				switch {
				case diagnostic.RuleName == "require-await":
					reported++
				case diagnostic.Message.Id == "ruleNotFound":
					unknown = append(unknown, diagnostic.Message.Description)
				}
			}
			if withheld := reported == 0; withheld != shape.withheld {
				test.Errorf("require-await reported %d findings, want it withheld %v", reported, shape.withheld)
			}
			if got := strings.Join(unknown, "\n"); got != shape.unknown {
				test.Errorf("unknown-rule findings\n got: %q\nwant: %q", got, shape.unknown)
			}
			if unrun := result.Coverage.UnrunRuleReferences[shape.directive] > 0; unrun != shape.unrun {
				test.Errorf("counted %s as a rule cohere doesn't run %v, want %v", shape.directive, unrun, shape.unrun)
			}
		})
	}
}
