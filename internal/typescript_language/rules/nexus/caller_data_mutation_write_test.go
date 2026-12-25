package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationChanging is a function that gives an answer around one statement, handed an entry, a list of them
// and a patch, so it's no helper and what it writes is judged where it stands.
func callerDataMutationChanging(statement string) string {
	return "export function changed(entry: EntryInterface, entries: EntryInterface[], " +
		"patch: Partial<EntryInterface>): number { " + statement + " return entries.length; }"
}

// A `!` says that a value is there and changes nothing about whose it is, so a collection behind one is judged as the
// same one without it. A cast isn't followed, by a method's call or by a property's write.
func TestACollectionThatIsSaidToBeThereIsJudgedAsAnyOther(test *testing.T) {
	test.Parallel()

	// inHeld is a function that gives an answer around some statements, handed collections that may be missing.
	inHeld := func(statements string) []string {
		return []string{
			"interface HeldInterface { names?: string[]; counts?: Map<string, number>; element: HostElementInterface }",
			"export function changed(held: HeldInterface, list: string[] | undefined, rows: string[][], " +
				"element: HostElementInterface | undefined): number { " + statements + " return 1; }",
		}
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a parameter", inHeld("list!.push('a');"), []string{"list!.push"}},
		{"a parameter, in parentheses", inHeld("(list!).push('a'); (list)!.sort();"),
			[]string{"(list!).push", "(list)!.sort"}},
		{"a name for a property", inHeld("const names = held.names; names!.push('a');"), []string{"names!.push"}},
		{"a name taken by a pattern", inHeld("const { counts } = held; counts!.set('a', 1);"),
			[]string{"counts!.set"}},
		{"a name for an element", inHeld("const row = rows[0]; row!.push('a');"), []string{"row!.push"}},
		{"a property", inHeld("held.names!.push('a');"), []string{"held.names!.push"}},

		{"a host's list", inHeld("element!.classNames.push('a'); held.element.classNames!.push('a');"), nil},
		{"a name for a host's list", inHeld("const { classNames } = element!; classNames!.push('a');"), nil},
		{"a copy", inHeld("const copy = list?.slice(); copy!.push('a');"), nil},
		{"a parameter written again", inHeld("list = [...(list ?? [])]; list!.push('a');"), nil},
		{"one that may be new", inHeld("const { names = [] } = held; names!.push('a');"), nil},
		{"a cast", inHeld("(list as string[]).push('a'); (held as HeldInterface).names = [];"), nil},
	})
}

