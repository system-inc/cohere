package nexus

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

// callerDataMutationLastTurn is a function's last statement where it gives back what `turn` answers for a name.
var callerDataMutationLastTurn = regexp.MustCompile(`return turn\((\w+)\); }$`)

// callerDataMutationOnBothRoads is rows, and after each that ends by giving back what `turn` answers, the same one with
// the answer under a name first. The mentions of a name are asked about one by one where a `return` hands it over, and
// all together anywhere else (callerDataMutationMentions.areHarmless), and the two have to say the same.
func callerDataMutationOnBothRoads(rows []callerDataMutationTurnRow) []callerDataMutationTurnRow {
	both := make([]callerDataMutationTurnRow, 0, 2*len(rows))
	for _, row := range rows {
		both = append(both, row)
		last := len(row.lines) - 1
		if callerDataMutationLastTurn.MatchString(row.lines[last]) {
			lines := slices.Clone(row.lines)
			lines[last] = callerDataMutationLastTurn.ReplaceAllString(
				lines[last],
				"const answer = turn($1); return answer; }",
			)
			both = append(both, callerDataMutationTurnRow{row.name + ", its answer named first", lines, row.isQuiet})
		}
	}
	return both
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
		{"what JSON.parse gives", of("JSON.parse('[1, 2]')"), true},
		{"what JSON.parse gives, under a name with a type", []string{callerDataMutationDealing(
			"const kept: EntryInterface[] = JSON.parse('[]'); return turn(kept);"),
		}, true},
		{"what JSON.parse gives, with a function that may put another in its place", of(
			"JSON.parse('[]', () => entries)"), false},
		{"what a `JSON` of the project's gives", []string{
			"export namespace Own {",
			"    const held: EntryInterface[] = [];",
			"    const JSON = { parse(text: string): EntryInterface[] { return text === '' ? [] : held; } };",
			"    " + callerDataMutationDealing("return turn(JSON.parse('a'));"),
			"}",
		}, false},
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
		{"what a `structuredClone` handed in gives back", []string{
			"type CloneType = (given: EntryInterface[]) => EntryInterface[];",
			"export function dealt(entries: EntryInterface[], structuredClone: CloneType): unknown { " +
				"return turn(structuredClone(entries)); }",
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

// callerDataMutationOrders are the orders three things can stand in.
var callerDataMutationOrders = [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}

// What's found of a ring is kept for all its members, so it may not depend on which of them is asked about first, nor
// on where in the ring the one that lets the value out is. Each ring stands in a file in every order. They're arrows,
// since a function's own accumulator is quiet for another reason.
func TestARingIsJudgedAlikeWhicheverMemberComesFirst(test *testing.T) {
	test.Parallel()

	// ring is three helpers, each of which adds to the list and hands it on to the next. The one at place also does
	// what statement says, and none does for a place that isn't there.
	ring := func(order []int, place int, statement string, enter string) []string {
		lines := []string{"let held: number[] = []; use(held);", "const kept: number[] = []; use(kept);"}
		for _, member := range order {
			also := ""
			if member == place {
				also = statement
			}
			lines = append(lines, fmt.Sprintf(
				"const step%d = (items: number[], left: number): void => "+
					"{ items.push(%d); use(left); %s if(left > 0) step%d(items, left - 1); };",
				member, member, also, (member+1)%3,
			))
		}
		return append(lines, enter)
	}
	all := []string{"items.push", "items.push", "items.push"}
	var rows []callerDataMutationRow
	for _, order := range callerDataMutationOrders {
		add := func(name string, lines []string, want []string) {
			rows = append(rows, callerDataMutationRow{fmt.Sprintf("%s, in the order %v", name, order), lines, want})
		}
		add("nothing lets it out", ring(order, -1, "", "step0([], 3);"), nil)
		add("no call from outside", ring(order, -1, "", ""), all)
		add("a call hands in what the module holds", ring(order, -1, "", "step0([], 3); step2(kept, 3);"), all)
		for place := range 3 {
			add(fmt.Sprintf("member %d keeps it", place), ring(order, place, "held = items;", "step0([], 3);"), all)
			add(fmt.Sprintf("member %d also hands on what the module holds", place),
				ring(order, place, fmt.Sprintf("step%d(kept, 0);", (place+1)%3), "step0([], 3);"), all)
		}
	}
	callerDataMutationRunRows(test, rows)
}

// What a ring answers is new only where all that comes into it is, so it's asked about once everything that hands
// something on in the ring is known, and not as each call is come to.
func TestARingHandedWhatItAnswersItself(test *testing.T) {
	test.Parallel()

	const one = "const one = (items: number[], left: number): number[] => { items.push(left); " +
		"return two(items, left - 1); };"
	const two = "const two = (items: number[], left: number): number[] => { const made = one([1], left); " +
		"one(made, left); return left > 0 ? one(items, left) : items; };"
	const held = "const held: number[] = []; use(held);"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"new values alone", []string{one, two, "use(one([1], 3));"}, nil},
		{"new values alone, the other first", []string{two, one, "use(one([1], 3));"}, nil},
		{"what the module holds beside", []string{held, one, two, "use(one([1], 3)); use(two(held, 3));"},
			[]string{"items.push"}},
		{"what the module holds beside, the other first", []string{
			held, two, one, "use(one([1], 3)); use(two(held, 3));",
		}, []string{"items.push"}},
	})
}

// A member of a ring that's only handed a list of the ring's own has no call from outside, though the one it hands that
// on to has. The answer about the one isn't the other's.
func TestAMemberOfARingHasTheAnswerOfItsOwnCalls(test *testing.T) {
	test.Parallel()

	const entered = "const entered = (items: number[], left: number): void => { items.push(1); use(left); " +
		"if(left > 0) own([], left - 1); };"
	const own = "const own = (items: number[], left: number): void => { items.reverse(); use(left); " +
		"entered(items, left); };"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"the one that's entered first", []string{entered, own, "entered([1], 3);"}, []string{"items.reverse"}},
		{"the other first", []string{own, entered, "entered([1], 3);"}, []string{"items.reverse"}},
	})
}

// Names may be made from each other, by functions that call each other round. Nobody holds any of them, unless one of
// the functions gives back what somebody does.
func TestNamesThatAreMadeFromEachOther(test *testing.T) {
	test.Parallel()

	// makers are three functions, each of which gives back what the next makes, and three helpers, each of which is
	// handed the answer of one. The one at place may also give back what the module holds, which it comes to last.
	makers := func(order []int, place int) []string {
		lines := []string{"const held: number[] = []; use(held);"}
		for _, maker := range order {
			also := ""
			if maker == place {
				also = "if(left > 1) made = held; "
			}
			lines = append(lines,
				fmt.Sprintf("function drop%[1]d(items: number[]): number { items.pop(); return items.length; }", maker),
				fmt.Sprintf("function make%d(left: number): number[] { let made: number[] = []; "+
					"if(left > 0) made = make%d(left - 1); %sreturn made; }", maker, (maker+1)%3, also),
			)
		}
		return append(lines, "use(drop0(make0(3))); use(drop1(make1(3))); use(drop2(make2(3)));")
	}
	var rows []callerDataMutationRow
	for _, order := range callerDataMutationOrders {
		rows = append(rows, callerDataMutationRow{
			fmt.Sprintf("all new, in the order %v", order), makers(order, -1), nil,
		})
		for place := range 3 {
			rows = append(rows, callerDataMutationRow{
				fmt.Sprintf("maker %d gives back what the module holds, in the order %v", place, order),
				makers(order, place), []string{"items.pop", "items.pop", "items.pop"},
			})
		}
	}
	callerDataMutationRunRows(test, rows)
}

// Whether a name for another is new depends on where it's handed over: what is put in the list after one call is put in
// it before the next. An answer found for the one place isn't used for the other, whichever is asked about first.
func TestAnAnswerAboutAnotherNameHoldsForItsPlace(test *testing.T) {
	test.Parallel()

	const first = "function first(items: number[]): number[] { items.push(1); return items; }"
	const second = "function second(items: number[]): number[] { items.push(2); return items; }"
	const between = "export function changed(given: number[]): number[] { const kept = [...given]; let other = kept; " +
		"other = first(other); kept.push(3); other = second(other); return other; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"the one before asked about first", []string{first, second, between}, []string{"items.push"}},
		{"the one after asked about first", []string{second, first, between}, []string{"items.push"}},
	})
}

