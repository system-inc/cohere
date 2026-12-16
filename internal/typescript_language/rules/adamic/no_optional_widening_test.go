package adamic

import (
	"strings"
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
			first + `const record: { readonly a: number; [key: number]: unknown } = First;`,
			"exactIndexWidening", "First",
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

// TestNoOptionalWideningLetsAnExactSourceReachALibraryFunctionThatOnlyReads: amended ruling (a) on #m9vy9pw. A
// listed default-library function's parameter is a readonly view, one row per entry.
func TestNoOptionalWideningLetsAnExactSourceReachALibraryFunctionThatOnlyReads(test *testing.T) {
	test.Parallel()
	const first = "const First = { a: 1 };\n"
	for name, source := range map[string]string{
		"Object.values over an enum-like const": `const StatusKind = { Open: 'Open', Closed: 'Closed' } as const;
export const statuses = Object.values(StatusKind);`,
		"Object.entries":             first + `export const pairs = Object.entries(First);`,
		"Object.keys":                first + `export const keys = Object.keys(First);`,
		"Object.getOwnPropertyNames": first + `export const names = Object.getOwnPropertyNames(First);`,
		"JSON.stringify":             first + `export const text = JSON.stringify(First);`,
		// tsc refuses this call, since no exact value is iterable; the row holds the entry silent all the same.
		"Object.fromEntries":   first + `export const copy = Object.fromEntries(First);`,
		"Object.values by key": first + `export const values = Object['values'](First);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}

	test.Run("WebAssembly.instantiate's import object", func(test *testing.T) {
		test.Parallel()
		source := `declare const bytes: ArrayBuffer;
const Imports = { environment: { base: 0 } };
export const instance = WebAssembly.instantiate(bytes, Imports);`
		rule_testing.ExpectClean(test, runAdamicWithDom(test, NoOptionalWidening, source))
	})
}

// TestNoOptionalWideningRefusesAnExactSourceToAFunctionOffTheList: the readonly view is the listed library
// functions' alone, resolved to lib's own declaration, so a program's own function, one named like an entry, and a
// library function that writes are each a writable view.
func TestNoOptionalWideningRefusesAnExactSourceToAFunctionOffTheList(test *testing.T) {
	test.Parallel()
	const statusKind = "const StatusKind = { Open: 'Open', Closed: 'Closed' } as const;\n"
	for name, source := range map[string]string{
		"a program function with a writable parameter": statusKind +
			`function collect(record: { [s: string]: string }): string[] { return []; } collect(StatusKind);`,
		"Object.assign": statusKind +
			`Object.assign<{ [s: string]: string }, { Other: string }>(StatusKind, { Other: 'Other' });`,
		"a local function named values": statusKind +
			`function values(record: { [s: string]: string }): string[] { return []; } values(StatusKind);`,
		"a program object's method named values": statusKind +
			`declare const shelf: { values(record: { [s: string]: string }): string[] }; shelf.values(StatusKind);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, source)
			rule_testing.ExpectFindings(test, result, "exactIndexWidening")
			expectSpans(test, source, result, "StatusKind")
		})
	}
}

