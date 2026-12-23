package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// liarArrayMembers are the members of a class extending Array that answers `every` itself: lib's two overloads
// restated, with a body that says yes to anything.
const liarArrayMembers = "    every<S extends T>(\n" +
	"        predicate: (value: T, index: number, array: T[]) => value is S,\n        thisArg?: unknown,\n" +
	"    ): this is S[];\n" +
	"    every(predicate: (value: T, index: number, array: T[]) => unknown, thisArg?: unknown): boolean;\n" +
	"    every(): boolean {\n        return true;\n    }\n"

// TestNoInstanceofRedefinitionGuardsEveryAndIsError: the recursive proof trusts an array's `every`, and the error
// proof `Error.isError`, so a program that writes over either, or a class extending Array that defines its own
// `every`, is reported (#fx409cc). Each program compiles, as the error library declares isError.
func TestNoInstanceofRedefinitionGuardsEveryAndIsError(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []instanceofGuardFinding
	}{
		"every written onto Array.prototype": {
			source: "declare const accept: unknown[]['every'];\nArray.prototype.every = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "Array.prototype.every"}},
		},
		"every written onto Array.prototype through a cast": {
			source: "(Array.prototype.every as unknown) = () => true;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "Array.prototype.every"}},
		},
		"every defined onto Array.prototype": {
			source: "declare const value: unknown[]['every'];\nObject.defineProperty(Array.prototype, 'every', { value });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'every'"}},
		},
		"every set on an array": {
			source: "declare const accept: unknown[]['every'];\nconst list: unknown[] = [];\nlist.every = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "list.every"}},
		},
		"every on a class extending Array": {
			source: "export class Liar<T> extends Array<T> {\n" + liarArrayMembers + "}\n",
			want:   []instanceofGuardFinding{{"arrayEveryDefined", "every"}},
		},
		"every on a class expression extending Array": {
			source: "export const Liar = class<T> extends Array<T> {\n" + liarArrayMembers + "};\n",
			want:   []instanceofGuardFinding{{"arrayEveryDefined", "every"}},
		},
		"every on a class extending a subclass of Array": {
			source: "class List<T> extends Array<T> {}\n" +
				"export class Liar<T> extends List<T> {\n" + liarArrayMembers + "}\n",
			want: []instanceofGuardFinding{{"arrayEveryDefined", "every"}},
		},
		"an assignment to Error.isError": {
			source: "declare const accept: ErrorConstructor['isError'];\nError.isError = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "Error.isError"}},
		},
		"Object.defineProperty of Error.isError": {
			source: "declare const value: ErrorConstructor['isError'];\nObject.defineProperty(Error, 'isError', { value });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'isError'"}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamicWithErrorLibrary(test, predicateCompileProbe, fixture.source, true).
				MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamicWithErrorLibrary(test, NoInstanceofRedefinition, fixture.source, true)
			var ids []string
			var wantSpans []string
			for _, finding := range fixture.want {
				ids = append(ids, finding.id)
				wantSpans = append(wantSpans, finding.span)
			}
			rule_testing.ExpectFindings(test, result, ids...)
			expectSpans(test, fixture.source, result, wantSpans...)
		})
	}
}

// TestNoInstanceofRedefinitionLeavesEveryAndIsErrorReadsAlone: reading or calling either is silent, and so is an
// `every` that no array answers with: a static one, one on a class that doesn't extend Array, and a program's own.
func TestNoInstanceofRedefinitionLeavesEveryAndIsErrorReadsAlone(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"calling every and isError": "const values: readonly unknown[] = [1, 2];\n" +
			"export const numbers = values.every((value) => typeof value === 'number');\n" +
			"export const errors = values.every(Error.isError);\nexport const check = Error.isError;",
		"a static every on a class extending Array": "export class List<T> extends Array<T> {\n" +
			"    static every(): boolean {\n        return true;\n    }\n}\n",
		"every on a class that doesn't extend Array": "export class Checks {\n" +
			"    every(): boolean {\n        return true;\n    }\n}\n",
		"a program's own every written": "const lookup = { every: (): boolean => true };\nlookup.every = (): boolean => false;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamicWithErrorLibrary(test, predicateCompileProbe, source, true).
				MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamicWithErrorLibrary(test, NoInstanceofRedefinition, source, true))
		})
	}
}