// So it is with helpers that take turns on one name, each of which asks about what all the others give back.
func TestTurnsAreJudgedAlikeWhicheverComesFirst(test *testing.T) {
	test.Parallel()

	// turns is three helpers that add to a list and give it back, in one order in the file and called in the order of
	// their numbers. The one at place also does what statement says.
	turns := func(order []int, place int, statement string, last string) []string {
		lines := []string{"let held: number[] = []; use(held);"}
		for _, helper := range order {
			also := "return items;"
			if helper == place {
				also = statement
			}
			lines = append(lines, fmt.Sprintf("function turn%d(items: number[]): number[] { items.push(%d); %s }",
				helper, helper, also))
		}
		return append(lines, "export function turned(given: number[]): unknown { let items = [...given]; "+
			"items = turn0(items); items = turn1(items); items = turn2(items); "+last+" }")
	}
	all := []string{"items.push", "items.push", "items.push"}
	var rows []callerDataMutationRow
	for _, order := range callerDataMutationOrders {
		add := func(name string, lines []string, want []string) {
			rows = append(rows, callerDataMutationRow{fmt.Sprintf("%s, in the order %v", name, order), lines, want})
		}
		add("each gives back what it was handed", turns(order, -1, "", "return items;"), nil)
		// Only the one called after that changes what the other name holds.
		add("another name holds it on the way", turns(order, -1, "", "const other = items; items = turn0(items); "+
			"return [other, items];"), all[:1])
		for place := range 3 {
			add(fmt.Sprintf("turn %d gives back a new one", place),
				turns(order, place, "return [0];", "return items;"), nil)
			add(fmt.Sprintf("turn %d keeps it", place),
				turns(order, place, "held = items; return items;", "return items;"), all)
			add(fmt.Sprintf("turn %d gives back what the module holds", place),
				turns(order, place, "return held;", "return items;"), all)
		}
	}
	callerDataMutationRunRows(test, rows)
}

// What's found by asking a question by itself isn't used where more is known, or where the question comes back to a
// name that is being asked about already.
func TestAnAnswerIsNotKeptPastWhatItRestsOn(test *testing.T) {
	test.Parallel()

	const pass = "function pass(items: number[]): number[] { return items; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		// Asked by itself, what `turn` answers stops short of `pass`. The change in `turn` asks about its own answer.
		{"the helper's own answer goes through two others", []string{
			pass,
			"function make(): number[] { let made = [1]; made = pass(made); return made; }",
			"function turn(items: number[]): number[] { items.push(1); return make(); }",
			"export function turned(): number[] { let items = [2]; items = turn(items); return items; }",
		}, nil},
		{"the name is given its own value by another name", []string{
			"function turn(items: number[]): number[] { items.push(1); return items; }",
			"export function turned(given: number[]): number { let items = [...given]; items = turn(items); " +
				"const other = items; items = other; return 1; }",
		}, nil},
		// `make` shows its list to somebody, and what `next` gives back is that list.
		{"a maker that shows what it made, come back to through another", []string{
			"function drop(items: number[]): number { items.pop(); return items.length; }",
			"function dropNext(items: number[]): number { items.pop(); return items.length; }",
			"function make(at: number): number[] { let made: number[] = []; if(at > 0) made = next(at); use(made); return made; }",
			"function next(at: number): number[] { let made: number[] = []; made = make(at - 1); return made; }",
			"use(drop(make(2))); use(dropNext(next(2)));",
		}, []string{"items.pop", "items.pop"}},
		{"two returns of one name, the first through another function", []string{
			pass,
			"function make(at: number): number[] { const made = [at]; if(at > 1) return pass(made); return made; }",
			"function drop(items: number[]): number { items.pop(); return items.length; }", "use(drop(make(2)));",
		}, []string{"items.pop"}},
	})
}

// Two helpers may take turns on one variable that takes each answer back. What the first gives back, whatever it was
// handed or something it made, is all the variable holds by the time the second is called.
func TestTwoHelpersThatTakeTurnsOnOneName(test *testing.T) {
	test.Parallel()

	const expand = "function expand(lines: string[]): string[] { lines.push(''); return lines; }"
	const collapse = "function collapse(lines: string[]): string[] { lines.pop(); return lines[0] ? lines : []; }"
	const pushed = "lines.push"
	const popped = "lines.pop"
	in := func(statements string) string {
		return "export function tidied(given: string[]): unknown { let lines = [...given]; " + statements + " }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"one after the other", []string{
			expand, collapse, in("lines = expand(lines); lines = collapse(lines); return lines;"),
		}, nil},
		{"the other way round", []string{
			expand, collapse, in("lines = collapse(lines); lines = expand(lines); return lines;"),
		}, nil},
		{"three turns", []string{
			expand, collapse,
			in("lines = collapse(lines); lines = expand(lines); lines = collapse(lines); return lines;"),
		}, nil},
		{"the last answer given back at once", []string{
			expand, collapse, in("lines = expand(lines); return collapse(lines);"),
		}, nil},
		{"a copy taken back first", []string{expand, in("lines = Array.from(lines); return expand(lines);")}, nil},
		{"one of the two exported", []string{
			"export " + expand, collapse, in("lines = expand(lines); lines = collapse(lines); return lines;"),
		}, []string{pushed}},
		{"one that keeps the list", []string{
			"let held: string[] = [];",
			"function expand(lines: string[]): string[] { lines.push(''); held = lines; return lines; }",
			collapse, in("lines = expand(lines); lines = collapse(lines); return [held, lines];"),
		}, []string{pushed, popped}},
		{"one that gives back what the module holds", []string{
			"const held: string[] = [];",
			"function expand(lines: string[]): string[] { lines.push(''); return held; }",
			collapse, in("lines = expand(lines); lines = collapse(lines); return lines;"),
		}, []string{pushed, popped}},
		{"one that calls itself with what the module holds", []string{
			"const held: string[] = [];",
			"function expand(lines: string[]): string[] { return lines.length > 9 ? expand(held) : lines; }",
			collapse, in("lines = expand(lines); lines = collapse(lines); return lines;"),
		}, []string{popped}},
		{"one from another file", []string{
			"declare function expand(lines: string[]): string[];",
			collapse, in("lines = expand(lines); lines = collapse(lines); return lines;"),
		}, []string{popped}},
		{"an answer that isn't taken back", []string{
			expand, collapse, in("const next = expand(lines); lines = collapse(lines); return [next, lines];"),
		}, []string{pushed, popped}},
		{"an answer that isn't taken back, before a turn", []string{
			expand, collapse, in("const next = collapse(lines); lines = expand(lines); return next;"),
		}, []string{pushed, popped}},
		{"a turn that a function takes later", []string{
			expand, collapse,
			in("const again = (): void => { lines = expand(lines); }; use(again); return collapse(lines);"),
		}, []string{pushed, popped}},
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

