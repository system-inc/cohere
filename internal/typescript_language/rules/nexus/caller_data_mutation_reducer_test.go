package nexus

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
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

// callerDataMutationReducerRow is one use of `add`, and whether its write stays quiet.
type callerDataMutationReducerRow struct {
	name    string
	lines   []string
	isQuiet bool
}

// callerDataMutationRunReducerRows runs each row's lines beside `add`.
func callerDataMutationRunReducerRows(test *testing.T, rows []callerDataMutationReducerRow) {
	test.Helper()
	written := make([]callerDataMutationRow, 0, len(rows))
	for _, row := range rows {
		want := []string{"total[entry.status]"}
		if row.isQuiet {
			want = nil
		}
		written = append(written, callerDataMutationRow{
			row.name, append([]string{callerDataMutationAdd}, row.lines...), want,
		})
	}
	callerDataMutationRunTotalRows(test, written)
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

// A `reduce` calls its reducer with what it starts from and then with whatever the reducer last answered. Where the
// start is new, all of that is, and nobody is left to be surprised.
func TestAReducerThatFillsSomethingNewIsQuiet(test *testing.T) {
	test.Parallel()

	of := func(statements string) []string { return []string{callerDataMutationTotalling(statements)} }
	callerDataMutationRunReducerRows(test, []callerDataMutationReducerRow{
		{"a new object", of("return entries.reduce(add, {});"), true},
		{"a new object, from the last entry on", of("return entries.reduceRight(add, {});"), true},
		{"a new object with a cast", of("return entries.reduce(add, {} as TotalInterface);"), true},
		{"a copy", of("return entries.reduce(add, { ...kept });"), true},
		{"a name that only the reduce reads", of("const start = {}; return entries.reduce(add, start);"), true},
		{"a name that takes the total back", of(
			"let start: TotalInterface = {}; start = entries.reduce(add, start); return [start, start];"), true},
		{"a start made on each turn of a loop", of(
			"for(const entry of entries) { const start = {}; use([entry].reduce(add, start)); } return 1;"), true},
		{"a total that is read again and again", of(
			"const totals = entries.reduce(add, {}); use(totals); use(totals); return totals;"), true},
		{"another list than the caller's", of("return Object.values({ a: entries[0]! }).reduce(add, {});"), true},
		{"two reduces", of("return [entries.reduce(add, {}), entries.slice().reduce(add, {})];"), true},
		{"a call of its own beside, with a new object", of(
			"use(add({}, entries[0]!)); return entries.reduce(add, {});"), true},
		{"what another reduce answers", of("return entries.reduce(add, entries.reduce(add, {}));"), true},
		{"a name for what another reduce answers", of(
			"const first = entries.reduce(add, {}); return entries.reduce(add, first);"), true},

		{"the caller's own", of("return entries.reduce(add, kept);"), false},
		{"the caller's own or a new one", of("return entries.reduce(add, isNew ? {} : kept);"), false},
		{"a name for the caller's own", of("const start = kept; return entries.reduce(add, start);"), false},
		{"a name that is read again beside it", of(
			"const start = {}; const totals = entries.reduce(add, start); return [start, totals];"), false},
		{"a start made outside a loop", of(
			"const start = {}; for(const entry of entries) use([entry].reduce(add, start)); return 1;"), false},
		{"one the module holds", []string{
			"const shared: TotalInterface = {};",
			callerDataMutationTotalling("return entries.reduce(add, shared);"),
		}, false},
		{"what another reduce answers of the caller's", of(
			"return entries.reduce(add, entries.reduce(add, kept));"), false},
		{"what another reduce answers of the caller's, whose reducer changes nothing", []string{
			"function pass(total: TotalInterface): TotalInterface { return total; }",
			callerDataMutationTotalling("return entries.reduce(add, entries.reduce(pass, kept));"),
		}, false},
		{"what another reduce answers, which is read again", of(
			"const first = entries.reduce(add, {}); const all = entries.reduce(add, first); return [first, all];",
		), false},
		{"what another reduce answers, whose reducer keeps it", []string{
			"let last: TotalInterface = {};",
			"function hold(total: TotalInterface): TotalInterface { last = total; return total; }",
			callerDataMutationTotalling("use(last); return entries.reduce(add, entries.reduce(hold, {}));"),
		}, false},
		{"what another reduce answers, which the module holds", []string{
			"const shared: TotalInterface = {};",
			"function give(total: TotalInterface, entry: EntryInterface): TotalInterface " +
				"{ return entry.position > 0 ? total : shared; }",
			callerDataMutationTotalling("return entries.reduce(add, entries.reduce(give, {}));"),
		}, false},
		{"a second reduce that starts from the caller's", of(
			"return [entries.reduce(add, {}), entries.reduce(add, kept)];"), false},
		{"a call of its own beside, with the caller's", of(
			"use(add(kept, entries[0]!)); return entries.reduce(add, {});"), false},
		{"nothing that is said, `undefined`", of(
			"return entries.reduce(add, undefined as unknown as TotalInterface);"), false},
		{"arguments that are spread", of(
			"const start: [TotalInterface] = [{}]; return entries.reduce(add, ...start);"), false},
	})
}

// With nothing to start from, the first total is the list's own first element.
func TestAReducerWithNothingToStartFromReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"it changes the first element", []string{
			"function join(all: EntryInterface, entry: EntryInterface): EntryInterface { all.position += entry.position; return all; }",
			callerDataMutationTotalling("return entries.reduce(join);"),
		}, []string{"all.position"}},
		{"it starts from a copy of one", []string{
			"function join(all: EntryInterface, entry: EntryInterface): EntryInterface { all.position += entry.position; return all; }",
			callerDataMutationTotalling("return entries.reduce(join, { ...entries[0]! });"),
		}, nil},
	})
}

