package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runAdamicWithDom is runAdamic under Adamic's options with the DOM library beside es2024's, where lib declares
// `File`, `Blob` and `Image`.
func runAdamicWithDom[Options any](test *testing.T, subject rule.Rule[Options], source string) rule_testing.Result {
	test.Helper()
	configuration := strings.Replace(adamicConfiguration, `"lib": ["es2024"]`, `"lib": ["es2024", "dom"]`, 1)
	if configuration == adamicConfiguration {
		test.Fatal("adamicConfiguration no longer names its lib as this setup expects")
	}
	expectSteadyParts(test, subject.Name, map[string]string{"Case.ts": source}, configuration)
	expectKeptFindings(test, subject.Name, map[string]string{"Case.ts": source}, configuration)
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{"Case.ts": source}, "Case.ts",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		})
}

// predicateFixtureLibrary is a default library of the fixture's own, two generic built-ins whose construct signature
// returns a narrower instantiation than their prototype's widest one. `Shelf` holds its value only covariantly, so
// `Shelf<string>` is a `Shelf<unknown>`. `Cell` also takes its value in a function-typed property, which
// strictFunctionTypes checks contravariantly, so `Cell<string>` is no `Cell<unknown>`: what `new Cell()` makes isn't
// what `instanceof Cell` narrows to. No bundled library ships that shape today, and any one could.
const predicateFixtureLibrary = `interface Shelf<Value> {
    readonly current: Value;
}
interface ShelfConstructor {
    new (): Shelf<string>;
    readonly prototype: Shelf<unknown>;
}
declare var Shelf: ShelfConstructor;

interface Cell<Value> {
    readonly current: Value;
    readonly accept: (value: Value) => void;
}
interface CellConstructor {
    new (): Cell<string>;
    readonly prototype: Cell<unknown>;
}
declare var Cell: CellConstructor;
`

// runAdamicWithFixtureLibrary is runAdamic with predicateFixtureLibrary among the default libraries. The compiler's
// libReplacement takes `webworker.importscripts`, which nothing in es2024 references, from
// `@typescript/lib-webworker/importscripts` in node_modules, so the fixture's file is loaded as that lib.
func runAdamicWithFixtureLibrary[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	source string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{"Case.ts": source}, "Case.ts",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			configuration := strings.Replace(adamicConfiguration, `"lib": ["es2024"]`,
				`"lib": ["es2024", "webworker.importscripts"], "libReplacement": true`, 1)
			if configuration == adamicConfiguration {
				test.Fatal("adamicConfiguration no longer names its lib as this setup expects")
			}
			files := map[string]string{
				"tsconfig.json": configuration,
				"node_modules/@typescript/lib-webworker/importscripts.d.ts": predicateFixtureLibrary,
			}
			for name, contents := range files {
				path := filepath.Join(directory, name)
				if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
					test.Fatal(createDirectoryError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
		})
}

