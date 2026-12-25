package nexus

import (
	"testing"
)

// callerDataMutationAdd is a reducer with a name, which counts an entry in the total it's handed and gives the total
// back. Its one write is to `total[entry.status]`.
const callerDataMutationAdd = "function add(total: TotalInterface, entry: EntryInterface): TotalInterface " +
	"{ total[entry.status] = 1; return total; }"

// callerDataMutationTotalling is a function with a body, handed a list of entries and a total that somebody keeps.
func callerDataMutationTotalling(statements string) string {
	return "export function totalled(entries: EntryInterface[], kept: TotalInterface, isNew: boolean): unknown { " +
		statements + " }"
}

// callerDataMutationRunTotalRows runs each row after what a total is.
func callerDataMutationRunTotalRows(test *testing.T, rows []callerDataMutationRow) {
	test.Helper()
	written := make([]callerDataMutationRow, 0, len(rows))
	for _, row := range rows {
		written = append(written, callerDataMutationRow{
			row.name, append([]string{"interface TotalInterface { [name: string]: number }"}, row.lines...), row.want,
		})
	}
	callerDataMutationRunRows(test, written)
}

// callerDataMutationRunning is one use of a helper by a method that runs it, the same with a callback written there
// that calls the helper, and the text a finding covers in each, empty where both are quiet.
type callerDataMutationRunning struct {
	name    string
	named   string
	written string
	want    [2]string
}

