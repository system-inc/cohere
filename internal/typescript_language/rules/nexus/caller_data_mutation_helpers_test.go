package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationRow is a subject's lines and the text each finding covers in source order, a call that hands on its
// caller's data named with `call ` before it.
type callerDataMutationRow struct {
	name  string
	lines []string
	want  []string
}

// callerDataMutationRunRows runs each row, its lines as they are written, after the shapes every row can use.
func callerDataMutationRunRows(test *testing.T, rows []callerDataMutationRow) {
	test.Helper()
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test,
				correctnessNoCallerDataMutationHelperSource(append([]string{
					"interface CartInterface { items: EntryInterface[]; owner: { name: string } }",
				}, row.lines...)...))
			correctnessNoCallerDataMutationExpect(test, result, row.want...)
			if len(row.want) == 0 {
				rule_testing.ExpectClean(test, result)
			}
		})
	}
}

// A function that gives nothing back and only changes what it was handed is quiet, whatever it works out on the way.
// Each row changes its parameter, which the note it's counted under proves, so a row is never silent for want of a
// write.
func TestAHelperThatOnlyChangesWhatItWasHandedIsQuiet(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name   string
		lines  []string
		writes int
	}{
		{"it finds a line, changes it, or adds one", []string{
			"export function addItem(cart: CartInterface, item: EntryInterface): void {",
			"    const existing = cart.items.find((entry) => entry.status === item.status);",
			"    if(existing) { existing.position += 1; return; }",
			"    cart.items.push({ ...item });",
			"}",
		}, 2},
		{"it gives a promise of nothing, and waits for one it was handed", []string{
			"export async function settle(entry: EntryInterface, ready: Promise<void>): Promise<void> {",
			"    await ready;",
			"    entry.status = 'done';",
			"}",
		}, 1},
		{"its return type is worked out, and one way out gives a promise", []string{
			"const wait = (entry: EntryInterface, ready: Promise<void>) => {",
			"    entry.status = 'done';",
			"    if(entry.child) return ready;",
			"    return;",
			"};",
		}, 1},
		{"it throws, and reads a table of the module's", []string{
			"const limits: Record<string, number> = { a: 1 };",
			"export function clamp(entry: EntryInterface): void {",
			"    if(entry.position < 0) throw new RangeError('below the first');",
			"    entry.position = Math.min(entry.position, limits[entry.status] ?? 1);",
			"}",
		}, 1},
		{"it counts into a Map", []string{
			"export function count(names: string[], tally: Map<string, number>): void {",
			"    for(const name of new Set(names)) tally.set(name, (tally.get(name) ?? 0) + 1);",
			"}",
		}, 1},
		{"it keeps a set of its own on the way", []string{
			"export function rank(entries: EntryInterface[]): void {",
			"    const seen = new Set<string>();",
			"    for(const entry of entries) { if(seen.has(entry.status)) entry.position = 0; seen.add(entry.status); }",
			"}",
		}, 1},
		{"it changes elements through callbacks and sorts what it was handed", []string{
			"function byPosition(first: EntryInterface, second: EntryInterface): number { return first.position - second.position; }",
			"export function order(entries: EntryInterface[]): void {",
			"    entries.forEach((entry) => { entry.status = entry.status.trim(); });",
			"    entries.sort(byPosition);",
			"}",
		}, 1},
		{"it makes what it didn't find", []string{
			"export function bump(entries: EntryInterface[], status: string): void {",
			"    let line = entries.find((entry) => entry.status === status);",
			"    if(!line) { line = { status, position: 0 }; entries.push(line); }",
			"    line.position++;",
			"}",
		}, 1},
		{"it asks a function of the file that only works something out", []string{
			"function next(position: number): number { return position + 1; }",
			"export function step(entry: EntryInterface): void { entry.position = next(entry.position); }",
		}, 1},
		{"it calls itself", []string{
			"export function settle(entry: EntryInterface): void {",
			"    entry.status = 'done';",
			"    if(entry.child) settle(entry.child);",
			"}",
		}, 1},
		{"it goes through a record's entries and empties a list", []string{
			"export function move(from: Record<string, EntryInterface>, into: EntryInterface[]): void {",
			"    into.length = 0;",
			"    for(const [key, entry] of Object.entries(from)) { entry.status = key; into.push(entry); }",
			"}",
		}, 1},
		{"it hands its own data to a helper inside it", []string{
			"export function settleAll(entries: EntryInterface[]): void {",
			"    const settle = (entry: EntryInterface): void => { entry.status = 'done'; };",
			"    for(const entry of entries) settle(entry);",
			"}",
		}, 1},
		{"a function inside it is handed the list, and reads what's around it", []string{
			"export function wrap(words: string[], lines: string[]): void {",
			"    let current = '';",
			"    const flush = (into: string[]) => { into.push(current); };",
			"    for(const word of words) { if(current.length > 9) { flush(lines); current = ''; } current += word; }",
			"    flush(lines);",
			"}",
		}, 1},
		{"it is a method", []string{
			"export class Shelf { settle(entry: EntryInterface): void { entry.status = 'done'; } }",
		}, 1},
		{"its own default is new each time", []string{
			"export function add(entry: EntryInterface, entries: EntryInterface[] = []): void { entries.push(entry); }",
		}, 1},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test,
				correctnessNoCallerDataMutationHelperSource(append([]string{
					"interface CartInterface { items: EntryInterface[]; owner: { name: string } }",
				}, row.lines...)...))
			rule_testing.ExpectClean(test, result)
			counted := 0
			for note, count := range result.Notes {
				if strings.HasPrefix(note, "helper ") {
					counted += count
				}
			}
			if counted != row.writes {
				test.Errorf("want %d writes counted under a helper, got notes %v", row.writes, result.Notes)
			}
		})
	}
}

// An exported function that also does something more may be there for that, so its change is reported where it stands.
// Each row puts one line, or one parameter, into one that is quiet without it, which the first row is.
func TestAHelperThatDoesSomethingMoreReports(test *testing.T) {
	test.Parallel()

	declared := []string{
		"interface GaugeSourceInterface { level: number }",
		"class GaugeClass implements GaugeSourceInterface {",
		"    #level = 0;",
		"    get total(): number { return this.#level; }",
		"    get level(): number { return this.#level; }",
		"    set level(next: number) { this.#level = next; }",
		"}",
		"class ReceiptClass { constructor(entry: EntryInterface) { use(entry); } }",
		"const shared: EntryInterface = { status: '', position: 0 };",
		"const cache = new Map<string, EntryInterface>();",
		"const registry: EntryInterface[] = [];",
		"const counts: Record<string, number> = {};",
		"let lastStatus = '';",
		"function show(name: string): void { use(name); }",
		"function log(entry: EntryInterface): void { show(entry.status); }",
		"function bump(entry: EntryInterface): void { entry.position++; }",
		"function pick(): EntryInterface { return shared; }",
		"function passOn(entry: EntryInterface): void { bump(entry); }",
		"function countOf(table: Record<string, number>, name: string): number { return table[name] ?? 0; }",
		"class LineClass { label = ''; constructor(readonly entry: EntryInterface) { this.label = entry.status; } }",
		"class NamedLineClass extends LineClass {}",
		"class ShownClass { shown = show('a'); }",
		"class ClearedClass { constructor(entry: EntryInterface) { entry.position = 0; } }",
		"class BlankError extends RangeError {}",
		"class EntryError extends Error {",
		"    constructor(readonly entry: EntryInterface) { super(`no ${entry.status}`); this.name = 'EntryError'; }",
		"}",
		"class ShownError extends Error { constructor(name: string) { super(name); use(name); } }",
		"class CountedError extends Error { constructor(name: string) { super(name); counts[name] = 1; } }",
		"class NamedEntryError extends EntryError {}",
		"class NamesClass extends Set<string> {}",
		"declare class HostError extends Error { report(): void }",
		"class LateError extends HostError {}",
	}
	for _, row := range []struct {
		name       string
		parameters string
		line       string
		// quiet says the row's line is nothing more, so the helper stays quiet.
		quiet bool
	}{
		{"nothing more", "entry: EntryInterface", "", true},
		{"a function declared somewhere else", "entry: EntryInterface", "use(entry);", false},
		{"a function it was handed", "entry: EntryInterface, run: () => void", "run();", false},
		{"a method reached by brackets", "entry: EntryInterface, names: string[]", "names['includes']('a');", false},
		{"an iterator's next step", "entry: EntryInterface, steps: Iterator<string>", "steps.next();", false},
		{"a promise-like's `then`", "entry: EntryInterface, later: PromiseLike<number>", "later.then(() => 1);", false},
		{"a function of the file that calls one of those", "entry: EntryInterface", "log(entry);", false},
		{"a function of the file, handed on to run", "entry: EntryInterface, names: string[]",
			"names.forEach(show);", false},
		{"a function it was handed, handed on to run",
			"entry: EntryInterface, names: string[], label: (name: string) => string", "names.map(label);", false},
		{"a callback that calls one of those", "entry: EntryInterface, names: string[]",
			"names.forEach((name) => { use(name); });", false},
		{"a function of the language's, handed on to run", "entry: EntryInterface, names: string[]",
			"names.map(String);", true},
		{"an `any` handed on to run", "entry: EntryInterface, names: string[], order: any",
			"names.sort(order);", false},
		{"an `any` handed on as a value", "entry: EntryInterface, names: string[], name: any",
			"names.push(name);", true},
		{"a class whose constructor calls one of those", "entry: EntryInterface", "new ReceiptClass(entry);", false},
		{"a class one of whose properties does", "entry: EntryInterface", "new ShownClass();", false},
		{"a class that extends another", "entry: EntryInterface", "new NamedLineClass(entry);", false},
		{"an error of the file's", "entry: EntryInterface",
			"if(entry.position < 0) throw new EntryError(entry);", true},
		{"an error of the file's with nothing of its own", "entry: EntryInterface",
			"if(entry.position < 0) throw new BlankError('below the first');", true},
		{"an error of the file's that shows something", "entry: EntryInterface",
			"if(entry.position < 0) throw new ShownError(entry.status);", false},
		{"an error of the file's that counts itself", "entry: EntryInterface",
			"if(entry.position < 0) throw new CountedError(entry.status);", false},
		{"an error that extends another of the file's", "entry: EntryInterface",
			"if(entry.position < 0) throw new NamedEntryError(entry);", false},
		{"an error that extends one declared somewhere else", "entry: EntryInterface",
			"if(entry.position < 0) throw new LateError('late');", false},
		{"a class that extends one of the language's that is no error", "entry: EntryInterface",
			"new NamesClass();", false},
		{"a class that only keeps what it's handed", "entry: EntryInterface", "new LineClass(entry);", true},
		{"a class that changes a value of the module's", "entry: EntryInterface", "new ClearedClass(shared);", false},
		{"a class that changes its own data", "entry: EntryInterface", "new ClearedClass(entry);", true},
		{"a class written inside", "entry: EntryInterface", "class Inner { name = ''; }", false},
		{"a module loaded", "entry: EntryInterface", "import('./Markers');", false},
		{"a tagged template", "entry: EntryInterface", "String.raw`a`;", false},
		{"`using`", "entry: EntryInterface, open: { close(): void }", "using door = open;", false},
		{"a getter read", "entry: EntryInterface, gauge: GaugeClass",
			"entry.child = { status: '', position: gauge.total };", false},
		{"a getter read by a pattern", "entry: EntryInterface, gauge: GaugeClass", "const { total } = gauge;", false},
		{"a plain property read by a pattern", "entry: EntryInterface", "const { status } = entry;", true},
		{"a setter written", "entry: EntryInterface, gauge: GaugeClass", "gauge.level = 1;", false},
		{"a loop over a sequence made as it goes", "entry: EntryInterface, source: Iterable<string>",
			"for(const name of source) { entry.position += name.length; }", false},
		{"a spread of one", "entry: EntryInterface, source: Iterable<string>", "const names = [...source];", false},
		{"a collection made from one", "entry: EntryInterface, source: Iterable<string>", "new Set(source);", false},
		{"a loop over a Map", "entry: EntryInterface, names: Map<string, number>",
			"for(const [name] of names) { entry.position += name.length; }", true},

		{"a variable of the module's written", "entry: EntryInterface", "lastStatus = entry.status;", false},
		{"one written by a pattern", "entry: EntryInterface, names: [string]", "[lastStatus] = names;", false},
		{"a Map of the module's", "entry: EntryInterface", "cache.set('a', entry);", false},
		{"what a Map of the module's holds", "entry: EntryInterface",
			"const held = cache.get('a'); if(held) held.position++;", false},
		{"a value of the module's through a list made here", "entry: EntryInterface",
			"const all = [shared]; all[0]!.position++;", false},
		{"a value of the module's through a copy's inside", "entry: EntryInterface",
			"const copy = { ...shared }; copy.child!.position++;", false},
		{"a value of the module's beside a number of its own", "entry: EntryInterface",
			"const held = shared; const both = [held.position, held]; (both[1] as EntryInterface).position++;", false},
		{"a variable that also holds one of the module's", "entry: EntryInterface",
			"let held = entry; held = shared; held.position++;", false},
		{"an element of a list of the module's, in a callback", "entry: EntryInterface",
			"registry.forEach((each) => { each.position++; });", false},
		{"what a function of the file gives back", "entry: EntryInterface", "pick().position++;", false},
		{"a key of a record of the module's deleted", "entry: EntryInterface", "delete counts['a'];", false},
		{"a value of the module's handed to another helper", "entry: EntryInterface", "bump(shared);", false},
		{"its own data handed to another helper", "entry: EntryInterface", "bump(entry);", true},
		{"a value of the module's handed to one that hands it to a helper", "entry: EntryInterface",
			"passOn(shared);", false},
		{"a table of the module's handed to a function that only reads it", "entry: EntryInterface",
			"entry.position = countOf(counts, entry.status);", true},
		{"a table of the module's a reduce starts from", "entry: EntryInterface, names: string[]",
			"names.reduce((total, name) => { total[name] = 1; return total; }, counts);", false},
		{"a new table a reduce starts from", "entry: EntryInterface, names: string[]",
			"names.reduce<Record<string, number>>((total, name) => { total[name] = 1; return total; }, {});", true},
		{"a parameter whose default is the module's", "entry: EntryInterface = shared", "", false},
		{"a property of a host's own object", "entry: EntryInterface, context: CanvasContextInterface",
			"context.fillStyle = 'red';", false},
		{"a property a host declares", "entry: EntryInterface, element: HostElementInterface",
			"element.style.color = 'red';", false},
		{"a list a host declares", "entry: EntryInterface, element: HostElementInterface",
			"element.classNames.push('open');", false},
		{"a value typed `any`", "entry: EntryInterface, loose: any", "loose.title = 'a';", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
				strings.Join(declared, "\n"),
				"export function settle("+row.parameters+"): void {",
				"    entry.status = 'done';",
				"    "+row.line,
				"}",
			))
			text := result.SourceFile.Text()
			reported := false
			for _, diagnostic := range result.Diagnostics {
				covered := text[diagnostic.Range.Pos():diagnostic.Range.End()]
				reported = reported ||
					covered == "entry.status" && diagnostic.Message.Id == correctnessNoCallerDataMutationId
			}
			if reported == row.quiet {
				test.Errorf("the write to entry.status is reported: %t, want %t", reported, !row.quiet)
			}
		})
	}
}

