package program_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A rule whose trust a guard withdraws says where the guard is off (#pcdwwnr): the first linted file in path order,
// and the override that turns it off there. The program lists late.ts first, since tsconfig's `files` names it before
// `include` finds the rest, so the order is the paths' and not the program's.

// rulePlaceProject is a project whose program lists late/late.ts before early/early.ts.
func rulePlaceProject(test *testing.T) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",` +
			`"strict":true,"noEmit":true},"files":["late/late.ts"],"include":["**/*.ts"]}`,
		"late/late.ts":   "export const late = 1;\n",
		"early/early.ts": "export const early = 1;\n",
		"open.ts":        "export const open = 1;\n",
	})
}

// ruleTrusting reports at the top of each file where the guard is off, as its message, and declares the guard.
var ruleTrusting = rule.Rule[rule.NoOptions]{
	Name:       "test-trusts-the-guard",
	NoListener: rule.NoListenerAnswersInRun,
	Guards:     []string{settingsGuardName},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		where := "on everywhere"
		if off, isOff := ruleContext.RuleOffSomewhere(settingsGuardName); isOff {
			where = off.Where()
		}
		ruleContext.ReportRange(core.NewTextRange(0, 0), rule.Message{Id: "Where", Description: where})
		return nil
	},
}

// rulePlaceGraph builds the project under a configuration with the guard and the trusting rule on, and the guard
// off by an override for each of offIn, in that order.
func rulePlaceGraph(test *testing.T, root string, offIn ...string) *program.Graph {
	test.Helper()
	on := settings.RuleSetting{Severity: settings.SeverityError}
	configuration := &settings.Configuration{
		Root:  root,
		Rules: map[string]settings.RuleSetting{settingsGuardName: on, ruleTrusting.Name: on},
	}
	for _, pattern := range offIn {
		configuration.Overrides = append(configuration.Overrides, settings.Override{
			Files: []string{pattern},
			Rules: map[string]settings.RuleSetting{settingsGuardName: {Severity: settings.SeverityOff}},
			File:  filepath.Join(root, "Cohere.ts"),
		})
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.LintConfiguration = configuration
	graph.RegisteredRuleNames = []string{settingsGuardName, ruleTrusting.Name}
	return graph
}

// TestRuleOffSomewhereNamesTheFirstFileInPathOrder: the guard off in two files names early/early.ts, the first by
// path though the program lists late.ts first, with the override that turns it off there. Every file the rule runs
// on is told the same place, and WithdrawnTrusts, what `--verbose` lists, names it once for the trusting rule.
func TestRuleOffSomewhereNamesTheFirstFileInPathOrder(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	graph := rulePlaceGraph(test, root, "late/**", "early/**")
	if first := filepath.ToSlash(graph.ProjectFiles()[0].FileName().AsString()); filepath.Base(first) != "late.ts" {
		test.Fatalf("the program lists %s first, not late.ts, so path order and program order agree and this "+
			"proves nothing", first)
	}
	entries := rule_testing.EntriesOf(test, ruleTrusting)
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), entries)
	if walkError != nil {
		test.Fatal(walkError)
	}
	want := "`early/early.ts` by the override for `early/**` in `Cohere.ts`"
	if len(result.Diagnostics) != 3 {
		test.Fatalf("the rule reported %d times, want once on each of the 3 files", len(result.Diagnostics))
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Message.Description != want {
			test.Errorf("%s was told the guard is off for %s, want %s",
				filepath.Base(diagnostic.SourceFile.FileName().AsString()), diagnostic.Message.Description, want)
		}
	}
	wantWithdrawn := []program.WithdrawnTrust{{
		Rule:  ruleTrusting.Name,
		Guard: settingsGuardName,
		Off:   rule.RuleOff{File: "early/early.ts", OverrideFiles: []string{"early/**"}, OverrideIn: "Cohere.ts"},
	}}
	if withdrawn := graph.WithdrawnTrusts(entries); !reflect.DeepEqual(withdrawn, wantWithdrawn) {
		test.Errorf("WithdrawnTrusts is %+v, want %+v", withdrawn, wantWithdrawn)
	}
}

// TestRuleOffSomewhereNamesTheTopLevelSettings: a guard off at the top level and on again for some files has no
// override to name for the first file it is off for, so the top-level settings are named. With the guard on
// everywhere nothing is withdrawn.
func TestRuleOffSomewhereNamesTheTopLevelSettings(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	entries := rule_testing.EntriesOf(test, ruleTrusting)

	topOff := rulePlaceGraph(test, root)
	topOff.LintConfiguration.Rules[settingsGuardName] = settings.RuleSetting{Severity: settings.SeverityOff}
	topOff.LintConfiguration.Overrides = []settings.Override{{
		Files: []string{"early/**"},
		Rules: map[string]settings.RuleSetting{settingsGuardName: {Severity: settings.SeverityError}},
		File:  filepath.Join(root, "Cohere.ts"),
	}}
	withdrawn := topOff.WithdrawnTrusts(entries)
	if len(withdrawn) != 1 || withdrawn[0].Off.Where() != "`late/late.ts` by the top-level settings" {
		test.Errorf("with the guard off at the top level WithdrawnTrusts is %+v, want late/late.ts by the top-level "+
			"settings", withdrawn)
	}

	if withdrawn := rulePlaceGraph(test, root).WithdrawnTrusts(entries); len(withdrawn) != 0 {
		test.Errorf("with the guard on everywhere WithdrawnTrusts is %+v, want none", withdrawn)
	}
}
