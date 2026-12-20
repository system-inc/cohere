package adamic

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// markedIdentifierModule is the union of formats a marked ValidatedType may name, the time values among them.
const markedIdentifierModule = `
export type SchemaValidationIdentifierType =
	| 'EmailAddress'
	| 'IpAddress'
	| 'IpV4Address'
	| 'CalendarDate'
	| 'Duration'
	| 'Slug';
`

// markedValidatedModule is Nexus's Validated.ts as Adamic ruled it on #dbm1b37: one unique symbol it declares and
// never exports, keying a mark whose value is the mapped phantom members, so no other module can write the mark.
const markedValidatedModule = `
import type { SchemaValidationIdentifierType } from './SchemaValidationIdentifier.ts';
declare const validated: unique symbol;
export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
	readonly [validated]: { readonly [Key in Validation]: undefined };
};
`

// The marked format modules, each a format's type beside the one function that checks a value and then marks it: two
// over strings, one minted through unknown and one by a plain cast, IPv4 made from the value ipAddressFrom made, and
// two over frozen fields, one by a plain cast and one through unknown.
const (
	markedEmailModule = `
import type { ValidatedType } from './Validated.ts';
export type EmailAddressType = ValidatedType<string, 'EmailAddress'>;
export function emailAddressFrom(raw: string): EmailAddressType | undefined {
	return raw.includes('@') ? (raw as unknown as EmailAddressType) : undefined;
}
`
	markedIpAddressModule = `
import type { ValidatedType } from './Validated.ts';
export type IpAddressType = ValidatedType<string, 'IpAddress'>;
export function ipAddressFrom(raw: string): IpAddressType | undefined {
	return raw.includes('.') ? (raw as IpAddressType) : undefined;
}
`
	markedIpV4AddressModule = `
import type { ValidatedType } from './Validated.ts';
import { ipAddressFrom } from './IpAddressValidation.ts';
export type IpV4AddressType = ValidatedType<string, 'IpAddress' | 'IpV4Address'>;
export function ipV4AddressFrom(raw: string): IpV4AddressType | undefined {
	const ip = ipAddressFrom(raw);
	if (ip === undefined || ip.includes(':')) {
		return undefined;
	}
	return ip as IpV4AddressType;
}
`
	markedCalendarDateModule = `
import type { ValidatedType } from './Validated.ts';
export interface CalendarDateFieldsInterface {
	readonly year: number;
	readonly month: number;
	readonly day: number;
}
export type CalendarDateType = ValidatedType<CalendarDateFieldsInterface, 'CalendarDate'>;
export function calendarDateFrom(year: number, month: number, day: number): CalendarDateType | undefined {
	if (month < 1 || month > 12 || day < 1 || day > 31) {
		return undefined;
	}
	return Object.freeze({ year, month, day }) as CalendarDateType;
}
`
	markedDurationModule = `
import type { ValidatedType } from './Validated.ts';
export interface DurationFieldsInterface {
	readonly hours: number;
	readonly minutes: number;
}
export type DurationType = ValidatedType<DurationFieldsInterface, 'Duration'>;
export function durationFrom(hours: number, minutes: number): DurationType | undefined {
	if (!Number.isInteger(hours) || !Number.isInteger(minutes)) {
		return undefined;
	}
	const fields: DurationFieldsInterface = { hours, minutes };
	return Object.freeze(fields) as unknown as DurationType;
}
`
)

// The mints of the marked format modules, as spans and the brands the account names them by.
const (
	markedEmailMint        = "raw as unknown as EmailAddressType"
	markedIpAddressMint    = "raw as IpAddressType"
	markedIpV4AddressMint  = "ip as IpV4AddressType"
	markedCalendarDateMint = "Object.freeze({ year, month, day }) as CalendarDateType"
	markedDurationMint     = "Object.freeze(fields) as unknown as DurationType"
)

// markedFiles is the program of every marked format module beside its type, with others written over or beside them.
func markedFiles(others map[string]string) map[string]string {
	files := map[string]string{
		"SchemaValidationIdentifier.ts": markedIdentifierModule,
		"Validated.ts":                  markedValidatedModule,
		"EmailAddressValidation.ts":     markedEmailModule,
		"IpAddressValidation.ts":        markedIpAddressModule,
		"IpV4AddressValidation.ts":      markedIpV4AddressModule,
		"CalendarDate.ts":               markedCalendarDateModule,
		"Duration.ts":                   markedDurationModule,
	}
	for name, source := range others {
		files[name] = source
	}
	return files
}