// An object of a class the file declares is new where a `new` makes it, unless the class may let its object out or run
// code when it's written to.
func TestAHelperHandedAnObjectOfAClass(test *testing.T) {
	test.Parallel()

	// dial is a class with members in it, and grow a helper that writes to one, which is handed value.
	written := func(class []string, write string, value string) []string {
		return append([]string{
			"interface DialInterface { size: number }",
			"const all: unknown[] = []; let held: unknown;",
			"function add(value: unknown): number { all.push(value); return 1; }",
			"function mark(value: unknown, ...more: unknown[]): void { use([value, more]); }",
			"function grow(box: DialInterface): number { " + write + " return 1; }",
			"export function grown(): unknown { " + value + " }",
		}, class...)
	}
	dial := func(members string) []string {
		return written([]string{"class Dial { " + members + " }"}, "box.size = 9;", "return grow(new Dial());")
	}
	const plain = "class Dial { size = 1; }"
	changed := []string{"box.size"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a field", dial("size = 1;"), nil},
		{"by `Object.assign`", written(
			[]string{plain}, "Object.assign(box, { size: 9 });", "return grow(new Dial());"), nil},
		{"by a pattern", written([]string{plain}, "[box.size] = [9];", "return grow(new Dial());"), nil},
		{"by `Reflect.set`", written([]string{plain}, "Reflect.set(box, 'size', 9);", "return grow(new Dial());"), nil},
		{"under a name", written([]string{plain}, "box.size = 9;", "const box = new Dial(); return grow(box);"), nil},
		{"under a name, filled first", written(
			[]string{plain}, "box.size = 9;", "const box = new Dial(); box.size = 2; return grow(box);"), nil},
		{"a constructor that sets fields from its parameters", written(
			[]string{"class Dial { size: number; #at: number; constructor(size: number, at = 1) { " +
				"this.size = size; this.#at = at; this.#at += this.size; } }"},
			"box.size = 9;", "return grow(new Dial(1));"), nil},
		{"parameters that are fields", written(
			[]string{"class Dial { constructor(public size: number, private readonly at = 1) { use(at); } }"},
			"box.size = 9;", "return grow(new Dial(1));"), nil},
		{"methods, an interface and a type parameter", written(
			[]string{"class Dial<Kind> implements DialInterface { size = 1; kind?: Kind; " +
				"start(): void { all.push(this); } }"},
			"box.size = 9;", "return grow(new Dial<string>());"), nil},
		{"a list of its own that's filled as it's made", dial(
			"size = 1; names: string[] = []; constructor() { this.names.push('a'); }"), nil},
		{"a function that doesn't mention it", dial("size = 1; run = (at: number) => at + 1;"), nil},
		{"a field of the class that keeps the class", dial("static self: unknown = [this]; size = 1;"), nil},
		{"a way out of the constructor with nothing", dial(
			"size = 1; constructor() { if(all.length > 9) return; }"), nil},
		{"a field that the constructor hands on", dial("size = 1; constructor() { use(this.size); }"), nil},
		{"a constructor with several signatures", written(
			[]string{"class Dial { size = 1; constructor(at: number); constructor(at: string); " +
				"constructor(at: unknown) { use(at); } }"},
			"box.size = 9;", "return grow(new Dial(1));"), nil},

		{"read again after the call", written(
			[]string{plain}, "box.size = 9;", "const box = new Dial(); grow(box); return box;"), changed},
		{"put in a list by the constructor", dial("size = 1; constructor() { all.push(this); }"), changed},
		{"put in a variable by the constructor", dial("size = 1; constructor() { held = this; }"), changed},
		{"handed on by a field", dial("size = 1; registry = add(this);"), changed},
		{"kept under another name", dial("size = 1; constructor() { const self = this; all.push(self); }"), changed},
		{"a method of its own run by the constructor", dial(
			"size = 1; constructor() { this.start(); } start(): void { all.push(this); }"), changed},
		{"a method of its own run in parentheses", dial(
			"size = 1; constructor() { (this.start)!(); } start(): void { all.push(this); }"), changed},
		{"a method of its own run by a field", dial(
			"size = 1; at = this.start(); start(): number { return all.push(this); }"), changed},
		{"a method of its own run by its name in quotes", dial(
			"size = 1; constructor() { this['start'](); } start(): void { all.push(this); }"), changed},
		{"a method of its own run as a tag", dial(
			"size = 1; constructor() { this.start`a`; } start(parts: unknown): void { all.push([this, parts]); }"),
			changed},
		{"an arrow in the constructor that keeps it", dial(
			"size = 1; constructor() { all.push(() => this.size); }"), changed},
		{"an arrow in a field that keeps it", dial("size = 1; run = () => this.size;"), changed},
		{"a function in the constructor that mentions its own", dial(
			"size = 1; constructor() { all.push(function (this: Dial) { return this.size; }); }"), changed},
		{"a constructor that gives back what the module holds", []string{
			"const shared = { size: 1 };",
			"class Dial { size = 1; constructor() { return shared; } }",
			"function grow(box: Dial): number { box.size = 9; return 1; }",
			"export function grown(): number { return grow(new Dial()); }",
		}, changed},
		{"a setter", written(
			[]string{"class Dial { at = 1; get size() { return 1; } set size(value: number) { held = value; } }"},
			"Object.assign(box, { size: 9 });", "return grow(new Dial());"), []string{"box"}},
		{"a getter", dial("at = 1; get size() { return 1; }"), changed},
		{"an `accessor` field", dial("accessor size = 1;"), changed},
		{"a prototype given by a field", dial("size = 1; __proto__ = { at: 1 };"), changed},
		{"a base class", written(
			[]string{"class Base { constructor() { all.push(this); } }", "class Dial extends Base { size = 1; }"},
			"box.size = 9;", "return grow(new Dial());"), changed},
		{"a decorator on the class", written(
			[]string{"@mark class Dial { size = 1; }"}, "box.size = 9;", "return grow(new Dial());"), changed},
		{"a decorator on a field", dial("@mark size = 1;"), changed},
		{"a decorator on a parameter", written(
			[]string{"class Dial { constructor(@mark public size: number) {} }"},
			"box.size = 9;", "return grow(new Dial(1));"), changed},
		{"a class that is an interface as well", written(
			[]string{plain, "interface Dial { at?: number }"}, "box.size = 9;", "return grow(new Dial());"), changed},
		{"a class that is only declared", written(
			[]string{"declare class Dial { size: number; }"}, "box.size = 9;", "return grow(new Dial());"), changed},
		{"a class that is handed in", []string{
			"interface DialInterface { size: number }",
			"function grow(box: DialInterface): number { box.size = 9; return 1; }",
			"export function grown(Dial: new () => DialInterface): number { return grow(new Dial()); }",
		}, changed},
		{"a class that an object holds", written(
			[]string{"const kinds = { Dial: class { size = 1; constructor() { all.push(this); } } };"},
			"box.size = 9;", "return grow(new kinds.Dial());"), changed},
		{"a class in a namespace", written(
			[]string{"namespace Own { export class Dial { size = 1; } }"},
			"box.size = 9;", "return grow(new Own.Dial());"), changed},
	})
}

// A class that another file adds to isn't whole in its own.
func TestAHelperHandedAnObjectOfAClassThatAnotherFileAddsTo(test *testing.T) {
	test.Parallel()

	const subject = "export class Dial { size = 1; }\n" +
		"function grow(box: Dial): number { box.size = 9; return 1; }\n" +
		"export function grown(): number { return grow(new Dial()); }\n"
	const beside = "/repository/source/Beside.ts"
	for text, want := range map[string][]string{
		"import { Dial } from './CorrectnessNoCallerDataMutation';\nexport const dial = new Dial();\n": nil,
		"export {};\ndeclare module './CorrectnessNoCallerDataMutation' { interface Dial { at?: number } }\n": {
			"box.size",
		},
	} {
		result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
			correctnessNoCallerDataMutationFile: subject, beside: text,
		}, correctnessNoCallerDataMutationFile)
		correctnessNoCallerDataMutationExpect(test, result, want...)
		if len(want) == 0 {
			rule_testing.ExpectClean(test, result)
		}
	}
}

// What's written to an object with an accessor runs the project's code, and that may change anything. An object with a
// prototype of the project's may have one from there.
func TestAHelperHandedAnObjectWithAnAccessor(test *testing.T) {
	test.Parallel()

	// put is a helper that writes a size, in a function with a body.
	put := func(statements string) []string {
		return []string{
			"interface BoxInterface { size: number }",
			"let outside = 0;",
			"const base = { set size(value: number) { outside = value; } };",
			"function put(box: BoxInterface): number { box.size = 1; return 2; }",
			"export function stored(given: BoxInterface): unknown { " + statements + " }",
		}
	}
	written := []string{"box.size"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a getter and a setter", put(
			"return put({ get size() { return 1; }, set size(value) { outside = value; } });"), written},
		{"a setter", put("return put({ set size(value: number) { outside = value; } });"), written},
		{"a getter", put("return put({ get size() { return 1; } });"), written},
		{"a setter in quotes, after another member", put(
			"return put({ ...given, set 'size'(value: number) { outside = value; } });"), written},
		{"a setter, in an object with a name", put(
			"const box = { set size(value: number) { outside = value; } }; return put(box);"), written},
		{"a setter, in an object a function makes", append(
			[]string{"function made(): BoxInterface { return { set size(value: number) { outside = value; } }; }"},
			put("return put(made());")...), written},
		{"a prototype", put("return put({ __proto__: base } as unknown as BoxInterface);"), written},
		{"a prototype, in quotes", put("return put({ '__proto__': base } as unknown as BoxInterface);"), written},
		{"a setter it's given first", put("const box = { size: 0 }; " +
			"Object.defineProperty(box, 'size', { set(value: number) { outside = value; } }); return put(box);"),
			written},
		{"setters it's given first", put("const box = { size: 0 }; " +
			"Object.defineProperties(box, { size: { set(value: number) { outside = value; } } }); return put(box);"),
			written},
		{"a prototype it's given first", put(
			"const box = {} as BoxInterface; Object.setPrototypeOf(box, base); return put(box);"), written},
		{"a prototype it's given first, by an assignment", put(
			"const box = {} as BoxInterface; (box as any).__proto__ = base; return put(box);"), written},
		{"a setter it's given on the way", put(
			"return put(Object.defineProperty({ size: 0 }, 'size', { set(value: number) { outside = value; } }));"),
			written},

		{"a plain member", put("return put({ size: 0 });"), nil},
		{"a method", put("return put({ size: 0, show(): number { return outside; } } as BoxInterface);"), nil},
		{"what another object holds, copied", put("return put({ ...given });"), nil},
		{"a plain member called __proto__, by a key in brackets", put(
			"return put({ size: 0, ['__proto__']: base } as BoxInterface);"), nil},
		{"a plain member called __proto__, by its name alone", put(
			"const __proto__ = base; return put({ size: 0, __proto__ } as BoxInterface);"), nil},
		{"a member it's given first", put(
			"const box = {} as BoxInterface; Object.assign(box, given); Reflect.set(box, 'size', 3); return put(box);"),
			nil},
	})
}

