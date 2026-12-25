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
		{"a parameter that takes the answer back, which holds either and is let go", []string{
			callerDataMutationJoker,
			"export function deck(cards: string[]): string[] { cards = joker(cards); return cards; }",
		}, nil},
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
		}, []string{"call swap(cards, 0, 1)", "call swap(cards, 0, 1)"}},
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
