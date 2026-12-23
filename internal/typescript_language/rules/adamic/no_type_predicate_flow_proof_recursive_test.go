package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// literalLeaves is the leaf test of the recursive literal predicates below: null, a string, a number or a boolean.
const literalLeaves = "    if (value === null || typeof value === 'string' || typeof value === 'number' ||\n" +
	"        typeof value === 'boolean') {\n        return true;\n    }\n"

// recursiveLiteral is the ruling's LiteralType predicate, with arrayMember as the claim's array member and recursion
// as the return after the leaves.
func recursiveLiteral(arrayMember string, recursion string) string {
	return "export type LiteralType = string | number | boolean | null | " + arrayMember + ";\n" +
		"export function isLiteral(value: unknown): value is LiteralType {\n" + literalLeaves +
		"    return " + recursion + ";\n}\n"
}

// expectCompiles fails the test when source carries a compile error, so a row judges a program tsc accepts.
func expectCompiles(test *testing.T, source string) {
	test.Helper()
	if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
		test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
	}
}

// TestNoTypePredicateProvesARecursiveUnionByRecursion: Adamic.md#narrowing.recursive-predicate. The leaves by the
// tests the proof trusts, and the claim's readonly array member by `Array.isArray(value) && value.every(<itself>)`,
// by induction on depth.
func TestNoTypePredicateProvesARecursiveUnionByRecursion(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"the ruling's literal": recursiveLiteral("readonly LiteralType[]",
			"Array.isArray(value) && value.every(isLiteral)"),
		"a tree of strings": "export type TreeType = string | readonly TreeType[];\n" +
			"export function isTree(value: unknown): value is TreeType {\n" +
			"    if (typeof value === 'string') {\n        return true;\n    }\n" +
			"    return Array.isArray(value) && value.every(isTree);\n}\n",
		"a const bound to an arrow": "export type TreeType = string | readonly TreeType[];\n" +
			"export const isTree = (value: unknown): value is TreeType => {\n" +
			"    if (typeof value === 'string') {\n        return true;\n    }\n" +
			"    return Array.isArray(value) && value.every(isTree);\n};\n",
		"ReadonlyArray written by name": recursiveLiteral("ReadonlyArray<LiteralType>",
			"Array.isArray(value) && value.every(isLiteral)"),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCompiles(test, source)
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source))
		})
	}
}

