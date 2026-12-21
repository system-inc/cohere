package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runPredicateGuarded runs adamic/no-type-predicate over files, Case.ts the subject, under Adamic's options and told
// guards about the two rules that keep an exact const exact.
func runPredicateGuarded(test *testing.T, files map[string]string, guards rule_testing.Guards) rule_testing.Result {
	test.Helper()
	withSupport := map[string]string{}
	for name, contents := range adamicSupport {
		withSupport[name] = contents
	}
	for name, contents := range files {
		withSupport[name] = contents
	}
	return rule_testing.RunTypedFilesGuarded(test, NoTypePredicate, withSupport, "Case.ts",
		rule.Given[rule.NoOptions]{}, guards)
}

// hasOwnButtonVariants is Structure's Button variants shape: an exact const of the theme's variants, the variant type
// read off its keys, and the check that a value names one.
const hasOwnButtonVariants = `const ButtonVariants = {
    Primary: { className: 'primary' },
    Secondary: { className: 'secondary' },
    Ghost: { className: 'ghost' },
};
export type ButtonVariantType = keyof typeof ButtonVariants;
export function isButtonVariant(value: unknown): value is ButtonVariantType {
    return typeof value === 'string' && Object.hasOwn(ButtonVariants, value);
}
`

// hasOwnKindCheck is a check that a string is one of Kinds' keys, Kinds declared by declaration.
func hasOwnKindCheck(declaration string) string {
	return declaration + "\nexport function isKind(kind: string): kind is keyof typeof Kinds {\n" +
		"    return Object.hasOwn(Kinds, kind);\n}\n"
}

// TestNoTypePredicateProvesHasOwnOnAnExactConst: Adamic.md#narrowing.has-own-key. With its guards on everywhere,
// `Object.hasOwn` on an exact const whose every key is present, an identifier or a string literal, proves the key is
// one of the record's declared keys, both ways.
func TestNoTypePredicateProvesHasOwnOnAnExactConst(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"Structure's Button variants shape": {"Case.ts": hasOwnButtonVariants},
		"the call alone, on a string":       {"Case.ts": hasOwnKindCheck("const Kinds = { Open: 1, Closed: 2 };")},
		"string literal keys": {
			"Case.ts": hasOwnKindCheck("const Kinds = { 'top-left': 1, 'Bottom Right': 2 };"),
		},
		"as const": {"Case.ts": hasOwnKindCheck("const Kinds = { Open: 1, Closed: 2 } as const;")},
		"satisfies": {
			"Case.ts": hasOwnKindCheck("const Kinds = { Open: 1, Closed: 2 } satisfies Record<string, number>;"),
		},
		"a spread of another exact const": {
			"Case.ts": hasOwnKindCheck("const Base = { Open: 1 };\nconst Kinds = { ...Base, Closed: 2 };"),
		},
		"a shorthand, a getter and a method": {
			"Case.ts": hasOwnKindCheck("const Open = 1;\n" +
				"const Kinds = { Open, get Closed(): number { return 2; }, Pending(): number { return 3; } };"),
		},
		"a claim written as the keys' own union": {
			"Case.ts": "const Kinds = { Open: 1, Closed: 2 };\n" +
				"export function isKind(kind: string): kind is 'Open' | 'Closed' {\n" +
				"    return Object.hasOwn(Kinds, kind);\n}\n",
		},
		"a record imported from another file": {
			"Kinds.ts": "export const Kinds = { Open: 1, Closed: 2 };",
			"Case.ts": "import { Kinds } from './Kinds.ts';\n" +
				"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
				"    return Object.hasOwn(Kinds, kind);\n}\n",
		},
		"a readonly member path": {
			"Case.ts": "const Theme = { kinds: { Open: 1, Closed: 2 } } as const;\n" +
				"export function isKind(kind: string): kind is keyof typeof Theme.kinds {\n" +
				"    return Object.hasOwn(Theme.kinds, kind);\n}\n",
		},
		// The false side: a key outside the record is left over, and every key in it is ruled out, since each is
		// present.
		"a key outside the record, left to the false side": {
			"Case.ts": "const Kinds = { Open: 1, Closed: 2 };\n" +
				"export function isKind(kind: 'Open' | 'Closed' | 'Pending'): kind is 'Open' | 'Closed' {\n" +
				"    return Object.hasOwn(Kinds, kind);\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runPredicateGuarded(test, files, exactConstGuardsOn))
		})
	}
}

