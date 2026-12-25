package nexus

import (
	"strings"
	"testing"
)

// callerDataMutationLeavingRow is what a helper does with the list it turns around, beside turning it.
type callerDataMutationLeavingRow struct {
	name string
	line string
}

// callerDataMutationRunLeavingRows puts each row's line into a helper that turns a list around, and has it handed a new
// list, which is quiet, and the caller's own, which is reported at the call. Whether the helper lets others have the
// list is no matter. declared is what the lines can use beside the helper's parameters.
func callerDataMutationRunLeavingRows(
	test *testing.T,
	declared []string,
	rows []callerDataMutationLeavingRow,
) {
	test.Helper()
	written := make([]callerDataMutationRow, 0, 2*len(rows))
	for _, row := range rows {
		handing := func(given string) []string {
			return append(
				declared[:len(declared):len(declared)],
				"type RunType = (each: EntryInterface) => number;",
				"function change(items: EntryInterface[], other: EntryInterface[], names: string[], run: RunType): unknown {",
				"    items.reverse();",
				"    "+row.line,
				"    return names.length;",
				"}",
				"export function changed(entries: EntryInterface[], names: string[], run: RunType): unknown {",
				"    return change("+given+", [], names, run);",
				"}",
			)
		}
		written = append(written,
			callerDataMutationRow{row.name, handing("[...entries]"), nil},
			callerDataMutationRow{row.name + ", of the caller's", handing("entries"),
				[]string{"call change(entries, [], names, run)"}},
		)
	}
	callerDataMutationRunRows(test, written)
}

// A helper may read the list, take parts of it, copy it, or choose it out of two.
func TestAValueThatIsRead(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare function tag(parts: TemplateStringsArray, ...given: unknown[]): string;",
	}, []callerDataMutationLeavingRow{
		{"nothing more", ""},
		{"its length", "use(items.length);"},
		{"an element", "use(items[0]);"},
		{"a copy", "use([...items]); use({ ...items });"},
		{"a loop", "for(const each of items) use(each);"},
		{"what a pattern takes", "const [first, ...others] = items; use([first, others]);"},
		{"what a pattern takes that is assigned to", "let first: unknown; [first] = items; use(first);"},
		{"what it's compared with", "if(!items || items === other || typeof items === 'string') use(1);"},
		{"what is chosen by it", "use(items ? 1 : 2); use(items && 1);"},
		{"a word made of it", "use(`${items}`);"},
		{"a tag it's handed to", "use(tag`${items}`);"},
		{"a tag handed its length", "use(tag`${items.length}`);"},

		{"one of two", "use(names.length > 1 ? items : other);"},
		{"the other of two", "use(names.length > 1 ? other : items);"},
		{"what `??` or `||` gives", "use(items ?? other);"},
		{"what `&&` gives", "use(names && items);"},
		{"what a comma gives", "use((names.pop, items));"},
		{"what an assignment gives", "let held: unknown; use(held = items);"},
		{"with a cast around it", "use((items as unknown)!);"},
		{"it's thrown", "if(names.length > 9) throw items;"},
		{"its length is thrown", "if(names.length > 9) throw items.length;"},
	})
}