// Each shape of a function that others can call and that isn't there for its change alone, by what it is rather than by
// what it does: it gives an answer, an asynchronous loop waits on somebody's sequence, or its `this` is written.
func TestAFunctionThatIsNoHelperReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"it gives an answer", []string{
			"export function settle(entry: EntryInterface): boolean { entry.status = 'done'; return true; }",
		}, []string{"entry.status"}},
		{"it gives a promise of an answer", []string{
			"export async function settle(entry: EntryInterface): Promise<number> { entry.status = 'done'; return 1; }",
		}, []string{"entry.status"}},
		{"it gives an answer on one way out", []string{
			"export function settle(entry: EntryInterface): string | undefined {",
			"    entry.status = 'done';",
			"    return entry.child?.status;",
			"}",
		}, []string{"entry.status"}},
		{"it asserts what a value is", []string{
			"export function check(entry: EntryInterface): asserts entry is EntryInterface & { child: EntryInterface } {",
			"    entry.position = Math.ceil(entry.position);",
			"    if(!entry.child) throw new RangeError('no child');",
			"}",
		}, []string{"entry.position"}},
		{"it asserts that a value holds", []string{
			"export function check(entry: EntryInterface, isReady: boolean): asserts isReady {",
			"    entry.position = Math.ceil(entry.position);",
			"    if(!isReady) throw new RangeError('not ready');",
			"}",
		}, []string{"entry.position"}},
		{"it waits on a sequence", []string{
			"export async function settle(entry: EntryInterface, source: AsyncIterable<string>): Promise<void> {",
			"    for await(const name of source) entry.status = name;",
			"}",
		}, []string{"entry.status"}},
		{"it waits in a loop, for one thing at a time", []string{
			"export async function settle(entry: EntryInterface, names: Promise<string>[]): Promise<void> {",
			"    for await(const name of names) entry.status = name;",
			"}",
		}, []string{"entry.status"}},
		{"it stands in another and changes what's around it", []string{
			"export function wrap(words: string[], lines: string[], others: string[]): void {",
			"    let current = '';",
			"    const flush = () => { lines.push(current); };",
			"    const flushInto = (into: string[]) => { into.push(current); current = ''; };",
			"    for(const word of words) { current += word; flush(); flushInto(others); }",
			"}",
		}, []string{"lines.push", "call flushInto(others)"}},
		{"it writes its own object as well", []string{
			"export class Shelf {",
			"    count = 0;",
			"    settle(entry: EntryInterface): void { entry.status = 'done'; this.count++; }",
			"}",
		}, []string{"entry.status"}},
		{"it is a constructor", []string{
			"export class Shelf { constructor(entry: EntryInterface) { entry.status = 'done'; } }",
		}, []string{"entry.status"}},
		{"it is a setter", []string{
			"export class Shelf { set first(entry: EntryInterface) { entry.status = 'done'; } }",
		}, []string{"entry.status"}},
		{"it is decorated, which can put another function in its place", []string{
			"declare function Audited(method: unknown, context: unknown): any;",
			"export class Shelf { @Audited settle(entry: EntryInterface): void { entry.status = 'done'; } }",
		}, []string{"entry.status"}},
		{"it is kept in a `let`", []string{
			"let settle = (entry: EntryInterface): void => { entry.status = 'done'; };",
		}, []string{"entry.status"}},
	})
}

// A helper another file can import is quiet however its export is spelled. One handed on as a value is called where
// nothing shows whose data it gets, so its write stays reported however that is spelled.
func TestAHelperHandedOnReportsAndAnExportedOneDoesNot(test *testing.T) {
	test.Parallel()

	const strip = "function strip(entry: EntryInterface): void { entry.status = ''; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"exported where it's declared", []string{"export " + strip}, nil},
		{"exported in a list", []string{strip, "export { strip };"}, nil},
		{"exported in a list under another name", []string{strip, "export { strip as clean };"}, nil},
		{"exported as the default", []string{strip, "export default strip;"}, nil},
		{"exported where it's declared, as an arrow", []string{
			"export const strip = (entry: EntryInterface): void => { entry.status = ''; };",
		}, nil},

		{"handed on in an object", []string{strip, "export const tools = { strip };"}, []string{"entry.status"}},
		{"handed on in an object under another name", []string{strip, "export const tools = { clean: strip };"},
			[]string{"entry.status"}},
		{"written in an object", []string{
			"export const tools = { strip(entry: EntryInterface): void { entry.status = ''; } };",
		}, []string{"entry.status"}},
		{"given another name", []string{strip, "export const clean = strip;"}, []string{"entry.status"}},
		{"handed to a method that runs it", []string{
			strip,
			"export function toPublic(entries: EntryInterface[]): EntryInterface[] { entries.forEach(strip); return entries; }",
		}, []string{"call entries.forEach(strip)"}},
		{"run through a method of its own", []string{
			strip,
			"export function toPublic(entry: EntryInterface): EntryInterface { strip.call(null, entry); return entry; }",
		}, []string{"entry.status"}},
	})
}

