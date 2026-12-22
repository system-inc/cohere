package adamic

import (
	"crypto/sha256"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// schemaValidationIdentifierModule is the union of formats a ValidatedType may name, in a module of its own as Nexus
// keeps it, so the alias's key constraint is read across an import.
const schemaValidationIdentifierModule = `
export type SchemaValidationIdentifierType = 'EmailAddress' | 'IpAddress' | 'IpV4Address';
`

// validatedModule is Nexus's mapped phantom brand in its own module, with one function per format that validates a
// string and then mints it.
const validatedModule = `
import type { SchemaValidationIdentifierType } from './SchemaValidationIdentifier.ts';
export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
	readonly [Key in Validation]: undefined;
};
export type EmailAddressType = ValidatedType<string, 'EmailAddress'>;
export function emailAddressFrom(raw: string): ValidatedType<string, 'EmailAddress'> | undefined {
	return raw.includes('@') ? (raw as unknown as ValidatedType<string, 'EmailAddress'>) : undefined;
}
export function ipAddressFrom(raw: string): ValidatedType<string, 'IpAddress'> | undefined {
	return raw.includes('.') ? (raw as unknown as ValidatedType<string, 'IpAddress'>) : undefined;
}
`

// The spans of validatedModule's two mints, and the brands the account names them by.
const (
	emailAddressValidatedMint  = "raw as unknown as ValidatedType<string, 'EmailAddress'>"
	ipAddressValidatedMint     = "raw as unknown as ValidatedType<string, 'IpAddress'>"
	emailAddressValidatedBrand = `ValidatedType<string, "EmailAddress">`
	ipAddressValidatedBrand    = `ValidatedType<string, "IpAddress">`
)

// validatedFiles is the program of validatedModule, written as validated, and its union's module, beside others.
func validatedFiles(validated string, others map[string]string) map[string]string {
	files := map[string]string{
		"SchemaValidationIdentifier.ts": schemaValidationIdentifierModule,
		"Validated.ts":                  validated,
	}
	for name, source := range others {
		files[name] = source
	}
	return files
}

// validatedModuleWith is validatedModule with original written as replacement, exactly once.
func validatedModuleWith(test *testing.T, original string, replacement string) string {
	test.Helper()
	if count := strings.Count(validatedModule, original); count != 1 {
		test.Fatalf("validatedModule holds %q %d times, want once", original, count)
	}
	return strings.Replace(validatedModule, original, replacement, 1)
}

// expectNoMintAt asserts no mint the run named sits at span, the first one in source.
func expectNoMintAt(test *testing.T, source string, result rule_testing.Result, span string) {
	test.Helper()
	text := rule_testing.FixtureText(source)
	offset := strings.Index(text, span)
	if offset < 0 {
		test.Fatalf("the fixture has no %q", span)
	}
	position := rule.BrandMintedPositionSeparator + strconv.Itoa(strings.Count(text[:offset], "\n")+1) + ":" +
		strconv.Itoa(offset-strings.LastIndex(text[:offset], "\n"))
	for key := range result.Notes {
		if strings.HasPrefix(key, rule.BrandMintedNotePrefix) && strings.HasSuffix(key, position) {
			test.Errorf("the run named the refused cast %q a mint: %q", span, key)
		}
	}
}

// TestAMappedBrandIsMintedInItsAliasesModule: a mapped phantom brand, Nexus's ValidatedType, is minted in the module
// that declares the alias, one function per format, and the run names each mint (#x4mtxmv).
func TestAMappedBrandIsMintedInItsAliasesModule(test *testing.T) {
	test.Parallel()
	nested := validatedModule + `export function ipV4AddressFrom(
	raw: string,
): ValidatedType<string, 'IpAddress' | 'IpV4Address'> {
	return raw as unknown as ValidatedType<string, 'IpAddress' | 'IpV4Address'>;
}
export const ipAddressOf = (address: ValidatedType<string, 'IpAddress' | 'IpV4Address'>) =>
	address as ValidatedType<string, 'IpAddress'>;
`
	instantiated := validatedModule +
		"export const emailAddressOf = (raw: string): EmailAddressType => raw as unknown as EmailAddressType;\n"
	for name, fixture := range map[string]struct {
		source string
		extra  []string
	}{
		"one mint per format": {validatedModule, nil},
		// The upcast after it is tsc's relation: the nested format is assignable to its parent, with no cast.
		"a nested format, assignable to its parent": {
			nested,
			[]string{"raw as unknown as ValidatedType<string, 'IpAddress' | 'IpV4Address'>",
				`ValidatedType<string, "IpAddress" | "IpV4Address">`},
		},
		"an instantiation alias": {
			instantiated,
			[]string{"raw as unknown as EmailAddressType", "EmailAddressType"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamicIn(test, NoUncheckedCast, validatedFiles(fixture.source, nil), "Validated.ts")
			rule_testing.ExpectClean(test, result)
			want := []string{
				mintNote(test, fixture.source, emailAddressValidatedMint, emailAddressValidatedBrand),
				mintNote(test, fixture.source, ipAddressValidatedMint, ipAddressValidatedBrand),
			}
			if fixture.extra != nil {
				want = append(want, mintNote(test, fixture.source, fixture.extra[0], fixture.extra[1]))
			}
			expectMintNotes(test, result, want...)
		})
	}
}

// TestCastsThatAreNoMintOfAMappedBrandKeepTheirRefusal: a cast is a mint of the mapped brand only when every phantom
// member of its target was made by the alias's own mapped type, the alias keeps every member required and readonly,
// its keys are a finite union of string literals, none named like the base's own, and the cast sits in the alias's
// module. Every other cast keeps its refusal, by the plain message, the one naming the alias's module, or the one
// naming the module that owns the key it adds.
func TestCastsThatAreNoMintOfAMappedBrandKeepTheirRefusal(test *testing.T) {
	test.Parallel()
	inValidated := func(cast string) string {
		return validatedModule + "export const forged = (raw: string) => " + cast + ";\n"
	}
	besideRecord := "raw as unknown as ValidatedType<string, 'EmailAddress'> & Record<'IpAddress', undefined>"
	eitherAlias := `type Either<Validation extends SchemaValidationIdentifierType> = string &
	({ readonly [Key in Validation]: undefined } | { readonly other: undefined });
`
	withKey := func(key string) map[string]string {
		return map[string]string{"SchemaValidationIdentifier.ts": strings.Replace(schemaValidationIdentifierModule,
			"'IpV4Address'", "'IpV4Address' | '"+key+"'", 1)}
	}
	for name, fixture := range map[string]struct {
		files   map[string]string
		under   string
		source  string
		spans   []string
		finding string
	}{
		"a Record of the key": {
			source:  inValidated("raw as unknown as string & Record<'EmailAddress', undefined>"),
			spans:   []string{"raw as unknown as string & Record<'EmailAddress', undefined>"},
			finding: "uncheckedCast",
		},
		"the brand beside a Record": {
			source:  inValidated(besideRecord),
			spans:   []string{besideRecord},
			finding: "uncheckedCast",
		},
		"a written-out brand in the alias's module": {
			source:  inValidated("raw as unknown as string & { readonly EmailAddress: undefined }"),
			spans:   []string{"raw as unknown as string & { readonly EmailAddress: undefined }"},
			finding: "uncheckedCast",
		},
		"an inline mapped type in the alias's module": {
			source:  inValidated("raw as unknown as string & { readonly [Key in 'EmailAddress']: undefined }"),
			spans:   []string{"raw as unknown as string & { readonly [Key in 'EmailAddress']: undefined }"},
			finding: "uncheckedCast",
		},
		"a Pick of the brand": {
			source: inValidated(
				"raw as unknown as string & Pick<ValidatedType<string, 'EmailAddress'>, 'EmailAddress'>"),
			spans:   []string{"raw as unknown as string & Pick<ValidatedType<string, 'EmailAddress'>, 'EmailAddress'>"},
			finding: "uncheckedCast",
		},
		"an Omit of the brand": {
			source: inValidated(
				"raw as unknown as string & Omit<ValidatedType<string, 'EmailAddress' | 'IpAddress'>, 'IpAddress'>"),
			spans: []string{
				"raw as unknown as string & Omit<ValidatedType<string, 'EmailAddress' | 'IpAddress'>, 'IpAddress'>",
			},
			finding: "uncheckedCast",
		},
		// A mapped phantom type is a brand alias's only as the alias's type or a part of it through intersections and
		// parentheses, never nested in a member, a union arm or a type argument.
		"a mapped type nested in an object member": {
			source: validatedModule + `type Box<Validation extends SchemaValidationIdentifierType> = {
	readonly inner: { readonly [Key in Validation]: undefined };
};
export const forged = (raw: string) => raw as unknown as string & Box<'EmailAddress'>['inner'];
`,
			spans:   []string{"raw as unknown as string & Box<'EmailAddress'>['inner']"},
			finding: "uncheckedCast",
		},
		"a mapped type inside a union": {
			source: validatedModule + eitherAlias +
				"export const forged = (raw: string) => raw as unknown as Either<'EmailAddress'>;\n",
			spans:   []string{"raw as unknown as Either<'EmailAddress'>"},
			finding: "uncheckedCast",
		},
		"a mapped type inside a union, its arm picked out": {
			source: validatedModule + eitherAlias + "export const forged = (raw: string) =>\n" +
				"\traw as unknown as Exclude<Either<'EmailAddress'>, { readonly other: undefined }>;\n",
			spans:   []string{"raw as unknown as Exclude<Either<'EmailAddress'>, { readonly other: undefined }>"},
			finding: "uncheckedCast",
		},
		"a mapped type as a type argument": {
			source: validatedModule + `type Wrapped<Validation extends SchemaValidationIdentifierType> = string &
	Readonly<{ readonly [Key in Validation]: undefined }>;
export const forged = (raw: string) => raw as unknown as Wrapped<'EmailAddress'>;
`,
			spans:   []string{"raw as unknown as Wrapped<'EmailAddress'>"},
			finding: "uncheckedCast",
		},
		"a mapped type as a type argument passed through": {
			source: validatedModule + `type SameType<Shape> = Shape;
type Wrapped<Validation extends SchemaValidationIdentifierType> = string &
	SameType<{ readonly [Key in Validation]: undefined }>;
export const forged = (raw: string) => raw as unknown as Wrapped<'EmailAddress'>;
`,
			spans:   []string{"raw as unknown as Wrapped<'EmailAddress'>"},
			finding: "uncheckedCast",
		},
		"a type parameter key": {
			source: validatedModule + `export const forge = <Validation extends SchemaValidationIdentifierType,>(
	raw: string,
): ValidatedType<string, Validation> => raw as unknown as ValidatedType<string, Validation>;
`,
			spans:   []string{"raw as unknown as ValidatedType<string, Validation>"},
			finding: "uncheckedCast",
		},
		// tsc refuses the instantiation, and the member it still makes is no key the alias admits.
		"a key the constraint does not list": {
			source:  inValidated("raw as unknown as ValidatedType<string, 'Slug'>"),
			spans:   []string{"raw as unknown as ValidatedType<string, 'Slug'>"},
			finding: "uncheckedCast",
		},
		"a key named toString": {
			files:   withKey("toString"),
			source:  inValidated("raw as unknown as ValidatedType<string, 'toString'>"),
			spans:   []string{"raw as unknown as ValidatedType<string, 'toString'>"},
			finding: "uncheckedCast",
		},
		"a key named length": {
			files:   withKey("length"),
			source:  inValidated("raw as unknown as ValidatedType<string, 'length'>"),
			spans:   []string{"raw as unknown as ValidatedType<string, 'length'>"},
			finding: "uncheckedCast",
		},
		"an optional member": {
			source:  validatedModuleWith(test, "]: undefined;", "]?: undefined;"),
			spans:   []string{emailAddressValidatedMint, ipAddressValidatedMint},
			finding: "uncheckedCast",
		},
		"a member made optional with a plus": {
			source:  validatedModuleWith(test, "]: undefined;", "]+?: undefined;"),
			spans:   []string{emailAddressValidatedMint, ipAddressValidatedMint},
			finding: "uncheckedCast",
		},
		"a member written without readonly": {
			source:  validatedModuleWith(test, "readonly [Key", "[Key"),
			spans:   []string{emailAddressValidatedMint, ipAddressValidatedMint},
			finding: "uncheckedCast",
		},
		"a member made writable": {
			source:  validatedModuleWith(test, "readonly [Key", "-readonly [Key"),
			spans:   []string{emailAddressValidatedMint, ipAddressValidatedMint},
			finding: "uncheckedCast",
		},
		"a key constraint of plain string": {
			source: validatedModuleWith(test, "Validation extends SchemaValidationIdentifierType",
				"Validation extends string"),
			spans:   []string{emailAddressValidatedMint, ipAddressValidatedMint},
			finding: "uncheckedCast",
		},
		// No alias names IpAddress, so only the mapped alias's module mints it.
		"the brand cast in another module": {
			under: "Case.ts",
			source: `import type { ValidatedType } from './Validated.ts';
export const forged = (raw: string) => raw as unknown as ValidatedType<string, 'IpAddress'>;`,
			spans:   []string{ipAddressValidatedMint},
			finding: "brandMintOutsideItsModule",
		},
		// EmailAddressType, exported from Validated.ts, owns EmailAddress there (#9crvbxd).
		"an instantiation alias cast in another module": {
			under: "Case.ts",
			source: `import type { EmailAddressType } from './Validated.ts';
export const forged = (raw: string) => raw as unknown as EmailAddressType;`,
			spans:   []string{"raw as unknown as EmailAddressType"},
			finding: "brandKeyMintedOutsideItsOwner",
		},
		"an instantiation alias declared in another module": {
			under: "Case.ts",
			source: `import type { ValidatedType } from './Validated.ts';
type MineType = ValidatedType<string, 'EmailAddress'>;
export const forged = (raw: string) => raw as unknown as MineType;`,
			spans:   []string{"raw as unknown as MineType"},
			finding: "brandKeyMintedOutsideItsOwner",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			under := fixture.under
			if under == "" {
				under = "Validated.ts"
			}
			files := validatedFiles(validatedModule, fixture.files)
			files[under] = fixture.source
			result := runAdamicIn(test, NoUncheckedCast, files, under)
			rule_testing.ExpectFindings(test, result, repeated(fixture.finding, len(fixture.spans))...)
			expectSpans(test, fixture.source, result, fixture.spans...)
			for _, span := range fixture.spans {
				expectNoMintAt(test, fixture.source, result, span)
			}
			switch fixture.finding {
			case "brandMintOutsideItsModule":
				expectDescriptionSays(test, result, "only in the module that declares it, ./Validated.ts,")
			case "brandKeyMintedOutsideItsOwner":
				expectDescriptionSays(test, result, "adds the key 'EmailAddress', which only ./Validated.ts mints")
			}
		})
	}
}