// Every target of a pattern and of a loop's head is a write to what holds it, however deep in the pattern it stands and
// whatever is written around it that TypeScript erases.
func TestAWriteByAPatternOrALoopReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"two elements that change places", []string{
			callerDataMutationChanging("[entries[0], entries[1]] = [entries[1]!, entries[0]!];"),
		}, []string{"entries[0]", "entries[1]"}},
		{"a property in an object's pattern", []string{
			callerDataMutationChanging("({ position: entry.position } = { position: 1 });"),
		}, []string{"entry.position"}},
		{"a property with a default", []string{
			callerDataMutationChanging("[entry.position = 2] = [1]; ({ position: entry.position = 3 } = patch);"),
		}, []string{"entry.position", "entry.position"}},
		{"what a rest takes", []string{
			"interface TakenInterface { others: EntryInterface[]; rest: { status: string } }",
			"export function taken(taken: TakenInterface, entries: EntryInterface[], entry: EntryInterface): number {",
			"    let first: EntryInterface | undefined;",
			"    let position = 0;",
			"    [first, ...taken.others] = entries;",
			"    ({ position, ...taken.rest } = entry);",
			"    return position + (first?.position ?? 0);",
			"}",
		}, []string{"taken.others", "taken.rest"}},
		{"a property deep in a pattern", []string{
			callerDataMutationChanging("({ held: [{ at: entry.position }] } = " +
				"{ held: [{ at: 1 }] as [{ at: number }] });"),
		}, []string{"entry.position"}},
		{"the head of a loop", []string{
			callerDataMutationChanging("for(entry.position of [1, 2]) use(entry.position); " +
				"for(entry.status in { a: 1 }) use(entry.status);"),
		}, []string{"entry.position", "entry.status"}},
		{"a pattern in the head of a loop", []string{
			callerDataMutationChanging("for([entry.status, entry.position] of " +
				"[['a', 1]] as [string, number][]) use(entry);"),
		}, []string{"entry.status", "entry.position"}},
		{"a target with a cast or a `!` around it", []string{
			callerDataMutationChanging("(entry.position as number) = 1; entry.child! = { status: '', position: 0 }; " +
				"delete (entry.child);"),
		}, []string{"entry.position", "entry.child", "entry.child"}},

		{"a pattern that only declares names", []string{
			callerDataMutationChanging("const { status, position = 1 } = entry; const [first, ...others] = entries; " +
				"for(const { child } of entries) use(child); use([status, position, first, others]);"),
		}, nil},
		{"a pattern that writes names of the function's own", []string{
			callerDataMutationChanging("let first = entries[0]; let last = entries[1]; " +
				"[first, last] = [last, first]; use([first, last]);"),
		}, nil},
		{"what a pattern reads", []string{
			callerDataMutationChanging("let first = 0; [first = entry.position] = [entries.length]; " +
				"({ [entry.status]: first } = { a: 1 } as Record<string, number>); use(first);"),
		}, nil},
		{"a swap in a list made here", []string{
			callerDataMutationChanging("const made = ['a', 'b']; " +
				"[made[0], made[1]] = [made[1]!, made[0]!]; use(made);"),
		}, nil},
		{"a swap in a copy of the caller's list", []string{
			callerDataMutationChanging("const copy = [...entries]; " +
				"[copy[0], copy[1]] = [copy[1]!, copy[0]!]; use(copy);"),
		}, nil},
		{"a host's own property in a pattern", []string{
			"export function paint(context: CanvasContextInterface): string { [context.fillStyle] = ['red']; return context.fillStyle; }",
		}, nil},
		{"a marked parameter", []string{
			"export function swap(entries: MutatedType<EntryInterface[]>): number {",
			"    [entries[0], entries[1]] = [entries[1]!, entries[0]!];",
			"    return entries.length;",
			"}",
		}, nil},
	})
}

