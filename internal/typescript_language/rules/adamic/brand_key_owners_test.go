package adamic

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// formatIdentifierModule is the union of formats a ValidatedType may name, Junk among them for the stray alias.
const formatIdentifierModule = `
export type SchemaValidationIdentifierType =
	| 'EmailAddress'
	| 'IpAddress'
	| 'IpV4Address'
	| 'PhoneNumber'
	| 'E164PhoneNumber'
	| 'CountryCode'
	| 'Slug'
	| 'Region'
	| 'RegionCode'
	| 'RegionName'
	| 'Junk';
`

// formatValidatedModule is Nexus's Validated.ts once every format's maker has moved beside its type: the mapped alias,
// and one maker for Slug, a format no alias names.
const formatValidatedModule = `
import type { SchemaValidationIdentifierType } from './SchemaValidationIdentifier.ts';
export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
	readonly [Key in Validation]: undefined;
};
export function slugFrom(raw: string): ValidatedType<string, 'Slug'> | undefined {
	return raw.length > 0 ? (raw as unknown as ValidatedType<string, 'Slug'>) : undefined;
}
`

// The format modules, each a format's type with the one function that validates a string and then mints it.
const (
	emailAddressValidationModule = `
import type { ValidatedType } from './Validated.ts';
export type EmailAddressType = ValidatedType<string, 'EmailAddress'>;
export function emailAddressFrom(raw: string): EmailAddressType | undefined {
	return raw.includes('@') ? (raw as unknown as EmailAddressType) : undefined;
}
`
	ipAddressValidationModule = `
import type { ValidatedType } from './Validated.ts';
export type IpAddressType = ValidatedType<string, 'IpAddress'>;
export function ipAddressFrom(raw: string): IpAddressType | undefined {
	return raw.includes('.') ? (raw as unknown as IpAddressType) : undefined;
}
`
	// IPv4 is made from the value ipAddressFrom made, so its cast adds IpV4Address alone.
	ipV4AddressValidationModule = `
import type { ValidatedType } from './Validated.ts';
import { ipAddressFrom } from './IpAddressValidation.ts';
export type IpV4AddressType = ValidatedType<string, 'IpAddress' | 'IpV4Address'>;
export function ipV4AddressFrom(raw: string): IpV4AddressType | undefined {
	const ip = ipAddressFrom(raw);
	if (ip === undefined || ip.includes(':')) {
		return undefined;
	}
	return ip as unknown as IpV4AddressType;
}
`
	// Both phone formats in one module, as Nexus keeps them, so the nested one's cast from a string adds two keys it
	// owns.
	phoneNumberValidationModule = `
import type { ValidatedType } from './Validated.ts';
export type PhoneNumberType = ValidatedType<string, 'PhoneNumber'>;
export type E164PhoneNumberType = ValidatedType<string, 'PhoneNumber' | 'E164PhoneNumber'>;
export function phoneNumberFrom(raw: string): PhoneNumberType | undefined {
	return raw.length > 6 ? (raw as unknown as PhoneNumberType) : undefined;
}
export function e164PhoneNumberFrom(raw: string): E164PhoneNumberType | undefined {
	return raw.startsWith('+') ? (raw as unknown as E164PhoneNumberType) : undefined;
}
`
	// The country code names ValidatedType through a barrel that re-exports it.
	schemaBarrelModule = `
export type { ValidatedType } from './Validated.ts';
`
	countryCodeValidationModule = `
import type { ValidatedType } from './Schema.ts';
export type CountryCodeType = ValidatedType<string, 'CountryCode'>;
export function countryCodeFrom(raw: string): CountryCodeType | undefined {
	return raw.length === 2 ? (raw as unknown as CountryCodeType) : undefined;
}
`
)

// The mints of the format modules, as spans and the brands the account names them by.
const (
	formatEmailMint    = "raw as unknown as EmailAddressType"
	ipAddressMint      = "raw as unknown as IpAddressType"
	ipV4AddressMint    = "ip as unknown as IpV4AddressType"
	slugMint           = "raw as unknown as ValidatedType<string, 'Slug'>"
	phoneNumberMint    = "raw as unknown as PhoneNumberType"
	e164PhoneMint      = "raw as unknown as E164PhoneNumberType"
	countryCodeMint    = "raw as unknown as CountryCodeType"
	ipV4AddressFromRaw = "raw as unknown as IpV4AddressType"
)

