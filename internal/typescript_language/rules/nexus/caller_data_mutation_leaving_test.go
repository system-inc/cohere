package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationLeavingRow is what a helper does with the list it turns around, beside turning it, and whether the
// list stays inside.
type callerDataMutationLeavingRow struct {
	name    string
	line    string
	isQuiet bool
}

// callerDataMutationRunLeavingRows puts each row's line into a helper that turns a list around and is only ever handed
// new ones. declared is what the lines can use beside the helper's parameters. A list that leaves has the turn
// reported, and whatever else the line changes in it.
func callerDataMutationRunLeavingRows(
	test *testing.T,
	declared []string,
	rows []callerDataMutationLeavingRow,
) {
	test.Helper()
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(append(
				declared[:len(declared):len(declared)],
				"type RunType = (each: EntryInterface) => number;",
				"function change(items: EntryInterface[], other: EntryInterface[], names: string[], run: RunType): unknown {",
				"    items.reverse();",
				"    "+row.line,
				"    return names.length;",
				"}",
				"export function changed(entries: EntryInterface[], names: string[], run: RunType): unknown {",
				"    return change([...entries], entries, names, run);",
				"}",
			)...))
			if row.isQuiet {
				rule_testing.ExpectClean(test, result)
				return
			}
			text := result.SourceFile.Text()
			if !slices.ContainsFunc(result.Diagnostics, func(diagnostic rule.Diagnostic) bool {
				return text[diagnostic.Range.Pos():diagnostic.Range.End()] == "items.reverse"
			}) {
				test.Errorf("want the turn reported, got %d findings", len(result.Diagnostics))
			}
		})
	}
}

// Reading the list, taking parts of it and copying it leave it inside, whoever is handed what was taken.
func TestAValueThatIsOnlyReadStaysInside(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare function tag(parts: TemplateStringsArray, ...given: unknown[]): string;",
	}, []callerDataMutationLeavingRow{
		{"nothing more", "", true},
		{"its length", "use(items.length);", true},
		{"an element", "use(items[0]);", true},
		{"a copy", "use([...items]); use({ ...items });", true},
		{"a loop", "for(const each of items) use(each);", true},
		{"what a pattern takes", "const [first, ...others] = items; use([first, others]);", true},
		{"what a pattern takes that is assigned to", "let first: unknown; [first] = items; use(first);", true},
		{"what it's compared with", "if(!items || items === other || typeof items === 'string') use(1);", true},
		{"what is chosen by it", "use(items ? 1 : 2); use(items && 1);", true},
		{"a word made of it", "use(`${items}`);", true},
		{"a tag it's handed to", "use(tag`${items}`);", false},
		{"a tag handed its length", "use(tag`${items.length}`);", true},

		{"one of two", "use(names.length > 1 ? items : other);", false},
		{"the other of two", "use(names.length > 1 ? other : items);", false},
		{"what `??` or `||` gives", "use(items ?? other);", false},
		{"what `&&` gives", "use(names && items);", false},
		{"what a comma gives", "use((names.pop, items));", false},
		{"what an assignment gives", "let held: unknown; use(held = items);", false},
		{"with a cast around it", "use((items as unknown)!);", false},
		{"it's thrown", "if(names.length > 9) throw items;", false},
		{"its length is thrown", "if(names.length > 9) throw items.length;", true},
	})
}

