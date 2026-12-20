package nexus

import (
	"strings"
	"testing"
)

// Each contract tag is refused wherever a doc comment carries it, reason and all, and exempts nothing, so the write
// it once excused reports beside it: `@processState` on a hub's interface, `@mutates` on a method and on a function,
// and `@installsAccessor` on a decorator. A `@processState` on a module `let`, a const and a type alias, which the rule
// never read, is reported too. The markers alone stay quiet, and a backticked mention in prose and a string holding
// the tag's spelling are no tag (#6bjfem3).
func TestCorrectnessNoCallerDataMutationRefusesEachContractTag(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"`@processState` on a hub's interface", []string{
			"/** @processState every helper updates its counters */",
			"interface ObserverInterface { count: number }",
			"export function observe(observer: ObserverInterface) { observer.count += 1; }",
		}, []string{"@processState", "observer.count"}},
		{"`@processState` on a module let, a const and a type alias", []string{
			"/** @processState the one cache every request reads */",
			"let cache = new Map<string, number>();",
			"/** @processState the one table every feed writes */",
			"export const table = new Map<string, number>();",
			"/** @processState shared by every report */",
			"type ReportHubType = { count: number };",
			"export function read(hub: ReportHubType): number { return hub.count + (cache.get('a') ?? 0); }",
		}, []string{"@processState", "@processState", "@processState"}},
		{"`@mutates` on a method", []string{
			"export class Totals {",
			"    /** @mutates into the caller hands its running total to be added to */",
			"    add(into: CirculationInterface, from: CirculationInterface): void { into.checkouts += from.checkouts; }",
			"}",
		}, []string{"@mutates", "into.checkouts"}},
		{"`@mutates` on a function", []string{
			"/** @mutates into the caller reuses the buffer */",
			"export function fill(into: number[]): void { into[0] = 1; }",
		}, []string{"@mutates", "into[0]"}},
		{"`@installsAccessor` on a decorator", []string{
			"/** @installsAccessor every column gets a setter that records it as changed */",
			"export function Column(kind: string): PropertyDecorator { return () => kind; }",
		}, []string{"@installsAccessor"}},
		{"the markers alone", []string{
			"// The live observer, one per process, which every helper updates.",
			"type ObserverHubType = ProcessStateType<{ count: number }>;",
			"export function observe(observer: ObserverHubType) { observer.count += 1; }",
			"// The caller reuses the buffer.",
			"export function fill(into: MutatedType<number[]>): void { into[0] = 1; }",
			"// Every column gets a setter that records it as changed.",
			"export function Column(kind: string): InstallsAccessorType<PropertyDecorator> { return () => kind; }",
		}, nil},
		{"a backticked mention and a string", []string{
			"/** Says what the `@processState` tag said, and `@mutates into` before it. */",
			"export const spelling = '@installsAccessor';",
		}, nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			source := correctnessNoCallerDataMutationSource(testCase.lines...)
			correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRunMarked(test, source),
				testCase.want...)
		})
	}
}

// A refused tag's message names the tag and the marker that replaced it, and says where the reason goes.
func TestCorrectnessNoCallerDataMutationContractTagNamesItsMarker(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationSource(
		"/** @processState shared */ interface SharedHubInterface { count: number }",
		"/** @mutates into reused */ export function fill(into: number[]): void { use(into); }",
		"/** @installsAccessor a setter */ export function Column(): PropertyDecorator { return () => undefined; }",
	))
	want := []string{
		"`@processState` tag is no longer read, so it changes nothing. Its contract is written in the type now, as " +
			"`ProcessStateType<Value>` on the parameter's annotation, directly or through one non-generic alias,",
		"`@mutates` tag is no longer read, so it changes nothing. Its contract is written in the type now, as " +
			"`MutatedType<Value>` on the parameter's annotation,",
		"`@installsAccessor` tag is no longer read, so it changes nothing. Its contract is written in the type now, " +
			"as `InstallsAccessorType<Value>` on the decorator's return type,",
	}
	if len(result.Diagnostics) != len(want) {
		test.Fatalf("want %d findings, got %d", len(want), len(result.Diagnostics))
	}
	for index, diagnostic := range result.Diagnostics {
		description := diagnostic.Message.Description
		if !strings.Contains(description, want[index]) ||
			!strings.Contains(description, "keep the tag's reason as an ordinary comment beside the declaration") {
			test.Errorf("finding %d reads %q, want it to hold %q and where the reason goes", index, description,
				want[index])
		}
	}
}