// formatFiles is the program of every format module beside its type, with others written over or beside them.
func formatFiles(others map[string]string) map[string]string {
	files := map[string]string{
		"SchemaValidationIdentifier.ts": formatIdentifierModule,
		"Validated.ts":                  formatValidatedModule,
		"Schema.ts":                     schemaBarrelModule,
		"EmailAddressValidation.ts":     emailAddressValidationModule,
		"IpAddressValidation.ts":        ipAddressValidationModule,
		"IpV4AddressValidation.ts":      ipV4AddressValidationModule,
		"PhoneNumberValidation.ts":      phoneNumberValidationModule,
		"CountryCodeValidation.ts":      countryCodeValidationModule,
	}
	for name, source := range others {
		files[name] = source
	}
	return files
}

// TestEachFormatIsMintedBesideItsType: each format's maker sits in the module exporting its type, and its mint is
// admitted there and named in the run's account (#9crvbxd). IPv4 is made from ipAddressFrom's value, adding the key
// its module owns; the phone module makes both phone formats; the country code names ValidatedType through a barrel;
// and Slug, a format no alias names, is still minted in Validated.ts.
func TestEachFormatIsMintedBesideItsType(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		file  string
		mints [][2]string
	}{
		"an email address": {
			"EmailAddressValidation.ts", [][2]string{{formatEmailMint, "EmailAddressType"}},
		},
		"an IP address": {
			"IpAddressValidation.ts", [][2]string{{ipAddressMint, "IpAddressType"}},
		},
		"IPv4 composed through ipAddressFrom": {
			"IpV4AddressValidation.ts", [][2]string{{ipV4AddressMint, "IpV4AddressType"}},
		},
		"both phone formats in one module": {"PhoneNumberValidation.ts", [][2]string{
			{phoneNumberMint, "PhoneNumberType"}, {e164PhoneMint, "E164PhoneNumberType"},
		}},
		"a country code through a barrel": {
			"CountryCodeValidation.ts", [][2]string{{countryCodeMint, "CountryCodeType"}},
		},
		"a format no alias names": {
			"Validated.ts", [][2]string{{slugMint, `ValidatedType<string, "Slug">`}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := formatFiles(nil)
			result := runAdamicIn(test, NoUncheckedCast, files, fixture.file)
			rule_testing.ExpectClean(test, result)
			var want []string
			for _, mint := range fixture.mints {
				want = append(want, mintNote(test, files[fixture.file], mint[0], mint[1]))
			}
			expectMintNotes(test, result, want...)
		})
	}
}

