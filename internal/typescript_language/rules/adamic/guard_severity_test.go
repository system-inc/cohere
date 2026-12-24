package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// guardedTrust is a program a rule passes by only while it trusts guards, and reports with an error of its own where it
// doesn't.
type guardedTrust struct {
	asker  string
	guards []string
	// run is the asking rule over the program, told how the guards are set.
	run func(test *testing.T, guards rule_testing.Guards) rule_testing.Result
	// messageId is the finding the program gets with the trust withdrawn.
	messageId string
	// off is what that finding says of guard turned off for another file, up to the place, and warned what it says of
	// one that only warns in this one.
	off, warned func(guard string) string
}

// trustSentences are the two sentences of a message whose `trust` phrase opens with opening, each naming the guard.
func trustSentences(opening string) (off func(guard string) string, warned func(guard string) string) {
	return func(guard string) string {
			return opening + guard + " on for every linted file, but the settings turn it off for "
		}, func(guard string) string {
			return opening + guard + " as severe as this rule, but the settings only warn with it in this file."
		}
}

// guardedTrusts is each trust a rule puts in another over every file the program lints. The guards are written out
// rather than read from the rule, so one dropped from its list fails here.
func guardedTrusts() map[string]guardedTrust {
	spreadOff, spreadWarned := trustSentences(
		" With exact consts trusted this spread would pass, and that trust needs ")
	heldOff, heldWarned := trustSentences(
		" With `ExactType` contracts trusted this spread would pass, and that trust needs ")
	partOff, partWarned := trustSentences(" With exact consts trusted this would pass, and that trust needs ")
	return map[string]guardedTrust{
		"single-spread of an exact const": {
			asker:  "adamic/single-spread",
			guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runGuarded(test, map[string]string{"Case.ts": spreadBase +
					`const Second = { b: 2 } as const; export const Both = { ...base, ...Second };`}, guards)
			},
			messageId: "laterSpread", off: spreadOff, warned: spreadWarned,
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
			messageId: "laterSpread", off: heldOff, warned: heldWarned,
		},
		"no-type-predicate of an Object.hasOwn": {
			asker:  "adamic/no-type-predicate",
			guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
			run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
				test.Helper()
				return runPredicateGuarded(test, map[string]string{"Case.ts": hasOwnButtonVariants}, guards)
			},
			messageId: "unprovenPredicate",
			off:       func(guard string) string { return "and the settings turn " + guard + " off for " },
			warned: func(guard string) string {
				return "and the settings only warn with " + guard + " in this file"
			},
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
			warned:    func(string) string { return "and the settings only warn with it in this file" },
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
			messageId: "optionalWidening", off: partOff, warned: partWarned,
		},
		"no-indexed-access-write outside every type parameter's scope": {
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
				return " Outside generic code this is left to " + guard + " while that rule is on for every linted " +
					"file, but the settings turn it off for "
			},
			warned: func(guard string) string {
				return " Outside generic code this is left to " + guard + " while that rule is as severe as this " +
					"one, but the settings only warn with it in this file."
			},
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

// TestARuleTrustsAGuardThatIsAsSevereWhereItJudges: a rule passes a program by, trusting its guards to report what's
// wrong elsewhere, only while no linted file has one off and none is less severe than the rule is in its own file
// (#pkjhz78). A guard that only warned here would stand in for the rule's error, and a gate that was red would pass. A
// rule that only warns itself loses nothing to one that warns, and still doesn't trust one that is off. Each finding
// says which guard and why. A guard that warns in another file is on everywhere to a rule, so its rows are the driver's
// (TestATestsFolderAtAWarningLeavesTheSourceAlone).
func TestARuleTrustsAGuardThatIsAsSevereWhereItJudges(test *testing.T) {
	test.Parallel()
	const everywhere, warnsHere = rule_testing.GuardOnEverywhere, rule_testing.GuardWarnsHere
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
		elsewhere := "`" + rule_testing.GuardElsewhereFile + "`"
		expect("every rule at an error", everywhere, "", "", "")
		expect("the rule at a warning, its guards at an error", warnsHere, "", "", "")
		for _, guard := range trust.guards {
			off, warned := trust.off(guard)+elsewhere, trust.warned(guard)
			expect(guard+" is off for another file", everywhere, guard, offElsewhere, off)
			if guard == trust.asker {
				// The rule is its own guard here, and never less severe than itself in the one file.
				expect(guard+" warns here", warnsHere, guard, warnsHere, "")
				continue
			}
			expect(guard+" warns here", everywhere, guard, warnsHere, warned)
			expect(guard+" and the rule both warn here", warnsHere, guard, warnsHere, "")
			expect(guard+" is off for another file, and the rule warns here", warnsHere, guard, offElsewhere, off)
		}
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

// TestAClassIsNominalOnlyWhereNominalClassIsAsSevere: a call through a receiver typed as a plain class is an exact
// origin while adamic/nominal-class keeps every class nominal, which one that only warns here doesn't (#pkjhz78).
func TestAClassIsNominalOnlyWhereNominalClassIsAsSevere(test *testing.T) {
	test.Parallel()
	files := map[string]string{"Case.ts": receiverPrelude +
		"class Maker { make(): ExactType<{ a: number }> { return { a: 1 }; } }\n" +
		"export function made(maker: Maker): object { return strict(maker.make()); }\n"}
	for name, contents := range exactMarkerFiles {
		files[name] = contents
	}
	const everywhere, warnsHere = rule_testing.GuardOnEverywhere, rule_testing.GuardWarnsHere
	reported := []string{"inexactArgument"}
	for name, row := range map[string]struct {
		own, classes rule_testing.GuardSetting
		wantIds      []string
	}{
		"at an error":                       {everywhere, everywhere, nil},
		"nominal-class warns here":          {everywhere, warnsHere, reported},
		"nominal-class and the rule warn":   {warnsHere, warnsHere, nil},
		"nominal-class is off in some file": {everywhere, rule_testing.GuardOnHereOffElsewhere, reported},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			guards := rule_testing.Guards{}
			for guard := range heldGuardsOn {
				guards[guard] = rule_testing.GuardOnEverywhere
			}
			guards[SingleSpread.Name], guards[NominalClass.Name] = row.own, row.classes
			rule_testing.ExpectFindings(test, runGuarded(test, files, guards), row.wantIds...)
		})
	}
}
