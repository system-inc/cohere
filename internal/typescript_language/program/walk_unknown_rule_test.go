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
