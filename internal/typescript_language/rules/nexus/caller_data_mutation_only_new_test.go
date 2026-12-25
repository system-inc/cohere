package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationTurn turns a list around and gives it back, which is one write to `items`.
const callerDataMutationTurn = "function turn<Item>(items: Item[]): Item[] { items.reverse(); return items; }"

// callerDataMutationDealing is a function with a body, handed a list of entries.
func callerDataMutationDealing(statements string) string {
	return "export function dealt(entries: EntryInterface[], isNew: boolean): unknown { " + statements + " }"
}

// callerDataMutationTurnRow is one use of `turn`, and whether its write stays quiet.
type callerDataMutationTurnRow struct {
	name    string
	lines   []string
	isQuiet bool
}

// callerDataMutationRunTurnRows runs each row's lines beside `turn`.
func callerDataMutationRunTurnRows(test *testing.T, rows []callerDataMutationTurnRow) {
	test.Helper()
	written := make([]callerDataMutationRow, 0, len(rows))
	for _, row := range rows {
		want := []string{"items.reverse"}
		if row.isQuiet {
			want = nil
		}
		written = append(written, callerDataMutationRow{
			row.name, append([]string{callerDataMutationTurn}, row.lines...), want,
		})
	}
	callerDataMutationRunRows(test, written)
}

// Values made in the call itself are nobody else's, so a helper that changes one and gives it back surprises nobody.
func TestAHelperHandedAValueMadeInTheCallIsQuiet(test *testing.T) {
	test.Parallel()

	of := func(value string) []string { return []string{callerDataMutationDealing("return turn(" + value + ");")} }
	callerDataMutationRunTurnRows(test, []callerDataMutationTurnRow{
		{"a list's copy", of("[...entries]"), true},
		{"what a filter keeps", of("entries.filter((entry) => entry.position > 0)"), true},
		{"what a slice takes", of("entries.slice(1)"), true},
		{"what a map makes", of("entries.map((entry) => entry.status)"), true},
		{"a sorted list", of("[...entries].sort((left, right) => left.position - right.position)"), true},
		{"an object's values", of("Object.values({ a: 1 })"), true},
		{"Array.from", of("Array.from(entries)"), true},
		{"a string's parts", of("'a b'.split(' ')"), true},
		{"a copy all the way down", of("structuredClone(entries)"), true},
		{"one of two new lists", of("isNew ? [] : [...entries]"), true},
		{"a new list or another", of("(entries.slice() as EntryInterface[] | undefined) ?? []"), true},
		{"a list with a cast around it", of("([...entries] as EntryInterface[])!"), true},
		{"its own answer to a new list", of("turn(turn([...entries]))"), true},
		{"a list the language's `new` makes", of("new Array<number>(3)"), true},
		{"what `Object.assign` gives back of a new list", of("Object.assign([1], [2])"), true},

		{"the caller's own list", of("entries"), false},
		{"what the module holds, sorted in place", []string{
			"const held = ['b', 'a'];", callerDataMutationDealing("return turn(held.sort());"),
		}, false},
		{"one of two, the other the caller's", of("isNew ? [...entries] : entries"), false},
		{"one of two, the first the caller's", of("isNew ? entries : [...entries]"), false},
		{"the caller's or a new one", of("entries ?? []"), false},
		{"one of two, the first what the module holds", []string{
			"const held = [1];", callerDataMutationDealing("return turn(isNew ? held : [2]);"),
		}, false},
		{"one of two, the other what the module holds", []string{
			"const held = [1];", callerDataMutationDealing("return turn(isNew ? [2] : held);"),
		}, false},
		{"what the module holds or a new one", []string{
			"declare const held: number[] | undefined;", callerDataMutationDealing("return turn(held ?? [2]);"),
		}, false},
		{"a new one or what the module holds", []string{
			"const held = [1];",
			callerDataMutationDealing("return turn((entries.map(String) as unknown as number[] | undefined) ?? held);"),
		}, false},
		{"what it was given back for the caller's", of("turn(turn(entries))"), false},
		{"what a list holds, which the walk can't place", []string{
			"const held: EntryInterface[][] = [];",
			callerDataMutationDealing("return turn(held[0]!);"),
		}, false},
		{"what an unknown function gives back", []string{
			"declare function load(): EntryInterface[];", callerDataMutationDealing("return turn(load());"),
		}, false},
		{"what another function of the file gives back", []string{
			"const held: EntryInterface[] = [];", "function all(): EntryInterface[] { return held; }",
			callerDataMutationDealing("return turn(all());"),
		}, false},
		{"what a project's `filter` gives back", []string{
			"interface ShelfInterface { filter(name: string): EntryInterface[] }",
			"export function dealt(shelf: ShelfInterface): unknown { return turn(shelf.filter('a')); }",
		}, false},
		{"what a project's `structuredClone` gives back", []string{
			"const held: EntryInterface[] = [];",
			"function structuredClone(given: EntryInterface[]): EntryInterface[] { return given.length > 0 ? held : given; }",
			callerDataMutationDealing("return turn(structuredClone(entries));"),
		}, false},
		{"an object of the project's class", []string{
			"const all: string[][] = [];",
			"class Names extends Array<string> { constructor() { super(); all.push(this); } }",
			callerDataMutationDealing("return turn(new Names());"),
		}, false},
		{"a class of the project's called Array", []string{
			"const all: string[] = [];",
			"class Array { constructor() { return all; } }",
			callerDataMutationDealing("return turn(new Array() as unknown as string[]);"),
		}, false},
		{"the caller's own list behind a Proxy", of("new Proxy(entries, {})"), false},
		{"the caller's own list, which `new Object` gives back", of("new Object(entries) as EntryInterface[]"), false},
		{"what is assigned somewhere on the way", []string{
			"let held: EntryInterface[] = [];", callerDataMutationDealing("return turn(held = [...entries]);"),
		}, false},
		{"a list in a spread of arguments", of("...[[...entries]]"), false},
	})
}