// It may hand the list to a function of the file, to one declared somewhere else, or to one it was handed.
func TestAValueHandedToAFunction(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"let held: EntryInterface[] = [];",
		"declare const ready: Promise<void>;",
		"declare function runAll(list: EntryInterface[]): void;",
		"function countOf(list: EntryInterface[]): number { return list.length; }",
		"function firstOf([first]: EntryInterface[]): unknown { return first; }",
		"function keep(list: EntryInterface[]): void { held = list; }",
		"function keepLater(list: EntryInterface[]): void { const mine = list; keep(mine); }",
		"function pass(list: EntryInterface[]): EntryInterface[] { return list; }",
		"function passOn(list: EntryInterface[]): EntryInterface[] { const mine = pass(list); return mine; }",
		"function pick(list: EntryInterface[], left: EntryInterface[]): EntryInterface[] { use(left.length); return list; }",
		"function all(...lists: EntryInterface[][]): number { return lists.length; }",
		"function second(count: number, list: EntryInterface[]): number { return count + list.length; }",
		"function third(one: number, two: number, list: EntryInterface[]): void { use([one > two, list]); }",
		"function given(list: EntryInterface[]): void { use(arguments); }",
		"async function later(list: EntryInterface[]): Promise<void> { await ready; use(list.length); }",
		"function* walk(list: EntryInterface[]): Generator<number> { yield list.length; }",
		"class Shelf {",
		"    show(list: EntryInterface[]): number { return list.length; }",
		"    private count(list: EntryInterface[]): number { return list.length; }",
		"    static sizeOf(list: EntryInterface[]): number { return new Shelf().count(list); }",
		"}",
	}, []callerDataMutationLeavingRow{
		{"one declared somewhere else", "runAll(items);"},
		{"one declared somewhere else, handed a copy", "runAll([...items]);"},
		{"one the helper is handed", "(run as (given: unknown) => number)(items);"},
		{"one the helper is handed, given an element", "use(run(items[0]!));"},
		{"a new object of a class", "new Error('late', { cause: items });"},

		{"one of the file that reads it", "use(countOf(items));"},
		{"one of the file that takes it apart", "use(firstOf(items));"},
		{"one of the file that keeps it", "keep(items);"},
		{"one of the file that hands it to one that keeps it", "keepLater(items);"},
		{"one of the file that gives it back, whose answer is handed on", "use(pass(items));"},
		{"one of the file that gives back another's answer", "use(passOn(items));"},
		{"one of the file that gives it back, whose answer is read", "use(passOn(items).length);"},
		{"one of the file that gives back the other list", "use(pick(other, items));"},
		{"one of the file that gives back this one of two", "use(pick(items, other));"},
		{"one of the file that takes a list of them", "use(all(items));"},
		{"after a spread of two, so it lands further on than it stands",
			"const pair: [number, number] = [1, 2]; third(...pair, items);"},
		{"in the second place", "use(second(1, items));"},
		{"one that reads its `arguments`", "given(items);"},
		{"one that goes on after the call", "void later(items);"},
		{"a generator", "use(walk(items));"},
		{"a method that a subclass may change", "use(new Shelf().show(items));"},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a `structuredClone` handed in", []string{
			"function turn(items: number[], structuredClone: (given: number[]) => unknown): number { items.reverse(); structuredClone(items); return 1; }",
			"use(turn([1], use));",
		}, nil},
		{"a private method", []string{
			"export class Shelf {",
			"    private count(list: number[]): number { return list.length; }",
			"    private turn(items: number[]): number { items.reverse(); return this.count(items); }",
			"    show(): void { use(this.turn([1])); }",
			"}",
		}, nil},
		{"an asynchronous one that is waited for", []string{
			"declare const ready: Promise<void>;",
			"async function later(list: number[]): Promise<number> { await ready; return list.length; }",
			"async function turn(items: number[]): Promise<number> { items.reverse(); return await later(items); }",
			"void turn([1]);",
		}, nil},
		{"an asynchronous one that gives it back, whose answer is waited for and handed on", []string{
			"declare const ready: Promise<void>;",
			"async function later(list: number[]): Promise<number[]> { await ready; return list; }",
			"async function turn(items: number[]): Promise<void> { items.reverse(); use(await later(items)); }",
			"void turn([1]);",
		}, nil},
	})
}

