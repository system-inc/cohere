package program_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestWalkReportsADirectiveNamingAnUnknownRule is the end-to-end form of ESLint's "Definition for
// rule 'x' was not found", measured on ESLint 10.8.1: rule id the unknown name, the whole comment as
// the range, enables checked too, real names and blankets silent.
//
// Two more properties are pinned because each is a way for the check to go quiet: a blanket
// file-scope disable must not silence a finding about a directive that silences nothing, and with
// no registry supplied the check is off rather than reporting every name.
func TestWalkReportsADirectiveNamingAnUnknownRule(test *testing.T) {
	test.Parallel()
	source := strings.Join([]string{
		"/* eslint-disable */",
		"// eslint-disable-next-line no-unused-var -- why",
		"export const a = 1;",
		"// eslint-disable-next-line no-console -- a real rule",
		"export const b = 1;",
		"// eslint-disable-next-line structure/consistency-no-enum -- a stale prefix",
		"export const c = 1;",
		"/* eslint-enable no-such-rule */",
		"",
	}, "\n")
	directory := writeProject(test, map[string]string{"tsconfig.json": minimalConfiguration, "main.ts": source})

	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
	)
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	listening := rule.Rule[rule.NoOptions]{
		Name: "no-console",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) {
				// Listens and reports nothing, so the rule counts as run.
			}}
		},
	}

	walk := func() []string {
		result, walkError := graph.Walk(
			context.Background(),
			graph.ProjectFiles(),
			rule_testing.EntriesOf(test, listening),
		)
		if walkError != nil {
			test.Fatalf("walking: %v", walkError)
		}
		described := []string{}
		for _, diagnostic := range result.Diagnostics {
			if diagnostic.RuleName == "unused-disable" {
				continue
			}
			described = append(described, diagnostic.RuleName+"/"+diagnostic.Message.Id+" "+
				source[diagnostic.Range.Pos():diagnostic.Range.End()])
		}
		return described
	}

	if got := walk(); len(got) != 0 {
		test.Fatalf("with no registry supplied the check must be off, got %q", got)
	}

	graph.RegisteredRuleNames = []string{"no-console", "nexus/consistency-no-enum"}
	got := walk()
	want := []string{
		"no-unused-var/ruleNotFound // eslint-disable-next-line no-unused-var -- why",
		"structure/consistency-no-enum/ruleNotFound // eslint-disable-next-line structure/consistency-no-enum -- a stale prefix",
		"no-such-rule/ruleNotFound /* eslint-enable no-such-rule */",
	}
	if !slices.Equal(got, want) {
		test.Fatalf("unknown-rule findings\n got: %q\nwant: %q", got, want)
	}

	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test, listening))
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.RuleName == "structure/consistency-no-enum" &&
			!strings.Contains(diagnostic.Message.Description, "'nexus/consistency-no-enum'") {
			test.Errorf("a stale prefix should be told the registered name, got: %s", diagnostic.Message.Description)
		}
	}
}

// An unknown name's finding says how to mend the comment. A name alone takes the whole comment with it, since a comment
// left with no name silences every rule on its line, as the bare one here does, and a name beside a live rule comes out
// alone, since the live rule still needs the comment.
func TestAnUnknownNameSaysHowToMendItsComment(test *testing.T) {
	test.Parallel()
	const said = "Definition for rule 'no-such-rule' was not found. A suppression naming it silences nothing, so " +
		"whatever it was written to allow is reported anyway or was never reported at all. Correct the name, or take " +
		"it out, and the whole comment with it if it names nothing else."
	reportsVariables := func(name string) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name: name,
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindVariableStatement: func(node *ast.Node) {
					ruleContext.ReportNode(node, rule.Message{Id: "found", Description: "found"})
				}}
			},
		}
	}
	rules := rule_testing.EntriesOf(test, reportsVariables("no-alert"), reportsVariables("no-console"))
	for _, row := range []struct {
		name, comment string
		want          []string
	}{
		{
			"the name alone", "// eslint-disable-next-line no-such-rule -- why",
			[]string{"no-such-rule " + said, "no-alert found", "no-console found"},
		},
		{
			"the name beside a live rule", "// eslint-disable-next-line no-console, no-such-rule -- why",
			[]string{"no-such-rule " + said, "no-alert found"},
		},
		{
			"the live rule once the name is out", "// eslint-disable-next-line no-console -- why",
			[]string{"no-alert found"},
		},
		{"no name left", "// eslint-disable-next-line -- why", []string{}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			directory := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"main.ts":       row.comment + "\nexport const a = 1;\n",
			})
			graph, buildError := program.Build(
				program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
			)
			if buildError != nil {
				test.Fatalf("building: %v", buildError)
			}
			graph.RegisteredRuleNames = []string{"no-alert", "no-console"}
			result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
			if walkError != nil {
				test.Fatalf("walking: %v", walkError)
			}
			got := []string{}
			for _, diagnostic := range result.Diagnostics {
				got = append(got, diagnostic.RuleName+" "+diagnostic.Message.Description)
			}
			if !slices.Equal(got, row.want) {
				test.Errorf("reported\n got: %q\nwant: %q", got, row.want)
			}
		})
	}
}