// A list handed to a function that can't be read is handed on, and one the helper is handed can't be. A function of the
// file is followed, and one that keeps the list, goes on after its call or can't be followed hands it on as well.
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
		{"one declared somewhere else", "runAll(items);", false},
		{"one declared somewhere else, handed a copy", "runAll([...items]);", true},
		{"one the helper is handed", "(run as (given: unknown) => number)(items);", false},
		{"one the helper is handed, given an element", "use(run(items[0]!));", true},
		{"a new object of a class", "new Error('late', { cause: items });", false},

		{"one of the file that reads it", "use(countOf(items));", true},
		{"one of the file that takes it apart", "use(firstOf(items));", true},
		{"one of the file that keeps it", "keep(items);", false},
		{"one of the file that hands it to one that keeps it", "keepLater(items);", false},
		{"one of the file that gives it back, whose answer is handed on", "use(pass(items));", false},
		{"one of the file that gives back another's answer", "use(passOn(items));", false},
		{"one of the file that gives it back, whose answer is read", "use(passOn(items).length);", true},
		{"one of the file that gives back the other list", "use(pick(other, items));", true},
		{"one of the file that gives back this one of two", "use(pick(items, other));", false},
		{"one of the file that takes a list of them", "use(all(items));", false},
		{"after a spread of two, so it lands further on than it stands",
			"const pair: [number, number] = [1, 2]; third(...pair, items);", false},
		{"in the second place", "use(second(1, items));", true},
		{"one that reads its `arguments`", "given(items);", false},
		{"one that goes on after the call", "void later(items);", false},
		{"a generator", "use(walk(items));", false},
		{"a method that a subclass may change", "use(new Shelf().show(items));", false},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a `structuredClone` handed in", []string{
			"function turn(items: number[], structuredClone: (given: number[]) => unknown): number { items.reverse(); structuredClone(items); return 1; }",
			"use(turn([1], use));",
		}, []string{"items.reverse"}},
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
		}, []string{"items.reverse"}},
	})
}

// A list put in another list, an object, a field or a variable of somebody else's can be found there afterwards.
func TestAValueThatIsPutSomewhere(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"let held: unknown;",
		"const kept: unknown[] = [];",
		"const byName = new Map<string, unknown>();",
		"const shelf: { items: EntryInterface[] } = { items: [] };",
	}, []callerDataMutationLeavingRow{
		{"a variable of the module's", "held = items;", false},
		{"a variable of the module's, only where it's empty", "held ??= items;", false},
		{"a variable of the module's given a copy", "held = [...items];", true},
		{"a variable of its own", "let mine = items; mine = mine.slice(); use(mine.length);", true},
		{"a variable of its own, declared first", "let mine: EntryInterface[]; mine = items; mine.pop();", true},
		{"a variable of its own that is handed on", "const mine = items; use(mine);", false},
		{"a variable of its own, declared first, that is handed on", "let mine: unknown; mine = items; use(mine);",
			false},
		{"a field", "shelf.items = items;", false},
		{"a field given a copy", "shelf.items = items.slice();", true},
		{"an object", "const box = { list: items }; use(box.list.length);", false},
		{"an object, by its own name", "const box = { items }; use(box.items.length);", false},
		{"an object given an element", "use({ first: items[0] });", true},
		{"a list", "use([items].length);", false},
		{"a list of the module's", "kept.push(items);", false},
		{"a list of the module's given its elements", "kept.push(...items);", true},
		{"a Map of the module's", "byName.set('a', items);", false},
		{"a Map of the module's, as what's looked for", "use(kept.includes(items));", true},
		{"an object of the module's, by `Object.assign`", "Object.assign(shelf, { items });", false},
		{"an object given its elements by `Object.assign`", "use(Object.assign({}, items));", true},
		{"an object of the module's, through `Reflect`", "Reflect.set(shelf, 'items', items);", false},
		{"an object's prototype", "use(Object.setPrototypeOf({}, items));", false},
		{"a new list, by `new Array`", "use(new Array(items));", false},
		{"a new Set of its elements", "use(new Set(items));", true},
		{"a list it's joined to", "use(other.concat(items));", true},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a list an object is joined to", []string{
			"function settle(entry: EntryInterface, others: EntryInterface[]): void { entry.status = ''; use(others.concat(entry)); }",
			"settle({ status: 'a', position: 0 }, []);",
		}, []string{"entry.status"}},
		{"a variable of the function around it", []string{
			"export function dealt(): unknown {",
			"    let last: unknown;",
			"    const turn = (items: number[]): void => { items.reverse(); last = items; use(1); };",
			"    turn([1]);",
			"    return last;",
			"}",
		}, []string{"items.reverse"}},
		{"the object's own field", []string{
			"export class Shelf {",
			"    items: number[] = [];",
			"    private fill(items: number[]): void { items.reverse(); this.items = items; }",
			"    show(): void { this.fill([1]); }",
			"}",
		}, []string{"items.reverse"}},
		{"it's yielded", []string{
			"function* walk(items: number[]): Generator<number[]> { items.reverse(); yield items; }",
			"for(const each of walk([1])) use(each);",
		}, []string{"items.reverse"}},
		{"an element is yielded", []string{
			"function* walk(items: number[]): Generator<number> { items.reverse(); yield items[0]!; }",
			"for(const each of walk([1])) use(each);",
		}, nil},
	})
}