// TestNoTypePredicateTrustsInstanceofOnlyADefaultLibraryBuiltin holds Adamic.md#narrowing.builtin-instanceof both
// ways. `instanceof` a default library's built-in, Date, File or Blob, or a generic one whose prototype is its widest
// instantiation, Uint8Array, DataView or WeakSet, proves a written predicate, an arrow's and a function's, and an
// inferred one, as a class does, and so does Date once the program merges in a generic construct signature that
// returns a Date, read at its constraint. Each of these stays reported: a `declare var` of the program's, with the
// interface beside it, a construct signature returning another type or an `any` prototype; a generic target whose
// prototype holds `any`, Array, Map or Promise, even under a claim of that very type, which the flow proof alone
// would take; a claim narrower than the widest instantiation; lib's `Image`, whose construct signature returns
// HTMLImageElement with no `Image` interface beside it; lib's Date once the program merges into its interface or
// merges in a construct signature that returns another type, its own type parameter among them; and a fixture
// library's `Cell`, whose construct signature returns an instantiation not assignable to its prototype's, while its
// `Shelf`, whose is, is trusted.
func TestNoTypePredicateTrustsInstanceofOnlyADefaultLibraryBuiltin(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source  string
		dom     bool
		library bool
		want    []string
	}{
		"Date, in an arrow's written predicate": {
			source: "export const isDate = (value: unknown): value is Date => value instanceof Date;",
		},
		"Date, in a function's written predicate over a union": {
			source: "export function isDate(value: Date | string): value is Date { return value instanceof Date; }",
		},
		"Date, in an inferred predicate": {
			source: "const values: readonly unknown[] = [new Date(0), 'not a date'];\n" +
				"export const dates = values.filter((value) => value instanceof Date);",
		},
		"Error and ArrayBuffer, joined by ||": {
			source: "export function isThrownOrBytes(value: unknown): value is Error | ArrayBuffer {\n" +
				"    return value instanceof Error || value instanceof ArrayBuffer;\n" +
				"}",
		},
		"File, in an arrow's written predicate": {
			source: "export const isFile = (value: unknown): value is File => value instanceof File;",
			dom:    true,
		},
		"Blob, in a function's written predicate": {
			source: "export function isBlob(value: unknown): value is Blob { return value instanceof Blob; }",
			dom:    true,
		},
		"a program's declare var with its interface": {
			source: "interface Thing { readonly name: string; }\n" +
				"declare var Thing: { new (): Thing; prototype: Thing };\n" +
				"export const isThing = (value: unknown): value is Thing => value instanceof Thing;",
			want: []string{"unprovenPredicate"},
		},
		"a program's declare var whose construct signature returns another type": {
			source: "interface Thing { readonly name: string; }\n" +
				"interface Other { readonly name: string; }\n" +
				"declare var Thing: { new (): Other; prototype: Thing };\n" +
				"export const isThing = (value: unknown): value is Thing => value instanceof Thing;",
			want: []string{"unprovenPredicate"},
		},
		"a program's declare var whose prototype is any": {
			source: "interface Thing { readonly name: string; }\n" +
				"declare var Thing: { new (): Thing; prototype: any };\n" +
				"export const isThing = (value: unknown): value is Thing => value instanceof Thing;",
			want: []string{"unprovenPredicate"},
		},
		"Date, once the program merges in a construct signature returning another type": {
			source: "declare global { interface DateConstructor { new (flag: boolean): string; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
			want: []string{"unprovenPredicate"},
		},
		"Date, once the program merges in a generic construct signature with no constraint": {
			source: "declare global { interface DateConstructor { new <Seed>(seed: Seed): Date; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
		},
		"Date, once the program merges in a generic construct signature returning its parameter": {
			source: "declare global { interface DateConstructor { new <Seed>(seed: Seed): Seed; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
			want: []string{"unprovenPredicate"},
		},
		"Date, once the program merges in a generic construct signature returning a Date at its constraint": {
			source: "declare global { interface DateConstructor { new <Seed extends Date>(seed: Seed): Seed; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
		},
		"Date, once the program merges a member into its interface": {
			source: "declare global { interface Date { readonly zone: string; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
			want: []string{"unprovenPredicate"},
		},
		"Array, whose prototype is any[]": {
			source: "export const isList = (value: unknown): value is unknown[] => value instanceof Array;",
			want:   []string{"unprovenPredicate"},
		},
		"Uint8Array, a generic built-in at its widest": {
			source: "export const isBytes = (value: unknown): value is Uint8Array => value instanceof Uint8Array;",
		},
		"Uint8Array, in an inferred predicate": {
			source: "const values: readonly unknown[] = [new Uint8Array(1), 'not bytes'];\n" +
				"export const bytes = values.filter((value) => value instanceof Uint8Array);",
		},
		"DataView and WeakSet, generic built-ins at their widest": {
			source: "export function isViewOrSet(value: unknown): value is DataView | WeakSet<WeakKey> {\n" +
				"    return value instanceof DataView || value instanceof WeakSet;\n" +
				"}",
		},
		"Uint8Array, under a claim narrower than its widest": {
			source: "export const isBytes = (value: unknown): value is Uint8Array<ArrayBuffer> => value instanceof Uint8Array;",
			want:   []string{"unprovenPredicate"},
		},
		"Array, under a claim of its own prototype's any[]": {
			source: "export const isList = (value: unknown): value is any[] => value instanceof Array;",
			want:   []string{"unprovenPredicate"},
		},
		"Map, under a claim of its own prototype's Map<any, any>": {
			source: "export const isMap = (value: unknown): value is Map<any, any> => value instanceof Map;",
			want:   []string{"unprovenPredicate"},
		},
		"Map, whose prototype is Map<any, any>": {
			source: "export const isMap = (value: unknown): value is Map<unknown, unknown> => value instanceof Map;",
			want:   []string{"unprovenPredicate"},
		},
		"Promise, whose prototype is Promise<any>": {
			source: "export const isPending = (value: unknown): value is Promise<unknown> => value instanceof Promise;",
			want:   []string{"unprovenPredicate"},
		},
		"a library's Shelf, whose construct signature returns a narrower instantiation it is assignable to": {
			source:  "export const isShelf = (value: unknown): value is Shelf<unknown> => value instanceof Shelf;",
			library: true,
		},
		"a library's Cell, whose construct signature returns an instantiation not assignable to its prototype's": {
			source:  "export const isCell = (value: unknown): value is Cell<unknown> => value instanceof Cell;",
			library: true,
			want:    []string{"unprovenPredicate"},
		},
		"Image, whose construct signature returns HTMLImageElement": {
			source: "export const isImage = (value: unknown): value is HTMLImageElement => value instanceof Image;",
			dom:    true,
			want:   []string{"unprovenPredicate"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			run := runAdamic[rule.NoOptions]
			if fixture.dom {
				run = runAdamicWithDom[rule.NoOptions]
			}
			if fixture.library {
				run = runAdamicWithFixtureLibrary[rule.NoOptions]
			}
			if sourceErrors := run(test, predicateCompileProbe, fixture.source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := run(test, NoTypePredicate, fixture.source)
			if len(fixture.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.want...)
		})
	}
}