// TestNoTypePredicateRefusesHasOwnOutsideTheRuling: each way a record, a call or a claim falls short, with both
// guards on everywhere, so only that shortfall is judged.
func TestNoTypePredicateRefusesHasOwnOutsideTheRuling(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// With an optional member the record may lack a key its type names, so the false side would rule out a key
		// the type still allows.
		"an optional member": hasOwnKindCheck("const Kinds = { Open(): number { return 1; }, Closed?(): number { " +
			"return 2; } };"),
		"a numeric key": hasOwnKindCheck("const Kinds = { 0: 'zero', Open: 1 };"),
		// The claim names the key by its text, so only the key's shape refuses it.
		"a numeric key under a claim of its text": "const Kinds = { 0: 'zero', Open: 1 };\n" +
			"export function isKind(kind: string): kind is '0' | 'Open' {\n    return Object.hasOwn(Kinds, kind);\n}\n",
		"a __proto__ field":  hasOwnKindCheck("const Kinds = { __proto__: null, Open: 1 };"),
		"a __proto__ method": hasOwnKindCheck("const Kinds = { __proto__(): number { return 1; }, Open: 1 };"),
		"an annotated const": "interface KindsInterface { Open: number; Closed: number }\n" +
			hasOwnKindCheck("const Kinds: KindsInterface = { Open: 1, Closed: 2 };"),
		// hasOwn compares a key's text, and a string enum's member is a value whose text only happens to match, so
		// a key whose type holds one is refused whole, even where its plain literals alone would meet the claim.
		"a key whose union holds a string enum": "enum KindName { Open = 'Open', Closed = 'Closed' }\n" +
			"const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: KindName | 'Open' | 'Closed'): kind is 'Open' | 'Closed' {\n" +
			"    return Object.hasOwn(Kinds, kind);\n}\n",
		"a let":                hasOwnKindCheck("let Kinds = { Open: 1, Closed: 2 };"),
		"a record from a call": hasOwnKindCheck("const Kinds = Object.freeze({ Open: 1, Closed: 2 });"),
		"a local hasOwn look-alike": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"const Object = { hasOwn(record: object, key: PropertyKey): boolean { return key !== ''; } };\n" +
			"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
			"    return Object.hasOwn(Kinds, kind);\n}\n",
		// lib's own function, held where the program can write another over it.
		"the library's hasOwn on the program's object": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"const Lookup = { hasOwn: globalThis.Object.hasOwn };\n" +
			"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
			"    return Lookup.hasOwn(Kinds, kind);\n}\n",
		// The program's overload is the signature the call resolves to, and its word is the program's.
		"an overload merged into ObjectConstructor": "declare global {\n" +
			"    interface ObjectConstructor { hasOwn(record: object, key: string): boolean; }\n}\n" +
			"const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
			"    return Object.hasOwn(Kinds, kind);\n}\n",
		// The left of `&&` must be a test the written claim's proof trusts, and a call to a predicate isn't one, though
		// isText's own body proves it.
		"a guard calling a predicate": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
			"export function isKind(kind: unknown): kind is keyof typeof Kinds {\n" +
			"    return isText(kind) && Object.hasOwn(Kinds, kind);\n}\n",
		// tsc narrows no string by `!==` a literal, so the true side keeps every key, and the false side still
		// holds 'Open'.
		"a guard that rules out a key": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
			"    return kind !== 'Open' && Object.hasOwn(Kinds, kind);\n}\n",
		"a key that isn't the parameter": "const Kinds = { Open: 1, Closed: 2 };\nconst other = 'Open';\n" +
			"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
			"    return Object.hasOwn(Kinds, other);\n}\n",
		// hasOwn matches a number by its text, so `1` would pass for a key '1' the claim reads as a string.
		"a key that may be a number": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: string | number): kind is keyof typeof Kinds {\n" +
			"    return Object.hasOwn(Kinds, kind);\n}\n",
		"a claim narrower than the keys": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: string): kind is 'Open' {\n    return Object.hasOwn(Kinds, kind);\n}\n",
		"a claim wider than the keys": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: string): kind is 'Open' | 'Closed' | 'Pending' {\n" +
			"    return Object.hasOwn(Kinds, kind);\n}\n",
		"under a negation": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isOther(kind: 'Open' | 'Closed' | 'Pending'): kind is 'Pending' {\n" +
			"    return !Object.hasOwn(Kinds, kind);\n}\n",
		"an optional call": "const Kinds = { Open: 1, Closed: 2 };\n" +
			"export function isKind(kind: string): kind is keyof typeof Kinds {\n" +
			"    return Object.hasOwn?.(Kinds, kind);\n}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runPredicateGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn)
			rule_testing.ExpectFindings(test, result, "unprovenPredicate")
		})
	}
}