// A call that hands a helper its own caller's data makes the change itself, and is judged as the write would be: left
// to the next call in a helper, and reported in anything else, at the first call that is.
func TestACallThatHandsOnTheCallersDataReports(test *testing.T) {
	test.Parallel()

	const strip = "function strip(entry: EntryInterface): void { entry.status = ''; }"
	const settleAll = "function settleAll(entries: EntryInterface[]): void { for(const entry of entries) entry.status = ''; }"
	const flip = "function flip(entries: EntryInterface[]): void { entries.reverse(); }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"straight on", []string{
			strip,
			"export function toPublic(entry: EntryInterface): EntryInterface { strip(entry); return entry; }",
		}, []string{"call strip(entry)"}},
		{"in a function that prints", []string{
			flip,
			"export function print(entries: EntryInterface[]): void { flip(entries); use(entries); }",
		}, []string{"call flip(entries)"}},
		{"through two helpers, at the first call that isn't in one", []string{
			strip,
			"function clean(entry: EntryInterface): void { strip(entry); entry.position = 0; }",
			"export function toPublic(entry: EntryInterface): EntryInterface { clean(entry); return entry; }",
		}, []string{"call clean(entry)"}},
		{"through a helper that only calls another", []string{
			strip,
			"function clean(entry: EntryInterface): void { strip(entry); }",
			"export function toPublic(entry: EntryInterface): EntryInterface { clean(entry); return entry; }",
		}, []string{"call clean(entry)"}},
		{"into a recursion", []string{
			"function settle(entry: EntryInterface): void { entry.status = ''; if(entry.child) settle(entry.child); }",
			"export function toPublic(entry: EntryInterface): EntryInterface { settle(entry); return entry; }",
		}, []string{"call settle(entry)"}},
		{"into a walk down a tree, whose own call is one deeper each time", []string{
			"interface TreeInterface { name: string; children: TreeInterface[] }",
			"function clear(tree: TreeInterface): void { tree.name = ''; for(const child of tree.children) clear(child); }",
			"export function cleared(tree: TreeInterface): TreeInterface { clear(tree); return tree; }",
		}, []string{"call clear(tree)"}},
		{"to an arrow", []string{
			"const strip = (entry: EntryInterface): void => { entry.status = ''; };",
			"export const toPublic = (entry: EntryInterface): EntryInterface => { strip(entry); return entry; };",
		}, []string{"call strip(entry)"}},
		{"to a method, private or not", []string{
			"export class Shelf {",
			"    #strip(entry: EntryInterface): void { entry.status = ''; }",
			"    clear(entry: EntryInterface): void { entry.position = 0; }",
			"    toPublic(entry: EntryInterface, other: EntryInterface): number { this.#strip(entry); this.clear(other); return 1; }",
			"}",
		}, []string{"call this.#strip(entry)", "call this.clear(other)"}},
		{"to an exported helper", []string{
			"export " + strip,
			"export function toPublic(entry: EntryInterface): EntryInterface { strip(entry); return entry; }",
		}, []string{"call strip(entry)"}},
		{"a part of it", []string{
			strip,
			"export function first(cart: CartInterface): CartInterface { strip(cart.items[0]!); return cart; }",
		}, []string{"call strip(cart.items[0]!)"}},
		{"by another name", []string{
			strip,
			"export function first(cart: CartInterface): string { const line = cart.items[0]!; strip(line); return line.status; }",
		}, []string{"call strip(line)"}},
		{"in one helper for two parameters, once", []string{
			"function swap(first: EntryInterface, second: EntryInterface): void { first.position = 0; second.position = 1; }",
			"export function both(entry: EntryInterface): EntryInterface { swap(entry, entry); return entry; }",
		}, []string{"call swap(entry, entry)"}},
		{"to a rest parameter", []string{
			"function settleThese(...entries: EntryInterface[]): void { for(const entry of entries) entry.status = ''; }",
			"export function both(first: EntryInterface): EntryInterface { settleThese({ status: '', position: 0 }, first); return first; }",
		}, []string{"call settleThese({ status: '', position: 0 }, first)"}},
		{"past a `this` that nobody hands over", []string{
			"function strip(this: void, entry: EntryInterface): void { entry.status = ''; }",
			"export function toPublic(entry: EntryInterface): EntryInterface { strip(entry); return entry; }",
		}, []string{"call strip(entry)"}},
		{"to a helper that takes its parameter apart", []string{
			"function strip({ items }: CartInterface): void { items.length = 0; items.push({ status: '', position: 0 }); }",
			"export function clear(cart: CartInterface): CartInterface { strip(cart); return cart; }",
		}, []string{"call strip(cart)"}},

		{"a list's copy to a helper that takes an element out by a pattern", []string{
			"function stripFirst([entry]: EntryInterface[]): void { if(entry) entry.status = ''; }",
			"export function toPublic(entries: EntryInterface[]): EntryInterface[] { const copy = [...entries]; stripFirst(copy); return copy; }",
		}, []string{"copy stripFirst(copy)"}},

		{"an element, in a callback", []string{
			strip,
			"export function toPublic(entries: EntryInterface[]): EntryInterface[] {",
			"    entries.forEach((entry) => strip(entry));",
			"    return entries;",
			"}",
		}, []string{"call strip(entry)"}},
		{"an element, in a callback on a Map", []string{
			strip,
			"export function toPublic(entries: Map<string, EntryInterface>): number {",
			"    entries.forEach((entry) => strip(entry));",
			"    return entries.size;",
			"}",
		}, []string{"call strip(entry)"}},
		{"the first element, which a reduce with nothing to start from adds into", []string{
			"function add(into: EntryInterface, from: EntryInterface): void { into.position += from.position; }",
			"export function total(entries: EntryInterface[], others: EntryInterface[]): number {",
			"    const all = entries.reduce((sum, entry) => { add(sum, entry); return sum; });",
			"    const again = others.reduceRight((sum, entry) => { add(sum, entry); return sum; });",
			"    return all.position + again.position;",
			"}",
		}, []string{"call add(sum, entry)", "call add(sum, entry)"}},
		{"a new value a reduce starts from", []string{
			"function add(into: EntryInterface, from: EntryInterface): void { into.position += from.position; }",
			"export function total(entries: EntryInterface[]): number {",
			"    const start: EntryInterface = { status: '', position: 0 };",
			"    return entries.reduce((sum, entry) => { add(sum, entry); return sum; }, start).position;",
			"}",
		}, nil},
		{"an element beside a new value a reduce starts from", []string{
			"function add(into: EntryInterface, from: EntryInterface): void { from.position += into.position; }",
			"export function total(entries: EntryInterface[]): number {",
			"    const start: EntryInterface = { status: '', position: 0 };",
			"    return entries.reduce((sum, entry) => { add(sum, entry); return sum; }, start).position;",
			"}",
		}, []string{"call add(sum, entry)"}},
		{"an element a pattern names, in a loop and in a callback", []string{
			strip,
			"export function toPublic(entries: Map<string, EntryInterface>, pairs: { entry: EntryInterface }[]): number {",
			"    for(const [, entry] of entries) strip(entry);",
			"    pairs.forEach(({ entry }) => strip(entry));",
			"    return entries.size;",
			"}",
		}, []string{"call strip(entry)", "call strip(entry)"}},
		{"a name taken from a pattern", []string{
			strip,
			"export function toPublic(entry: EntryInterface): EntryInterface { const { child } = entry; if(child) strip(child); return entry; }",
		}, []string{"call strip(child)"}},
		{"what a Map holds, or an object's values", []string{
			strip,
			"export function toPublic(byName: Map<string, EntryInterface>, byKey: Record<string, EntryInterface>): number {",
			"    strip(byName.get('a')!);",
			"    for(const entry of Object.values(byKey)) strip(entry);",
			"    return byName.size;",
			"}",
		}, []string{"call strip(byName.get('a')!)", "call strip(entry)"}},
		{"through a cast, or one of two", []string{
			strip,
			"export function toPublic(entry: EntryInterface, spare: EntryInterface, last: EntryInterface): number {",
			"    const made = { status: '', position: 0 };",
			"    strip(entry as EntryInterface);",
			"    strip(spare.child ?? made);",
			"    strip(entry.position > 0 ? { ...entry } : last);",
			"    return 1;",
			"}",
		}, []string{
			"call strip(entry as EntryInterface)", "call strip(spare.child ?? made)",
			"call strip(entry.position > 0 ? { ...entry } : last)",
		}},

		{"a copy, which is the caller's no more", []string{
			strip,
			"export function toPublic(entry: EntryInterface): EntryInterface { const copy = { ...entry }; strip(copy); return copy; }",
		}, nil},
		{"a list's copy to a helper that turns the list around", []string{
			flip,
			"export function newest(entries: EntryInterface[]): EntryInterface[] { const copy = [...entries]; flip(copy); return copy; }",
		}, nil},
		{"a list's copy to a helper that changes its elements", []string{
			settleAll,
			"export function settled(entries: EntryInterface[]): EntryInterface[] { const copy = [...entries]; settleAll(copy); return copy; }",
		}, []string{"copy settleAll(copy)"}},
		{"a list of copies to a helper that changes its elements", []string{
			settleAll,
			"export function settled(entries: EntryInterface[]): EntryInterface[] {",
			"    const copies = entries.map((entry) => ({ ...entry }));",
			"    settleAll(copies);",
			"    return copies;",
			"}",
		}, nil},
		{"what the function made, and what the module owns", []string{
			strip,
			"const shared: EntryInterface = { status: '', position: 0 };",
			"export function make(): EntryInterface { const entry = { status: 'a', position: 0 }; strip(entry); strip(shared); return entry; }",
			"strip(shared);",
		}, nil},
		{"one of the parameters the helper leaves alone", []string{
			"function copyStatus(into: EntryInterface, from: EntryInterface): void { into.status = from.status; }",
			"export function copied(entry: EntryInterface): EntryInterface {",
			"    const copy = { status: '', position: 0 };",
			"    copyStatus(copy, entry);",
			"    return copy;",
			"}",
		}, nil},
		{"in a spread or after one, which hides where each argument lands", []string{
			"function copyStatus(into: EntryInterface, from: EntryInterface): void { from.status = into.status; }",
			"export function pair(both: [EntryInterface, EntryInterface]): number { copyStatus(...both); return 1; }",
			"export function last(one: EntryInterface): number {",
			"    const made: [EntryInterface] = [{ status: '', position: 0 }];",
			"    copyStatus(...made, one);",
			"    copyStatus(...made, { status: '', position: 0 });",
			"    return 1;",
			"}",
		}, []string{"call copyStatus(...both)", "call copyStatus(...made, one)"}},
		{"after a spread of nothing, which lands it earlier than it stands", []string{
			"function settleFirst(entry: EntryInterface, other?: EntryInterface): void { entry.status = other?.status ?? ''; }",
			"export function settled(one: EntryInterface): number { const none: [] = []; settleFirst(...none, one); return 1; }",
		}, []string{"call settleFirst(...none, one)"}},
		{"to a rest parameter whose own list is turned around", []string{
			"function turn(...entries: EntryInterface[]): void { entries.reverse(); }",
			"export function turned(one: EntryInterface, two: EntryInterface): number { turn(one, two); return 1; }",
		}, nil},
		{"in a spread after the place, which can't land there", []string{
			"function lead(into: EntryInterface, ...from: EntryInterface[]): void { into.position = from.length; }",
			"export function made(entries: EntryInterface[]): EntryInterface {",
			"    const copy = { status: '', position: 0 };",
			"    lead(copy, ...entries);",
			"    return copy;",
			"}",
		}, nil},
		{"a name that holds a copy by then, a callback's and a pattern's", []string{
			strip,
			"export function settled(entries: EntryInterface[], cart: CartInterface): number {",
			"    entries.forEach((entry) => { entry = { ...entry }; strip(entry); });",
			"    let { items: [first] } = cart;",
			"    first = { status: '', position: 0 };",
			"    strip(first);",
			"    return 1;",
			"}",
		}, nil},
		{"what `...rest` takes, which is new", []string{
			strip,
			flip,
			"export function settled(entry: EntryInterface, entries: EntryInterface[]): number {",
			"    const { child, ...rest } = entry;",
			"    strip(rest);",
			"    const [first, ...others] = entries;",
			"    flip(others);",
			"    return 1;",
			"}",
		}, nil},
		{"what `...rest` takes to a helper that changes its elements", []string{
			settleAll,
			"export function settled(entries: EntryInterface[]): number { const [first, ...others] = entries; settleAll(others); return 1; }",
		}, []string{"copy settleAll(others)"}},
		{"to a helper that says so by its type", []string{
			"function strip(entry: MutatedType<EntryInterface>): void { entry.status = ''; }",
			"export function toPublic(entry: EntryInterface): EntryInterface { strip(entry); return entry; }",
		}, nil},
		{"from a function that says so by its type", []string{
			strip,
			"export function toPublic(entry: MutatedType<EntryInterface>): EntryInterface { strip(entry); return entry; }",
		}, nil},
	})
}