// What anybody else may call, or may put in the place of a call, is read as it is without a reduce.
func TestAReducerThatGoesElsewhereReports(test *testing.T) {
	test.Parallel()

	const totalled = "return entries.reduce(add, {});"
	of := func(line string, statements string) []string {
		return []string{line, callerDataMutationTotalling(statements)}
	}
	callerDataMutationRunReducerRows(test, []callerDataMutationReducerRow{
		{"exported in a list", of("export { add };", totalled), false},
		{"exported as the default", of("export default add;", totalled), false},
		{"put in an object", of("export const tools = { add };", totalled), false},
		{"put in a list", of("export const tools = [add];", totalled), false},
		{"given another name", of("export const other = add;", totalled), false},
		{"handed to a function as well", of("", "use(add); "+totalled), false},
		{"handed to another method as well", of("", "use([kept].map(add as never)); "+totalled), false},
		{"handed to another method with a new object beside it", of(
			"", "use(Reflect.apply(add, {}, [kept, entries[0]!])); "+totalled), false},
		{"one of two that the reduce may run", of(
			"function none(total: TotalInterface): TotalInterface { return total; }",
			"return entries.reduce(isNew ? add : none, {});"), false},
		{"handed to a `reduce` of the project's own", of(
			"class LedgerClass { "+
				"reduce<Total>(run: (total: Total, entry: EntryInterface) => Total, start: Total): Total { use(run); return start; } }",
			"return new LedgerClass().reduce(add, {});"), false},
		{"handed to a `reduce` of a library's", of(
			"declare const listed: HostListInterface<EntryInterface>;", "return listed.reduce(add, {});"), false},
	})
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"exported where it's declared", []string{
			"export " + callerDataMutationAdd, callerDataMutationTotalling(totalled),
		}, []string{"total[entry.status]"}},
		{"kept in a `const`", []string{
			"const add = (total: TotalInterface, entry: EntryInterface): TotalInterface => " +
				"{ total[entry.status] = 1; return total; };",
			callerDataMutationTotalling(totalled),
		}, nil},
		{"kept in a `const` that is exported", []string{
			"export const add = (total: TotalInterface, entry: EntryInterface): TotalInterface => " +
				"{ total[entry.status] = 1; return total; };",
			callerDataMutationTotalling(totalled),
		}, []string{"total[entry.status]"}},
		{"handed on by nobody but itself", []string{
			"function add(total: TotalInterface, entries: EntryInterface[]): TotalInterface " +
				"{ total['a'] = 1; return [entries].reduce(add, total); }",
		}, []string{"total['a']"}},
		{"a method nobody else can call", []string{
			"export class Shelf {",
			"    #add(total: TotalInterface, entry: EntryInterface): TotalInterface { total[entry.status] = 1; return total; }",
			"    totalled(entries: EntryInterface[]): unknown { return entries.reduce(this.#add, {}); }",
			"}",
		}, nil},
		{"a method anybody can call", []string{
			"export class Shelf {",
			"    add(total: TotalInterface, entry: EntryInterface): TotalInterface { total[entry.status] = 1; return total; }",
			"    totalled(entries: EntryInterface[]): unknown { return entries.reduce(this.add, {}); }",
			"}",
		}, []string{"total[entry.status]"}},
	})
}

