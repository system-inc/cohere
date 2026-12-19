package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// exactMarkerHome is the ExactType marker's home as Nexus and Adamic's standard library declare it, Markers.ts beside
// every marker row.
const exactMarkerHome = "export type ExactType<T> = T;\n"

// exactMarkerFiles are the files every marker row's program holds beside its Case.ts.
var exactMarkerFiles = map[string]string{"Markers.ts": exactMarkerHome}

// markerPrelude is exactPrelude with each tag written as the marker. merged's type parameter is its own, bound at each
// call, and its return type names it, which (c) asks of a marker on a type parameter.
const markerPrelude = `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
declare const wide: { a: number };
declare const flag: boolean;
export function merged<Shape extends object>(shape: ExactType<Shape>): Shape {
	return { ...base, ...shape };
}
export function strict(shape: ExactType<{ a: number }>): object {
	return { ...base, ...shape };
}
`

// markerPropertyPrelude is propertyPrelude with each tag written as the marker.
const markerPropertyPrelude = `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
declare const flag: boolean;
type Check = (value: unknown) => boolean;
declare const isString: Check;
type NameShape = { readonly name: Check };
export interface Facts {
	readonly shape: ExactType<NameShape>;
	readonly exact: boolean;
}
declare const facts: Facts;
declare const loose: { readonly shape: NameShape; readonly exact: boolean };
export function spread(shape: ExactType<NameShape>): object {
	return { ...base, ...shape };
}
`

// TestExactMarkerAcceptsWhatTheTagAccepts: every argument form and every checked way to the body the tag's rows admit
// passes with the contract written as the marker, and every acquisition of a property the tag's rows admit passes
// with the property marked (Adamic's condition e: the trust in the body and the checks at each way in are read from
// the same declaration).
func TestExactMarkerAcceptsWhatTheTagAccepts(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, exactArgumentAcceptedRows())
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, exactCheckedWayRows())
	runPropertyRowsAfter(test, markerPropertyPrelude, exactMarkerFiles, exactPropertyAcceptedRows())
}

// TestExactMarkerReportsWhatTheTagReports: every argument the contract can't see is exact, every unchecked way to the
// body, and every inexact acquisition of a property the tag's rows report is reported the same with the marker.
func TestExactMarkerReportsWhatTheTagReports(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, exactArgumentReportedRows())
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, exactUncheckedWayRows())
	runPropertyRowsAfter(test, markerPropertyPrelude, exactMarkerFiles, exactPropertyReportedRows())
}

