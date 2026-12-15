package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// localeMap is a view written as Next's alternate-language map is: optional locale keys and an index signature over
// every hyphenated lowercase-led key, each holding a T.
const localeMap = "type LocaleMap<T> = {\n\t'en-US'?: T;\n\t'fr-FR'?: T;\n} & " +
	"{ [key: `${Lowercase<string>}-${string}`]: T };\n"

// TestNoOptionalWideningSkipsAKeyTheSourceIndexTypes: a source whose own index signature applies to a missing
// optional key's name, with a value type the key accepts, holds nothing under that key that the view misdescribes
// (#wpgc9jy).
func TestNoOptionalWideningSkipsAKeyTheSourceIndexTypes(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a string record seen as the locale map": localeMap +
			`const alternates: Record<string, string> = {}; export const languages: LocaleMap<string> = alternates;`,
		"a template index that covers the key": "declare const tagged: { id: string; [key: `en-${string}`]: string };" +
			" export const view: { id: string; 'en-US'?: string } = tagged;",
		"an index value narrower than the key": `declare const named: { id: string; [key: string]: 'a' | 'b' }; ` +
			`export const view: { id: string; label?: string } = named;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}
}

// TestNoOptionalWideningJudgesAKeyNoSourceIndexTypes: a source with no index signature for the key's name, one whose
// signature is the target's alone, and one whose value type the key does not accept, each still reported.
func TestNoOptionalWideningJudgesAKeyNoSourceIndexTypes(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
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