// A method of the language's that is handed a helper calls it with the elements it goes through, as a callback written
// there would. Whose they are is asked in the same way.
func TestAHelperRunByAMethodIsJudgedAtThatCall(test *testing.T) {
	test.Parallel()

	helpers := []string{
		"function strip(entry: EntryInterface): string { entry.status = ''; return entry.status; }",
		"function byStatus(one: EntryInterface, other: EntryInterface): number { other.position = 0; return one.position; }",
		"function drop(entry: EntryInterface, at: number, all: EntryInterface[]): boolean { all.pop(); return at > 0; }",
		"function dropLast(sum: number, entry: EntryInterface, at: number, all: EntryInterface[]): number { all.pop(); return sum + at; }",
		"function stripAll(...given: [EntryInterface, number, EntryInterface[]]): void { given[0].status = ''; }",
		"function turn(...given: [EntryInterface, number, EntryInterface[]]): void { given.reverse(); }",
		"function dropLate(entry: EntryInterface, ...rest: [number, EntryInterface[]]): void { rest[1].pop(); use(entry); }",
		"function popFirst(...given: [EntryInterface[], number, EntryInterface[][]]): void { given[0].pop(); }",
	}
	var rows []callerDataMutationRow
	for _, pair := range []callerDataMutationRunning{
		{"the caller's elements", "entries.forEach(strip);", "entries.forEach((entry) => strip(entry));",
			[2]string{"call entries.forEach(strip)", "call strip(entry)"}},
		{"the caller's elements, for a new list", "use(entries.map(strip));",
			"use(entries.map((entry) => strip(entry)));", [2]string{"call entries.map(strip)", "call strip(entry)"}},
		{"the elements of a copied list, which are the caller's", "[...entries].forEach(strip);",
			"[...entries].forEach((entry) => strip(entry));",
			[2]string{"call [...entries].forEach(strip)", "call strip(entry)"}},
		{"the values of the caller's Map", "held.forEach(strip);", "held.forEach((entry) => strip(entry));",
			[2]string{"call held.forEach(strip)", "call strip(entry)"}},
		{"the second that a sort hands over", "[...entries].sort(byStatus);",
			"[...entries].sort((one, other) => byStatus(one, other));",
			[2]string{"call [...entries].sort(byStatus)", "call byStatus(one, other)"}},
		{"the list itself, which comes last", "entries.filter(drop);",
			"entries.filter((entry, at, all) => drop(entry, at, all));",
			[2]string{"call entries.filter(drop)", "call drop(entry, at, all)"}},
		{"the list itself, which a reduce hands over last", "entries.reduce(dropLast, 0);",
			"entries.reduce((sum, entry, at, all) => dropLast(sum, entry, at, all), 0);",
			[2]string{"call entries.reduce(dropLast, 0)", "call dropLast(sum, entry, at, all)"}},
		{"with a cast and parentheses around the list", "(entries as EntryInterface[]).some((strip) as never);",
			"(entries as EntryInterface[]).some((entry) => strip(entry) === '');",
			[2]string{"entry.status", "call strip(entry)"}},
		{"to a helper that takes everything", "entries.forEach(stripAll);",
			"entries.forEach((...given) => stripAll(...given));",
			[2]string{"call entries.forEach(stripAll)", "call stripAll(...given)"}},
		{"the list itself, to a helper that takes the rest", "entries.forEach(dropLate);",
			"entries.forEach((entry, ...rest) => dropLate(entry, ...rest));",
			[2]string{"call entries.forEach(dropLate)", "call dropLate(entry, ...rest)"}},

		{"a new list of the caller's elements, to a helper that takes everything", "[[...entries]].forEach(popFirst);",
			"[[...entries]].forEach((...given) => popFirst(...given));", [2]string{}},
		{"the function's own elements", "const made = entries.map((entry) => ({ ...entry })); made.forEach(strip);",
			"const made = entries.map((entry) => ({ ...entry })); made.forEach((entry) => strip(entry));",
			[2]string{}},
		{"elements the module holds", "shared.forEach(strip);", "shared.forEach((entry) => strip(entry));",
			[2]string{}},
		{"a copied list itself", "[...entries].filter(drop);",
			"[...entries].filter((entry, at, all) => drop(entry, at, all));", [2]string{}},
		{"to a helper that turns its own list around", "entries.forEach(turn);",
			"entries.forEach((...given) => turn(...given));", [2]string{}},
	} {
		for index, side := range []struct{ name, statement string }{
			{"by its name", pair.named}, {"in a callback", pair.written},
		} {
			var want []string
			if pair.want[index] != "" {
				want = []string{pair.want[index]}
			}
			lines := append(helpers[:len(helpers):len(helpers)],
				"const shared: EntryInterface[] = []; use(shared);",
				"export function changed(entries: EntryInterface[], held: Map<string, EntryInterface>): number { "+
					side.statement+" return held.size; }")
			rows = append(rows, callerDataMutationRow{pair.name + ", " + side.name, lines, want})
		}
	}
	callerDataMutationRunRows(test, append(rows,
		callerDataMutationRow{"by an exported function that gives nothing back", []string{
			"export function strip(entry: EntryInterface): void { entry.status = ''; }",
			"export function stripped(entries: EntryInterface[]): EntryInterface[] { entries.forEach(strip); return entries; }",
		}, []string{"call entries.forEach(strip)"}},
		callerDataMutationRow{"by an exported function that answers", []string{
			"export function strip(entry: EntryInterface): string { entry.status = ''; return ''; }",
			"export function stripped(entries: EntryInterface[]): unknown { return entries.map(strip); }",
		}, []string{"entry.status"}},
		callerDataMutationRow{"by a method nobody else can call", []string{
			"export class Shelf { #strip(entry: EntryInterface): string { entry.status = ''; return ''; }",
			"    stripped(entries: EntryInterface[]): unknown { return entries.map(this.#strip); } }",
		}, []string{"call entries.map(this.#strip)"}},
		callerDataMutationRow{"in a helper, whose own calls are asked", []string{
			"function strip(entry: EntryInterface): void { entry.status = ''; }",
			"function stripAll(entries: EntryInterface[]): number { entries.forEach(strip); return 1; }",
			"export function one(entries: EntryInterface[]): number { return stripAll(entries); }",
			"export function two(): number { return stripAll([{ status: '', position: 0 }]); }",
		}, []string{"call stripAll(entries)"}},
		callerDataMutationRow{"with a parameter that says so by its type", []string{
			"function strip(entry: EntryInterface): void { entry.status = ''; }",
			"export function stripped(entries: MutatedType<EntryInterface[]>): number { entries.forEach(strip); return 1; }",
		}, nil},
		callerDataMutationRow{"with React's state", []string{
			"import { useState } from 'react';", "function strip(entry: EntryInterface): void { entry.status = ''; }",
			"export function Page(): string { const [entries, setEntries] = useState<EntryInterface[]>([]); " +
				"entries.forEach(strip); setEntries(entries); return ''; }",
		}, []string{"call entries.forEach(strip)"}},
		callerDataMutationRow{"by a method of the project's own of that name", []string{
			"function strip(entry: EntryInterface): void { entry.status = ''; }",
			"class Shelf { forEach(run: (entry: EntryInterface) => void): void { use(run); } }",
			"export function stripped(): number { new Shelf().forEach(strip); return 1; }",
		}, []string{"entry.status"}},
		callerDataMutationRow{"where the method runs another function and this one is its `this`", []string{
			"function strip(entry: EntryInterface): void { entry.status = ''; }",
			"export function stripped(): number { [1].forEach(() => use(1), strip); return 1; }",
		}, []string{"entry.status"}},
		callerDataMutationRow{"with a third parameter, which a sort hands nothing", []string{
			"function byStatus(one: EntryInterface, other: EntryInterface, all: EntryInterface[] = []): number " +
				"{ all.pop(); return one.position - other.position; }",
			"export function sorted(entries: EntryInterface[]): unknown { return entries.toSorted(byStatus); }",
		}, nil},
		callerDataMutationRow{"beside a function that can't be read", []string{
			"function strip(entry: EntryInterface): void { entry.status = ''; }",
			"export function stripped(): number { [{ status: '', position: 0 }].forEach(strip); use(strip); return 1; }",
		}, []string{"entry.status"}},
	))
}