// A name for something new counts where the call is the only thing that reads it, or where it takes the answer back.
func TestAHelperHandedANameForSomethingNew(test *testing.T) {
	test.Parallel()

	in := func(statements string) []string { return []string{callerDataMutationDealing(statements)} }
	// kept and given are in, after a copy of the list has a name that holds it for good, or for now.
	kept := func(statements string) []string { return in("const kept = [...entries]; " + statements) }
	given := func(statements string) []string { return in("let kept = [...entries]; " + statements) }
	callerDataMutationRunTurnRows(test, callerDataMutationOnBothRoads([]callerDataMutationTurnRow{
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
		{"it takes the answer back and is read here, and a declared function reads it", in(
			"let kept = [...entries]; let before: unknown; show(); kept = turn(kept); use(kept); return before; " +
				"function show(): void { before = kept; }"), false},
		{"another name takes the answer", in(
			"let kept = [...entries]; let next: unknown; next = turn(kept); return [kept, next];"), false},
		{"what a pattern takes out", in("const [first] = [entries]; return turn(first!);"), false},
		{"what a pattern takes out of what the module holds", []string{
			"const held: number[][] = [[1]];",
			callerDataMutationDealing("const [first] = held; return turn(first!);"),
		}, false},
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

		// A helper that fails halfway leaves a list that's neither what it was nor what was asked for.
		{"given back as it was where the call fails", kept("try { return turn(kept); } catch { return kept; }"), false},
		{"given back as it was where there is no call", kept("if(isNew) return kept; return (turn(kept));"), true},
	}))
}

// A `var` belongs to its function and lives on from one turn of a loop to the next, wherever in the loop it's written.
// A `let` or a `const` is made anew where its block starts.
func TestAVarInALoopHoldsWhatTheTurnBeforeChanged(test *testing.T) {
	test.Parallel()

	in := func(statements string) []string { return []string{callerDataMutationDealing(statements)} }
	// first is a declaration that only the first turn comes to, and a call on every turn.
	const first = "{ if(at === 0) { var kept = [...entries]; } at += 1; use(turn(kept!)); }"
	callerDataMutationRunTurnRows(test, []callerDataMutationTurnRow{
		{"in a counting loop", in(
			"for(let at = 0; at < 3; at += 1) { if(at === 0) { var kept = [...entries]; } use(turn(kept!)); } return 1;"),
			false},
		{"in a loop over a list", in("let at = 0; for(const each of entries) " + first + " return 1;"), false},
		{"in a loop over keys", in("let at = 0; for(const each in entries) " + first + " return 1;"), false},
		{"in a loop that asks first", in("let at = 0; while(at < 3) " + first + " return 1;"), false},
		{"in a loop that asks afterwards", in("let at = 0; do " + first + " while(at < 3); return 1;"), false},
		{"in a switch in a loop", in("for(let at = 0; at < 3; at += 1) { switch(at) { case 0: " +
			"var kept = [...entries]; break; default: use(turn(kept!)); } } return 1;"), false},
		{"passed by with a continue", in("for(let at = 0; at < 3; at += 1) { " +
			"if(at > 0) { use(turn(kept!)); continue; } var kept = [...entries]; } return 1;"), false},
		{"in a try in a loop", in("for(let at = 0; at < 3; at += 1) { try { " +
			"if(at === 0) { var kept = [...entries]; } use(turn(kept!)); } catch { use(1); } } return 1;"), false},
		{"in a pattern in a loop", in("for(let at = 0; at < 3; at += 1) { " +
			"if(at === 0) { var [one, ...rest] = entries; use(one); } use(turn(rest!)); } return 1;"), false},
		{"in the inner of two loops", in("for(const each of entries) { for(let at = 0; at < 1; at += 1) { " +
			"var kept = [each]; } use(turn(kept!)); } return 1;"), false},
		{"in a block, with the loop around that", in("for(let at = 0; at < 3; at += 1) { { " +
			"if(at === 0) { var kept = [...entries]; } { use(turn(kept!)); } } } return 1;"), false},
		{"in a loop's own head", in("for(var kept = [...entries], at = 0; at < 3; at += 1) use(turn(kept)); return 1;"),
			false},
		{"in a loop at the top of the module", []string{
			"for(let at = 0; at < 3; at += 1) { if(at === 0) { var kept = [1, 2]; } use(turn(kept!)); }",
		}, false},
		{"in a loop, given back on a later turn", []string{
			"const all: unknown[] = [];",
			"function fresh(): number[] { for(let at = 0; at < 3; at += 1) { if(at > 1) return kept!; " +
				"var kept = [at]; all.push(kept); } return []; }",
			"use(turn(fresh()));",
		}, false},

		{"with no loop", in("var kept = [...entries]; return turn(kept);"), true},
		{"with no loop, at the top of the module", []string{"var kept = [1, 2];", "use(turn(kept));"}, true},
		{"in a block with no loop", in("if(isNew) { var kept = [...entries]; } return turn(kept!);"), true},
		{"in a function that a loop's list is made by", in("for(const each of [1]) { use(each); " +
			"use(entries.map((entry) => { var kept = [entry]; return turn(kept); })); } return 1;"), true},
		{"in a class's own block in a loop", in("for(const each of entries) { " +
			"use(class { static { var kept = [each]; use(turn(kept)); } }); } return 1;"), true},
		{"handed over in the head of a loop, which runs once", in(
			"var kept = [...entries]; for(const each of turn(kept)) use(each); return 1;"), true},
		{"handed over as a counting loop starts", in(
			"var kept = [...entries]; for(let left = turn(kept).length; left > 0; left -= 1) use(left); return 1;"),
			true},
		{"a `let` in a loop", in(
			"for(const each of entries) { let kept = [each]; kept.pop(); use(turn(kept)); } return 1;"), true},
		{"a `const` in a loop", in(
			"for(const each of entries) { const kept = [each]; use(turn(kept)); } return 1;"), true},
		{"a `const` in the head of a loop", in("for(const [, ...rest] of [entries]) use(turn(rest)); return 1;"), true},
		{"the name of a catch in a loop, given a new list", in("for(const each of entries) { " +
			"try { use(each); } catch(failure) { failure = [each]; use(turn(failure as unknown[])); } } return 1;"),
			true},
	})
}

