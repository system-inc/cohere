package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestABindingIsJudgedByEveryPlaceThatCanNameIt runs the five rules that ask where a binding is written or
// read over the shapes whose block is easy to take too small. A source marks each finding right behind the
// name it stands on: `/*const*/` for prefer-const, `/*written*/` for no-const-assign, `/*rewritten*/` for
// no-class-assign, `/*unassigned*/` and `/*unused*/`. A name without a mark has no finding of that rule.
func TestABindingIsJudgedByEveryPlaceThatCanNameIt(test *testing.T) {
	test.Parallel()

	rules := []struct {
		mark string
		run  func(test *testing.T, source string) rule_testing.Result
	}{
		{"/*const*/", runOver(PreferConst)},
		{"/*written*/", runOver(NoConstAssign)},
		{"/*rewritten*/", runOver(NoClassAssign)},
		{"/*unassigned*/", runOver(NoUnassignedVariables)},
		{"/*unused*/", runOver(NoUnusedVariables)},
	}
	for _, row := range []struct {
		name   string
		source string
	}{
		{"a switch clause's name, written in another clause", `export function pick(kind: number): number {
	switch (kind) {
		case 0: let deck = 1; let hand/*const*/ = 2; return deck + hand;
		default: deck = 2; return deck;
	}
}`},
		{"a loop's name, written in its condition", `for (let deck = 0; (deck = next()) < 3;) { use(deck); }`},
		{"a loop's name, written in its step", `for (let deck = 0; deck < 3; deck++) { use(deck); }`},
		{"a loop's name, written in its body", `for (let deck = 0; deck < 3;) { deck = next(); }`},
		{"a loop's name, written by the loop's last word", "for (let deck = 0; use(deck);) ++deck\nuse(1);"},
		{"a loop's name, shadowed in its body",
			`for (let deck/*const*/ = 0; use(deck);) {
	let deck = 1; deck = 2; use(deck);
}`},
		{"a loop's name, written around a shadow",
			`for (let deck = 0; use(deck); deck++) { let deck/*const*/ = 1; use(deck); }`},
		{"a name a function in its block writes", `export function open() {
	let deck = 1;
	const hand = 1;
	return () => { deck = 2; hand/*written*/ = 2; return deck + hand; };
}`},
		{"a name written above its declaration", `export function open() {
	const change = () => { deck = 2; hand/*written*/ = 2; seen = 2; return deck + seen; };
	let deck = 1;
	const hand = 1;
	let seen: number;
	let idle/*unassigned*/: number | undefined;
	return [change, hand, idle];
}`},
		{"a file's own name, written in a function", `let deck = 1;
const hand/*unused*/ = 1;
let seen: number;
export function change() { deck = 2; hand/*written*/ = 2; seen = 2; return deck + seen; }`},
		{"a namespace's name, written in its other block", `export namespace Table {
	export let deck = 1; export const hand = 1;
}
export namespace Table { deck = 2; hand/*written*/ = 2; }`},
		{"a name exported by a list", `let deck: number | undefined;
let hand/*const*/ = 1;
const seen/*unused*/ = 1;
export { deck/**/, hand };`},
		{"a name exported as the default", `let deck/*const*/ = 1;
export default deck;`},
		{"a name used in a type alone", `export function open() {
	let deck/*unassigned*//*unused*/: number | undefined;
	let hand/*const*//*unused*/ = 1;
	type Deck = typeof deck | typeof hand;
	return (cards: Deck) => cards;
}`},
		{"a static block's name", `export class Table {
	static { let deck = 1; const hand = 1; deck = 2; hand/*written*/ = 2; use(deck + hand); }
	static { let deck/*const*/ = 1; use(deck); }
}`},
		{"a name for every file", `declare global { let deck: number; const hand: number; }
deck = 1;
hand/*written*/ = 1;
export {};`},
		{"a class, written above, inside and behind itself", `export function open() {
	const change = () => { Deck/*rewritten*/ = null; };
	class Deck { close() { Deck/*rewritten*/ = null; } }
	Deck/*rewritten*/ = null;
	{ let Deck = change; Deck = change; use(Deck); }
	return Deck;
}
export function other() { let Deck = 1; Deck = 2; return Deck; }`},
		{"a class expression, whose name is its own alone", `export function open() {
	let Deck = class Deck { close() { Deck/*rewritten*/ = null; } };
	Deck = null;
	return Deck;
}`},
		{"a namespace's class, written in its other block", `export namespace Table { export class Deck {} }
export namespace Table { Deck/*rewritten*/ = null; }`},
		{"a var, which goes by its function", `export function open(isFirst: boolean) {
	if (isFirst) { var deck: number | undefined; use(deck); }
	var hand/*unassigned*/: number | undefined;
	deck = 1;
	return [deck, hand];
}`},
		{"one name in two functions", `export function first() { let deck = 1; deck = 2; return deck; }
export function second() { let deck/*const*/ = 1; return deck; }
export function third() { let deck/*unassigned*/: number | undefined; return deck; }
export function fourth() { const deck = 1; deck/*written*/ = 2; return deck; }`},
		{"an outer name beside an inner one that is written", `export function open() {
	const deck = 1; let hand/*unassigned*/: number | undefined;
	{ let deck = 2; deck = 3; let hand = 2; hand = 3; use(deck + hand); }
	return [deck, hand];
}`},
		{"a name read above its write", `export function open() {
	let deck/*const*/: number | undefined;
	use(deck);
	deck = 1;
	return deck;
}`},
		{"a loop that returns at once, whose name stands apart", `export function hasKey(cards: object) {
	let deck; for (deck in cards) return true;
	return false;
}
export function isIdle() { let deck/*const*//*unused*/ = 1; return false; }`},
		{"two loops that return at once", `export function hasKey(cards: object) {
	let deck; for (deck in cards) { return true; }
	return false;
}
export function hasCard(cards: number[]) {
	let deck; for (deck of cards) { return true; }
	let hand; for (hand/*unused*/ of cards) { use(1); return true; }
	return false;
}`},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			source := "declare function use(value: unknown): boolean;\ndeclare function next(): number;\n" + row.source
			for _, judging := range rules {
				var want []int
				for behind := 0; ; {
					found := strings.Index(source[behind:], judging.mark)
					if found < 0 {
						break
					}
					// Two marks behind one name both speak of the name.
					end := behind + found
					for strings.HasSuffix(source[:end], "*/") {
						end = strings.LastIndex(source[:end], "/*")
					}
					want = append(want, end)
					behind += found + len(judging.mark)
				}
				var got []int
				for _, diagnostic := range judging.run(test, source).Diagnostics {
					got = append(got, diagnostic.Range.End())
				}
				slices.Sort(got)
				if !slices.Equal(got, want) {
					test.Errorf("%s: findings end at %v, want %v", judging.mark, got, want)
				}
			}
		})
	}
}