// Each of the language's collections is new where a `new` makes it, and a Proxy or a `new Object` around the caller's
// own is still the caller's.
func TestAHelperHandedACollectionANewMakes(test *testing.T) {
	test.Parallel()

	// put is a helper that changes a collection, handed value and an entry to use as a key.
	put := func(kind string, change string, value string) []string {
		return []string{
			"type AllType = " + kind + ";",
			"function put(all: AllType, entry: EntryInterface): AllType { " + change + " return all; }",
			"export function made(all: AllType, entry: EntryInterface): unknown { return put(" + value + ", entry); }",
		}
	}
	const weakMap = "WeakMap<EntryInterface, number>"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a Map", put("Map<string, number>", "all.set('a', 1);", "new Map(all)"), nil},
		{"a Set", put("Set<EntryInterface>", "all.add(entry);", "new Set(all)"), nil},
		{"a WeakMap", put(weakMap, "all.set(entry, 1);", "new WeakMap([[entry, 0]])"), nil},
		{"a WeakSet", put("WeakSet<EntryInterface>", "all.add(entry);", "new WeakSet([entry])"), nil},

		{"the caller's own Set behind a Proxy", put(
			"Set<EntryInterface>", "all.add(entry);", "new Proxy(all, {})"), []string{"all.add"}},
		{"the caller's own Map, which `new Object` gives back", put(
			"Map<string, number>", "all.set('a', 1);", "new Object(all) as AllType"), []string{"all.set"}},
	})
}

