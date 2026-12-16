package adamic

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// emailAddressModule is a brand's own module, written fresh: the brand over a primitive, and the one function that
// validates a string and then mints it.
const emailAddressModule = `
export type EmailAddressType = string & { readonly __emailAddress: undefined };
export function emailAddressFrom(text: string): EmailAddressType | undefined {
	return text.includes('@') ? (text as unknown as EmailAddressType) : undefined;
}
`

// emailAddressMint is emailAddressModule's one mint, the span the account names.
const emailAddressMint = "text as unknown as EmailAddressType"

// runAdamicIn runs one rule over the file named under, beside the other files, under Adamic's options.
func runAdamicIn[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	under string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, files, under, writeAdamicSupport(test))
}

// mintNote is the note BrandMinted records for the mint of brand at span, the first one in source.
func mintNote(test *testing.T, source string, span string, brand string) string {
	test.Helper()
	text := rule_testing.FixtureText(source)
	offset := strings.Index(text, span)
	if offset < 0 {
		test.Fatalf("the fixture has no %q", span)
	}
	line := strings.Count(text[:offset], "\n") + 1
	column := offset - strings.LastIndex(text[:offset], "\n")
	return rule.BrandMintedNotePrefix + brand + rule.BrandMintedPositionSeparator +
		strconv.Itoa(line) + ":" + strconv.Itoa(column)
}

// expectMintNotes asserts the mints a file's run named, exactly, and nothing else of the kind.
func expectMintNotes(test *testing.T, result rule_testing.Result, want ...string) {
	test.Helper()
	var got []string
	for key, count := range result.Notes {
		if strings.HasPrefix(key, rule.BrandMintedNotePrefix) {
			for range count {
				got = append(got, key)
			}
		}
	}
	slices.Sort(got)
	sortedWant := slices.Sorted(slices.Values(want))
	if !slices.Equal(got, sortedWant) {
		test.Errorf("the run named the mints %q, want %q", got, sortedWant)
	}
}