// TestAReadInAJavaScriptCommentCounts holds a `let` to the reads JSDoc makes of it. `@returns {typeof deck}` stands
// above the arrow and reads the `let` inside, so under ignoreReadBeforeAssign the `let` has a read before it.
func TestAReadInAJavaScriptCommentCounts(test *testing.T) {
	test.Parallel()

	const arrow = "export const open = () => { let deck = 1; return deck; };\n"
	for _, row := range []struct {
		name    string
		source  string
		wantIds []string
	}{
		{"a comment that reads it", "/** @returns {typeof deck} */\n" + arrow, nil},
		{"a comment that doesn't", "/** @returns {number} */\n" + arrow, []string{"preferConst"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"source/deck.js": row.source,
				"tsconfig.json": `{ "compilerOptions": { "target": "ES2022", "module": "ESNext", "noEmit": true,
	"moduleResolution": "Bundler", "strict": true, "allowJs": true, "types": [] }, "include": ["source"] }`,
			}
			options := PreferConstOptions{IgnoreReadBeforeAssign: true}
			result := rule_testing.RunTypedFilesWithOptions(test, PreferConst, files, "source/deck.js", options)
			rule_testing.ExpectFindings(test, result, row.wantIds...)
		})
	}
}

// runOver runs one rule without options, over a source it checks byte for byte.
func runOver[Options any](subject rule.Rule[Options]) func(*testing.T, string) rule_testing.Result {
	return func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return rule_testing.RunTypedVerbatimGiven(
			test, subject, "/repository/source/Deck.ts", source, rule.Given[Options]{},
		)
	}
}