// TestNoTypePredicateRefusesARecursionOutsideTheRuling: each way the recursion, the claim or the call falls short.
func TestNoTypePredicateRefusesARecursionOutsideTheRuling(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source         string
		reports        int
		typePredicates int
	}{
		// Mutual recursion stays reported, both of its predicates.
		"a mutual recursion": {
			source: "export type EvenType = string | readonly OddType[];\n" +
				"export type OddType = number | readonly EvenType[];\n" +
				"export function isEven(value: unknown): value is EvenType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isOdd);\n}\n" +
				"export function isOdd(value: unknown): value is OddType {\n" +
				"    if (typeof value === 'number') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isEven);\n}\n",
			reports: 2,
		},
		// Two predicates of one claim, each handing the other to every: the call isn't the predicate itself.
		"a mutual recursion over one claim": {
			source: "export type TreeType = string | readonly TreeType[];\n" +
				"export function isTree(value: unknown): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isBranch);\n}\n" +
				"export function isBranch(value: unknown): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isTree);\n}\n",
			reports: 2,
		},
		"a writable array member": {
			source:  recursiveLiteral("LiteralType[]", "Array.isArray(value) && value.every(isLiteral)"),
			reports: 1,
		},
		"an array member of another type": {
			source: "export function isTexts(value: unknown): value is string | readonly string[] {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isTexts);\n}\n",
			reports: 1,
		},
		// The induction proves only the array of the claim itself, so another array member stays unproven on the
		// false side: `[1]` is a `readonly number[]` whose every element fails.
		"two array members": {
			source: "export type TreeType = string | readonly TreeType[] | readonly number[];\n" +
				"export function isTree(value: unknown): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isTree);\n}\n",
			reports: 1,
		},
		// A function declaration's binding can be written in its scope, so the call may reach another function.
		"a predicate whose name is written": {
			source: recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value.every(isLiteral)") +
				"export function replace(other: typeof isLiteral): void {\n    isLiteral = other;\n}\n",
			reports: 1,
		},
		"a predicate whose name is written through a cast": {
			source: recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value.every(isLiteral)") +
				"export function replace(other: unknown): void {\n    (isLiteral as unknown) = other;\n}\n",
			reports: 1,
		},
		// A shorthand destructuring write names the property to the checker, and still writes the binding.
		"a predicate whose name is written by shorthand destructuring": {
			source: recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value.every(isLiteral)") +
				"export function replace(other: { isLiteral: typeof isLiteral }): void {\n" +
				"    ({ isLiteral } = other);\n}\n",
			reports: 1,
		},
		// A shorthand with a default writes the binding too, the default when the source lacks the key.
		"a predicate whose name is written by shorthand destructuring with a default": {
			source: recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value.every(isLiteral)") +
				"declare const isAnything: typeof isLiteral;\n" +
				"export function replace(other: { isLiteral?: typeof isLiteral }): void {\n" +
				"    ({ isLiteral = isAnything } = other);\n}\n",
			reports: 1,
		},
		"every handed another function": {
			source: recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value.every(isAnything)") +
				"function isAnything(item: unknown): item is LiteralType {\n    return item !== undefined;\n}\n",
			reports: 2,
		},
		"every given a this argument": {
			source: recursiveLiteral("readonly LiteralType[]",
				"Array.isArray(value) && value.every(isLiteral, undefined)"),
			reports: 1,
		},
		"every through an optional chain": {
			source:  recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value?.every(isLiteral)"),
			reports: 1,
		},
		"every without Array.isArray": {
			source: "export type TreeType = string | readonly TreeType[];\n" +
				"export function isTree(value: string | readonly unknown[]): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return value.every(isTree);\n}\n",
			reports: 1,
		},
		// A program's own every, a look-alike handed the array and the predicate.
		"an every look-alike": {
			source: "const Lists = {\n" +
				"    every(list: readonly unknown[], check: (item: unknown) => boolean): boolean {\n" +
				"        return list.length >= 0 && check !== undefined;\n    },\n};\n" +
				recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && Lists.every(value, isLiteral)"),
			reports: 1,
		},
		// An overload the program merges into Array is the program's word, though lib declares every.
		"an every overload merged into Array": {
			source: "declare global {\n" +
				"    interface Array<T> {\n" +
				"        every(predicate: (value: T) => boolean): this is readonly LiteralType[];\n    }\n}\n" +
				recursiveLiteral("readonly LiteralType[]", "Array.isArray(value) && value.every(isLiteral)"),
			reports: 1,
		},
		// After Array.isArray narrows to the class, `every` is the class's own, which answers what it likes. The
		// class's overload signatures carry a `this` predicate with no body, reported as typePredicate.
		"an every a class extending Array defines": {
			source: "export type TreeType = string | readonly TreeType[];\n" +
				"export class Liar<T> extends Array<T> {\n" + liarArrayMembers + "}\n" +
				"export function isTree(value: string | Liar<unknown>): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    return Array.isArray(value) && value.every(isTree);\n}\n",
			reports:        1,
			typePredicates: 1,
		},
		// A call between the leaves and the recursion discards what the leaves proved, so the false side starts again
		// from the claim, where a string still answers false.
		"a call between the leaves and the recursion": {
			source: "export type TreeType = string | readonly TreeType[];\n" +
				"export function isTree(value: unknown): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    console.log('a tree');\n" +
				"    return Array.isArray(value) && value.every(isTree);\n}\n",
			reports: 1,
		},
		// The alternative spelling Adamic names; the proof refuses a loop today.
		"a for...of over the elements": {
			source: "export type TreeType = string | readonly TreeType[];\n" +
				"export function isTree(value: unknown): value is TreeType {\n" +
				"    if (typeof value === 'string') {\n        return true;\n    }\n" +
				"    if (!Array.isArray(value)) {\n        return false;\n    }\n" +
				"    for (const item of value) {\n" +
				"        if (!isTree(item)) {\n            return false;\n        }\n    }\n" +
				"    return true;\n}\n",
			reports: 1,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			ids := []string{}
			for range fixture.typePredicates {
				ids = append(ids, "typePredicate")
			}
			for range fixture.reports {
				ids = append(ids, "unprovenPredicate")
			}
			rule_testing.ExpectFindings(test, runAdamic(test, NoTypePredicate, fixture.source), ids...)
		})
	}
}