// TestNoTypePredicateTrustsHasOwnOnlyWithItsGuardsOnEverywhere: the trust is #m9vy9pw's, the whole program's, so
// Structure's Button variants shape is reported with any guard off in another file or here, and with no settings.
func TestNoTypePredicateTrustsHasOwnOnlyWithItsGuardsOnEverywhere(test *testing.T) {
	test.Parallel()
	files := map[string]string{"Case.ts": hasOwnButtonVariants}
	for name, guards := range map[string]rule_testing.Guards{
		"no-optional-widening off in another file": {
			NoOptionalWidening.Name: rule_testing.GuardOnHereOffElsewhere,
			NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
		},
		"no-hidden-key-write off in another file": {
			NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
			NoHiddenKeyWrite.Name:   rule_testing.GuardOnHereOffElsewhere,
		},
		"no-optional-widening off here": {
			NoOptionalWidening.Name: rule_testing.GuardOffHere,
			NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
		},
		// Adamic's ruling on #wj299b1: invariant-mutable keeps an exact const exact too.
		"invariant-mutable off in another file": {
			NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
			NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
			InvariantMutable.Name:   rule_testing.GuardOnHereOffElsewhere,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runPredicateGuarded(test, files, guards), "unprovenPredicate")
		})
	}
	test.Run("no settings", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, runAdamic(test, NoTypePredicate, hasOwnButtonVariants), "unprovenPredicate")
	})
}

// TestNoTypePredicateSaysWhenHasOwnsTrustIsWithdrawn: #pcdwwnr. A record that meets every other condition is refused
// with the guard the settings turn off, the file and the override named. A record that falls short anyway names its
// own shortfall, since the trust held would not have proven it either.
func TestNoTypePredicateSaysWhenHasOwnsTrustIsWithdrawn(test *testing.T) {
	test.Parallel()
	wideningOff := rule_testing.Guards{
		NoOptionalWidening.Name: rule_testing.GuardOnHereOffElsewhere,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
	}
	for name, fixture := range map[string]struct {
		source string
		want   string
	}{
		"an exact record": {
			hasOwnButtonVariants,
			"the settings turn " + NoOptionalWidening.Name + " off for `" + rule_testing.GuardElsewhereFile +
				"` by the override for `" + rule_testing.GuardElsewhereFile + "` in `" +
				rule_testing.GuardSettingsFile + "`",
		},
		"a record that isn't exact": {
			"interface KindsInterface { Open: number; Closed: number }\n" +
				hasOwnKindCheck("const Kinds: KindsInterface = { Open: 1, Closed: 2 };"),
			"this record isn't one",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runPredicateGuarded(test, map[string]string{"Case.ts": fixture.source}, wideningOff)
			rule_testing.ExpectFindings(test, result, "unprovenPredicate")
			if len(result.Diagnostics) == 1 &&
				!strings.Contains(result.Diagnostics[0].Message.Description, fixture.want) {
				test.Errorf("the finding reads %q, want it to say %q", result.Diagnostics[0].Message.Description,
					fixture.want)
			}
		})
	}
}