// TestNoOptionalWideningKeepsReportingAReadonlyKeyOnAnInexactSource:the readonly allowance is an exact source's alone.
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
		// The readonly rule holds at an exact source's top alone. Its writable `inner` can be swapped through
		// the view for a value that hides `y`, which the readonly view then reads as a number.
		"a readonly key under an exact source's writable member": {
			`const First = { inner: { x: 1 } }; const wide: { inner: { x: number; readonly y?: number } } = First;`,
			"First",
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

// TestNoOptionalWideningSkipsAKeyTypedUnknownOnAnInexactSource: #835xbe4 part A. Every value is an `unknown`, so a
// missing key typed exactly that reads whatever a source hides truly.
func TestNoOptionalWideningSkipsAKeyTypedUnknownOnAnInexactSource(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// phi_api's repro on #835xbe4.
		"a plain object seen with an unknown key": `interface EntryInterface { url?: unknown; }
export function readUrl(entry: object): unknown {
	const view: EntryInterface = entry;
	return view.url;
}`,
		"a nested key": `declare const narrow: { readonly at: { x: number } };
const wide: { readonly at: { x: number; url?: unknown } } = narrow;`,
		"an argument": `declare const narrow: { x: number }; function draw(point: { x: number; url?: unknown }): void {} draw(narrow);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}
}

// TestNoOptionalWideningKeepsUnknownUnderTheReadonlyRuleOnAnExactSource: Adamic's composition on #835xbe4. A write
// through an `unknown` view of an exact value gives it a key that a readonly view, which (a) admits, reads as its own
// type. So the second line is reported and the fourth, the readonly view, is not.
func TestNoOptionalWideningKeepsUnknownUnderTheReadonlyRuleOnAnExactSource(test *testing.T) {
	test.Parallel()
	test.Run("Adamic's four lines", func(test *testing.T) {
		test.Parallel()
		source := `const First = { a: 1 };
const loose: { a: number; url?: unknown } = First;
loose.url = 5;
const strict: { a: number; readonly url?: string } = First;
strict.url;`
		result := runAdamic(test, NoOptionalWidening, source)
		rule_testing.ExpectFindings(test, result, "exactWidening")
		text := rule_testing.FixtureText(source)
		for _, diagnostic := range result.Diagnostics {
			if line := strings.Count(text[:diagnostic.Range.Pos()], "\n") + 1; line != 2 {
				test.Errorf("the finding is on line %d, want line 2, the `unknown` view", line)
			}
		}
	})

	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"a member path": {
			`const Schema = { types: { a: 1 } } as const; const loose: { readonly a: number; url?: unknown } = Schema.types;`,
			"exactWidening", "Schema.types",
		},
		"a key inside an exact source": {
			`const First = { inner: { a: 1 } } as const;
const loose: { readonly inner: { readonly a: number; url?: unknown } } = First;`,
			"optionalWidening", "First",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}

	test.Run("a readonly unknown key", func(test *testing.T) {
		test.Parallel()
		source := `const First = { a: 1 }; const view: { a: number; readonly url?: unknown } = First;`
		rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
	})
}

// TestNoOptionalWideningReportsAKeyHoldingAny: Adamic's answer 2 on #835xbe4. A hidden value read as `any` flows
// unchecked wherever it is assigned, so `any` is not skipped as `unknown` is, React's `propTypes?: any` included.
func TestNoOptionalWideningReportsAKeyHoldingAny(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a component's propTypes": {
			`interface ComponentInterface { (): string; propTypes?: any; }
declare const section: () => string;
export const component: ComponentInterface = section;`,
			"section",
		},
		"a plain object": {`declare const entry: object; const view: { url?: any } = entry;`, "entry"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoOptionalWideningJudgesAnAsyncReturnAgainstTheAwaitedType: a return in an async function is judged as the sync
// form is, the returned value's awaited type against the awaited type of the annotation (#12qds7t), in every async
// form. A literal, the same type and an unannotated return stay silent.
func TestNoOptionalWideningJudgesAnAsyncReturnAgainstTheAwaitedType(test *testing.T) {
	test.Parallel()
	const narrow = "declare const narrow: { x: number };\n"
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"the sync form": {narrow + `function wide(): { x: number; y?: number } { return narrow; }`, "narrow"},
		"an async function": {
			narrow + `async function wide(): Promise<{ x: number; y?: number }> { return narrow; }`, "narrow",
		},
		"an async arrow": {
			narrow + `const wide = async (): Promise<{ x: number; y?: number }> => narrow;`, "narrow",
		},
		"an async method": {
			narrow + `class Store { async wide(): Promise<{ x: number; y?: number }> { return narrow; } }`, "narrow",
		},
		"a promise of the narrow value": {
			`declare const pending: Promise<{ x: number }>;
async function wide(): Promise<{ x: number; y?: number }> { return pending; }`,
			"pending",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
	for name, source := range map[string]string{
		"a literal":           `async function wide(): Promise<{ x: number; y?: number }> { return { x: 1 }; }`,
		"the same type":       narrow + `async function same(): Promise<{ x: number }> { return narrow; }`,
		"no annotated return": narrow + `async function wide() { return narrow; }`,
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