// A name for something new counts where the call is the only thing that reads it, or where it takes the answer back.
func TestAHelperHandedANameForSomethingNew(test *testing.T) {
	test.Parallel()

	in := func(statements string) []string { return []string{callerDataMutationDealing(statements)} }
	// kept and given are in, after a copy of the list has a name that holds it for good, or for now.
	kept := func(statements string) []string { return in("const kept = [...entries]; " + statements) }
	given := func(statements string) []string { return in("let kept = [...entries]; " + statements) }
	callerDataMutationRunTurnRows(test, []callerDataMutationTurnRow{
		{"read by the call alone", kept("return turn(kept);"), true},
		{"declared first and given later", in(
			"let kept: EntryInterface[]; kept = [...entries]; return turn(kept);"), true},
		{"what a pattern leaves", in("const [first, ...rest] = entries; use(first); return turn(rest);"), true},
		{"another name for it", in("const made = [...entries]; const kept = made; return turn(kept);"), true},
		{"its answer to another, read once", in("const kept = turn([...entries]); return turn(kept);"), true},
		{"with its length read on the way in", []string{
			"function first<Item>(items: Item[], count: number): Item[] { items.length = count; items.reverse(); return items; }",
			callerDataMutationDealing("const kept = [...entries]; return [turn([1]), first(kept, kept.length - 1)];"),
		}, true},
		{"named in a type", kept("const next: typeof kept = turn(kept); return next;"), true},
		{"in a loop's head", kept("for(const entry of turn(kept)) use(entry); return 1;"), true},
		{"made anew each turn", in(
			"for(const entry of entries) { const kept = [entry]; use(turn(kept)); } return 1;"), true},
		{"made anew by the loop's own head", in(
			"for(const [, ...rest] of [entries]) use(turn(rest)); return 1;"), true},
		{"in a function that makes it", in(
			"return entries.map((entry) => { const kept = [entry]; return turn(kept); });"), true},
		{"it takes the answer back", given("kept = turn(kept); use(kept); return kept.length;"), true},
		{"it takes the answer back twice", given("kept = turn(kept); kept = turn(kept); return kept;"), true},
		{"it takes the answer back, and a callback reads it", in(
			"let kept = [...entries]; kept = turn(kept); return () => use(kept);"), true},

		{"read again beside the answer", kept("const next = turn(kept); use([kept, next]); return 1;"), false},
		{"read before", kept("const other = kept; use(turn(kept)); return other;"), false},
		{"read by a function that runs later", in(
			"const kept = [...entries]; const show = () => use(kept); use(turn(kept)); return show;"), false},
		{"asked for its kind", kept("use(turn(kept)); return typeof kept;"), false},
		{"exported", []string{"export const kept = [1, 2];", "use(turn(kept));"}, false},
		{"exported further down", []string{"const kept = [1, 2];", "use(turn(kept));", "export { kept };"}, false},
		{"it takes the answer back, and another name held it before", in(
			"let kept = [...entries]; const before = kept; kept = turn(kept); return [before, kept];"), false},
		{"it takes the answer back twice, and another name held it between", given(
			"kept = turn(kept); const one = kept; kept = turn(kept); return [one, kept];"), false},
		{"it takes the answer back, and a declared function reads it", in(
			"let kept = [...entries]; let before: unknown; show(); kept = turn(kept); return before; " +
				"function show(): void { before = kept; }"), false},
		{"another name takes the answer", in(
			"let kept = [...entries]; let next: unknown; next = turn(kept); return [kept, next];"), false},
		{"what a pattern takes out", in("const [first] = [entries]; return turn(first!);"), false},
		{"it's also given the caller's", given("if(isNew) kept = entries; return turn(kept);"), false},
		{"it's given its value along with another name", in(
			"let kept: EntryInterface[]; const other = kept = [...entries]; use(turn(kept)); return other;"), false},
		{"it's given a value by a pattern", given("[kept] = [entries]; return turn(kept);"), false},
		{"it's never given one", in("let kept!: EntryInterface[]; return turn(kept);"), false},
		{"an element a loop takes", in("for(const each of [entries]) use(turn(each)); return 1;"), false},

		{"made outside a loop over a list", kept(
			"for(const each of entries) use([each, turn(kept)]); return 1;"), false},
		{"made outside a counting loop", kept("for(let at = 0; at < 2; at += 1) use(turn(kept)); return 1;"), false},
		{"made in the head of a counting loop", in(
			"for(let kept = [...entries], at = 0; at < 2; at += 1) use(turn(kept)); return 1;"), false},
		{"made outside a loop that asks first", kept("while(isNew) use(turn(kept)); return 1;"), false},
		{"made outside a loop that asks afterwards", kept("do { use(turn(kept)); } while(isNew); return 1;"), false},
		{"it takes the answer back in a loop", given(
			"for(const entry of entries) { use(entry); kept = turn(kept); } return kept;"), false},
		{"made outside a callback", kept("return entries.map(() => turn(kept));"), false},
		{"made outside a class's property", kept("return class { all = turn(kept); };"), false},
	})
}