// A copy made by a spread shares the objects inside what it copies, so a helper that changes something in one of those
// changes the caller's data through the copy. A copy that puts its own object there first shares nothing of it.
func TestAShallowCopySharesWhatLiesInside(test *testing.T) {
	test.Parallel()

	const rename = "function rename(cart: CartInterface): void { cart.owner.name = ''; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a copy written in the call", []string{
			rename,
			"export function renamed(cart: CartInterface): number { rename({ ...cart }); return 1; }",
		}, []string{"copy rename({ ...cart })"}},
		{"a copy kept first", []string{
			rename,
			"export function renamed(cart: CartInterface): CartInterface { const copy = { ...cart }; rename(copy); return copy; }",
		}, []string{"copy rename(copy)"}},
		{"a new object that holds the caller's", []string{
			rename,
			"export function renamed(cart: CartInterface): number { rename({ items: [], owner: cart.owner }); return 1; }",
		}, []string{"call rename({ items: [], owner: cart.owner })"}},
		{"what a pattern leaves", []string{
			rename,
			"export function renamed(cart: CartInterface): number { const { items, ...rest } = cart; rename({ ...rest, items }); return 1; }",
		}, []string{"copy rename({ ...rest, items })"}},
		{"to a helper that takes the property by a pattern", []string{
			"function rename({ owner }: CartInterface): void { owner.name = ''; }",
			"export function renamed(cart: CartInterface): number { const { owner } = cart; rename({ items: [], owner }); return 1; }",
		}, []string{"call rename({ items: [], owner })"}},
		{"a new object that holds it by a name of the same spelling", []string{
			rename,
			"export function renamed(cart: CartInterface): number { const owner = cart.owner; rename({ items: [], owner }); return 1; }",
		}, []string{"call rename({ items: [], owner })"}},
		{"to a helper that has another name for the object", []string{
			"function rename(cart: CartInterface): void { const owner = cart.owner; owner.name = ''; }",
			"export function renamed(cart: CartInterface): number { rename({ ...cart }); return 1; }",
		}, []string{"copy rename({ ...cart })"}},
		{"to a helper that hands it to another", []string{
			rename,
			"function clear(cart: CartInterface): void { rename(cart); }",
			"export function cleared(cart: CartInterface): number { clear({ ...cart }); return 1; }",
		}, []string{"copy clear({ ...cart })"}},
		{"what `...rest` takes, handed straight on", []string{
			"function rename(held: { owner: { name: string } }): void { held.owner.name = ''; }",
			"export function renamed(cart: CartInterface): number { const { items, ...rest } = cart; rename(rest); return items.length; }",
		}, []string{"copy rename(rest)"}},
		{"what `...rest` takes from a copy", []string{
			rename,
			"export function renamed(cart: CartInterface): number {",
			"    const { items, ...rest } = { ...cart };",
			"    rename({ ...rest, items });",
			"    return 1;",
			"}",
		}, []string{"copy rename({ ...rest, items })"}},
		{"a copy spread after the new object, which it replaces", []string{
			rename,
			"export function renamed(cart: CartInterface): number { rename({ owner: { name: '' }, ...cart }); return 1; }",
		}, []string{"copy rename({ owner: { name: '' }, ...cart })"}},
		{"a copy before something that may leave the object as it is", []string{
			rename,
			"export function renamed(cart: CartInterface): number {",
			"    const made: Partial<CartInterface> = {};",
			"    rename({ ...cart, ...made });",
			"    return 1;",
			"}",
		}, []string{"copy rename({ ...cart, ...made })"}},
		{"a copy before a name worked out as it runs", []string{
			rename,
			"export function renamed(cart: CartInterface, key: string): number { rename({ ...cart, [key]: {} }); return 1; }",
		}, []string{"copy rename({ ...cart, [key]: {} })"}},
		{"a copy given an object only where it has none", []string{
			rename,
			"export function renamed(cart: CartInterface): CartInterface {",
			"    const copy = { ...cart };",
			"    copy.owner ??= { name: '' };",
			"    rename(copy);",
			"    return copy;",
			"}",
		}, []string{"copy rename(copy)"}},

		{"a copy with an object of its own there", []string{
			rename,
			"export function renamed(cart: CartInterface): number { rename({ ...cart, owner: { ...cart.owner } }); return 1; }",
		}, nil},
		{"a copy with an object of its own there, which has the property as well", []string{
			"function settle(entry: EntryInterface): void { if(entry.child) entry.child.position = 0; }",
			"export function settled(entry: EntryInterface): number { settle({ ...entry, child: { ...entry.child! } }); return 1; }",
		}, nil},
		{"a table's copy to a helper that sets a key of it", []string{
			"function reset(counts: Record<string, number>): void { counts['a'] = 0; }",
			"export function without(counts: Record<string, number>): number { reset({ ...counts }); return 1; }",
		}, nil},
		{"a copy with an object of its own there, by a name in brackets", []string{
			rename,
			"export function renamed(cart: CartInterface): number { rename({ ...cart, ['owner']: { name: '' } }); return 1; }",
		}, nil},
		{"a copy before something that always brings its own", []string{
			rename,
			"export function renamed(cart: CartInterface): number {",
			"    const made = { owner: { name: '' } };",
			"    rename({ ...cart, ...made });",
			"    return 1;",
			"}",
		}, nil},
		{"what `...rest` leaves out, made new", []string{
			rename,
			"export function renamed(cart: CartInterface): string {",
			"    const { owner, ...rest } = cart;",
			"    rename({ owner: { name: '' }, ...rest });",
			"    return owner.name;",
			"}",
		}, nil},
		{"what `...rest` takes, given one afterwards", []string{
			rename,
			"export function renamed(cart: CartInterface): number {",
			"    const { items, ...rest } = cart;",
			"    rest.owner = { ...cart.owner };",
			"    rename({ ...rest, items });",
			"    return 1;",
			"}",
		}, nil},
		{"a copy all the way down", []string{
			rename,
			"declare function structuredClone<Value>(value: Value): Value;",
			"export function renamed(cart: CartInterface): number { rename(structuredClone(cart)); return 1; }",
		}, nil},
		{"a copy given one afterwards", []string{
			rename,
			"export function renamed(cart: CartInterface): CartInterface {",
			"    const copy = { ...cart };",
			"    copy.owner = { ...cart.owner };",
			"    rename(copy);",
			"    return copy;",
			"}",
		}, nil},
		{"a copy to a helper that changes the copy itself", []string{
			"function empty(cart: CartInterface): void { cart.items = []; }",
			"export function emptied(cart: CartInterface): number { empty({ ...cart }); return 1; }",
		}, nil},
	})
}

// A helper handed what React holds as state changes it behind React's back, so the call that hands it over is reported.
// One that hands over a value that isn't React's to change by a setter is quiet, and so is one that hands over a copy
// made first, as far as it goes.
func TestACallThatHandsOnReactsStateReports(test *testing.T) {
	test.Parallel()

	const hooks = "import { useReducer, useRef, useState } from 'react';"
	const add = "function add(cart: CartInterface, item: EntryInterface): void { cart.items.push(item); }"
	const strip = "function strip(entry: EntryInterface): void { entry.status = ''; }"
	const item = "const item: EntryInterface = { status: '', position: 0 };"
	const start = "const start: CartInterface = { items: [], owner: { name: '' } };"
	const held = "const [cart, setCart] = useState<CartInterface>(start);"
	added := []string{"call add(cart, item)"}
	// inComponent is a component around the lines, which gives something to show.
	inComponent := func(lines ...string) string {
		return "export function Page(): string {\n" + strings.Join(lines, "\n") + "\nreturn 'page'; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"the state, in a handler", []string{hooks, add, item, start, inComponent(
			held, "const onClick = (): void => { add(cart, item); setCart(cart); };", "use(onClick);",
		)}, added},
		{"the state, in its updater", []string{hooks, add, item, start, inComponent(
			held, "setCart((current) => { add(current, item); return current; });", "use(cart);",
		)}, []string{"call add(current, item)"}},
		{"the state in its updater, taken by nothing else", []string{hooks, add, item, start, inComponent(
			"const [, setCart] = useState<CartInterface>(start);",
			"setCart((current) => { add(current, item); return current; });",
		)}, []string{"call add(current, item)"}},
		{"a copy in the updater, which shares its list", []string{hooks, add, item, start, inComponent(
			held, "setCart((current) => { const next = { ...current }; add(next, item); return next; });", "use(cart);",
		)}, []string{"copy add(next, item)"}},
		{"a reducer's state", []string{hooks, add, item, start, inComponent(
			"const [cart, dispatch] = useReducer((current: CartInterface, action: string) => ({ ...current, action }), start);",
			"add(cart, item);", "dispatch('add');",
		)}, added},
		{"by React's own name", []string{"import * as React from 'react';", add, item, start, inComponent(
			"const [cart, setCart] = React.useState<CartInterface>(start);", "add(cart, item);", "setCart(cart);",
		)}, added},
		{"by an import under another name", []string{"import { useState as useHeld } from 'react';", add, item, start,
			inComponent("const [cart, setCart] = useHeld<CartInterface>(start);", "add(cart, item);", "setCart(cart);"),
		}, added},
		{"an element of a list in it, in a callback", []string{hooks, strip, start, inComponent(
			held, "cart.items.forEach((entry) => strip(entry));", "setCart(cart);",
		)}, []string{"call strip(entry)"}},
		{"state that may be missing", []string{hooks, strip, inComponent(
			"const [entry, setEntry] = useState<EntryInterface | null>(null);",
			"if(entry) strip(entry);", "setEntry(entry);",
		)}, []string{"call strip(entry)"}},
		{"a table", []string{hooks,
			"function reset(counts: Record<string, number>): void { counts['a'] = 0; }",
			inComponent(
				"const [counts, setCounts] = useState<Record<string, number>>({});",
				"reset(counts);", "setCounts(counts);",
			),
		}, []string{"call reset(counts)"}},
		{"what a pattern takes from it", []string{hooks, strip, start, inComponent(
			"const [{ items }, setCart] = useState<CartInterface>(start);", "strip(items[0]!);", "setCart(start);",
		)}, []string{"call strip(items[0]!)"}},
		{"a `let` that only holds parts of it", []string{hooks, strip, start, inComponent(
			held, "let last = cart.items[0];", "for(const each of cart.items) last = each;",
			"if(last) strip(last);", "setCart(cart);",
		)}, []string{"call strip(last)"}},
		{"through another helper", []string{hooks, add, item, start,
			"function addTwice(cart: CartInterface, item: EntryInterface): void { add(cart, item); add(cart, { ...item }); }",
			inComponent(held, "addTwice(cart, item);", "setCart(cart);"),
		}, []string{"call addTwice(cart, item)"}},
		{"through a helper that writes as well", []string{hooks, add, item, start,
			"function refill(cart: CartInterface, item: EntryInterface): void { cart.items = []; add(cart, item); }",
			inComponent(held, "refill(cart, item);", "setCart(cart);"),
		}, []string{"call refill(cart, item)"}},
		{"beside a call that hands on its caller's own", []string{hooks, add, item, start,
			"export function withItem(cart: CartInterface): CartInterface { add(cart, item); return cart; }",
			inComponent(held, "add(cart, item);", "setCart(cart);"),
		}, []string{"call add(cart, item)", "call add(cart, item)"}},

		{"with no setter taken", []string{hooks, add, item, start, inComponent(
			"const [cart] = useState<CartInterface>(start);", "add(cart, item);",
		)}, nil},
		{"an object of a class", []string{hooks,
			"class ClientClass { names: string[] = []; }",
			"function keep(client: ClientClass, name: string): void { client.names.push(name); }",
			inComponent(
				"const [client, setClient] = useState(() => new ClientClass());",
				"keep(client, 'a');", "setClient(client);",
			),
		}, nil},
		{"a Map", []string{hooks,
			"function keep(names: Map<string, number>): void { names.set('a', 1); }",
			inComponent(
				"const [names, setNames] = useState(new Map<string, number>());", "keep(names);", "setNames(names);",
			),
		}, []string{"call keep(names)"}},
		{"what a ref holds", []string{hooks, add, item, start, inComponent(
			"const cart = useRef<CartInterface>(start);", "add(cart.current, item);",
		)}, nil},
		{"a copy with a list of its own", []string{hooks, add, item, start, inComponent(
			held,
			"setCart((current) => { const next = { ...current, items: [...current.items] }; add(next, item); return next; });",
			"use(cart);",
		)}, nil},
		{"a copy, to a helper that changes the copy itself", []string{hooks, start,
			"function empty(cart: CartInterface): void { cart.items = []; }",
			inComponent(
				held, "setCart((current) => { const next = { ...current }; empty(next); return next; });", "use(cart);",
			),
		}, nil},
		{"one of the parameters the helper leaves alone", []string{hooks, start,
			"function copyOwner(into: CartInterface, from: CartInterface): void { into.owner = { ...from.owner }; }",
			inComponent(
				held, "const next: CartInterface = { items: [], owner: { name: '' } };",
				"copyOwner(next, cart);", "setCart(next);",
			),
		}, nil},
		{"what a function of the file's by that name gives back", []string{add, item, start,
			"function useState(initial: CartInterface): [CartInterface, (next: CartInterface) => void] { return [{ ...initial }, use]; }",
			inComponent("const [cart, setCart] = useState(start);", "add(cart, item);", "setCart(cart);"),
		}, nil},
		{"what a function handed to `dispatch` takes", []string{hooks, add, item, start, inComponent(
			"const [cart, dispatch] = useReducer(",
			"    (current: CartInterface, act: (made: CartInterface) => void) => { use(act); return current; }, start);",
			"dispatch((made) => { add(made, item); });",
			"use(cart);",
		)}, nil},
		{"through a helper that says so by its type", []string{hooks, add, item, start,
			"function fill(cart: MutatedType<CartInterface>, item: EntryInterface): void { add(cart, item); }",
			inComponent(held, "fill(cart, item);", "setCart(cart);"),
		}, nil},
		{"no state, only the caller's own", []string{hooks, add, item,
			"export function withItem(cart: CartInterface): CartInterface { add(cart, item); return cart; }",
			inComponent("const [count, setCount] = useState(0);", "setCount(count + 1);"),
		}, []string{"call add(cart, item)"}},
	})
}