// Only the running total itself is new. What lies in it may be old, and what else the reducer is handed is the
// caller's.
func TestAReducerThatChangesSomethingElseReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"a list of the caller's in a new total", []string{
			"function add(total: CartInterface, entry: EntryInterface): CartInterface { total.items.push(entry); return total; }",
			"export function totalled(entries: EntryInterface[], cart: CartInterface): unknown {",
			"    return entries.reduce(add, { items: cart.items, owner: { name: '' } });",
			"}",
		}, []string{"total.items.push"}},
		{"an object one level down in a copy", []string{
			"function add(total: CartInterface, entry: EntryInterface): CartInterface { total.owner.name = entry.status; return total; }",
			"export function totalled(entries: EntryInterface[], cart: CartInterface): unknown { return entries.reduce(add, { ...cart }); }",
		}, []string{"total.owner.name"}},
		{"an element of a copied list", []string{
			"function add(all: EntryInterface[], entry: EntryInterface): EntryInterface[] { all[0]!.status = entry.status; return all; }",
			"export function totalled(entries: EntryInterface[]): unknown { return entries.reduce(add, [...entries]); }",
		}, []string{"all[0]!.status"}},
		{"a list the reducer gives a new total first", []string{
			"function add(total: CartInterface, entry: EntryInterface): CartInterface {",
			"    total.items = [...total.items];",
			"    total.items.push(entry);",
			"    return total;",
			"}",
			"export function totalled(entries: EntryInterface[], cart: CartInterface): unknown { return entries.reduce(add, { ...cart }); }",
		}, nil},
		{"the entry", []string{
			"function add(total: TotalInterface, entry: EntryInterface): TotalInterface { entry.position = 0; return { ...total }; }",
			callerDataMutationTotalling("return entries.reduce(add, {});"),
		}, []string{"entry.position"}},
		{"the list that is gone through", []string{
			"function add(total: TotalInterface, entry: EntryInterface, at: number, all: EntryInterface[]): TotalInterface {",
			"    all.pop();",
			"    return { ...total };",
			"}",
			callerDataMutationTotalling("return entries.reduce(add, {});"),
		}, []string{"all.pop"}},
		{"the list it takes everything in", []string{
			"function add(...all: [TotalInterface, EntryInterface]): TotalInterface { all.reverse(); return {}; }",
			callerDataMutationTotalling("return entries.reduce(add, {});"),
		}, []string{"all.reverse"}},
	})
}