// `Object.assign` changes its first argument, and the finding points at that.
func TestAnObjectAssignOntoTheCallersDataReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"as a statement", []string{callerDataMutationChanging("Object.assign(entry, patch);")}, []string{"entry"}},
		{"given back", []string{
			"export function patched(entry: EntryInterface, patch: Partial<EntryInterface>): EntryInterface { return Object.assign(entry, patch); }",
		}, []string{"entry"}},
		{"given back by an arrow with no braces", []string{
			"export const patched = (entry: EntryInterface, patch: Partial<EntryInterface>) => Object.assign(entry, patch);",
		}, []string{"entry"}},
		{"with a literal", []string{callerDataMutationChanging("Object.assign(entry, { status: 'done' });")},
			[]string{"entry"}},
		{"with an `any`", []string{
			"export function patched(entry: EntryInterface, patch: any): EntryInterface { return Object.assign(entry, patch); }",
		}, []string{"entry"}},
		{"with a list of patches", []string{
			"export function patched(entry: EntryInterface, ...patches: Partial<EntryInterface>[]): EntryInterface { return Object.assign(entry, ...patches); }",
		}, []string{"entry"}},
		{"with something that may be missing", []string{
			"export function patched(entry: EntryInterface, patch?: Partial<EntryInterface>): EntryInterface { return Object.assign(entry, patch); }",
		}, []string{"entry"}},
		{"onto an element", []string{
			callerDataMutationChanging("Object.assign(entries[0]!, patch); " +
				"Object.assign(entries.find((each) => each.position > 0)!, patch);"),
		}, []string{"entries[0]!", "entries.find((each) => each.position > 0)!"}},
		{"onto an element in a loop", []string{
			callerDataMutationChanging("for(const each of entries) Object.assign(each, { position: 0 });"),
		}, []string{"each"}},
		{"onto an object in it", []string{callerDataMutationChanging("Object.assign(entry.child!, patch);")},
			[]string{"entry.child!"}},
		{"onto a table", []string{
			"export function sign(request: RequestInterface, host: string): RequestInterface { Object.assign(request.headers, { host }); return request; }",
		}, []string{"request.headers"}},
		{"by a key worked out as it runs", []string{
			callerDataMutationChanging("Object.assign(entry, { [entry.status]: 1 });"),
		}, []string{"entry"}},
		{"onto a list", []string{callerDataMutationChanging("Object.assign(entries, [entry]);")}, []string{"entries"}},
		{"onto one of several kinds", []string{
			"interface CardInterface { kind: 'card'; limit: number }",
			"interface CashInterface { kind: 'cash'; note: string }",
			"export function capped(paid: CardInterface | CashInterface): string { Object.assign(paid, { limit: 1 }); return paid.kind; }",
		}, []string{"paid"}},
		{"onto two types in one", []string{
			"export function patched(entry: EntryInterface & { note: string }): string { Object.assign(entry, { note: '' }); return entry.note; }",
		}, []string{"entry"}},
		{"onto a type parameter's", []string{
			"export function patched<Entry extends EntryInterface>(entry: Entry, patch: Partial<Entry>): Entry { return Object.assign(entry, patch); }",
		}, []string{"entry"}},
		{"with a property its type doesn't have", []string{
			"export function stamped(entry: EntryInterface): EntryInterface & { at: number } { return Object.assign(entry, { at: 1 }); }",
		}, []string{"entry"}},
		{"onto a host's element the project adds a property to", []string{
			"interface OwnElementInterface extends HostElementInterface { label: string }",
			"export function named(element: OwnElementInterface): string { Object.assign(element, { classNames: [], label: 'a' }); return element.label; }",
		}, []string{"element"}},
		{"onto a function's property that its type declares", []string{
			"interface CommandInterface { (): void; label: string }",
			"export function named(command: CommandInterface): string { Object.assign(command, { label: 'a' }); return command.label; }",
		}, []string{"command"}},
		{"onto what an `Object.assign` gives back", []string{
			callerDataMutationChanging("Object.assign(Object.assign(entry, patch), { position: 0 });"),
		}, []string{"Object.assign(entry, patch)", "entry"}},
		{"reached another way", []string{callerDataMutationChanging("globalThis.Object.assign(entry, patch);")},
			[]string{"entry"}},
	})
}

