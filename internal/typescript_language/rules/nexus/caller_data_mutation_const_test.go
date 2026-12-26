package nexus

import "testing"

// A class that a `const` holds is judged at each `new`, as a declared one is, by the `const`'s name and by the name it
// may have inside itself. Each quiet row stands beside its twin that's handed a caller's.
func TestAClassAConstHoldsIsJudgedAtEachNew(test *testing.T) {
	test.Parallel()

	const body = "{ static made = 0; constructor(private readonly items: string[]) { items.reverse(); } " +
		"top(): string { return this.items[0]!; } }"
	const stack = "const Stack = class " + body + ";"
	const inner = "const Stack = class Inner " + body + ";"
	const last = "export function last(text: string): string { return new Stack(text.split(' ')).top(); }"
	const lastOf = "export function lastOf(items: string[]): string { return new Stack(items).top(); }"
	handed := []string{"call new Stack(items)"}
	written := []string{"items.reverse"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed a new list", []string{stack, last}, nil},
		{"handed the caller's", []string{stack, last, lastOf}, handed},
		{"that writes a property, handed the caller's", []string{
			"const Draft = class { readonly status: string; constructor(entry: EntryInterface) { " +
				"entry.status = 'draft'; this.status = entry.status; } };",
			"export function drafted(entry: EntryInterface): string { return new Draft(entry).status; }",
		}, []string{"call new Draft(entry)"}},
		{"with a name of its own, handed a new list", []string{inner, last}, nil},
		{"with a name of its own, handed the caller's", []string{inner, lastOf}, handed},
		{"with overloads, handed a new list", []string{
			"const Stack = class { constructor(items: string[]); constructor(items: string[], at: number); " +
				"constructor(private readonly items: string[], at = 0) { items.reverse(); use(at); } " +
				"top(): string { return this.items[0]!; } };", last,
		}, nil},
		{"with overloads, handed the caller's", []string{
			"const Stack = class { constructor(items: string[]); constructor(items: string[], at: number); " +
				"constructor(private readonly items: string[], at = 0) { items.reverse(); use(at); } " +
				"top(): string { return this.items[0]!; } };", lastOf,
		}, handed},
		{"in parentheses, with a cast", []string{
			"interface StackInterface { top(): string }",
			"const Stack = (class " + body + ") as new(items: string[]) => StackInterface;", last, lastOf,
		}, handed},
		{"made by a method of its own, as `this`", []string{
			"const Stack = class { constructor(items: string[]) { items.reverse(); } " +
				"static of(items: string[]): unknown { return new this(items); } };",
			"export function made(items: string[]): unknown { return Stack.of([...items]); }",
		}, []string{"call new this(items)"}},
		{"made inside itself, by the name it has there, of what it was handed", []string{
			"const Tree = class Node { constructor(entry: EntryInterface) { " +
				"entry.status = ''; if(entry.child) use(new Node(entry.child)); } };",
			"export function grown(entry: EntryInterface): unknown { return new Tree({ ...entry }); }",
		}, []string{"copy new Tree({ ...entry })"}},
		{"named in a type, before a dot and after `instanceof`", []string{
			stack, last, "export type MadeType = InstanceType<typeof Stack>;",
			"export function isStack(value: unknown): boolean { Stack.made += 1; return value instanceof Stack; }",
		}, nil},

		{"exported", []string{"export " + stack, last}, written},
		{"exported further down", []string{stack, last, "export { Stack };"}, written},
		{"handed on", []string{stack, last, "use(Stack);"}, written},
		{"handed on inside itself, by the name it has there", []string{
			"const Stack = class Inner { constructor(private readonly items: string[]) { items.reverse(); } " +
				"top(): string { use(Inner); return this.items[0]!; } };", last,
		}, written},
		{"another extends", []string{stack, last, "export class Late extends Stack {}"}, written},
		{"decorated", []string{
			"declare function Audited(made: unknown, context: unknown): any;",
			"const Stack = @Audited class " + body + ";", last,
		}, written},
		{"kept in a property", []string{
			"export class Kinds { private static Stack = class " + body + "; " +
				"static last(text: string): string { return new Kinds.Stack(text.split(' ')).top(); } }",
		}, written},
		{"given back by a function", []string{
			"function stackOf() { return class " + body + "; }",
			"export function last(text: string): string { const Stack = stackOf(); return new Stack(text.split(' ')).top(); }",
		}, written},
	})
}

// A function in a `const` is a helper with a cast or `satisfies` around it, in parentheses or not.
func TestAFunctionAConstHoldsWithACastIsJudgedAtItsCalls(test *testing.T) {
	test.Parallel()

	const kind = "type MarkType = (entry: EntryInterface) => string;"
	const copied = "export function markedCopy(entry: EntryInterface): string { return mark({ ...entry }); }"
	const marked = "export function marked(entry: EntryInterface): string { return mark(entry); }"
	const arrow = "((entry) => { entry.status = 'new'; return entry.status; })"
	const typed = "((entry: EntryInterface) => { entry.status = 'new'; return entry.status; })"
	written := []string{"entry.status"}
	for _, held := range []struct{ name, line string }{
		{"an arrow that satisfies a type", "const mark = " + arrow + " satisfies MarkType;"},
		{"an arrow with a cast", "const mark = " + arrow + " as MarkType;"},
		{"an arrow with a cast through `unknown`", "const mark = " + typed + " as unknown as MarkType;"},
		{"an arrow with a cast before it", "const mark = <MarkType>" + arrow + ";"},
		{"an arrow with parentheses around the cast", "const mark = (" + arrow + " satisfies MarkType);"},
		{"a function expression that satisfies a type",
			"const mark = function(entry) { entry.status = 'new'; return entry.status; } satisfies MarkType;"},
		{"a function expression with a cast and a name of its own",
			"const mark = function named(entry) { entry.status = 'new'; return entry.status; } as MarkType;"},
	} {
		callerDataMutationRunRows(test, []callerDataMutationRow{
			{held.name + ", handed a copy", []string{kind, held.line, copied}, nil},
			{held.name + ", handed the caller's", []string{kind, held.line, copied, marked},
				[]string{"call mark(entry)"}},
			{held.name + ", exported", []string{kind, "export " + held.line, copied}, written},
			{held.name + ", handed on", []string{kind, held.line, copied, "use(mark);"}, written},
		})
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"in a `let`, which may be given another", []string{
			kind, "let mark = " + arrow + " satisfies MarkType;", copied,
		}, written},
		// The call is run where it stands, so the function around it does something more than change what it's handed.
		{"a call whose answer it holds, which is no function", []string{
			"declare function show(entry: EntryInterface): number;",
			"export function settle(entry: EntryInterface): void { " +
				"entry.status = ''; const shown = show(entry); entry.position = shown; }",
		}, written},
		{"handed on inside itself, by the name it has there", []string{
			"const mark = function named(entry: EntryInterface): string { entry.status = ''; use(named); return ''; };",
			copied,
		}, written},
		{"called inside itself, by the name it has there, with an element of what it was handed", []string{
			"const mark = function named(entry: EntryInterface): string { " +
				"entry.status = ''; return entry.child ? named(entry.child) : ''; };", copied,
		}, []string{"copy mark({ ...entry })"}},
	})
}
