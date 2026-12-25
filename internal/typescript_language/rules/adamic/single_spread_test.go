package adamic

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestSingleSpreadFiresOnEverySpreadAfterAnything: probes h06 and h07, and the shapes between them.
func TestSingleSpreadFiresOnEverySpreadAfterAnything(test *testing.T) {
	test.Parallel()
	const declarations = "declare const a: { x: number }; declare const b: { y: number }; declare const c: { z: number };\n"
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		// h06
		"two spreads": {declarations + `const merged = { ...a, ...b };`, []string{"...b"}},
		// h07
		"a field, then a spread": {declarations + `const merged = { x: 1, ...b };`, []string{"...b"}},
		"three spreads":          {declarations + `const merged = { ...a, ...b, ...c };`, []string{"...b", "...c"}},
		// A literal before the spread writes only its own keys, x here in one branch, and b doesn't declare it.
		"after a spread literal": {
			declarations + `const merged = { ...(Math.random() > 0.5 ? { x: 1 } : {}), ...b };`,
			[]string{"...b"},
		},
		"a method, then a spread": {declarations + `const merged = { run(): void {}, ...b };`, []string{"...b"}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, SingleSpread, fixture.source)
			rule_testing.ExpectFindings(test, result, repeated("laterSpread", len(fixture.spans))...)
			expectSpans(test, fixture.source, result, fixture.spans...)
		})
	}
}

// TestSingleSpreadStaysCleanOnTheOneSafeForm: one leading spread, then fields (h08), and spreads of
// literals, which carry exactly their type's keys.
func TestSingleSpreadStaysCleanOnTheOneSafeForm(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// h08
		"a leading spread, then fields": `declare const b: { y: number }; const merged = { ...b, x: 1 };`,
		"a conditional literal":         `declare const b: { y: number }; const merged = { ...b, ...(Math.random() > 0.5 ? { x: 1 } : {}) };`,
		"a literal spread":              `declare const b: { y: number }; const merged = { ...b, ...{ x: 1 } };`,
		"no spread":                     `const point = { x: 1, y: 2 };`,
		"an array spread":               `declare const xs: number[]; declare const ys: number[]; const all = [...xs, ...ys];`,
		"a destructuring rest":          `declare const point: { x: number; y: number }; const { x, ...rest } = point;`,
		"a destructuring assignment":    `declare const point: { x: number; y: number }; let x = 0; let rest = {}; ({ x, ...rest } = point);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, SingleSpread, source))
		})
	}
}

// looseConfiguration is a project as Base and a project built on it write theirs: strict and with JSX, but without
// exactOptionalPropertyTypes, so a spread after fields is accepted only through its slot (#ac555w4).
const looseConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"jsx": "preserve",
		"noEmit": true,
		"target": "es2022",
		"lib": ["es2022"],
		"types": []
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// looseDeclarations stand in for React's: an all-optional style record, a JSX namespace whose `div` takes
// it, and the functions and values the rows pass it through.
const looseDeclarations = `interface CSSProperties { margin?: string; padding?: string }
declare namespace JSX {
	interface Element {}
	interface IntrinsicElements { div: { style?: CSSProperties } }
}
interface CardProperties { title: string; style?: CSSProperties }
declare const properties: CardProperties;
declare const padded: { padding?: string };
declare function paint(style: CSSProperties): void;
declare function keep<T>(value: T): T;
declare function place<T>(item: T, style: CSSProperties): T;
declare function List<T>(props: { item: T; style?: CSSProperties }): JSX.Element;
declare class Box<T> { constructor(value: T); }
`

// runLoose runs the rule over Case.tsx under looseConfiguration.
func runLoose(test *testing.T, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, SingleSpread, map[string]string{"Case.tsx": source}, "Case.tsx",
		func(directory string) {
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(looseConfiguration), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		})
}

// TestSingleSpreadAcceptsASpreadAfterFieldsIntoAnAllOptionalSlot: Adamic.md#shapes.spread-after-fields
// without exactOptionalPropertyTypes. The spread's type declares every field before it, and the literal is
// written straight into a declared, non-generic slot whose overwritten keys are optional.
func TestSingleSpreadAcceptsASpreadAfterFieldsIntoAnAllOptionalSlot(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a JSX attribute":               `const element = <div style={{ margin: '32px 0', ...properties.style }} />;`,
		"a typed parameter":             `paint({ margin: '32px 0', ...properties.style });`,
		"an annotated const":            `const style: CSSProperties = { margin: '0', ...properties.style };`,
		"a declared return":             `function styled(): CSSProperties { return { margin: '0', ...properties.style }; }`,
		"an arrow's declared return":    `const styled = (): CSSProperties => ({ margin: '0', ...properties.style });`,
		"a property of a declared type": `const card: CardProperties = { title: 'a', style: { margin: '0', ...properties.style } };`,
		"an annotated class property":   `class Card { style: CSSProperties = { margin: '0', ...properties.style }; }`,
		"parentheses":                   `const style: CSSProperties = ({ margin: '0', ...properties.style });`,
		"fields after the spread":       `const style: CSSProperties = { margin: '0', ...properties.style, padding: '1px' };`,
		"a method of an instantiated generic": `declare const styles: CSSProperties[];
styles.push({ margin: '0', ...properties.style });`,
		"an intersection": `declare const both: { margin?: string } & { padding?: string };
const style: CSSProperties = { margin: '0', padding: '1px', ...both };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runLoose(test, looseDeclarations+source))
		})
	}
}