// The calls that can be seen have to be all there are, every one of them has to hand over something new, and there has
// to be one from outside.
func TestEveryCallOfAHelperHasToHandOverSomethingNew(test *testing.T) {
	test.Parallel()

	const useNew = "use(turn([1, 2]));"
	callerDataMutationRunTurnRows(test, []callerDataMutationTurnRow{
		{"two new", []string{useNew, "use(turn(['a']));"}, true},
		{"none", nil, false},
		{"one new and one the caller's", []string{useNew, callerDataMutationDealing("return turn(entries);")}, false},
		{"one new and one the walk can't place", []string{
			useNew, "const held: number[][] = [];", "use(turn(held[0]!));",
		}, false},
		{"one new and one of React's state", []string{
			"import { useState } from 'react';", useNew,
			"export function Page(): string {",
			"    const [names, setNames] = useState<string[]>([]); setNames(turn(names)); return 'page';", "}",
		}, false},
		{"handed on by name", []string{useNew, "use(turn);"}, false},
		{"kept by name", []string{useNew, "export const other = turn;"}, false},
		{"exported further down", []string{useNew, "export { turn };"}, false},
		{"exported further down as the default", []string{useNew, "export default turn;"}, false},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"exported where it's declared", []string{"export " + callerDataMutationTurn, useNew},
			[]string{"items.reverse"}},
		{"exported where it's declared, as an arrow", []string{
			"export const turn = (items: number[]): number[] => { items.reverse(); return items; };", useNew,
		}, []string{"items.reverse"}},
		{"an arrow the file keeps", []string{
			"const turn = (items: number[]): number[] => { items.reverse(); return items; };", useNew,
		}, nil},
		{"a private method", []string{
			"export class Shelf {",
			"    #turn(items: number[]): number[] { items.reverse(); return items; }",
			"    private order(items: number[]): number[] { items.sort(); return items; }",
			"    show(): void { use(this.#turn([1])); use(this.order([1])); }",
			"}",
		}, nil},
		{"a method anybody can call", []string{
			"export class Shelf {",
			"    turn(items: number[]): number[] { items.reverse(); return items; }",
			"    show(): void { use(this.turn([1])); }",
			"}",
		}, []string{"items.reverse"}},
		{"its default, which is new, and nothing at all", []string{
			"function turn(items: number[] = [1, 2]): number[] { items.reverse(); return items; }", "use(turn());",
		}, nil},
	})
}

