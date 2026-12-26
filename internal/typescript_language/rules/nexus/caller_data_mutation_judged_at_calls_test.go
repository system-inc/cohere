package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationJoker is a helper that adds to a list it's handed and gives it back.
const callerDataMutationJoker = "function joker(cards: string[]): string[] { cards.push('Joker'); return cards; }"

// A helper that answers, prints or waits is judged at its calls like any other, and through as many helpers as stand
// between it and the first function that isn't one.
func TestAHelperIsJudgedAtItsCallsWhateverElseItDoes(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"it answers", []string{
			callerDataMutationJoker,
			"export function deck(cards: string[]): string[] { return joker(cards); }",
		}, []string{"call joker(cards)"}},
		{"it waits", []string{
			"declare const ready: Promise<void>;",
			"async function joker(cards: string[]): Promise<number> { await ready; cards.push('Joker'); return 1; }",
			"export async function deck(cards: string[]): Promise<number> { return await joker(cards); }",
		}, []string{"call joker(cards)"}},
		{"through a second helper that answers", []string{
			callerDataMutationJoker,
			"function dealt(cards: string[]): number { return joker(cards).length; }",
			"export function deck(cards: string[]): number { return dealt(cards); }",
		}, []string{"call dealt(cards)"}},
		{"through a third", []string{
			callerDataMutationJoker,
			"function dealt(cards: string[]): number { return joker(cards).length; }",
			"const shown = (cards: string[]): string => { use(cards); return String(dealt(cards)); };",
			"export function deck(cards: string[]): string { return shown(cards); }",
		}, []string{"call shown(cards)"}},
		{"through a second helper that hands it a new list", []string{
			callerDataMutationJoker,
			"function dealt(cards: string[]): number { return joker([...cards]).length; }",
			"export function deck(cards: string[]): number { return dealt(cards); }",
		}, nil},
		{"through helpers that end at the function's own list", []string{
			callerDataMutationJoker,
			"function dealt(cards: string[]): number { return joker(cards).length; }",
			"export function deck(cards: string[]): number { const mine = [...cards]; return dealt(mine) + mine.length; }",
		}, nil},
		{"by an exported function that gives nothing back and only changes what it's handed", []string{
			callerDataMutationJoker, "export function deck(cards: string[]): void { joker(cards); }",
		}, nil},
		{"by an exported function that gives nothing back and does more", []string{
			callerDataMutationJoker, "export function deck(cards: string[]): void { joker(cards); use(cards); }",
		}, []string{"call joker(cards)"}},
		{"by a method others can call", []string{
			callerDataMutationJoker,
			"export class Table { deck(cards: string[]): void { joker(cards); } show(cards: string[]): string[] { return joker(cards); } }",
		}, []string{"call joker(cards)"}},
		{"an element, in a callback", []string{
			"function strip(entry: EntryInterface): string { entry.status = ''; return entry.status; }",
			"export function stripped(entries: EntryInterface[]): string[] { return entries.map((entry) => strip(entry)); }",
		}, []string{"call strip(entry)"}},
		{"an element of the function's own list, as a reduce with nothing to start from hands it", []string{
			"function add(sum: number[], more: number[]): number[] { sum.push(...more); return sum; }",
			"export function summed(rows: number[][]): number[] { const mine = rows.map((row) => row.slice(1)); return mine.reduce((sum, row) => add(sum, row)); }",
		}, nil},
		{"what's put in a new object, which the helper writes through", []string{
			"function stamp({ entry, at }: { entry: EntryInterface; at: number }): number { entry.position = at; return at; }",
			"export function stamped(entry: EntryInterface): number { return stamp({ entry, at: 1 }); }",
		}, []string{"call stamp({ entry, at: 1 })"}},
		{"what the object holds in itself", []string{
			callerDataMutationJoker,
			"export class Table { cards: string[] = []; #own: string[] = []; deal(): string[] { joker(this.#own); return joker(this.cards); } }",
		}, nil},
		{"what a library's callback is handed", []string{
			callerDataMutationJoker,
			"declare function produce(change: (draft: string[]) => void): string[];",
			"export function deck(): string[] { return produce((draft) => { joker(draft); }); }",
		}, nil},
		{"a list that's put back as it was", []string{
			"function swap(cards: string[], one: number, other: number): number { " +
				"const held = cards[one]!; cards[one] = cards[other]!; cards[other] = held; return one; }",
			"export function tried(cards: string[]): string { swap(cards, 0, 1); const text = cards.join(); swap(cards, 0, 1); return text; }",
		}, []string{"call swap(cards, 0, 1)"}},
	})
}

