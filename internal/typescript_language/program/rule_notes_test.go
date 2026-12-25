package program_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// A rule's notes are counted per file, per rule and per key, never summed across any of them, because
// the findings cache stores a file's notes beside its findings and a refresh re-walks only some of a
// file's rules. Two rules noting the same key in the same file stay apart, and a file nothing noted in
// does not appear.
func TestNotesAreCountedPerFilePerRulePerKey(test *testing.T) {
	test.Parallel()
	notingEachDeclaration := func(name string, key func(declaration *ast.Node) string) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name: name,
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
					ruleContext.Note(key(node))
				}}
			},
		}
	}
	byName := notingEachDeclaration(
		"test-by-name",
		func(declaration *ast.Node) string { return declaration.Name().Text() },
	)
	constant := notingEachDeclaration("test-constant", func(declaration *ast.Node) string { return "a" })

	directory := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"test-by-name": "error", "test-constant": "error"}}`,
		),
		"main.ts":  "export const a = 1;\nexport const b = 2;\nexport const a2 = a + b;\n",
		"other.ts": "export const a = 3;\n",
		"quiet.ts": "export function f(): void {}\n",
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
	result, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		rule_testing.EntriesOf(test, byName, constant),
	)
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}

	want := map[string]program.RuleNotes{
		filepath.Join(directory, "main.ts"): {
			"test-by-name":  {"a": 1, "b": 1, "a2": 1},
			"test-constant": {"a": 3},
		},
		filepath.Join(directory, "other.ts"): {
			"test-by-name":  {"a": 1},
			"test-constant": {"a": 1},
		},
	}
	if !reflect.DeepEqual(result.Notes, want) {
		test.Errorf("notes are %v, want %v", result.Notes, want)
	}
}

// The caller-data rule notes each write a ProcessStateType marker exempts, under the alias the hub's
// type is marked through and the file declaring it, so --coverage can say which marker silenced how
// much. Two exempt writes in one file are two notes; a write through an unmarked type is a finding and
// no note.
func TestTheCallerDataRuleNotesEachProcessStateExemption(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"nexus/correctness-no-caller-data-mutation": "error"}}`,
		),
		"markers.ts": "export type ProcessStateType<Value> = Value;\n",
		"hub.ts": "import type { ProcessStateType } from './markers';\n" +
			"export interface HubInterface { count: number; names: string[] }\n" +
			"// The one hub every helper keeps current.\n" +
			"export type HubType = ProcessStateType<HubInterface>;\n" +
			"export interface PlainInterface { count: number }\n" +
			"export function touch(hub: HubType): void { hub.count += 1; hub.names.push('x'); }\n" +
			"export function plain(state: PlainInterface): PlainInterface { state.count = 1; return state; }\n",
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
	result, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, nexus.CorrectnessNoCallerDataMutation)},
	)
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}

	hub := filepath.Join(directory, "hub.ts")
	want := map[string]program.RuleNotes{
		hub: {"nexus/correctness-no-caller-data-mutation": {"HubType in " + hub: 2}},
	}
	if !reflect.DeepEqual(result.Notes, want) {
		test.Errorf("notes are %v, want %v", result.Notes, want)
	}
	if len(result.Diagnostics) != 1 {
		test.Errorf(
			"%d findings, want the one write through the unmarked type: %v",
			len(result.Diagnostics),
			result.Diagnostics,
		)
	}
}

// The caller-data rule notes each write a MutatedType contract excuses, under the marked method and
// parameter and the file declaring them. The contract sits in another file, as Base's scheduler does
// for a project's jobs, and is reached through the override; the neighbouring parameter is a finding and no
// note (#tnn31qs).
func TestTheCallerDataRuleNotesEachOutParameterContract(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"nexus/correctness-no-caller-data-mutation": "error"}}`,
		),
		"markers.ts": "export type MutatedType<Value> = Value;\n",
		"base.ts": "import type { MutatedType } from './markers';\n" +
			"export interface RecordInterface { status: string; log: string[] }\n" +
			"export abstract class ScheduledExecutable {\n" +
			"    // The scheduler persists the record after run returns.\n" +
			"    protected abstract run(entity: MutatedType<RecordInterface>, context: RecordInterface): void;\n" +
			"}\n",
		"job.ts": "import { RecordInterface, ScheduledExecutable } from './base';\n" +
			"export class Job extends ScheduledExecutable {\n" +
			"    private ran = 0;\n" +
			"    protected run(job: RecordInterface, context: RecordInterface): void { job.status = 'done'; " +
			"job.log.push('done'); context.status = 'x'; this.ran++; }\n" +
			"}\n",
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
	result, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, nexus.CorrectnessNoCallerDataMutation)},
	)
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}

	job := filepath.Join(directory, "job.ts")
	want := map[string]program.RuleNotes{
		job: {"nexus/correctness-no-caller-data-mutation": {
			"ScheduledExecutable.run(entity) in " + filepath.Join(directory, "base.ts"): 2,
		}},
	}
	if !reflect.DeepEqual(result.Notes, want) {
		test.Errorf("notes are %v, want %v", result.Notes, want)
	}
	if len(result.Diagnostics) != 1 {
		test.Errorf(
			"%d findings, want the one write through the unmarked parameter: %v",
			len(result.Diagnostics),
			result.Diagnostics,
		)
	}
}