// markedValidatedWith is markedValidatedModule with original written as replacement, exactly once.
func markedValidatedWith(test *testing.T, original string, replacement string) string {
	test.Helper()
	if count := strings.Count(markedValidatedModule, original); count != 1 {
		test.Fatalf("markedValidatedModule holds %q %d times, want once", original, count)
	}
	return strings.Replace(markedValidatedModule, original, replacement, 1)
}

// TestEachMarkedFormatIsMintedBesideItsType: under Adamic's marked ValidatedType, each format's maker mints in the
// module exporting its type, a string format by a cast through unknown or a plain one, IPv4 from the value
// ipAddressFrom made, adding IpV4Address alone, and a time value over its frozen readonly fields, by a plain cast or
// through unknown, and each mint is named in the run's account (#cm2tb8f).
func TestEachMarkedFormatIsMintedBesideItsType(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		file  string
		mint  string
		brand string
	}{
		"an email address, through unknown":  {"EmailAddressValidation.ts", markedEmailMint, "EmailAddressType"},
		"an IP address, by a plain cast":     {"IpAddressValidation.ts", markedIpAddressMint, "IpAddressType"},
		"IPv4 made from an IP address":       {"IpV4AddressValidation.ts", markedIpV4AddressMint, "IpV4AddressType"},
		"a calendar date over frozen fields": {"CalendarDate.ts", markedCalendarDateMint, "CalendarDateType"},
		"a duration, through unknown":        {"Duration.ts", markedDurationMint, "DurationType"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := markedFiles(nil)
			result := runAdamicIn(test, NoUncheckedCast, files, fixture.file)
			rule_testing.ExpectClean(test, result)
			expectMintNotes(test, result, mintNote(test, files[fixture.file], fixture.mint, fixture.brand))
		})
	}
}

// TestAMarkedValueWidensWithNoMint: a value carrying a nested format's mark is the wider format's too, by tsc's own
// relation inside the shared key, so IPv4 is taken where an IP address is wanted, assigned, cast plainly, or cast
// through unknown, in any module, and none of it is a mint. A value with two marks is either one.
func TestAMarkedValueWidensWithNoMint(test *testing.T) {
	test.Parallel()
	source := `import type { ValidatedType } from './Validated.ts';
import type { IpAddressType } from './IpAddressValidation.ts';
import type { IpV4AddressType } from './IpV4AddressValidation.ts';
import type { EmailAddressType } from './EmailAddressValidation.ts';
export const assigned = (v4: IpV4AddressType): IpAddressType => v4;
export const cast = (v4: IpV4AddressType) => v4 as IpAddressType;
export const throughUnknown = (v4: IpV4AddressType) => v4 as unknown as IpAddressType;
export const either = (both: ValidatedType<ValidatedType<string, 'EmailAddress'>, 'Slug'>): EmailAddressType => both;
`
	result := runAdamicIn(test, NoUncheckedCast, markedFiles(map[string]string{"Case.ts": source}), "Case.ts")
	rule_testing.ExpectClean(test, result)
	expectMintNotes(test, result)
	// A plain upcast is tsc's relation, never a mint, so it stays admitted while the key it carries is declared in
	// two modules, which refuses every mint adding it.
	twice := markedFiles(map[string]string{
		"Case.ts":  source,
		"Other.ts": "export interface OtherInterface { readonly IpAddress: undefined; }\n",
	})
	sealed := runAdamicIn(test, NoUncheckedCast, twice, "Case.ts")
	rule_testing.ExpectFindings(test, sealed, "brandKeyDeclaredInManyModules")
	expectSpans(test, source, sealed, "v4 as unknown as IpAddressType")
}

// TestAMarkedMintIsJudgedThroughEveryHopToUnknown: a mint is judged from the value under every `as unknown`, so the
// email format's maker casting through two hops still mints it (Adamic on #9crvbxd, Dec 20 10:02).
func TestAMarkedMintIsJudgedThroughEveryHopToUnknown(test *testing.T) {
	test.Parallel()
	source := strings.Replace(markedEmailModule, markedEmailMint, "raw as unknown as unknown as EmailAddressType", 1)
	result := runAdamicIn(test, NoUncheckedCast, markedFiles(map[string]string{"EmailAddressValidation.ts": source}),
		"EmailAddressValidation.ts")
	rule_testing.ExpectClean(test, result)
	expectMintNotes(test, result,
		mintNote(test, source, "raw as unknown as unknown as EmailAddressType", "EmailAddressType"))
}