// It may put the list in another list, an object, a field or a variable of somebody else's, where it's found again. A
// new list that's changed there is the calling function's own to have changed.
func TestAValueThatIsPutSomewhere(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"let held: unknown;",
		"const kept: unknown[] = [];",
		"const byName = new Map<string, unknown>();",
		"const shelf: { items: EntryInterface[] } = { items: [] };",
	}, []callerDataMutationLeavingRow{
		{"a variable of the module's", "held = items;"},
		{"a variable of the module's, only where it's empty", "held ??= items;"},
		{"a variable of the module's given a copy", "held = [...items];"},
		{"a variable of its own", "let mine = items; mine = mine.slice(); use(mine.length);"},
		{"a variable of its own, declared first", "let mine: EntryInterface[]; mine = items; mine.pop();"},
		{"a variable of its own that is handed on", "const mine = items; use(mine);"},
		{"a variable of its own, declared first, that is handed on", "let mine: unknown; mine = items; use(mine);"},
		{"a field", "shelf.items = items;"},
		{"a field given a copy", "shelf.items = items.slice();"},
		{"an object", "const box = { list: items }; use(box.list.length);"},
		{"an object, by its own name", "const box = { items }; use(box.items.length);"},
		{"an object given an element", "use({ first: items[0] });"},
		{"a list", "use([items].length);"},
		{"a list of the module's", "kept.push(items);"},
		{"a list of the module's given its elements", "kept.push(...items);"},
		{"a Map of the module's", "byName.set('a', items);"},
		{"a Map of the module's, as what's looked for", "use(kept.includes(items));"},
		{"an object of the module's, by `Object.assign`", "Object.assign(shelf, { items });"},
		{"an object given its elements by `Object.assign`", "use(Object.assign({}, items));"},
		{"an object of the module's, through `Reflect`", "Reflect.set(shelf, 'items', items);"},
		{"an object's prototype", "use(Object.setPrototypeOf({}, items));"},
		{"a new list, by `new Array`", "use(new Array(items));"},
		{"a new Set of its elements", "use(new Set(items));"},
		{"a list it's joined to", "use(other.concat(items));"},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a list an object is joined to", []string{
			"function settle(entry: EntryInterface, others: EntryInterface[]): void { entry.status = ''; use(others.concat(entry)); }",
			"settle({ status: 'a', position: 0 }, []);",
		}, nil},
		{"a variable of the function around it", []string{
			"export function dealt(): unknown {",
			"    let last: unknown;",
			"    const turn = (items: number[]): void => { items.reverse(); last = items; use(1); };",
			"    turn([1]);",
			"    return last;",
			"}",
		}, nil},
		{"the object's own field", []string{
			"export class Shelf {",
			"    items: number[] = [];",
			"    private fill(items: number[]): void { items.reverse(); this.items = items; }",
			"    show(): void { this.fill([1]); }",
			"}",
		}, nil},
		{"it's yielded", []string{
			"function* walk(items: number[]): Generator<number[]> { items.reverse(); yield items; }",
			"for(const each of walk([1])) use(each);",
		}, nil},
		{"an element is yielded", []string{
			"function* walk(items: number[]): Generator<number> { items.reverse(); yield items[0]!; }",
			"for(const each of walk([1])) use(each);",
		}, nil},
	})
}

