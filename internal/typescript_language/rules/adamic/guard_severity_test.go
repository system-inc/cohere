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
	// said is what that finding says where guard only warns, before the place, and empty for a rule whose finding
	// doesn't name a withdrawn trust.
	said func(guard string) string
}

// guardedTrusts is each trust a rule puts in another over every file the program lints. The guards are written out
// rather than read from the rule, so one dropped from its list fails here.
var guardedTrusts = map[string]guardedTrust{
	"single-spread of an exact const": {
		asker:  "adamic/single-spread",
		guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
		run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
			test.Helper()
			return runGuarded(test, map[string]string{"Case.ts": spreadBase +
				`const Second = { b: 2 } as const; export const Both = { ...base, ...Second };`}, guards)
		},
		messageId: "laterSpread",
		said: func(guard string) string {
			return " With exact consts trusted this spread would pass, and that trust needs " + guard +
				" as severe as this rule for every linted file, but the settings only warn with it for "
		},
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
		said: func(guard string) string {
			return " With `ExactType` contracts trusted this spread would pass, and that trust needs " + guard +
				" as severe as this rule for every linted file, but the settings only warn with it for "
		},
	},
	"no-type-predicate of an Object.hasOwn": {
		asker:  "adamic/no-type-predicate",
		guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
		run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
			test.Helper()
			return runPredicateGuarded(test, map[string]string{"Case.ts": hasOwnButtonVariants}, guards)
		},
		messageId: "unprovenPredicate",
		said:      func(guard string) string { return "and the settings only warn with " + guard + " for " },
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
		said:      func(guard string) string { return "and the settings only warn with it for " },
	},
	"no-optional-widening of a part of an exact const": {
		asker:  "adamic/no-optional-widening",
		guards: []string{"adamic/no-optional-widening", "adamic/no-hidden-key-write", "adamic/invariant-mutable"},
		run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
			test.Helper()
			return runWideningGuarded(test, map[string]string{
				"Case.ts": "const Theme = { components: { radius: 2 } } as const;\n" +
					"const view: { readonly components: { readonly radius: number; readonly Switch?: string } } =" +
					" Theme;",
			}, guards)
		},
		messageId: "optionalWidening",
	},
	"no-indexed-access-write outside every type parameter's scope": {
		asker:  "adamic/no-indexed-access-write",
		guards: []string{"@typescript-eslint/no-unsafe-return"},
		run: func(test *testing.T, guards rule_testing.Guards) rule_testing.Result {
			test.Helper()
			files := map[string]string{"Case.ts": getterInterface +
				"export const loose: Getter = { get(o: unknown, k: PropertyKey) { return JSON.parse('1'); } };\n"}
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
		},
		messageId: "indexedAccessWrite",
	},
}

// TestARuleTrustsAGuardOnlyWhereItIsAsSevereEverywhere: a rule passes a program by, trusting its guards to report
// what's wrong elsewhere, only while no linted file has one off or less severe than the rule is in its own file. A
// guard that only warns would stand in for the rule's error, and a gate that was red would pass (#pkjhz78). A rule that
// only warns itself loses nothing to a guard that warns, and still doesn't trust one that is off.
func TestARuleTrustsAGuardOnlyWhereItIsAsSevereEverywhere(test *testing.T) {
	test.Parallel()
	const everywhere = rule_testing.GuardOnEverywhere
	const warnsHere = rule_testing.GuardWarnsHere
	for name, trust := range guardedTrusts {
		// setTo is every guard at an error everywhere, the rule at own, and guard set as given when it's named.
		setTo := func(own rule_testing.GuardSetting, guard string, as rule_testing.GuardSetting) rule_testing.Guards {
			guards := rule_testing.Guards{}
			for _, trusted := range trust.guards {
				guards[trusted] = everywhere
			}
			guards[trust.asker] = own
			if guard != "" {
				guards[guard] = as
			}
			return guards
		}
		expect := func(row string, guards rule_testing.Guards, passes bool, said string) {
			test.Run(name+": "+row, func(test *testing.T) {
				test.Parallel()
				result := trust.run(test, guards)
				if passes {
					rule_testing.ExpectClean(test, result)
					return
				}
				rule_testing.ExpectFindings(test, result, trust.messageId)
				if len(result.Diagnostics) == 1 &&
					!strings.Contains(result.Diagnostics[0].Message.Description, said) {
					test.Errorf("the finding reads %q, want it to say %q", result.Diagnostics[0].Message.Description,
						said)
				}
			})
		}
		expect("every rule at an error", setTo(everywhere, "", ""), true, "")
		expect("the rule at a warning, its guards at an error", setTo(warnsHere, "", ""), true, "")
		for _, guard := range trust.guards {
			saidOf := func(file string) string {
				if trust.said == nil {
					return ""
				}
				return trust.said(guard) + "`" + file + "`"
			}
			expect(guard+" warns for another file",
				setTo(everywhere, guard, rule_testing.GuardOnHereWarnsElsewhere), false,
				saidOf(rule_testing.GuardElsewhereFile))
			expect(guard+" is off for another file",
				setTo(everywhere, guard, rule_testing.GuardOnHereOffElsewhere), false, "")
			if guard == trust.asker {
				// The rule is its own guard here, and never less severe than itself in the one file.
				expect(guard+" warns here", setTo(warnsHere, guard, warnsHere), true, "")
				continue
			}
			expect(guard+" warns here", setTo(everywhere, guard, warnsHere), false, saidOf("Case.ts"))
			expect(guard+" warns for another file, and the rule here",
				setTo(warnsHere, guard, rule_testing.GuardOnHereWarnsElsewhere), true, "")
			expect(guard+" and the rule both warn here", setTo(warnsHere, guard, warnsHere), true, "")
			expect(guard+" is off for another file, and the rule warns here",
				setTo(warnsHere, guard, rule_testing.GuardOnHereOffElsewhere), false, "")
		}
	}
}

// TestAClassIsNominalOnlyWhereNominalClassIsAsSevereEverywhere: a call through a receiver typed as a plain class is an
// exact origin while adamic/nominal-class keeps every class nominal, which a guard that only warns doesn't (#pkjhz78).
func TestAClassIsNominalOnlyWhereNominalClassIsAsSevereEverywhere(test *testing.T) {
	test.Parallel()
	files := map[string]string{"Case.ts": receiverPrelude +
		"class Maker { make(): ExactType<{ a: number }> { return { a: 1 }; } }\n" +
		"export function made(maker: Maker): object { return strict(maker.make()); }\n"}
	for name, contents := range exactMarkerFiles {
		files[name] = contents
	}
	for name, row := range map[string]struct {
		own, classes rule_testing.GuardSetting
		wantIds      []string
	}{
		"at an error": {rule_testing.GuardOnEverywhere, rule_testing.GuardOnEverywhere, nil},
		"nominal-class warns for another file": {
			rule_testing.GuardOnEverywhere, rule_testing.GuardOnHereWarnsElsewhere, []string{"inexactArgument"},
		},
		"nominal-class warns for another file, and the rule here": {
			rule_testing.GuardWarnsHere, rule_testing.GuardOnHereWarnsElsewhere, nil,
		},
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