// A parameter has one finding, at the first write or call in the file that changes what it holds, and so has each of
// React's states.
func TestAParameterHasOneFinding(test *testing.T) {
	test.Parallel()

	const check = "function check(errors: string[], name: string): boolean { errors.push(name); return name !== ''; }"
	const mark = "function mark(rows: string[][]): number { rows[0]!.push(''); return rows.length; }"
	first := []string{"call check(errors, 'a')"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed on again and again", []string{
			check, "export function checked(errors: string[]): boolean { " +
				"return check(errors, 'a') && check(errors, 'b') && check(errors, 'c'); }",
		}, first},
		{"handed on before the helper stands", []string{
			"export function checked(errors: string[]): boolean { return check(errors, 'a') && check(errors, 'b'); }",
			check,
		}, first},
		{"handed on, and written to afterwards", []string{
			check,
			"export function checked(errors: string[]): number { check(errors, 'a'); return errors.push('b'); }",
		}, first},
		{"written to, and handed on afterwards", []string{
			check,
			"export function checked(errors: string[]): boolean { errors.push('b'); return check(errors, 'a'); }",
		}, []string{"errors.push"}},
		{"by two helpers, the second one's come to first", []string{
			mark, check,
			"export function checked(errors: string[]): number { check(errors, 'a'); return mark([errors]); }",
		}, first},
		{"in each function that has it", []string{
			check,
			"export function one(errors: string[]): boolean { return check(errors, 'a') && check(errors, 'b'); }",
			"export function two(errors: string[]): boolean { return check(errors, 'c') && check(errors, 'd'); }",
		}, []string{"call check(errors, 'a')", "call check(errors, 'c')"}},
		{"by a function inside the one it's a parameter of", []string{
			"export function checked(errors: string[]): boolean { " +
				"const add = (name: string): void => { errors.push(name); }; errors.sort(); add('a'); return true; }",
		}, []string{"errors.push"}},
		{"by the parts a pattern takes of it", []string{
			"export function checked({ errors, names }: { errors: string[]; names: string[] }): number { " +
				"names.sort(); return errors.push(''); }",
		}, []string{"names.sort"}},
		{"two that one call hands on", []string{
			"function swap(one: string[], other: string[]): number { one.push(other.pop() ?? ''); return one.length; }",
			"export function swapped(one: string[], other: string[]): number { return swap(one, other); }",
		}, []string{"call swap(one, other)", "call swap(one, other)"}},
		{"React's state, by a handler and an updater", []string{
			"import { useState } from 'react';", check,
			"export function Page(): string { const [errors, setErrors] = useState<string[]>([]); " +
				"const [others, setOthers] = useState<string[]>([]); check(errors, 'a'); check(errors, 'b'); " +
				"setErrors((errors) => { check(errors, 'c'); return errors; }); check(others, 'd'); setOthers(others); return ''; }",
		}, []string{"call check(errors, 'a')", "call check(others, 'd')"}},
	})
}

