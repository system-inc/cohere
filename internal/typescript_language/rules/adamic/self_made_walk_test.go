package adamic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// hole is a slot one rule reports: what a value holds there and what it's seen as, the types those need, a program with
// `NARROW` and `WIDE` where a type around each stands, and the finding.
type hole struct {
	run          func(test *testing.T, source string) rule_testing.Result
	declarations string
	narrow       string
	wide         string
	program      string
	id           string
}

// holesInAShape is a hole of each kind to put inside a type. Programs of all three, written nested, inferred, and made
// by a method, were run in Node one to five deep: tsc 7.1.1-rc accepts each, and it throws once the slot is written, or
// the method called, through the wider type (#qnrcr3g).
var holesInAShape = map[string]hole{
	"a writable field": {
		runInvariantMutable, animals + `interface DogPen { pet: Dog }
interface AnimalPen { pet: Animal }
`, "DogPen", "AnimalPen", `declare const given: NARROW;
export const seen: WIDE = given;`, "mutableWidening",
	},
	"a method's parameter": {
		runInvariantMutable, animals + `interface DogSink { put(dog: Dog): string }
interface AnimalSink { put(animal: Animal): string }
`, "DogSink", "AnimalSink", `declare const given: NARROW;
export const seen: WIDE = given;`, "methodParameterNarrowed",
	},
	"an indexed access": {
		func(test *testing.T, source string) rule_testing.Result {
			test.Helper()
			return runAdamic(test, NoIndexedAccessWrite, source)
		}, "", "number", "Key['value']", `declare const given: NARROW;
export function make<Key extends { readonly value: number }>(): WIDE { return given; }`, "indexedAccessWrite",
	},
}

// steps is a type whose method hands back itself with the first of its arguments taken off, so each call shows a type
// the one before it didn't.
const steps = `type RestType<All extends readonly unknown[]> =
	All extends readonly [unknown, ...infer Later] ? Later : [];
interface Steps<All extends readonly unknown[]> { readonly held: All[0]; next(): Steps<RestType<All>> }
`

// atTheStep is a Steps whose held is inner after next is called calls times.
func atTheStep(inner string, calls int) string {
	return "Steps<[" + strings.Repeat("'step', ", calls) + inner + "]>"
}

// expectAtItsSource runs one hole with its two types put in by typeOf, after declarations, and expects it at the value
// given or, where isReported is false, nowhere.
func expectAtItsSource(
	test *testing.T,
	each hole,
	declarations string,
	typeOf func(inner string) string,
	isReported bool,
) {
	test.Helper()
	source := declarations + each.declarations + strings.NewReplacer(
		"NARROW", typeOf(each.narrow), "WIDE", typeOf(each.wide),
	).Replace(each.program)
	if isReported {
		expectAlone(test, each, source, "given")
		return
	}
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
	}
	rule_testing.ExpectClean(test, each.run(test, source))
}

// expectAlone runs one hole's rule over source and expects it once, at span, and nothing else.
func expectAlone(test *testing.T, each hole, source string, span string) {
	test.Helper()
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
	}
	result := each.run(test, source)
	rule_testing.ExpectFindings(test, result, each.id)
	expectSpans(test, source, result, span)
}

// TestAHoleAMethodMakesIsReportedAtTheSecond: a type that hands back itself is walked to what its first call gives, the
// second Steps in a row. A hole that shows first at the third or the fourth is real and is let go on purpose
// (#qnrcr3g): a chainable type has such a step for each of its methods, and following each to the third made one site
// of a query builder cost more than the rest of a large file. These rows are red the day the walk goes further.
func TestAHoleAMethodMakesIsReportedAtTheSecond(test *testing.T) {
	test.Parallel()
	for name, each := range holesInAShape {
		for level := 1; level <= 4; level++ {
			test.Run(fmt.Sprintf("%s, at step %d", name, level), func(test *testing.T) {
				test.Parallel()
				expectAtItsSource(test, each, steps, func(inner string) string {
					return atTheStep(inner, level-1)
				}, level <= 2)
			})
		}
	}
}