// An `Object.assign` onto anything that isn't data the caller handed over is quiet, and so is one that copies nothing.
func TestAnObjectAssignOntoSomethingElseIsQuiet(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"onto a new object", []string{callerDataMutationChanging("use(Object.assign({}, entry, patch));")}, nil},
		{"onto an object made here", []string{
			callerDataMutationChanging("const made = { status: '', position: 0 }; " +
				"Object.assign(made, entry, patch); use(made);"),
		}, nil},
		{"onto a copy", []string{
			callerDataMutationChanging("const copy = { ...entry }; Object.assign(copy, patch); use(copy);"),
		}, nil},
		{"onto a host's objects", []string{
			"export function paint(element: HostElementInterface, panel: PanelInterface): number {",
			"    Object.assign(element.style, { color: 'red' });",
			"    Object.assign(element.dataset, { open: 'yes' });",
			"    Object.assign(element, { classNames: [] });",
			"    Object.assign(panel.canvas, { fillStyle: 'red' });",
			"    return element.classNames.length;",
			"}",
		}, nil},
		{"onto a host's element the project adds a property to, with the host's own", []string{
			"interface OwnElementInterface extends HostElementInterface { label: string }",
			"export function named(element: OwnElementInterface): string { Object.assign(element, { classNames: [] }); return element.label; }",
		}, nil},
		{"onto `this`", []string{
			"export class Shelf { label = ''; constructor(options: { label: string }) { Object.assign(this, options); } }",
		}, nil},
		{"onto a function", []string{
			"export function named<Run extends () => void>(run: Run): Run & { label: string } { return Object.assign(run, { label: 'a' }); }",
			"export function labeled(run: () => void): (() => void) & { label: string } { return Object.assign(run, { label: 'a' }); }",
		}, nil},
		{"onto a type parameter's that may be any object", []string{
			"export function extended<Target extends object, Source>(target: Target, source: Source): Target & Source { return Object.assign(target, source); }",
			"export function merged<Target extends {}, Source>(target: Target, source: Source): Target & Source { return Object.assign(target, source); }",
		}, nil},
		{"onto a class", []string{
			"type ConstructorType = new (...given: any[]) => object;",
			"export function mixed(base: ConstructorType): ConstructorType { Object.assign(base, { label: 'a' }); return base; }",
		}, nil},
		{"onto what a reduce adds into", []string{
			"export function byStatus(entries: EntryInterface[]): Record<string, EntryInterface> {",
			"    return entries.reduce<Record<string, EntryInterface>>((all, each) => Object.assign(all, { [each.status]: each }), {});",
			"}",
		}, nil},
		{"onto an accumulator a recursion owns", []string{
			"export function collect(entry: EntryInterface, all: Record<string, number> = {}): Record<string, number> {",
			"    Object.assign(all, { [entry.status]: entry.position });",
			"    if(entry.child) collect(entry.child, all);",
			"    return all;",
			"}",
		}, nil},
		{"onto a marked parameter", []string{
			"export function patched(entry: MutatedType<EntryInterface>): EntryInterface { return Object.assign(entry, { position: 0 }); }",
			"export function counted(entry: ProcessStateType<EntryInterface>): EntryInterface { return Object.assign(entry, { position: 0 }); }",
		}, nil},
		{"onto a parameter that is written again", []string{
			callerDataMutationChanging("entry = { ...entry }; Object.assign(entry, patch); use(entry);"),
		}, nil},
		{"through a setter", []string{
			"export class Gauge { #level = 0; get level(): number { return this.#level; } set level(next: number) { this.#level = next; } }",
			"export function filled(gauge: Gauge): number { Object.assign(gauge, { level: 1 }); return gauge.level; }",
		}, nil},
		{"with nothing to copy", []string{
			callerDataMutationChanging("use(Object.assign(entry)); Object.assign(entry, {}); " +
				"Object.assign(entry, undefined);"),
		}, nil},
		{"in a spread, which hides what is changed", []string{
			"export function patched(both: [EntryInterface, EntryInterface]): number { Object.assign(...both); return 1; }",
		}, nil},
		{"an `assign` of the project's", []string{
			"declare const Shelf: { assign(entry: EntryInterface, patch: Partial<EntryInterface>): void };",
			callerDataMutationChanging("Shelf.assign(entry, patch);"),
		}, nil},
		{"an `Object` of the project's", []string{
			"export namespace Own {",
			"    declare const Object: { assign(entry: EntryInterface, patch: Partial<EntryInterface>): void };",
			"    " + callerDataMutationChanging("Object.assign(entry, patch);"),
			"}",
		}, nil},
	})
}