// TestCastsThatAreNoMintOfAMarkedBrandKeepTheirRefusal: a cast mints a marked brand only when its key is a unique
// symbol declared with no initializer at its module's top and never exported, its value is phantom members, and, over
// object fields, every field is readonly and the value is lib's Object.freeze of them; and it mints only the literals
// it adds, in the module owning each. A mark valued by the literal itself is no brand (Adamic, #dbm1b37 14:02), so
// neither IP format can be minted under it.
func TestCastsThatAreNoMintOfAMarkedBrandKeepTheirRefusal(test *testing.T) {
	test.Parallel()
	literalValued := markedValidatedWith(test, "{ readonly [Key in Validation]: undefined }", "Validation")
	for name, fixture := range map[string]struct {
		others map[string]string
		file   string
		span   string
		id     string
	}{
		"IP under the literal-valued mark": {
			others: map[string]string{"Validated.ts": literalValued},
			file:   "IpAddressValidation.ts", span: markedIpAddressMint, id: "uncheckedCast",
		},
		"IPv4 from an IP address under the literal-valued mark": {
			others: map[string]string{
				"Validated.ts": literalValued,
				"IpV4AddressValidation.ts": strings.Replace(markedIpV4AddressModule, markedIpV4AddressMint,
					"ip as unknown as IpV4AddressType", 1),
			},
			file: "IpV4AddressValidation.ts", span: "ip as unknown as IpV4AddressType", id: "uncheckedCast",
		},
		"a key exported by its modifier": {
			others: map[string]string{"Validated.ts": markedValidatedWith(test, "declare const validated",
				"export declare const validated")},
			file: "CalendarDate.ts", span: markedCalendarDateMint, id: "uncheckedCast",
		},
		"a key exported by an export list": {
			others: map[string]string{"Validated.ts": markedValidatedModule + "export { validated };\n"},
			file:   "EmailAddressValidation.ts", span: markedEmailMint, id: "uncheckedCast",
		},
		"a key with a value at run time": {
			others: map[string]string{"Validated.ts": markedValidatedWith(test,
				"declare const validated: unique symbol",
				"const validated: unique symbol = Symbol('validated')")},
			file: "EmailAddressValidation.ts", span: markedEmailMint, id: "uncheckedCast",
		},
		// tsc refuses each of the next two keys, an ambient initializer and a const with none, and the rule still
		// reads a file that doesn't compile, so each is held to both conditions apart.
		"a declared key given a value anyway": {
			others: map[string]string{"Validated.ts": markedValidatedWith(test,
				"declare const validated: unique symbol",
				"declare const validated: unique symbol = Symbol('validated')")},
			file: "EmailAddressValidation.ts", span: markedEmailMint, id: "uncheckedCast",
		},
		"a key neither declared nor given a value": {
			others: map[string]string{"Validated.ts": markedValidatedWith(test,
				"declare const validated: unique symbol",
				"const validated: unique symbol")},
			file: "EmailAddressValidation.ts", span: markedEmailMint, id: "uncheckedCast",
		},
		"a key a global script declares": {
			others: map[string]string{
				"Validated.ts": markedValidatedWith(test, "declare const validated: unique symbol;\n", ""),
				"Globals.d.ts": "declare const validated: unique symbol;\n",
			},
			file: "EmailAddressValidation.ts", span: markedEmailMint, id: "uncheckedCast",
		},
		// Every file names a global script's key, so a literal anywhere could write the mark.
		"a key and its alias in a global script": {
			others: map[string]string{
				"Globals.d.ts": "declare const validated: unique symbol;\n" +
					"type GlobalValidatedType<Base, Validation extends 'EmailAddress' | 'Slug'> = Base & {\n" +
					"\treadonly [validated]: { readonly [Key in Validation]: undefined };\n};\n",
				"EmailAddressValidation.ts": strings.ReplaceAll(strings.Replace(markedEmailModule,
					"import type { ValidatedType } from './Validated.ts';\n", "", 1), "ValidatedType<",
					"GlobalValidatedType<") + "export {};\n",
			},
			file: "EmailAddressValidation.ts", span: markedEmailMint, id: "uncheckedCast",
		},
		// Two mapped aliases under the one key are two brands, and a cast to both has no one alias's keys to mint.
		"marks from two mapped aliases": {
			others: map[string]string{"Validated.ts": markedValidatedModule + `export type OtherValidatedType<
	Base,
	Validation extends SchemaValidationIdentifierType,
> = Base & {
	readonly [validated]: { readonly [Key in Validation]: undefined };
};
export const both = (raw: string) => raw as unknown as ValidatedType<OtherValidatedType<string, 'Slug'>, 'Slug'>;
`},
			file: "Validated.ts", span: "raw as unknown as ValidatedType<OtherValidatedType<string, 'Slug'>, 'Slug'>",
			id: "uncheckedCast",
		},
		"fields not frozen": {
			others: map[string]string{"CalendarDate.ts": strings.Replace(markedCalendarDateModule,
				"Object.freeze({ year, month, day })", "({ year, month, day })", 1)},
			file: "CalendarDate.ts", span: "({ year, month, day }) as CalendarDateType", id: "uncheckedCast",
		},
		"a writable field": {
			others: map[string]string{"CalendarDate.ts": strings.Replace(markedCalendarDateModule,
				"readonly day: number", "day: number", 1)},
			file: "CalendarDate.ts", span: markedCalendarDateMint, id: "uncheckedCast",
		},
		// Every field readonly still leaves a marked value written through `value['year'] = 1`.
		"fields with a writable index signature": {
			others: map[string]string{"CalendarDate.ts": strings.Replace(markedCalendarDateModule,
				"readonly day: number;\n", "readonly day: number;\n\t[key: string]: number;\n", 1)},
			file: "CalendarDate.ts", span: markedCalendarDateMint, id: "uncheckedCast",
		},
		// A frozen function is itself, so Object.freeze keeps its call signature.
		"fields with a call signature": {
			others: map[string]string{"CalendarDate.ts": strings.Replace(strings.Replace(markedCalendarDateModule,
				"readonly day: number;\n", "readonly day: number;\n\t(): number;\n", 1),
				"Object.freeze({ year, month, day })", "Object.freeze(Object.assign(() => year, { year, month, day }))",
				1)},
			file: "CalendarDate.ts", span: "Object.freeze(Object.assign(() => year, { year, month, day })) as " +
				"CalendarDateType", id: "uncheckedCast",
		},
		// A frozen class is itself too, its statics the fields and its constructor kept.
		"fields with a construct signature": {
			others: map[string]string{"CalendarDate.ts": strings.Replace(strings.Replace(markedCalendarDateModule,
				"readonly day: number;\n", "readonly day: number;\n\tnew (): object;\n", 1),
				"return Object.freeze({ year, month, day }) as CalendarDateType;",
				"class Made {\n\t\tstatic readonly year = year;\n\t\tstatic readonly month = month;\n"+
					"\t\tstatic readonly day = day;\n\t}\n\treturn Object.freeze(Made) as CalendarDateType;", 1)},
			file: "CalendarDate.ts", span: "Object.freeze(Made) as CalendarDateType", id: "uncheckedCast",
		},
		"a string-keyed object brand": {
			others: map[string]string{"Validated.ts": markedValidatedWith(test,
				"{\n\treadonly [validated]: { readonly [Key in Validation]: undefined };\n}",
				"{\n\treadonly [Key in Validation]: undefined;\n}")},
			file: "CalendarDate.ts", span: markedCalendarDateMint, id: "uncheckedCast",
		},
		"a string-keyed interface brand over the fields": {
			others: map[string]string{"CalendarDate.ts": markedCalendarDateModule + `
export interface CalendarDateBrandInterface extends CalendarDateFieldsInterface {
	readonly calendarDateBrand: undefined;
}
export const branded = (year: number) =>
	Object.freeze({ year, month: 1, day: 1 }) as unknown as CalendarDateBrandInterface;
`},
			file: "CalendarDate.ts", span: "Object.freeze({ year, month: 1, day: 1 }) as unknown as " +
				"CalendarDateBrandInterface", id: "uncheckedCast",
		},
		"a plain cast to a brand with no mark": {
			others: map[string]string{
				"Validated.ts": markedValidatedWith(test,
					"{\n\treadonly [validated]: { readonly [Key in Validation]: undefined };\n}",
					"{\n\treadonly [Key in Validation]: undefined;\n}"),
				"EmailAddressValidation.ts": strings.Replace(markedEmailModule, markedEmailMint,
					"raw as EmailAddressType", 1),
			},
			file: "EmailAddressValidation.ts", span: "raw as EmailAddressType", id: "uncheckedCast",
		},
		"a format's type cast in another module": {
			others: map[string]string{"Case.ts": `import type { CalendarDateType } from './CalendarDate.ts';
export const forged = (year: number) => Object.freeze({ year, month: 13, day: 99 }) as CalendarDateType;
`},
			file: "Case.ts", span: "Object.freeze({ year, month: 13, day: 99 }) as CalendarDateType",
			id: "brandKeyMintedOutsideItsOwner",
		},
		"IPv4 from a plain string in its own module": {
			others: map[string]string{"IpV4AddressValidation.ts": markedIpV4AddressModule +
				"export const forged = (raw: string) => raw as IpV4AddressType;\n"},
			file: "IpV4AddressValidation.ts", span: "raw as IpV4AddressType", id: "brandKeyMintedOutsideItsOwner",
		},
		"a number cast to a string format": {
			others: map[string]string{"EmailAddressValidation.ts": markedEmailModule +
				"export const forged = (count: number) => count as unknown as EmailAddressType;\n"},
			file: "EmailAddressValidation.ts", span: "count as unknown as EmailAddressType", id: "uncheckedCast",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := markedFiles(fixture.others)
			result := runAdamicIn(test, NoUncheckedCast, files, fixture.file)
			if len(result.Diagnostics) == 0 {
				test.Fatalf("the cast %q was admitted", fixture.span)
			}
			found := false
			for _, diagnostic := range result.Diagnostics {
				found = found || diagnostic.Message.Id == fixture.id &&
					strings.Contains(rule_testing.FixtureText(files[fixture.file]), fixture.span) &&
					rule_testing.FixtureText(files[fixture.file])[diagnostic.Range.Pos():diagnostic.Range.End()] ==
						fixture.span
			}
			if !found {
				test.Errorf("no %s at %q: %v %q", fixture.id, fixture.span, result.MessageIds(),
					spans(files[fixture.file], result))
			}
			expectNoMintAt(test, files[fixture.file], result, fixture.span)
		})
	}
}

