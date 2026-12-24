package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// guardedTrust is a program a rule passes by only while it trusts guards, and reports with an error of its own where it
// doesn't.
type guardedTrust struct {
	asker  string
	guards []string
	// run is the asking rule over the program, told how the guards are set.
	run func(test *testing.T, guards rule_testing.Guards) rule_testing.Result
	// messageId is the finding the program gets with the trust withdrawn, and off what it says of guard turned off for
	// another file, up to the place.
	messageId string
	off       func(guard string) string
	// warned is what it says of guard only warning in this file, and nil where such a guard is still trusted.
	warned func(guard string) string
}

// needs is what a finding says when a trust that opens with opening needs a guard some file turns off, up to the place.
func needs(opening string) func(guard string) string {
	return func(guard string) string {
		return opening + guard + " on for every linted file, but the settings turn it off for "
	}
}

// warnedBesideAnyWrite is what no-indexed-access-write says outside generic code where guard only warns.
func warnedBesideAnyWrite(guard string) string {
	return " Outside generic code this rule stays quiet while " + guard + " is as severe as this one, and the " +
		"settings only warn with it in this file."
}

// guardedTrusts is each trust a rule puts in another over every file the program lints. The guards are written out
// rather than read from the rule, so one dropped from its list fails here.
func guardedTrusts() map[string]guardedTrust {
	return map[string]guardedTrust{
		"single-spread of an exact const": {
			asker:  "adamic/single-spread",
			guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runGuarded(test, map[string]string{"Case.ts": spreadBase +
					`const Second = { b: 2 } as const; export const Both = { ...base, ...Second };`}, guards)
			},
			messageId: "laterSpread",
			off:       needs(" With exact consts trusted this spread would pass, and that trust needs "),
		},
		"single-spread of an ExactType parameter": {
			asker: "adamic/single-spread",
			guards: []string{
				"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable",
				"adamic/nominal-class", "adamic/single-spread",
			},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runGuarded(test, map[string]string{"Markers.ts": exactMarkerHome,
					"Case.ts": `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
export function merged<Shape extends object>(shape: ExactType<Shape>): Shape {
	return { ...base, ...shape };
}
`}, guards)
			},
			messageId: "laterSpread",
			off:       needs(" With `ExactType` contracts trusted this spread would pass, and that trust needs "),
		},
		"no-type-predicate of an Object.hasOwn": {
			asker:  "adamic/no-type-predicate",
			guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runPredicateGuarded(test, map[string]string{"Case.ts": hasOwnButtonVariants}, guards)
			},
			messageId: "unprovenPredicate",
			off:       func(guard string) string { return guard + " off for " },
		},
		"no-type-predicate of a not-array test": {
			asker:  "adamic/no-type-predicate",
			guards: []string{"adamic/no-hidden-key-write"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				source := objectShapeNamedTests("!Array.isArray(value) && 'name' in value && " +
					"typeof value.name === 'string' && (!('nickname' in value) || typeof value.nickname === 'string')")
				return runPredicateGuarded(test, map[string]string{"Case.ts": source}, guards)
			},
			messageId: "unprovenPredicate",
			off:       func(string) string { return "and the settings turn it off for " },
		},
		"no-optional-widening of a part of an exact const": {
			asker:  "adamic/no-optional-widening",
			guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runWideningGuarded(test, map[string]string{
					"Case.ts": "const Theme = { components: { radius: 2 } } as const;\n" +
						"const view: { readonly components: { readonly radius: number; readonly Switch?: string } }" +
						" = Theme;",
				}, guards)
			},
			messageId: "optionalWidening",
			off:       needs(" With exact consts trusted this would pass, and that trust needs "),
		},
		"no-indexed-access-write outside generic code": {
			asker:  "adamic/no-indexed-access-write",
			guards: []string{"@typescript-eslint/no-unsafe-return"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runIndexedWriteGuarded(test, getterInterface+
					"export const loose: Getter = { get(o: unknown, k: PropertyKey) { return JSON.parse('1'); } };\n",
					guards)
			},
			messageId: "indexedAccessWrite",
			off: func(guard string) string {
				return " Outside generic code this rule stays quiet while " + guard + " is on for every linted file, " +
					"and the settings turn it off for "
			},
			warned: warnedBesideAnyWrite,
		},
	}
}

// runIndexedWriteGuarded runs no-indexed-access-write over source, with the rules it leaves a generic function's bound
// to at an error.
func runIndexedWriteGuarded(test *testing.T, source string, guards rule_testing.Guards) rule_testing.Result {
	test.Helper()
	files := map[string]string{"Case.ts": source}
	for name, contents := range adamicSupport {
		files[name] = contents
	}
	withBoundGuards := rule_testing.Guards{
		"adamic/invariant-mutable": rule_testing.GuardOnEverywhere,
		"adamic/nominal-class":     rule_testing.GuardOnEverywhere,
	}
	for name, setting := range guards {
		withBoundGuards[name] = setting
	}
	return rule_testing.RunTypedFilesGuarded(test, NoIndexedAccessWrite, files, "Case.ts",
		rule.Given[rule.NoOptions]{}, withBoundGuards)
}