// A name that takes a call's answer back still holds what it held before when the call runs. Any other value it's given
// counts, so what a later call is handed may be new, and nothing is said of that one, whichever is come to first.
func TestANameThatTakesTheAnswerBack(test *testing.T) {
	test.Parallel()

	const expand = "function expand(lines: string[]): string[] { lines.push(''); return [...lines]; }"
	const order = "function order(lines: string[]): void { lines.sort(); }"
	expanded := []string{"call expand(lines)"}
	in := func(statements string) string {
		return "export function tidied(lines: string[], isNew: boolean): string[] { " + statements + " return lines; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a parameter", []string{expand, in("lines = expand(lines);")}, expanded},
		{"a parameter, and a later call", []string{
			expand, order, in("lines = expand(lines); order(lines);"),
		}, expanded},
		{"a parameter, and a later call whose helper is come to first", []string{
			order, expand, in("lines = expand(lines); order(lines);"),
		}, expanded},
		{"a parameter, in a loop", []string{expand, in("for(let at = 0; at < 2; at += 1) lines = expand(lines);")},
			expanded},
		{"a parameter, as a part of the value", []string{
			expand, in("lines = isNew ? [] : expand(lines).filter((line) => line !== '');"),
		}, expanded},
		{"a parameter, in the place of a value that's missing", []string{
			expand, in("const held: string[][] = []; lines = held.pop() ?? expand(lines);"),
		}, expanded},
		{"a parameter, to the right of a comma, in a loop", []string{
			expand, in("for(let at = 0; at < 2; at += 1) lines = (at += 1, expand(lines));"),
		}, expanded},
		{"a parameter, where something else holds, in a loop", []string{
			expand, in("for(let at = 0; at < 2; at += 1) lines = at < 1 && expand(lines) || [];"),
		}, expanded},
		// The call runs only where the name holds nothing, so nobody's list is changed.
		{"a parameter, only where it holds nothing", []string{expand, in("lines ??= expand(lines);")}, nil},
		// This one does change the caller's, and is let go: what `&&=` gives a name isn't read.
		{"a parameter, only where it holds something", []string{expand, in("lines &&= expand(lines);")}, nil},
		{"a parameter, waited for", []string{
			"async function expand(lines: string[]): Promise<string[]> { lines.push(''); return [...lines]; }",
			"export async function tidied(lines: string[]): Promise<string[]> { lines = await expand(lines); return lines; }",
		}, expanded},
		{"a name for a part of one", []string{
			expand, "export function tidied(cart: { lines: string[] }): string[] { let lines = cart.lines; " +
				"lines = expand(lines); return lines; }",
		}, expanded},
		{"another name for one, which takes nothing back itself", []string{
			expand, in("const held = lines; lines = expand(held);"),
		}, []string{"call expand(held)"}},
		{"in a helper, handed the caller's", []string{
			expand, "function tidy(lines: string[]): string[] { lines = expand(lines); return lines; }",
			"export function tidied(lines: string[]): string[] { return tidy(lines); }",
		}, []string{"call tidy(lines)"}},

		{"a copy given to it first", []string{
			expand, in("lines = lines.filter((line) => line !== ''); lines = expand(lines);"),
		}, nil},
		{"a new list from the start", []string{
			expand, "export function tidied(given: string[]): string[] { let lines = [...given]; " +
				"lines = expand(lines); return lines; }",
		}, nil},
		{"in a function that runs while the value is worked out", []string{
			expand, in("lines = ['a'].flatMap(() => expand(lines));"),
		}, nil},
	})
}

// What a name is only given after a call doesn't count against that call, and what it's given before it does, or on an
// earlier turn of a loop, or by another function that may have run by then.
func TestANameThatIsWrittenAfterTheCall(test *testing.T) {
	test.Parallel()

	const expand = "function expand(lines: string[]): string[] { lines.push(''); return [...lines]; }"
	const collapse = "function collapse(lines: string[]): string[] { lines.pop(); return [...lines]; }"
	const strip = "function strip(lines: string[]): void { lines.pop(); }"
	in := func(statements string) string {
		return "export function tidied(lines: string[], isLong: boolean): string[] { " + statements + " return lines; }"
	}
	const both = "lines = expand(lines); lines = collapse(lines);"
	stripped := []string{"call strip(lines)"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"two calls that each take it back, the first of which has the caller's", []string{
			expand, collapse, in(both),
		}, []string{"call expand(lines)"}},
		{"two such calls, the second one's helper come to first", []string{
			collapse, expand, in(both),
		}, []string{"call expand(lines)"}},
		{"a new list given to it afterwards", []string{strip, in("strip(lines); lines = [];")}, stripped},
		{"a new list given to it afterwards, by a pattern", []string{strip, in("strip(lines); [lines] = [[]];")},
			stripped},
		{"a new list given to it after a call in an `if`", []string{strip, in("if(isLong) strip(lines); lines = [];")},
			stripped},
		{"a new list given to another name for it afterwards", []string{
			strip, in("let held = lines; strip(held); held = []; lines = held;"),
		}, []string{"call strip(held)"}},
		{"afterwards, where a loop makes the name anew each turn", []string{
			strip, "export function tidied(rows: string[][]): number { for(const row of rows) { let lines = row; " +
				"strip(lines); lines = []; use(lines); } return rows.length; }",
		}, stripped},
		{"afterwards, in a function that runs in a loop", []string{
			strip, "export function tidied(rows: string[][]): number { for(const at of [1, 2]) { use(at); " +
				"rows.forEach((row) => { let lines = row; strip(lines); lines = []; use(lines); }); } return 1; }",
		}, stripped},

		{"two calls that each take it back, in a loop", []string{
			expand, collapse, in("for(let at = 0; at < 2; at += 1) { " + both + " }"),
		}, nil},
		{"afterwards, in a loop", []string{
			strip, in("while(lines.length > 1) { strip(lines); lines = ['']; }"),
		}, nil},
		{"afterwards, once a loop that makes the call is through", []string{
			strip, in("for(let at = 0; at < 2; at += 1) strip(lines); lines = [];"),
		}, stripped},
		{"by the loop itself as it starts a turn", []string{
			strip, in("for(lines of [['a']]) strip(lines);"),
		}, nil},
		{"before it", []string{strip, in("lines = []; strip(lines);")}, nil},
		{"afterwards, in a callback", []string{
			strip, in("strip(lines); [1].forEach(() => { lines = []; });"),
		}, nil},
		{"afterwards, and the call in a callback", []string{
			strip, in("const run = (): void => { strip(lines); }; lines = []; run();"),
		}, nil},
		{"a name of the function around it", []string{
			strip, "export function tidier(lines: string[]): () => void { let held = lines; " +
				"return () => { strip(held); held = []; }; }",
		}, nil},
	})
}