// React's state may be a Set or a Map of the language's, which a helper that gives it back changes as surely. No other
// thing with methods of its own is React's to have changed by its setter alone.
func TestACallThatHandsOnReactsSetOrMapReports(test *testing.T) {
	test.Parallel()

	const hooks = "import { useState } from 'react';"
	const toggle = "function toggle(chosen: Set<string>, id: string): Set<string> { chosen.add(id); return chosen; }"
	const cast = "function cast(votes: Map<string, number>, id: string): Map<string, number> { " +
		"votes.set(id, (votes.get(id) ?? 0) + 1); return votes; }"
	const chosen = "const [chosen, setChosen] = useState<Set<string>>(() => new Set());"
	in := func(statements string) string {
		return "export function Page(): string { " + statements + " return 'page'; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a Set, in a handler", []string{
			hooks, toggle, in(chosen + " use(() => { setChosen(toggle(chosen, 'a')); });"),
		}, []string{"call toggle(chosen, 'a')"}},
		{"a new Set of it, in a handler", []string{
			hooks, toggle, in(chosen + " use(() => { setChosen(toggle(new Set(chosen), 'a')); });"),
		}, nil},
		{"a Set that may be missing", []string{
			hooks, toggle, in("const [chosen, setChosen] = useState<Set<string> | null>(null); " +
				"if(chosen) setChosen(toggle(chosen, 'a'));"),
		}, []string{"call toggle(chosen, 'a')"}},
		{"a Set with no setter taken", []string{
			hooks, toggle, in("const [chosen] = useState<Set<string>>(() => new Set()); toggle(chosen, 'a');"),
		}, nil},
		{"a Map, in its updater", []string{
			hooks, cast, in("const [votes, setVotes] = useState(new Map<string, number>()); use(votes); " +
				"setVotes((votes) => cast(votes, 'a'));"),
		}, []string{"call cast(votes, 'a')"}},
		{"a new Map of it, in its updater", []string{
			hooks, cast, in("const [votes, setVotes] = useState(new Map<string, number>()); use(votes); " +
				"setVotes((votes) => cast(new Map(votes), 'a'));"),
		}, nil},
		{"a value the Map holds", []string{
			hooks, "function strip(entry: EntryInterface): string { entry.status = ''; return entry.status; }",
			in("const [entries, setEntries] = useState(new Map<string, EntryInterface>()); " +
				"const entry = entries.get('a'); if(entry) strip(entry); setEntries(entries);"),
		}, []string{"call strip(entry)"}},

		{"a Set under a name that takes the answer back", []string{
			hooks, toggle, in(chosen + " let next = chosen; next = toggle(next, 'a'); setChosen(next);"),
		}, []string{"call toggle(next, 'a')"}},

		{"a host's object that is called a Map", []string{
			hooks,
			"function mark(held: { marks: string[] }): number { held.marks.push('a'); return held.marks.length; }",
			"declare const atlas: Atlas.Map;",
			in("const [map, setMap] = useState<Atlas.Map>(atlas); mark(map); setMap(map);"),
		}, nil},
		{"a Set of the project's own", []string{
			hooks,
			"class Set<Item> { items: Item[] = []; add(item: Item): this { this.items = [item]; return this; } }",
			"function toggle(chosen: Set<string>, id: string): Set<string> { chosen.items.push(id); return chosen; }",
			in(chosen + " setChosen(toggle(chosen, 'a'));"),
		}, nil},
		{"an object of a class that extends a Set", []string{
			hooks, "class Names extends Set<string> {}",
			"function toggle(chosen: Names, id: string): Names { chosen.add(id); return chosen; }",
			in("const [chosen, setChosen] = useState(() => new Names()); setChosen(toggle(chosen, 'a'));"),
		}, nil},
		{"a WeakSet", []string{
			hooks,
			"function mark(seen: WeakSet<EntryInterface>, entry: EntryInterface): unknown { return seen.add(entry); }",
			in("const [seen, setSeen] = useState(() => new WeakSet<EntryInterface>()); " +
				"mark(seen, { status: '', position: 0 }); setSeen(seen);"),
		}, nil},
	})
}