// A `reduce` calls its reducer with what it starts from and then with whatever the reducer last answered. With nothing
// to start from, the first total is the list's own first element.
func TestAReducerIsHandedItsStartAndItsAnswers(test *testing.T) {
	test.Parallel()

	of := func(statements string) []string {
		return []string{callerDataMutationAdd, callerDataMutationTotalling(statements)}
	}
	// answering is a reducer that writes to its total and then runs a statement, beside a reduce that starts from {}.
	answering := func(statement string) []string {
		return []string{
			"const shared: TotalInterface = {};",
			"let last: TotalInterface = {};",
			"interface SaleInterface { status: string; counts: TotalInterface }",
			"function add(total: TotalInterface, entry: SaleInterface): TotalInterface {",
			"    total[entry.status] = 1;",
			"    " + statement,
			"}",
			"export function totalled(sales: SaleInterface[]): unknown { use([shared, last]); return sales.reduce(add, {}); }",
		}
	}
	const join = "function join(all: EntryInterface, entry: EntryInterface): EntryInterface " +
		"{ all.position += entry.position; return all; }"
	const book = "function book(ledger: TotalInterface, entry: EntryInterface): TotalInterface " +
		"{ ledger[entry.status] = 1; return ledger; }"
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"a new object", of("return entries.reduce(add, {});"), nil},
		{"a new object, from the last entry on", of("return entries.reduceRight(add, {});"), nil},
		{"a new object with a cast", of("return entries.reduce(add, {} as TotalInterface);"), nil},
		{"a copy", of("return entries.reduce(add, { ...kept });"), nil},
		{"a name that is read again", of(
			"const start = {}; const totals = entries.reduce(add, start); return [start, totals];"), nil},
		{"one the module holds", []string{
			"const shared: TotalInterface = {};", callerDataMutationAdd,
			callerDataMutationTotalling("return entries.reduce(add, shared);"),
		}, nil},
		{"what another reduce answers", of("return entries.reduce(add, entries.reduce(add, {}));"), nil},

		{"the caller's own", of("return entries.reduce(add, kept);"), []string{"call entries.reduce(add, kept)"}},
		{"the caller's own or a new one", of("return entries.reduce(add, isNew ? {} : kept);"),
			[]string{"call entries.reduce(add, isNew ? {} : kept)"}},
		{"a name for the caller's own", of("const start = kept; return entries.reduce(add, start);"),
			[]string{"call entries.reduce(add, start)"}},
		{"the caller's own beside a new one", of("return [entries.reduce(add, {}), entries.reduce(add, kept)];"),
			[]string{"call entries.reduce(add, kept)"}},
		{"nothing, with a reducer that changes the first element", []string{
			join, callerDataMutationTotalling("return entries.reduce(join);"),
		}, []string{"call entries.reduce(join)"}},
		{"a copy of the first element", []string{
			join, callerDataMutationTotalling("return entries.reduce(join, { ...entries[0]! });"),
		}, nil},
		{"an object with a list of the caller's in it", []string{
			"function gather(total: CartInterface, entry: EntryInterface): CartInterface { total.items.push(entry); return total; }",
			"export function gathered(entries: EntryInterface[], cart: CartInterface): unknown {",
			"    return entries.reduce(gather, { items: cart.items, owner: { name: '' } });",
			"}",
		}, []string{"call entries.reduce(gather, { items: cart.items, owner: { name: '' } })"}},
		{"a copy, whose inside the reducer changes", []string{
			"function name(total: CartInterface, entry: EntryInterface): CartInterface { total.owner.name = entry.status; return total; }",
			"export function named(entries: EntryInterface[], cart: CartInterface): unknown { return entries.reduce(name, { ...cart }); }",
		}, []string{"copy entries.reduce(name, { ...cart })"}},
		{"a new object, with a reducer that changes the entry", []string{
			"function mark(total: TotalInterface, entry: EntryInterface): TotalInterface { entry.position = 0; return { ...total }; }",
			callerDataMutationTotalling("return entries.reduce(mark, {});"),
		}, []string{"call entries.reduce(mark, {})"}},

		{"and answers with the total", answering("return total;"), nil},
		{"and answers with a copy", answering("return { ...total, [entry.status]: 1 };"), nil},
		{"and answers with what the module holds", answering("return total ? shared : total;"), nil},
		{"and keeps the total", answering("last = total; return total;"), nil},
		{"and answers with what lies in the entry, which it changes next", answering("return entry.counts;"),
			[]string{"call sales.reduce(add, {})"}},
		{"and answers with that on one way out", answering("if(last) return entry.counts; return total;"),
			[]string{"call sales.reduce(add, {})"}},
		{"and answers with nothing on one way out", answering("if(last) return undefined as never; return total;"),
			nil},

		{"by a callback that hands it to a helper", []string{
			book, callerDataMutationTotalling(
				"return entries.reduce<TotalInterface>((ledger, entry) => book(ledger, entry), {});"),
		}, nil},
		{"by such a callback, from the caller's own", []string{
			book, callerDataMutationTotalling("return entries.reduce((ledger, entry) => book(ledger, entry), kept);"),
		}, []string{"call book(ledger, entry)"}},
		{"by such a callback, which may answer with the caller's own", []string{
			book, callerDataMutationTotalling("return entries.reduce<TotalInterface>(" +
				"(ledger, entry) => { book(ledger, entry); return isNew ? ledger : kept; }, {});"),
		}, []string{"call book(ledger, entry)"}},
		{"by such a callback, whose total says so by its type", []string{
			book, callerDataMutationTotalling(
				"return entries.reduce((ledger: MutatedType<TotalInterface>, entry) => book(ledger, entry), kept);"),
		}, nil},
	})
}