// TestBrandMintInItsOwnModuleIsAdmitted: a brand over a primitive, minted in the module that declares it, is no
// finding, and the run names the mint, its line and column, so a program can count its mints (#gvecn08).
func TestBrandMintInItsOwnModuleIsAdmitted(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		brand  string
	}{
		"a string's brand": {emailAddressModule, emailAddressMint, "EmailAddressType"},
		"a number's brand": {
			`export type CentsType = number & { readonly __cents: undefined };
export function centsFrom(count: number): CentsType { return count as unknown as CentsType; }`,
			"count as unknown as CentsType",
			"CentsType",
		},
		"an optional phantom member": {
			`type SlugType = string & { readonly __slug?: undefined };
export const slugOf = (text: string): SlugType => (text as unknown) as SlugType;`,
			"(text as unknown) as SlugType",
			"SlugType",
		},
		"a literal value": {
			`type ColorType = string & { readonly __color: undefined };
export const black = 'black' as unknown as ColorType;`,
			"'black' as unknown as ColorType",
			"ColorType",
		},
		"a phantom interface intersected": {
			`interface EmailAddressBrand { readonly __emailAddress: undefined }
type EmailAddressType = string & EmailAddressBrand;
export const emailAddressOf = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
			"EmailAddressType",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoUncheckedCast, fixture.source)
			rule_testing.ExpectClean(test, result)
			expectMintNotes(test, result, mintNote(test, fixture.source, fixture.span, fixture.brand))
		})
	}
}

// TestBrandMintInItsOwnModuleIsAdmittedOnTsc: a mint checks nothing on Adamic or on tsc, so the option that reports
// every union downcast under tsc leaves the mint admitted and named.
func TestBrandMintInItsOwnModuleIsAdmittedOnTsc(test *testing.T) {
	test.Parallel()
	result := runAdamicWithOptions(test, NoUncheckedCast, emailAddressModule, noRuntimeChecks)
	rule_testing.ExpectClean(test, result)
	expectMintNotes(test, result, mintNote(test, emailAddressModule, emailAddressMint, "EmailAddressType"))
}

// TestBrandMintOutsideItsModuleIsRefused: the same mint in another file is a forgery, refused naming the module
// that may mint the brand, and the brand's own module keeps its one mint.
func TestBrandMintOutsideItsModuleIsRefused(test *testing.T) {
	test.Parallel()
	forger := `import type { EmailAddressType } from './EmailAddress.ts';
export const forged = 'someone' as unknown as EmailAddressType;`
	files := map[string]string{"EmailAddress.ts": emailAddressModule, "Case.ts": forger}

	result := runAdamicIn(test, NoUncheckedCast, files, "Case.ts")
	rule_testing.ExpectFindings(test, result, "brandMintOutsideItsModule")
	expectSpans(test, forger, result, "'someone' as unknown as EmailAddressType")
	expectMintNotes(test, result)
	if len(result.Diagnostics) == 1 {
		description := result.Diagnostics[0].Message.Description
		for _, wanted := range []string{
			"'\"someone\"' can't be minted as the brand 'EmailAddressType' here",
			"only in the module that declares it, ./EmailAddress.ts,",
		} {
			if !strings.Contains(description, wanted) {
				test.Errorf("message %q does not say %q", description, wanted)
			}
		}
	}

	own := runAdamicIn(test, NoUncheckedCast, files, "EmailAddress.ts")
	rule_testing.ExpectClean(test, own)
	expectMintNotes(test, own, mintNote(test, emailAddressModule, emailAddressMint, "EmailAddressType"))
}

// TestBrandDeclaredAcrossTwoModulesIsMintedInNeither: a brand whose alias and phantom members sit in two files has
// no one module, so its mint keeps the plain refusal in both.
func TestBrandDeclaredAcrossTwoModulesIsMintedInNeither(test *testing.T) {
	test.Parallel()
	brandFile := `export interface EmailAddressBrand { readonly __emailAddress: undefined }
export const emailAddressOf = (text: string): string & EmailAddressBrand =>
	text as unknown as string & EmailAddressBrand;`
	aliasFile := `import type { EmailAddressBrand } from './Brand.ts';
type EmailAddressType = string & EmailAddressBrand;
export const emailAddressFrom = (text: string): EmailAddressType => text as unknown as EmailAddressType;`
	files := map[string]string{"Brand.ts": brandFile, "Case.ts": aliasFile}

	aliased := runAdamicIn(test, NoUncheckedCast, files, "Case.ts")
	rule_testing.ExpectFindings(test, aliased, "uncheckedCast")
	expectSpans(test, aliasFile, aliased, "text as unknown as EmailAddressType")
	expectMintNotes(test, aliased)

	// The phantom interface's own module mints the brand written with no alias, which it alone declares.
	inline := runAdamicIn(test, NoUncheckedCast, files, "Brand.ts")
	rule_testing.ExpectClean(test, inline)
	expectMintNotes(test, inline,
		mintNote(test, brandFile, "text as unknown as string & EmailAddressBrand", "string & EmailAddressBrand"))
}

// TestCastsThatAreNoBrandMintKeepTheirRefusal: everything of the form `as unknown as` that Adamic's predicate does
// not recognize as a mint over a primitive keeps the refusal, in the brand's own module too, and names no mint.
func TestCastsThatAreNoBrandMintKeepTheirRefusal(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a generic forger": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
const forge = <Target,>(text: string): Target => text as unknown as Target;
export const forged: EmailAddressType = forge<EmailAddressType>('someone');`,
			"text as unknown as Target",
		},
		"a generic forger constrained to the brand": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
export const forge = <Target extends EmailAddressType>(text: string): Target => text as unknown as Target;`,
			"text as unknown as Target",
		},
		"an object-base brand": {
			`interface Shape { readonly name: string }
interface TaggedShape extends Shape { readonly __tagged: undefined }
export const tag = (shape: Shape): TaggedShape => shape as unknown as TaggedShape;`,
			"shape as unknown as TaggedShape",
		},
		"a member typed with a literal": {
			`type EmailAddressType = string & { readonly __brand: 'EmailAddress' };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		// A name the checker's library declares on string, as `length`, reduces the intersection to never, so these
		// are names Node's strings have and the library leaves out, which only the inventory knows.
		"a member the primitive's prototype has": {
			`type EmailAddressType = string & { readonly __lookupGetter__: undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"an index the string has": {
			`type EmailAddressType = string & { readonly 0: undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"a method": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined; check(): undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"a getter": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined; get __checked(): undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"a call signature": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined; (): undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"an index entry": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined; readonly [key: string]: undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"a brand that adds nothing": {
			`type EmailAddressType = string & {};
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"an any inner value": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
export const mint = (raw: any): EmailAddressType => raw as unknown as EmailAddressType;`,
			"raw as unknown as EmailAddressType",
		},
		"an unknown inner value": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
export const mint = (raw: unknown): EmailAddressType => raw as unknown as EmailAddressType;`,
			"raw as unknown as EmailAddressType",
		},
		"an inner value the base does not hold": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
export const mint = (count: number): EmailAddressType => count as unknown as EmailAddressType;`,
			"count as unknown as EmailAddressType",
		},
		"a symbol-keyed brand": {
			`const emailAddressKey: unique symbol = Symbol('emailAddress');
type EmailAddressType = string & { readonly [emailAddressKey]: undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"no hop to unknown": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
export const mint = (text: string): EmailAddressType => text as EmailAddressType;`,
			"text as EmailAddressType",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoUncheckedCast, fixture.source)
			rule_testing.ExpectFindings(test, result, "uncheckedCast")
			expectSpans(test, fixture.source, result, fixture.span)
			expectMintNotes(test, result)
		})
	}
}