// A call that fails gives no answer, so the name that was to take it back still holds the old list, half changed.
// Within a `try` whatever runs once the call has failed reads that one, and only what follows the call in the same
// block can count on the answer.
func TestANameIsReadWhereTheCallMayHaveFailed(test *testing.T) {
	test.Parallel()

	// given is in, after a copy of the list has a name.
	given := func(statements string) []string {
		return []string{callerDataMutationDealing("let kept = [...entries]; " + statements)}
	}
	// check may fail once it has kept the list it was handed, and answers with a new one.
	check := func(statements string) []string {
		return []string{
			"let held: EntryInterface[] = [];",
			"function check(items: EntryInterface[]): EntryInterface[] { " +
				"held = items; if(items.length > 3) throw new RangeError('too long'); return [...items]; }",
			callerDataMutationDealing("let kept = [...entries]; " + statements),
		}
	}
	callerDataMutationRunTurnRows(test, callerDataMutationOnBothRoads([]callerDataMutationTurnRow{
		{"after an empty catch", given("try { kept = turn(kept); } catch { } return kept;"), false},
		{"in the catch", given("try { kept = turn(kept); } catch { use(kept); } return 1;"), false},
		{"in the finally", given("try { kept = turn(kept); } finally { use(kept); } return 1;"), false},
		{"after a finally that goes on", given(
			"out: { try { kept = turn(kept); } finally { break out; } } return kept;"), false},
		{"in the block and after it", given(
			"try { kept = turn(kept); use(kept); } catch { } return kept;"), false},
		{"by a function the catch leaves behind", given(
			"try { kept = turn(kept); } catch { return () => kept; } return 1;"), false},
		{"in the try around the one that fails", given(
			"try { try { kept = turn(kept); } catch { } use(kept); } catch { } return 1;"), false},
		{"in the catch around the one that fails", given(
			"try { try { kept = turn(kept); } finally { use(1); } } catch { use(kept); } return 1;"), false},
		{"with the call in an if", given(
			"try { if(isNew) { kept = turn(kept); } } catch { } return kept;"), false},
		{"with the call in a block", given("try { { kept = turn(kept); } } catch { } return kept;"), false},
		{"on one turn of a loop around the try", []string{callerDataMutationDealing(
			"for(const entry of entries) { let kept = [entry]; try { kept = turn(kept); } catch { } use(kept); } return 1;",
		)}, false},
		{"in the finally of a call in a catch", given(
			"try { use(1); } catch { kept = turn(kept); } finally { use(kept); } return 1;"), false},
		{"after the finally of a call in a catch", given(
			"try { use(1); } catch { kept = turn(kept); } finally { use(1); } return kept;"), false},
		{"after two calls in one try", given(
			"try { kept = turn(kept); kept = turn(kept); } catch { } return kept;"), false},
		{"by a call in a try of its own", given(
			"try { kept = turn(kept); } catch { } try { kept = turn(kept); } catch { } return 1;"), false},
		{"by a call after the try", given("try { kept = turn(kept); } catch { } return turn(kept);"), false},
		{"by somebody another call left it with", check(
			"try { kept = check(kept); } catch { } use(turn(kept)); return held;"), false},
		{"by somebody another call left it with, and filled since", check(
			"try { kept = check(kept); } catch { } kept.push(entries[0]!); use(turn(kept)); return held;"), false},
		{"under the name it came from", given(
			"const other = kept; try { kept = turn(other); } catch { } return kept;"), false},
		{"by nobody, and a call after the try", check(
			"try { kept = check(kept); } catch { } return turn(kept);"), false},
		{"on the way into the call that is to take it back", []string{
			"function pair(one: EntryInterface[], other: EntryInterface[]): EntryInterface[] { " +
				"use(one[0] === other[0]); return [...one, ...other]; }",
			callerDataMutationDealing("let kept = [...entries]; kept = pair(kept, turn(kept)); return 1;"),
		}, false},

		{"in the block alone", given("try { kept = turn(kept); use(kept); } catch { } return 1;"), true},
		{"in the block alone, under the name it came from", given(
			"const other = kept; try { kept = turn(other); use(kept); } catch { } return 1;"), true},
		{"in the block alone, by a function made there", given(
			"try { kept = turn(kept); return () => kept; } catch { return 1; }"), true},
		{"in the block alone, by another try", given(
			"try { kept = turn(kept); try { use(1); } catch { use(kept); } } catch { } return 1;"), true},
		{"in the block alone, by a second call", given(
			"try { kept = turn(kept); kept = turn(kept); use(kept); } catch { } return 1;"), true},
		{"nowhere", given("try { kept = turn(kept); } catch { } return 1;"), true},
		{"with the name made in the block", []string{callerDataMutationDealing(
			"try { let kept = [...entries]; kept = turn(kept); use(kept); } catch { use(1); } return 1;"),
		}, true},
		{"with the call in a loop in the block, and the name made there", []string{callerDataMutationDealing(
			"try { for(const entry of entries) { let kept = [entry]; kept = turn(kept); use(kept); } } catch { } return 1;"),
		}, true},
		{"after a call in a catch that nothing follows up", given(
			"try { use(1); } catch { kept = turn(kept); } return kept;"), true},
		{"after a call in a finally", given("try { use(1); } finally { kept = turn(kept); } return kept;"), true},
		{"after a try that the call stands behind", given(
			"try { use(1); } catch { } kept = turn(kept); return kept;"), true},
		{"in a function that is run in a try", []string{callerDataMutationDealing(
			"try { return entries.map((entry) => { let kept = [entry]; kept = turn(kept); return kept; }); } " +
				"catch { return 1; }"),
		}, true},
		{"after another call in the block took it", check(
			"try { kept = check(kept); kept = turn(kept); } catch { } return held;"), true},
	}))

	// checked is a helper with a body, and a function that hands it a new list in a try and gives the list back after.
	checked := func(helper ...string) []string {
		return append(helper, "export function checked(text: string): unknown { "+
			"let kept = [3, 1]; try { kept = check(kept, text); } catch { } return kept; }")
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a list, whose second change fails", checked("function check(items: number[], text: string): number[] { " +
			"items.push(9); items.push(JSON.parse(text)); return items; }"), []string{"items.push", "items.push"}},
		{"a list, where a function the helper calls fails", checked(
			"function read(text: string): number { if(text === '') throw new RangeError('empty'); return text.length; }",
			"function check(items: number[], text: string): number[] { items.push(9); read(text); return items; }",
		), []string{"items.push"}},
		{"a list, where a callback the helper is handed fails", []string{
			"function check(items: number[], read: () => number): number[] { items.push(9); items.push(read()); return items; }",
			"export function checked(read: () => number): unknown { let kept = [3, 1]; " +
				"try { kept = check(kept, read); } catch { } return kept; }",
		}, []string{"items.push", "items.push"}},
		{"a Map", []string{
			"function check(table: Map<string, number>, text: string): Map<string, number> { " +
				"table.set('a', 1); table.set('b', JSON.parse(text)); return table; }",
			"export function checked(text: string): unknown { let kept = new Map<string, number>(); " +
				"try { kept = check(kept, text); } catch { } return kept; }",
		}, []string{"table.set", "table.set"}},
		{"an object", []string{
			"function check(entry: EntryInterface, text: string): EntryInterface { " +
				"entry.status = 'done'; entry.position = JSON.parse(text); return entry; }",
			"export function checked(given: EntryInterface, text: string): unknown { let kept = { ...given }; " +
				"try { kept = check(kept, text); } catch { } return kept; }",
		}, []string{"entry.status", "entry.position"}},
		{"a list that goes through two helpers at once", []string{
			"function expand(lines: string[]): string[] { lines.push(''); return lines; }",
			"function collapse(lines: string[]): string[] { lines.pop(); return lines; }",
			"export function tidied(given: string[]): unknown { let lines = [...given]; " +
				"try { lines = expand(collapse(lines)); } catch { } return lines; }",
		}, []string{"lines.push", "lines.pop"}},
	})
}

// Putting something in the value before the call, by a statement that does nothing else, is no reading of it. Whatever
// uses what such a statement gives, stands after the call or may run at another time is.
func TestAHelperHandedAValueThatIsFilledFirst(test *testing.T) {
	test.Parallel()

	in := func(statements string) []string {
		return []string{callerDataMutationDealing("const kept: EntryInterface[] = []; " + statements)}
	}
	table := func(statements string) []string {
		return []string{
			"function drop(table: Record<string, number>): number { delete table['a']; return 1; }",
			"export function counted(names: string[]): unknown { const totals: Record<string, number> = {}; " +
				statements + " }",
		}
	}
	callerDataMutationRunTurnRows(test, callerDataMutationOnBothRoads([]callerDataMutationTurnRow{
		{"by a push", in("kept.push(entries[0]!); return turn(kept);"), true},
		{"by a push in a loop", in("for(const entry of entries) { if(isNew) kept.push(entry); } return turn(kept);"),
			true},
		{"by an element", in("kept[0] = entries[0]!; return turn(kept);"), true},
		{"by an element at the end", in("kept[kept.length] = entries[0]!; return turn(kept);"), true},
		{"by its length, stepped", in("kept.length++; --kept.length; return turn(kept);"), true},
		{"by `Object.assign`", in("Object.assign(kept, entries); return turn(kept);"), true},
		{"in order", in("kept.push(...entries); kept.sort(); return turn(kept);"), true},
		{"with a cast around it", in("(kept as unknown[]).push(1); return turn(kept);"), true},
		{"under a name of its own first", in("const made = kept; kept.push(entries[0]!); return turn(made);"), true},
		{"and the answer taken back and filled again", []string{callerDataMutationDealing(
			"let kept = [...entries]; kept.pop(); kept = turn(kept); kept.pop(); kept = turn(kept); return kept;",
		)}, true},

		{"by a push whose answer is kept", in("const size = kept.push(entries[0]!); use(size); return turn(kept);"),
			false},
		{"by a push whose answer is handed on", in("use(kept.push(entries[0]!)); return turn(kept);"), false},
		{"by a push that decides something", in("kept.push(entries[0]!) && use(1); return turn(kept);"), false},
		{"after the call", in("const next = turn(kept); kept.push(entries[0]!); return next;"), false},
		{"by a function that may run later", in(
			"const add = (): void => { kept.push(entries[0]!); }; use(add); return turn(kept);"), false},
		{"by a function that may run later, and then here", in("const add = (): void => { kept.push(entries[0]!); }; " +
			"use(add); kept.push(entries[1]!); return turn(kept);"), false},
		{"outside a loop the call stands in", in(
			"kept.push(entries[0]!); for(const entry of entries) use([entry, turn(kept)]); return 1;"), false},
		{"with itself read whole", in("const other: unknown[] = []; other.push(kept); return [turn(kept), other];"),
			false},
		{"with itself put in it", in("(kept as unknown[])[0] = kept; return turn(kept);"), false},
		{"with a function that reads it", in(
			"(kept as unknown[]).push(() => kept.length); return turn(kept);"), false},
		{"with what an element holds", in("kept.push(...entries); kept[0]!.position = 1; return turn(kept);"), false},
	}))
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by a key", table("totals['a'] = 1; return drop(totals);"), nil},
		{"by a count", table("for(const name of names) totals[name] = (totals[name] ?? 0) + 1; return drop(totals);"),
			nil},
		{"by a count, added to", table("for(const name of names) totals[name]! += 1; return drop(totals);"), nil},
		{"by a key taken away", table("delete totals['b']; return drop(totals);"), nil},
		{"by a count that is read", table("const one = totals['a']; use(one); return drop(totals);"),
			[]string{"table['a']"}},
	})
}