// A name written again holds the caller's data where every value it's given is the caller's. One value of the
// function's own among them, and which it holds at the call isn't known, so nothing is said.
func TestANameWrittenAgainIsFollowedWhereEveryValueIsTheCallers(test *testing.T) {
	test.Parallel()

	const strip = "function strip(entry: EntryInterface): void { entry.status = ''; }"
	const rename = "function rename(cart: CartInterface): void { cart.owner.name = ''; }"
	// inFunction is a function that gives an answer, handed an entry and a list of them.
	inFunction := func(lines ...string) string {
		return "export function changed(entry: EntryInterface, entries: EntryInterface[]): number {\n" +
			strings.Join(lines, "\n") + "\nreturn 1; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a walk down a chain", []string{strip, inFunction(
			"let stop: EntryInterface | undefined = entry;",
			"while(stop) { strip(stop); stop = stop.child; }",
		)}, []string{"call strip(stop)"}},
		{"a walk down a chain in a loop's head", []string{strip, inFunction(
			"for(let stop: EntryInterface | undefined = entry; stop; stop = stop.child) strip(stop);",
		)}, []string{"call strip(stop)"}},
		{"a walk down a chain by a second name", []string{strip, inFunction(
			"let stop: EntryInterface | undefined = entry;",
			"let next: EntryInterface | undefined;",
			"while(stop) { next = stop.child; strip(stop); stop = next; }",
		)}, []string{"call strip(stop)"}},
		{"a walk down a chain by the parameter itself", []string{strip,
			"export function changed(entry: EntryInterface): number {",
			"    while(entry.child) { entry = entry.child; strip(entry); }",
			"    return 1;",
			"}",
		}, []string{"call strip(entry)"}},
		{"one kept by a loop, with no first value", []string{strip, inFunction(
			"let first: EntryInterface | undefined;",
			"for(const each of entries) if(!first || each.position < first.position) first = each;",
			"if(first) strip(first);",
		)}, []string{"call strip(first)"}},
		{"one kept by a loop, from `null`", []string{strip, inFunction(
			"let first: EntryInterface | null = null;",
			"for(const each of entries) first = first ?? each;",
			"if(first) strip(first);",
		)}, []string{"call strip(first)"}},
		{"one kept by a loop, from `undefined`", []string{strip, inFunction(
			"let last: EntryInterface | undefined = undefined;",
			"for(const each of entries) last = each;",
			"if(last) strip(last);",
		)}, []string{"call strip(last)"}},
		{"one kept by a callback", []string{strip, inFunction(
			"let last: EntryInterface | undefined;",
			"entries.forEach((each) => { last = each; });",
			"strip(last!);",
		)}, []string{"call strip(last!)"}},
		{"two names written from each other", []string{strip, inFunction(
			"let one = entry;",
			"let other = entries[0]!;",
			"one = other;",
			"other = one;",
			"strip(other);",
		)}, []string{"call strip(other)"}},
		{"each of several written from each other", []string{strip, inFunction(
			"let one = entry;",
			"let other = entries[0]!;",
			"let third: EntryInterface | undefined;",
			"one = other;",
			"other = third ?? one;",
			"third = one;",
			"strip(one);",
			"strip(other);",
			"strip(third);",
		)}, []string{"call strip(one)", "call strip(other)"}},
		{"the last of several written from each other", []string{strip, inFunction(
			"let one = entry;",
			"let other = entries[0]!;",
			"let third: EntryInterface | undefined;",
			"one = other;",
			"other = third ?? one;",
			"third = one;",
			"strip(third);",
		)}, []string{"call strip(third)"}},
		{"a list narrowed again and again", []string{
			"function settleAll(entries: EntryInterface[]): void { for(const entry of entries) entry.status = ''; }",
			inFunction(
				"let left = entries.slice();",
				"left = left.filter((each) => each.position > 0);",
				"settleAll(left);",
			),
		}, []string{"copy settleAll(left)"}},
		{"a callback's own name", []string{strip, inFunction(
			"entries.forEach((each) => { each = each.child!; strip(each); });",
		)}, []string{"call strip(each)"}},
		{"a loop's own name, and a pattern's", []string{strip, inFunction(
			"for(let each of entries) { each = each.child!; strip(each); }",
			"let { child } = entry;",
			"child = child!.child;",
			"strip(child!);",
		)}, []string{"call strip(each)", "call strip(child!)"}},
		{"what a copy of itself still shares", []string{rename,
			"export function renamed(cart: CartInterface): number { cart = { ...cart }; rename(cart); return 1; }",
		}, []string{"call rename(cart)"}},

		{"a copy of itself", []string{strip,
			"export function toPublic(entry: EntryInterface): number { entry = { ...entry }; strip(entry); return 1; }",
			inFunction("let row = entries[0]!;", "row = { ...row };", "strip(row);"),
		}, nil},
		{"a copy of itself with an object of its own there", []string{rename,
			"export function renamed(cart: CartInterface): number { cart = { ...cart, owner: { name: '' } }; rename(cart); return 1; }",
		}, nil},
		{"a copy of itself, given an object of its own afterwards", []string{rename,
			"export function renamed(cart: CartInterface): number {",
			"    cart = { ...cart };",
			"    cart.owner = { ...cart.owner };",
			"    rename(cart);",
			"    return 1;",
			"}",
		}, nil},
		{"a new one where it found none", []string{strip, inFunction(
			"let line = entries.find((each) => each.position === 0);",
			"if(!line) line = { status: '', position: 0 };",
			"strip(line);",
		)}, nil},
		{"one that starts with a new one", []string{strip, inFunction(
			"let last: EntryInterface = { status: '', position: 0 };",
			"for(const each of entries) last = each;",
			"strip(last);",
		)}, nil},
		{"one written only from itself", []string{strip, inFunction(
			"let one: EntryInterface | undefined;",
			"one = one?.child;",
			"if(one) strip(one);",
		)}, nil},
		{"one written from a name that holds a new one", []string{strip, inFunction(
			"let other = entries[0]!;",
			"other = { ...other };",
			"let one = entry;",
			"one = other;",
			"strip(one);",
		)}, nil},
		{"one written from a name that holds it and then a new one", []string{strip, inFunction(
			"let one = entry;",
			"let other = one;",
			"other = { ...other };",
			"one = other;",
			"strip(one);",
		)}, nil},
		{"two names written from each other, the first given a new one at last", []string{strip, inFunction(
			"let one = entry;",
			"let other = entries[0]!;",
			"one = other;",
			"other = one;",
			"one = { status: '', position: 0 };",
			"strip(one);",
			"strip(other);",
		)}, nil},
		{"each of several written from each other, where one holds a new one", []string{strip, inFunction(
			"let one = entry;",
			"let other = entries[0]!;",
			"let third: EntryInterface = { status: '', position: 0 };",
			"one = other;",
			"other = third;",
			"third = one;",
			"strip(one);",
			"strip(other);",
			"strip(third);",
		)}, nil},
		{"one of two, the second written from the first, which holds a new one", []string{strip, inFunction(
			"let second = entry;",
			"let first = second;",
			"first = { status: '', position: 0 };",
			"second = first;",
			"strip(entry.position > 0 ? first : second);",
		)}, nil},
		{"a part of a new one, by a name that was asked about on the way to it", []string{strip, inFunction(
			"let part: EntryInterface | undefined;",
			"let whole: EntryInterface | undefined;",
			"whole = part;",
			"whole = { status: '', position: 0, child: { status: '', position: 0 } };",
			"part = whole.child;",
			"let one: EntryInterface | undefined = entry.position > 0 ? whole : entry;",
			"one = part;",
			"strip(one!);",
		)}, nil},
		{"one written from a name that is written only from itself", []string{strip, inFunction(
			"let other: EntryInterface | undefined;",
			"other = other?.child;",
			"let one: EntryInterface | undefined = entry;",
			"one = other;",
			"strip(one!);",
		)}, nil},
		{"one written by a pattern or by `??=`", []string{strip, inFunction(
			"let one: EntryInterface | undefined;",
			"[one] = entries;",
			"let other: EntryInterface | undefined;",
			"other ??= entries[0]!;",
			"strip(one!);",
			"strip(other);",
		)}, nil},
		{"the caller's at first, and then a new one by a pattern", []string{strip, inFunction(
			"let one = entry;",
			"[one] = [{ status: '', position: 0 }];",
			"strip(one);",
		)}, nil},
		{"the caller's at first, and then a new one by a loop's head", []string{strip, inFunction(
			"let one = entry;",
			"for(one of [{ status: '', position: 0 }]) strip(one);",
		)}, nil},
		{"one an inner function keeps what it's handed in", []string{strip, inFunction(
			"let last: EntryInterface | undefined;",
			"const keep = (each: EntryInterface): void => { last = each; };",
			"keep({ status: '', position: entry.position });",
			"strip(last!);",
		)}, nil},
		{"one the module holds", []string{strip,
			"let last: EntryInterface | undefined;",
			"export function changed(entry: EntryInterface): number { last = entry; strip(last); return 1; }",
		}, nil},
		{"a direct write through one, which isn't followed", []string{inFunction(
			"let stop: EntryInterface | undefined = entry;",
			"while(stop) { stop.status = ''; stop = stop.child; }",
		)}, nil},
	})
}

// A helper that puts a value of its own under a property and then writes into it changes what it was handed, and
// nothing inside that. A copy handed to it is safe, and the caller's own isn't. What it still shares, or may, is
// reported.
func TestAHelperThatWritesIntoWhatItHasPutThere(test *testing.T) {
	test.Parallel()

	const handsACopy = "export function added(cart: CartInterface, item: EntryInterface): number { add({ ...cart }, item); return 1; }"
	const call = "copy add({ ...cart }, item)"
	// adds is a helper whose body is statement.
	adds := func(statement string) string {
		return "function add(cart: CartInterface, item: EntryInterface): void { " + statement + " }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a list of its own, added to", []string{
			adds("cart.items = [...cart.items]; cart.items.push(item);"), handsACopy,
		}, nil},
		{"an object of its own, whose property is set", []string{
			adds("cart.owner = { name: '' }; cart.owner.name = item.status;"), handsACopy,
		}, nil},
		{"a list of its own, added to in a loop", []string{
			adds("cart.items = []; for(const child of [item]) { cart.items.push(child); }"), handsACopy,
		}, nil},
		{"a list of its own, one of whose places is filled", []string{
			adds("cart.items = [...cart.items]; cart.items[0] = item;"), handsACopy,
		}, nil},
		{"handed the caller's own", []string{
			adds("cart.items = [...cart.items]; cart.items.push(item);"),
			"export function added(cart: CartInterface, item: EntryInterface): number { add(cart, item); return 1; }",
		}, []string{"call add(cart, item)"}},

		{"an element of the list it copied", []string{
			adds("cart.items = [...cart.items]; cart.items[0]!.position = item.position;"), handsACopy,
		}, []string{call}},
		{"an object further in than it copied", []string{
			"interface MemberInterface { home: { address: { street: string } } }",
			"function move(member: MemberInterface): void { member.home = { ...member.home }; member.home.address.street = ''; }",
			"export function moved(member: MemberInterface): number { move({ ...member }); return 1; }",
		}, []string{"copy move({ ...member })"}},
		{"the caller's own where it has one", []string{
			adds("cart.items = cart.items ?? []; cart.items.push(item);"), handsACopy,
		}, []string{call}},
		{"a list only where there is none", []string{
			adds("if(!cart.items) cart.items = []; cart.items.push(item);"), handsACopy,
		}, []string{call}},
		{"a list only where there is none, by `??=`", []string{
			adds("cart.items ??= []; cart.items.push(item);"), handsACopy,
		}, []string{call}},
		{"a list of its own only afterwards", []string{
			adds("cart.items.push(item); cart.items = [...cart.items];"), handsACopy,
		}, []string{call}},
		{"a list of its own, and then one it was handed", []string{
			"function add(cart: CartInterface, items: EntryInterface[]): void { cart.items = []; cart.items = items; cart.items.push({ status: '', position: 0 }); }",
			"export function added(cart: CartInterface, items: EntryInterface[]): number { add({ ...cart }, items); return 1; }",
		}, []string{"copy add({ ...cart }, items)"}},
		{"another property's", []string{
			adds("cart.items = [...cart.items]; cart.owner.name = item.status;"), handsACopy,
		}, []string{call}},
	})
}

// A copy made by a call of the language's shares as much as one made by a spread does, and no more.
func TestACopyMadeByACallSharesAsASpreadDoes(test *testing.T) {
	test.Parallel()

	const rename = "function rename(cart: CartInterface): void { cart.owner.name = ''; }"
	const settleAll = "function settleAll(entries: EntryInterface[]): void { for(const entry of entries) entry.status = ''; }"
	const flip = "function flip(entries: EntryInterface[]): void { entries.reverse(); }"
	const fresh = "const fresh: EntryInterface = { status: '', position: 0 };"
	// inFunction is a function that gives an answer around one statement, handed a cart and a list.
	inFunction := func(statement string) string {
		return "export function changed(cart: CartInterface, entries: EntryInterface[]): number { " + statement +
			" return 1; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"Object.assign onto a new object", []string{rename, inFunction("rename(Object.assign({}, cart));")},
			[]string{"copy rename(Object.assign({}, cart))"}},
		{"Object.assign onto a new object, kept first", []string{
			rename,
			inFunction("const copy: CartInterface = Object.assign({}, cart); rename(copy);"),
		}, []string{"copy rename(copy)"}},
		{"Object.assign onto the caller's own", []string{
			"function strip(entry: EntryInterface): void { entry.status = ''; }",
			"export function toPublic(entry: EntryInterface): EntryInterface { strip(Object.assign(entry, { position: 0 })); return entry; }",
		}, []string{"call strip(Object.assign(entry, { position: 0 }))"}},
		{"Object.assign with something after that may leave the object as it is", []string{
			rename,
			inFunction("const made: Partial<CartInterface> = {}; rename(Object.assign({}, cart, made));"),
		}, []string{"copy rename(Object.assign({}, cart, made))"}},
		{"Object.assign of a list of them", []string{
			rename,
			"export function merged(carts: CartInterface[]): number { rename(Object.assign({}, ...carts)); return 1; }",
		}, []string{"call rename(Object.assign({}, ...carts))"}},
		{"Object.assign with an object of its own there", []string{
			rename,
			inFunction("rename(Object.assign({}, cart, { owner: { name: '' } }));"),
		}, nil},
		{"Object.assign to a helper that changes the copy itself", []string{
			"function empty(cart: CartInterface): void { cart.items = []; }",
			inFunction("empty(Object.assign({}, cart));"),
		}, nil},
		{"Object.assign of a table to a helper that sets a key of it", []string{
			"function reset(counts: Record<string, number>): void { counts['a'] = 0; }",
			"export function without(counts: Record<string, number>): number { reset(Object.assign({}, counts)); return 1; }",
		}, nil},

		{"Array.from", []string{settleAll, inFunction("settleAll(Array.from(entries));")},
			[]string{"copy settleAll(Array.from(entries))"}},
		{"Array.from of a Map's values", []string{
			settleAll,
			"export function settled(held: Map<string, EntryInterface>): number { settleAll(Array.from(held.values())); return 1; }",
		}, []string{"copy settleAll(Array.from(held.values()))"}},
		{"toSorted", []string{
			settleAll,
			inFunction("settleAll(entries.toSorted((left, right) => left.position - right.position));"),
		}, []string{"copy settleAll(entries.toSorted((left, right) => left.position - right.position))"}},
		{"toReversed", []string{settleAll, inFunction("settleAll(entries.toReversed());")},
			[]string{"copy settleAll(entries.toReversed())"}},
		{"toSpliced", []string{settleAll, inFunction("settleAll(entries.toSpliced(0, 1));")},
			[]string{"copy settleAll(entries.toSpliced(0, 1))"}},
		{"what toSpliced puts in a new list", []string{
			settleAll, fresh,
			inFunction("const made = [fresh]; settleAll(made.toSpliced(0, 0, cart.items[0]!)); " +
				"settleAll(made.toSpliced(0, 0, ...entries));"),
		}, []string{
			"call settleAll(made.toSpliced(0, 0, cart.items[0]!))", "copy settleAll(made.toSpliced(0, 0, ...entries))",
		}},
		{"with", []string{settleAll, fresh, inFunction("settleAll(entries.with(0, fresh));")},
			[]string{"copy settleAll(entries.with(0, fresh))"}},
		{"what with puts in a new list", []string{
			settleAll, fresh,
			inFunction("const made = [fresh]; settleAll(made.with(0, entries[0]!));"),
		}, []string{"call settleAll(made.with(0, entries[0]!))"}},

		{"each to a helper that turns the list around", []string{
			flip, fresh,
			inFunction("flip(Array.from(entries)); flip(entries.toSorted()); flip(entries.toReversed()); " +
				"flip(entries.toSpliced(0, 0, entries[0]!)); flip(entries.with(0, entries[0]!));"),
		}, nil},
		{"Array.from that makes its elements", []string{
			settleAll,
			inFunction("settleAll(Array.from(entries, (entry) => ({ ...entry })));"),
		}, nil},
		{"a method of the project's with such a name", []string{
			settleAll,
			"interface ShelfInterface { toSorted(): EntryInterface[]; entries: EntryInterface[] }",
			"export function settled(shelf: ShelfInterface): number { settleAll(shelf.toSorted()); return 1; }",
		}, nil},
	})
}

