package adamic

import (
	"crypto/sha256"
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

// instantModule is a brand over bigint in its own module, the instant Adamic ruled brandable on #c16zyyt. Each
// refused bigint row is this module with one thing changed.
const instantModule = `
interface InstantBrandInterface { readonly instantBrand: undefined; }
export type InstantType = bigint & InstantBrandInterface;
export function instantOfNanoseconds(nanoseconds: bigint): InstantType {
	return nanoseconds as unknown as InstantType;
}
`

// instantMint is instantModule's one mint, the span the account names.
const instantMint = "nanoseconds as unknown as InstantType"

// instantModuleWith is instantModule with its phantom key, or its base, written as replacement.
func instantModuleWith(original string, replacement string) string {
	return strings.ReplaceAll(instantModule, original, replacement)
}

// runAdamicIn runs one rule over the file named under, beside the other files, under Adamic's options.
func runAdamicIn[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	under string,
) rule_testing.Result {
	test.Helper()
	expectSteadyParts(test, subject.Name, files, adamicConfiguration)
	expectKeptFindings(test, subject.Name, files, adamicConfiguration)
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
		"a bigint's brand": {instantModule, instantMint, "InstantType"},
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

// TestABigintBrandIsSealedToItsModuleAsAStringsIs: a bigint's brand minted in another file is a forgery, and its
// phantom key declared in a second module mints it in neither, each refused for the reason a string's brand is.
func TestABigintBrandIsSealedToItsModuleAsAStringsIs(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		forger      string
		span        string
		finding     string
		ownAdmitted bool
	}{
		"minted outside its module": {
			`import type { InstantType } from './Instant.ts';
export const forged = (nanoseconds: bigint): InstantType => nanoseconds as unknown as InstantType;`,
			instantMint,
			"brandMintOutsideItsModule",
			true,
		},
		"its phantom key declared in a second module": {
			`type ForgedType = bigint & { readonly instantBrand: undefined };
export const forged = (nanoseconds: bigint): ForgedType => nanoseconds as unknown as ForgedType;`,
			"nanoseconds as unknown as ForgedType",
			"brandKeyDeclaredInManyModules",
			false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Instant.ts": instantModule, "Case.ts": fixture.forger}

			forged := runAdamicIn(test, NoUncheckedCast, files, "Case.ts")
			rule_testing.ExpectFindings(test, forged, fixture.finding)
			expectSpans(test, fixture.forger, forged, fixture.span)
			expectMintNotes(test, forged)

			own := runAdamicIn(test, NoUncheckedCast, files, "Instant.ts")
			if fixture.ownAdmitted {
				rule_testing.ExpectClean(test, own)
				expectMintNotes(test, own, mintNote(test, instantModule, instantMint, "InstantType"))
				return
			}
			rule_testing.ExpectFindings(test, own, fixture.finding)
			expectSpans(test, instantModule, own, instantMint)
			expectMintNotes(test, own)
		})
	}
}