// What stands left of `&&` decides and is never what's changed, since it's the value only where it holds nothing.
func TestWhatADecisionGivesIsNotWhatDecides(test *testing.T) {
	test.Parallel()

	const strip = "function strip(lines: string[]): void { lines.pop(); }"
	in := func(value string) string {
		return "export function stripped(isNew: boolean, held: string[] | null): number { " +
			"const lines = " + value + "; strip(lines); return lines.length; }"
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a new list where a flag says so", []string{strip, in("isNew && ['a'] || []")}, nil},
		{"a new list where the caller's is there", []string{strip, in("held && ['a'] || []")}, nil},
		{"the caller's own where a flag says so", []string{strip, in("isNew && held || []")},
			[]string{"call strip(lines)"}},
		{"the caller's own where it's there", []string{strip, in("held || []")}, []string{"call strip(lines)"}},
	})
}

// The constructor of a class that only its file makes objects of is judged at each `new`, and one that code elsewhere
// may run is judged where it writes.
func TestAConstructorIsJudgedAtEachNew(test *testing.T) {
	test.Parallel()

	const queue = "class Queue { static made = 0; size: number; " +
		"constructor(jobs: string[]) { jobs.sort(); this.size = jobs.length; } }"
	const sizeOf = "export function sizeOf(jobs: string[]): number { return new Queue(jobs).size; }"
	const sizeOfCopy = "export function sizeOfCopy(jobs: string[]): number { return new Queue([...jobs]).size; }"
	sorted := []string{"jobs.sort"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed the caller's", []string{queue, sizeOf, sizeOfCopy}, []string{"call new Queue(jobs)"}},
		{"handed a new list", []string{queue, sizeOfCopy}, nil},
		{"handed the caller's by a helper", []string{
			queue, "function made(jobs: string[]): Queue { return new Queue(jobs); }",
			"export function sizeOf(jobs: string[]): number { return made(jobs).size; }",
		}, []string{"call made(jobs)"}},
		{"hands it to a helper of its own", []string{
			"function order(jobs: string[]): number { jobs.sort(); return jobs.length; }",
			"class Queue { size: number; constructor(jobs: string[]) { this.size = order(jobs); } }", sizeOf,
		}, []string{"call new Queue(jobs)"}},
		{"handed the caller's by one of its own methods, as `this`", []string{
			"class Queue { constructor(jobs: string[]) { jobs.sort(); } static of(jobs: string[]): Queue { return new this(jobs); } }",
			"export function made(jobs: string[]): unknown { return Queue.of(jobs); }",
		}, []string{"call new this(jobs)"}},
		{"in parentheses, with several signatures", []string{
			"class Queue { constructor(jobs: string[]); constructor(jobs: string[], at: number); " +
				"constructor(jobs: string[], at = 0) { jobs.sort(); use(at); } }",
			"export function made(jobs: string[]): unknown { return new (Queue)(jobs); }",
		}, []string{"call new (Queue)(jobs)"}},
		{"a private one", []string{
			"class Queue { private constructor(jobs: string[]) { jobs.sort(); } " +
				"static of(jobs: string[]): Queue { return new Queue([...jobs]); } }",
			"export function made(jobs: string[]): unknown { return Queue.of(jobs); }",
		}, nil},
		{"that says so by its type", []string{
			"class Queue { constructor(jobs: MutatedType<string[]>) { jobs.sort(); } }",
			"export function made(jobs: string[]): unknown { return new Queue(jobs); }",
		}, nil},

		{"with its class named in a type, before a dot and after `instanceof`", []string{
			queue, sizeOfCopy, "export type QueueType = Queue | Queue[];",
			"type MadeType = typeof Queue; type OfType = InstanceType<MadeType>;",
			"export function isQueue(value: unknown): value is OfType { Queue.made += 1; return value instanceof Queue; }",
			"export class Other implements Queue { size = 1; }",
		}, nil},

		{"of an exported class", []string{"export " + queue, sizeOfCopy}, sorted},
		{"of a class exported further down", []string{queue, sizeOfCopy, "export { Queue };"}, sorted},
		{"of a class exported as the default", []string{"export default " + queue, sizeOfCopy}, sorted},
		{"of a class another extends", []string{queue, sizeOfCopy, "export class Late extends Queue {}"}, sorted},
		{"of a class that is handed on", []string{queue, sizeOfCopy, "use(Queue);"}, sorted},
		{"of a class with another name", []string{queue, sizeOfCopy, "export const Other = Queue;"}, sorted},
		{"of a decorated class", []string{
			"declare function Audited(made: unknown, context: unknown): any;", "@Audited " + queue, sizeOfCopy,
		}, sorted},
		{"of a class a `let` holds, which may be given another", []string{
			"let Queue = class { size: number; constructor(jobs: string[]) { jobs.sort(); this.size = 1; } };",
			sizeOfCopy,
		}, sorted},
		{"of a class in a record the file keeps", []string{
			queue, "const kinds = { Queue };",
			"export function made(jobs: string[]): unknown { return new kinds.Queue([...jobs]); }",
		}, nil},
	})
}