// TestAMintAddingAKeyItsModuleDoesNotOwnIsRefused: a cast mints only the keys it adds, and only in a module owning
// each. IPv4's module casting a plain string adds IpAddress, which IpAddressValidation.ts owns; a stray alias naming
// EmailAddress beside Junk owns Junk alone; Validated.ts no longer mints a key a format's type owns; and a format's
// type cast in another module adds a key that module doesn't own.
func TestAMintAddingAKeyItsModuleDoesNotOwnIsRefused(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		file   string
		source string
		span   string
		says   string
	}{
		"IPv4 cast from a plain string in its own module": {
			file: "IpV4AddressValidation.ts",
			source: ipV4AddressValidationModule + "export const forged = (raw: string) => " +
				ipV4AddressFromRaw + ";\n",
			span: ipV4AddressFromRaw,
			says: "adds the key 'IpAddress', which only ./IpAddressValidation.ts mints",
		},
		// The stray's module imports the email format's, so EmailAddressType, inside it, owns EmailAddress.
		"a stray alias naming another format's key": {
			file: "Stray.ts",
			source: `import type { ValidatedType } from './Validated.ts';
import type { EmailAddressType } from './EmailAddressValidation.ts';
export const emailLabel = (email: EmailAddressType): string => email;
export type StrayType = ValidatedType<string, 'EmailAddress' | 'Junk'>;
export const forged = (raw: string) => raw as unknown as StrayType;
`,
			span: "raw as unknown as StrayType",
			says: "adds the key 'EmailAddress', which only ./EmailAddressValidation.ts mints",
		},
		"the mapped alias's module minting an owned key": {
			file: "Validated.ts",
			source: formatValidatedModule + "export const emailAddressOf = (raw: string) => " +
				"raw as unknown as ValidatedType<string, 'EmailAddress'>;\n",
			span: "raw as unknown as ValidatedType<string, 'EmailAddress'>",
			says: "adds the key 'EmailAddress', which only ./EmailAddressValidation.ts mints",
		},
		"a format's type cast in another module": {
			file: "Case.ts",
			source: `import type { EmailAddressType } from './EmailAddressValidation.ts';
export const forged = (raw: string) => raw as unknown as EmailAddressType;
`,
			span: "raw as unknown as EmailAddressType",
			says: "adds the key 'EmailAddress', which only ./EmailAddressValidation.ts mints",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamicIn(test, NoUncheckedCast, formatFiles(map[string]string{fixture.file: fixture.source}),
				fixture.file)
			rule_testing.ExpectFindings(test, result, "brandKeyMintedOutsideItsOwner")
			expectSpans(test, fixture.source, result, fixture.span)
			expectNoMintAt(test, fixture.source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestAStrayAliasOwnsOnlyItsOwnKey: a stray alias whose module imports the email format owns Junk, which no smaller
// alias names, so it mints Junk in its module, and EmailAddressValidation.ts, inside it, still owns EmailAddress,
// reported nowhere.
func TestAStrayAliasOwnsOnlyItsOwnKey(test *testing.T) {
	test.Parallel()
	stray := `import type { ValidatedType } from './Validated.ts';
import type { EmailAddressType } from './EmailAddressValidation.ts';
export const emailLabel = (email: EmailAddressType): string => email;
export type StrayType = ValidatedType<string, 'EmailAddress' | 'Junk'>;
export const junkOf = (raw: string) => raw as unknown as ValidatedType<string, 'Junk'>;
`
	files := formatFiles(map[string]string{"Stray.ts": stray})
	own := runAdamicIn(test, NoUncheckedCast, files, "Stray.ts")
	rule_testing.ExpectClean(test, own)
	expectMintNotes(test, own,
		mintNote(test, stray, "raw as unknown as ValidatedType<string, 'Junk'>", `ValidatedType<string, "Junk">`))
	email := runAdamicIn(test, NoUncheckedCast, files, "EmailAddressValidation.ts")
	rule_testing.ExpectClean(test, email)
	expectMintNotes(test, email, mintNote(test, emailAddressValidationModule, formatEmailMint, "EmailAddressType"))
}

// TestAKeyTwoModulesOwnIsMintedInNeither: a second exported alias naming EmailAddress alone, in another module, makes
// two owners, so the key is minted in neither, and both aliases are reported, whether it is exported by its modifier
// or by an export list. Two such aliases in one module are one owner.
func TestAKeyTwoModulesOwnIsMintedInNeither(test *testing.T) {
	test.Parallel()
	for name, second := range map[string]string{
		"exported by its modifier": `import type { ValidatedType } from './Validated.ts';
export type MineType = ValidatedType<string, 'EmailAddress'>;
export const mine = (raw: string) => raw as unknown as MineType;
`,
		"exported by an export list": `import type { ValidatedType } from './Validated.ts';
type MineType = ValidatedType<string, 'EmailAddress'>;
export type { MineType };
export const mine = (raw: string) => raw as unknown as MineType;
`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := formatFiles(map[string]string{"Second.ts": second})
			own := runAdamicIn(test, NoUncheckedCast, files, "Second.ts")
			rule_testing.ExpectFindings(test, own, "brandTypeSharesItsKey", "brandKeyOwnedByManyModules")
			expectSpans(test, second, own, "MineType", "raw as unknown as MineType")
			expectMintNotes(test, own)

			email := runAdamicIn(test, NoUncheckedCast, files, "EmailAddressValidation.ts")
			rule_testing.ExpectFindings(test, email, "brandTypeSharesItsKey", "brandKeyOwnedByManyModules")
			expectSpans(test, emailAddressValidationModule, email, "EmailAddressType", formatEmailMint)
			expectMintNotes(test, email)
			for _, diagnostic := range email.Diagnostics {
				if !strings.Contains(diagnostic.Message.Description, "./EmailAddressValidation.ts, ./Second.ts") {
					test.Errorf("message %q does not name both owning modules", diagnostic.Message.Description)
				}
			}
		})
	}
	test.Run("two aliases in one module", func(test *testing.T) {
		test.Parallel()
		source := emailAddressValidationModule + "export type EmailType = ValidatedType<string, 'EmailAddress'>;\n"
		email := runAdamicIn(test, NoUncheckedCast,
			formatFiles(map[string]string{"EmailAddressValidation.ts": source}), "EmailAddressValidation.ts")
		rule_testing.ExpectClean(test, email)
		expectMintNotes(test, email, mintNote(test, source, formatEmailMint, "EmailAddressType"))
	})
}

// TestAStrayTheFormatDoesNotBuildOnTakesNoKey: a narrower alias takes a key from a larger one only when the larger
// one's module reaches the narrower one's by import. A narrower stray naming IpV4Address alone, importing the IPv4
// format or nothing, and a superset stray naming EmailAddress beside Junk in a module that never imports the email
// format, each leave the key two owners: both aliases are reported, and every cast adding it is refused, the real
// format's own maker among them, so the stray silences the format loudly and never forges it (#9crvbxd).
func TestAStrayTheFormatDoesNotBuildOnTakesNoKey(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		stray     string
		strayCast string
		key       string
		owner     string
		ownerType string
		ownerCast string
	}{
		"a narrower stray importing the larger format": {
			stray: `import type { ValidatedType } from './Validated.ts';
import type { IpAddressType } from './IpAddressValidation.ts';
import type { IpV4AddressType } from './IpV4AddressValidation.ts';
export type StrayType = ValidatedType<string, 'IpV4Address'>;
export const forged = (ip: IpAddressType) => ip as unknown as IpV4AddressType;
`,
			strayCast: "ip as unknown as IpV4AddressType",
			key:       "'IpV4Address'",
			owner:     "IpV4AddressValidation.ts",
			ownerType: "IpV4AddressType",
			ownerCast: ipV4AddressMint,
		},
		"a narrower stray importing nothing": {
			stray: `import type { ValidatedType } from './Validated.ts';
export type StrayType = ValidatedType<string, 'IpV4Address'>;
export const forged = (raw: string) => raw as unknown as StrayType;
`,
			strayCast: "raw as unknown as StrayType",
			key:       "'IpV4Address'",
			owner:     "IpV4AddressValidation.ts",
			ownerType: "IpV4AddressType",
			ownerCast: ipV4AddressMint,
		},
		"a superset stray not importing the format": {
			stray: `import type { ValidatedType } from './Validated.ts';
export type StrayType = ValidatedType<string, 'EmailAddress' | 'Junk'>;
export const forged = (raw: string) => raw as unknown as StrayType;
`,
			strayCast: "raw as unknown as StrayType",
			key:       "'EmailAddress'",
			owner:     "EmailAddressValidation.ts",
			ownerType: "EmailAddressType",
			ownerCast: formatEmailMint,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := formatFiles(map[string]string{"Stray.ts": fixture.stray})
			for file, sides := range map[string]struct{ source, alias, cast string }{
				"Stray.ts":    {fixture.stray, "StrayType", fixture.strayCast},
				fixture.owner: {files[fixture.owner], fixture.ownerType, fixture.ownerCast},
			} {
				result := runAdamicIn(test, NoUncheckedCast, files, file)
				rule_testing.ExpectFindings(test, result, "brandTypeSharesItsKey", "brandKeyOwnedByManyModules")
				expectSpans(test, sides.source, result, sides.alias, sides.cast)
				expectMintNotes(test, result)
				for _, diagnostic := range result.Diagnostics {
					if !strings.Contains(diagnostic.Message.Description, fixture.key) {
						test.Errorf("%s: message %q does not name the key %s", file, diagnostic.Message.Description,
							fixture.key)
					}
				}
			}
		})
	}
}