// The library's other functions that change what they're handed are writes to it as well, known by what declares them.
func TestAChangeByAnotherOfTheLibrarysFunctions(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a property defined", []string{
			callerDataMutationChanging("Object.defineProperty(entry, 'position', { value: 0 }); " +
				"Object.defineProperties(entry.child!, { position: { value: 0 } });"),
		}, []string{"entry", "entry.child!"}},
		{"another prototype", []string{
			callerDataMutationChanging("Object.setPrototypeOf(entry, null); " +
				"Reflect.setPrototypeOf(entries[0]!, null);"),
		}, []string{"entry", "entries[0]!"}},
		{"through `Reflect`", []string{
			callerDataMutationChanging("Reflect.set(entry, 'position', 0); Reflect.deleteProperty(entry, 'child'); " +
				"Reflect.defineProperty(entry, 'position', { value: 0 });"),
		}, []string{"entry", "entry", "entry"}},
		{"through `Reflect`, reached another way", []string{
			callerDataMutationChanging("globalThis.Reflect.set(entry, 'position', 0);"),
		}, []string{"entry"}},
		{"by a key worked out as it runs", []string{
			callerDataMutationChanging("Reflect.set(entry, entries[0]!.status, 0); Reflect.set(entries, 0, entry);"),
		}, []string{"entry", "entries"}},
		{"the receiver `Reflect.set` is given", []string{
			callerDataMutationChanging("Reflect.set({ position: 0 }, 'position', 1, entry);"),
		}, []string{"entry"}},
		{"what it gives back, under another name", []string{
			callerDataMutationChanging("const next = Object.defineProperty(entry, 'position', { value: 0 }); " +
				"next.status = '';"),
		}, []string{"entry", "next.status"}},

		{"onto something made here", []string{
			callerDataMutationChanging("const made = { ...entry }; " +
				"Object.defineProperty(made, 'position', { value: 0 }); Reflect.set(made, 'position', 1); " +
				"Object.setPrototypeOf(made, null); use(made);"),
		}, nil},
		{"the caller's data where `Reflect.set` is given another receiver", []string{
			callerDataMutationChanging("const made = { position: 0 }; " +
				"Reflect.set(entry, 'position', 1, made); use(made);"),
		}, nil},
		{"onto `this`", []string{
			"export class LateError extends Error { constructor(name: string) { super(name); Object.setPrototypeOf(this, new.target.prototype); } }",
		}, nil},
		{"a host's own property, and a language's error", []string{
			"export function sized(element: HostElementInterface, error: Error): number {",
			"    Object.defineProperty(element, 'classNames', { value: [] });",
			"    Reflect.set(element, 'classNames', []);",
			"    Object.defineProperty(error, 'message', { value: '' });",
			"    Object.setPrototypeOf(error, null);",
			"    return element.classNames.length;",
			"}",
		}, nil},
		{"a function's property", []string{
			"export function named(run: () => void): () => void { Object.defineProperty(run, 'name', { value: 'a' }); Reflect.set(run, 'label', 'a'); return run; }",
		}, nil},
		{"a setter of the project's, set or defined over", []string{
			"export class Gauge { #level = 0; get level(): number { return this.#level; } set level(next: number) { this.#level = next; } }",
			"export function filled(gauge: Gauge): number { Reflect.set(gauge, 'level', 1); return gauge.level; }",
		}, nil},
		{"a marked parameter", []string{
			"export function filled(entry: MutatedType<EntryInterface>): number { Reflect.set(entry, 'position', 1); return 1; }",
		}, nil},
		{"what `Reflect` only reads", []string{
			callerDataMutationChanging("use(Reflect.get(entry, 'position')); use(Reflect.ownKeys(entry)); " +
				"use(Reflect.has(entry, 'child'));"),
		}, nil},
		{"a `Reflect` of the project's", []string{
			"export namespace Own {",
			"    declare const Reflect: { set(entry: EntryInterface, key: string, value: number): void };",
			"    " + callerDataMutationChanging("Reflect.set(entry, 'position', 0);"),
			"}",
		}, nil},
	})
}

// `Object.assign(entry, patch)` gives back entry itself, so what is written through its answer is written to entry. An
// object the patch put in it is new.
func TestWhatAnObjectAssignGivesBackIsItsFirstArgument(test *testing.T) {
	test.Parallel()

	const strip = "function strip(entry: EntryInterface): void { entry.status = ''; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"under another name", []string{
			callerDataMutationChanging("const next = Object.assign(entry, patch); next.position = 0;"),
		}, []string{"entry", "next.position"}},
		{"written to at once", []string{callerDataMutationChanging("Object.assign(entry, patch).position = 0;")},
			[]string{"Object.assign(entry, patch).position", "entry"}},
		{"an object that was in it before", []string{
			callerDataMutationChanging("const next = Object.assign(entry, { position: 1 }); next.child!.position = 0;"),
		}, []string{"entry", "next.child!.position"}},
		{"handed to a helper", []string{
			callerDataMutationChanging("const next = Object.assign(entry, patch); strip(next);"),
			strip,
		}, []string{"entry", "call strip(next)"}},

		{"an object the patch put in it", []string{
			callerDataMutationChanging("const next = Object.assign(entry, { child: { status: '', position: 0 } }); " +
				"next.child.position = 1;"),
		}, []string{"entry"}},
		{"a copy", []string{
			strip,
			callerDataMutationChanging("const next = Object.assign({}, entry); next.position = 0; strip(next);"),
		}, nil},
	})
}

