package adamic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// hole is a slot one rule reports: what a value holds there, what it's seen as, the program around the two, with
// NARROW and WIDE where a type of each stands, and the finding.
type hole struct {
	run     func(test *testing.T, source string) rule_testing.Result
	narrow  string
	wide    string
	program string
	id      string
}

// holesInAShape is a hole of each kind to put inside a type. Every program made of one is accepted by tsc 6.0.3 and
// throws in Node once the slot is written, or the method called, through the wider type.
var holesInAShape = map[string]hole{
	"a writable field": {
		runInvariantMutable, "DogPen", "AnimalPen", animals + `interface DogPen { pet: Dog }
interface AnimalPen { pet: Animal }
declare const given: NARROW;
export const seen: WIDE = given;`, "mutableWidening",
	},
	"a method's parameter": {
		runInvariantMutable, "DogSink", "AnimalSink", animals + `interface DogSink { put(dog: Dog): string }
interface AnimalSink { put(animal: Animal): string }
declare const given: NARROW;
export const seen: WIDE = given;`, "methodParameterNarrowed",
	},
	"an indexed access": {
		func(test *testing.T, source string) rule_testing.Result {
			test.Helper()
			return runAdamic(test, NoIndexedAccessWrite, source)
		}, "number", "Key['value']", `declare const given: NARROW;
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
) rule_testing.Result {
	test.Helper()
	source := declarations + strings.NewReplacer(
		"NARROW", typeOf(each.narrow), "WIDE", typeOf(each.wide),
	).Replace(each.program)
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
	}
	result := each.run(test, source)
	if !isReported {
		rule_testing.ExpectClean(test, result)
		return result
	}
	rule_testing.ExpectFindings(test, result, each.id)
	expectSpans(test, source, result, "given")
	return result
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
					for range 3 {
						inner = "Shape<" + strings.Replace(row.argument, "HELD", inner, 1) + ">"
					}
					return inner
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