// TestASmallerAliasIsOneWhoseKeysLieInsideAnother: an alias owns a key unless another alias naming it has keys
// strictly inside its own. A format named only beside two others, Region in RegionType, and a stray naming Region
// beside Junk, with fewer keys but not inside RegionType's, both own Region, so it is minted in neither and both
// aliases are reported. Nested formats, each set inside the next, own only their newest key, each made from the value
// the one inside it made.
func TestASmallerAliasIsOneWhoseKeysLieInsideAnother(test *testing.T) {
	test.Parallel()
	test.Run("a stray with fewer keys not inside the owner's", func(test *testing.T) {
		test.Parallel()
		region := `import type { ValidatedType } from './Validated.ts';
export type RegionType = ValidatedType<string, 'Region' | 'RegionCode' | 'RegionName'>;
export const regionFrom = (raw: string) => raw as unknown as RegionType;
`
		stray := `import type { ValidatedType } from './Validated.ts';
export type StrayType = ValidatedType<string, 'Region' | 'Junk'>;
export const strayFrom = (raw: string) => raw as unknown as StrayType;
`
		files := formatFiles(map[string]string{"RegionValidation.ts": region, "Stray.ts": stray})
		for file, owner := range map[string]struct{ source, alias string }{
			"RegionValidation.ts": {region, "RegionType"},
			"Stray.ts":            {stray, "StrayType"},
		} {
			result := runAdamicIn(test, NoUncheckedCast, files, file)
			rule_testing.ExpectFindings(test, result, "brandTypeSharesItsKey", "brandKeyOwnedByManyModules")
			expectSpans(test, owner.source, result, owner.alias, "raw as unknown as "+owner.alias)
			expectMintNotes(test, result)
			for _, diagnostic := range result.Diagnostics {
				if !strings.Contains(diagnostic.Message.Description, "'Region'") {
					test.Errorf("%s: message %q does not name the key Region", file, diagnostic.Message.Description)
				}
			}
		}
	})
	test.Run("nested formats, each set inside the next", func(test *testing.T) {
		test.Parallel()
		sources := map[string]string{
			"RegionValidation.ts": `import type { ValidatedType } from './Validated.ts';
export type RegionType = ValidatedType<string, 'Region'>;
export const regionFrom = (raw: string): RegionType => raw as unknown as RegionType;
`,
			"RegionCodeValidation.ts": `import type { ValidatedType } from './Validated.ts';
import { regionFrom } from './RegionValidation.ts';
export type RegionCodeType = ValidatedType<string, 'Region' | 'RegionCode'>;
export const regionCodeFrom = (raw: string): RegionCodeType => {
	const region = regionFrom(raw);
	return region as unknown as RegionCodeType;
};
`,
			"RegionNameValidation.ts": `import type { ValidatedType } from './Validated.ts';
import { regionCodeFrom } from './RegionCodeValidation.ts';
export type RegionNameType = ValidatedType<string, 'Region' | 'RegionCode' | 'RegionName'>;
export const regionNameFrom = (raw: string): RegionNameType => {
	const code = regionCodeFrom(raw);
	return code as unknown as RegionNameType;
};
`,
		}
		mints := map[string][2]string{
			"RegionValidation.ts":     {"raw as unknown as RegionType", "RegionType"},
			"RegionCodeValidation.ts": {"region as unknown as RegionCodeType", "RegionCodeType"},
			"RegionNameValidation.ts": {"code as unknown as RegionNameType", "RegionNameType"},
		}
		files := formatFiles(sources)
		for file, mint := range mints {
			result := runAdamicIn(test, NoUncheckedCast, files, file)
			rule_testing.ExpectClean(test, result)
			expectMintNotes(test, result, mintNote(test, sources[file], mint[0], mint[1]))
		}
	})
}