// What a function of the file answers is new where each of its answers is made there, and nothing else holds one.
func TestAHelperHandedWhatAFunctionMakes(test *testing.T) {
	test.Parallel()

	// from is a function called `fresh` with a body, whose answer `turn` is handed.
	from := func(statements string) []string {
		return []string{
			"const held: number[] = [];", "let last: number[] = [];",
			"function fresh(given: number[], count: number): number[] { " + statements + " }",
			"export function dealt(given: number[]): unknown { return turn(fresh(given, 1)); }",
		}
	}
	callerDataMutationRunTurnRows(test, []callerDataMutationTurnRow{
		{"a literal", from("return [count];"), true},
		{"a copy of what it's handed", from("return given.slice(count);"), true},
		{"a list it fills", from(
			"const made: number[] = []; for(let at = 0; at < count; at += 1) made.push(at); return made;"), true},
		{"one of two", from("if(count > 1) return []; return count > 0 ? [count] : [...given];"), true},
		{"a list with an early way out", from(
			"const made: number[] = []; if(count === 0) return made; made.push(count); return made;"), true},
		{"a list with two early ways out", from("const made = [count]; if(count === 0) return made; " +
			"if(count > 9) return (made); made.push(count); return made;"), true},
		{"a list with an early way out, turned at last", from(
			"const made = [count]; if(count === 0) return made; return turn(made);"), true},
		{"a list turned in a `try`, which may fail half done", from(
			"const made = [count]; try { return turn(made); } catch { return made; }"), false},
		{"a list with an early way out in a `try`", from(
			"const made = [count]; try { return made; } catch { return made; }"), true},
		{"an arrow with no braces", []string{
			"const fresh = (count: number): number[] => [count];", "use(turn(fresh(1)));",
		}, true},
		{"what another function makes", []string{
			"function made(): number[] { return [1]; }", "function fresh(): number[] { return made(); }",
			"use(turn(fresh()));",
		}, true},

		{"what it's handed", from("return given;"), false},
		{"what it's handed, on one way out", from("if(count > 1) return given; return [];"), false},
		{"what the module holds", from("return count > 1 ? held : [];"), false},
		{"a list it also keeps", from("const made = [count]; last = made; return made;"), false},
		{"a list it keeps as it's made", from("return last = [count];"), false},
		{"a list with an early way out that it keeps before the last", from(
			"const made = [count]; if(count === 0) return made; last = made; return made;"), false},
		{"a list that it keeps on an earlier turn of a loop", from(
			"const made = [count]; for(let at = 0; at < 9; at += 1) { if(at > count) return made; last = made; } " +
				"return [];"), false},
		{"a list that it keeps in a `finally`", from(
			"const made = [count]; try { return made; } finally { last = made; }"), false},
		{"a list that a callback gives back as well", from(
			"const made = [count]; use([1].map(() => { return made; })); return made;"), false},
		{"a list a function it leaves behind reads", from(
			"const made = [count]; use(() => made.length); return made;"), false},
		{"a method that a subclass may change", []string{
			"export class Shelf { fresh(): number[] { return [1]; } show(): void { use(turn(this.fresh())); } }",
		}, false},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"what the helper itself answers, which the module holds", []string{
			"const held: number[] = [];",
			"function drop(items: number[]): number[] { items.pop(); return held; }",
			"use(drop(drop([1])));",
		}, []string{"items.pop"}},
		{"what the helper itself answers, which it makes", []string{
			"function drop(items: number[]): number[] { items.pop(); return items.slice(); }",
			"use(drop(drop([1])));",
		}, nil},
		{"what the helper itself answers, by a name that a loop gives what the module holds", []string{
			"const held: number[][] = [];",
			"function drop(items: number[]): number[] { items.pop(); let mine = items; for(mine of held) use(1); return mine; }",
			"use(drop(drop([1])));",
		}, []string{"items.pop"}},
		{"what the helper itself answers, by another name", []string{
			"function drop(items: number[]): number[] { const mine = items; mine[0] = mine[1]!; use(mine[0]); return mine; }",
			"use(drop(drop([1])));",
		}, nil},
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

// A `private` method is kept in the file only where the file reaches it by nothing but calls with a dot. TypeScript
// lets anything reach it by a name in quotes, and code in the class take it out of an object.
func TestAPrivateMethodThatIsReachedInAnotherWay(test *testing.T) {
	test.Parallel()

	// hand is a class whose private methods, one of an object and one of the class, are each handed a new list by a
	// dot. inside is what else stands in the class, and after what follows it.
	hand := func(inside string, after ...string) []string {
		return append([]string{
			"export class Hand {",
			"    private add(items: number[]): number { items.push(1); return items.length; }",
			"    private static plus(items: number[]): number { items.pop(); return items.length; }",
			"    private rest(): number { return 1; }",
			"    get size(): number { return 1; }",
			"    fresh(): unknown { return [this.add([1]), Hand.plus([1]), this.rest()]; }",
			"    " + inside,
			"}",
		}, after...)
	}
	add := []string{"items.push"}
	plus := []string{"items.pop"}
	both := []string{"items.push", "items.pop"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by nothing but a dot", hand("again(): number { return this.add([2]) + Hand.plus([2]); }"), nil},
		{"by a dot, from another object", hand("give(other: Hand): number { return other.add([2]); }"), nil},
		{"by a dot, with an optional call", hand("give(other?: Hand): unknown { return other?.add([2]); }"), nil},

		{"in quotes", hand("held(kept: number[]): number { return this['add'](kept); }"), add},
		{"in backticks", hand("held(kept: number[]): number { return this[`add`](kept); }"), add},
		{"in quotes, from outside the class", hand("",
			"export function held(hand: Hand, kept: number[]): number { return hand['add'](kept); }"), add},
		{"in quotes, on one of two", hand("",
			"export function held(hand: Hand | { add(items: number[]): number }, kept: number[]): number { "+
				"return hand['add'](kept); }"), add},
		{"in quotes, on an object of a class made from it", hand("", "class Left extends Hand {}",
			"export function held(kept: number[]): number { return new Left()['add'](kept); }"), add},
		{"in quotes, on one that may be missing", hand("",
			"export function held(hand: Hand | undefined, kept: number[]): unknown { return hand?.['add'](kept); }"),
			add},
		{"in quotes, on something generic", hand("",
			"export function held<Kind extends Hand | undefined>(hand: Kind, kept: number[]): unknown { "+
				"return hand?.['add'](kept); }"), add},
		{"by `Reflect.get`, on something generic that may have no such method", hand("",
			"export function held<Kind extends Hand | { other: number }>(hand: Kind, kept: number[]): unknown { "+
				"return Reflect.get(hand, 'add').call(hand, kept); }"), add},
		{"in quotes, on the class", hand("static held(kept: number[]): number { return Hand['plus'](kept); }"), plus},
		{"in quotes, kept under a name", hand("held(kept: number[]): number { const put = this['add']; " +
			"return put.call(this, kept); }"), add},
		{"by a pattern", hand(
			"held(kept: number[]): number { const { add } = this; return add.call(this, kept); }"), add},
		{"by a pattern, on the class", hand(
			"static held(kept: number[]): number { const { plus } = Hand; return plus(kept); }"), plus},
		{"by a pattern, under another name", hand(
			"held(kept: number[]): number { const { add: put } = this; return put.call(this, kept); }"), add},
		{"by a pattern, in quotes", hand(
			"held(kept: number[]): number { const { 'add': put } = this; return put.call(this, kept); }"), add},
		{"by a pattern, by a key", hand(
			"held(kept: number[]): number { const key = 'add'; const { [key]: put } = this; return put.call(this, kept); }"),
			add},
		{"by a pattern that is assigned to", hand("held(kept: number[]): number { " +
			"let put: (items: number[]) => number; ({ add: put } = this); return put.call(this, kept); }"), add},
		{"by a pattern that is assigned to, under its own name", hand(
			"held(kept: number[]): number { let add: (items: number[]) => number; " +
				"({ add } = this); return add.call(this, kept); }"), add},
		{"by a pattern that is assigned to, by a key", hand(
			"held(kept: number[]): number { let put: (items: number[]) => number; const key = 'add'; " +
				"({ [key]: put } = this); return put.call(this, kept); }"), add},
		{"by a parameter's pattern", hand(
			"static held({ add }: Hand, kept: number[]): number { return add.call(new Hand(), kept); }"), add},
		{"by a longer pattern", hand("static held({ hands: [{ size, add }] }: { hands: [Hand] }, kept: number[]) { " +
			"return size + add.call(new Hand(), kept); }"), add},
		{"by a key that may be its name", hand(
			"held(key: 'add' | 'rest', kept: number[]): number { return this[key](kept); }"), add},
		{"by a key of a generic type", hand(
			"held<Key extends 'add'>(key: Key, kept: number[]): number { return this[key](kept); }"), add},
		{"by a key that may be any", hand(
			"held(key: any, kept: number[]): number { return (this as Hand)[key](kept); }"), add},
		{"by a key that may be any word", hand("static held(key: string, kept: number[]): number { " +
			"return (Hand as unknown as Record<string, Function> & typeof Hand)[key]!(kept); }"), plus},
		{"on what may be anything", hand("held(kept: number[]): number { return (this as any).add(kept); }"), add},
		{"on what may be anything, in quotes", hand(
			"held(kept: number[]): number { return (this as any)['add'](kept); }"), add},
		{"on what may be anything, by a key", hand(
			"held(key: string, kept: number[]): number { return (this as any)[key](kept); }"), both},
		{"by `Reflect.get`", hand(
			"held(kept: number[]): number { return Reflect.get(this, 'add').call(this, kept); }"), add},

		{"another name in quotes", hand("held(): number { return this['rest']() + this['size']; }"), nil},
		{"another name by a pattern", hand(
			"held(): number { const { size, rest } = this; return size + rest(); }"), nil},
		{"the same name in quotes on something else", hand("",
			"export function held(tools: { add(items: number[]): number }, kept: number[]): number { "+
				"return tools['add'](kept); }"), nil},
		{"the same name by a pattern of something else", hand("",
			"export function held({ add }: { add(items: number[]): number }, kept: number[]): number { "+
				"return add(kept); }"), nil},
		{"the same name by a dot on something else", hand("",
			"export function held(): unknown { return new Set<string>().add('a'); }"), nil},
		{"the same name in quotes as a word", hand("held(kind: string): number { " +
			"switch(kind) { case 'add': return this.add([1]); default: return 1; } }"), nil},
		{"the same name in quotes in a type", hand("",
			"export type AddType = Hand['add'] extends Function ? 1 : 2;"), nil},
		{"by a pattern that is assigned to, by a key that may be any word", hand(
			"held(key: string, kept: number[]): number { let put: (items: number[]) => number; " +
				"({ [key]: put } = this as any); return put.call(this, kept); }"), both},

		{"by a key that is a number, or a symbol", hand(
			"held(kept: any, at: number): unknown { return [kept[at], kept[Symbol.iterator]]; }"), nil},
		{"the same name for what a pattern leaves", hand(
			"held(): unknown { const { size, ...add } = this; return [size, add]; }"), nil},
		{"the same name for what a list's pattern takes", hand(
			"held(kept: any): unknown { const [add] = kept; return add; }"), nil},
		{"the same name, asked for by `Reflect.has`", hand(
			"held(): unknown { return Reflect.has(this, 'add'); }"), nil},
		{"the same name in a new object", hand("held(): unknown { return { add: 1 }; }"), nil},
		{"the same name handed to a `get` of something else", hand(
			"held(kept: any): unknown { return kept.get(kept, 'add'); }"), nil},
		{"by a key that can't be its name", hand("held(key: 'size' | 'rest'): unknown { return this[key]; }"), nil},
		{"by a key of a generic type that can't be its name", hand(
			"held<Key extends 'size' | 'rest'>(key: Key): unknown { return this[key]; }"), nil},
		{"by any key of something else", hand(
			"held(table: Record<string, number>, key: string): unknown { return table[key]; }"), nil},
		{"with a method that is declared in brackets", []string{
			"export class Hand {",
			"    private ['add'](items: number[]): number { items.push(1); return items.length; }",
			"    fresh(): number { return this.add([1]); }",
			"}",
		}, add},
		{"with a method that has a hash", []string{
			"export class Hand {",
			"    #add(items: number[]): number { items.push(1); return items.length; }",
			"    fresh(): number { return this.#add([1]); }",
			"    held(kept: any): unknown { return [kept['#add'], kept['add']]; }",
			"}",
		}, nil},
	})
}

// A parameter's default comes in wherever `undefined` is handed over, by a call that leaves it out or by a value that
// may be missing, and here the default is what the module holds.
func TestADefaultThatComesInForAValueThatMayBeMissing(test *testing.T) {
	test.Parallel()

	// fill is a helper with such a default, make a function with a body, and filled one that calls them.
	fill := func(gives string, body string, statements string) []string {
		return []string{
			"interface TableInterface { [name: string]: number }",
			"const held: TableInterface = {};",
			"function make(on: boolean): " + gives + " { " + body + " }",
			"function fill(table: TableInterface = held): number { table['a'] = 1; return 1; }",
			"export function filled(on: boolean, given: TableInterface[]): unknown { use(make); " + statements + " }",
		}
	}
	const missing = "TableInterface | undefined"
	const bare = "if(on) return; return {};"
	const always = "return on ? {} : { b: 1 };"
	written := []string{"table['a']"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by a bare return", fill(missing, bare, "return fill(make(on));"), written},
		{"by a bare return, where the function may answer anything", fill(
			"any", bare, "return fill(make(on));"), written},
		{"by coming to its end", fill(missing, "if(on) return {};", "return fill(make(on));"), written},
		{"by coming to its end, where the function may answer anything", fill(
			"any", "if(on) return {};", "return fill(make(on));"), written},
		{"by another function's bare return", append([]string{
			"function next(on: boolean): " + missing + " { const made = make(on); return made; }",
		}, fill(missing, bare, "return fill(next(on));")...), written},
		{"with a word that it's there", fill(missing, bare, "return fill(make(on)!);"), written},
		{"with a cast that hides it", fill(missing, bare, "return fill(make(on) as TableInterface);"), written},
		{"under a name", fill(missing, bare, "const made = make(on); return fill(made);"), written},
		{"under a name, with a word that it's there", fill(
			missing, bare, "const made = make(on)!; return fill(made);"), written},
		{"under a name that's given it later", fill(
			missing, bare, "let made: "+missing+" = {}; made = make(on); return fill(made);"), written},
		{"under a name that isn't given a value on every way", fill(
			missing, bare, "let made: "+missing+"; if(on) made = {}; return fill(made);"), written},
		{"under a name that's said to have one", fill(
			missing, bare, "let made!: TableInterface; if(on) made = {}; return fill(made);"), written},
		{"under a name that's said to have one where it's handed over", fill(
			missing, bare, "let made: TableInterface; if(on) made = {}; return fill(made!);"), written},
		{"under a name that may hold anything", fill(
			missing, bare, "let made: any; if(on) made = {}; return fill(made);"), written},
		{"under a `var` whose declaration may be passed by", fill(
			missing, bare, "if(on) { var made: TableInterface = {}; } return fill(made!);"), written},
		{"one of two", fill(missing, bare, "return fill(on ? {} : make(on));"), written},
		{"in the place of one that's missing", fill(missing, bare, "return fill(make(on) ?? make(!on));"), written},
		{"where one that's missing decides", fill(missing, bare, "return fill((make(on) && { b: 1 })!);"), written},
		{"through a ring, by a type left open", []string{
			"const held = [1];",
			"const one = <Kind extends number[] | undefined>(items: Kind, left: number): number => two(items, left);",
			"const two = (items: number[] = held, left: number): number => { items.push(left); " +
				"return left > 0 ? one(items, left - 1) : 1; };",
			"function list(on: boolean): number[] | undefined { if(on) return; return [2]; }",
			"export function turned(on: boolean): number { return one(list(on), 2); }",
		}, []string{"items.push"}},
		{"through a ring, by a type left open on both sides", []string{
			"const held = [1];",
			"const one = <Kind extends number[] | undefined>(items: Kind, left: number): number => two(items, left);",
			"const two = <Other extends number[] | undefined>(items: Other = held as unknown as Other, " +
				"left = 1): number => { if(items) items.push(left); return left > 0 ? one(items, left - 1) : 1; };",
			"function list(on: boolean): number[] | undefined { if(on) return; return [2]; }",
			"export function turned(on: boolean): number { return one(list(on), 2); }",
		}, []string{"items.push"}},
		{"where nothing is asked further of one that's missing", []string{
			"const held = [1];", "function turn(items: number[] = held): number { items.reverse(); return 1; }",
			"export function turned(given: number[] | undefined): number { return turn(given?.slice()); }",
		}, []string{"items.reverse"}},
		{"where a collection that's missing isn't changed", []string{
			"const held = [1];", "function turn(items: number[] = held): number { items.reverse(); return 1; }",
			"function list(on: boolean): number[] | undefined { if(on) return; return [2]; }",
			"export function turned(on: boolean): number { return turn(list(on)?.sort()); }",
		}, []string{"items.reverse"}},
		{"a copy of one that's missing", fill(
			missing, bare, "return fill(structuredClone(given.find((each) => each['a'] === 1)));"), written},
		{"by a function that gives back what it's handed, or its own default", []string{
			"const held = [1];",
			"function turn(items: number[]): number[] { items.reverse(); return items; }",
			"function pass(items: number[] = held): number[] { return items; }",
			"function list(on: boolean): number[] | undefined { if(on) return; return [2]; }",
			"export function turned(on: boolean): unknown { let items = list(on) as number[]; items = pass(items); " +
				"items = turn(items); return items; }",
		}, []string{"items.reverse"}},
		{"through a ring", []string{
			"const held = [1];",
			"const one = (items: number[] | undefined, left: number): number => two(items, left);",
			"const two = (items: number[] = held, left: number): number => { items.push(left); " +
				"return left > 0 ? one(items, left - 1) : 1; };",
			"function list(on: boolean): number[] | undefined { if(on) return; return [2]; }",
			"export function turned(on: boolean): number { return one(list(on), 2); }",
		}, []string{"items.push"}},

		{"never, by a function that always answers", fill("TableInterface", always, "return fill(make(on));"), nil},
		{"never, by a function that answers for each kind", []string{
			"const held = [1];", "function turn(items: number[] = held): number { items.reverse(); return 1; }",
			"function list(kind: 'Up' | 'Down'): number[] { switch(kind) { case 'Up': return [1]; case 'Down': return [2]; } }",
			"export function turned(kind: 'Up' | 'Down'): number { return turn(list(kind)); }",
		}, nil},
		{"never, by a function whose own default is new", []string{
			"function turn(items: number[]): number[] { items.reverse(); return items; }",
			"function pass(items: number[] = []): number[] { return items; }",
			"export function turned(): unknown { let items = [1]; items = pass(items); items = turn(items); return items; }",
		}, nil},
		{"never, by a function that fails instead", fill(
			"TableInterface", "if(on) throw new RangeError('on'); return {};", "return fill(make(on));"), nil},
		{"never, with something new in its place", fill(missing, bare, "return fill(make(on) ?? {});"), nil},
		{"never, under a name given a value on every way", fill(
			missing, bare, "let made: TableInterface; if(on) made = {}; else made = { b: 1 }; return fill(made);"),
			nil},
		{"never, under a name with a value from the start", fill(
			missing, bare, "let made: TableInterface = {}; made['b'] = 1; return fill(made);"), nil},
		{"never, from what the library makes", []string{
			"const held = [1];", "function turn(items: number[] = held): number { items.reverse(); return 1; }",
			"export function turned(given: number[]): unknown { return [turn(given.slice()), " +
				"turn([...given].sort()), turn(JSON.parse('[1]')), turn(structuredClone(given))]; }",
		}, nil},
		{"never, under what a pattern leaves", []string{
			"const held = [1];", "function turn(items: number[] = held): number { items.reverse(); return 1; }",
			"export function turned(given: number[]): number { const [, ...rest] = given; return turn(rest); }",
		}, nil},
		{"a new default for one that's missing", []string{
			"interface TableInterface { [name: string]: number }",
			"function make(on: boolean): TableInterface | undefined { if(on) return; return {}; }",
			"function fill(table: TableInterface = {}): number { table['a'] = 1; return 1; }",
			"export function filled(on: boolean): number { return fill(make(on)); }",
		}, nil},
		{"no default for one that's missing", []string{
			"interface TableInterface { [name: string]: number }",
			"function make(on: boolean): TableInterface | undefined { if(on) return; return {}; }",
			"function fill(table: TableInterface | undefined): number { if(table) table['a'] = 1; return 1; }",
			"export function filled(on: boolean): number { return fill(make(on)); }",
		}, nil},
	})
}