// Each total after the first is the reducer's own last answer, so every answer has to be new, and nobody else may have
// the total.
func TestAReducerIsJudgedByWhatItAnswers(test *testing.T) {
	test.Parallel()

	// answering is a reducer that writes to its total and then runs a statement, beside a reduce that starts from {}.
	answering := func(statement string) []string {
		return []string{
			"const shared: TotalInterface = {};",
			"let last: TotalInterface = {};",
			"const all: TotalInterface[] = [];",
			"function make(): TotalInterface { return {}; }",
			"function add(total: TotalInterface, entry: EntryInterface): TotalInterface {",
			"    total[entry.status] = 1;",
			"    " + statement,
			"}",
			callerDataMutationTotalling("use([shared, last, all, make]); return entries.reduce(add, {});"),
		}
	}
	written := []string{"total[entry.status]"}
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"the total", answering("return total;"), nil},
		{"the total by another name", answering("const same = total; return same;"), nil},
		{"a copy with one more", answering("return entry.position > 0 ? total : { ...total, [entry.status]: 1 };"),
			nil},
		{"a new one on one way out", answering("if(entry.position > 0) return {}; return total;"), nil},
		{"what a function of the file makes", answering("return entry.position > 0 ? total : make();"), nil},

		{"one the module holds, on one way out", answering("if(entry.position > 0) return shared; return total;"),
			written},
		{"the total, which it also keeps", answering("last = total; return total;"), written},
		{"the total, which it also puts in a list", answering("all.push(total); return total;"), written},
		{"the total, which it also hands to somebody", answering("use(total); return total;"), written},
		{"the entry's own table", []string{
			"interface SaleInterface { counts: TotalInterface }",
			"function add(total: TotalInterface, sale: SaleInterface): TotalInterface { total['a'] = 1; return sale.counts; }",
			"export function totalled(sales: SaleInterface[]): unknown { return sales.reduce(add, {}); }",
		}, []string{"total['a']"}},
		{"one the module holds, beside a reducer that answers with its total", []string{
			"const shared: TotalInterface = {};",
			"function add(total: TotalInterface, entry: EntryInterface): TotalInterface { total[entry.status] = 1; return total; }",
			"function give(total: TotalInterface): TotalInterface { total['a'] = 1; return shared; }",
			callerDataMutationTotalling("return [entries.reduce(add, {}), entries.reduce(give, {})];"),
		}, []string{"total['a']"}},
		{"a promise of the total", []string{
			"async function add(total: TotalInterface, entry: EntryInterface): Promise<TotalInterface> {",
			"    total[entry.status] = 1;",
			"    return total;",
			"}",
			callerDataMutationTotalling("return entries.reduce<any>(add, {});"),
		}, written},
		{"nothing", []string{
			"function add(total: TotalInterface, entry: EntryInterface): void { total[entry.status] = 1; }",
			callerDataMutationTotalling("return entries.reduce(add as never, {});"),
		}, written},
	})
}

