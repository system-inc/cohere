package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// correctnessNoCallerDataMutationTree is the tree each recursion walks, and the join a query builder nests.
var correctnessNoCallerDataMutationTree = strings.Join([]string{
	"interface TreeNodeInterface { name: string; children: TreeNodeInterface[] }",
	"interface JoinInterface { table: string; nested: JoinInterface[] }",
	"interface CounterInterface { value: number }",
	"",
}, "\n")

func correctnessNoCallerDataMutationTreeSource(lines ...string) string {
	return correctnessNoCallerDataMutationSource(correctnessNoCallerDataMutationTree + strings.Join(lines, "\n"))
}

// The positive baseline: a write into a set a function is handed, with no recursion to own it, reports.
func TestCorrectnessNoCallerDataMutationReportsAnAccumulatorNoRecursionOwns(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"export function mark(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void {",
		"    seen.add(node);",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result, "seen.add")
}

// An accumulator a recursion owns is declined in each shape the house writes one: a function that calls itself
// with a fresh default, exported; one inside an arrow handed to `map`; a function no one outside the file can
// call, entered with a `new` expression and from a loop with a `const` the caller made; and private methods
// that call each other, entered with a counter the public method made. Each write is counted under a note.
func TestCorrectnessNoCallerDataMutationDeclinesAnAccumulatorARecursionOwns(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"export function walk(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void {",
		"    if(seen.has(node)) return;",
		"    seen.add(node);",
		"    for(const child of node.children) walk(child, seen);",
		"}",
		"export function names(node: TreeNodeInterface, seen = new WeakSet<TreeNodeInterface>()): string[] {",
		"    seen.add(node);",
		"    return [node.name, ...node.children.flatMap((child) => names(child, seen))];",
		"}",
		"function check(node: TreeNodeInterface, visited: Map<string, TreeNodeInterface>): number {",
		"    visited.set(node.name, node);",
		"    return node.children.reduce((total, child) => total + check(child, visited), 1);",
		"}",
		"export function checkOne(root: TreeNodeInterface): number {",
		"    return check(root, new Map());",
		"}",
		"export function checkAll(roots: TreeNodeInterface[]): number {",
		"    const visited = new Map<string, TreeNodeInterface>();",
		"    let total = 0;",
		"    for(const root of roots) total += check(root, visited);",
		"    return total;",
		"}",
		"export class QueryBuilder {",
		"    build(joins: JoinInterface[]): string[] {",
		"        const aliases = { value: 0 };",
		"        return joins.map((join) => this.subquery(join, aliases));",
		"    }",
		"    private subquery(join: JoinInterface, counter: CounterInterface): string {",
		"        const alias = `j${counter.value++}`;",
		"        return alias + this.row(join, counter);",
		"    }",
		"    private row(join: JoinInterface, counter: CounterInterface): string {",
		"        counter.value += 0;",
		"        return join.nested.map((nested) => this.subquery(nested, counter)).join();",
		"    }",
		"}",
	))
	rule_testing.ExpectClean(test, result)
	declined := 0
	for note, count := range result.Notes {
		if strings.HasPrefix(note, "accumulator ") {
			declined += count
		}
	}
	if declined != 5 {
		test.Errorf("want the 5 writes counted as accumulators, got notes %v", result.Notes)
	}
}

// Each near miss keeps its write reported: a partner on the cycle that reassigns the value it passes back, a
// call on the cycle that passes a copy, a caller outside the cycle that passes a set the module keeps, one that
// passes its own parameter, a recursion through a callback the checker can't tie to a declaration, an exported
// function with no fresh default, whose callers can't all be seen, and a public method with none.
func TestCorrectnessNoCallerDataMutationReportsAnAccumulatorsNearMisses(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"function first(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void {",
		"    seen.add(node);",
		"    for(const child of node.children) second(child, seen);",
		"}",
		"function second(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
		"    seen = new Set(seen);",
		"    for(const child of node.children) first(child, seen);",
		"}",
		"export function copied(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void {",
		"    seen.add(node);",
		"    for(const child of node.children) copied(child, new Set(seen));",
		"}",
		"const shared = new Set<TreeNodeInterface>();",
		"function kept(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
		"    seen.add(node);",
		"    for(const child of node.children) kept(child, seen);",
		"}",
		"export function keepShared(root: TreeNodeInterface): void { kept(root, shared); }",
		"function handed(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
		"    seen.add(node);",
		"    for(const child of node.children) handed(child, seen);",
		"}",
		"export function handOn(root: TreeNodeInterface, seen: Set<TreeNodeInterface>): void { handed(root, seen); }",
		"export function through(",
		"    node: TreeNodeInterface,",
		"    seen: Set<TreeNodeInterface>,",
		"    visit: (child: TreeNodeInterface, seen: Set<TreeNodeInterface>) => void,",
		"): void {",
		"    seen.add(node);",
		"    for(const child of node.children) visit(child, seen);",
		"}",
		"export function exported(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
		"    seen.add(node);",
		"    for(const child of node.children) exported(child, seen);",
		"}",
		"export class Walker {",
		"    walk(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
		"        seen.add(node);",
		"        for(const child of node.children) this.walk(child, seen);",
		"    }",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result,
		"seen.add", "seen.add", "seen.add", "seen.add", "seen.add", "seen.add", "seen.add")
}