// A function inside another that changes the other's parameter is a write by the other, whose data that is.
func TestAWriteInAFunctionInsideAnotherIsTheOthers(test *testing.T) {
	test.Parallel()

	const wrap = "function wrap(words: string[], lines: string[]): number { " +
		"const flush = (): void => { lines.push(words.join(' ')); }; flush(); return lines.length; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"in a helper handed a new list", []string{
			wrap, "export function count(words: string[]): number { return wrap(words, []); }",
		}, nil},
		{"in a helper handed the caller's", []string{
			wrap, "export function count(words: string[], lines: string[]): number { return wrap(words, lines); }",
		}, []string{"call wrap(words, lines)"}},
		{"in an exported function that answers", []string{"export " + wrap}, []string{"lines.push"}},
	})
}

// A type that asks what a function gives hands the function on to nobody.
func TestATypeThatNamesAHelperHandsItToNobody(test *testing.T) {
	test.Parallel()

	const deck = "export function deck(cards: string[]): DeckType { return joker([...cards]); }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by what it gives", []string{
			callerDataMutationJoker, "export type DeckType = ReturnType<typeof joker>;", deck,
		}, nil},
		{"by a value of its own, which does hand it on", []string{
			callerDataMutationJoker, "export type DeckType = string[]; export const made: typeof joker = joker;", deck,
		}, []string{"cards.push"}},
	})
}