// TestAMappedBrandsKeysAreSealedBothWays: every literal the alias admits is its phantom key, so another module that
// writes one as a phantom member, or holds a phantom-shaped mapped alias admitting it, mints the brand in neither,
// whether or not it ever mints. One over plain string admits every literal. An optional or writable helper valued
// undefined is no phantom alias and seals nothing, and a key no one else declares stays minted.
func TestAMappedBrandsKeysAreSealedBothWays(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		other          string
		otherMint      string
		emailRefused   bool
		ipRefused      bool
		sealingModules string
	}{
		"a second mapped alias admitting the key": {
			other: `export type OtherValidatedType<Base, Key extends 'EmailAddress' | 'Slug'> = Base & {
	readonly [K in Key]: undefined;
};
export const forged = (raw: string) => raw as unknown as OtherValidatedType<string, 'EmailAddress'>;`,
			otherMint:      "raw as unknown as OtherValidatedType<string, 'EmailAddress'>",
			emailRefused:   true,
			sealingModules: "./Other.ts, ./Validated.ts,",
		},
		"a mapped alias over plain string that never mints": {
			other: `export type LooseType<Base, Key extends string> = Base & {
	readonly [K in Key]: undefined;
};`,
			emailRefused:   true,
			ipRefused:      true,
			sealingModules: "./Other.ts, ./Validated.ts,",
		},
		"a written-out member with the key": {
			other: `export type ForgedType = string & { readonly EmailAddress: undefined };
export const forged = (raw: string) => raw as unknown as ForgedType;`,
			otherMint:      "raw as unknown as ForgedType",
			emailRefused:   true,
			sealingModules: "./Other.ts, ./Validated.ts,",
		},
		"a readonly and required alias over plain string held directly": {
			other:          `export type LooseType<Key extends string> = { readonly [K in Key]: undefined };`,
			emailRefused:   true,
			ipRefused:      true,
			sealingModules: "./Other.ts, ./Validated.ts,",
		},
		// A library's helper valued undefined is no phantom alias: optional, or writable, it seals nothing.
		"a library-style optional helper over keyof": {
			other: `export type NullifiedType<Shape> = { [K in keyof Shape]?: undefined };`,
		},
		"a readonly optional helper over keyof": {
			other: `export type NullifiedType<Shape> = { readonly [K in keyof Shape]?: undefined };`,
		},
		"a writable required helper over keyof": {
			other: `export type NullifiedType<Shape> = { [K in keyof Shape]: undefined };`,
		},
		"a mapped alias admitting other keys": {
			other: `export type SlugType<Key extends 'Slug'> = string & { readonly [K in Key]: undefined };
export const slugOf = (raw: string): SlugType<'Slug'> => raw as unknown as SlugType<'Slug'>;`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := validatedFiles(validatedModule, map[string]string{"Other.ts": fixture.other})

			own := runAdamicIn(test, NoUncheckedCast, files, "Validated.ts")
			var refused []string
			var minted []string
			if fixture.emailRefused {
				refused = append(refused, emailAddressValidatedMint)
			} else {
				minted = append(minted,
					mintNote(test, validatedModule, emailAddressValidatedMint, emailAddressValidatedBrand))
			}
			if fixture.ipRefused {
				refused = append(refused, ipAddressValidatedMint)
			} else {
				minted = append(minted,
					mintNote(test, validatedModule, ipAddressValidatedMint, ipAddressValidatedBrand))
			}
			rule_testing.ExpectFindings(test, own, repeated("brandKeyDeclaredInManyModules", len(refused))...)
			expectSpans(test, validatedModule, own, refused...)
			expectMintNotes(test, own, minted...)
			if fixture.sealingModules != "" && len(refused) == 1 {
				expectDescriptionSays(test, own, fixture.sealingModules)
			}

			other := runAdamicIn(test, NoUncheckedCast, files, "Other.ts")
			switch {
			case fixture.otherMint == "":
				rule_testing.ExpectClean(test, other)
			case fixture.emailRefused:
				rule_testing.ExpectFindings(test, other, "brandKeyDeclaredInManyModules")
				expectSpans(test, fixture.other, other, fixture.otherMint)
				expectMintNotes(test, other)
			default:
				rule_testing.ExpectClean(test, other)
				expectMintNotes(test, other, mintNote(test, fixture.other, fixture.otherMint, "SlugType<\"Slug\">"))
			}
		})
	}
}