// What a table's values or entries, a Set, a Map or a flattened list are given in is new, and so is each pair of
// `entries`, so a helper may do what it likes with those. What lies inside is still the caller's.
func TestANewCollectionSharesWhatItHoldsAndNotItself(test *testing.T) {
	test.Parallel()

	const sortAll = "function sortAll(list: EntryInterface[]): void { list.sort((one, other) => one.position - other.position); }"
	const settleAll = "function settleAll(list: EntryInterface[]): void { for(const entry of list) entry.status = ''; }"
	const strip = "function strip(entry: EntryInterface): void { entry.status = ''; }"
	const blank = "function blank(pair: [string | number, EntryInterface]): void { pair[0] = ''; }"
	const stripPair = "function stripPair(pair: [string, EntryInterface]): void { pair[1].status = ''; }"
	const stripSet = "function stripSet(all: Set<EntryInterface>): void { for(const entry of all) strip(entry); }"
	const stripMap = "function stripMap(all: Map<string, EntryInterface>): void { for(const entry of all.values()) strip(entry); }"
	const stripEach = "function stripEach(all: Map<string, EntryInterface>): void { for(const [, entry] of all) strip(entry); }"
	// inFunction is a function that gives an answer around some statements, handed a table, a Map, a list and a list of
	// lists.
	inFunction := func(statements string) string {
		return "export function changed(table: Record<string, EntryInterface>, held: Map<string, EntryInterface>, " +
			"list: EntryInterface[], lists: EntryInterface[][]): number { " + statements + " return 1; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a table's values, kept first and sorted", []string{sortAll,
			inFunction("const own = Object.values(table); sortAll(own);"),
		}, nil},
		{"a table's values, sorted in the call", []string{sortAll, inFunction("sortAll(Object.values(table));")}, nil},
		{"a list's values, sorted", []string{sortAll,
			inFunction("const own = Object.values(list); sortAll(own);"),
		}, nil},
		{"a table's entries, sorted", []string{
			"function sortPairs(pairs: [string, EntryInterface][]): void { pairs.sort((one, other) => one[1].position - other[1].position); }",
			inFunction("const pairs = Object.entries(table); sortPairs(pairs);"),
		}, nil},
		{"an iterator over a Map's values, given a name of its own", []string{
			"function label(steps: { label: string }): void { steps.label = ''; }",
			inFunction("label(Object.assign(held.values(), { label: 'all' }));"),
		}, nil},
		{"a pair of a table's entries", []string{blank,
			inFunction("for(const pair of Object.entries(table)) blank(pair);"),
		}, nil},
		{"a pair of a Map's entries, or a list's", []string{blank,
			inFunction("for(const pair of held.entries()) blank(pair); for(const pair of list.entries()) blank(pair);"),
		}, nil},
		{"copies, out of the pairs of their list's entries", []string{strip,
			inFunction("for(const [, entry] of Object.entries([{ ...list[0]! }])) strip(entry);"),
		}, nil},
		{"copies, out of the pairs of their list's own entries", []string{strip,
			inFunction("for(const [, entry] of [{ ...list[0]! }].entries()) strip(entry);"),
		}, nil},
		{"a new list of keys, words or clones, and a new table", []string{
			"declare function structuredClone<Value>(value: Value): Value;",
			sortAll,
			"function empty(names: string[]): void { names.splice(0); }",
			"function drop(all: Record<string, EntryInterface>): void { delete all['ada']; }",
			inFunction("empty(Object.keys(table)); empty(list[0]!.status.split(' ')); " +
				"sortAll(structuredClone(list)); drop(Object.fromEntries(Object.entries(table)));"),
		}, nil},
		{"a flattened list, sorted", []string{sortAll, inFunction("sortAll(lists.flat());")}, nil},
		{"a flattened list with a copy beside a list", []string{settleAll,
			inFunction("settleAll([list.length > 0 ? { ...list[0]! } : []].flat());"),
		}, nil},
		{"a new Set or Map, added to", []string{
			"function add(all: Set<EntryInterface>): void { all.add({ status: '', position: 0 }); }",
			"function put(all: Map<string, EntryInterface>): void { all.set('ada', { status: '', position: 0 }); }",
			inFunction("add(new Set(list)); add(new Set()); put(new Map(held)); put(new Map(Object.entries(table)));"),
		}, nil},
		{"a new Map of copies", []string{strip, stripEach,
			inFunction("stripEach(new Map([['ada', { ...list[0]! }]]));"),
		}, nil},
		{"a class of the project's called Set", []string{
			"class Set {",
			"    entries: EntryInterface[];",
			"    constructor(from: EntryInterface[]) { this.entries = from.map((entry) => ({ ...entry })); }",
			"}",
			"function stripFirst(all: Set): void { all.entries[0]!.status = ''; }",
			inFunction("stripFirst(new Set(list));"),
		}, nil},

		{"what a table's values share", []string{settleAll,
			inFunction("settleAll(Object.values(table));"),
		}, []string{"copy settleAll(Object.values(table))"}},
		{"what a table's values share, kept first", []string{settleAll,
			inFunction("const own = Object.values(table); settleAll(own);"),
		}, []string{"copy settleAll(own)"}},
		{"what an iterator over a Map's values goes through", []string{strip,
			inFunction("for(const entry of held.values()) strip(entry);"),
		}, []string{"call strip(entry)"}},
		{"what a pattern takes from a table's entries", []string{strip,
			inFunction("for(const [key, entry] of Object.entries(table)) strip(entry);"),
		}, []string{"call strip(entry)"}},
		{"what a pattern takes from a Map's entries", []string{strip,
			inFunction("for(const [key, entry] of held.entries()) strip(entry);"),
		}, []string{"call strip(entry)"}},
		{"what lies in a pair", []string{stripPair,
			inFunction("for(const pair of Object.entries(table)) stripPair(pair);"),
		}, []string{"call stripPair(pair)"}},
		{"what a flattened list shares", []string{settleAll,
			inFunction("settleAll(lists.flat()); settleAll([[...list]].flat());"),
		}, []string{"copy settleAll(lists.flat())", "copy settleAll([[...list]].flat())"}},
		{"what a new Set shares", []string{strip, stripSet, inFunction("stripSet(new Set(list));")},
			[]string{"copy stripSet(new Set(list))"}},
		{"what a new Map shares with a Map", []string{strip, stripMap,
			"export function changed(held: Map<string, EntryInterface>, kept: ReadonlyMap<string, EntryInterface>): number {",
			"    stripMap(new Map(held));",
			"    stripMap(new Map(kept));",
			"    return 1;",
			"}",
		}, []string{"copy stripMap(new Map(held))", "copy stripMap(new Map(kept))"}},
		{"what a new Map shares with a table", []string{strip, stripMap,
			inFunction("stripMap(new Map(Object.entries(table)));"),
		}, []string{"call stripMap(new Map(Object.entries(table)))"}},
	})
}

// A copy of a table has the same members as the table, so a helper that changes something in one of them changes the
// caller's. One that sets a key of the copy doesn't, and neither does one handed a table whose members are new.
func TestACopyOfATableSharesItsMembers(test *testing.T) {
	test.Parallel()

	const table = "type TableType = Record<string, EntryInterface>;"
	const clearOne = "function clearOne(entries: TableType): void { entries['ada']!.status = ''; }"
	const clearAt = "function clearAt(entries: TableType, key: string): void { const found = entries[key]; if(found) found.status = ''; }"
	const clearAll = "function clearAll(entries: TableType): void { for(const key of Object.keys(entries)) entries[key]!.status = ''; }"
	// inFunction is a function that gives an answer around one statement, handed a table and a key.
	inFunction := func(statement string) string {
		return "export function changed(entries: TableType, key: string): number { " + statement + " return 1; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by a key written out", []string{table, clearOne, inFunction("clearOne({ ...entries });")},
			[]string{"copy clearOne({ ...entries })"}},
		{"by a key it's handed", []string{table, clearAt, inFunction("clearAt({ ...entries }, key);")},
			[]string{"copy clearAt({ ...entries }, key)"}},
		{"by each of its keys", []string{table, clearAll, inFunction("const copy = { ...entries }; clearAll(copy);")},
			[]string{"copy clearAll(copy)"}},
		{"copied by Object.assign", []string{table, clearOne, inFunction("clearOne(Object.assign({}, entries));")},
			[]string{"copy clearOne(Object.assign({}, entries))"}},
		{"copied after a member of its own, which it may replace", []string{
			table, clearOne, inFunction("clearOne({ ada: { status: '', position: 0 }, ...entries });"),
		}, []string{"copy clearOne({ ada: { status: '', position: 0 }, ...entries })"}},
		{"with members that have names", []string{
			"interface PairInterface { ada: EntryInterface; eve: EntryInterface }",
			"function clearOf(pair: PairInterface, key: 'ada' | 'eve'): void { pair[key].status = ''; }",
			"export function changed(pair: PairInterface): number { clearOf({ ...pair }, 'ada'); return 1; }",
		}, []string{"copy clearOf({ ...pair }, 'ada')"}},

		{"to a helper that sets a key of the copy", []string{
			table, "function reset(entries: TableType): void { entries['ada'] = { status: '', position: 0 }; }",
			inFunction("reset({ ...entries }); reset(Object.assign({}, entries));"),
		}, nil},
		{"with new members", []string{
			table, clearAll,
			inFunction("clearAll({ ada: { status: '', position: 0 }, eve: { ...entries['eve']! } });"),
		}, nil},
		{"with a member of its own at the key", []string{
			table, clearAt, inFunction("clearAt({ ...entries, [key]: { ...entries[key]! } }, key);"),
		}, nil},
		{"with a member of its own at the key, by Object.assign", []string{
			table, clearAt, inFunction("clearAt(Object.assign({}, entries, { [key]: { ...entries[key]! } }), key);"),
		}, nil},
	})
}