// TestExactMarkerIsReadFromTheTypeNodeAsWritten (Adamic's condition a): the checker erases the alias, so only an
// annotation naming the marker counts. A parameter whose type is a marked type reached any other way, through an
// alias of it or read off another parameter, holds nothing exact, and the marker written in an alias's body is
// misplaced there. The marker reached through a renamed import, a namespace import or a re-export counts.
func TestExactMarkerIsReadFromTheTypeNodeAsWritten(test *testing.T) {
	test.Parallel()
	files := map[string]string{"Markers.ts": exactMarkerHome, "Reexport.ts": "export * from './Markers.ts';\n"}
	runExactRowsAfter(test, markerPrelude, files, map[string]exactRow{
		"a renamed import": {source: `import type { ExactType as Exact } from './Markers.ts';
function renamed(shape: Exact<{ a: number }>): object { return { ...base, ...shape }; }
renamed({ a: 1 });`},
		"a namespace import": {source: `import type * as Markers from './Markers.ts';
function named(shape: Markers.ExactType<{ a: number }>): object { return { ...base, ...shape }; }
named({ a: 1 });`},
		"a re-export": {source: `import type { ExactType as Passed } from './Reexport.ts';
function passed(shape: Passed<{ a: number }>): object { return { ...base, ...shape }; }
passed({ a: 1 });`},
		"an alias of a marked type": {`type MarkedType = ExactType<{ a: number }>;
function aliased(shape: MarkedType): object { return { ...base, ...shape }; }`,
			[]string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...shape"}},
		"a marked parameter's type read off it": {`function read(shape: Parameters<typeof strict>[0]): object {
	return { ...base, ...shape };
}`, []string{"laterSpread"}, []string{"...shape"}},
	})
}

// TestExactMarkerCountsOnlyAsTheOutermostTypeOfAParameterOrProperty (Adamic's condition b): a parameter's type,
// optional or in parentheses, `ExactType<S> | undefined`, and a readonly property signature's type, optional too, each
// count.
// Anywhere else the marker is reported as misplaced and declares nothing, so a spread it would have let pass is
// reported beside it.
func TestExactMarkerCountsOnlyAsTheOutermostTypeOfAParameterOrProperty(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, map[string]exactRow{
		"an optional parameter": {source: `function optional(shape?: ExactType<{ a: number }>): object {
	return { ...base, ...shape };
}
optional({ a: 1 });`},
		"in parentheses": {source: `function wrapped(shape: (ExactType<{ a: number }>)): object {
	return { ...base, ...shape };
}`},
		"in a union with undefined": {source: `function either(shape: ExactType<{ a: number }> | undefined): object {
	return { ...base, ...shape };
}
either({ a: 1 });`},
		"a readonly property, optional": {source: `interface Facts {
	readonly shape?: ExactType<{ readonly a: number }>;
}
declare const facts: Facts;
const made = { ...base, ...facts.shape };`},
		"a constructor's parameter property": {source: `class Holder {
	constructor(readonly shape: ExactType<{ a: number }>) {}
}
declare const holder: Holder;
strict(holder.shape);`},
		"in a union with null": {`function nullable(shape: ExactType<{ a: number }> | null): object {
	return { ...base, ...shape };
}`,
			[]string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...shape"}},
		"an array's element": {`function many(shapes: ExactType<{ a: number }>[]): object {
	return { ...base, ...shapes[0] };
}`,
			[]string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...shapes[0]"}},
		"a generic argument": {`function frozen(shape: Readonly<ExactType<{ a: number }>>): object {
	return { ...base, ...shape };
}`, []string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...shape"}},
		"an arrow's return type": {`const make = (): ExactType<{ a: number }> => ({ a: 1 });`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a variable": {`const made: ExactType<{ a: number }> = { a: 1 };`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a class field": {`class Holder { readonly shape: ExactType<{ a: number }> = { a: 1 }; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"an arrow's parameter": {`const arrow = (shape: ExactType<{ a: number }>): object => ({ ...base, ...shape });`,
			[]string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...shape"}},
		"a function expression's parameter": {`const expression = function (shape: ExactType<{ a: number }>): object {
	return { ...base, ...shape };
};`, []string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...shape"}},
		"a function type's parameter": {`type MergeType = (shape: ExactType<{ a: number }>) => object;`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a destructured parameter": {`function destructured({ a }: ExactType<{ a: number }>): number { return a; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a writable property": {`interface Loose { shape: ExactType<{ readonly a: number }> }
declare const loose: Loose;
const made = { ...base, ...loose.shape };`, []string{"writableExactProperty", "laterSpread"},
			[]string{"ExactType<{ readonly a: number }>", "...loose.shape"}},
	})
}

// TestExactMarkerOfATypeParameterCountsOnlyWhereACallBindsIt (Adamic's condition c): a marker on the function's own
// type parameter, which each call binds and the signature names beyond the marker, counts, and each call's argument
// is judged by where it comes from, never by comparing its type with the T the call inferred from that very type.
// Adamic's program, a widened const whose type binds T exactly while it still carries `b`, is reported at the call,
// with an explicit type argument too. A type parameter no call binds, a class's, an interface's or a property's, and
// one the marker alone names, are reported and declare nothing.
func TestExactMarkerOfATypeParameterCountsOnlyWhereACallBindsIt(test *testing.T) {
	test.Parallel()
	const object = `function object<T extends object>(shape: ExactType<T>): T { return { ...base, ...shape }; }
`
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, map[string]exactRow{
		"Adamic's program": {object + `const x = { a: 1, b: 2 };
const v: { a: number } = x;
const made = object(v);`, []string{"inexactArgument"}, []string{"v"}},
		"Adamic's program with an explicit type argument": {object + `const x = { a: 1, b: 2 };
const v: { a: number } = x;
const made = object<{ a: number }>(v);`, []string{"inexactArgument"}, []string{"v"}},
		"a fresh literal": {source: object + `const made = object({ a: 1 });`},
		"an unwidened literal const": {source: object + `const Fresh = { a: 1, b: 2 };
const made = object(Fresh);`},
		"a marked parameter passed on": {source: object + `function relay<Relayed extends object>(
	shape: ExactType<Relayed>,
): Relayed { return object(shape); }`},
		"taken as a value": {object + `const run = object;`, []string{"takenAsValue"}, []string{"object"}},
		"called by call":   {object + `object.call(undefined, wide);`, []string{"takenAsValue"}, []string{"object"}},
		"a spread argument list": {object + `declare const parts: [{ a: number }]; object(...parts);`,
			[]string{"spreadArgument"}, []string{"...parts"}},
		"a type parameter only the marker names": {`
function generic<Shape extends object>(shape: ExactType<Shape>): object {
	return { ...base, ...shape };
}`, []string{"genericExactMarker", "laterSpread"}, []string{"ExactType<Shape>", "...shape"}},
		"one in parentheses": {`function generic<Shape extends object>(shape: ExactType<(Shape)>): object {
	return { ...base, ...shape };
}`, []string{"genericExactMarker", "laterSpread"}, []string{"ExactType<(Shape)>", "...shape"}},
		"a class's type parameter": {`class Box<Shape extends object> {
	merge(shape: ExactType<Shape>): Shape { return { ...base, ...shape }; }
}`, []string{"genericExactMarker", "laterSpread"}, []string{"ExactType<Shape>", "...shape"}},
		"an interface's type parameter": {`interface Merger<Shape extends object> {
	merge(shape: ExactType<Shape>): Shape;
}`, []string{"genericExactMarker"}, []string{"ExactType<Shape>"}},
		"a property's type parameter": {`interface Facts<Shape extends object> {
	readonly shape: ExactType<Shape>;
}
declare const facts: Facts<{ a: number }>;
const made = { ...base, ...facts.shape };`, []string{"genericExactMarker", "laterSpread"},
			[]string{"ExactType<Shape>", "...facts.shape"}},
		"an outer function's type parameter": {`function outer<Shape extends object>(made: Shape): Shape {
	function inner(shape: ExactType<Shape>): Shape { return { ...base, ...shape }; }
	return inner(made);
}`, []string{"genericExactMarker", "laterSpread"}, []string{"ExactType<Shape>", "...shape"}},
		"a known shape holding a type parameter": {source: `function holding<Value>(
	shape: ExactType<{ value: Value }>,
): object {
	return { ...base, ...shape };
}`},
	})
}

// TestExactMarkerCountsOnlyFromItsHome (Adamic's condition d, narrowed): the marker is an alias written exactly
// `export type ExactType<T> = T`, in any file, every declaration of its symbol the alias. An identity alias of the name
// in any other spelling, or the alias with a value merged into its name, looks like the marker, so it is reported
// where it is used as one as a marker cohere can't trust. An alias of the name with another body, a GraphQL codegen's
// mapped type among them, is a different type: not reported. Each grants nothing, so the spread it would have let pass
// is reported.
func TestExactMarkerCountsOnlyFromItsHome(test *testing.T) {
	test.Parallel()
	untrusted := []string{"untrustedExactMarker", "laterSpread"}
	different := []string{"laterSpread"}
	for name, row := range map[string]struct {
		home string
		ids  []string
	}{
		"the home":                        {"export type ExactType<T> = T;\n", nil},
		"another type parameter's name":   {"export type ExactType<Shape> = Shape;\n", untrusted},
		"a constraint":                    {"export type ExactType<T extends object> = T;\n", untrusted},
		"not exported, passed on by name": {"type ExactType<T> = T;\nexport type { ExactType };\n", untrusted},
		"a value merged into its name":    {"export type ExactType<T> = T;\nexport const ExactType = 1;\n", untrusted},
		"another body":                    {"export type ExactType<T> = Readonly<T>;\n", different},
		"a GraphQL codegen's mapped type": {
			"export type ExactType<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };\n", different},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := `import type { ExactType } from './Home.ts';
declare const base: { z: number };
export function marked(shape: ExactType<{ a: number }>): object {
	return { ...base, ...shape };
}
`
			result := runGuarded(test, map[string]string{"Case.ts": source, "Home.ts": row.home}, heldGuardsOn)
			if len(row.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, row.ids...)
			if len(row.ids) == 1 {
				expectSpans(test, source, result, "...shape")
				return
			}
			expectSpans(test, source, result, "ExactType<{ a: number }>", "...shape")
		})
	}
}

// TestExactMarkerCountsFromAnAdamicModule: Adamic's standard library serves the marker under an `adamic:` specifier,
// with no file of its own, so the marker is read from the module's declaration however it is served, here declared for
// the compiler, and held to the same exact spelling as any other.
func TestExactMarkerCountsFromAnAdamicModule(test *testing.T) {
	test.Parallel()
	const source = `import type { ExactType } from 'adamic:shapes/Exact';
declare const base: { z: number };
declare const wide: { a: number };
export function marked(shape: ExactType<{ a: number }>): object {
	return { ...base, ...shape };
}
marked(wide);
`
	served := runGuarded(test, map[string]string{"Case.ts": source,
		"Adamic.d.ts": "declare module 'adamic:shapes/Exact' {\n    export type ExactType<T> = T;\n}\n"}, heldGuardsOn)
	rule_testing.ExpectFindings(test, served, "inexactArgument")
	expectSpans(test, source, served, "wide")
	misspelled := runGuarded(test, map[string]string{"Case.ts": source,
		"Adamic.d.ts": "declare module 'adamic:shapes/Exact' {\n    export type ExactType<Shape> = Shape;\n}\n"},
		heldGuardsOn)
	rule_testing.ExpectFindings(test, misspelled, "untrustedExactMarker", "laterSpread")
	expectSpans(test, source, misspelled, "ExactType<{ a: number }>", "...shape")
}

// TestExactMarkerHoldsEveryOverloadToOneContract: a call resolves to an overload and runs the one body, so a marker
// on the implementation alone would let a call through an unmarked overload pass anything into a body that trusts it.
// Every overload of one function says the same, marker or tag, or the one that doesn't is reported.
func TestExactMarkerHoldsEveryOverloadToOneContract(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, map[string]exactRow{
		"a marker on the implementation alone": {`function over(shape: { a: number }): object;
function over(shape: ExactType<{ a: number }>): object { return { ...base, ...shape }; }
over(wide);`, []string{"untaggedHere"}, []string{"over"}},
		"a marker on the overload alone": {`function over(shape: ExactType<{ a: number }>): object;
function over(shape: { a: number }): object { return { ...base, ...shape }; }`,
			[]string{"untaggedHere", "laterSpread"}, []string{"over", "...shape"}},
		"a marker on every declaration": {source: `function over(shape: ExactType<{ a: number }>): object;
function over(shape: ExactType<{ a: number }>, label: string): object;
function over(shape: ExactType<{ a: number }>, label?: string): object { return { ...base, ...shape }; }
over({ a: 1 });`},
		"a marker on the overload, a tag on the implementation": {source: `
function over(shape: ExactType<{ a: number }>): object;
/** @exact shape */
function over(shape: { a: number }): object { return { ...base, ...shape }; }
over({ a: 1 });`},
	})
}

// TestExactMarkerTrustsAndChecksTogether (Adamic's condition e): the one marker is what both the body's spread and
// every call read, so the body passes and a call passing a value the contract can't see is exact is reported, in the
// same program, with the tag nowhere.
func TestExactMarkerTrustsAndChecksTogether(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, map[string]exactRow{
		"the body trusted, a call checked": {`strict({ a: 1 });
strict(wide);`, []string{"inexactArgument"}, []string{"wide"}},
		"a property's read trusted, its acquisition checked": {`interface Facts {
	readonly shape: ExactType<{ readonly a: number }>;
}
declare const facts: Facts;
declare const loose: { readonly shape: { readonly a: number } };
const merged = { ...base, ...facts.shape };
const seen: Facts = loose;`, []string{"inexactProperty"}, []string{"loose"}},
	})
}

// TestExactMarkerInADeclarationFileIsNotRead: a declaration file's marker is read as its tag is, not at all, so no
// value cohere can't see is trusted: a property marked in a declaration file is no exact read, and a call into a
// function declared with a marked parameter there is not held to the contract, where the same declarations in a
// source file are.
func TestExactMarkerInADeclarationFileIsNotRead(test *testing.T) {
	test.Parallel()
	const declarations = `import type { ExactType } from './Markers.ts';
export interface DeclaredFacts { readonly shape: ExactType<{ readonly a: number }> }
`
	const declaredFunction = "export declare function declared(shape: ExactType<{ a: number }>): object;\n"
	const definedFunction = "export function declared(shape: ExactType<{ a: number }>): object { return shape; }\n"
	const source = `import { declared, type DeclaredFacts } from './Declared.js';
declare const base: { z: number };
declare const wide: { a: number };
declare const facts: DeclaredFacts;
const merged = { ...base, ...facts.shape };
declared(wide);
`
	declaredResult := runGuarded(test, map[string]string{"Case.ts": source, "Markers.ts": exactMarkerHome,
		"Declared.d.ts": declarations + declaredFunction}, heldGuardsOn)
	rule_testing.ExpectFindings(test, declaredResult, "laterSpread")
	expectSpans(test, source, declaredResult, "...facts.shape")
	sourceResult := runGuarded(test, map[string]string{"Case.ts": source, "Markers.ts": exactMarkerHome,
		"Declared.ts": declarations + definedFunction}, heldGuardsOn)
	rule_testing.ExpectFindings(test, sourceResult, "inexactArgument")
	expectSpans(test, source, sourceResult, "wide")
}

// TestNoHiddenKeyWriteReportsAMarkedKeyWritten: lib's key-writing calls writing a key a type marks ExactType are
// reported as one it tags `@exact` is, and a key it doesn't mark passes.
func TestNoHiddenKeyWriteReportsAMarkedKeyWritten(test *testing.T) {
	test.Parallel()
	const target = `import type { ExactType } from './Markers.ts';
type NameShape = { readonly name: string };
export interface Facts {
	readonly shape: ExactType<NameShape>;
	readonly label: string;
}
declare const facts: Facts;
declare const wide: NameShape;
`
	for name, row := range map[string]struct {
		source string
		ids    []string
	}{
		"Object.assign of the marked key": {"Object.assign(facts, { shape: wide });", []string{"exactKeyWrite"}},
		"Reflect.set of the marked key":   {"Reflect.set(facts, 'shape', wide);", []string{"exactKeyWrite"}},
		"Reflect.set of an unmarked key":  {"Reflect.set(facts, 'label', 'x');", nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithSetup(test, NoHiddenKeyWrite, map[string]string{
				"Case.ts": target + row.source, "Markers.ts": exactMarkerHome,
			}, "Case.ts", writeAdamicSupport(test))
			if len(row.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, row.ids...)
		})
	}
}

// TestExactContractAcceptsUndefinedWhereTheParameterAdmitsIt (#ac1acn6): `undefined` holds no key, so the global
// `undefined` and a `void` expression passed to a parameter declared exact whose type admits it are accepted, through
// the marker and through the tag alike. A value merely typed `S | undefined` is judged by its origin and still
// reported, and so is a binding that only calls itself undefined.
func TestExactContractAcceptsUndefinedWhereTheParameterAdmitsIt(test *testing.T) {
	test.Parallel()
	const declared = `function marked(shape: ExactType<{ a: number }> | undefined): object { return { ...base, ...shape }; }
function optional(shape?: ExactType<{ a: number }>): object { return { ...base, ...shape }; }
/** @exact shape */
function tagged(shape: { a: number } | undefined): object { return { ...base, ...shape }; }
declare const maybe: { a: number } | undefined;
`
	runExactRowsAfter(test, markerPrelude, exactMarkerFiles, map[string]exactRow{
		"undefined to the marker": {source: declared + `marked(undefined);
optional(undefined);`},
		"void 0 to the marker": {source: declared + `marked(void 0);
optional(void 0);`},
		"undefined and void 0 to the tag": {source: declared + `tagged(undefined);
tagged(void 0);`},
		"a value typed with undefined to the marker": {declared + `marked(maybe);`,
			[]string{"inexactArgument"}, []string{"maybe"}},
		"a value typed with undefined to the tag": {declared + `tagged(maybe);`,
			[]string{"inexactArgument"}, []string{"maybe"}},
		"a binding named undefined": {declared + `function shadowed(undefined: { a: number }): object {
	return marked(undefined);
}`, []string{"inexactArgument"}, []string{"undefined"}},
	})
}
