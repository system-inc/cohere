package adamic

import (
	"os"
	"path/filepath"
	"testing"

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
		"after a spread literal": {
			declarations + `const merged = { ...(Math.random() > 0.5 ? { y: 1 } : {}), ...b };`,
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

// looseConfiguration is a project as api and Base write theirs: strict and with JSX, but without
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

// TestSingleSpreadStillRefusesTwoSpreads: a second spread of a value is the original hole whatever the
// slot, so `{ ...a, x: 1, ...b }` and two spreads after fields stay reported.
func TestSingleSpreadStillRefusesTwoSpreads(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"a spread, a field, a spread": {
			`const style: CSSProperties = { ...padded, margin: '0', ...properties.style };`,
			[]string{"...properties.style"},
		},
		"fields, then two spreads": {
			`const style: CSSProperties = { margin: '0', ...properties.style, ...padded };`,
			[]string{"...padded", "...properties.style"},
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

// TestSingleSpreadStaysCleanOnAdamicsPrograms: program 9's `{ ...tree, left }` is the form Adamic allows.
func TestSingleSpreadStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, SingleSpread)
}
