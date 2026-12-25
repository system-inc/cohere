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

// A method whose name is a text in brackets is called as any other is, and a call of it is followed once the file
// has a function of that name. The set its walk threads through itself is the walk's own all the same.
func TestCorrectnessNoCallerDataMutationDeclinesAnAccumulatorOfAMethodNamedInBrackets(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"export function visit(): void {}",
		"export class Walker {",
		"    ['visit'](node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void {",
		"        seen.add(node);",
		"        for(const child of node.children) this.visit(child, seen);",
		"    }",
		"}",
	))
	rule_testing.ExpectClean(test, result)
	const noted = "accumulator [ 'visit' ](seen) in "
	for note, count := range result.Notes {
		if strings.HasPrefix(note, noted) && count == 1 && len(result.Notes) == 1 {
			return
		}
	}
	test.Errorf("want one write counted under %q, got notes %v", noted, result.Notes)
}

// An accumulator a recursion owns is declined in each shape we write one: a function that calls itself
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

// Each near miss is judged as any other write is: a partner on the cycle that reassigns the value it passes back, a
// call on the cycle that passes a copy, a caller outside the cycle that passes a set the module keeps, one that
// passes its own parameter, a recursion through a callback the checker can't tie to a declaration, an exported
// function with no fresh default, whose callers can't all be seen, and a public method with none. The two that only
// the file calls are judged at their calls, where the module's set is quiet and the caller's own is reported.
func TestCorrectnessNoCallerDataMutationReportsAnAccumulatorsNearMisses(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"export function first(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void {",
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
		"seen.add", "seen.add", "call handed(root, seen)", "seen.add", "seen.add", "seen.add")
}

// A recursion entered with a new set owns it only while the file shows every caller. Handed on in an object or
// exported in a list, under its own name or another, the function can be called with anybody's set, so its write
// reports. The first row, handed to nobody, is what each of the others would answer if the handing on went unseen,
// and the last keeps a fresh default, which makes the set the walk's own whoever calls.
func TestCorrectnessNoCallerDataMutationSeesARecursionHandedOn(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		seen   string
		handOn string
		want   []string
	}{
		{"handed to nobody", "seen: Set<TreeNodeInterface>", "", nil},
		{"in an object, under its own name", "seen: Set<TreeNodeInterface>",
			"export const visitors = { visit };", []string{"seen.add"}},
		{"in an object, under another name", "seen: Set<TreeNodeInterface>",
			"export const visitors = { walk: visit };", []string{"seen.add"}},
		{"exported in a list, under its own name", "seen: Set<TreeNodeInterface>",
			"export { visit };", []string{"seen.add"}},
		{"exported in a list, under another name", "seen: Set<TreeNodeInterface>",
			"export { visit as walk };", []string{"seen.add"}},
		{"in an object, with a fresh default", "seen = new Set<TreeNodeInterface>()",
			"export const visitors = { visit };", nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
				"function visit(node: TreeNodeInterface, "+testCase.seen+"): void {",
				"    seen.add(node);",
				"    for(const child of node.children) visit(child, seen);",
				"}",
				"export function visitAll(root: TreeNodeInterface): void { visit(root, new Set()); }",
				testCase.handOn,
			))
			if len(testCase.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			correctnessNoCallerDataMutationExpect(test, result, testCase.want...)
		})
	}
}

// A partner that stands in a record the file keeps to itself may be handed any set by a call through the record, which
// isn't followed, so the recursion doesn't own the one it goes round with.
func TestCorrectnessNoCallerDataMutationSeesAPartnerInARecord(test *testing.T) {
	test.Parallel()

	lines := []string{
		"const shared = new Set<TreeNodeInterface>();",
		"export function visit(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): number {",
		"    seen.add(node);",
		"    return step(node, seen);",
		"}",
		"function step(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): number {",
		"    return node.children.map((child) => visit(child, seen)).length;",
		"}",
	}
	rule_testing.ExpectClean(test, correctnessNoCallerDataMutationRun(
		test, correctnessNoCallerDataMutationTreeSource(lines...)))
	correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRun(
		test, correctnessNoCallerDataMutationTreeSource(append(lines,
			"const steps = { step };",
			"export function run(root: TreeNodeInterface): number { return steps.step(root, shared); }",
		)...)), "seen.add")
}