// TestAMarkedLiteralTwoModulesOwnIsMintedInNeither: ownership is read from the literal inside the mark, so a second
// exported alias naming CalendarDate in another module makes two owners, both aliases reported and the date minted in
// neither, the real maker included (#1371's rule, Adamic on #dbm1b37 14:02).
func TestAMarkedLiteralTwoModulesOwnIsMintedInNeither(test *testing.T) {
	test.Parallel()
	second := `import type { ValidatedType } from './Validated.ts';
import type { CalendarDateFieldsInterface } from './CalendarDate.ts';
export type MineType = ValidatedType<CalendarDateFieldsInterface, 'CalendarDate'>;
export const mine = (fields: CalendarDateFieldsInterface) => Object.freeze(fields) as MineType;
`
	files := markedFiles(map[string]string{"Second.ts": second})
	for file, sides := range map[string]struct{ source, alias, cast string }{
		"Second.ts":       {second, "MineType", "Object.freeze(fields) as MineType"},
		"CalendarDate.ts": {markedCalendarDateModule, "CalendarDateType", markedCalendarDateMint},
	} {
		result := runAdamicIn(test, NoUncheckedCast, files, file)
		rule_testing.ExpectFindings(test, result, "brandTypeSharesItsKey", "brandKeyOwnedByManyModules")
		expectSpans(test, sides.source, result, sides.alias, sides.cast)
		expectMintNotes(test, result)
		for _, diagnostic := range result.Diagnostics {
			if !strings.Contains(diagnostic.Message.Description, "./CalendarDate.ts, ./Second.ts") {
				test.Errorf("%s: message %q does not name both owning modules", file, diagnostic.Message.Description)
			}
		}
	}
}

