package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// localeMap is a view written as Next's alternate-language map is, one mapped type over locale codes: optional keys
// for the named codes and an index signature over every hyphenated lowercase-led key. LocaleMap's keys hold a T;
// UndefinableLocaleMap's hold `T | undefined`, as Next's Languages declares them.
const localeMap = "type LocaleCode = 'en' | 'fr' | 'x-default' | `${Lowercase<string>}-${string}`;\n" +
	"type LocaleMap<T> = { [code in LocaleCode]?: T };\n" +
	"type UndefinableLocaleMap<T> = { [code in LocaleCode]?: T | undefined };\n"

// TestNoOptionalWideningSkipsAKeyTheSourceIndexTypes: a source whose own index signature applies to a missing
// optional key's name and types it as the key does, both ways for a writable key and the value into the key for a
// readonly one, holds nothing under that key that the view misdescribes or that a write through it breaks
// (#wpgc9jy, as Adamic ruled).
func TestNoOptionalWideningSkipsAKeyTheSourceIndexTypes(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a string record seen as a locale map whose keys hold no undefined": localeMap +
			`const alternates: Record<string, string> = {}; export const languages: LocaleMap<string> = alternates;`,
		"a template index that covers the key": "declare const tagged: { id: string; [key: `en-${string}`]: string };" +
			" export const view: { id: string; 'en-US'?: string } = tagged;",
		"a readonly key over a narrower index value": `declare const named: { id: string; [key: string]: 'a' | 'b' };` +
			` export const view: { id: string; readonly label?: string } = named;`,
		// An array holds no `any` for the default library's `thisArg?: any` on its methods.
		"an array key over a matching index": `declare const named: Record<string, string[]>;` +
			` export const view: { x?: string[] } = named;`,
		// A recursive generic with no `any` is walked once per type, so the walk ends and answers no.
		"a recursive generic key with no any": `interface Tree<T> { children: Tree<T>[]; v: T }` +
			` declare const named: Record<string, Tree<string>>; export const view: { x?: Tree<string> } = named;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}
}

// TestNoOptionalWideningJudgesAKeyNoSourceIndexTypes: a source with no index signature for the key's name, one whose
// signature is the target's alone, one whose value type the key does not accept, a writable key wider than the
// value type, and a readonly signature seen through a writable key, each still reported.
func TestNoOptionalWideningJudgesAKeyNoSourceIndexTypes(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		// Next's own shape: a write of `undefined` through the writable key stores what the string index never holds.
		"a string record seen as a locale map whose keys hold undefined": {
			localeMap + `const alternates: Record<string, string> = {}; ` +
				`export const languages: UndefinableLocaleMap<string> = alternates;`,
			"alternates",
		},
		"a writable key wider than the index value": {
			`declare const named: { id: string; [key: string]: 'a' | 'b' }; ` +
				`export const view: { id: string; label?: string } = named;`,
			"named",
		},
		"a string or boolean record seen with a boolean key": {
			`declare const flags: Record<string, string | boolean>; export const view: { strict?: boolean } = flags;`,
			"flags",
		},
		"a readonly index seen through a writable key": {
			`declare const frozen: { id: string; readonly [key: string]: string }; ` +
				`export const view: { id: string; label?: string } = frozen;`,
			"frozen",
		},
		"a number record against a string key": {
			`declare const counts: Record<string, number>; export const view: { label?: string } = counts;`,
			"counts",
		},
		"a source with no index signature": {
			`declare const narrow: { id: string }; export const view: { id: string; label?: string } = narrow;`,
			"narrow",
		},
		"a template index that doesn't cover the key's name": {
			"declare const numbered: { id: string; [key: `${number}`]: string }; " +
				"export const view: { id: string; 'en-US'?: string } = numbered;",
			"numbered",
		},
		"a source index of unknown against a string key": {
			`declare const loose: { id: string; [key: string]: unknown }; ` +
				`export const view: { id: string; label?: string } = loose;`,
			"loose",
		},
		"an index the target declares and the source does not": {
			`declare const narrow: { id: string }; ` +
				`export const view: { id: string; label?: string; [key: string]: string | undefined } = narrow;`,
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

// TestNoOptionalWideningRefusesAKeyTypedAnyOverASourceIndex: a key that is or holds `any` is never typed by a source's
// index signature, as ruled on #wpgc9jy. `any` passes both directions vacuously, so through a writable key `view.x = 5`
// stores a number under a string index, and a readonly key stays on #1144's line. Each is reported, as is a source with
// no index signature.
func TestNoOptionalWideningRefusesAKeyTypedAnyOverASourceIndex(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a writable key typed any":                 `declare const named: Record<string, string>; export const view: { x?: any } = named;`,
		"a readonly key typed any":                 `declare const named: Record<string, string>; export const view: { readonly x?: any } = named;`,
		"a source with no index signature":         `declare const named: { id: string }; export const view: { id: string; x?: any } = named;`,
		"a key holding any in an array":            `declare const named: Record<string, string[]>; export const view: { x?: any[] } = named;`,
		"a key holding any in a property":          `declare const named: Record<string, { a: string }>; export const view: { x?: { a: any } } = named;`,
		"a key holding any in a function's return": `declare const named: Record<string, () => string>; export const view: { x?: () => any } = named;`,
		// A generic interface of the program's own hides `any` behind its own members, not its type arguments.
		"a key holding any in a generic interface's property": `interface Holder<T> { a: any; v: T }` +
			` declare const named: Record<string, Holder<string>>; export const view: { x?: Holder<string> } = named;`,
		"a key holding any in a generic interface's method": `interface Holder<T> { get(): any; v: T }` +
			` declare const named: Record<string, Holder<string>>; export const view: { x?: Holder<string> } = named;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, source)
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, source, result, "named")
		})
	}
}

// TestNoOptionalWideningNotesEachSiteASourceIndexAdmits: a site left clean only because the source's index signature
// typed a missing key records SourceIndexNote once, so a census can list it, and a site reported anyway, or clean for
// another reason, records none.
func TestNoOptionalWideningNotesEachSiteASourceIndexAdmits(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		notes  int
	}{
		"two admitted sites": {
			localeMap + `const alternates: Record<string, string> = {}; ` +
				`export const languages: LocaleMap<string> = alternates; export const again: LocaleMap<string> = alternates;`,
			2,
		},
		"a site still reported": {
			`declare const named: { id: string; [key: string]: 'a' | 'b' }; ` +
				`export const view: { id: string; label?: string } = named;`,
			0,
		},
		"a site clean with no key missing": {
			`declare const point: { id: string; label?: string }; export const view: { id: string; label?: string } = point;`,
			0,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			if got := result.Notes[SourceIndexNote]; got != fixture.notes {
				test.Errorf("%d notes of %q, want %d", got, SourceIndexNote, fixture.notes)
			}
		})
	}
}

// TestNoOptionalWideningKeepsTheExactSourceRulesBesideASourceIndex: an exact const has no index signature of its own,
// so a writable key it lacks is reported as before, whatever index signature the target declares (#1144).
func TestNoOptionalWideningKeepsTheExactSourceRulesBesideASourceIndex(test *testing.T) {
	test.Parallel()
	source := `const point = { id: 'a' }; ` +
		`export const view: { id: string; label?: string; [key: string]: string | undefined } = point;`
	result := runAdamic(test, NoOptionalWidening, source)
	rule_testing.ExpectFindings(test, result, "exactWidening")
	expectSpans(test, source, result, "point")
}