// It may leave the list to a function that runs at once, or to one that runs after the call, a timer's or a listener's.
func TestAFunctionThatUsesTheValue(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare function setTimeout(run: () => void, wait: number): number;",
		"declare const button: { addEventListener(name: string, run: () => void): void };",
		"declare const ready: Promise<void>;",
		"const runs: (() => unknown)[] = [];",
	}, []callerDataMutationLeavingRow{
		{"a timer's", "setTimeout(() => { items.pop(); }, 0);"},
		{"a timer's that uses a number read before",
			"const count = items.length; setTimeout(() => use(count), 0);"},
		{"a listener's", "button.addEventListener('click', () => use(items.length));"},
		{"one that is given back", "return () => items.length;"},
		{"one that is kept", "runs.push(() => items.length);"},
		{"one a reduce starts from", "use(names.reduce((made: unknown) => made, () => items.length));"},
		{"a promise's", "void ready.then(() => use(items.length));"},
		{"a getter", "use({ get size() { return items.length; } });"},
		{"a class's field", "use(class { size = items.length; });"},

		{"a callback run at once", "names.forEach(() => { items.pop(); });"},
		{"a callback run at once for each element made", "Array.from(names, () => items.pop());"},
		{"a callback run at once for each part of a word",
			"names.join().replace(/a/gu, () => `${items.length}`);"},
		{"a callback run at once that gives it back", "use(names.map(() => items));"},
		{"a callback run at once whose answer is thrown away", "names.forEach(() => items.reverse());"},
		{"a callback that waits", "names.forEach(async () => { await ready; items.pop(); });"},
		{"a callback in a callback", "names.forEach((name) => names.forEach(() => items.pop()));"},
		{"a timer's in a callback", "names.forEach(() => setTimeout(() => items.pop(), 0));"},

		{"one of its own", "const swap = (): void => { items.pop(); }; swap();"},
		{"one of its own, declared", "swap(); function swap(): void { items.pop(); }"},
		{"one of its own that calls itself", "const drop = (): void => { if(items.pop()) drop(); }; drop();"},
		{"one of its own handed to a timer", "const drop = (): void => { items.pop(); }; setTimeout(drop, 0);"},
		{"one of its own a timer's calls", "const drop = (): void => { items.pop(); }; setTimeout(() => drop(), 0);"},
		{"one of its own that waits",
			"const drop = async (): Promise<void> => { await ready; items.pop(); }; void drop();"},
		{"one of its own that gives it back", "const get = () => items; use(get());"},
		{"one of its own that is handed it, and reads it later as well",
			"const count = (list: unknown[]) => list.length + items.length; count(items); setTimeout(() => count(names), 0);"},
	})
}