// TestAPhantomKeyTwoModulesDeclareIsMintedInNeither: a brand is structural, so a second module's own type with the
// same phantom key, named or inline, is a forgery of the first's brand. Each such mint is refused naming the key and
// every file that declares it, and the first module's own mint is refused too, failing closed (#gvecn08).
func TestAPhantomKeyTwoModulesDeclareIsMintedInNeither(test *testing.T) {
	test.Parallel()
	for name, forger := range map[string]string{
		"a named alias": `type ForgedType = string & { readonly __emailAddress: undefined };
export const forged = 'someone' as unknown as ForgedType;`,
		"an inline literal": `export const forged = 'someone' as unknown as string & { readonly __emailAddress: undefined };`,
		"a phantom interface": `interface ForgedBrand { readonly __emailAddress?: undefined }
export const forged = 'someone' as unknown as string & ForgedBrand;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"EmailAddress.ts": emailAddressModule, "Case.ts": forger}

			forged := runAdamicIn(test, NoUncheckedCast, files, "Case.ts")
			rule_testing.ExpectFindings(test, forged, "brandKeyDeclaredInManyModules")
			expectMintNotes(test, forged)
			expectDescriptionSays(test, forged,
				"its phantom key '__emailAddress' is declared as a brand member in more than one module, "+
					"./Case.ts, ./EmailAddress.ts,")

			own := runAdamicIn(test, NoUncheckedCast, files, "EmailAddress.ts")
			rule_testing.ExpectFindings(test, own, "brandKeyDeclaredInManyModules")
			expectSpans(test, emailAddressModule, own, emailAddressMint)
			expectMintNotes(test, own)
		})
	}
}

// TestTwoCopiesOfABrandsModuleMintItNowhere: a program holding two copies of the module that declares a key holds two
// mint sites, so every mint of the brand is refused until one copy goes, the consequence Adamic named on #gvecn08.
func TestTwoCopiesOfABrandsModuleMintItNowhere(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"EmailAddress.ts":          emailAddressModule,
		"vendored/EmailAddress.ts": emailAddressModule,
	}
	for _, under := range []string{"EmailAddress.ts", "vendored/EmailAddress.ts"} {
		result := runAdamicIn(test, NoUncheckedCast, files, under)
		rule_testing.ExpectFindings(test, result, "brandKeyDeclaredInManyModules")
		expectSpans(test, emailAddressModule, result, emailAddressMint)
		expectMintNotes(test, result)
	}
}

// TestAKeyOnlyItsOwnModuleDeclaresStaysMinted: another module that imports the brand, reads it and passes it on, and
// declares an unrelated phantom key of its own, leaves the owner's one mint admitted.
func TestAKeyOnlyItsOwnModuleDeclaresStaysMinted(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"EmailAddress.ts": emailAddressModule,
		"Case.ts": `import { emailAddressFrom, type EmailAddressType } from './EmailAddress.ts';
type SlugType = string & { readonly __slug: undefined };
export const slug = 'home' as unknown as SlugType;
export const address: EmailAddressType | undefined = emailAddressFrom('someone@example.com');`,
	}
	own := runAdamicIn(test, NoUncheckedCast, files, "EmailAddress.ts")
	rule_testing.ExpectClean(test, own)
	expectMintNotes(test, own, mintNote(test, emailAddressModule, emailAddressMint, "EmailAddressType"))
}

// TestTheFingerprintMovesWithEachDeclaringFile: the findings cache keys the rule on its fingerprint beside the file's
// import closure, and a forger the mint never imports is in no closure, so the fingerprint is what walks the mint
// again when a second file declares its key. An edit that declares no key leaves it, so the cache keeps its saving.
func TestTheFingerprintMovesWithEachDeclaringFile(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(files map[string]string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := NoUncheckedCast
		probe.Run = func(ruleContext rule.Context, given rule.Given[NoUncheckedCastOptions]) rule.Listeners {
			fingerprint = NoUncheckedCast.ProgramFingerprint(ruleContext.Program, given)
			return nil
		}
		runAdamicIn(test, probe, files, "EmailAddress.ts")
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	alone := fingerprintOf(map[string]string{"EmailAddress.ts": emailAddressModule})
	unrelated := fingerprintOf(map[string]string{
		"EmailAddress.ts": emailAddressModule,
		"Other.ts":        `export const other: { readonly label: string } = { label: 'other' };`,
	})
	if unrelated != alone {
		test.Error("a file declaring no phantom key moved the fingerprint, so the cache walks mints that can't change")
	}
	second := fingerprintOf(map[string]string{
		"EmailAddress.ts": emailAddressModule,
		"Other.ts":        `export type ForgedType = string & { readonly __emailAddress: undefined };`,
	})
	if second == alone {
		test.Error("a second file declaring the key held the fingerprint, so the mint's admission would replay")
	}
	moved := fingerprintOf(map[string]string{
		"EmailAddress.ts": emailAddressModule,
		"Moved.ts":        `export type ForgedType = string & { readonly __emailAddress: undefined };`,
	})
	if moved == second {
		test.Error("the declaring file was renamed and the fingerprint held, so a refusal naming it would replay")
	}
}

// expectDescriptionSays asserts the one finding's message holds wanted.
func expectDescriptionSays(test *testing.T, result rule_testing.Result, wanted string) {
	test.Helper()
	if len(result.Diagnostics) != 1 {
		return
	}
	if description := result.Diagnostics[0].Message.Description; !strings.Contains(description, wanted) {
		test.Errorf("message %q does not say %q", description, wanted)
	}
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
		// The key index reads a member's type as it is written, so a member typed undefined through an alias, or
		// keyed by a computed name, is one the index can't see, and no mint.
		"a member typed through an alias": {
			`type NothingType = undefined;
type EmailAddressType = string & { readonly __emailAddress: NothingType };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"a computed key": {
			`type EmailAddressType = string & { readonly ['__emailAddress']: undefined };
export const mint = (text: string): EmailAddressType => text as unknown as EmailAddressType;`,
			"text as unknown as EmailAddressType",
		},
		"no hop to unknown": {
			`type EmailAddressType = string & { readonly __emailAddress: undefined };
export const mint = (text: string): EmailAddressType => text as EmailAddressType;`,
			"text as EmailAddressType",
		},
		// A bigint's brand is minted (#c16zyyt), so these are instantModule with only its phantom key renamed to a
		// name every bigint has, Object.prototype's, or with only its base made a symbol, which isn't brandable.
		"a bigint's brand member named toString": {instantModuleWith("instantBrand", "toString"), instantMint},
		"a bigint's brand member named valueOf":  {instantModuleWith("instantBrand", "valueOf"), instantMint},
		"a bigint's brand member named toLocaleString": {
			instantModuleWith("instantBrand", "toLocaleString"),
			instantMint,
		},
		"a symbol's brand": {instantModuleWith("bigint", "symbol"), instantMint},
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