// Reducers may go on through a tree with the total they were handed, by themselves or by each other, and the calls from
// outside answer for all of them, whichever is written first.
func TestReducersThatGoOnWithTheirTotal(test *testing.T) {
	test.Parallel()

	const tree = "interface TreeInterface { name: string; left: TreeInterface[]; right: TreeInterface[] }"
	const collect = "function collect(names: string[], tree: TreeInterface): string[] " +
		"{ names.push(tree.name); return tree.left.reduce(collect, names); }"
	const left = "function left(names: string[], tree: TreeInterface): string[] " +
		"{ names.push(tree.name); return tree.right.reduce(right, names); }"
	const right = "function right(others: string[], tree: TreeInterface): string[] " +
		"{ others.push(tree.name); return tree.left.reduce(left, others); }"
	named := func(reducer string, start string) string {
		return "export function named(trees: TreeInterface[], kept: string[]): unknown { return trees.reduce(" +
			reducer + ", " + start + "); }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by itself", []string{tree, collect, named("collect", "[]")}, nil},
		{"by itself, from the caller's own", []string{tree, collect, named("collect", "kept")},
			[]string{"call trees.reduce(collect, kept)"}},
		{"by itself in a loop, from the caller's own", []string{
			tree, "function gather(names: string[], tree: TreeInterface): string[] " +
				"{ names.push(tree.name); for(const next of tree.left) gather(names, next); return names; }",
			named("gather", "kept"),
		}, []string{"call trees.reduce(gather, kept)"}},
		{"by each other", []string{tree, left, right, named("left", "[]")}, nil},
		{"by each other, the other first", []string{tree, right, left, named("left", "[]")}, nil},
		{"by each other, from the caller's own", []string{tree, left, right, named("left", "kept")},
			[]string{"call trees.reduce(left, kept)"}},
		{"by each other, from the caller's own, the other first", []string{tree, right, left, named("left", "kept")},
			[]string{"call trees.reduce(left, kept)"}},
		{"by nobody but itself", []string{tree, collect}, nil},
	})
}