// A function that uses the list may run after the call. One that runs at once, and one of the helper's own that is only
// called from where the call still runs, don't.
func TestAFunctionThatUsesTheValue(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare function setTimeout(run: () => void, wait: number): number;",
		"declare const button: { addEventListener(name: string, run: () => void): void };",
		"declare const ready: Promise<void>;",
		"const runs: (() => unknown)[] = [];",
	}, []callerDataMutationLeavingRow{
		{"a timer's", "setTimeout(() => { items.pop(); }, 0);", false},
		{"a timer's that uses a number read before",
			"const count = items.length; setTimeout(() => use(count), 0);", true},
		{"a listener's", "button.addEventListener('click', () => use(items.length));", false},
		{"one that is given back", "return () => items.length;", false},
		{"one that is kept", "runs.push(() => items.length);", false},
		{"one a reduce starts from", "use(names.reduce((made: unknown) => made, () => items.length));", false},
		{"a promise's", "void ready.then(() => use(items.length));", false},
		{"a getter", "use({ get size() { return items.length; } });", false},
		{"a class's field", "use(class { size = items.length; });", false},

		{"a callback run at once", "names.forEach(() => { items.pop(); });", true},
		{"a callback run at once for each element made", "Array.from(names, () => items.pop());", true},
		{"a callback run at once for each part of a word",
			"names.join().replace(/a/gu, () => `${items.length}`);", true},
		{"a callback run at once that gives it back", "use(names.map(() => items));", false},
		{"a callback run at once whose answer is thrown away", "names.forEach(() => items.reverse());", true},
		{"a callback that waits", "names.forEach(async () => { await ready; items.pop(); });", false},
		{"a callback in a callback", "names.forEach((name) => names.forEach(() => items.pop()));", true},
		{"a timer's in a callback", "names.forEach(() => setTimeout(() => items.pop(), 0));", false},

		{"one of its own", "const swap = (): void => { items.pop(); }; swap();", true},
		{"one of its own, declared", "swap(); function swap(): void { items.pop(); }", true},
		{"one of its own that calls itself", "const drop = (): void => { if(items.pop()) drop(); }; drop();", true},
		{"one of its own handed to a timer", "const drop = (): void => { items.pop(); }; setTimeout(drop, 0);", false},
		{"one of its own a timer's calls", "const drop = (): void => { items.pop(); }; setTimeout(() => drop(), 0);",
			false},
		{"one of its own that waits",
			"const drop = async (): Promise<void> => { await ready; items.pop(); }; void drop();", false},
		{"one of its own that gives it back", "const get = () => items; use(get());", false},
		{"one of its own that is handed it, and reads it later as well",
			"const count = (list: unknown[]) => list.length + items.length; count(items); setTimeout(() => count(names), 0);",
			false},
	})
}