// TestSingleSpreadReportsASpreadAfterFieldsThatLosesAnUndefined: each condition unmet, each way, and the
// shapes that stay refused whatever the slot.
func TestSingleSpreadReportsASpreadAfterFieldsThatLosesAnUndefined(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		spans  []string
	}{
		"a spread whose type lacks a key before it": {
			`const style: CSSProperties = { margin: '0', ...padded };`, "laterSpread", []string{"...padded"},
		},
		"a spread of any": {
			`declare const anything: any; const style: CSSProperties = { margin: '0', ...anything };`,
			"laterSpread", []string{"...anything"},
		},
		"a union member lacking the key": {
			`declare const either: { margin?: string } | { padding?: string };
const style: CSSProperties = { margin: '0', ...either };`, "laterSpread", []string{"...either"},
		},
		"a required overwritten key": {
			`interface Framed { margin: string; padding?: string }
const framed: Framed = { margin: '0', ...properties.style };`, "hiddenUndefined", []string{"...properties.style"},
		},
		// Admitting `undefined` is not enough: the key must be optional too (Adamic's 2b).
		"a required key that admits undefined": {
			`interface Framed { margin: string | undefined; padding?: string }
const framed: Framed = { margin: '0', ...properties.style };`, "hiddenUndefined", []string{"...properties.style"},
		},
		"an unannotated const": {
			`const style = { margin: '0', ...properties.style };`, "hiddenUndefined", []string{"...properties.style"},
		},
		"a generic parameter": {
			`const kept = keep({ margin: '0', ...properties.style });`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"a generic call's declared parameter": {
			`const placed = place(1, { margin: '0', ...properties.style });`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"a generic component": {
			`const element = <List item={1} style={{ margin: '0', ...properties.style }} />;`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"a generic class": {
			`const box = new Box({ margin: '0', ...properties.style });`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"a slot that is a type parameter": {
			`function tint<Style extends CSSProperties>(style: Style): Style {
	const tinted: Style = { margin: '0', ...style };
	return tinted;
}`, "hiddenUndefined", []string{"...style"},
		},
		"a property of an unannotated literal": {
			`const card = { title: 'a', style: { margin: '0', ...properties.style } };`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"as const": {
			`const style: CSSProperties = { margin: '0', ...properties.style } as const;`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"satisfies": {
			`const style = { margin: '0', ...properties.style } satisfies CSSProperties;`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
		"an arrow with no declared return": {
			`const styled: () => CSSProperties = () => ({ margin: '0', ...properties.style });`, "hiddenUndefined",
			[]string{"...properties.style"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := looseDeclarations + fixture.source
			result := runLoose(test, source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// TestSingleSpreadRefusesALaterSpreadNotDeclaringWhatCameBefore: a later spread of a value is the original hole
// whenever its type leaves undeclared a key written before it, by a field or by an earlier spread's type
// (#wp47bdd), whatever the slot.
func TestSingleSpreadRefusesALaterSpreadNotDeclaringWhatCameBefore(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"a spread, a field, a spread": {
			`const style: CSSProperties = { ...properties.style, margin: '0', ...padded };`,
			[]string{"...padded"},
		},
		"fields, then two spreads": {
			`const style: CSSProperties = { margin: '0', ...properties.style, ...padded };`,
			[]string{"...padded"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := looseDeclarations + fixture.source
			result := runLoose(test, source)
			rule_testing.ExpectFindings(test, result, repeated("laterSpread", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// TestSingleSpreadAcceptsASpreadAfterFieldsUnderExactOptionalPropertyTypes: condition 2(a). Under Adamic's
// options an optional key is absent or holds its type, so condition 1 alone decides, with no slot at all.
func TestSingleSpreadAcceptsASpreadAfterFieldsUnderExactOptionalPropertyTypes(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an annotation-free literal": `declare const style: { margin?: string; padding?: string };
const merged = { margin: '0', ...style };`,
		"a spread that may be undefined": `declare const style: { margin?: string } | undefined;
const merged = { margin: '0', ...style };`,
		"a union declaring the key in every member": `declare const style: { margin?: string } | { margin: string; padding: string };
const merged = { margin: '0', ...style };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, SingleSpread, source))
		})
	}
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a spread whose type lacks a key before it": {
			`declare const style: { padding?: string }; const merged = { margin: '0', ...style };`, "...style",
		},
		"a union member lacking the key": {
			`declare const style: { margin?: string } | { padding?: string }; const merged = { margin: '0', ...style };`,
			"...style",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, SingleSpread, fixture.source)
			rule_testing.ExpectFindings(test, result, "laterSpread")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// exactConstGuardsOn is the configuration that trusts an exact const: every exactConstGuards rule on for every file
// the program lints.
var exactConstGuardsOn = rule_testing.Guards{
	NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
	NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
	InvariantMutable.Name:   rule_testing.GuardOnEverywhere,
}

// runGuarded runs the rule over files, Case.ts the subject, under Adamic's options and told guards about the
// two rules that keep an exact const exact.
func runGuarded(test *testing.T, files map[string]string, guards rule_testing.Guards) rule_testing.Result {
	test.Helper()
	withSupport := map[string]string{}
	for name, contents := range adamicSupport {
		withSupport[name] = contents
	}
	for name, contents := range files {
		withSupport[name] = contents
	}
	return rule_testing.RunTypedFilesGuarded(test, SingleSpread, withSupport, "Case.ts", rule.Given[rule.NoOptions]{},
		guards)
}

// spreadBase is the value a fixture spreads first, whose hidden keys later spreads could overwrite.
const spreadBase = "declare const base: { z: number };\n"

// TestSingleSpreadAcceptsSpreadsOfExactConsts: Adamic.md#shapes.exact-const-spread. With its guards on
// everywhere, an exact const carries exactly the keys its type names, so every spread after the first may be one,
// whatever the first is.
func TestSingleSpreadAcceptsSpreadsOfExactConsts(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"two as-const consts": `const First = { a: 1 } as const;
const Second = { b: 2 } as const;
export const Both = { ...First, ...Second };`,
		"satisfies": `const First = { a: 1 } satisfies { a: number };
const Second = { b: 2 } satisfies { b: number };
export const Both = { ...First, ...Second };`,
		"as const and satisfies": `const Second = ({ b: 2 } as const) satisfies { b: number };
export const Both = { ...base, ...Second };`,
		"a plain const":                  `const Second = { b: 2 }; export const Both = { ...base, ...Second };`,
		"an exact const holding another": `const Inner = { b: 2 }; const Second = { ...Inner, c: 3 } as const; export const Both = { ...base, ...Second };`,
		"parentheses":                    `const Second = { b: 2 }; export const Both = { ...base, ...(Second) };`,
		"shorthand, string and number keys": `const b = 2;
const Second = { b, 'c-d': 3, 4: 5 };
export const Both = { ...base, ...Second };`,
		"a getter and a method": `const Second = { get b(): number { return 2; }, run(): void {} };
export const Both = { ...base, ...Second };`,
		"a const merged with a type": `const Second = { b: 2 } as const;
type Second = (typeof Second)[keyof typeof Second];
export const Both = { ...base, ...Second };`,
		"three spreads":          `const Second = { b: 2 }; const Third = { c: 3 }; export const All = { ...base, ...Second, ...Third };`,
		"after fields":           `const Second = { b: 2 }; export const Both = { a: 1, ...Second };`,
		"a field between them":   `const Second = { b: 2 }; export const Both = { ...base, a: 1, ...Second };`,
		"a diamond, not a cycle": `const Root = { r: 1 }; const Left = { ...Root, l: 2 }; const Right = { ...Root, s: 3 }; export const Both = { ...Left, ...Right };`,
		"a readonly member path": `const First = { inner: { a: 1 } } as const; export const Both = { ...base, ...First.inner };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runGuarded(test, map[string]string{"Case.ts": spreadBase + source},
				exactConstGuardsOn))
		})
	}
}

// TestSingleSpreadAcceptsAnExactConstThroughAnImport: the import is followed to the declaration in the other
// file, through a re-export and a namespace import too, and judged there.
func TestSingleSpreadAcceptsAnExactConstThroughAnImport(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"a named import": {
			"Second.ts": `export const Second = { b: 2 } as const;`,
			"Case.ts": "import { Second } from './Second.ts';\n" + spreadBase +
				"export const Both = { ...base, ...Second };",
		},
		"a re-export": {
			"Second.ts": `export const Second = { b: 2 } as const;`,
			"Errors.ts": `export { Second as Renamed } from './Second.ts';`,
			"Case.ts": "import { Renamed } from './Errors.ts';\n" + spreadBase +
				"export const Both = { ...base, ...Renamed };",
		},
		"a namespace import": {
			"Second.ts": `export const Second = { b: 2 } as const;`,
			"Case.ts": "import * as Errors from './Second.ts';\n" + spreadBase +
				"export const Both = { ...base, ...Errors.Second };",
		},
		"an imported const spreading another file's": {
			"Inner.ts":  `export const Inner = { a: 1 };`,
			"Second.ts": "import { Inner } from './Inner.ts';\nexport const Second = { ...Inner, b: 2 };",
			"Case.ts": "import { Second } from './Second.ts';\n" + spreadBase +
				"export const Both = { ...base, ...Second };",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runGuarded(test, files, exactConstGuardsOn))
		})
	}
}

// TestSingleSpreadTrustsAnExactConstOnlyWithItsGuardsOnEverywhere: the trust is the whole program's, since a
// hidden key can be added in any file. Any guard off for some other file, or off here, and the exact const's
// spread is reported as any value's. A context with no settings reads every rule off, so it trusts nothing either.
func TestSingleSpreadTrustsAnExactConstOnlyWithItsGuardsOnEverywhere(test *testing.T) {
	test.Parallel()
	const source = spreadBase + `const Second = { b: 2 } as const; export const Both = { ...base, ...Second };`
	files := map[string]string{"Case.ts": source}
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
		"no-hidden-key-write off here": {
			NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
			NoHiddenKeyWrite.Name:   rule_testing.GuardOffHere,
		},
		// Adamic's ruling on #wj299b1: a writable view over a readonly member swaps a member path's value.
		"invariant-mutable off in another file": {
			NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
			NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
			InvariantMutable.Name:   rule_testing.GuardOnHereOffElsewhere,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runGuarded(test, files, guards)
			rule_testing.ExpectFindings(test, result, "laterSpread")
			expectSpans(test, source, result, "...Second")
		})
	}
	test.Run("no settings", func(test *testing.T) {
		test.Parallel()
		result := runAdamic(test, SingleSpread, source)
		rule_testing.ExpectFindings(test, result, "laterSpread")
		expectSpans(test, source, result, "...Second")
	})
}

// withdrawnSentence is what a finding the trust would have spared adds, with guard off for the fixture's other file.
func withdrawnSentence(guard string) string {
	return " With exact consts trusted this spread would pass, and that trust needs " + guard + " on for every " +
		"linted file, but the settings turn it off for `" + rule_testing.GuardElsewhereFile +
		"` by the override for `" + rule_testing.GuardElsewhereFile + "` in `" + rule_testing.GuardSettingsFile + "`."
}

// laterSpreadText is the laterSpread message as the trust held renders it, for a spread that follows what.
func laterSpreadText(what string) string {
	return singleSpreadText.Render(map[string]string{"what": what}, singleSpreadTrust["laterSpread"][false])
}

// TestSingleSpreadSaysWhenItsTrustIsWithdrawn: #pcdwwnr. A spread the trust would spare, reported because a guard is
// off for another file, names that guard, the file and the override, the first guard of the two when both are off.
// Every other finding reads as it does with the trust held, whether the trust is withdrawn or not.
func TestSingleSpreadSaysWhenItsTrustIsWithdrawn(test *testing.T) {
	test.Parallel()
	const declarations = spreadBase + "declare const other: { y: number };\n" +
		"declare const value: { a?: number; y: number };\nconst Second = { b: 2 };\n"
	wideningOff := rule_testing.Guards{
		NoOptionalWidening.Name: rule_testing.GuardOnHereOffElsewhere,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
	}
	keyWriteOff := rule_testing.Guards{
		NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnHereOffElsewhere,
	}
	bothOff := rule_testing.Guards{
		NoOptionalWidening.Name: rule_testing.GuardOnHereOffElsewhere,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnHereOffElsewhere,
	}
	for name, fixture := range map[string]struct {
		source string
		guards rule_testing.Guards
		want   []string
	}{
		"an exact const's spread, no-optional-widening off": {
			`export const Both = { ...base, ...Second };`, wideningOff,
			[]string{laterSpreadText("another spread") + withdrawnSentence(NoOptionalWidening.Name)},
		},
		"an exact const's spread, no-hidden-key-write off": {
			`export const Both = { ...base, ...Second };`, keyWriteOff,
			[]string{laterSpreadText("another spread") + withdrawnSentence(NoHiddenKeyWrite.Name)},
		},
		"both off names the first": {
			`export const Both = { ...base, ...Second };`, bothOff,
			[]string{laterSpreadText("another spread") + withdrawnSentence(NoOptionalWidening.Name)},
		},
		// value declares a, so its spread passes either way, and only Second's needs the trust.
		"a spread after fields before an exact const": {
			`export const All = { a: 1, ...value, ...Second };`, wideningOff,
			[]string{laterSpreadText("a field") + withdrawnSentence(NoOptionalWidening.Name)},
		},
		"a spread the trust wouldn't spare, the trust withdrawn": {
			`export const Both = { ...base, ...other };`, wideningOff, []string{laterSpreadText("another spread")},
		},
		"a spread the trust wouldn't spare, the trust held": {
			`export const Both = { ...base, ...other };`, exactConstGuardsOn,
			[]string{laterSpreadText("another spread")},
		},
		// Only ...other is reported with the trust held, and it reads the same either way.
		"an exact const before a spread the trust wouldn't spare": {
			`export const All = { ...base, ...Second, ...other };`, wideningOff,
			[]string{
				laterSpreadText("another spread") + withdrawnSentence(NoOptionalWidening.Name),
				laterSpreadText("another spread"),
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runGuarded(test, map[string]string{"Case.ts": declarations + fixture.source}, fixture.guards)
			var got []string
			for _, diagnostic := range result.Diagnostics {
				got = append(got, diagnostic.Message.Description)
			}
			if !slices.Equal(got, fixture.want) {
				test.Errorf("the findings read\n%s\nwant\n%s", strings.Join(got, "\n"),
					strings.Join(fixture.want, "\n"))
			}
		})
	}
}

// TestSingleSpreadReportsASpreadOfAnInexactConst: with its guards on, each way a const falls short of exact, a
// writable member path, and an exact const after an inexact spread, which leaves the inexact one reported.
func TestSingleSpreadReportsASpreadOfAnInexactConst(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"an annotated const": {
			`const First: { a: number } = { a: 1 }; export const Both = { ...base, ...First };`, []string{"...First"},
		},
		"a let": {`let First = { a: 1 }; export const Both = { ...base, ...First };`, []string{"...First"}},
		"a var": {`var First = { a: 1 }; export const Both = { ...base, ...First };`, []string{"...First"}},
		"a computed key typed string": {
			`declare const key: string; const First = { [key]: 1 }; export const Both = { ...base, ...First };`,
			[]string{"...First"},
		},
		"a call": {
			`declare function make(): { a: number }; const First = make(); export const Both = { ...base, ...First };`,
			[]string{"...First"},
		},
		"an as to a type": {
			`const First = { a: 1 } as { a: number }; export const Both = { ...base, ...First };`, []string{"...First"},
		},
		"a setter": {
			`const First = { set a(value: number) {} }; export const Both = { ...base, ...First };`,
			[]string{"...First"},
		},
		"a proto field": {
			`const First = { __proto__: null, a: 1 }; export const Both = { ...base, ...First };`, []string{"...First"},
		},
		"a destructured name": {
			`const { inner } = { inner: { a: 1 } }; export const Both = { ...base, ...inner };`, []string{"...inner"},
		},
		// Spread after a field First's type doesn't declare, so only exactness could pass it, and it isn't exact.
		"a spread of a value inside": {
			`const First = { ...base, a: 1 }; export const Both = { b: 0, ...First };`, []string{"...First"},
		},
		"a writable member path": {
			`const First = { inner: { a: 1 } }; export const Both = { ...base, ...First.inner };`,
			[]string{"...First.inner"},
		},
		"an exact const after an inexact one": {
			`declare const other: { y: number }; const Second = { b: 2 }; export const All = { ...base, ...other, ...Second };`,
			[]string{"...other"},
		},
		"an inexact spread after an exact const": {
			`declare const other: { y: number }; const Second = { b: 2 }; export const All = { ...Second, ...other };`,
			[]string{"...other"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := spreadBase + fixture.source
			result := runGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn)
			rule_testing.ExpectFindings(test, result, repeated("laterSpread", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// TestSingleSpreadKeepsASpreadAfterFieldsBeforeAnExactConst: a trusted exact const after a spread after fields
// leaves that spread judged on its two conditions, and accepted: value declares `a`, and under
// exactOptionalPropertyTypes that is enough. A const that isn't exact there is a later spread of a value, judged in
// turn, and reported, since its type declares neither `a` nor value's `y`.
func TestSingleSpreadKeepsASpreadAfterFieldsBeforeAnExactConst(test *testing.T) {
	test.Parallel()
	const value = "declare const value: { a?: number; y: number };\n"
	test.Run("an exact const", func(test *testing.T) {
		test.Parallel()
		source := value + `const First = { b: 2 }; export const All = { a: 1, ...value, ...First };`
		rule_testing.ExpectClean(test, runGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn))
	})
	test.Run("a const that isn't exact", func(test *testing.T) {
		test.Parallel()
		source := value + `const First: { b: number } = { b: 2 }; export const All = { a: 1, ...value, ...First };`
		result := runGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn)
		rule_testing.ExpectFindings(test, result, "laterSpread")
		expectSpans(test, source, result, "...First")
	})
}

// TestSingleSpreadEndsACycleOfConsts: consts spreading each other, or one spreading itself, are not exact, and
// judging them ends. tsc refuses both, and the rule still has to answer.
func TestSingleSpreadEndsACycleOfConsts(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"two consts": spreadBase + `const Left = { ...Right, a: 1 };
const Right = { ...Left, b: 2 };
export const Both = { ...base, ...Left };`,
		"one const": spreadBase + `const Left = { ...Left, a: 1 };
export const Both = { ...base, ...Left };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn)
			rule_testing.ExpectFindings(test, result, "laterSpread")
			expectSpans(test, source, result, "...Left")
		})
	}
}

// TestSingleSpreadStaysCleanOnAdamicsPrograms: program 9's `{ ...tree, left }` is the form Adamic allows.
func TestSingleSpreadStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, SingleSpread)
}