// TestAWarningStandsInForNoErrorAtTheSameSite: what a rule asks of a guard depends on what it leaves to it (#pkjhz78).
//
// Most trust a guard with what other lines do: a spread of an exact const is fine unless some line gave the const a key
// its type hides, and the guard says so at that line, at the strength the project chose. So a guard that only warns
// still counts, here and anywhere, and only one that is off withdraws the trust.
//
// no-indexed-access-write stays quiet at the very site beside no-unsafe-return. There a warning would replace this
// rule's error, and a gate that was red would pass, so that guard must be as severe in the file as this rule is. A rule
// that only warns itself loses nothing to it.
func TestAWarningStandsInForNoErrorAtTheSameSite(test *testing.T) {
	test.Parallel()
	const everywhere = rule_testing.GuardOnEverywhere
	const warnsHere = rule_testing.GuardWarnsHere
	const offElsewhere = rule_testing.GuardOnHereOffElsewhere
	for name, trust := range guardedTrusts() {
		// expect runs the program with every guard at an error, the rule at own, and guard as given when it's named.
		// It wants a finding that says said, or none for no words.
		expect := func(
			row string,
			own rule_testing.GuardSetting,
			guard string,
			as rule_testing.GuardSetting,
			said string,
		) {
			guards := rule_testing.Guards{}
			for _, trusted := range trust.guards {
				guards[trusted] = everywhere
			}
			guards[trust.asker] = own
			if guard != "" {
				guards[guard] = as
			}
			test.Run(name+": "+row, func(test *testing.T) {
				test.Parallel()
				result := trust.run(test, guards)
				if said == "" {
					rule_testing.ExpectClean(test, result)
					return
				}
				rule_testing.ExpectFindings(test, result, trust.messageId)
				expectDescriptionSays(test, result, said)
			})
		}
		expect("every rule at an error", everywhere, "", "", "")
		expect("the rule at a warning, its guards at an error", warnsHere, "", "", "")
		for _, guard := range trust.guards {
			off := trust.off(guard) + "`" + rule_testing.GuardElsewhereFile + "`"
			expect(guard+" is off for another file", everywhere, guard, offElsewhere, off)
			warned := ""
			if trust.warned != nil {
				warned = trust.warned(guard)
			}
			expect(guard+" warns here", everywhere, guard, warnsHere, warned)
			if guard == trust.asker {
				continue
			}
			expect(guard+" and the rule both warn here", warnsHere, guard, warnsHere, "")
			expect(guard+" is off for another file, and the rule warns here", warnsHere, guard, offElsewhere, off)
		}
	}
}

// TestAnAnyNoUnsafeReturnMissesIsReportedBesideItsWarning: with no-unsafe-return at a warning, an `any` that reaches a
// generic slot is reported even where that rule has nothing to say of it, since it reads only what a function's own
// body returns (#pkjhz78). Both rows are meant: the first `any` gets no other finding, so this one is the only word on
// it, and the second gets no-explicit-any's too, which speaks of the type written and not of the slot it fills.
func TestAnAnyNoUnsafeReturnMissesIsReportedBesideItsWarning(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source           string
		isAnyTypeWritten bool
	}{
		"JSON.parse given by name, which no other rule reports": {
			source: "type Parse = <T>(text: string) => T[keyof T];\nexport const parse: Parse = JSON.parse;\n",
		},
		"a return type written any, which no-explicit-any reports too": {
			source: getterInterface + "export const loose: Getter = {\n" +
				"    get(_o: unknown, _k: PropertyKey): any { return JSON.parse('1'); },\n};\n",
			isAnyTypeWritten: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runIndexedWriteGuarded(test, row.source,
				rule_testing.Guards{noIndexedAccessWriteGuard: rule_testing.GuardWarnsHere})
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectDescriptionSays(test, result, warnedBesideAnyWrite(noIndexedAccessWriteGuard))
			rule_testing.ExpectClean(test, runAdamic(test, typescript.NoUnsafeReturn, row.source))
			written := runAdamic(test, typescript.NoExplicitAny, row.source)
			if isReported := len(written.Diagnostics) != 0; isReported != row.isAnyTypeWritten {
				test.Errorf("no-explicit-any reports it: %t, want %t", isReported, row.isAnyTypeWritten)
			}
		})
	}
}

// TestAFindingTheTrustWouldNotSpareSaysNothingOfIt: a value that may hide a key is reported whatever its guards are at,
// and so is a write inside generic code, so with a guard off somewhere neither names it as the reason.
func TestAFindingTheTrustWouldNotSpareSaysNothingOfIt(test *testing.T) {
	test.Parallel()
	widening := runWideningGuarded(test, map[string]string{
		"Case.ts": "const Theme = { components: { radius: 2 } } as const;\n" +
			"export const view: { readonly components: { readonly radius: number; Switch?: string } } = Theme;\n" +
			"declare const narrow: { x: number };\nexport const wide: { x: number; y?: number } = narrow;\n",
	}, rule_testing.Guards{
		"adamic/no-optional-widening": rule_testing.GuardOnEverywhere,
		"adamic/no-hidden-key-write":  rule_testing.GuardOnHereOffElsewhere,
		"adamic/invariant-mutable":    rule_testing.GuardOnEverywhere,
	})
	rule_testing.ExpectFindings(test, widening, "optionalWidening", "optionalWidening")
	indexed := runIndexedWriteGuarded(test,
		"export function first<T extends { value: number }>(): T['value'] { return 1; }\n",
		rule_testing.Guards{"@typescript-eslint/no-unsafe-return": rule_testing.GuardOnHereOffElsewhere})
	rule_testing.ExpectFindings(test, indexed, "indexedAccessWrite")
	for _, result := range []rule_testing.Result{widening, indexed} {
		for _, diagnostic := range result.Diagnostics {
			if strings.Contains(diagnostic.Message.Description, "the settings") {
				test.Errorf("the finding names the settings, which don't decide it: %s", diagnostic.Message.Description)
			}
		}
	}
}