// TestAHoleInATypeNestedAsWrittenIsReported: the walk stops at what a type made itself and not at what somebody nested,
// however many of one generic stand in another. A type may be nested by name, as inferred from a value, behind a
// method, in a list, in an interface of the project's, or under an alias, and a generic may read a part of it.
func TestAHoleInATypeNestedAsWrittenIsReported(test *testing.T) {
	test.Parallel()
	const shape = "interface Shape<Held> { readonly held: Held }\n"
	nested := func(levels int, inner string) string {
		return strings.Repeat("Shape<", levels) + inner + strings.Repeat(">", levels)
	}
	for name, each := range holesInAShape {
		for levels := 2; levels <= 4; levels++ {
			test.Run(fmt.Sprintf("%s, written %d deep", name, levels), func(test *testing.T) {
				test.Parallel()
				expectAtItsSource(test, each, shape, func(inner string) string { return nested(levels, inner) }, true)
			})
			test.Run(fmt.Sprintf("%s, inferred %d deep", name, levels), func(test *testing.T) {
				test.Parallel()
				inferred := each
				inferred.program = strings.Replace(each.program, "declare const given: NARROW;",
					fmt.Sprintf("declare function shape<Held>(held: Held): Shape<Held>;\n"+
						"declare const innermost: %s;\nconst given = %sinnermost%s;", each.narrow,
						strings.Repeat("shape(", levels), strings.Repeat(")", levels)), 1)
				expectAtItsSource(test, inferred, shape, func(inner string) string {
					return nested(levels, inner)
				}, true)
			})
		}
		// Each row is a shape, and what its argument is written as around the next shape in, or the hole.
		for way, row := range map[string]struct{ declarations, argument string }{
			"behind a method": {"interface Shape<Held> { held(): Held }\n", "HELD"},
			"in a list":       {"interface Shape<Held> { readonly held: readonly Held[] }\n", "HELD"},
			"under an alias":  {"type Shape<Held> = { readonly held: Held };\n", "HELD"},
			"in another type": {
				`interface Kept<Held> { readonly kept: Held }
interface Shape<Held> { readonly held: Kept<Held> }
`, "HELD",
			},
			"in a field of what it was given": {
				"interface Shape<Given extends { readonly in: unknown }> { readonly held: Given['in'] }\n",
				"{ readonly in: HELD }",
			},
			"at a place in what it was given": {
				"interface Shape<Given extends readonly unknown[]> { readonly held: Given[0] }\n", "readonly [HELD, 1]",
			},
			"in a member of what it was given": {
				"interface Shape<Given> { readonly held: Exclude<Given, undefined> }\n", "HELD | undefined",
			},
		} {
			test.Run(name+", 3 deep, "+way, func(test *testing.T) {
				test.Parallel()
				if each.id == "indexedAccessWrite" && strings.Contains(row.declarations, "Exclude") {
					test.Skip("Exclude of an open indexed access is a conditional type, which that rule doesn't judge")
				}
				expectAtItsSource(test, each, row.declarations, func(inner string) string {
					text := inner
					for range 3 {
						text = "Shape<" + strings.Replace(row.argument, "HELD", text, 1) + ">"
					}
					return text
				}, true)
			})
		}
	}
}

// TestAFindingDoesNotTurnOnWhatALineElsewhereNames: whether a type made itself is read from its type arguments and
// never from which type was asked for first, so a line that names the types a call gives changes nothing, before the
// value or after it. Told by type ids, as tsc tells it, the third step is reported with such a line and not without.
func TestAFindingDoesNotTurnOnWhatALineElsewhereNames(test *testing.T) {
	test.Parallel()
	each := holesInAShape["a writable field"]
	fields := strings.Replace(steps, "next(): Steps", "readonly next: Steps", 1)
	var named strings.Builder
	for calls := range 3 {
		for side, inner := range []string{each.narrow, each.wide} {
			_, _ = fmt.Fprintf(&named, "export declare const named%d%d: %s;\n", calls, side, atTheStep(inner, calls))
		}
	}
	value := "declare const given: NARROW;\n"
	for where, program := range map[string]string{
		"nowhere": each.program,
		"before":  strings.Replace(each.program, value, named.String()+value, 1),
		"after":   each.program + "\n" + named.String(),
	} {
		for level := 2; level <= 4; level++ {
			test.Run(fmt.Sprintf("named %s, at step %d", where, level), func(test *testing.T) {
				test.Parallel()
				named := each
				named.program = program
				expectAtItsSource(test, named, fields, func(inner string) string {
					return atTheStep(inner, level-1)
				}, level <= 2)
			})
		}
	}
}