// One value may be handed to a helper with a default and to one with none. That it's new is enough for the second, and
// that answer isn't used for the first, whichever is asked about first.
func TestAValueThatMayBeMissingIsAskedAboutForEachHelper(test *testing.T) {
	test.Parallel()

	const plain = "function plain(items: number[]): number[] { items.push(1); return items; }"
	const turn = "function turn(items: number[] = held): number { items.reverse(); return items.length; }"
	const held = "const held = [1];"
	const passed = "function pass(items: number[]): number[] | undefined { if(items.length > 3) return; return items; }"
	const inTurns = "export function turned(): number { let items = [2]; items = pass(items)!; " +
		"items = plain(items); items = pass(items)!; const size = turn(items); return size; }"
	const next = "function next(on: boolean): number[] | undefined { if(on) return; return [2]; }"
	const make = "function make(on: boolean): number[] { let made: number[] = []; made = next(on)!; return made; }"
	const both = "export function turned(on: boolean): unknown { return [plain(make(on)), turn(make(on))]; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by a function's answer, the one without first", []string{held, plain, turn, passed, inTurns},
			[]string{"items.reverse"}},
		{"by a function's answer, the one with it first", []string{held, turn, plain, passed, inTurns},
			[]string{"items.reverse"}},
		{"by a name's values, the one without first", []string{held, plain, turn, next, make, both},
			[]string{"items.reverse"}},
		{"by a name's values, the one with it first", []string{held, turn, plain, next, make, both},
			[]string{"items.reverse"}},
	})
}