// TestTheFingerprintMovesWithAMarksKey: whether a mark's key is sealed is read from its declaration, in the mapped
// alias's file or a global script, so exporting it, or a global script declaring it, moves the fingerprint.
func TestTheFingerprintMovesWithAMarksKey(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(files map[string]string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := NoUncheckedCast
		probe.Run = func(ruleContext rule.Context, given rule.Given[NoUncheckedCastOptions]) rule.Listeners {
			fingerprint = NoUncheckedCast.ProgramFingerprint(ruleContext.Program, given)
			return nil
		}
		runAdamicIn(test, probe, files, "CalendarDate.ts")
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	sealed := fingerprintOf(markedFiles(nil))
	exported := markedFiles(map[string]string{"Validated.ts": markedValidatedModule + "export { validated };\n"})
	if fingerprintOf(exported) == sealed {
		test.Error("the mark's key was exported and the fingerprint held, so the mint's admission would replay")
	}
	global := map[string]string{
		"Validated.ts": markedValidatedWith(test, "declare const validated: unique symbol;\n", ""),
		"Globals.d.ts": "declare const validated: unique symbol;\n",
	}
	before := fingerprintOf(markedFiles(global))
	global["Globals.d.ts"] = "declare const validated: unique symbol;\ndeclare const other: unique symbol;\n"
	if fingerprintOf(markedFiles(global)) == before {
		test.Error("a global script declaring the mark's key was edited and the fingerprint held")
	}
}