// A helper that calls itself, or another that calls it back, is judged by the calls from outside. They're arrows here,
// since a function's own accumulator is quiet for another reason (correctnessNoCallerDataMutationAccumulatorOf).
func TestARecursiveHelperIsJudgedByTheCallsFromOutside(test *testing.T) {
	test.Parallel()

	const sortRange = "const sortRange = (items: number[], low: number, high: number): number[] => { " +
		"if(low >= high) return items; [items[low], items[high]] = [items[high]!, items[low]!]; " +
		"sortRange(items, low, high - 1); return sortRange(items, low + 1, high); };"
	const pair = "const odd = (items: number[], left: number): number[] => { items.push(left); " +
		"return left > 0 ? even(items, left - 1) : items; };\n" +
		"const even = (items: number[], left: number): number[] => odd(items, left - 1);"
	const swapped = "items[low]"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed a copy", []string{
			sortRange,
			"export function sorted(items: number[]): number[] { const copy = [...items]; return sortRange(copy, 0, copy.length - 1); }",
		}, nil},
		{"handed the caller's", []string{
			sortRange,
			"export function sorted(items: number[]): number[] { return sortRange(items, 0, items.length - 1); }",
		}, []string{swapped, "items[high]"}},
		{"called by itself alone", []string{sortRange}, []string{swapped, "items[high]"}},
		{"two that call each other, handed a new list", []string{pair, "use(odd([], 3));"}, nil},
		{"two that call each other, the second handed a new list", []string{pair, "use(even([], 3));"}, nil},
		{"two that call each other, the second handed the caller's", []string{
			pair, "use(odd([], 3));", "export function all(items: number[]): number[] { return even(items, 3); }",
		}, []string{"items.push"}},
		{"two that call each other, the second exported", []string{
			pair, "use(odd([], 3));", "export { even };",
		}, []string{"items.push"}},
		{"it gives back what another answers, which isn't what it changed", []string{
			"const count = (items: number[], left: number): number[] => { items.push(left); return left > 0 ? other(items, left) : items; };",
			"const other = (items: number[], left: number): number[] => { count(items, left - 1); return [left]; };",
			"use(count([], 3));",
		}, []string{"items.push"}},
		{"it hands itself a part of what it was handed", []string{
			"interface TreeInterface { name: string; child?: TreeInterface }",
			"const clear = (tree: TreeInterface): TreeInterface => { tree.name = ''; if(tree.child) clear(tree.child); return tree; };",
			"export function cleared(tree: TreeInterface): TreeInterface { return clear({ ...tree }); }",
		}, []string{"tree.name"}},
		{"it hands itself a part of what it was handed, which the module holds", []string{
			"interface TreeInterface { name: string; child?: TreeInterface }",
			"const held: TreeInterface = { name: 'a' };",
			"const clear = (tree: TreeInterface): TreeInterface => { tree.name = ''; if(tree.child) clear(tree.child); return tree; };",
			"use(clear({ name: 'b', child: held }));",
		}, []string{"tree.name"}},
		{"a function that hands on what it was handed, though that is new", []string{
			callerDataMutationTurn,
			"function deal(items: number[]): number[] { return turn(items); }", "use(deal([1]));",
		}, []string{"items.reverse"}},
		{"another helper hands on what it was handed", []string{
			callerDataMutationTurn,
			"function twice(items: number[]): number[] { return turn(turn(items)); }", "use(twice([1]));",
		}, []string{"items.reverse"}},
	})
}