// A reducer that answers nothing leaves `undefined` for the next total. The language puts a parameter's default in its
// place, there or in a helper the total is handed on to, and here that default is the caller's.
func TestAReducerThatMayAnswerNothing(test *testing.T) {
	test.Parallel()

	// within is a function that keeps a total of its caller's, which orKept gives back for one that is missing.
	within := func(listed string, statements ...string) []string {
		return append(append([]string{
			"function made(entry: EntryInterface): TotalInterface | undefined { if(entry.position > 0) return; return {}; }",
			"export function totalled(entries: " + listed +
				"[], first: EntryInterface, kept: TotalInterface): unknown {",
			"    use(made);",
			"    function orKept(total: TotalInterface | undefined = kept): TotalInterface { return total; }",
		}, statements...), "}")
	}
	// passing is a reducer without a default, which hands its total to orKept once it has written to it.
	passing := func(takes string, gives string, statement string) string {
		return "    function add" + takes + ", entry: EntryInterface)" + gives +
			" { if(total) total[entry.status] = 1; " + statement +
			" let next: TotalInterface | undefined = total; next = orKept(next); return next; }"
	}
	// defaulting is a reducer whose total is the caller's where there is none, and which writes to it first.
	defaulting := func(statement string) string {
		return "    function add(total: TotalInterface | undefined = kept, entry: EntryInterface)" +
			": TotalInterface | undefined { total[entry.status] = 1; " + statement + " }"
	}
	const bare = "if(entry.position > 0) return;"
	const reduced = "    use(orKept); return entries.reduce(add, {});"
	written := []string{"total[entry.status]"}
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"by a bare return, and has a default", within("EntryInterface",
			defaulting(bare+" return total;"), reduced), written},
		{"by coming to its end, and has a default", within("EntryInterface",
			defaulting("if(entry.position > 0) return total;"), reduced), written},
		{"where another function answers nothing, and has a default", within("EntryInterface",
			defaulting("return made(entry);"), reduced), written},
		{"in a callback with a default", within("EntryInterface",
			"    function book(ledger: TotalInterface, entry: EntryInterface): TotalInterface { "+
				"ledger[entry.status] = 1; return ledger; }",
			"    use(orKept); return entries.reduce<TotalInterface | undefined>((total = kept, entry) => { "+
				"book(total, entry); "+bare+" return total; }, {});"), []string{"ledger[entry.status]"}},
		{"in a callback, whose helper has a default", within("EntryInterface",
			"    function fill(total: TotalInterface | undefined = kept): TotalInterface { total['a'] = 1; return total; }",
			"    use(orKept); return entries.reduce<TotalInterface | undefined>((total, entry) => { "+
				"fill(total); "+bare+" return total; }, {});"), []string{"total['a']"}},
		{"what it answers last goes to a helper with a default", within("EntryInterface",
			"    function add(total: TotalInterface | undefined, entry: EntryInterface): TotalInterface | undefined { "+
				bare+" return total; }",
			"    function fill(total: TotalInterface | undefined = kept): TotalInterface { total['a'] = 1; return total; }",
			"    use(orKept); return fill(entries.reduce(add, {}));"), []string{"total['a']"}},

		{"only a call of its own may hand it nothing, and it has a default", within("EntryInterface",
			"    function add(total: TotalInterface = kept, entry: EntryInterface): TotalInterface { "+
				"total[entry.status] = 1; return total; }",
			"    use(add(made(first), first));", reduced), written},
		{"never, and it has a default all the same", within("EntryInterface",
			"    function add(total: TotalInterface = kept, entry: EntryInterface): TotalInterface { "+
				"total[entry.status] = 1; return total; }", reduced), written},
		{"only a call of its own may hand it nothing", within("EntryInterface",
			passing("(total: TotalInterface | undefined", ": TotalInterface", ""),
			"    use(add(made(first), first));", reduced), written},
		{"only a call of its own may hand it nothing, by a type left open", within("EntryInterface",
			passing("<Total extends TotalInterface | undefined>(total: Total", ": TotalInterface", ""),
			"    use(add(made(first), first));", reduced), written},
		{"in a list of anything", within("any",
			passing("(total: TotalInterface", ": TotalInterface | undefined", bare), reduced), written},
		{"in a list of anything, and its answer may be anything", within("any",
			passing("(total: TotalInterface", ": any", bare), reduced), written},
		{"only the start may be missing, in a list of anything", within("any",
			passing("(total: TotalInterface", ": TotalInterface", ""),
			"    return entries.reduce(add, made(first));"), written},

		{"never, and a helper it hands its total to is handed nothing by another call", within("EntryInterface",
			"    function fill(total: TotalInterface | undefined = kept): TotalInterface { total['a'] = 1; return total; }",
			"    function add(total: TotalInterface, entry: EntryInterface): TotalInterface { fill(total); return total; }",
			"    use(fill(made(first)));", reduced), []string{"total['a']"}},
		{"never, in a list of anything", within("any",
			passing("(total: TotalInterface", ": TotalInterface", ""), reduced), nil},
		{"never, where a switch has a case for each kind", []string{
			"interface MoveInterface { kind: 'Up' | 'Down' }",
			"function add(total: TotalInterface, move: MoveInterface): TotalInterface {",
			"    switch(move.kind) { case 'Up': total['a'] = 1; return total; case 'Down': return total; }",
			"}",
			"export function moved(moves: MoveInterface[]): unknown { return moves.reduce(add, {}); }",
		}, nil},
	})
}