// TestAnAliasThatOwnsNothingLeavesTheOwnerAlone: an alias owns a key only when it is exported, takes no type
// parameter, and its own reference resolves to the mapped alias, so an unexported alias, a generic one, and one naming
// another alias of ValidatedType all leave EmailAddressValidation.ts its mint, and are reported nowhere.
func TestAnAliasThatOwnsNothingLeavesTheOwnerAlone(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		others map[string]string
	}{
		"an unexported alias": {map[string]string{"Other.ts": `import type { ValidatedType } from './Validated.ts';
type MineType = ValidatedType<string, 'EmailAddress'>;
export const label = (mine: MineType): string => mine;
`}},
		"a generic alias": {map[string]string{"Other.ts": `import type { ValidatedType } from './Validated.ts';
export type MineType<Unused> = ValidatedType<string, 'EmailAddress'>;
`}},
		"an alias of another alias of ValidatedType": {map[string]string{
			"Wrap.ts": `import type { ValidatedType } from './Validated.ts';
import type { SchemaValidationIdentifierType } from './SchemaValidationIdentifier.ts';
export type WrapType<Base, Validation extends SchemaValidationIdentifierType> = ValidatedType<Base, Validation>;
`,
			"Other.ts": `import type { WrapType } from './Wrap.ts';
export type MineType = WrapType<string, 'EmailAddress'>;
`,
		}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := formatFiles(fixture.others)
			email := runAdamicIn(test, NoUncheckedCast, files, "EmailAddressValidation.ts")
			rule_testing.ExpectClean(test, email)
			expectMintNotes(test, email,
				mintNote(test, emailAddressValidationModule, formatEmailMint, "EmailAddressType"))
			other := runAdamicIn(test, NoUncheckedCast, files, "Other.ts")
			rule_testing.ExpectClean(test, other)
		})
	}
}