// A helper is quiet whichever way it writes, and its callers are judged for each of them alike. Each write is counted
// under the helper, which proves that a silent row holds one.
func TestAHelperIsQuietHoweverItWrites(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name string
		// helper is a function named `change` that is handed an entry and a list.
		helper string
		writes int
	}{
		{"it assigns each property", "entry.status = 'a'; entry.position = 1;", 2},
		{"it assigns them at once", "Object.assign(entry, { status: 'a', position: 1 });", 1},
		{"it assigns them by a pattern", "[entry.status, entry.position] = ['a', 1];", 2},
		{"it assigns one in a loop's head", "for(entry.position of [1, 2]) { if(entry.position > 1) break; }", 1},
		{"it swaps two elements", "[entries[0], entries[1]] = [entries[1]!, entries[0]!];", 2},
		{"it changes an object it made as well", "const made = {}; Object.assign(made, { a: 1 }); " +
			"Object.assign(entry, made, { position: 1 });", 1},
		{"it defines one", "Object.defineProperty(entry, 'position', { value: 1 });", 1},
		{"it defines them at once", "Object.defineProperties(entry, { position: { value: 1 } });", 1},
		{"it sets one through `Reflect`", "Reflect.set(entry, 'position', 1);", 1},
		{"it defines and deletes through `Reflect`",
			"Reflect.defineProperty(entry, 'position', { value: 1 }); Reflect.deleteProperty(entry, 'child');", 2},
		{"it gives it another prototype",
			"Object.setPrototypeOf(entry, null); Reflect.setPrototypeOf(entry, null);", 2},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			change := "function change(entry: EntryInterface, entries: EntryInterface[]): void { " + row.helper + " }"
			run := func(lines ...string) rule_testing.Result {
				return correctnessNoCallerDataMutationRunMarked(
					test,
					correctnessNoCallerDataMutationHelperSource(lines...),
				)
			}
			quiet := run("export " + change)
			rule_testing.ExpectClean(test, quiet)
			counted := 0
			for note, count := range quiet.Notes {
				if strings.HasPrefix(note, "helper change in ") {
					counted += count
				}
			}
			if counted != row.writes {
				test.Errorf("want %d writes counted under the helper, got notes %v", row.writes, quiet.Notes)
			}
			correctnessNoCallerDataMutationExpect(test, run(
				change, callerDataMutationChanging("change(entry, entries);"),
			), "call change(entry, entries)")
			rule_testing.ExpectClean(test, run(
				change, callerDataMutationChanging("change({ ...entry }, [...entries]);"),
			))
		})
	}
}

// A helper that writes to something it was neither handed nor made does something more, whichever way it writes, and so
// does one whose write runs a setter or shows something. Each row puts one line into a helper that is quiet without it.
func TestAHelperThatWritesElsewhereReportsHoweverItWrites(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name       string
		parameters string
		line       string
		// quiet says the row's line is nothing more, so the helper stays quiet.
		quiet bool
	}{
		{"a value of the module's assigned onto", "", "Object.assign(shared, { position: 1 });", false},
		{"a value of the module's in a list of arguments", "", "Object.assign(...pair);", false},
		{"values it was handed in a list of arguments", "both: [EntryInterface, EntryInterface]",
			"Object.assign(...both);", true},
		{"a value of the module's copied from", "", "Object.assign(entry, shared);", true},
		{"a value of the module's in a pattern", "", "[shared.position] = [1];", false},
		{"a value of the module's in a loop's head", "", "for(shared.position of [1]) { entry.position += 1; }", false},
		{"a value of the module's deleted from", "", "delete shared.child;", false},
		{"a host's object", "element: HostElementInterface", "Object.assign(element, { classNames: [] });", false},
		{"a host's object in one it was handed", "panel: PanelInterface",
			"Object.assign(panel.canvas, { fillStyle: 'red' });", false},
		{"a project's property of a host's element", "element: OwnElementInterface",
			"Object.assign(element, { label: 'a' });", true},
		{"a value typed `any`", "loose: any", "Object.assign(loose, { title: 'a' });", false},
		{"a setter of the project's", "gauge: GaugeClass", "Object.assign(gauge, { level: 1 });", false},
		{"a plain property beside a setter", "gauge: GaugeClass", "Object.assign(gauge, { label: 'a' });", true},
		{"a function it can't read copied in", "run: () => void", "Object.assign(entry, run);", false},
		{"a value of the module's set through `Reflect`", "", "Reflect.set(shared, 'position', 1);", false},
		{"a value of the module's as what `Reflect.set` changes", "",
			"Reflect.set(entry, 'position', 1, shared);", false},
		{"a value of the module's defined on", "", "Object.defineProperty(shared, 'position', { value: 1 });", false},
		{"a host's object defined on", "element: HostElementInterface",
			"Object.defineProperty(element, 'classNames', { value: [] });", false},
		{"a setter run by `Reflect`", "gauge: GaugeClass", "Reflect.set(gauge, 'level', 1);", false},
		{"what `Reflect` runs rather than changes", "names: string[]", "Reflect.apply(names.join, names, []);", false},
		{"a descriptor it can't read", "given: PropertyDescriptor",
			"Object.defineProperty(entry, 'position', given);", false},
		{"a getter that shows something", "",
			"Object.defineProperty(entry, 'position', { get: () => { use(entry); return 1; } });", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
				"interface OwnElementInterface extends HostElementInterface { label: string }",
				"class GaugeClass { label = ''; #level = 0; set level(next: number) { this.#level = next; } }",
				"const shared: EntryInterface = { status: '', position: 0 };",
				"const pair: [EntryInterface, EntryInterface] = [shared, shared];",
				"export function settle(entry: EntryInterface, "+row.parameters+"): void {",
				"    entry.status = 'done';",
				"    "+row.line,
				"}",
			))
			text := result.SourceFile.Text()
			reported := false
			for _, diagnostic := range result.Diagnostics {
				reported = reported || text[diagnostic.Range.Pos():diagnostic.Range.End()] == "entry.status"
			}
			if reported == row.quiet {
				test.Errorf("the write to entry.status is reported: %t, want %t", reported, !row.quiet)
			}
		})
	}
}

