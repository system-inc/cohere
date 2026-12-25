package reference_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
)

// The marks a row writes right behind a `deck`: the declaration that asks, and each other place its answer
// must hold. A `deck` with neither must not be in the answer.
const (
	asks    = "/*?*/"
	inReach = "/*+*/"
)

// decksInReach runs the question for the `deck` a source marks with asks, and returns where each
// identifier of the answer ends, beside where the marks say they do.
func decksInReach(test *testing.T, fileName string, source string) (got []int, marked []int, everyDeck int) {
	test.Helper()
	rule_testing.Run(test, rule.Rule[rule.NoOptions]{
		Name: "in-reach-probe",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					text := ruleContext.SourceFile.Text()
					decks := reference.IdentifiersNamed(ruleContext, "deck")
					everyDeck = len(decks)
					for _, deck := range decks {
						behind := text[deck.End():]
						if strings.HasPrefix(behind, asks) || strings.HasPrefix(behind, inReach) {
							marked = append(marked, deck.End())
						}
						if !strings.HasPrefix(behind, asks) {
							continue
						}
						answer := reference.IdentifiersInReachOf(ruleContext, deck)
						if cap(answer) != len(answer) {
							test.Error("the answer is not capped, so appending to it writes over the index")
						}
						for _, identifier := range answer {
							got = append(got, identifier.End())
						}
					}
				},
			}
		},
	}, fileName, source)
	return got, marked, everyDeck
}

// TestIdentifiersInReachOfAreTheBlocksOwn holds the question to the block that declares a name, at both of
// its edges, and to the whole file for a name that something outside its block can use.
func TestIdentifiersInReachOfAreTheBlocksOwn(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name   string
		source string
	}{
		{"a block between two others",
			"{ let deck = 1 }{ deck/*+*/; let deck/*?*/ = 1; deck/*+*/ }{ let deck = 1 }"},
		{"a function, which begins with its parameter",
			"deck; const show = deck/*+*/ => { let deck/*?*/ = 1; }; deck;"},
		{"a function's default value", "deck; function show(cards = deck/*+*/) { let deck/*?*/ = cards; } deck;"},
		{"a loop's head, whose last word is the name",
			"deck; for (let deck/*?*/ = 0; deck/*+*/ < 3;) ++deck/*+*/\ndeck;"},
		{"a loop over the name itself", "deck; for (const deck/*?*/ of deck/*+*/) { deck/*+*/; } deck;"},
		{"a loop over keys", "deck; for (const deck/*?*/ in cards) deck/*+*/; deck;"},
		{"a switch, without what it switches on",
			"switch (deck) { case deck/*+*/: let deck/*?*/ = 1; break; default: deck/*+*/; } deck;"},
		{"a function inside the block", "{ let deck/*?*/ = 1; function show() { deck/*+*/ = 2; } } deck;"},
		{"a block inside the block, which has its own",
			"{ let deck/*?*/ = 1; { let deck/*+*/ = 2; } deck/*+*/; } deck;"},
		{"the inner of two", "{ let deck = 1; { let deck/*?*/ = 2; deck/*+*/; } deck; }"},
		{"a static block", "deck; class Table { static { let deck/*?*/ = 1; deck/*+*/ = 2; } static deck = deck; }"},
		{"a method", "deck; class Table { deck/*+*/() { let deck/*?*/ = 1; } deck() {} }"},
		{"a catch's block", "try { deck; } catch (error) { const deck/*?*/ = error; deck/*+*/; } deck;"},
		{"a pattern", "deck; { const { cards: [deck/*?*/ = 1] } = deck/*+*/; } deck;"},
		{"a resource", "deck; { using deck/*?*/ = open(); deck/*+*/; } deck;"},
		{"a class in a block", "deck; { deck/*+*/; class deck/*?*/ { cards = deck/*+*/; } deck/*+*/ = 1; } deck;"},
		{"a class expression, inside itself", "deck; const Table = class deck/*?*/ { cards = deck/*+*/; }; deck;"},
		{"a name in a type", "{ let deck/*?*/ = 1; type Deck = typeof deck/*+*/; } type Outer = typeof deck;"},

		{"a file's own name", "deck/*+*/; let deck/*?*/ = 1; { let deck/*+*/ = 2; } export { deck/*+*/ };"},
		{"a file's own class", "deck/*+*/; class deck/*?*/ {} deck/*+*/ = 1; export {};"},
		{"a class in a namespace of two blocks",
			"namespace Table { export class deck/*?*/ {} } namespace Table { deck/*+*/ = 2; } deck/*+*/;"},
		{"a namespace of two blocks",
			"namespace Table { export let deck/*?*/ = 1; } namespace Table { deck/*+*/ = 2; } deck/*+*/;"},
		{"a name for every file", "declare global { let deck/*?*/: number; } deck/*+*/ = 1; export {};"},
		{"a var in a block", "deck/*+*/; { var deck/*?*/ = 1; } deck/*+*/;"},
		{"a parameter", "deck/*+*/; function show(deck/*?*/) { deck/*+*/; } deck/*+*/;"},
		{"a caught error", "deck/*+*/; try {} catch (deck/*?*/) { deck/*+*/; } deck/*+*/;"},
		{"a function's name", "deck/*+*/; { function deck/*?*/() {} } deck/*+*/;"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			got, marked, _ := decksInReach(test, "probe.ts", row.source)
			if len(got) == 0 || !slices.Equal(got, marked) {
				test.Errorf("the names in reach end at %v, want %v", got, marked)
			}
		})
	}
}