// callerDataMutationRunStrictness runs a file in a project that is strict, or one that isn't.
func callerDataMutationRunStrictness(test *testing.T, source string, isStrict bool) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, CorrectnessNoCallerDataMutation,
		map[string]string{"Case.ts": source}, "Case.ts",
		func(directory string) {
			configuration := []byte(implicitReturnConfiguration(false, isStrict))
			failure := os.WriteFile(filepath.Join(directory, "tsconfig.json"), configuration, 0o644)
			if failure != nil {
				test.Fatal(failure)
			}
		})
}

// Without strict null checks no type says that a reducer may answer nothing, so it's read as it is without a reduce.
func TestAReducerWithoutStrictNullChecksReports(test *testing.T) {
	test.Parallel()

	const source = "interface TotalInterface { [name: string]: number }\n" +
		"function add(total: TotalInterface, name: string): TotalInterface { total[name] = 1; return total; }\n" +
		"export function totalled(names: string[]): TotalInterface { return names.reduce(add, {}); }\n"
	rule_testing.ExpectClean(test, callerDataMutationRunStrictness(test, source, true))
	loose := callerDataMutationRunStrictness(test, source, false)
	rule_testing.ExpectFindings(test, loose, correctnessNoCallerDataMutationId)
}

// A helper with a default is judged by what its calls hand over there, whose types say nothing of a missing value.
func TestAHelperWithADefaultWithoutStrictNullChecks(test *testing.T) {
	test.Parallel()

	const source = "const shared: number[] = [1];\n" +
		"function turn(items: number[] = shared): number[] { items.reverse(); return items; }\n" +
		"export const turned = [shared.length, turn([2])];\n"
	rule_testing.ExpectClean(test, callerDataMutationRunStrictness(test, source, true))
	rule_testing.ExpectClean(test, callerDataMutationRunStrictness(test, source, false))
}

// A value that a reduce starts from is followed into its reducer, so a reducer may go on through a tree with the total
// it was handed. What the reduce gives back may be that value.
func TestATotalThatAnotherReduceStartsFrom(test *testing.T) {
	test.Parallel()

	// folded is a tree and a reducer that goes on through it by a statement, beside a function that starts from start.
	folded := func(statement string, start string) []string {
		return []string{
			"interface TreeInterface { name: string; children: TreeInterface[] }",
			"let last: string[] = [];",
			"function put(others: string[], tree: TreeInterface): string[] { return [...others, tree.name]; }",
			"function hold(others: string[], tree: TreeInterface): string[] { last = others; return others; }",
			"function collect(names: string[], tree: TreeInterface): string[] {",
			"    names.push(tree.name);",
			"    " + statement,
			"}",
			"export function named(trees: TreeInterface[], kept: string[]): unknown { " +
				"use([last, put, hold]); return trees.reduce(collect, " + start + "); }",
		}
	}
	written := []string{"names.push"}
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"by itself", folded("return tree.children.reduce(collect, names);", "[]"), nil},
		{"by itself, for what it does alone", folded("tree.children.reduce(collect, names); return names;", "[]"), nil},
		{"by another that only reads it", folded("return tree.children.reduce(put, names);", "[]"), nil},
		{"by one written in the call", folded(
			"return tree.children.reduce((all, child) => collect(all, child), names);", "[]"), nil},

		{"by itself, from the caller's own", folded("return tree.children.reduce(collect, names);", "kept"), written},
		{"by one that keeps it", folded("tree.children.reduce(hold, names); return names;", "[]"), written},
		{"by one written in the call that keeps it", folded(
			"tree.children.reduce((all, child) => { last = all; return all; }, names); return names;", "[]"), written},
		{"which is kept once it's given back", folded(
			"last = tree.children.reduce(put, names); return names;", "[]"), written},
		// Only the last of the promises is awaited, so the others may go on after the call.
		{"by an asynchronous one that is awaited", []string{
			"interface TreeInterface { name: string; children: TreeInterface[] }",
			"async function collect(names: string[], tree: TreeInterface): Promise<string[]> {",
			"    names.push(tree.name);",
			"    await tree.children.reduce<any>(async (all: string[], child: TreeInterface) => { all.push(child.name); return all; }, names);",
			"    return names;",
			"}",
			"export function named(tree: TreeInterface): unknown { return collect([], tree); }",
		}, written},
	})
}

