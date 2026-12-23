package program_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/adamic"
)

// The rules that walk one type against another ask whether a generic method's bounds hold (flow.Walker, #v3jnc6w), and
// a bound may be a type the checker gives up on, which raises TS2589 in whatever checker was asked. That error is the
// question's and never the project's: a run with types on reports what a check with no rules reports.
//
// Each project is clean by itself. Where a row says the question raises an error, it is read back from the checker
// after the walk, so the row proves the verdict was kept from something.
func TestAGenericMethodsBoundNeverReachesTheTypeVerdict(test *testing.T) {
	test.Parallel()
	configuration := strings.Replace(minimalConfiguration, `"noEmit": true`, `"noEmit": true, "skipLibCheck": true`, 1)
	const deep = "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
		"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n"
	const nest = "interface Nest<X> { readonly held: X; readonly next: Nest<Nest<X>> }\n"
	for name, row := range map[string]struct {
		method string
		from   string
		to     string
		raises bool
	}{
		"a bound too deep to work out on the source": {
			deep + "interface Held<X extends number> { fill<T extends Deep<X>>(box: { value: T }): string }",
			"5000", "3", true,
		},
		"a bound too deep to work out on the target alone": {
			deep + "interface Held<X extends number> { fill<T extends Deep<X>>(): string }", "3", "5000", true,
		},
		"a bound that grows as it is read": {
			nest + "interface Held<X> { fill<T extends Nest<X>>(box: { value: T }): Held<Nest<X>> }",
			"1", "number", false,
		},
		"a bound that names itself": {
			nest + "interface Held<X> { fill<T extends { readonly next: T; readonly held: Nest<X> }>(box: T): string }",
			"1", "number", false,
		},
		"a bound that names this": {
			"interface Held<X> { readonly kept: X; pipe<T extends Held<this['kept']>>(next: T): Held<T['kept']> }",
			"1", "number", false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			backgroundContext := context.Background()
			exported := strings.NewReplacer("interface ", "export interface ", "type Deep", "export type Deep")
			root := writeProject(test, map[string]string{
				"tsconfig.json": configuration,
				"held.d.ts": exported.Replace(row.method) + "\nexport declare const from: Held<" + row.from + ">;\n" +
					"export declare let to: Held<" + row.to + ">;\n",
				"main.ts": "import * as held from './held';\n" +
					"export const seen: typeof held.to = held.from as never as typeof held.from;\n",
			})
			build := func() *program.Graph {
				test.Helper()
				graph, buildError := program.Build(
					program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: 1},
				)
				if buildError != nil {
					test.Fatalf("building: %v", buildError)
				}
				return graph
			}
			noRules := build().AllDiagnosticParts(backgroundContext)
			if len(noRules.All()) != 0 {
				test.Fatalf("the project is not clean by itself: %v", renderedFully(noRules.All()))
			}
			rules := slices.Concat(
				rule_testing.EntriesOf(test, adamic.InvariantMutable),
				rule_testing.EntriesOf(test, adamic.NoIndexedAccessWrite),
			)
			graph := build()
			graph.FusedCheck = program.NewFusedCheck()
			if _, walkError := graph.Walk(backgroundContext, graph.ProjectFiles(), rules); walkError != nil {
				test.Fatalf("walk: %v", walkError)
			}
			raised := containsCode(graph.Program.GetGlobalDiagnostics(backgroundContext), 2589)
			if raised != row.raises {
				test.Errorf("control: the question raised TS2589 in the checker: %t, want %t", raised, row.raises)
			}
			if parts := graph.FusedCheck.DiagnosticParts(backgroundContext, graph); len(parts.All()) != 0 {
				test.Errorf("the type verdict holds the rule's question: %v", renderedFully(parts.All()))
			}
		})
	}
}