// TestNoTypePredicateTrustsTheListedBuiltinPredicates holds Adamic.md#narrowing.builtin-predicates both ways. A call
// to the default library's `Array.isArray` or `ArrayBuffer.isView` on the parameter proves lib's claim as the checker
// narrows by it, read at `unknown`: `value is unknown[]` and `value is ArrayBufferView`, written or inferred, through
// `globalThis`, negated for the rest of a union, joined with `typeof` by `||`, in an assertion the flow proof walks and
// in an `asserts value` only the cell verifier proves. Each of these stays reported: a program's own `Array` shadowing
// the global, a `const` bound to the global, an overload the program merges into `ArrayConstructor`, a library
// forwarder whose claim is its callback's, a call on another binding than the parameter, a claim narrower than what
// the call proves, and a negated call under an object an array can also be, since an array may carry its fields.
func TestNoTypePredicateTrustsTheListedBuiltinPredicates(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []string
	}{
		"Array.isArray, under unknown[]": {
			source: "export function isList(value: unknown): value is unknown[] { return Array.isArray(value); }",
		},
		"ArrayBuffer.isView, under ArrayBufferView": {
			source: "export const isView = (value: unknown): value is ArrayBufferView => ArrayBuffer.isView(value);",
		},
		"Array.isArray negated, under the rest of the union": {
			source: "export function isText(value: string | unknown[]): value is string { return !Array.isArray(value); }",
		},
		"typeof and Array.isArray, joined by ||": {
			source: "export function isTextOrList(value: unknown): value is string | unknown[] {\n" +
				"    return typeof value === 'string' || Array.isArray(value);\n" +
				"}",
		},
		"Array.isArray through globalThis, in an if": {
			source: "export function isList(value: unknown): value is unknown[] {\n" +
				"    if (globalThis.Array.isArray(value)) {\n" +
				"        return true;\n" +
				"    }\n" +
				"    return false;\n" +
				"}",
		},
		"Array.isArray, under lib's own any[]": {
			source: "export function isList(value: unknown): value is any[] { return Array.isArray(value); }",
		},
		"Array.isArray, in an inferred predicate": {
			source: "const values: readonly unknown[] = [[1], 'one'];\n" +
				"export const lists = values.filter((value) => Array.isArray(value));",
		},
		"ArrayBuffer.isView, in an assertion": {
			source: "export function assertView(value: unknown): asserts value is ArrayBufferView {\n" +
				"    if (!ArrayBuffer.isView(value)) {\n" +
				"        throw new Error('not a view');\n" +
				"    }\n" +
				"}",
		},
		"Array.isArray, in a condition assertion only the cell verifier proves": {
			source: "export function assertList(value: unknown): asserts value {\n" +
				"    if (!Array.isArray(value)) {\n" +
				"        throw new Error('not a list');\n" +
				"    }\n" +
				"}",
		},
		"a program's own Array shadowing the global": {
			source: "const Array = { isArray(candidate: unknown): candidate is unknown[] { return true; } };\n" +
				"export function isList(value: unknown): value is unknown[] { return Array.isArray(value); }",
			want: []string{"unprovenPredicate", "unprovenPredicate"},
		},
		"a const bound to the global": {
			source: "const List = Array;\n" +
				"export function isList(value: unknown): value is unknown[] { return List.isArray(value); }",
			want: []string{"unprovenPredicate"},
		},
		"an overload the program merges into ArrayConstructor": {
			source: "declare global {\n" +
				"    interface ArrayConstructor { isArray(arg: unknown): arg is readonly unknown[]; }\n" +
				"}\n" +
				"export function isList(value: unknown): value is readonly unknown[] { return Array.isArray(value); }",
			want: []string{"unprovenPredicate"},
		},
		"a library forwarder, every": {
			source: "export function isTexts(value: unknown[]): value is string[] {\n" +
				"    return value.every((item) => typeof item === 'string');\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"Array.isArray on another binding than the parameter": {
			source: "export function isList(value: unknown, other: unknown): value is unknown[] {\n" +
				"    return Array.isArray(other);\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a claim narrower than Array.isArray proves": {
			source: "export function isTexts(value: unknown): value is string[] { return Array.isArray(value); }",
			want:   []string{"unprovenPredicate"},
		},
		"Array.isArray negated, under an object an array can also be": {
			source: "export function isTagged(value: { tag: string } | unknown[]): value is { tag: string } {\n" +
				"    return !Array.isArray(value);\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a claim narrower than ArrayBuffer.isView proves": {
			source: "export function isBytes(value: unknown): value is Uint8Array { return ArrayBuffer.isView(value); }",
			want:   []string{"unprovenPredicate"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoTypePredicate, fixture.source)
			if len(fixture.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.want...)
		})
	}
}