// A recursion through a `const` that holds an arrow owns nothing: the graph its ownership is read from holds the file's
// function and method declarations alone, so its write reports. An arrow inside a declared function takes no call away
// from that function, so the recursion through it still owns its set. Both are exported, since one the file keeps to
// itself is judged at its calls, which hand over nothing of a caller's.
func TestCorrectnessNoCallerDataMutationReadsNoAccumulatorFromAnArrow(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"export const visit = (node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): void => {",
		"    seen.add(node);",
		"    for(const child of node.children) visit(child, seen);",
		"};",
		"export function walk(node: TreeNodeInterface, passed = new Set<TreeNodeInterface>()): void {",
		"    passed.add(node);",
		"    const next = (child: TreeNodeInterface): void => walk(child, passed);",
		"    for(const child of node.children) next(child);",
		"}",
		"export function start(root: TreeNodeInterface): void { visit(root); walk(root); }",
	))
	correctnessNoCallerDataMutationExpect(test, result, "seen.add")
}

// An ECMAScript private method is read as its TypeScript-private twin: a call to it is an edge of the call graph,
// resolved through the checker as any call is, so a recursion through `#subquery` owns its accumulator as one
// through `private subquery` does. Every case runs in both spellings and expects one verdict, `{declare}` and
// `{declareStatic}` standing where a member is declared and `{access}` where it is reached; want is what
// reports. A call that does is written as it stands, with `{access}` in it.
func TestCorrectnessNoCallerDataMutationReadsPrivateNamesAsTheirTwins(test *testing.T) {
	test.Parallel()

	spellings := []struct {
		name          string
		declare       string
		declareStatic string
		access        string
	}{
		{"a private name", "#", "static #", "#"},
		{"the TypeScript-private twin", "private ", "private static ", ""},
	}

	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"private methods that call each other, entered with a counter the public method made", []string{
			"export class QueryBuilder {",
			"    build(joins: JoinInterface[]): string[] {",
			"        const aliases = { value: 0 };",
			"        return joins.map((join) => this.{access}subquery(join, aliases));",
			"    }",
			"    {declare}subquery(join: JoinInterface, counter: CounterInterface): string {",
			"        const alias = `j${counter.value++}`;",
			"        return alias + this.{access}row(join, counter);",
			"    }",
			"    {declare}row(join: JoinInterface, counter: CounterInterface): string {",
			"        counter.value += 0;",
			"        return join.nested.map((nested) => this.{access}subquery(nested, counter)).join();",
			"    }",
			"}",
		}, nil},
		{"a private method that calls itself, entered with a new set", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface): string[] { return this.{access}visit(root, new Set()); }",
			"    {declare}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, seen))];",
			"    }",
			"}",
		}, nil},
		{"a private static method that calls itself, entered with a new set", []string{
			"export class Walker {",
			"    static names(root: TreeNodeInterface): string[] { return Walker.{access}visit(root, new Set()); }",
			"    {declareStatic}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => Walker.{access}visit(child, seen))];",
			"    }",
			"}",
		}, nil},
		{"a private method that recurses through another instance of the class", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface, other: Walker): string[] { return other.{access}visit(root, new Set(), this); }",
			"    {declare}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>, other: Walker): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => other.{access}visit(child, seen, this))];",
			"    }",
			"}",
		}, nil},
		{"a private method handed on as a value, with a fresh default", []string{
			"export class Walker {",
			"    names(roots: TreeNodeInterface[]): string[][] { return roots.map((root) => this.{access}visit(root)); }",
			"    visitor(): unknown { return this.{access}visit; }",
			"    {declare}visit(node: TreeNodeInterface, seen = new Set<TreeNodeInterface>()): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, seen))];",
			"    }",
			"}",
		}, nil},
		{"a private method handed on as a value, with no fresh default", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface): string[] { return this.{access}visit(root, new Set()); }",
			"    visitor(): unknown { return this.{access}visit; }",
			"    {declare}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, seen))];",
			"    }",
			"}",
		}, []string{"seen.add"}},
		{"a private method entered with a set the module keeps", []string{
			"const shared = new Set<TreeNodeInterface>();",
			"export class Walker {",
			"    names(root: TreeNodeInterface): string[] { return this.{access}visit(root, shared); }",
			"    {declare}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, seen))];",
			"    }",
			"}",
		}, nil},
		{"a private method entered with its caller's own parameter", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] { return this.{access}visit(root, seen); }",
			"    {declare}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, seen))];",
			"    }",
			"}",
		}, []string{"call this.{access}visit(root, seen)"}},
		{"a private method whose recursion passes a copy", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface): string[] {",
			"        const met = new Set<TreeNodeInterface>();",
			"        const names = this.{access}visit(root, met);",
			"        use(met);",
			"        return names;",
			"    }",
			"    {declare}visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, new Set(seen)))];",
			"    }",
			"}",
		}, nil},
		{"a private method that never calls itself", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface): void {",
			"        const met = new Set<TreeNodeInterface>();",
			"        this.{access}mark(root, met);",
			"        use(met);",
			"    }",
			"    {declare}mark(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
			"        seen.add(node);",
			"    }",
			"}",
		}, nil},
		{"a private field holding a function that calls itself, which the call graph does not hold", []string{
			"export class Walker {",
			"    names(root: TreeNodeInterface): string[] { return this.{access}visit(root, new Set()); }",
			"    {declare}visit = (node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] => {",
			"        seen.add(node);",
			"        return [node.name, ...node.children.flatMap((child) => this.{access}visit(child, seen))];",
			"    };",
			"}",
		}, []string{"seen.add"}},
	}

	for _, testCase := range cases {
		for _, spelling := range spellings {
			test.Run(testCase.name+", "+spelling.name, func(test *testing.T) {
				test.Parallel()
				spelled := func(written []string) []string {
					lines := make([]string, len(written))
					for index, line := range written {
						lines[index] = strings.NewReplacer(
							"{declareStatic}", spelling.declareStatic,
							"{declare}", spelling.declare,
							"{access}", spelling.access,
						).Replace(line)
					}
					return lines
				}
				result := correctnessNoCallerDataMutationRun(
					test, correctnessNoCallerDataMutationTreeSource(spelled(testCase.lines)...))
				if len(testCase.want) == 0 {
					rule_testing.ExpectClean(test, result)
					return
				}
				correctnessNoCallerDataMutationExpect(test, result, spelled(testCase.want)...)
			})
		}
	}
}

// A `#visit` and a public `visit` are two members, each call tied to its own by the checker: the private recursion,
// entered with a new set, owns it, while the public one, which anyone can call with any set, still reports. A
// TypeScript-private twin can't share a name with a public member, so this case has one spelling.
func TestCorrectnessNoCallerDataMutationKeepsAPrivateNameApartFromItsPublicNamesake(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationTreeSource(
		"export class Walker {",
		"    names(root: TreeNodeInterface): string[] { return this.#visit(root, new Set()); }",
		"    visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): void {",
		"        seen.add(node);",
		"        for(const child of node.children) this.visit(child, seen);",
		"    }",
		"    #visit(node: TreeNodeInterface, seen: Set<TreeNodeInterface>): string[] {",
		"        seen.add(node);",
		"        return [node.name, ...node.children.flatMap((child) => this.#visit(child, seen))];",
		"    }",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result, "seen.add")
	privateVisit := strings.Index(result.SourceFile.Text(), "#visit(node")
	if len(result.Diagnostics) == 1 && result.Diagnostics[0].Range.Pos() > privateVisit {
		test.Errorf("the finding should be the public visit's write, not the private recursion's")
	}
}