// It may call the list's own methods, some of which give the list back or hand the whole of it to a callback.
func TestAMethodOfTheValuesOwn(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare const ready: Promise<void>;",
		"declare function byPosition(one: EntryInterface, other: EntryInterface): number;",
		"declare const isNew: boolean;",
		"declare function isShown(each: EntryInterface): boolean;",
		"declare function isShownIn(each: EntryInterface, at?: number, all?: EntryInterface[]): boolean;",
		"declare function isShownAmong(...given: unknown[]): boolean;",
		"declare function shownBy(each: EntryInterface): string;",
		"declare function shownBy(each: EntryInterface, at: number, all: EntryInterface[]): number;",
		"declare function shownAt(least: number): (each: EntryInterface) => boolean;",
		"declare const loose: any;",
		"declare function sumAt(sum: number, each: EntryInterface, at: number): number;",
		"declare function sumIn(sum: number, each: EntryInterface, at: number, all?: EntryInterface[]): number;",
		"function isKept(each: EntryInterface): boolean { return each.position > 0; }",
		"function show(each: EntryInterface, at: number, all: EntryInterface[]): void { use(all); }",
		"function showAll(this: void): void { use(arguments); }",
	}, []callerDataMutationLeavingRow{
		{"a change", "items.push(other[0]!); items.length = 1;"},
		{"the list that a sort gives back", "use(items.sort());"},
		{"the list that a sort gives back, changed again", "items.sort().reverse();"},
		{"a new list", "use(items.filter((each) => each.position > 0));"},
		{"what goes through it", "use(items.values());"},
		{"what goes through it, in a loop", "for(const [at, each] of items.entries()) use([at, each]);"},
		{"what goes through it, spread", "use([...items.keys()]);"},
		{"what goes through it, a step at a time", "use(items.values().next());"},
		{"one reached by brackets", "items['pop']();"},
		{"one that isn't called", "use(items.pop);"},

		{"a callback that takes the list and hands it on", "items.forEach((each, at, all) => use(all));"},
		{"a callback that takes the list and reads it",
			"use(items.filter((each, at, all) => all.indexOf(each) === at));"},
		{"a reduce that takes the list and hands it on",
			"use(items.reduce((sum, each, at, all) => { use(all); return sum; }, 0));"},
		{"a reduce that takes the place alone",
			"use(items.reduce((sum, each, at) => { use(at); return sum; }, 0));"},
		{"a callback that takes everything", "items.forEach((...given) => use(given));"},
		{"a callback that takes everything and hands on the list alone", "items.forEach((...given) => use(given[2]));"},
		{"a callback that reads its `arguments`", "items.forEach(function (): void { use(arguments); });"},
		{"a callback that takes the list and waits",
			"items.forEach(async (each, at, all) => { await ready; use(all.length); });"},
		{"a function of the file that takes an element", "use(items.filter(isKept));"},
		{"a function of the file that takes the list", "items.forEach(show);"},
		{"a function of the file that reads its `arguments`", "items.forEach(showAll);"},
		{"a function of the language's", "use(items.map(String));"},
		{"a function of the language's that takes everything", "use(items.map(Array));"},
		{"a function declared somewhere else that takes an element", "use(items.filter(isShown));"},
		{"a function declared somewhere else that may take the list", "use(items.filter(isShownIn));"},
		{"a function declared somewhere else that takes everything", "use(items.filter(isShownAmong));"},
		{"a function declared somewhere else, one of whose ways takes the list", "use(items.map(shownBy));"},
		{"one of two functions declared somewhere else", "use(items.filter(isNew ? isShown : isShownIn));"},
		{"an `any`", "use(items.map(loose));"},
		{"what a function gives, which takes an element", "use(items.filter(shownAt(1)));"},
		{"a reduce's function that takes the place", "use(items.reduce(sumAt, 0));"},
		{"a reduce's function that may take the list", "use(items.reduce(sumIn, 0));"},
		{"a function it's handed that takes an element", "use(items.map(run));"},
		{"a function declared somewhere else that puts it in order", "items.sort(byPosition);"},
	})
	// keep is a helper that is handed a callback of a type, and a function that hands it a new list.
	keep := func(run string) []string {
		return []string{
			"type RunType = " + run + ";",
			"function keep(items: string[], run: RunType): string[] { items.sort(); return items.filter(run); }",
			"export function kept(names: string[], run: RunType): string[] { return keep([...names], run); }",
		}
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a callback handed in, that takes an element", keep("(each: string) => boolean"), nil},
		{"a callback handed in, with a third that may be left out",
			keep("(each: string, at?: number, all?: string[]) => boolean"), nil},
		{"a callback handed in, that takes everything", keep("(...given: unknown[]) => boolean"), nil},
		{"a callback handed in, that is an `any`", keep("any"), nil},
		{"a Set, which gives itself back", []string{
			"function mark(seen: Set<string>, names: string[]): number { names.forEach((name) => seen.add(name)); return seen.size; }",
			"use(mark(new Set(), ['a']));",
		}, nil},
		{"a Set, handed to its own callback", []string{
			"function mark(seen: Set<string>): number { seen.add('a'); seen.forEach((name, again, all) => use(all)); return seen.size; }",
			"use(mark(new Set()));",
		}, nil},
		{"a method of the project's, which is handed the value as its `this`", []string{
			"interface OptionsInterface { size: number; log(): void }",
			"function fill(options: OptionsInterface): number { options.size = 1; options.log(); return options.size; }",
			"export function filled(options: OptionsInterface): number { return fill({ ...options }); }",
		}, nil},
	})
}