// TestNoTypePredicateProvesAClaimThatDiffersOnlyByReadonly holds Adamic's amendment of
// Adamic.md#narrowing.proven-predicates on #m9vy9pw both ways: a claim identical to what the body proves once every
// readonly on arrays, tuples and properties is erased on both sides is proven, by `Array.isArray` and by `typeof`,
// the claim the read-only side or the proven type. Any other difference stays exact: a wider element type, a tuple of
// another length beside the proven one, a property the proven type lacks, and a property optional on the proven side
// alone, whose type names `undefined` so that only the `?` differs, since under exactOptionalPropertyTypes a bare
// optional `string` already reads as another type. A claim optional where the proven type is required has no row: the
// compiler refuses it (TS2677), since a claim must fit the parameter and no trusted test makes an optional property
// required.
func TestNoTypePredicateProvesAClaimThatDiffersOnlyByReadonly(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []string
	}{
		"a read-only array claim over Array.isArray": {
			source: "export function isReadonlyList(value: unknown): value is readonly unknown[] {\n" +
				"    return Array.isArray(value);\n" +
				"}",
		},
		"a mutable array claim over a read-only array typeof proves": {
			source: "export function isList(value: readonly unknown[] | string): value is unknown[] {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
		},
		"a mutable tuple claim over a read-only tuple typeof proves": {
			source: "export function isPair(value: readonly [string, number] | string): value is [string, number] {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
		},
		"a read-only property claim over an object typeof proves": {
			source: "export function isNamed(\n" +
				"    value: { name: string } | string,\n" +
				"): value is { readonly name: string } {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
		},
		"a read-only claim of a narrower element over Array.isArray": {
			source: "export function isTexts(value: unknown): value is readonly string[] { return Array.isArray(value); }",
			want:   []string{"unprovenPredicate"},
		},
		"a tuple claim beside a proven tuple of another length": {
			source: "export function isPair(\n" +
				"    value: readonly [string, number] | readonly [string, number, number] | string,\n" +
				"): value is [string, number] {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"read-only properties with one the proven type lacks": {
			source: "export function isNamed(\n" +
				"    value: { name: string } | string,\n" +
				"): value is { readonly name: string; readonly age: number } {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a required property claim over an optional one typeof proves": {
			source: "export function isNamed(\n" +
				"    value: { name?: string | undefined } | string,\n" +
				"): value is { name: string | undefined } {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a required property claim over an optional read-only one typeof proves": {
			source: "export function isNamed(\n" +
				"    value: { readonly name?: string | undefined } | string,\n" +
				"): value is { name: string | undefined } {\n" +
				"    return typeof value !== 'string';\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoTypePredicate, fixture.source)
			if len(fixture.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.want...)
		})
	}
}