// Two reducers may each start the other from the total they were handed. The question about either comes back to
// itself, and the calls from outside answer it, whichever is written first.
func TestReducersThatStartEachOther(test *testing.T) {
	test.Parallel()

	const tree = "interface TreeInterface { name: string; left: TreeInterface[]; right: TreeInterface[] }"
	const left = "function left(names: string[], tree: TreeInterface): string[] " +
		"{ names.push(tree.name); return tree.right.reduce(right, names); }"
	const right = "function right(others: string[], tree: TreeInterface): string[] " +
		"{ others.push(tree.name); return tree.left.reduce(left, others); }"
	const made = "export function named(trees: TreeInterface[]): unknown { return trees.reduce(left, []); }"
	const handed = "export function named(trees: TreeInterface[], kept: string[]): unknown { return trees.reduce(left, kept); }"
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"from a new list", []string{tree, left, right, made}, nil},
		{"from a new list, the other first", []string{tree, right, left, made}, nil},
		{"from the caller's list", []string{tree, left, right, handed}, []string{"names.push", "others.push"}},
		{"from the caller's list, the other first", []string{tree, right, left, handed},
			[]string{"others.push", "names.push"}},
		{"by a call one way and a reduce the other", []string{
			tree,
			"function left(names: string[], tree: TreeInterface): string[] " +
				"{ names.push(tree.name); tree.right.reduce(right, names); return right(names, tree); }",
			"function right(others: string[], tree: TreeInterface): string[] { return tree.left.reduce(left, others); }",
			"export function named(trees: TreeInterface[]): unknown { " +
				"const all: string[] = []; use(left(all, trees[0]!)); return trees.reduce(right, []); }",
		}, nil},
	})
}

// A function that makes the reducer is read as it is without a reduce: the reducer inside it has no name to be seen by.
func TestAFunctionThatMakesAReducerReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"handed to a reduce with a new start", []string{
			"function adding(by: number) {",
			"    return (total: TotalInterface, entry: EntryInterface): TotalInterface => { total[entry.status] = by; return total; };",
			"}",
			callerDataMutationTotalling("return entries.reduce(adding(2), {});"),
		}, []string{"total[entry.status]"}},
	})
}

