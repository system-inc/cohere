package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// arrayPositionPrelude declares the shapes the rows read: a weak options interface, as a test group's options are,
// and a row a table holds.
const arrayPositionPrelude = "interface OptionsInterface {\n" +
	"    readonly skip?: string;\n" +
	"    readonly concurrent?: boolean;\n" +
	"}\n" +
	"interface RowInterface {\n" +
	"    readonly name: string;\n" +
	"}\n"

// arrayPositionCheck is a predicate named hasRowsFirst over parameter, claiming claim, whose body is body.
func arrayPositionCheck(parameter, claim string, body ...string) string {
	return arrayPositionPrelude +
		"export function hasRowsFirst(\n" +
		"    parameters: " + parameter + ",\n" +
		"): parameters is " + claim + " {\n" +
		strings.Join(body, "\n") + "\n" +
		"}\n"
}

const (
	// arrayPositionOptions and arrayPositionRows are Test.ts's two tuples after a group's name, options or rows first.
	arrayPositionOptions = "readonly [options: OptionsInterface, body: () => void]"
	arrayPositionRows    = "readonly [rows: readonly RowInterface[], body: (row: RowInterface) => void]"

	// arrayPositionWritablePair is the same two shapes as writable tuples, whose position can be written.
	arrayPositionWritablePair = "[options: OptionsInterface, body: () => void] | [rows: RowInterface[], body: () => void]"
)