// TestACastAddingNoKeyMintsNothing: a cast whose source already carries every key of its target adds none, so it is
// admitted in any module and named no mint.
func TestACastAddingNoKeyMintsNothing(test *testing.T) {
	test.Parallel()
	source := `import type { IpAddressType } from './IpAddressValidation.ts';
import type { IpV4AddressType } from './IpV4AddressValidation.ts';
export const widened = (ip: IpV4AddressType) => ip as unknown as IpAddressType;
`
	result := runAdamicIn(test, NoUncheckedCast, formatFiles(map[string]string{"Case.ts": source}), "Case.ts")
	rule_testing.ExpectClean(test, result)
	expectMintNotes(test, result)
}

// TestTheFingerprintMovesWithABrandKeysOwners: which module owns a key is read from every alias that may own one, so a
// second owner in a file no mint imports moves the fingerprint, and so does an edit to a barrel between such an alias
// and the mapped alias, which changes what its reference resolves to with its own text unchanged, or an import between
// two owners' modules. An alias whose reference can't reach the mapped alias holds it.
func TestTheFingerprintMovesWithABrandKeysOwners(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(files map[string]string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := NoUncheckedCast
		probe.Run = func(ruleContext rule.Context, given rule.Given[NoUncheckedCastOptions]) rule.Listeners {
			fingerprint = NoUncheckedCast.ProgramFingerprint(ruleContext.Program, given)
			return nil
		}
		runAdamicIn(test, probe, files, "EmailAddressValidation.ts")
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	alone := fingerprintOf(formatFiles(nil))
	if fingerprintOf(formatFiles(map[string]string{
		"Second.ts": `import type { ValidatedType } from './Validated.ts';
export type MineType = ValidatedType<string, 'EmailAddress'>;
`,
	})) == alone {
		test.Error("a second owner of a key held the fingerprint, so the owner's mint would replay")
	}
	for name, unrelated := range map[string]string{
		"a global generic": "export type CountsType = Record<string, number>;\n",
		"an import that reaches no mapped alias": "import type { PairType } from './Pair.ts';\n" +
			"export type CountsType = PairType<string, number>;\n",
		"a reference taking fewer type arguments than ValidatedType": "import type { BoxType } from './Box.ts';\n" +
			"export type CountsType = BoxType<number>;\n",
	} {
		files := formatFiles(map[string]string{
			"Pair.ts": "export type PairType<Left, Right> = [Left, Right];\n",
			"Box.ts": "import type { ValidatedType } from './Validated.ts';\n" +
				"export type BoxType<Value> = { readonly value: Value; readonly slug: ValidatedType<string, 'Slug'> };\n",
		})
		before := fingerprintOf(files)
		files["Counts.ts"] = unrelated
		if fingerprintOf(files) != before {
			test.Errorf("%s, which can't name ValidatedType, moved the fingerprint", name)
		}
	}
	second := `import type { ValidatedType } from './Barrel.ts';
export type MineType = ValidatedType<string, 'EmailAddress'>;
`
	ownAlias := "export { slugFrom } from './Validated.ts';\n" +
		"export type ValidatedType<Base, Validation> = Base & { readonly validation?: Validation };\n"
	reExport := "export { slugFrom } from './Validated.ts';\nexport type { ValidatedType } from './Validated.ts';\n"
	if fingerprintOf(formatFiles(map[string]string{"Second.ts": second, "Barrel.ts": ownAlias})) ==
		fingerprintOf(formatFiles(map[string]string{"Second.ts": second, "Barrel.ts": reExport})) {
		test.Error("a barrel between an alias and ValidatedType was edited to re-export it, and the fingerprint held")
	}
	// Whether IPv4's module reaches IpAddressType's decides who owns IpAddress, so an import between the two owners'
	// modules moves the fingerprint when added or removed, written in IPv4's module or in a barrel between them.
	ipV4Through := func(from string) string {
		return strings.Replace(ipV4AddressValidationModule, "from './IpAddressValidation.ts'", "from '"+from+"'", 1)
	}
	reexport := "export { ipAddressFrom } from './IpAddressValidation.ts';\n"
	ownImplementation := "export const ipAddressFrom = (raw: string): string | undefined => raw;\n"
	for name, pair := range map[string][2]map[string]string{
		"an import written in the larger owner's module": {
			{"IpV4AddressValidation.ts": ipV4Through("./Mid.ts"), "Mid.ts": ownImplementation},
			{"IpV4AddressValidation.ts": ipV4Through("./IpAddressValidation.ts"), "Mid.ts": ownImplementation},
		},
		"a barrel between the two owners": {
			{"IpV4AddressValidation.ts": ipV4Through("./Mid.ts"), "Mid.ts": ownImplementation},
			{"IpV4AddressValidation.ts": ipV4Through("./Mid.ts"), "Mid.ts": reexport},
		},
	} {
		if fingerprintOf(formatFiles(pair[0])) == fingerprintOf(formatFiles(pair[1])) {
			test.Errorf("%s reached the smaller owner's module or stopped, and the fingerprint held", name)
		}
	}
	// A mapped alias a file declaring global types holds, or one its module names as a global with `export as
	// namespace`, is named with no import, so an owner naming it is in no import closure, and an `import name = ...`
	// binds a name the walk doesn't resolve, so its owner counts too.
	for name, fixture := range map[string]struct {
		declaring string
		source    string
		reference string
		imports   string
	}{
		"an import equals declaration": {
			declaring: "Validated.ts",
			source:    formatValidatedModule,
			reference: "Validated.ValidatedType",
			imports:   "import Validated = require('./Validated.ts');\n",
		},
		"a global declaration file": {
			declaring: "Globals.d.ts",
			source: "type GlobalValidatedType<Base, Validation extends 'EmailAddress' | 'Slug'> = Base & {\n" +
				"\treadonly [Key in Validation]: undefined;\n};\n",
			reference: "GlobalValidatedType",
		},
		"a module's export as namespace": {
			declaring: "Validated.ts",
			source:    formatValidatedModule + "export as namespace Nexus;\n",
			reference: "Nexus.ValidatedType",
		},
	} {
		ownerOf := func(key string) map[string]string {
			return formatFiles(map[string]string{
				fixture.declaring: fixture.source,
				"Owner.ts": fixture.imports + "export type MineType = " + fixture.reference + "<string, '" + key +
					"'>;\n",
			})
		}
		if fingerprintOf(ownerOf("EmailAddress")) == fingerprintOf(ownerOf("Slug")) {
			test.Errorf("an owner naming %s with no import changed its key, and the fingerprint held", name)
		}
	}
}
