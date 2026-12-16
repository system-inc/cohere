package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// runIndexedAccessWriteGuarded runs adamic/no-indexed-access-write over source, Case.ts, under Adamic's options and
// told how its guard, @typescript-eslint/no-unsafe-return, is set.
func runIndexedAccessWriteGuarded(
	test *testing.T,
	source string,
	setting rule_testing.GuardSetting,
) rule_testing.Result {
	test.Helper()
	files := map[string]string{"Case.ts": source}
	for name, contents := range adamicSupport {
		files[name] = contents
	}
	return rule_testing.RunTypedFilesGuarded(test, NoIndexedAccessWrite, files, "Case.ts",
		rule.Given[rule.NoOptions]{}, rule_testing.Guards{noIndexedAccessWriteGuard: setting})
}

// getterInterface is a generic signature met from outside any type parameter's scope: the slot `T[keyof T]` is the
// signature's own T, the one kind of indexed access into a type parameter such a site can reach.
const getterInterface = "interface Getter {\n    get<T>(o: T, k: keyof T): T[keyof T];\n}\n"

// TestIndexedAccessWritePassesASiteOutOfTypeParameterScope: #r6vr7em, ruled by Adamic and system_cohere_lint. With
// no-unsafe-return on for every linted file, a site no type parameter's scope reaches is passed by. What that leaves
// is exactly the `any` source: tsc refuses a concrete one itself, no-unsafe-return reports `any`, and `never` writes
// nothing. With the guard off for some file the site is walked as before, and the rule reports both sources it walks
// into.
func TestIndexedAccessWritePassesASiteOutOfTypeParameterScope(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source            string
		tscErrors         int
		walkedReports     bool
		unsafeReturnFinds bool
	}{
		"a concrete source": {
			source: getterInterface +
				"export const concrete: Getter = { get(o: object, k: PropertyKey): number { return 1; } };\n",
			tscErrors:     1,
			walkedReports: true,
		},
		"an any source": {
			// Its parameters are written, so it takes no type parameter from Getter's and stays out of scope.
			source: getterInterface +
				"export const loose: Getter = { get(o: unknown, k: PropertyKey) { return JSON.parse('1'); } };\n",
			walkedReports:     true,
			unsafeReturnFinds: true,
		},
		"a never source": {
			source: getterInterface + "export const none: Getter = { get() { throw new Error('none'); } };\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, fixture.source); count != fixture.tscErrors {
				test.Fatalf("tsgo diagnostics: %d, want %d", count, fixture.tscErrors)
			}
			rule_testing.ExpectClean(test,
				runIndexedAccessWriteGuarded(test, fixture.source, rule_testing.GuardOnEverywhere))
			walked := runIndexedAccessWriteGuarded(test, fixture.source, rule_testing.GuardOnHereOffElsewhere)
			if fixture.walkedReports {
				rule_testing.ExpectFindings(test, walked, "indexedAccessWrite")
			} else {
				rule_testing.ExpectClean(test, walked)
			}
			unsafeReturn := runAdamic(test, typescript.NoUnsafeReturn, fixture.source)
			if fixture.unsafeReturnFinds {
				if len(unsafeReturn.Diagnostics) == 0 {
					test.Fatal("no-unsafe-return reported nothing, want the any source")
				}
			} else {
				rule_testing.ExpectClean(test, unsafeReturn)
			}
		})
	}
}

// resetSignature is a generic signature a function with no type parameter of its own takes from its context, and
// resetBody writes a number into the slot of its T's value, named through the parameter's type.
const (
	resetSignature = "<T extends { readonly value: number }>(target: T) => void"
	resetBody      = "const value: (typeof target)['value'] = 2;\n        console.log(String(value));\n"
)

// TestIndexedAccessWriteKeepsAGenericBodysSlot: a write into a generic body's slot is reported whatever the guard
// says, however deep the site sits in the type parameter's scope: in a generic arrow inside a function that isn't, and
// in a callback that isn't generic inside a function that is.
func TestIndexedAccessWriteKeepsAGenericBodysSlot(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a generic arrow in a function that isn't generic": "export function outer(): number {\n" +
			"    const make = <T extends { readonly value: number }>(): T['value'] => {\n" +
			"        const value: T['value'] = 2;\n        return value;\n    };\n" +
			"    return make<{ readonly value: number }>();\n}\n",
		"a callback that isn't generic in a generic function": "export function outer<\n" +
			"    T extends { readonly value: number },\n>(): T['value'] | undefined {\n" +
			"    let found: T['value'] | undefined;\n" +
			"    [1].forEach(() => {\n        const value: T['value'] = 2;\n        found = value;\n    });\n" +
			"    return found;\n}\n",
		// A function with no type parameter of its own takes its contextual type's, and is generic all the same. It
		// can't name its T, and `typeof target` reaches it: `(typeof target)['value']` is the slot `T['value']`.
		"an arrow made generic by its annotation": "export const reset: " + resetSignature + " =\n" +
			"    (target) => {\n        " + resetBody + "    };\n",
		"a function expression made generic by its annotation": "export const reset: " + resetSignature + " =\n" +
			"    function (target) {\n        " + resetBody + "    };\n",
		"a method made generic by its interface": "interface Resetter {\n" +
			"    reset<T extends { readonly value: number }>(target: T): void;\n}\n" +
			"export const resetter: Resetter = {\n    reset(target) {\n        " + resetBody + "    },\n};\n",
		"a callback handed to a generic parameter": "declare function each(visit: " + resetSignature + "): void;\n" +
			"each((target) => {\n    " + resetBody + "});\n",
		// Under `satisfies` no enclosing site asks for the function's type, so only the scope check has it checked.
		"an arrow made generic by satisfies": "export const reset = ((target) => {\n    " + resetBody +
			"}) satisfies " + resetSignature + ";\n",
		"a function expression made generic by satisfies": "export const reset = (function (target) {\n    " +
			resetBody + "}) satisfies " + resetSignature + ";\n",
		"a method made generic by satisfies": "interface Resetter {\n" +
			"    reset<T extends { readonly value: number }>(target: T): void;\n}\n" +
			"export const resetter = {\n    reset(target) {\n        " + resetBody + "    },\n} satisfies Resetter;\n",
		// The node a site is found at can be the generic function itself: a concise arrow's body is its return.
		"a concise arrow made generic by its annotation": "export const reset: " +
			"<T extends { readonly value: number }>(target: T) => number =\n" +
			"    (target): (typeof target)['value'] => 2;\n",
		"a concise generic arrow": "export const reset = <T extends { readonly value: number }>(\n" +
			"    target: T,\n): (typeof target)['value'] => 2;\n",
		// A class holds its polymorphic `this`, a type parameter, with no type parameter written anywhere.
		"a class's own this": "export class Box {\n    value = 1;\n" +
			"    reset(): this['value'] {\n        const value: this['value'] = 2;\n        return value;\n    }\n}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runIndexedAccessWriteGuarded(test, source, rule_testing.GuardOnEverywhere)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, source, result, "2")
		})
	}
}