// The calls of a function that stands in a list or a record can't be followed. It's quiet where the file keeps that to
// itself, and judged where it writes where anybody else may have it.
func TestAFunctionInARecordTheFileKeeps(test *testing.T) {
	test.Parallel()

	const steps = "const steps = { pay(order: EntryInterface): string { order.status = 'paid'; return ''; }, " +
		"ship: (order: EntryInterface): string => { order.child = undefined; return ''; } };"
	const pay = "function pay(order: EntryInterface): string { order.status = 'paid'; return ''; }"
	both := []string{"order.status", "order.child"}
	paid := []string{"order.status"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"called by a key", []string{
			steps,
			"export function run(name: 'pay' | 'ship'): string { return steps[name]({ status: '', position: 0 }); }",
		}, nil},
		{"called by a key, handed the caller's, which is let go", []string{
			steps,
			"export function run(name: 'pay' | 'ship', order: EntryInterface): string { return steps[name](order); }",
		}, nil},
		{"called by a dot", []string{
			steps, "export function run(): string { return steps.pay({ status: '', position: 0 }); }",
		}, nil},
		{"gone through by the language's own", []string{
			steps, "export function run(order: EntryInterface): number { let ran = 0; " +
				"for(const step of Object.values(steps)) ran += step({ ...order }).length; return ran; }",
		}, nil},
		{"in a list that a loop goes through", []string{
			pay, "const steps = [pay, (order: EntryInterface): string => { order.position = 0; return ''; }];",
			"export function run(order: EntryInterface): number { let ran = 0; for(const step of steps) ran += step({ ...order }).length; return ran; }",
		}, nil},
		{"in a record in a record, with a cast around it", []string{
			"const steps = { first: { pay(order: EntryInterface): string { order.status = ''; return ''; } } } as const;",
			"export function run(): string { return steps.first.pay({ status: '', position: 0 }); }",
		}, nil},
		{"under a name of the file's, called by that name with the caller's as well", []string{
			pay, "const steps = { pay };",
			"export function run(order: EntryInterface): string { return steps.pay({ ...order }) + pay(order); }",
		}, []string{"call pay(order)"}},

		{"exported", []string{"export " + steps}, both},
		{"exported further down", []string{steps, "export { steps };"}, both},
		{"exported as the default", []string{steps, "export default steps;"}, both},
		{"exported, in a list, under a name of the file's", []string{pay, "export const steps = [pay];"}, paid},
		{"handed to a function that can't be read", []string{steps, "use(steps);"}, both},
		{"given another name", []string{steps, "export const others = steps;"}, both},
		{"given back", []string{steps, "export function all(): unknown { return steps; }"}, both},
		{"in a record handed straight on", []string{
			"use({ pay(order: EntryInterface): string { order.status = ''; return ''; } });",
		}, paid},
		{"in a `let`, which may be given another", []string{
			"let steps = { pay(order: EntryInterface): string { order.status = ''; return ''; } };",
			"export function run(): string { return steps.pay({ status: '', position: 0 }); }",
		}, paid},
		{"in a record, and handed on by itself as well", []string{pay, "const steps = { pay };",
			"use([steps.pay, pay]);"}, paid},
	})
}

// A default comes in for an argument that's left out, and it may be another thing the function was handed.
func TestADefaultThatIsAnotherParameter(test *testing.T) {
	test.Parallel()

	const numbered = "function numbered(rows: string[], into: string[] = rows): string[] { into.push('a'); return into; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"left out, with the caller's before it", []string{
			numbered, "export function shown(rows: string[]): string { return numbered(rows).join(); }",
		}, []string{"call numbered(rows)"}},
		{"left out, with a new one before it", []string{
			numbered, "export function shown(rows: string[]): string { return numbered([...rows]).join(); }",
		}, nil},
		{"with a new one in its place", []string{
			numbered, "export function shown(rows: string[]): string { return numbered(rows, []).join(); }",
		}, nil},
		{"with the caller's in its place", []string{
			numbered, "export function shown(rows: string[]): string { return numbered([], rows).join(); }",
		}, []string{"call numbered([], rows)"}},
		{"a part of the one before it", []string{
			"function add(cart: CartInterface, items: EntryInterface[] = cart.items): number { return items.push({ status: '', position: 0 }); }",
			"export function added(cart: CartInterface): number { return add({ ...cart }); }",
		}, []string{"copy add({ ...cart })"}},
		{"a parameter that says it may be changed", []string{
			"function numbered(rows: MutatedType<string[]>, into: string[] = rows): string[] { into.push('a'); return into; }",
			"export function shown(rows: string[]): string { return numbered(rows).join(); }",
		}, nil},
	})
}