// A reducer that hands its running total on to a helper hands on something new where its start is.
func TestAHelperHandedARunningTotal(test *testing.T) {
	test.Parallel()

	const book = "function book(ledger: TotalInterface, entry: EntryInterface): TotalInterface " +
		"{ ledger[entry.status] = 1; return ledger; }"
	const fill = "function fill(ledger: TotalInterface, entry: EntryInterface): void { ledger[entry.status] = 1; }"
	const written = "ledger[entry.status]"
	// booking and filling are reducers with a name that hand their total on to each.
	const booking = "function add(total: TotalInterface, entry: EntryInterface): TotalInterface " +
		"{ return book(total, entry); }"
	const filling = "function add(total: TotalInterface, entry: EntryInterface): TotalInterface " +
		"{ fill(total, entry); return total; }"
	callerDataMutationRunTotalRows(test, []callerDataMutationRow{
		{"by a callback, which answers with the helper's answer", []string{
			book, callerDataMutationTotalling(
				"return entries.reduce<TotalInterface>((ledger, entry) => book(ledger, entry), {});"),
		}, nil},
		{"by a callback in braces", []string{
			book, callerDataMutationTotalling(
				"return entries.reduce<TotalInterface>((ledger, entry) => { return book(ledger, entry); }, {});"),
		}, nil},
		{"by a callback that answers with the total", []string{
			book, callerDataMutationTotalling(
				"return entries.reduce<TotalInterface>((ledger, entry) => { book(ledger, entry); return ledger; }, {});"),
		}, nil},
		{"by a callback, from a name that only the reduce reads", []string{
			book, callerDataMutationTotalling("const start: TotalInterface = {}; " +
				"return entries.reduce((ledger, entry) => book(ledger, entry), start);"),
		}, nil},
		{"by a reducer with a name", []string{
			book, booking,
			callerDataMutationTotalling("return entries.reduce(add, {});"),
		}, nil},
		{"by a reducer with a name, to a helper that gives nothing back", []string{
			fill, filling,
			callerDataMutationTotalling("return entries.reduce(add, {});"),
		}, nil},
		{"by a callback, to a helper that gives nothing back", []string{
			fill, callerDataMutationTotalling(
				"return entries.reduce<TotalInterface>((ledger, entry) => { fill(ledger, entry); return ledger; }, {});"),
		}, nil},

		{"by a callback, from the caller's own", []string{
			book, callerDataMutationTotalling("return entries.reduce((ledger, entry) => book(ledger, entry), kept);"),
		}, []string{written}},
		{"by a callback, from the first element", []string{
			"function join(all: EntryInterface, entry: EntryInterface): EntryInterface { all.position += entry.position; return all; }",
			callerDataMutationTotalling("return entries.reduce((all, entry) => join(all, entry));"),
		}, []string{"all.position"}},
		{"by a callback that keeps the total", []string{
			book, "let last: TotalInterface = {};",
			callerDataMutationTotalling("use(last); return entries.reduce<TotalInterface>(" +
				"(ledger, entry) => { last = ledger; return book(ledger, entry); }, {});"),
		}, []string{written}},
		{"by a callback that answers with something else", []string{
			book, callerDataMutationTotalling("return entries.reduce<TotalInterface>(" +
				"(ledger, entry) => { book(ledger, entry); return isNew ? ledger : kept; }, {});"),
		}, []string{written}},
		{"by a callback that gives its total another value", []string{
			book, callerDataMutationTotalling("return entries.reduce<TotalInterface>(" +
				"(ledger, entry) => { if(isNew) ledger = kept; return book(ledger, entry); }, {});"),
		}, []string{written}},
		{"by a callback of a `reduce` of a library's", []string{
			book, "declare const listed: HostListInterface<EntryInterface>;",
			callerDataMutationTotalling(
				"return listed.reduce<TotalInterface>((ledger, entry) => book(ledger, entry), {});"),
		}, []string{written}},
		{"by a callback of another method", []string{
			book, callerDataMutationTotalling("return [kept].map((ledger) => book(ledger, entries[0]!));"),
		}, []string{written}},
		{"by a callback of another method, with a new object beside it", []string{
			book, callerDataMutationTotalling(
				"return Reflect.apply((ledger: TotalInterface) => book(ledger, entries[0]!), {}, [kept]);"),
		}, []string{written}},
		{"by a reducer with a name, from the caller's own", []string{
			book, booking,
			callerDataMutationTotalling("return entries.reduce(add, kept);"),
		}, []string{written}},
		{"by a reducer with a name, to a helper that gives nothing back, from the caller's own", []string{
			fill, filling,
			callerDataMutationTotalling("return entries.reduce(add, kept);"),
		}, []string{"call fill(total, entry)"}},
		{"the entry beside it", []string{
			"function mark(ledger: TotalInterface, entry: EntryInterface): TotalInterface { entry.position = 0; return ledger; }",
			callerDataMutationTotalling(
				"return entries.reduce<TotalInterface>((ledger, entry) => mark(ledger, entry), {});"),
		}, []string{"entry.position"}},
		{"the entry beside it, by a reducer with a name", []string{
			"function mark(ledger: TotalInterface, entry: EntryInterface): TotalInterface { entry.position = 0; return ledger; }",
			"function add(total: TotalInterface, entry: EntryInterface): TotalInterface { mark(total, entry); return { ...total }; }",
			callerDataMutationTotalling("return entries.reduce(add, {});"),
		}, []string{"entry.position"}},
	})
}