// The list's own methods change it or read it. What gives the list back, or goes through it as it's asked, is the list
// still, and every method but a sort hands the whole list to its callback after the element and its place.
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
		{"a change", "items.push(other[0]!); items.length = 1;", true},
		{"the list that a sort gives back", "use(items.sort());", false},
		{"the list that a sort gives back, changed again", "items.sort().reverse();", true},
		{"a new list", "use(items.filter((each) => each.position > 0));", true},
		{"what goes through it", "use(items.values());", false},
		{"what goes through it, in a loop", "for(const [at, each] of items.entries()) use([at, each]);", true},
		{"what goes through it, spread", "use([...items.keys()]);", true},
		{"what goes through it, a step at a time", "use(items.values().next());", false},
		{"one reached by brackets", "items['pop']();", false},
		{"one that isn't called", "use(items.pop);", true},

		{"a callback that takes the list and hands it on", "items.forEach((each, at, all) => use(all));", false},
		{"a callback that takes the list and reads it",
			"use(items.filter((each, at, all) => all.indexOf(each) === at));", true},
		{"a reduce that takes the list and hands it on",
			"use(items.reduce((sum, each, at, all) => { use(all); return sum; }, 0));", false},
		{"a reduce that takes the place alone",
			"use(items.reduce((sum, each, at) => { use(at); return sum; }, 0));", true},
		{"a callback that takes everything", "items.forEach((...given) => use(given));", false},
		{"a callback that takes everything and hands on the list alone", "items.forEach((...given) => use(given[2]));",
			false},
		{"a callback that reads its `arguments`", "items.forEach(function (): void { use(arguments); });", false},
		{"a callback that takes the list and waits",
			"items.forEach(async (each, at, all) => { await ready; use(all.length); });", false},
		{"a function of the file that takes an element", "use(items.filter(isKept));", true},
		{"a function of the file that takes the list", "items.forEach(show);", false},
		{"a function of the file that reads its `arguments`", "items.forEach(showAll);", false},
		{"a function of the language's", "use(items.map(String));", true},
		{"a function of the language's that takes everything", "use(items.map(Array));", false},
		{"a function declared somewhere else that takes an element", "use(items.filter(isShown));", true},
		{"a function declared somewhere else that may take the list", "use(items.filter(isShownIn));", false},
		{"a function declared somewhere else that takes everything", "use(items.filter(isShownAmong));", false},
		{"a function declared somewhere else, one of whose ways takes the list", "use(items.map(shownBy));", false},
		{"one of two functions declared somewhere else", "use(items.filter(isNew ? isShown : isShownIn));", false},
		{"an `any`", "use(items.map(loose));", false},
		{"what a function gives, which takes an element", "use(items.filter(shownAt(1)));", true},
		{"a reduce's function that takes the place", "use(items.reduce(sumAt, 0));", true},
		{"a reduce's function that may take the list", "use(items.reduce(sumIn, 0));", false},
		{"a function it's handed that takes an element", "use(items.map(run));", true},
		{"a function declared somewhere else that puts it in order", "items.sort(byPosition);", true},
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
			keep("(each: string, at?: number, all?: string[]) => boolean"), []string{"items.sort"}},
		{"a callback handed in, that takes everything", keep("(...given: unknown[]) => boolean"),
			[]string{"items.sort"}},
		{"a callback handed in, that is an `any`", keep("any"), []string{"items.sort"}},
		{"a Set, which gives itself back", []string{
			"function mark(seen: Set<string>, names: string[]): number { names.forEach((name) => seen.add(name)); return seen.size; }",
			"use(mark(new Set(), ['a']));",
		}, nil},
		{"a Set, handed to its own callback", []string{
			"function mark(seen: Set<string>): number { seen.add('a'); seen.forEach((name, again, all) => use(all)); return seen.size; }",
			"use(mark(new Set()));",
		}, []string{"seen.add"}},
		{"a method of the project's, which is handed the value as its `this`", []string{
			"interface OptionsInterface { size: number; log(): void }",
			"function fill(options: OptionsInterface): number { options.size = 1; options.log(); return options.size; }",
			"export function filled(options: OptionsInterface): number { return fill({ ...options }); }",
		}, []string{"options.size"}},
	})
}