// A method that assigns onto its own object does something more, and a constructor a `new` runs is what makes it.
func TestAMethodThatAssignsOntoItsOwnObjectReports(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a method", []string{
			"export class Shelf { count = 0; settle(entry: EntryInterface): void { entry.status = ''; Object.assign(this, { count: 1 }); } }",
		}, []string{"entry.status"}},
		{"a constructor", []string{
			"class Shelf { count = 0; constructor(given: { count: number }) { Object.assign(this, given); } }",
			"export function settle(entry: EntryInterface): void { entry.position = new Shelf({ count: 1 }).count; }",
		}, nil},
	})
}

// A copy that is given an object of its own by `Object.assign` shares that one no more, as with a plain `=`, unless
// what is copied after it may bring the caller's back.
func TestACopyGivenAMemberByObjectAssign(test *testing.T) {
	test.Parallel()

	const rename = "function rename(cart: CartInterface): void { cart.owner.name = ''; }"
	const add = "export function added(cart: CartInterface, item: EntryInterface): number { add({ ...cart }, item); return 1; }"
	// renamed is a function that copies a cart, runs a statement and hands the copy on.
	renamed := func(statement string) string {
		return "export function renamed(cart: CartInterface, patch: Partial<CartInterface>): number { " +
			"const copy = { ...cart }; " + statement + " rename(copy); return 1; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by its name", []string{rename, renamed("Object.assign(copy, { owner: { ...cart.owner } });")}, nil},
		{"by a name in quotes or in brackets", []string{
			rename, renamed("Object.assign(copy, { 'owner': { name: '' } });"),
			"export function again(cart: CartInterface): number { const copy = { ...cart }; Object.assign(copy, { ['owner']: { name: '' } }); rename(copy); return 1; }",
		}, nil},
		{"after what may bring the caller's", []string{
			rename, renamed("Object.assign(copy, patch, { items: [], owner: { name: '' } });"),
		}, nil},
		{"in a literal after what it spreads", []string{
			rename, renamed("Object.assign(copy, { ...patch, owner: { name: '' } });"),
		}, nil},
		{"by a name of the same spelling", []string{
			rename,
			"export function renamed(cart: CartInterface): number { const copy = { ...cart }; const owner = { name: '' }; Object.assign(copy, { owner }); rename(copy); return 1; }",
		}, nil},
		{"by its key, in a table", []string{
			"function reset(table: Record<string, EntryInterface>, id: string): void { table[id]!.position = 0; }",
			"export function without(table: Record<string, EntryInterface>, id: string): number { const copy = { ...table }; Object.assign(copy, { [id]: { ...copy[id]! } }); reset(copy, id); return 1; }",
		}, nil},
		{"a helper's own list, which it then adds to", []string{
			"function add(cart: CartInterface, item: EntryInterface): void { Object.assign(cart, { items: [...cart.items] }); cart.items.push(item); }",
			add,
		}, nil},
		{"a helper's own list, which it then assigns onto", []string{
			"function add(cart: CartInterface, item: EntryInterface): void { cart.items = [...cart.items]; Object.assign(cart.items, [item]); }",
			add,
		}, nil},

		{"another member", []string{rename, renamed("Object.assign(copy, { items: [] });")},
			[]string{"copy rename(copy)"}},
		{"before what may bring the caller's", []string{
			rename, renamed("Object.assign(copy, { owner: { name: '' } }, patch);"),
		}, []string{"copy rename(copy)"}},
		{"in a literal before what it spreads", []string{
			rename, renamed("Object.assign(copy, { owner: { name: '' }, ...patch });"),
		}, []string{"copy rename(copy)"}},
		{"by an `assign` of the project's", []string{
			rename, "declare const Shelf: { assign(cart: CartInterface, patch: Partial<CartInterface>): void };",
			renamed("Shelf.assign(copy, { owner: { name: '' } });"),
		}, []string{"copy rename(copy)"}},
		{"a helper's list that may still be the caller's", []string{
			"function add(cart: CartInterface, item: EntryInterface): void { Object.assign(cart, { items: cart.items ?? [] }); cart.items.push(item); }",
			add,
		}, []string{"copy add({ ...cart }, item)"}},
		{"a helper's list assigned onto with none of its own", []string{
			"function add(cart: CartInterface, item: EntryInterface): void { Object.assign(cart.items, [item]); }",
			add,
		}, []string{"copy add({ ...cart }, item)"}},
	})
}