// TestTheFingerprintMovesWithAMappedBrandsKeys: the keys a mapped brand admits are read from its constraint, so a
// second module holding a phantom-shaped mapped alias, a global declaration file holding one that no file imports, an
// edit to any global script or `declare global` block, or an edit to the union the constraint names, moves the
// fingerprint, and the cache walks the mints again.
func TestTheFingerprintMovesWithAMappedBrandsKeys(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(files map[string]string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := NoUncheckedCast
		probe.Run = func(ruleContext rule.Context, given rule.Given[NoUncheckedCastOptions]) rule.Listeners {
			fingerprint = NoUncheckedCast.ProgramFingerprint(ruleContext.Program, given)
			return nil
		}
		runAdamicIn(test, probe, files, "Validated.ts")
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	alone := fingerprintOf(validatedFiles(validatedModule, nil))
	if again := fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Other.ts": `export const other: { readonly label: string } = { label: 'other' };`,
	})); again != alone {
		test.Error("a file declaring no phantom key moved the fingerprint, so the cache walks mints that can't change")
	}
	if second := fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Other.ts": `export type LooseType<Key extends string> = string & { readonly [K in Key]: undefined };`,
	})); second == alone {
		test.Error("a second module's mapped phantom type held the fingerprint, so the mint's admission would replay")
	}
	if global := fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Globals.d.ts": `type GlobalPhantomType<Key extends string> = string & { readonly [K in Key]: undefined };`,
	})); global == alone {
		test.Error("a global declaration file's phantom alias, which no file imports, held the fingerprint")
	}
	// A global declaration file's types reach a constraint with no import, and so do a module's `declare global`
	// block's and a source file's with no import or export, which only a script fixture reads as one.
	scriptFingerprintOf := func(source string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := NoUncheckedCast
		probe.Run = func(ruleContext rule.Context, given rule.Given[NoUncheckedCastOptions]) rule.Listeners {
			fingerprint = NoUncheckedCast.ProgramFingerprint(ruleContext.Program, given)
			return nil
		}
		rule_testing.RunTypedScript(test, probe, "Script.ts", source)
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the script probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	if fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Augment.ts": "export {};\ndeclare global {\n\ttype GlobalSchemaType = 'EmailAddress';\n}\n",
	})) == fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Augment.ts": "export {};\ndeclare global {\n\ttype GlobalSchemaType = 'EmailAddress' | 'Slug';\n}\n",
	})) {
		test.Error("a module's declare global block was edited and the fingerprint held")
	}
	// A global block's type can be declared in a file its module imports, which no mapped alias's module imports.
	globalKeysFrom := func(keys string) map[string]string {
		return validatedFiles(validatedModule, map[string]string{
			"Keys.ts": keys,
			"Augment.ts": "import type { KeysType } from './Keys.ts';\n" +
				"declare global {\n\ttype GlobalSchemaType = KeysType;\n}\n",
		})
	}
	if fingerprintOf(globalKeysFrom("export type KeysType = 'EmailAddress';\n")) ==
		fingerprintOf(globalKeysFrom("export type KeysType = 'EmailAddress' | 'Slug';\n")) {
		test.Error("a file a declare global block takes its type from was edited and the fingerprint held")
	}
	if scriptFingerprintOf(`type GlobalNoteType = 'Note';`) ==
		scriptFingerprintOf(`type GlobalNoteType = 'Note' | 'EmailAddress';`) {
		test.Error("a global source script was edited and the fingerprint held")
	}
	before := fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Globals.d.ts": `type GlobalSchemaType = 'EmailAddress';`,
	}))
	if fingerprintOf(validatedFiles(validatedModule, map[string]string{
		"Globals.d.ts": `type GlobalSchemaType = 'EmailAddress' | 'Slug';`,
	})) == before {
		test.Error("a global declaration file was edited and the fingerprint held")
	}
	widened := validatedFiles(validatedModule, map[string]string{
		"SchemaValidationIdentifier.ts": strings.Replace(schemaValidationIdentifierModule, "'IpV4Address'",
			"'IpV4Address' | 'Slug'", 1),
	})
	if fingerprintOf(widened) == alone {
		test.Error("the union a mapped brand's constraint names was edited and the fingerprint held")
	}
}