// TestNoTypePredicateProvesAnArrayPositionDiscriminant: Adamic.md#narrowing.array-position-discriminant.
// `Array.isArray(p[N])` on a union of tuples, each of whose item at N is decided an array or not, proves the members
// whose item is an array, both ways, when the claim is exactly those. Every near miss of the four conditions reports.
func TestNoTypePredicateProvesAnArrayPositionDiscriminant(test *testing.T) {
	test.Parallel()
	pair := arrayPositionOptions + " | " + arrayPositionRows
	proven := map[string]string{
		"Test.ts's shape, rows first": arrayPositionCheck(pair, arrayPositionRows,
			"    return Array.isArray(parameters[0]);"),
		"options first, under !": arrayPositionCheck(pair, arrayPositionOptions,
			"    return !Array.isArray(parameters[0]);"),
		"the test as an if's condition": arrayPositionCheck(pair, arrayPositionRows,
			"    if(Array.isArray(parameters[0])) {",
			"        return true;",
			"    }",
			"    return false;"),
		"writable tuples with nothing written": arrayPositionCheck(
			"[options: OptionsInterface, body: () => void] | [rows: RowInterface[], body: () => void]",
			"[rows: RowInterface[], body: () => void]",
			"    return Array.isArray(parameters[0]);"),
		"an item that is a string or a function": arrayPositionCheck(
			"readonly [label: string, body: () => void] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"a later index every member has": arrayPositionCheck(
			"readonly [name: string, rows: readonly string[]] | readonly [name: string, label: string]",
			"readonly [name: string, rows: readonly string[]]",
			"    return Array.isArray(parameters[1]);"),
		"an item that is a tuple": arrayPositionCheck(
			"readonly [pair: readonly [number, number]] | readonly [label: string]",
			"readonly [pair: readonly [number, number]]",
			"    return Array.isArray(parameters[0]);"),
		"an assertion over if(!test) throw": arrayPositionPrelude +
			"export function assertRowsFirst(\n" +
			"    parameters: " + pair + ",\n" +
			"): asserts parameters is " + arrayPositionRows + " {\n" +
			"    if(!Array.isArray(parameters[0])) {\n" +
			"        throw new Error('expected rows first');\n" +
			"    }\n" +
			"}\n",
	}
	for name, source := range proven {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source))
		})
	}

	refused := map[string]string{
		// Condition 1: a literal index every member has.
		"a non-literal index": arrayPositionPrelude +
			"const first = 0 as number;\n" +
			"export function hasRowsFirst(\n" +
			"    parameters: " + pair + ",\n" +
			"): parameters is " + arrayPositionRows + " {\n" +
			"    return Array.isArray(parameters[first]);\n" +
			"}\n",
		"an index one member holds optionally": arrayPositionCheck(
			"readonly [name: string, rows?: readonly string[]] | readonly [name: string, label: string]",
			"readonly [name: string, rows?: readonly string[]]",
			"    return Array.isArray(parameters[1]);"),
		// An empty rest puts the rows at index 0, while the tuple's argument there reads number.
		"a rest element before the index": arrayPositionCheck(
			"readonly [...counts: number[], rows: readonly string[]] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"a member that is an array, not a tuple": arrayPositionCheck(
			"readonly (readonly string[])[] | readonly [label: string]",
			"readonly (readonly string[])[]",
			"    return Array.isArray(parameters[0]);"),
		// Condition 2: each member's item at the index decided.
		"an item typed unknown": arrayPositionCheck(
			"readonly [value: unknown] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item typed with a length": arrayPositionCheck(
			"readonly [value: { length: number }] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item typed object": arrayPositionCheck(
			"readonly [value: object] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item typed ArrayLike of a string, which readonly unknown[] isn't assignable to": arrayPositionCheck(
			"readonly [value: ArrayLike<string>] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item typed Iterable of a string, which readonly unknown[] isn't assignable to": arrayPositionCheck(
			"readonly [value: Iterable<string>] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item typed with a numeric key": arrayPositionCheck(
			"readonly [value: { 0: string }] | readonly [rows: readonly string[]]",
			"readonly [rows: readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item holding an array beside a string": arrayPositionCheck(
			"readonly [value: string | readonly string[]] | readonly [label: number]",
			"readonly [value: string | readonly string[]]",
			"    return Array.isArray(parameters[0]);"),
		"an item typed by a type parameter": arrayPositionPrelude +
			"export function hasRowsFirst<Value>(\n" +
			"    parameters: readonly [value: Value] | readonly [rows: readonly string[]],\n" +
			"): parameters is readonly [rows: readonly string[]] {\n" +
			"    return Array.isArray(parameters[0]);\n" +
			"}\n",
		// Condition 3: the claim exactly the members whose item is an array.
		"a claim one member too wide": arrayPositionCheck(pair, pair,
			"    return Array.isArray(parameters[0]);"),
		"a claim one member too narrow": arrayPositionCheck(
			pair+" | readonly [rows: readonly string[]]",
			arrayPositionRows,
			"    return Array.isArray(parameters[0]);"),
		"the claim of the other side": arrayPositionCheck(pair, arrayPositionOptions,
			"    return Array.isArray(parameters[0]);"),
		// Condition 4: the position not written between the test and its use.
		"a writable tuple written between": arrayPositionPrelude +
			"export function hasRowsFirst(\n" +
			"    parameters: " + arrayPositionWritablePair + ",\n" +
			"): parameters is [rows: RowInterface[], body: () => void] {\n" +
			"    if(Array.isArray(parameters[0])) {\n" +
			"        parameters[0] = { skip: 'written' };\n" +
			"        return true;\n" +
			"    }\n" +
			"    return false;\n" +
			"}\n",
		// A check after the write marks the path checked again and throws on its other side, so only the dropped test
		// stands between the write and a proof: both members have two elements.
		"a writable tuple written between the test and a later check": arrayPositionPrelude +
			"export function hasRowsFirst(\n" +
			"    parameters: " + arrayPositionWritablePair + ",\n" +
			"): parameters is [rows: RowInterface[], body: () => void] {\n" +
			"    if(Array.isArray(parameters[0])) {\n" +
			"        parameters[0] = { skip: 'written' };\n" +
			"        if(parameters.length !== 2) {\n" +
			"            throw new Error('a group takes two arguments');\n" +
			"        }\n" +
			"        return true;\n" +
			"    }\n" +
			"    return false;\n" +
			"}\n",
		// The test only as a whole condition or value: inside && it narrows nothing.
		"the test inside &&": arrayPositionCheck(pair, arrayPositionRows,
			"    return parameters.length === 2 && Array.isArray(parameters[0]);"),
	}
	for name, source := range refused {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectFindings(test, runAdamic(test, NoTypePredicate, source), "unprovenPredicate")
		})
	}
}