// What else the helper does is held to what a quiet helper is held to, and it has to give back what it changed, itself.
func TestAHelperThatGivesBackWhatItChanged(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a shuffle", []string{
			"function shuffle<Item>(items: Item[]): Item[] {",
			"    for(let last = items.length - 1; last > 0; last -= 1) {",
			"        const other = Math.floor(Math.random() * (last + 1));",
			"        [items[last], items[other]] = [items[other]!, items[last]!];",
			"    }",
			"    return items;",
			"}",
			callerDataMutationDealing("return shuffle([...entries]);"),
		}, nil},
		{"a Map given an entry", []string{
			"function upsert(held: Map<string, EntryInterface>, entry: EntryInterface): Map<string, EntryInterface> { held.set(entry.status, entry); return held; }",
			"const put = (held: Map<string, EntryInterface>, entry: EntryInterface) => held.set(entry.status, entry);",
			"export function both(held: Map<string, EntryInterface>, entry: EntryInterface): unknown { return [upsert(new Map(held), entry), put(new Map(held), entry)]; }",
		}, nil},
		{"a sort given back at once", []string{
			"const order = (names: string[]) => names.sort();", "use(order(['b', 'a']));",
		}, nil},
		{"an object given properties", []string{
			"function patch(entry: EntryInterface, given: Partial<EntryInterface>): EntryInterface { return Object.assign(entry, given); }",
			"export function patched(entry: EntryInterface): EntryInterface { return patch({ ...entry }, { position: 0 }); }",
		}, nil},
		{"through a helper of its own that gives nothing back", []string{
			"function swap(items: number[], one: number, other: number): void { [items[one], items[other]] = [items[other]!, items[one]!]; }",
			"function turn(items: number[]): number[] { swap(items, 0, 1); return items; }",
			"use(turn([1, 2]));",
		}, nil},
		{"through a helper of its own, handed the caller's", []string{
			"function swap(items: number[], one: number, other: number): void { [items[one], items[other]] = [items[other]!, items[one]!]; }",
			"function turn(items: number[]): number[] { swap(items, 0, 1); return items; }",
			"export function turned(items: number[]): number[] { return turn(items); }",
		}, []string{"call swap(items, 0, 1)"}},
		{"a list it has put in the object itself", []string{
			"function add(cart: CartInterface, item: EntryInterface): CartInterface { cart.items = [...cart.items]; cart.items.push(item); return cart; }",
			"export function added(cart: CartInterface, item: EntryInterface): CartInterface { return add({ ...cart }, item); }",
		}, nil},

		{"what lies in the list, which is the caller's own", []string{
			"function settle(entries: EntryInterface[]): EntryInterface[] { entries.reverse(); entries[0]!.status = 'done'; return entries; }",
			callerDataMutationDealing("return settle([...entries]);"),
		}, []string{"entries[0]!.status"}},
		{"what lies in the object, which is the caller's own", []string{
			"function add(cart: CartInterface, item: EntryInterface): CartInterface { cart.items.push(item); return cart; }",
			"export function added(cart: CartInterface, item: EntryInterface): CartInterface { return add({ ...cart }, item); }",
		}, []string{"cart.items.push"}},
		{"what lies in the object, which it gives back and the module holds", []string{
			"const held = { name: 'a' };",
			"function rename(cart: CartInterface): { name: string } { cart.owner.name = ''; return cart.owner; }",
			"use(rename({ items: [], owner: held }));",
		}, []string{"cart.owner.name"}},
		{"it prints", []string{
			"function turn(items: number[]): number[] { items.reverse(); use(items); return items; }",
			"use(turn([1]));",
		}, []string{"items.reverse"}},
		{"it keeps the list", []string{
			"let held: number[] = [];",
			"function turn(items: number[]): number[] { items.reverse(); held = items; return items; }",
			"use([turn([1]), held]);",
		}, []string{"items.reverse"}},
		{"it gives back something else", []string{
			"function drop(items: number[]): number { items.pop(); return items.length; }", "use(drop([1]));",
		}, []string{"items.pop"}},
		{"it gives back something else on one way out", []string{
			"function turn(items: number[]): number[] { if(items.length > 9) return []; items.reverse(); return items; }",
			"use(turn([1]));",
		}, []string{"items.reverse"}},
		{"handed one new list in two places", []string{
			"function pair(items: number[], others: number[]): number[] { items.push(...others); return items; }",
			"const kept = [1, 2];", "use(pair(kept, kept));",
		}, []string{"items.push"}},
		{"handed two new lists", []string{
			"function pair(items: number[], others: number[]): number[] { items.push(...others); return items; }",
			"const kept = [1, 2];", "use(pair(kept, [3]));",
		}, nil},
		{"it gives back the other list", []string{
			"function move(from: number[], into: number[]): number[] { into.push(from.pop() ?? 0); return into; }",
			"use(move([1], []));",
		}, []string{"from.pop"}},
	})
}

// A file that is no module shares its names with every other script, so a call of its function may stand in any.
func TestAHelperInAScriptMayBeCalledFromAnotherFile(test *testing.T) {
	test.Parallel()

	const written = callerDataMutationTurn + "\nconst turned = turn([1, 2]);\n"
	const file = correctnessNoCallerDataMutationFile
	rule_testing.ExpectClean(test, rule_testing.RunTyped(test, CorrectnessNoCallerDataMutation, file, written))
	correctnessNoCallerDataMutationExpect(
		test,
		rule_testing.RunTypedScript(test, CorrectnessNoCallerDataMutation, file, written),
		"items.reverse",
	)
}
