package program_test

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// One worker keeps each rule's slot, the merged listener table and the file's state across every file it
// walks (#9jpmqm9), so nothing one file left there may reach the next. One worker walks all three files
// here, in order, so each rule meets a file after the one that changed its state:
//
//   - a rule that crashed on a.ts, in Run or in a listener, is heard again on b.ts and c.ts;
//   - a kind only a.ts listened for is not called on b.ts, which has that kind and listens for nothing;
//   - a.ts's suppression does not silence the finding at the same place in b.ts;
//   - each file's notes are its own, not a running total.
func TestOneWorkerHandsEveryFileItsOwnRuleState(test *testing.T) {
	test.Parallel()
	// The same layout in each file, so a finding in b.ts or c.ts sits where a.ts's directive covers.
	declarations := "export const first = 1;\nexport function second(): void {}\n"
	directory := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"test-run-crashes-on-a": "error", "test-listener-crashes-on-a": "error", ` +
				`"test-functions-only-in-a": "error", "test-notes": "error"}}`,
		),
		"a.ts": "// cohere-disable-next-line test-run-crashes-on-a -- covers a.ts alone\n" +
			declarations,
		"b.ts": "// a plain comment, the length of a.ts's directive, nothing else at all\n" +
			declarations,
		"c.ts": "// a plain comment, the length of a.ts's directive, nothing else at all\n" +
			declarations,
	})
	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory, SingleThreaded: true},
	)
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	if graph.Workers() != 1 {
		test.Fatalf("the walk has %d workers, so files need not meet each other's leftovers", graph.Workers())
	}
	var loadError error
	graph.LintConfiguration, loadError = settings.Load(filepath.Join(directory, "Cohere.ts"))
	if loadError != nil {
		test.Fatalf("loading the config: %v", loadError)
	}

	isA := func(ruleContext rule.Context) bool {
		return filepath.Base(ruleContext.SourceFile.FileName().AsString()) == "a.ts"
	}
	reportsEachConstant := func(ruleContext rule.Context) rule.Listeners {
		return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
			ruleContext.ReportNode(node, rule.Message{Id: "sawConstant", Description: "saw a constant"})
		}}
	}
	runCrashes := rule.Rule[rule.NoOptions]{
		Name: "test-run-crashes-on-a",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			if isA(ruleContext) {
				panic("planted in Run")
			}
			return reportsEachConstant(ruleContext)
		},
	}
	listenerCrashes := rule.Rule[rule.NoOptions]{
		Name: "test-listener-crashes-on-a",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				if isA(ruleContext) {
					panic("planted in a listener")
				}
				ruleContext.ReportNode(node, rule.Message{Id: "sawConstant", Description: "saw a constant"})
			}}
		},
	}
	functionsOnlyInA := rule.Rule[rule.NoOptions]{
		Name: "test-functions-only-in-a",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			if !isA(ruleContext) {
				return nil
			}
			return rule.Listeners{ast.KindFunctionDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{
					Id:          "sawFunction",
					Description: "saw a function in " + filepath.Base(ruleContext.SourceFile.FileName().AsString()),
				})
			}}
		},
	}
	notes := rule.Rule[rule.NoOptions]{
		Name: "test-notes",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) { ruleContext.Note("constant") }}
		},
	}

	result, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		rule_testing.EntriesOf(test, runCrashes, listenerCrashes, functionsOnlyInA, notes),
	)
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}

	reported := map[string][]string{}
	for _, diagnostic := range result.Diagnostics {
		file := filepath.Base(diagnostic.SourceFile.FileName().AsString())
		reported[file] = append(reported[file], diagnostic.RuleName+": "+diagnostic.Message.Description)
	}
	want := map[string][]string{
		"a.ts": {"test-functions-only-in-a: saw a function in a.ts"},
		"b.ts": {"test-listener-crashes-on-a: saw a constant", "test-run-crashes-on-a: saw a constant"},
		"c.ts": {"test-listener-crashes-on-a: saw a constant", "test-run-crashes-on-a: saw a constant"},
	}
	if !reflect.DeepEqual(reported, want) {
		test.Errorf("the findings by file are %v, want %v", reported, want)
	}

	crashed := []string{}
	for _, crash := range result.Coverage.RulesCrashed {
		crashed = append(crashed, crash.RuleName+" on "+filepath.Base(crash.FileName))
	}
	if want := []string{
		"test-run-crashes-on-a on a.ts",
		"test-listener-crashes-on-a on a.ts",
	}; !sameMembers(crashed, want) {
		test.Errorf("the crashes are %v, want %v", crashed, want)
	}

	wantNotes := map[string]program.RuleNotes{}
	for _, file := range []string{"a.ts", "b.ts", "c.ts"} {
		wantNotes[filepath.Join(directory, file)] = program.RuleNotes{"test-notes": {"constant": 1}}
	}
	if !reflect.DeepEqual(result.Notes, wantNotes) {
		test.Errorf("the notes are %v, want %v", result.Notes, wantNotes)
	}
}

// A Context is good only while its file is dispatched. A rule that kept its Report and called it after the
// walk would file a finding against whatever file the worker held, so the call panics, naming the rule,
// instead of filing one anywhere.
func TestAReportKeptPastItsFilePanicsNamingTheRule(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"main.ts":       "export const kept = 1;\n",
	})
	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
	)
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}

	var kept func(rule.Diagnostic)
	keeper := rule.Rule[rule.NoOptions]{
		Name: "test-keeps-its-report",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			kept = ruleContext.Report
			return nil
		},
	}
	if _, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		rule_testing.EntriesOf(test, keeper),
	); walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
	if kept == nil {
		test.Fatal("the rule never ran, so there is no Report to call late")
	}

	defer func() {
		recovered := recover()
		if recovered == nil {
			test.Fatal("a Report called after its file's dispatch filed a finding instead of panicking")
		}
		if message, _ := recovered.(string); !strings.Contains(message, "test-keeps-its-report") {
			test.Errorf("the panic does not name the rule: %v", recovered)
		}
	}()
	kept(rule.Diagnostic{Message: rule.Message{Id: "late", Description: "too late"}})
}

func sameMembers(got []string, want []string) bool {
	counts := map[string]int{}
	for _, value := range got {
		counts[value]++
	}
	for _, value := range want {
		counts[value]--
	}
	for _, count := range counts {
		if count != 0 {
			return false
		}
	}
	return true
}