// TestAStopIsNotTakenForAnAnswer: a pair met first where the walk stops inside it is walked again where it doesn't. Far
// leads to near's own type after one call, so the hole in there is out of reach by that way and in reach by near's.
func TestAStopIsNotTakenForAnAnswer(test *testing.T) {
	test.Parallel()
	for name, each := range holesInAShape {
		for order, members := range (twoMembers{
			"interface Both<Far, Near> { ONE; TWO }\n", "readonly far: Far", "readonly near: Near",
		}).inEachOrder() {
			test.Run(name+", "+order, func(test *testing.T) {
				test.Parallel()
				expectAtItsSource(test, each, steps+members, func(inner string) string {
					return "Both<" + atTheStep(inner, 2) + ", " + atTheStep(inner, 1) + ">"
				}, true)
			})
		}
	}
}

// TestAPairOneSiteCutShortIsWalkedAtTheNext: two sites of one file, where the first comes to a pair with another of its
// generic around it and stops inside, and the second comes to the same pair with none. What the first left unwalked is
// where the hole is, so only a walk that took the first site's stop for an answer is quiet at the second.
func TestAPairOneSiteCutShortIsWalkedAtTheNext(test *testing.T) {
	test.Parallel()
	for name, each := range holesInAShape {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectAlone(test, each, steps+each.declarations+fmt.Sprintf(`declare const cutShort: %s;
declare const whole: %s;
export function see<Key extends { readonly value: number }>(key: Key): Key {
	const first: %s = cutShort;
	const second: %s = whole;
	void first;
	void second;
	return key;
}`, atTheStep(each.narrow, 2), atTheStep(each.narrow, 1), atTheStep(each.wide, 2), atTheStep(each.wide, 1)), "whole")
		})
	}
}

// TestThePagesSayWhatIsLetGo runs the program each rule's page shows, whose first site is reported and whose second,
// a hole that first shows after `x.next().next()`, is not.
func TestThePagesSayWhatIsLetGo(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		hole   string
		source string
	}{
		"invariant-mutable": {"a writable field", animals + `declare const cat: Animal;
declare const first: Steps<[1, { pet: Dog }]>;
declare const second: Steps<[1, 1, { pet: Dog }]>;
{ const x: Steps<[1, { pet: Animal }]> = first; x.next().held.pet = cat; }
{ const x: Steps<[1, 1, { pet: Animal }]> = second; x.next().next().held.pet = cat; }`},
		"no-indexed-access-write": {"an indexed access", `declare const first: Steps<[1, number]>;
declare const second: Steps<[1, 1, number]>;
export function make<Key extends { readonly value: number }>(names: Record<Key['value'], string>): void {
    { const x: Steps<[1, Key['value']]> = first; names[x.next().held].trim(); }
    { const x: Steps<[1, 1, Key['value']]> = second; names[x.next().next().held].trim(); }
}`},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectAlone(test, holesInAShape[row.hole], steps+row.source, "first")
		})
	}
}

// TestAFindingNamesTheNearestWay: a chainable type's hole is at the end of every chain of its methods, and the finding
// names one a reader can follow, two calls away at most.
func TestAFindingNamesTheNearestWay(test *testing.T) {
	test.Parallel()
	source := animals + `interface Items<Item> {
	chunk(): Items<readonly Item[]>;
	concat(other: readonly Item[]): Items<Item>;
}
declare const dogs: Items<Dog>;
export const seen: Items<Animal> = dogs;`
	result := runInvariantMutable(test, source)
	rule_testing.ExpectFindings(test, result, "methodParameterNarrowed")
	const slot = "`dogs.chunk().concat(other)`"
	if message := result.Diagnostics[0].Message.Description; !strings.Contains(message, slot) {
		test.Errorf("the finding names another slot than %s: %s", slot, message)
	}
}