// Without strict null checks no type says that a value may be missing, so it counts as there only where the code shows
// it.
func TestADefaultInAProjectWithoutStrictNullChecks(test *testing.T) {
	test.Parallel()

	source := func(statements string) string {
		return "interface TableInterface { [name: string]: number }\nconst held: TableInterface = {};\n" +
			"function make(on: boolean): TableInterface { if(on) return; return {}; }\n" +
			"function fill(table: TableInterface = held): number { table['a'] = 1; return 1; }\n" +
			"export function filled(on: boolean): unknown { " + statements + " return [make, held]; }\n"
	}
	for _, row := range []struct {
		name       string
		statements string
		isQuiet    bool
	}{
		{"by a bare return", "fill(make(on));", false},
		{"under a name that isn't given a value on every way",
			"let made: TableInterface; if(on) made = {}; fill(made);", false},
		{"never", "const made: TableInterface = {}; fill(made); fill({ b: 1 });", true},
		{"never, under what a loop's pattern leaves",
			"for(const { b, ...rest } of [{ a: 1, b: 2 }]) { fill(rest); if(b > 5) break; }", true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithSetup(test, CorrectnessNoCallerDataMutation,
				map[string]string{"Case.ts": source(row.statements)}, "Case.ts",
				func(directory string) {
					configuration := []byte(implicitReturnConfiguration(false, false))
					failure := os.WriteFile(filepath.Join(directory, "tsconfig.json"), configuration, 0o644)
					if failure != nil {
						test.Fatal(failure)
					}
				})
			// Compared here and not by an Expect helper, which would offer the case to the rule's page as an example.
			want := []string{correctnessNoCallerDataMutationId}
			if row.isQuiet {
				want = nil
			}
			if ids := result.MessageIds(); !slices.Equal(ids, want) {
				test.Errorf("want %v, got %v", want, ids)
			}
		})
	}
}

// A helper that calls itself, or another that calls it back, is judged by the calls from outside. They're arrows here,
// since a function's own accumulator is quiet for another reason (correctnessNoCallerDataMutationAccumulatorOf).
func TestARecursiveHelperIsJudgedByTheCallsFromOutside(test *testing.T) {
	test.Parallel()

	const sortRange = "const sortRange = (items: number[], low: number, high: number): number[] => { " +
		"if(low >= high) return items; const held = items[low]!; items[low] = items[high]!; items[high] = held; " +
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
		}, nil},
		{"two that call each other, the second keeping what it hands on", []string{
			"let held: number[] = [];",
			"const odd = (items: number[], left: number): void => { items.push(left); if(left > 0) even([], left - 1); };",
			"const even = (items: number[], left: number): void => { held = items; odd(items, left - 1); };",
			"odd([], 3); use(held);",
		}, []string{"items.push"}},
		{"it hands itself what it was handed or what the module holds", []string{
			"const held: number[] = [];",
			"const fill = (items: number[], left: number): void => { use(left); items.push(left); if(left > 0) fill(left > 1 ? items : held, left - 1); };",
			"fill([], 3);",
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

// Only a change to the new value itself is nobody's to see. What the helper gives back, or whether it does, has no part
// in it. What leaves a helper has rows of its own (caller_data_mutation_leaving_test.go).
func TestAHelperThatIsOnlyHandedNewValues(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a shuffle", []string{
			"function shuffle<Item>(items: Item[]): Item[] {",
			"    for(let last = items.length - 1; last > 0; last -= 1) {",
			"        const other = Math.floor(Math.random() * (last + 1));",
			"        const held = items[last]!; items[last] = items[other]!; items[other] = held;",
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
			"function swap(items: number[], one: number, other: number): void { const held = items[one]!; items[one] = items[other]!; items[other] = held; }",
			"function turn(items: number[]): number[] { swap(items, 0, 1); return items; }",
			"use(turn([1, 2]));",
		}, nil},
		{"through a helper of its own, handed the caller's", []string{
			"function swap(items: number[], one: number, other: number): void { const held = items[one]!; items[one] = items[other]!; items[other] = held; }",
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
		}, nil},
		{"it gives back something else on one way out", []string{
			"function turn(items: number[]): number[] { if(items.length > 9) return []; items.reverse(); return items; }",
			"use(turn([1]));",
		}, nil},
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
		}, nil},
	})
}

// A file that is no module shares its names with every other script, so a call of its function may stand in any.
func TestAHelperInAScriptMayBeCalledFromAnotherFile(test *testing.T) {
	test.Parallel()

	// The findings are counted here and not by an Expect helper, which would offer the case to the rule's page as an
	// example. It would be taken before any other, as the only one here with no file beside it, and one source that is
	// reported in a script and quiet in a module explains neither.
	const written = callerDataMutationTurn + "\nconst turned = turn([1, 2]);\n"
	const file = correctnessNoCallerDataMutationFile
	module := rule_testing.RunTyped(test, CorrectnessNoCallerDataMutation, file, written)
	if len(module.Diagnostics) != 0 {
		test.Errorf("want the module quiet, got %v", module.MessageIds())
	}
	script := rule_testing.RunTypedScript(test, CorrectnessNoCallerDataMutation, file, written)
	if ids := script.MessageIds(); !slices.Equal(ids, []string{correctnessNoCallerDataMutationId}) {
		test.Errorf("want the one write reported in the script, got %v", ids)
	}
}