// The language's own functions read what they're handed or give it back, and a few put it in something else.
func TestAFunctionOfTheLanguagesHandedTheValue(test *testing.T) {
	test.Parallel()

	callerDataMutationRunLeavingRows(test, []string{
		"declare const Shelf: { keys(list: unknown): string[] };",
	}, []callerDataMutationLeavingRow{
		{"Object.keys", "use(Object.keys(items)); use(Object.entries(items));", true},
		{"a `keys` of the project's", "use(Shelf.keys(items));", false},
		{"Array.from and Array.isArray", "use(Array.from(items)); use(Array.isArray(items));", true},
		{"JSON.stringify", "use(JSON.stringify(items)); use(JSON.stringify(items, null, 4));", true},
		{"JSON.stringify with a function", "JSON.stringify(items, (key, value) => { use(value); return 1; });", false},
		{"structuredClone", "use(structuredClone(items));", true},
		{"String", "use(String(items));", true},
		{"Object, which gives it back", "use(Object(items));", false},
		{"Object.freeze", "Object.freeze(items);", true},
		{"Object.freeze, whose answer is handed on", "use(Object.freeze(items));", false},
		{"Object.assign onto it", "Object.assign(items, [other[0]]);", true},
		{"Object.assign onto it, whose answer is handed on", "use(Object.assign(items, [other[0]]));", false},
		{"Reflect.set on it", "Reflect.set(items, 0, other[0]);", true},
		{"Object.create", "use(Object.create(items));", false},
		{"Promise.resolve", "use(Promise.resolve(items));", false},
		{"a Proxy", "use(new Proxy(items, {}));", false},
		{"a WeakRef", "use(new WeakRef(items));", false},
	})
}

// Whether a helper gives nothing back, gives something else or prints as well never decides it. Whose the value is
// does.
func TestAHelperThatDoesMoreIsQuietWhereNobodyCanSee(test *testing.T) {
	test.Parallel()

	const shuffle = "function shuffle<Item>(items: Item[], random: () => number): Item[] {\n" +
		"    for(let last = items.length - 1; last > 0; last -= 1) {\n" +
		"        const other = Math.floor(random() * (last + 1));\n" +
		"        const held = items[last]!; items[last] = items[other]!; items[other] = held;\n" +
		"    }\n" +
		"    return items;\n" +
		"}"
	const shuffled = "items[last]"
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
		}, []string{shuffled, "items[other]"}},
		{"a shuffle whose list is read again", []string{
			shuffle,
			inFunction("const kept = [...names]; const next = shuffle(kept, Math.random); return [kept, next];"),
		}, []string{shuffled, "items[other]"}},
		{"a shuffle whose chance reads the list", []string{
			shuffle, inFunction("const kept = [...names]; return shuffle(kept, () => kept.length);"),
		}, []string{shuffled, "items[other]"}},

		{"it prints and gives nothing back", []string{log, inFunction("log([...names]); return 1;")}, nil},
		{"it prints and gives nothing back, handed the caller's", []string{log, inFunction("log(names); return 1;")},
			[]string{"names.sort"}},
		{"it prints and gives nothing back, and the list is read again", []string{
			log, inFunction("const kept = [...names]; log(kept); return kept;"),
		}, []string{"names.sort"}},

		{"what it puts under a property, which the module keeps", []string{
			"let held: unknown;",
			"function add(cart: CartInterface, item: EntryInterface): void { cart.items = [...cart.items]; held = cart.items; cart.items.push(item); }",
			"export function added(cart: CartInterface, item: EntryInterface): unknown { add({ ...cart }, item); return held; }",
		}, []string{"cart.items.push"}},
		{"its default is what the module holds", []string{
			"const held = [1, 2];",
			"function turn(items: number[] = held): number { items.reverse(); return items.length; }", "use(turn());",
		}, []string{"items.reverse"}},
		{"its default is what the module holds, and every call hands over a new one", []string{
			"const held = [1, 2];",
			"function turn(items: number[] = held): number { items.reverse(); return items.length; }",
			"use(turn([1]));",
		}, nil},
	})
}