// A helper that some call hands React's state is reported where it writes, whichever way it does.
func TestAHelperHandedReactsStateReportsHoweverItWrites(test *testing.T) {
	test.Parallel()

	page := func(change string) []string {
		return []string{
			"import { useState } from 'react';",
			"function change(entries: EntryInterface[]): void { " + change + " }",
			"export function Page(): string {",
			"    const [entries, setEntries] = useState<EntryInterface[]>([]);",
			"    change(entries);",
			"    setEntries(entries);",
			"    return 'page';",
			"}",
		}
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by `Object.assign`", page("Object.assign(entries[0]!, { position: 0 });"), []string{"entries[0]!"}},
		{"by a pattern", page("[entries[0], entries[1]] = [entries[1]!, entries[0]!];"),
			[]string{"entries[0]", "entries[1]"}},
	})
}

// A property an object-relational mapper's decorator gives a setter runs that setter however it's assigned, so it's
// declined and counted under the decorator, and a plain property beside it still reports.
func TestAnInstalledAccessorIsWrittenHoweverItIsAssigned(test *testing.T) {
	test.Parallel()

	declined := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): Order {",
		"    Object.assign(order, { status: 'settled', attempts: 1 });",
		"    [order.status, order.attempts] = ['settled', 1];",
		"    Reflect.set(order, 'status', 'settled');",
		"    return order;",
		"}",
	)
	rule_testing.ExpectClean(test, declined)
	counted := 0
	for note, count := range declined.Notes {
		if strings.HasPrefix(note, "Column in ") {
			counted += count
		}
	}
	if counted != 4 {
		test.Errorf("want 4 writes counted under the decorator, got notes %v", declined.Notes)
	}
	// A property that is defined or deleted takes the accessor's place, and its setter doesn't run.
	correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): Order {",
		"    Object.defineProperty(order, 'status', { value: 'settled' });",
		"    return order;",
		"}",
	), "order")
	correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): Order { return Object.assign(order, { status: 'settled', plain: 'yes' }); }",
	), "order")
	correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): void { order.plain = 'yes'; Object.assign(order, { status: 'settled' }); }",
	), "order.plain")
}