// It may hand the list to the language's own functions, which read it, give it back or put it in something else.
func TestAFunctionOfTheLanguagesHandedTheValue(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare const Shelf: { keys(list: unknown): string[] };",
	}, []callerDataMutationLeavingRow{
		{"Object.keys", "use(Object.keys(items)); use(Object.entries(items));"},
		{"a `keys` of the project's", "use(Shelf.keys(items));"},
		{"Array.from and Array.isArray", "use(Array.from(items)); use(Array.isArray(items));"},
		{"JSON.stringify", "use(JSON.stringify(items)); use(JSON.stringify(items, null, 4));"},
		{"JSON.stringify with a function", "JSON.stringify(items, (key, value) => { use(value); return 1; });"},
		{"structuredClone", "use(structuredClone(items));"},
		{"String", "use(String(items));"},
		{"Object, which gives it back", "use(Object(items));"},
		{"Object.freeze", "Object.freeze(items);"},
		{"Object.freeze, whose answer is handed on", "use(Object.freeze(items));"},
		{"Object.assign onto it", "Object.assign(items, [other[0]]);"},
		{"Object.assign onto it, whose answer is handed on", "use(Object.assign(items, [other[0]]));"},
		{"Reflect.set on it", "Reflect.set(items, 0, other[0]);"},
		{"Object.create", "use(Object.create(items));"},
		{"Promise.resolve", "use(Promise.resolve(items));"},
		{"a Proxy", "use(new Proxy(items, {}));"},
		{"a WeakRef", "use(new WeakRef(items));"},
	})
}

// Whether a helper gives nothing back, gives something else or prints as well never decides it. Whose the value is
// does.
func TestAHelperThatDoesMoreIsJudgedAtItsCalls(test *testing.T) {
	test.Parallel()

	const shuffle = "function shuffle<Item>(items: Item[], random: () => number): Item[] {\n" +
		"    for(let last = items.length - 1; last > 0; last -= 1) {\n" +
		"        const other = Math.floor(random() * (last + 1));\n" +
		"        const held = items[last]!; items[last] = items[other]!; items[other] = held;\n" +
		"    }\n" +
		"    return items;\n" +
		"}"
	const log = "function log(names: string[]): void { names.sort(); for(const name of names) use(name); }"
	inFunction := func(statements ...string) string {
		return "export function dealt(names: string[]): unknown { " + strings.Join(statements, " ") + " }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a shuffle that is handed its chance", []string{
			shuffle, inFunction("return shuffle([...names], Math.random);"),
		}, nil},
		{"a shuffle that is handed its chance, and the caller's list", []string{
			shuffle, inFunction("return shuffle(names, Math.random);"),
		}, []string{"call shuffle(names, Math.random)"}},
		{"a shuffle whose list is read again", []string{
			shuffle,
			inFunction("const kept = [...names]; const next = shuffle(kept, Math.random); return [kept, next];"),
		}, nil},
		{"a shuffle whose chance reads the list", []string{
			shuffle, inFunction("const kept = [...names]; return shuffle(kept, () => kept.length);"),
		}, nil},

		{"it prints and gives nothing back", []string{log, inFunction("log([...names]); return 1;")}, nil},
		{"it prints and gives nothing back, handed the caller's", []string{log, inFunction("log(names); return 1;")},
			[]string{"call log(names)"}},
		{"it prints and gives nothing back, and the list is read again", []string{
			log, inFunction("const kept = [...names]; log(kept); return kept;"),
		}, nil},

		{"what it puts under a property, which the module keeps", []string{
			"let held: unknown;",
			"function add(cart: CartInterface, item: EntryInterface): void { cart.items = [...cart.items]; held = cart.items; cart.items.push(item); }",
			"export function added(cart: CartInterface, item: EntryInterface): unknown { add({ ...cart }, item); return held; }",
		}, nil},
		{"its default is what the module holds", []string{
			"const held = [1, 2];",
			"function turn(items: number[] = held): number { items.reverse(); return items.length; }", "use(turn());",
		}, nil},
		{"its default is what the module holds, and every call hands over a new one", []string{
			"const held = [1, 2];",
			"function turn(items: number[] = held): number { items.reverse(); return items.length; }",
			"use(turn([1]));",
		}, nil},
	})
}