// A parameter with a default is still the caller's, who may hand a list over. A helper's own default is new where a
// call leaves it out.
func TestAParameterWithANewDefaultIsTheCallers(test *testing.T) {
	test.Parallel()

	const finish = "function finish(lines: string[]): string { lines.push('end'); return lines.join(); }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed to a helper that answers", []string{
			finish, "export function print(lines: string[] = []): string { return finish(lines); }",
		}, []string{"call finish(lines)"}},
		{"handed to a helper that gives nothing back", []string{
			"function close(lines: string[]): void { lines.push('end'); }",
			"export function print(lines: string[] = []): string { close(lines); return lines.join(); }",
		}, []string{"call close(lines)"}},
		{"written there", []string{
			"export function print(lines: string[] = []): string { lines.push('end'); return lines.join(); }",
		}, []string{"lines.push"}},
		{"of a helper, which a call with nothing in it makes", []string{
			"function finish(lines: string[] = []): string { lines.push('end'); return lines.join(); }",
			"export function print(): string { return finish(); }",
		}, nil},
	})
}

// What a Map or a table holds is whoever's the Map or the table is.
func TestAValueOutOfAMapOrATableIsItsHolders(test *testing.T) {
	test.Parallel()

	const cell = "interface CellInterface { text: string }"
	helpers := map[string]string{
		"a helper that answers":            "function clean(cell: CellInterface): string { cell.text = ''; return cell.text; }",
		"a helper that gives nothing back": "function clean(cell: CellInterface): void { cell.text = ''; }",
	}
	const get = "const cell = cells.get('a'); if(cell) clean(cell); return cells.size;"
	const entries = "for(const [name, cell] of Object.entries(cells)) { use(name); clean(cell); } return 1;"
	var rows []callerDataMutationRow
	for name, helper := range helpers {
		for _, held := range []struct{ name, kind, made, body string }{
			{"out of a Map", "Map<string, CellInterface>", "new Map([['a', { text: 'a' }]])", get},
			{"out of a table's entries", "Record<string, CellInterface>", "{ a: { text: 'a' } }", entries},
		} {
			rows = append(rows,
				callerDataMutationRow{"the caller's, " + held.name + ", to " + name, []string{
					cell, helper, "export function cleaned(cells: " + held.kind + "): number { " + held.body + " }",
				}, []string{"call clean(cell)"}},
				callerDataMutationRow{"the function's own, " + held.name + ", to " + name, []string{
					cell, helper, "export function cleaned(): number { const cells: " + held.kind + " = " + held.made +
						"; " + held.body + " }",
				}, nil},
			)
		}
	}
	callerDataMutationRunRows(test, rows)
}

// An accumulator that a recursion owns is the recursion's to hand to a helper, as it is to write to. Without the
// recursion it's a parameter with a default, and the caller's.
func TestAnAccumulatorHandedToAHelper(test *testing.T) {
	test.Parallel()

	const node = "interface NodeInterface { name: string; children: NodeInterface[] }"
	const mark = "function mark(seen: Set<string>, node: NodeInterface): boolean { " +
		"if(seen.has(node.name)) return false; seen.add(node.name); return true; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by the recursion that owns it", []string{
			node, mark, "export function count(node: NodeInterface, seen = new Set<string>()): number {",
			"    if(!mark(seen, node)) return 0;",
			"    return 1 + node.children.reduce((sum, child) => sum + count(child, seen), 0);",
			"}",
		}, nil},
		{"by a recursion that runs another one, which it hands nothing", []string{
			node, "export function names(node: NodeInterface, seen = new Set<string>()): number {",
			"    seen.add(node.name + depth(node));",
			"    for(const child of node.children) names(child, seen);",
			"    return seen.size;",
			"}",
			"function depth(node: NodeInterface): number { return 1 + Math.max(0, ...node.children.map((child) => depth(child))); }",
		}, nil},
		{"by a function that never calls itself", []string{
			node, mark, "export function once(node: NodeInterface, seen = new Set<string>()): number {",
			"    mark(seen, node);",
			"    return seen.size;",
			"}",
		}, []string{"call mark(seen, node)"}},
	})
}

// A component that only its own file shows is handed its properties by React, so it's judged where it writes.
func TestAComponentShownByItsOwnFileIsJudgedWhereItWrites(test *testing.T) {
	test.Parallel()

	const file = "/repository/source/Page.tsx"
	result := rule_testing.RunTyped(test, CorrectnessNoCallerDataMutation, file, ""+
		"type RowType = { names: string[] };\n"+
		"function Row(properties: RowType) { properties.names.sort(); return <b>{properties.names.length}</b>; }\n"+
		"export function Page(properties: RowType) { return <Row names={properties.names} />; }\n")
	correctnessNoCallerDataMutationExpect(test, result, "properties.names.sort")
}