// A copy given a member by its key may hold a new one where the helper changes it, so the call is silent, as it is for
// a property given afterwards. The caller's own table or list keeps its report, whatever is put in it.
func TestACopyGivenAMemberByItsKeyIsSilent(test *testing.T) {
	test.Parallel()

	const table = "type TableType = Record<string, EntryInterface>;"
	const clearAt = "function clearAt(entries: TableType, key: string): void { const found = entries[key]; if(found) found.status = ''; }"
	const clearFirst = "function clearFirst(entries: EntryInterface[]): void { entries[0]!.status = ''; }"
	// inTable and inList are functions that give an answer around some statements, handed a table and a key, or a list.
	inTable := func(statements string) string {
		return "export function changed(entries: TableType, key: string): number { " + statements + " return 1; }"
	}
	inList := func(statements string) string {
		return "export function changed(entries: EntryInterface[]): number { " + statements + " return 1; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a table's copy", []string{table, clearAt,
			inTable("const copy = { ...entries }; copy[key] = { ...copy[key]! }; clearAt(copy, key);"),
		}, nil},
		{"a table's copy by Object.assign", []string{table, clearAt,
			inTable("const copy: TableType = Object.assign({}, entries); " +
				"copy[key] = { ...copy[key]! }; clearAt(copy, key);"),
		}, nil},
		{"a new list that held the caller's element", []string{clearFirst,
			inList("const made = [entries[0]!]; made[0] = { ...made[0]! }; clearFirst(made);"),
		}, nil},
		{"a new object that held the caller's, given one by its name", []string{
			"function rename(cart: CartInterface): void { cart.owner.name = ''; }",
			"export function renamed(cart: CartInterface): number {",
			"    const made: CartInterface = { items: [], owner: cart.owner };",
			"    made.owner = { ...made.owner };",
			"    rename(made);",
			"    return 1;",
			"}",
		}, nil},
		{"another name for the caller's own object, whose write by its name is reported", []string{
			"function rename(cart: CartInterface): void { cart.owner.name = ''; }",
			"export function renamed(cart: CartInterface): number { const held = cart; held.owner = { name: '' }; rename(held); return 1; }",
		}, []string{"held.owner"}},
		{"a list's copy", []string{clearFirst,
			inList("const copy = [...entries]; copy[0] = { ...copy[0]! }; clearFirst(copy);"),
		}, nil},
		{"a list's copy by slice", []string{clearFirst,
			inList("const copy = entries.slice(); copy[0] = { ...copy[0]! }; clearFirst(copy);"),
		}, nil},
		{"the list of a table's values", []string{table, clearFirst,
			inTable("const own = Object.values(entries); own[0] = { ...own[0]! }; clearFirst(own);"),
		}, nil},
		{"what a pattern leaves of a list", []string{clearFirst,
			inList("const [first, ...others] = entries; others[0] = { ...first! }; clearFirst(others);"),
		}, nil},
		{"the parameter, written again as a copy", []string{table, clearAt,
			inTable("entries = { ...entries }; entries[key] = { ...entries[key]! }; clearAt(entries, key);"),
		}, nil},

		{"a table's copy given none", []string{table, clearAt,
			inTable("const copy = { ...entries }; clearAt(copy, key);"),
		}, []string{"copy clearAt(copy, key)"}},
		{"a list's copy given none", []string{clearFirst,
			inList("const copy = entries.slice(); const other = [...entries]; " +
				"other[0] = { ...copy[0]! }; clearFirst(copy);"),
		}, []string{"copy clearFirst(copy)"}},
		{"a list's copy whose element is only changed", []string{
			inList("const copy = entries.map((entry) => entry); clearFirst(copy); copy[0]!.position = 0;"), clearFirst,
		}, []string{"copy clearFirst(copy)"}},
		{"the caller's own table", []string{table, clearAt,
			inTable("entries[key] = { ...entries[key]! }; clearAt(entries, key);"),
		}, []string{"call clearAt(entries, key)"}},
		{"the caller's own table by another name", []string{table, clearAt,
			inTable("const held = entries; held[key] = { ...held[key]! }; clearAt(held, key);"),
		}, []string{"call clearAt(held, key)"}},
		{"the caller's own list", []string{
			inList("clearFirst(entries); entries[0] = { ...entries[0]! };"), clearFirst,
		}, []string{"call clearFirst(entries)"}},
		{"a copy whose object by a name is changed", []string{
			"function rename(cart: CartInterface): void { cart.owner.name = ''; }",
			"export function renamed(cart: CartInterface, key: 'items'): number { const copy = { ...cart }; copy[key] = []; rename(copy); return 1; }",
		}, []string{"copy rename(copy)"}},
	})
}

// A direct write through one of those copies is followed no further than it was: a new list's element there may be the
// caller's, and the rule says nothing of it.
func TestADirectWriteThroughACopyMadeByACallIsNotFollowed(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a new list's element", []string{
			"export function settled(entries: EntryInterface[]): number {",
			"    entries.toSorted()[0]!.status = '';",
			"    entries.with(0, entries[1]!)[0]!.status = '';",
			"    Array.from(entries)[0]!.status = '';",
			"    [entries].flat()[0]!.status = '';",
			"    for(const entry of new Set(entries)) entry.status = '';",
			"    return 1;",
			"}",
		}, nil},
		{"what a Map holds, or a table", []string{
			"export function settled(held: Map<string, EntryInterface>, table: Record<string, EntryInterface>): number {",
			"    for(const entry of held.values()) entry.status = '';",
			"    for(const entry of Object.values(table)) entry.status = '';",
			"    for(const [, entry] of Object.entries(table)) entry.status = '';",
			"    for(const entry of new Map(held).values()) entry.status = '';",
			"    return 1;",
			"}",
		}, nil},
	})
}

// Each shares an object inside the caller's data and isn't reported: the page names them as what the rule lets go.
func TestAShallowCopyTheRuleLetsGo(test *testing.T) {
	test.Parallel()

	const rename = "function rename(cart: CartInterface): void { cart.owner.name = ''; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"made in a callback", []string{
			"function renameAll(carts: CartInterface[]): void { for(const cart of carts) cart.owner.name = ''; }",
			"export function renamed(carts: CartInterface[]): number { renameAll(carts.map((cart) => ({ ...cart }))); return 1; }",
		}, nil},
		{"made by `flat` with a depth of its own, or by `Object.fromEntries`", []string{
			"function settleAll(list: EntryInterface[]): void { for(const entry of list) entry.status = ''; }",
			"function settleOne(all: Record<string, EntryInterface>): void { all['ada']!.status = ''; }",
			"export function settled(lists: EntryInterface[][], table: Record<string, EntryInterface>): number {",
			"    settleAll(lists.flat(2));",
			"    settleOne(Object.fromEntries(Object.entries(table)));",
			"    return 1;",
			"}",
		}, nil},
		{"given an object of its own only after the call", []string{
			rename,
			"export function renamed(cart: CartInterface): CartInterface {",
			"    const copy = { ...cart };",
			"    rename(copy);",
			"    copy.owner = { ...cart.owner };",
			"    return copy;",
			"}",
		}, nil},
	})
}

// The finding at a call names the helper that makes the change and says what to do about it.
func TestTheFindingAtACallNamesTheHelper(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationHelperSource(
		"function strip(entry: EntryInterface): void { entry.status = ''; }",
		"export function toPublic(entry: EntryInterface): EntryInterface { strip(entry); return entry; }",
	))
	correctnessNoCallerDataMutationExpect(test, result, "call strip(entry)")
	want := "This hands `strip` data that this function's own caller passed in, and `strip` changes it, so that " +
		"caller's data comes back different. "
	if got := result.Diagnostics[0].Message.Description; !strings.HasPrefix(got, want) {
		test.Errorf("the finding reads %q, want it to start %q", got, want)
	}
}

// Where a copy is handed over, the finding names what the copy still shares, as the first copy left it. A part taken
// out of a copy is the caller's own again, and is told as such.
func TestTheFindingAtACopyNamesWhatItStillShares(test *testing.T) {
	test.Parallel()

	declared := []string{
		"interface CartInterface { items: EntryInterface[]; owner: { name: string } }",
		"function rename(cart: CartInterface): void { cart.owner.name = ''; }",
		"function settleFirst(cart: CartInterface): void { cart.items[0]!.position = 0; }",
		"function settleAll(entries: EntryInterface[]): void { for(const entry of entries) entry.status = ''; }",
		"function settle(entry: EntryInterface): void { if(entry.child) entry.child.position = 0; }",
	}
	const property = " a copy, and the copy still shares its `%` with this function's own caller. "
	const elements = " a copy, and the copy still shares its elements with this function's own caller. "
	for _, row := range []struct {
		name string
		call string
		want string
	}{
		{"an object's copy", "rename({ ...cart })", strings.Replace(property, "%", "owner", 1)},
		{"an object's copy, one of whose list's elements is changed", "settleFirst({ ...cart })",
			strings.Replace(property, "%", "items", 1)},
		{"a copy of a copy", "rename({ ...{ ...cart } })", strings.Replace(property, "%", "owner", 1)},
		{"a list's copy", "settleAll([...cart.items])", elements},
		{"some of a list", "settleAll(cart.items.filter((entry) => entry.position > 0))", elements},
		{"two lists joined", "settleAll(cart.items.concat([]))", elements},
		{"a copy of an element", "settle({ ...cart.items[0]! })", strings.Replace(property, "%", "child", 1)},
		{"a copy whose list is a copy too", "settleFirst({ ...cart, items: [...cart.items] })", elements},
		{"a copy of one of those", "settleFirst({ ...{ ...cart, items: [...cart.items] } })", elements},

		{"an element out of a list's copy", "settle([...cart.items].at(1)!)", ""},
		{"a property out of an object's copy", "settle({ ...cart.items[0]! }.child!)", ""},
		{"a list spread over the arguments", "settle(...([[...cart.items][0]!] as const))", ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationHelperSource(append(
				declared[:len(declared):len(declared)],
				"export function changed(cart: CartInterface): number { "+row.call+"; return 1; }",
			)...))
			if row.want == "" {
				correctnessNoCallerDataMutationExpect(test, result, "call "+row.call)
				return
			}
			correctnessNoCallerDataMutationExpect(test, result, "copy "+row.call)
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, row.want) {
				test.Errorf("the finding reads %q, want it to hold %q", got, row.want)
			}
		})
	}
}

// A property an object-relational mapper's decorator gives a setter runs that setter when it's written, so a helper
// that writes one does something more.
func TestAHelperThatWritesThroughAnInstalledAccessorReports(test *testing.T) {
	test.Parallel()

	quiet := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): void { order.plain = 'yes'; }")
	rule_testing.ExpectClean(test, quiet)
	result := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): void { order.status = 'settled'; order.plain = 'yes'; }")
	correctnessNoCallerDataMutationExpect(test, result, "order.plain")
}
