package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoOptionalWideningFiresWhereAnOptionalPropertyIsAdded: probe h05's second step, and its shapes.
func TestNoOptionalWideningFiresWhereAnOptionalPropertyIsAdded(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		// h05
		"a re-widened value": {
			`const full = { x: 1, y: 'surprise' }; const narrow: { x: number } = full; const wide: { x: number; y?: number } = narrow;`,
			"narrow",
		},
		"an argument": {
			`declare const narrow: { x: number }; function draw(point: { x: number; y?: number }): void {} draw(narrow);`,
			"narrow",
		},
		// t5 on #drbrp8c: Object.assign can hand a function any member, and width subtyping drops it.
		"a function's own member": {
			`declare const plain: (value: string) => string; const component: { (value: string): string; displayName?: string } = plain;`,
			"plain",
		},
		"a nested property": {
			`declare const narrow: { readonly at: { x: number } }; const wide: { readonly at: { x: number; y?: number } } = narrow;`,
			"narrow",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoOptionalWideningRefusesAWritableKeyOnAnExactSource: #m9vy9pw's amendment (a). An exact const, or a member path
// into one, may be seen only where every optional key it lacks is readonly, so no write through the view can give it a
// key its other names hide. A writable index signature is such a key, and a parameter is a site like any other.
func TestNoOptionalWideningRefusesAWritableKeyOnAnExactSource(test *testing.T) {
	test.Parallel()
	const first = "const First = { a: 1 };\n"
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"a writable optional key": {
			first + `const wide: { a: number; b?: string } = First;`, "exactWidening", "First",
		},
		"one writable key beside a readonly one": {
			first + `const wide: { a: number; readonly b?: string; c?: string } = First;`, "exactWidening", "First",
		},
		"an index signature": {
			first + `const record: Record<string, unknown> = First;`, "exactIndexWidening", "First",
		},
		"a number index signature": {
			first + `const record: { readonly a: number; [key: number]: unknown } = First;`, "exactIndexWidening", "First",
		},
		"a parameter": {
			first + `function draw(point: { a: number; b?: string }): void {} draw(First);`, "exactWidening", "First",
		},
		"an optional parameter": {
			first + `function draw(point?: { a: number; b?: string }): void {} draw(First);`, "exactWidening", "First",
		},
		"an as-const const": {
			`const First = { a: 1 } as const; const wide: { readonly a: number; b?: string } = First;`,
			"exactWidening", "First",
		},
		"a member path": {
			`const Schema = { types: { a: 1 } } as const; const wide: { readonly a: number; b?: string } = Schema.types;`,
			"exactWidening", "Schema.types",
		},
		"the former const literal alias": {
			`const point = { x: 1 }; const wide: { x: number; y?: number } = point;`, "exactWidening", "point",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoOptionalWideningRefusesAnImportedExactSourceSeenWritably: the source is judged exact in its own file, and
// the view's writable key is reported where it is taken.
func TestNoOptionalWideningRefusesAnImportedExactSourceSeenWritably(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"First.ts": `export const First = { a: 1 };`,
		"Case.ts":  "import { First } from './First.ts';\nexport const wide: { a: number; b?: string } = First;",
	}
	result := rule_testing.RunTypedFilesWithSetup(test, NoOptionalWidening, files, "Case.ts", writeAdamicSupport(test))
	rule_testing.ExpectFindings(test, result, "exactWidening")
	expectSpans(test, files["Case.ts"], result, "First")
}

// TestNoOptionalWideningLetsAnExactSourceBeSeenReadonly: a key the exact source lacks is truly absent, so a view that
// can only read it reads it absent.
func TestNoOptionalWideningLetsAnExactSourceBeSeenReadonly(test *testing.T) {
	test.Parallel()
	const first = "const First = { a: 1 };\n"
	for name, source := range map[string]string{
		"a readonly optional key":    first + `const view: { a: number; readonly b?: string } = First;`,
		"a readonly index signature": first + `const view: Readonly<Record<string, unknown>> = First;`,
		"a readonly parameter key": first +
			`function draw(point: { a: number; readonly b?: string }): void {} draw(First);`,
		"a readonly member path view": `const Schema = { types: { a: 1 } } as const;
const view: { readonly a: number; readonly b?: string } = Schema.types;`,
		"through parentheses": first + `const view: { a: number; readonly b?: string } = (First);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}
}

// TestNoOptionalWideningKeepsReportingAReadonlyKeyOnAnInexactSource: the readonly allowance is an exact source's alone.
// A value whose type has dropped a key may still hold it, and a readonly view reads that key as its own type.
func TestNoOptionalWideningKeepsReportingAReadonlyKeyOnAnInexactSource(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a declared value": {
			`declare const narrow: { x: number }; const wide: { x: number; readonly y?: number } = narrow;`, "narrow",
		},
		"an annotated const": {
			`const point: { x: number } = { x: 1 }; const wide: { x: number; readonly y?: number } = point;`, "point",
		},
		"a writable member of a const": {
			`const Schema = { types: { x: 1 } }; const wide: { x: number; readonly y?: number } = Schema.types;`,
			"Schema.types",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoOptionalWideningStaysCleanWhereTheKeysAreKnown: literals, and a source that declares the property.
func TestNoOptionalWideningStaysCleanWhereTheKeysAreKnown(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a fresh literal":           `const wide: { x: number; y?: number } = { x: 1 };`,
		"the property declared":     `declare const point: { x: number; y?: number }; const wide: { x: number; y?: number } = point;`,
		"a required-only target":    `declare const point: { x: number; y: number }; const flat: { x: number } = point;`,
		"an argument literal":       `function draw(point: { x: number; y?: number }): void {} draw({ x: 1 });`,
		"an optional tuple element": `declare const none: []; const some: [number?] = none;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}
}

// TestNoOptionalWideningStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestNoOptionalWideningStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoOptionalWidening)
}