// TestANameInAJavaScriptCommentKeepsTheWholeFile holds the one name whose place says nothing about its block:
// the parser hangs `typeof deck` on the arrow, where it names the `let` inside, and leaves its place in the
// comment above.
func TestANameInAJavaScriptCommentKeepsTheWholeFile(test *testing.T) {
	test.Parallel()

	arrow := "const show = (cards) => { let deck/*?*/ = cards; return deck/*+*/; };\nshow(deck);"
	got, marked, everyDeck := decksInReach(test, "probe.js", arrow)
	if everyDeck != 3 || !slices.Equal(got, marked) {
		test.Errorf("without a comment the names in reach end at %v of %d, want %v of 3", got, everyDeck, marked)
	}
	got, _, everyDeck = decksInReach(test, "probe.js", "/** @returns {typeof deck} */\n"+arrow)
	if everyDeck != 4 || len(got) != 4 {
		test.Errorf("with a comment that names it %d of %d names are in reach, want 4 of 4", len(got), everyDeck)
	}
}

// functionsOf is a file of count small functions that all use the same few names: a `let` that is written,
// a `const`, a `let` nothing writes, a `let` nothing reads and a class.
func functionsOf(count int) string {
	var source strings.Builder
	for number := range count {
		fmt.Fprintf(&source, `export function made%d(items: number[]): number {
	let deck = [...items];
	deck = items;
	const hand = [...items];
	let seen: number | undefined;
	let idle = 0;
	idle = 1;
	class Table {}
	Table = hand;
	return deck.length + hand.length + (seen ?? 0);
}
`, number)
	}
	return source.String()
}

// askedOver runs one rule over a file of count functions, and returns the context it asked its questions in.
func askedOver(test *testing.T, subject rule.Rule[rule.NoOptions], count int) rule.Context {
	test.Helper()
	run := subject.Run
	var asked rule.Context
	subject.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		asked = ruleContext
		return run(ruleContext, options)
	}
	rule_testing.RunTyped(test, subject, "/repository/source/Made.ts", functionsOf(count))
	return asked
}

// TestAFileTwiceAsLongIsTwiceTheNames counts the names the rules that ask about each binding are handed, in a
// file and in one of twice as many functions.
//
// It counts what the index hands out and nothing else. A rule that walked the tree by itself would be handed no
// names, which is why none is a failure too.
func TestAFileTwiceAsLongIsTwiceTheNames(test *testing.T) {
	test.Parallel()

	for name, subject := range map[string]rule.Rule[rule.NoOptions]{
		"prefer-const":       withoutOptions(core.PreferConst),
		"no-const-assign":    core.NoConstAssign,
		"no-class-assign":    core.NoClassAssign,
		"no-unassigned-vars": core.NoUnassignedVariables,
	} {
		names := reference.HandedOut(askedOver(test, subject, 40))
		namesOfTwice := reference.HandedOut(askedOver(test, subject, 80))
		if names == 0 {
			test.Errorf("%s is handed no names, so it looks for them where this can't count", name)
		}
		if float64(namesOfTwice) > 2.2*float64(names) {
			test.Errorf("%s is handed %d names in 40 functions and %d in 80", name, names, namesOfTwice)
		}
	}
}

// TestUnreadNamesShareOneWalk holds the walk no-unused-vars makes for the loops that return at once to one for
// the file, however many names in it nothing reads. It can't see a walk made beside that one: what the rule
// costs as a file grows shows only when a run is measured.
func TestUnreadNamesShareOneWalk(test *testing.T) {
	test.Parallel()

	asked := askedOver(test, withoutOptions(core.NoUnusedVariables), 40)
	if walks := asked.FileCache.Fills()["core.namesInLoopsWithLeadingReturn"]; walks != 1 {
		test.Errorf("the walk is kept for the file %d times over 40 unread names, want once", walks)
	}
}

// withoutOptions is a rule that reads options, run as a config that gives it none runs it.
func withoutOptions[Options any](subject rule.Rule[Options]) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             subject.Name,
		NeedsTypeChecker: subject.NeedsTypeChecker,
		TypeReach:        subject.TypeReach,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return subject.Run(ruleContext, rule.Given[Options]{})
		},
	}
}
