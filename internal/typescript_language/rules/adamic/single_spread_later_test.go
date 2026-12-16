package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// styles declares the two style values the rows merge, each typed as the all-optional record, and the shapes that
// fall short of it: a framed style whose margin is required, as two ways of saying so, and a record of strings.
const styles = `declare const defaultStyle: CSSProperties;
declare const callerStyle: CSSProperties;
interface Framed { margin: string; padding?: string }
interface Spaced { margin: string | undefined; padding?: string }
declare const framedDefault: Framed;
declare const spacedDefault: Spaced;
declare const named: Record<string, string>;
`

// TestSingleSpreadAcceptsALaterSpreadDeclaringWhatCameBefore: Adamic.md#shapes.single-spread for a later spread
// (#wp47bdd), without exactOptionalPropertyTypes. Each later spread's type declares every key written before it, by
// a field or by an earlier spread's type, and the literal is held only as a declared, non-generic type whose
// overwritten keys are optional.
func TestSingleSpreadAcceptsALaterSpreadDeclaringWhatCameBefore(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"two style records merged into an annotated const": `const style: CSSProperties = { ...defaultStyle, ...callerStyle };`,
		"the same merge returned as a declared type": `function merged(): CSSProperties {
	return { ...defaultStyle, ...callerStyle };
}`,
		"a spread, a field, a spread": `const style: CSSProperties = { ...padded, margin: '0', ...properties.style };`,
		"three spreads":               `const style: CSSProperties = { ...defaultStyle, ...callerStyle, ...properties.style };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runLoose(test, looseDeclarations+styles+source))
		})
	}
}

// TestSingleSpreadReportsALaterSpreadThatFallsShort: each condition unmet for a later spread of a value, each way.
func TestSingleSpreadReportsALaterSpreadThatFallsShort(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"a later spread lacking a key the earlier declares": {
			`const style: CSSProperties = { ...defaultStyle, ...padded };`, "laterSpread", "...padded",
		},
		"an overwritten key that's required": {
			`const framed: Spaced = { ...spacedDefault, ...callerStyle };`, "hiddenUndefined", "...callerStyle",
		},
		"an overwritten key that doesn't admit undefined": {
			`const framed: Framed = { ...framedDefault, ...callerStyle };`, "hiddenUndefined", "...callerStyle",
		},
		"a merged literal held as a type parameter": {
			`const kept = keep({ ...defaultStyle, ...callerStyle });`, "hiddenUndefined", "...callerStyle",
		},
		"a merged literal left untyped": {
			`const style = { ...defaultStyle, ...callerStyle };`, "hiddenUndefined", "...callerStyle",
		},
		"an earlier index signature the later type doesn't cover": {
			`const style: CSSProperties = { ...named, ...callerStyle };`, "laterSpread", "...callerStyle",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := looseDeclarations + styles + fixture.source
			result := runLoose(test, source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
		})
	}
}

// TestSingleSpreadJudgesALaterSpreadUnderExactOptionalPropertyTypes: condition 2(a), under Adamic's options, where
// condition 1 alone decides: two records merged with no slot at all, and an index signature covered by the later
// type's own, accepted; an index signature it doesn't cover, and a type parameter's keys, reported.
func TestSingleSpreadJudgesALaterSpreadUnderExactOptionalPropertyTypes(test *testing.T) {
	test.Parallel()
	const declarations = `interface Style { margin?: string; padding?: string }
declare const first: Style;
declare const second: Style;
declare const named: Record<string, string>;
declare const other: Record<string, string>;
`
	for name, source := range map[string]string{
		"two records, untyped":            declarations + `export const merged = { ...first, ...second };`,
		"an index covered by the later's": declarations + `export const merged = { ...named, ...other };`,
		// Each member of the earlier union writes its own keys, and the later type declares all of them.
		"an earlier union whose every member's keys the later declares": `declare const earlier: { x: number } | { y: string };
declare const later: { x?: number; y?: string };
export const merged = { ...earlier, ...later };`,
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
		"an index the later type doesn't cover": {
			declarations + `export const merged = { ...named, ...second };`,
			"...second",
		},
		// The earlier value may be the `{ y: string }` member, and the later one may hold a y its type hides, which
		// then overwrites it at another type: every member's keys are what the earlier spread writes, not the first's.
		"an earlier union member's key the later doesn't declare": {
			`declare const earlier: { x: number } | { y: string };
declare const later: { x?: number };
export const merged = { ...earlier, ...later };`,
			"...later",
		},
		"an earlier type parameter": {
			declarations + `export function merge<T extends Style>(earlier: T): Style {
	return { ...earlier, ...second };
}`,
			"...second",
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
