package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// orSchema is Zod's `.or().pipe()` with nothing else of Zod in it. The schema `or` returns holds what First does, so
// pipe's bound on it is open, and the walk reads pipe's T as that bound. In Node the piped schema's optout is always
// the caller's T's, and nothing goes wrong.
const orSchema = `type Output<Held> = Held extends { readonly out: infer Out } ? Out : never;
interface Schema<Out> {
    readonly out: Out;
    readonly optout: 'optional' | undefined;
    or<First extends Schema<unknown>>(first: First): Schema<Out | Output<First>>;
    pipe<T extends Schema<Out>>(target: T): { readonly optout: T['optout'] };
}
declare const flag: Schema<boolean>;
`

// TestIndexedAccessWriteLeavesASiteWhereAClosedBoundFails: a Schema<boolean> seen as a Schema<unknown> is what
// `z.boolean().optional()` seen as a `z.ZodType` is. pipe's bound on the schema itself is closed and fails, which is
// the hole, and invariant-mutable reports the site. Where that rule is off for the file or only warns there, this one
// reports it.
func TestIndexedAccessWriteLeavesASiteWhereAClosedBoundFails(test *testing.T) {
	test.Parallel()
	for name, site := range map[string]string{
		"the top of a file":  "export const seen: Schema<unknown> = flag;",
		"a static field":     "export class Store { static readonly seen: Schema<unknown> = flag; }",
		"a method":           "export class Store { seen(): Schema<unknown> { return flag; } }",
		"a generic function": "export function see<Value>(value: Value): [Value, Schema<unknown>] { return [value, flag]; }",
		// A comment that disables invariant-mutable says the widening is meant, and this rule is silent there too.
		"a disabled line": `export class Store {
    // eslint-disable-next-line adamic/invariant-mutable -- the widening is meant
    static readonly seen: Schema<unknown> = flag;
}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := orSchema + site
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(
				test, runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnHereOffElsewhere),
			)
			for _, setting := range []rule_testing.GuardSetting{
				rule_testing.GuardOffHere, rule_testing.GuardWarnsHere,
			} {
				alone := runIndexedAccessWriteBeside(test, source, setting)
				rule_testing.ExpectFindings(test, alone, "indexedAccessWrite")
				expectSpans(test, source, alone, "flag")
			}
			if name != "a disabled line" {
				expectSpans(test, source, runAdamic(test, InvariantMutable, source), "flag")
			}
		})
	}
}

// openStep is O4: an `or` whose type is a conditional over First, and then a bound over it.
const openStep = `type Output<Held> = Held extends { readonly out: infer Out } ? Out : never;
interface Step<Out extends string> {
    readonly or: <First extends { readonly out: string }>(first: First) => Made<Out | Output<First>>;
}
interface Made<Out> {
    readonly make: <T extends { readonly kind: Out }>(from: T) => { readonly kind: T['kind'] };
}
declare const only: Step<'a'>;
`

// markedSchema is what Hole2 and Distributive share: a Marked schema seen as a Schema, and what `or` returns is a Union
// of the two before it, which each declares.
const markedSchema = `type IsMarked<Held> = Held extends { readonly marked: true } ? true : false;
interface Schema {
    readonly marked?: boolean;
    or<First extends Schema>(first: First): Union<this, First>;
}
interface Marked extends Schema { readonly marked: true }
declare const flag: Marked;
export class Store { static readonly seen: Schema = flag; }
`

// openBoundHoles each throw in Node, and tsc 6.0.3 accepts them. O1 to O4 are on #3hqeabv, and the rest on #y1hm78d.
// The walk finds each by reading an open type parameter as its bound, and no closed bound fails at any of them.
var openBoundHoles = map[string]struct{ source, span string }{
	// invariant-mutable reports O1 as well, for its method's parameter.
	"O1, a method": {
		`interface Maker<K extends string> { make<T extends { readonly kind: K }>(from: T): { readonly kind: T['kind'] } }
export function widen<A extends string, B extends A>(narrow: Maker<B>): Maker<A> { return narrow; }`, "narrow",
	},
	"O2, a function property": {
		`interface Maker<K extends string> {
    readonly make: <T extends { readonly kind: K }>(from: T) => { readonly kind: T['kind'] };
}
export function widen<A extends string, B extends A>(narrow: Maker<B>): Maker<A> { return narrow; }`, "narrow",
	},
	"O3, a type parameter no parameter shows": {
		`interface Source<K extends string> {
    readonly read: <T extends { readonly kind: K }>() => { readonly kind: T['kind'] };
}
export function widen<A extends string, B extends A>(narrow: Source<B>): Source<A> { return narrow; }`, "narrow",
	},
	"O4, Zod's shape with no closed bound": {
		openStep + "export class Store { static readonly wide: Step<string> = only; }", "only",
	},
	"openBareBound": {
		`interface Maker<K extends string> {
    readonly make: <T extends { readonly kind: K }>(from: T) => { readonly kind: T['kind'] };
}
function widen<A extends string, B extends A>(narrow: Maker<B>): Maker<A> { return narrow; }
declare const only: Maker<'a'>;
export const wide = widen<'a' | 'b', 'a'>(only);`, "narrow",
	},
	"Hole2, branches that don't overlap": {
		markedSchema + `interface Union<Self, First> {
    readonly at: IsMarked<Self | First> extends false ? 'none' : 'optional';
    and<Second extends { readonly at: string }>(second: Second): {
        readonly at: Union<Self, First>['at'] | Second['at'];
    };
}`, "flag",
	},
	"Distributive, the conditional itself": {
		markedSchema + `interface Union<Self, First> {
    readonly at: IsMarked<Self | First>;
    and<Second extends { readonly at: boolean }>(second: Second): {
        readonly at: Union<Self, First>['at'] | Second['at'];
    };
}`, "flag",
	},
	"NeverSource, a member that may be never": {
		`type IsA<Held> = Held extends 'a' ? true : false;
interface Step {
    or<First extends string>(first: First | 0): {
        and<Second extends { readonly at: 1 | 2 | 3 }>(second: Second): {
            readonly at: (true | IsA<First>) extends false ? 3 : 1;
        };
    };
}
interface Wide {
    or<First extends string>(first: First | 0): {
        and<Second extends { readonly at: 1 | 2 | 3 }>(second: Second): {
            readonly at: (First extends 'x' ? 1 : 1) | Second['at'];
        };
    };
}
declare const flag: Step;
export class Store { static readonly seen: Wide = flag; }`, "flag",
	},
}

// TestIndexedAccessWriteReportsAHoleWithNoClosedBound: nothing else reports these for certain, so each stays reported
// with invariant-mutable on.
func TestIndexedAccessWriteReportsAHoleWithNoClosedBound(test *testing.T) {
	test.Parallel()
	for name, fixture := range openBoundHoles {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, fixture.source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runIndexedAccessWriteBeside(test, fixture.source, rule_testing.GuardOnEverywhere)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestAFailedBoundCoversItsOwnSiteAlone: two values widened on one line are two sites. A closed bound fails for flag
// and covers it, and none does for only, which is O4 and stays reported.
func TestAFailedBoundCoversItsOwnSiteAlone(test *testing.T) {
	test.Parallel()
	source := openStep + `interface Schema<Out> {
    readonly out: Out;
    readonly optout: 'optional' | undefined;
    or<First extends Schema<unknown>>(first: First): Schema<Out | Output<First>>;
    pipe<T extends Schema<Out>>(target: T): { readonly optout: T['optout'] };
}
declare const flag: Schema<boolean>;
export class Store { static readonly both: [Schema<unknown>, Step<string>] = [flag, only]; }`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
	result := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere)
	rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
	expectSpans(test, source, result, "only")
}

// TestNeitherRuleClearsAUnionByWhatTheOtherReports: a value seen as a union is fine when one member is. Maker loosens a
// closed bound, which is invariant-mutable's, and Step only O4's open one, which is this rule's. That rule finds
// nothing in Step and so nothing in the union of the two, and this rule must find both members wrong to report it.
func TestNeitherRuleClearsAUnionByWhatTheOtherReports(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		seenAs         string
		reports, other bool
	}{
		"the closed bound's member": {"Maker<string>", false, true},
		"the open bound's member":   {"Step<string>", true, false},
		"the union of the two":      {"Maker<string> | Step<string>", true, false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := openStep + `interface Maker<K extends string> {
    readonly make: <T extends { readonly kind: K }>(from: T) => { readonly kind: T['kind'] };
}
interface Both extends Step<'a'>, Maker<'a'> {}
declare const both: Both;
export class Store { static readonly seen: ` + row.seenAs + ` = both; }`
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			expect := func(result rule_testing.Result, reports bool, id string) {
				test.Helper()
				if !reports {
					rule_testing.ExpectClean(test, result)
					return
				}
				rule_testing.ExpectFindings(test, result, id)
				expectSpans(test, source, result, "both")
			}
			own := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere)
			expect(own, row.reports, "indexedAccessWrite")
			expect(runAdamic(test, InvariantMutable, source), row.other, "typeParameterNarrowed")
		})
	}
}

// TestAClosedBoundIsLookedForWhereInvariantMutableLooks: a class instance and a method's parameter each hold the two
// schemas before a field that holds them plainly. The bound that fails is found at the field all the same, where
// invariant-mutable reports it, and this rule leaves the site to it. A bound that fails only inside one of the two is
// TestIndexedAccessWriteKeepsWhatInvariantMutableCannotSee's.
func TestAClosedBoundIsLookedForWhereInvariantMutableLooks(test *testing.T) {
	test.Parallel()
	for name, first := range map[string]string{
		"a class instance":     "readonly kept: Kennel<Schema<Out>>;",
		"a method's parameter": "visit(use: (held: Schema<Out>) => void): void;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := orSchema + `declare class Kennel<X> { readonly held: X; private readonly key: number }
interface Holder<Out> {
    ` + first + `
    readonly plain: Schema<Out>;
}
declare const holder: Holder<boolean>;
export class Store { static readonly seen: Holder<unknown> = holder; }`
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere))
			alone := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOffHere)
			rule_testing.ExpectFindings(test, alone, "indexedAccessWrite")
			expectSpans(test, source, runAdamic(test, InvariantMutable, source), "holder")
		})
	}
}

// TestIndexedAccessWriteKnownFalseFindingWhereTheCheckerCannotTell: a known false finding, pinned so that taking it
// away is seen. Nothing goes wrong in Node: a Marked schema's mark is always one the first member of the slot takes.
// The checker can't say so while First is open, and the walk judges by `Second['optin']`, the one member it says yes
// to. No closed bound fails beside it, so no other rule reports the site, and this one can't leave it to one. Zod's
// `.or().and()` is this shape, and there `pipe` has a closed bound that fails.
func TestIndexedAccessWriteKnownFalseFindingWhereTheCheckerCannotTell(test *testing.T) {
	test.Parallel()
	source := `type Mark = 'optional' | 'defaulted';
type IsMarked<Held> = Held extends { readonly optin: Mark } ? true : false;
interface Schema {
    readonly optin?: Mark | undefined;
    or<First extends Schema>(first: First): Union<this, First>;
}
interface Union<Self, First> {
    readonly optin: IsMarked<Self | First> extends false ? Mark | undefined : Mark;
    and<Second extends Schema>(second: Second): { readonly optin: Union<Self, First>['optin'] | Second['optin'] };
}
interface Marked extends Schema {
    readonly optin: Mark;
}
declare const flag: Marked;
export class Store { static readonly seen: Schema = flag; }`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
	result := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere)
	rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
	expectSpans(test, source, result, "flag")
	rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
}

// TestIndexedAccessWriteKnownGapBesideAnOpenBound: known gaps, pinned so that closing one is seen. Each throws in Node,
// and neither rule sees it. The checker says yes to the member itself in Hole, one conditional worked out from two
// types, and in neverMember, a member that is never where First is. O5 is O4 returning no indexed access.
func TestIndexedAccessWriteKnownGapBesideAnOpenBound(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"Hole": `type Which<Held> = [Held] extends ['a'] ? 1 : 2;
interface Step<Self extends string> {
    or<First extends string>(first: First): {
        and<Second extends { readonly at: 1 | 2 }>(second: Second): { readonly at: Which<Self | First> | Second['at'] };
    };
}
declare const flag: Step<'a'>;
export class Store { static readonly seen: Step<string> = flag; }`,
		"neverMember": `interface Step<Slot> {
    or<First extends string>(first: First | 0): {
        and<Second extends { readonly at: 1 | 2 }>(second: Second): { readonly at: Slot | Second['at'] };
    };
}
interface Wide {
    or<First extends string>(first: First | 0): {
        and<Second extends { readonly at: 1 | 2 }>(second: Second): {
            readonly at: (First extends 'x' ? 1 : 1) | Second['at'];
        };
    };
}
declare const flag: Step<1>;
export class Store { static readonly seen: Wide = flag; }`,
		"O5": `type Output<Held> = Held extends { readonly out: infer Out } ? Out : never;
interface Step<Out extends string> {
    readonly or: <First extends { readonly out: string }>(first: First) => Made<Out | Output<First>>;
}
interface Made<Out> { readonly make: <T extends { readonly kind: Out }>(from: T) => string }
declare const only: Step<'a'>;
export class Store { static readonly wide: Step<string> = only; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere))
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}
