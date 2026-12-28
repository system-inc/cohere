package base

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The fixture is a lending library's backend: loans, the visits they were made on, shelves and reviews. Nexus's and
// Base's files have the shapes the rule reads through: an object's type that sorts its keys by an `as` clause and
// flattens them, an identity marker around the fields, a session interface another extends and a class implements by
// getters, and functions that return what is the caller's own.

const handComparedTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"allowJs": true,
		"types": [],
		"paths": { "@base/*": ["./libraries/base/*"], "@nexus/*": ["./libraries/nexus/*"], "@project/*": ["./*"] }
	},
	"include": ["**/*.ts", "**/*.js"]
}`

const handComparedSchema = `
export type ExactType<T> = T;
export interface SchemaInterface<Output> {
    readonly decode: (value: unknown) => Output;
    readonly nullable: () => SchemaInterface<Output | null>;
    readonly optional: () => SchemaInterface<Output | undefined>;
}
export type FieldsType = Readonly<Record<string, SchemaInterface<unknown>>>;
export type SchemaOutputType<Schema> = Schema extends SchemaInterface<infer Output> ? Output : never;
type FlattenedType<ObjectType> = { [Key in keyof ObjectType]: ObjectType[Key] };
export type ObjectOutputType<Fields extends FieldsType> = FlattenedType<
    {
        [Key in keyof Fields as undefined extends SchemaOutputType<Fields[Key]> ? never : Key]: SchemaOutputType<
            Fields[Key]
        >;
    } & {
        [Key in keyof Fields as undefined extends SchemaOutputType<Fields[Key]> ? Key : never]?: SchemaOutputType<
            Fields[Key]
        >;
    }
>;
export declare class ObjectSchema<Fields extends FieldsType> implements SchemaInterface<ObjectOutputType<Fields>> {
    readonly decode: (value: unknown) => ObjectOutputType<Fields>;
    readonly nullable: () => SchemaInterface<ObjectOutputType<Fields> | null>;
    readonly optional: () => SchemaInterface<ObjectOutputType<Fields> | undefined>;
    get fields(): Fields;
    pick<Name extends keyof Fields & string>(...names: readonly [Name, ...Name[]]): ObjectSchema<Pick<Fields, Name>>;
    merge<More extends FieldsType>(more: More): ObjectSchema<Omit<Fields, keyof More> & More>;
}
type InStatusType<Shared extends FieldsType, Status extends string> = Omit<Shared, 'status'> & {
    readonly status: SchemaInterface<Status>;
};
type StatusValueType<Shared extends FieldsType, ByStatus extends Readonly<Record<string, FieldsType>>> = {
    [Each in keyof ByStatus & string]: ObjectOutputType<InStatusType<Shared, Each> & ByStatus[Each]>;
}[keyof ByStatus & string];
export declare class StatusSchema<Shared extends FieldsType, ByStatus extends Readonly<Record<string, FieldsType>>>
    implements SchemaInterface<StatusValueType<Shared, ByStatus>> {
    readonly decode: (value: unknown) => StatusValueType<Shared, ByStatus>;
    readonly nullable: () => SchemaInterface<StatusValueType<Shared, ByStatus> | null>;
    readonly optional: () => SchemaInterface<StatusValueType<Shared, ByStatus> | undefined>;
    get fields(): Shared;
}
export declare function entity<
    Shared extends FieldsType,
    const ByStatus extends Readonly<Record<string, FieldsType>>,
>(
    identifier: string,
    shared: ExactType<Shared>,
    options: { readonly byStatus: ByStatus },
): StatusSchema<Shared, ByStatus>;
export declare function entity<Fields extends FieldsType>(
    identifier: string,
    fields: ExactType<Fields>,
    options: { readonly primaryKey: readonly string[] },
): ObjectSchema<Fields>;
export declare function text(): SchemaInterface<string>;
export declare function flag(): SchemaInterface<boolean>;
`

const handComparedStorage = `
export declare function withStorageHints<Entity>(entity: Entity, hints: object): Entity;
`

const handComparedAccess = `
import type { FieldsType } from '@nexus/source/schema/Schema';
export interface CallersValueInterface {
    readonly caller: 'ProfileId' | 'ProvenEmailAddress' | 'MainEmailAddress' | 'DeviceId';
}
export const Caller = {
    profileId: { caller: 'ProfileId' },
    provenEmailAddress: { caller: 'ProvenEmailAddress' },
    mainEmailAddress: { caller: 'MainEmailAddress' },
    deviceId: { caller: 'DeviceId' },
} as const satisfies Readonly<Record<string, CallersValueInterface>>;
export interface RelationshipInterface { readonly relationship: string }
export declare function accessFromEntity<Said extends Readonly<Record<string, object>>>(
    entity: { readonly fields: FieldsType },
    said: { readonly namedBy: string; readonly notFound: string; readonly relationships: Said },
): { readonly [Name in keyof Said]: RelationshipInterface };
export declare function accessLinked(entity: { readonly fields: FieldsType }, held: object): object;
export const Access = { fromEntity: accessFromEntity, linked: accessLinked };
`

const handComparedEmailAddress = `
export declare function isSameEmailAddress(first: string, second: string): boolean;
`

const handComparedSession = `
export interface HeldAccountInterface { readonly id: string; readonly personalProfileId: string }
export interface HeldProfileInterface {
    readonly id: string;
    readonly name: string;
    readonly parent: { readonly id: string };
}
export interface SessionContextInterface<ActorType = unknown> {
    readonly sessionId: string;
    readonly accountId: string;
    readonly actorId: string;
    readonly getActor: () => Readonly<ActorType>;
}
export interface AccountContextInterface<AccountType = unknown, ProfileType = unknown>
    extends SessionContextInterface<ProfileType> {
    readonly profileId: string;
    readonly getAccount: () => Readonly<AccountType>;
    readonly getProfile: () => Readonly<ProfileType>;
}
export type AccountIdentityType = Pick<AccountContextInterface, 'accountId' | 'profileId'>;
export declare class SessionAccountContext
    implements AccountContextInterface<HeldAccountInterface, HeldProfileInterface> {
    get sessionId(): string;
    get accountId(): string;
    get actorId(): string;
    get profileId(): string;
    getActor(): HeldProfileInterface;
    getAccount(): Readonly<HeldAccountInterface>;
    getProfile(): Readonly<HeldProfileInterface>;
}
`

const handComparedRequest = `
import type { RelationshipInterface } from '@nexus/source/api/Access';
import type { SessionContextInterface } from 'SESSION';
export interface BaseApiCallerInterface {
    readonly session: SessionContextInterface | undefined;
    readonly deviceId: string | undefined;
}
export interface BaseApiReadRequestInterface<Modules extends string> extends BaseApiCallerInterface {
    readonly functionName: Modules;
    readonly isCallerTo: (relationship: RelationshipInterface, found: object) => Promise<boolean>;
}
export interface SessionRequestInterface { readonly deviceId: string | undefined }
export declare function heldDeviceIdFromRequest(request: { readonly deviceId: string | undefined }): string;
export declare function provenEmailAddressFromRequest(request: object): string;
export declare function provenEmailAddressesFromAccount(account: object): string[];
export declare function provenPrimaryEmailAddressFromAccount(account: object): string | undefined;
export declare function emailAddressesOfAccountAlone(emails: object, account: object): Promise<string[]>;
export declare function isProvenEmailAddressOfAccount(account: object, emailAddress: string): boolean;
export declare function isUnderProvenPrimaryEmailAddress(account: object, keptUnder: string): boolean;
`

const handComparedEntities = `
import { withStorageHints } from '@nexus/source/data/EntityStorage';
import * as Schema from '@nexus/source/schema/Schema';
const primaryKey = { primaryKey: ['id'] };
export const KeptFields = { keeperProfileId: Schema.text().nullable() };
export const VisitEntitySchema = Schema.entity('Visit', { id: Schema.text(), deviceKey: Schema.text() }, primaryKey);
export const LoanEntitySchema = withStorageHints(
    Schema.entity(
        'Loan',
        {
            id: Schema.text(),
            holderProfileId: Schema.text().nullable(),
            holderAccountId: Schema.text().nullable(),
            sponsorProfileId: Schema.text().nullable(),
            editedByProfileId: Schema.text().nullable(),
            emailAddress: Schema.text(),
            isGift: Schema.flag(),
        },
        primaryKey,
    ),
    {},
);
export const ReviewEntitySchema = Schema.entity(
    'Review', { id: Schema.text(), holderProfileId: Schema.text().nullable() }, primaryKey);
export const ShelfEntitySchema = Schema.entity('Shelf', { id: Schema.text(), ...KeptFields }, primaryKey);
export const ClosedLoanEntitySchema = Schema.entity(
    'ClosedLoan', { ...LoanEntitySchema.fields, closedAt: Schema.text() }, primaryKey);
export const RepairEntitySchema = Schema.entity(
    'Repair',
    { id: Schema.text(), status: Schema.text(), askedByProfileId: Schema.text() },
    { byStatus: { Waiting: {}, Done: { doneAt: Schema.text() } } },
);
export const LoanCardSchema = LoanEntitySchema.pick('id', 'holderProfileId').merge({ title: Schema.text() });
export type VisitType = Schema.SchemaOutputType<typeof VisitEntitySchema>;
export type LoanType = Schema.SchemaOutputType<typeof LoanEntitySchema>;
export type ReviewType = Schema.SchemaOutputType<typeof ReviewEntitySchema>;
export type ShelfType = Schema.SchemaOutputType<typeof ShelfEntitySchema>;
export type ClosedLoanType = Schema.SchemaOutputType<typeof ClosedLoanEntitySchema>;
export type RepairType = Schema.SchemaOutputType<typeof RepairEntitySchema>;
export type LoanCardType = Schema.SchemaOutputType<typeof LoanCardSchema>;
`

const handComparedTables = `
import { Access, Caller } from '@nexus/source/api/Access';
import { AddressToActBy } from '@project/source/loan/AddressToActBy';
import {
    LoanEntitySchema, RepairEntitySchema, ShelfEntitySchema, VisitEntitySchema,
} from '@project/source/loan/Entities';
export const LoanAccess = Access.fromEntity(LoanEntitySchema, {
    namedBy: 'id',
    notFound: 'LoanNotFound',
    relationships: {
        Holder: { holderProfileId: Caller.profileId },
        Sponsor: { sponsorProfileId: Caller.profileId },
        Recipient: { emailAddress: AddressToActBy },
        Guest: { visit: Access.linked(VisitEntitySchema, { deviceKey: Caller.deviceId }) },
    },
});
export const ShelfAccess = Access.fromEntity(ShelfEntitySchema, {
    namedBy: 'id', notFound: 'ShelfNotFound', relationships: { Keeper: { keeperProfileId: Caller.profileId } },
});
export const RepairAccess = Access.fromEntity(RepairEntitySchema, {
    namedBy: 'id', notFound: 'RepairNotFound', relationships: { Asker: { askedByProfileId: Caller.profileId } },
});
`

const (
	handComparedAddressToActBy = "import { Caller } from '@nexus/source/api/Access';\n" +
		"export const AddressToActBy = Caller.mainEmailAddress;\n"
	handComparedSubject     = "source/loan/LoanService.ts"
	handComparedTablesFile  = "source/loan/LoanAccess.ts"
	handComparedSessionFile = "libraries/base/source/foundation/access-control/SessionContext.ts"
	handComparedRequestFile = "libraries/base/source/foundation/api/BaseApiImplement.ts"
)

// handComparedHeader is what each subject imports.
const handComparedHeader = `
import type {
    AccountContextInterface, AccountIdentityType, HeldAccountInterface, HeldProfileInterface, SessionAccountContext,
    SessionContextInterface,
} from '@base/source/foundation/access-control/SessionContext';
import {
    type BaseApiReadRequestInterface, emailAddressesOfAccountAlone, heldDeviceIdFromRequest,
    isProvenEmailAddressOfAccount, isUnderProvenPrimaryEmailAddress, provenEmailAddressesFromAccount,
    provenEmailAddressFromRequest, provenPrimaryEmailAddressFromAccount, type SessionRequestInterface,
} from '@base/source/foundation/api/BaseApiImplement';
import { isSameEmailAddress } from '@nexus/source/email/EmailAddress';
import type {
    ClosedLoanType, LoanCardType, LoanType, RepairType, ReviewType, ShelfType, VisitType,
} from '@project/source/loan/Entities';
declare const account: AccountContextInterface<HeldAccountInterface, HeldProfileInterface>;
declare const context: SessionAccountContext;
declare const session: SessionContextInterface;
declare const identity: AccountIdentityType;
declare const request: BaseApiReadRequestInterface<'LoanModule'>;
declare const sessionRequest: SessionRequestInterface;
declare const loan: LoanType;
declare const other: LoanType;
declare const visit: VisitType;
declare const lent: LoanType & { visit: VisitType };
declare const review: ReviewType;
declare const repair: RepairType;
declare const loans: readonly LoanType[];
declare function find(query: object): Promise<LoanType | undefined>;
export async function judge(): Promise<unknown> {
`

// handComparedFiles is the project with subject's lines in a function of the subject, and changes over its files.
func handComparedFiles(subject string, changes map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": handComparedTsconfig,
		"libraries/nexus/source/schema/Schema.ts":      handComparedSchema,
		"libraries/nexus/source/data/EntityStorage.ts": handComparedStorage,
		"libraries/nexus/source/api/Access.ts":         handComparedAccess,
		"libraries/nexus/source/email/EmailAddress.ts": handComparedEmailAddress,
		handComparedSessionFile:                        handComparedSession,
		handComparedRequestFile: strings.ReplaceAll(handComparedRequest, "SESSION",
			"@base/source/foundation/access-control/SessionContext"),
		"source/loan/Entities.ts":       handComparedEntities,
		"source/loan/AddressToActBy.ts": handComparedAddressToActBy,
		handComparedTablesFile:          handComparedTables,
		handComparedSubject:             handComparedHeader + subject + "\n}\n",
	}
	maps.Copy(files, changes)
	maps.DeleteFunc(files, func(_ string, text string) bool { return text == "" })
	return files
}

// handComparedRun judges the subject.
func handComparedRun(test *testing.T, subject string, changes map[string]string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ConsistencyNoHandComparedCaller, handComparedFiles(subject, changes),
		handComparedSubject)
}

// reportedLines is each line of the project's subject a finding starts on, in order, one twice where two do.
func reportedLines(files map[string]string, name string, result rule_testing.Result) []string {
	text := rule_testing.FixtureText(files[name])
	lines := []string{}
	for _, diagnostic := range result.Diagnostics {
		start := strings.LastIndexByte(text[:diagnostic.Range.Pos()], '\n') + 1
		length := strings.IndexByte(text[start:], '\n')
		lines = append(lines, strings.TrimSpace(text[start:start+length]))
	}
	return lines
}

// expectReportedLines holds a run to report each line of source that ends in `// reported`, once, and no other.
func expectReportedLines(test *testing.T, name string, source string, changes map[string]string) {
	test.Helper()
	files := handComparedFiles(source, changes)
	want := []string{}
	for line := range strings.Lines(source) {
		if strings.HasSuffix(strings.TrimSpace(line), "// reported") {
			want = append(want, strings.TrimSpace(line))
		}
	}
	result := handComparedRun(test, source, changes)
	if got := reportedLines(files, handComparedSubject, result); !slices.Equal(got, want) {
		test.Errorf("%s: reported\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		return
	}
	rule_testing.RecordAssertedCase(test, result)
}

// A whole small service, as it is reported and as it is right. Being the shortest asserted, these two are the examples
// the rule's page shows.
func TestHandComparedCallerInAService(test *testing.T) {
	test.Parallel()
	run := func(source string) rule_testing.Result {
		return rule_testing.RunTypedFiles(test, ConsistencyNoHandComparedCaller,
			handComparedFiles("", map[string]string{handComparedSubject: source}), handComparedSubject)
	}
	rule_testing.ExpectFindings(test, run(`
import type { AccountContextInterface } from '@base/source/foundation/access-control/SessionContext';
import type { LoanType } from '@project/source/loan/Entities';

export function canRenew(loan: LoanType, account: AccountContextInterface): boolean {
    return loan.holderProfileId === account.profileId;
}
`), "comparedByHand")
	rule_testing.ExpectClean(test, run(`
import type { BaseApiReadRequestInterface } from '@base/source/foundation/api/BaseApiImplement';
import type { LoanType } from '@project/source/loan/Entities';
import { LoanAccess } from '@project/source/loan/LoanAccess';

export async function canRenew(loan: LoanType, request: BaseApiReadRequestInterface<'LoanModule'>): Promise<boolean> {
    return await request.isCallerTo(LoanAccess.Holder, loan);
}
`))
}

// Each source of what is the caller's own is known by where Base declares it, and followed to where it is compared.
func TestHandComparedCallerKnowsTheCallersOwn(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "each source", `
    loan.holderProfileId === account.profileId; // reported
    loan.holderProfileId === account.actorId; // reported
    loan.holderProfileId === context.profileId; // reported
    loan.holderProfileId === context.actorId; // reported
    loan.holderProfileId === session.actorId; // reported
    loan.holderProfileId === request.session?.actorId; // reported
    loan.holderProfileId === identity.profileId; // reported
    lent.visit.deviceKey === request.deviceId; // reported
    lent.visit.deviceKey === sessionRequest.deviceId; // reported
    lent.visit.deviceKey === heldDeviceIdFromRequest(request); // reported
    loan.emailAddress === provenEmailAddressFromRequest(request); // reported
    loan.emailAddress === provenPrimaryEmailAddressFromAccount(account.getAccount()); // reported
    provenEmailAddressesFromAccount(context.getAccount()).includes(loan.emailAddress); // reported
    (await emailAddressesOfAccountAlone({}, account.getAccount())).includes(loan.emailAddress); // reported
    loan.holderProfileId === account.getProfile().id; // reported
    loan.holderProfileId === context.getProfile().id; // reported
`, nil)
	expectReportedLines(test, "how it is followed", `
    const { profileId } = account;
    const { profileId: renamed, sessionId } = account;
    const { session: { actorId } = session } = request;
    const { 'actorId': quoted } = session;
    const mine = (account.profileId)!;
    const again = mine;
    const awaited = await Promise.resolve(account.profileId);
    const addresses = await emailAddressesOfAccountAlone({}, account.getAccount());
    const own = context.getAccount();
    const profile = context.getProfile();
    const { id: ownId } = context.getProfile();
    const device = request.deviceId ?? null;
    const { profileId: orAnother = other.id } = account as Partial<AccountContextInterface>;
    let changing = account.profileId;
    loan.holderProfileId === profileId; // reported
    loan.holderProfileId === renamed; // reported
    loan.holderProfileId === actorId; // reported
    loan.holderProfileId === quoted; // reported
    loan.holderProfileId === mine; // reported
    loan.holderProfileId === again; // reported
    addresses.includes(loan.emailAddress); // reported
    lent.visit.deviceKey === device; // reported
    loan.emailAddress === provenPrimaryEmailAddressFromAccount(own); // reported
    loan.holderProfileId === profile.id; // reported
    loan.holderProfileId === ownId; // reported
    loan.holderProfileId === (account.profileId ?? ''); // reported
    loan.holderProfileId === (account?.profileId ?? context.profileId); // reported
    loan.holderProfileId === account['profileId']; // reported
    loans.filter((each) => each.holderProfileId === profileId); // reported
    loans.filter(function({ holderProfileId }) { return holderProfileId === profileId; }); // reported
    loan.holderProfileId === sessionId;
    loan.holderProfileId === orAnother;
    loan.holderProfileId === awaited;
    loan.holderProfileId === (account.profileId ?? other.id);
    loan.holderProfileId === (other.id ?? account.profileId);
    loan.holderProfileId === changing;
    changing = other.id;
`, nil)
}

// A name alone is nobody's: the same members and functions declared by a project, a printer's among them, aren't the
// caller's, and neither is a member another of Base's own interfaces has.
func TestHandComparedCallerLeavesALookAlike(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "a project's own names", `
    loan.holderProfileId === account.profileId; // reported
    loan.holderProfileId === printer.profileId;
    lent.visit.deviceKey === printer.deviceId;
    loan.holderProfileId === printer.session.actorId;
    loan.holderProfileId === printer.getProfile().id;
    loan.holderProfileId === member.profileId;
    loan.holderProfileId === member.getProfile().id;
    isProvenEmailAddressOfAccount(member.getAccount(), loan.emailAddress);
    loan.emailAddress === Ours.provenEmailAddressFromRequest(request);
    Ours.isProvenEmailAddressOfAccount(account.getAccount(), loan.emailAddress);
    Ours.isSameEmailAddress(loan.emailAddress, provenEmailAddressFromRequest(request));
}
import * as Ours from '@project/source/printer/Printer';
import type { MemberInterface } from '@base/source/modules/member/Member';
declare const member: MemberInterface;
declare const printer: Ours.PrinterInterface;
export function last(): void {
`, map[string]string{"libraries/base/source/modules/member/Member.ts": `
export interface MemberInterface {
    readonly profileId: string;
    readonly getProfile: () => { readonly id: string };
    readonly getAccount: () => { readonly id: string };
}
`, "source/printer/Printer.ts": `
export interface SessionContextInterface { readonly actorId: string }
export interface PrinterInterface {
    readonly profileId: string;
    readonly deviceId: string;
    readonly session: SessionContextInterface;
    readonly getProfile: () => { readonly id: string };
}
export declare function provenEmailAddressFromRequest(request: object): string;
export declare function isProvenEmailAddressOfAccount(account: object, emailAddress: string): boolean;
export declare function isSameEmailAddress(first: string, second: string): boolean;
`})
}

// The column is known by its field's declaration, through whatever type the row is read as.
func TestHandComparedCallerKnowsTheColumn(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "each way a row is typed", `
    const held = loan.holderProfileId;
    const { holderProfileId } = loan;
    const { loan: nested, loan: { holderProfileId: inner } } = shown.mapping;
    const found = await find({ holderProfileId: account.profileId });
    held === account.profileId; // reported
    holderProfileId === account.profileId; // reported
    inner === account.profileId; // reported
    nested.holderProfileId === account.profileId; // reported
    (loan.holderProfileId ?? null) === account.profileId; // reported
    loan['holderProfileId'] === account.profileId; // reported
    loan.sponsorProfileId === account.profileId; // reported
    found?.holderProfileId === account.profileId; // reported
    shown.mapping.linked?.holderProfileId === account.profileId; // reported
    shown.picked.holderProfileId === account.profileId; // reported
    shown.card.holderProfileId === account.profileId; // reported
    shown.wide.holderProfileId === account.profileId; // reported
    shown.wide.visit.deviceKey === request.deviceId; // reported
    repair.askedByProfileId === account.profileId; // reported
    shown.either.holderProfileId === account.profileId;
    shown.restated.holderProfileId === account.profileId;
    shown.omitted.holderProfileId === account.profileId; // reported
    shown.named.holderProfileId === account.profileId;
}
declare const shown: {
    mapping: { loan: LoanType; linked?: LoanType | null };
    picked: Pick<LoanType, 'holderProfileId'>;
    card: LoanCardType;
    wide: LoanType & { visit: VisitType };
    either: LoanType | ReviewType;
    restated: { holderProfileId: string | null };
    omitted: Omit<LoanType, 'isGift'>;
    named: { readonly [Name in 'id' | 'holderProfileId']: LoanType[Name] };
};
export function last(): void {
`, nil)
}

// Every way to compare is one: each operator either way round, a list's includes, and the functions that compare
// addresses, two of which compare the column with an account's own themselves.
func TestHandComparedCallerKnowsEachComparison(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "each comparison", `
    const address = provenEmailAddressFromRequest(request);
    loan.holderProfileId === account.profileId; // reported
    account.profileId === loan.holderProfileId; // reported
    loan.holderProfileId !== account.profileId; // reported
    loan.holderProfileId == account.profileId; // reported
    loan.holderProfileId != account.profileId; // reported
    isSameEmailAddress(loan.emailAddress, address); // reported
    isSameEmailAddress(address, loan.emailAddress); // reported
    [loan.holderProfileId, loan.editedByProfileId].includes(account.profileId); // reported
    [account.profileId, other.id].includes(loan.holderProfileId ?? ''); // reported
    isProvenEmailAddressOfAccount(account.getAccount(), loan.emailAddress); // reported
    isUnderProvenPrimaryEmailAddress(context.getAccount(), loan.emailAddress); // reported
    isProvenEmailAddressOfAccount(account.getAccount(), address);
    isSameEmailAddress(loan.emailAddress, other.emailAddress);
    [loan.editedByProfileId].includes(account.profileId);
    loan.emailAddress > address;
    loan.holderProfileId ?? account.profileId;
`, nil)
}

// Two columns beside each other, only one of which a table goes by, are one finding, on that comparison.
func TestHandComparedCallerReportsTheColumnTheTableGoesBy(test *testing.T) {
	test.Parallel()
	source := `    return loan.holderAccountId === account.accountId && loan.holderProfileId === account.profileId;`
	files := handComparedFiles(source, nil)
	result := handComparedRun(test, source, nil)
	rule_testing.ExpectFindings(test, result, "comparedByHand")
	text := rule_testing.FixtureText(files[handComparedSubject])
	reported := text[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if reported != "loan.holderProfileId === account.profileId" {
		test.Errorf("the finding is on %q", reported)
	}
}

// What stays quiet: a column no table goes by, or by nothing of the caller's, one of another entity by the same name,
// null, two of the caller's own, two rows, and the caller's own put in a query or a new row.
func TestHandComparedCallerStaysQuiet(test *testing.T) {
	test.Parallel()
	result := handComparedRun(test, `
    loan.editedByProfileId === account.profileId;
    loan.holderAccountId === account.accountId;
    review.holderProfileId === account.profileId;
    loan.holderProfileId === null;
    loan.holderProfileId === undefined;
    account.profileId === undefined;
    account.accountId === account.actorId;
    account.accountId !== session.accountId;
    loan.holderProfileId === other.holderProfileId;
    loan.isGift === true;
    await find({ holderProfileId: account.profileId, emailAddress: provenEmailAddressFromRequest(request) });
    const made: Partial<LoanType> = { holderProfileId: account.profileId };
    return made;
`, nil)
	rule_testing.ExpectClean(test, result)
}

// A field several entities spread has one declaration for them all, so its column is left alone, with a table on one of
// them too. An entity that spreads another's own fields reads that one's columns: a known false finding, on a row of an
// entity with no table.
func TestHandComparedCallerOnSpreadFields(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "spread fields", `
    shelf.keeperProfileId === account.profileId;
    closed.holderProfileId === account.profileId; // reported
}
declare const shelf: ShelfType;
declare const closed: ClosedLoanType;
export function last(): void {
`, nil)
}

// A column is a field handed to `entity`, and never a property of the same name in another literal of the same const.
func TestHandComparedCallerReadsColumnsFromTheFieldsAlone(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "a tag by a column's name", `
    crate.holderProfileId === account.profileId; // reported
    CrateEntitySchema.tags.holderProfileId === account.profileId;
}
import { CrateEntitySchema, type CrateType } from '@project/source/loan/Crate';
declare const crate: CrateType;
export function last(): void {
`, map[string]string{"source/loan/Crate.ts": `
import { Access, Caller } from '@nexus/source/api/Access';
import * as Schema from '@nexus/source/schema/Schema';
declare function tagged<Entity, Tags>(entity: Entity, tags: Tags): Entity & { readonly tags: Tags };
export const CrateEntitySchema = tagged(
    Schema.entity('Crate', { holderProfileId: Schema.text() }, { primaryKey: ['id'] }), { holderProfileId: 'a tag' });
export type CrateType = Schema.SchemaOutputType<typeof CrateEntitySchema>;
export const CrateAccess = Access.fromEntity(CrateEntitySchema, {
    namedBy: 'id', notFound: 'None', relationships: { Holder: { holderProfileId: Caller.profileId } },
});
`})
}

// Each of the caller's own goes with the columns held to that one, and with no other: a profile's id is never a
// device's, and an account's id is nothing `Caller` has.
func TestHandComparedCallerComparesLikeWithLike(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "each kind", `
    loan.holderProfileId === account.profileId; // reported
    loan.holderProfileId === account.accountId;
    loan.holderProfileId === context.accountId;
    loan.holderProfileId === request.deviceId;
    loan.holderProfileId === provenEmailAddressFromRequest(request);
    loan.emailAddress === account.profileId;
    lent.visit.deviceKey === account.profileId;
    lent.visit.deviceKey === account.accountId;
    loan.holderProfileId === (account.profileId ?? request.deviceId);
    loan.holderProfileId === account.getAccount().id;
    loan.holderProfileId === account.getAccount().personalProfileId;
    loan.holderProfileId === account.getProfile().name;
    loan.holderProfileId === account.getProfile().parent.id;
`, nil)
}

// An account's addresses are the caller's only where the account is, as their own context returns it.
func TestHandComparedCallerAsksWhoseAccountItIs(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "each account", `
    const own = account.getAccount();
    isUnderProvenPrimaryEmailAddress(account.getAccount(), loan.emailAddress); // reported
    isProvenEmailAddressOfAccount(own, loan.emailAddress); // reported
    isUnderProvenPrimaryEmailAddress(member, loan.emailAddress);
    isProvenEmailAddressOfAccount(found, loan.emailAddress);
    for(const each of [member]) { isProvenEmailAddressOfAccount(each, loan.emailAddress); }
    provenEmailAddressesFromAccount(member).includes(loan.emailAddress);
    loan.emailAddress === provenPrimaryEmailAddressFromAccount(member);
    (await emailAddressesOfAccountAlone(account.getAccount(), member)).includes(loan.emailAddress);
    loan.emailAddress === provenPrimaryEmailAddressFromAccount(printer.getAccount());
}
declare const member: HeldAccountInterface;
declare const found: HeldAccountInterface;
declare const printer: { getAccount(): HeldAccountInterface };
export function last(): void {
`, nil)
}

// A copy of a context can say another profile's id by the same name, so what is read of one is nobody's for certain.
func TestHandComparedCallerLeavesACopiedContext(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "a copy", `
    const person = { ...account };
    const another = { ...account, name: 'other' };
    const same = account;
    person.profileId = other.id;
    loan.holderProfileId === person.profileId;
    loan.holderProfileId === another.profileId;
    loan.holderProfileId === another.getProfile().id;
    isProvenEmailAddressOfAccount(another.getAccount(), loan.emailAddress);
    loan.holderProfileId === either.profileId;
    loan.holderProfileId === same.profileId; // reported
}
const copied = { ...({} as AccountContextInterface) };
declare const either: AccountContextInterface | typeof copied;
export function last(): void {
`, nil)
}

// A column is read by its own name. A type that renames its keys leads back to the same field, and says something else.
func TestHandComparedCallerReadsAColumnByItsOwnName(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "renamed keys", `
    change.nextHolderProfileId === account.profileId;
    turned.editedByProfileId === account.profileId;
    turned.holderProfileId === account.profileId;
    kept.holderProfileId === account.profileId; // reported
    moved.nextVisit.deviceKey === request.deviceId;
}
type NextType<Row> = { readonly [Name in keyof Row as `+"`next${Capitalize<Name & string>}`"+`]: Row[Name] };
type TurnedType<Row> = {
    readonly [Name in keyof Row as Name extends 'holderProfileId'
        ? 'editedByProfileId'
        : Name extends 'editedByProfileId' ? 'holderProfileId' : Name]: Row[Name];
};
type KeptType<Row> = { readonly [Name in keyof Row as Name extends 'id' ? never : Name]: Row[Name] };
declare const change: NextType<LoanType>;
declare const turned: TurnedType<LoanType>;
declare const kept: KeptType<LoanType>;
declare const moved: LoanType & NextType<{ visit: VisitType }>;
export function last(): void {
`, nil)
}

// The advice has to work: isCallerTo throws on a row that lacks the column or the link to it, so nothing is reported on
// a row that may.
func TestHandComparedCallerAsksOnlyWhatTheRowCanAnswer(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "rows that may lack the column", `
    picked.holderProfileId === account.profileId; // reported
    filter.holderProfileId === account.profileId;
    required.holderProfileId === account.profileId; // reported
    maybe?.holderProfileId === account.profileId; // reported
    unset.holderProfileId === account.profileId;
    lent.visit.deviceKey === request.deviceId; // reported
    unloaded.visit?.deviceKey === request.deviceId;
    perhaps.visit?.deviceKey === request.deviceId;
    none.visit?.deviceKey === request.deviceId; // reported
    short.visit.deviceKey === request.deviceId;
    loans.map(ownOf);
}
function ownOf<Row extends LoanType>(row: Row): boolean {
    return row.holderProfileId === account.profileId; // reported
}
declare const picked: Pick<LoanType, 'holderProfileId'>;
declare const filter: Partial<LoanType>;
declare const required: Required<Partial<LoanType>>;
declare const maybe: LoanType | null | undefined;
declare const unset: { [Name in keyof LoanType]: LoanType[Name] | undefined };
declare const unloaded: LoanType & { visit?: VisitType };
declare const perhaps: LoanType & { visit: VisitType | undefined };
declare const none: LoanType & { visit: VisitType | null };
declare const short: LoanType & { visit: Partial<VisitType> };
export function last(): void {
`, nil)
	// With no strict null checks a type holds no undefined, and what may be left out is known by its key alone.
	expectReportedLines(test, "a project that isn't strict", `
    filter.holderProfileId === account.profileId;
}
declare const filter: Partial<LoanType>;
export function last(): void {
`, map[string]string{"tsconfig.json": strings.Replace(handComparedTsconfig, `"strict": true`, `"strict": false`, 1)})
}

// A relationship that asks anything beside the column is another question: `isCallerTo` answers false for an ended loan
// whose holder the caller is, where the comparison is true. So only one that goes by the column alone counts.
func TestHandComparedCallerLeavesARelationshipThatAsksMore(test *testing.T) {
	test.Parallel()
	const own = "holderProfileId: Caller.profileId"
	const device = "deviceKey: Caller.deviceId"
	const linked = "Access.linked(VisitEntitySchema, "
	for name, row := range map[string]struct {
		relationships string
		isReported    bool
	}{
		"the column alone":            {"Holder: { " + own + " }", true},
		"a status beside it":          {"Holder: { " + own + ", status: 'Active' }", false},
		"a null beside it":            {"Holder: { " + own + ", sponsorProfileId: null }", false},
		"a list beside it":            {"Holder: { isGift: { inArray: [true] }, " + own + " }", false},
		"another of the caller's own": {"Holder: { " + own + ", sponsorProfileId: Caller.profileId }", false},
		"a link beside it":            {"Holder: { " + own + ", visit: " + linked + "{ id: 'desk' }) }", false},
		"a link's column alone":       {"Guest: { visit: " + linked + "{ " + device + " }) }", true},
		"a null beside the link": {
			"Guest: { holderProfileId: null, visit: " + linked + "{ " + device + " }) }", false,
		},
		"another column within a link": {"Guest: { visit: " + linked + "{ " + device + ", id: 'desk' }) }", false},
		"a link's column nobody's":     {"Guest: { visit: " + linked + "{ deviceKey: 'desk' }) }", false},
		"a link with a part unread":    {"Guest: { visit: " + linked + "{ " + device + ", ...more }) }", false},
		"one that asks more beside one": {
			"Ended: { " + own + ", isGift: true }, Holder: { " + own + " }", true,
		},
	} {
		source := "    loan.holderProfileId === account.profileId;"
		if strings.HasPrefix(row.relationships, "Guest") {
			source = "    lent.visit.deviceKey === request.deviceId;"
		}
		result := handComparedRun(test, source, map[string]string{handComparedTablesFile: `
import { Access, Caller } from '@nexus/source/api/Access';
import { LoanEntitySchema, VisitEntitySchema } from '@project/source/loan/Entities';
declare const more: object;
export const LoanAccess = Access.fromEntity(LoanEntitySchema, {
    namedBy: 'id', notFound: 'LoanNotFound', relationships: { ` + row.relationships + ` },
});
`})
		if (len(result.Diagnostics) == 1) != row.isReported || len(result.Diagnostics) > 1 {
			test.Errorf("%s: %d findings, want one to be %t", name, len(result.Diagnostics), row.isReported)
			continue
		}
		if row.isReported && strings.Contains(result.Diagnostics[0].Message.Description, "LoanAccess.Ended") {
			test.Errorf("%s: the message names the one that asks more: %s", name,
				result.Diagnostics[0].Message.Description)
		}
	}
}

// A linked column says who somebody is to what has the link, so it counts only as it is read through the link, from a
// row of the table's own entity: one with a column written in the entity's fields, by the column's own name.
func TestHandComparedCallerReadsALinkedColumnThroughItsLink(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "a visit", `
    const came = lent.visit;
    const { visit: taken } = lent;
    const { visit: { deviceKey } } = lent;
    lent.visit.deviceKey === request.deviceId; // reported
    lent['visit'].deviceKey === request.deviceId; // reported
    came.deviceKey === request.deviceId; // reported
    taken.deviceKey === request.deviceId; // reported
    deviceKey === request.deviceId; // reported
    visit.deviceKey === request.deviceId;
    visits.filter((each) => each.deviceKey === request.deviceId);
    for(const { deviceKey: key } of visits) { key === request.deviceId; }
    both.other.deviceKey === request.deviceId;
    reviewed.visit.deviceKey === request.deviceId;
    next.visit.deviceKey === request.deviceId;
}
declare const next: { [Name in keyof LoanType as `+"`next${Name}`"+`]: LoanType[Name] } & { visit: VisitType };
declare const visits: readonly VisitType[];
declare const both: LoanType & { visit: VisitType; other: VisitType };
declare const reviewed: ReviewType & { visit: VisitType };
export function last(): void {
`, nil)
}

// A function the file keeps to itself is followed one step, and the finding is at the call that hands it the caller's
// own. The same function handed somebody else's id is right there.
func TestHandComparedCallerFollowsAHelperOneStep(test *testing.T) {
	test.Parallel()
	expectReportedLines(test, "a helper", `
    isMine(loan, account.profileId); // reported
    isMine(loan, review.id);
    isMine(loan, orDefault);
    isHeldBy(account.profileId, loan); // reported
    keptByExpression(account.profileId, loan); // reported
    someMine(loans, account.profileId); // reported
    isAt(loan, provenEmailAddressFromRequest(request)); // reported
    isAmong(loan, provenEmailAddressesFromAccount(account.getAccount())); // reported
    isMine(loan, request.deviceId ?? '');
    isExported(loan, account.profileId);
    isListed(loan, account.profileId);
    isDefault(loan, account.profileId);
    twoSteps(loan, account.profileId);
    isWritten(loan, account.profileId);
    isEditor(loan, account.profileId);
    ofRest(account.profileId);
    isMine(...([loan, account.profileId] as const));
    isNoted(...([loan, review.id] as const), account.profileId);
    isBetween(loan, account.profileId, review.id);
    movable(loan, account.profileId);
    isOfRestated(loan, account.profileId);
    isOfAccount(loan, account.getAccount());
}
declare const orDefault: string;
function isMine(held: LoanType, profileId: string): boolean {
    return held.holderProfileId === profileId;
}
const isHeldBy = function(profileId: string, held: LoanType): boolean {
    const asked = profileId;
    if(held.isGift) { return false; }
    return held.holderProfileId === asked;
};
const keptByExpression = (profileId: string, held: LoanType): boolean => held.holderProfileId === profileId;
function someMine(all: readonly LoanType[], profileId: string): boolean {
    return all.some((each) => each.holderProfileId === profileId);
}
function isAt(held: LoanType, emailAddress: string): boolean {
    return isSameEmailAddress(held.emailAddress, emailAddress);
}
function isAmong(held: LoanType, emailAddresses: readonly string[]): boolean {
    return emailAddresses.includes(held.emailAddress);
}
export function isExported(held: LoanType, profileId: string): boolean {
    return held.holderProfileId === profileId;
}
function isListed(held: LoanType, profileId: string): boolean {
    return held.holderProfileId === profileId;
}
export { isListed as isListedElsewhere };
const isDefault = (held: LoanType, profileId: string): boolean => held.holderProfileId === profileId;
export default isDefault;
function twoSteps(held: LoanType, profileId: string): boolean {
    return isMine(held, profileId);
}
function isWritten(held: LoanType, profileId: string): boolean {
    profileId = held.id;
    return held.holderProfileId === profileId;
}
function isEditor(held: LoanType, profileId: string): boolean {
    return held.editedByProfileId === profileId;
}
function ofRest(...profileIds: string[]): boolean {
    return profileIds.includes(loan.holderProfileId ?? '');
}
function isNoted(held: LoanType, profileId: string, note: string): boolean {
    return held.holderProfileId === profileId && note !== '';
}
function isBetween(held: LoanType, actorId: string, profileId: string): boolean {
    return held.holderProfileId === profileId && actorId !== '';
}
function isOfRestated(held: { holderProfileId: string | null }, profileId: string): boolean {
    return held.holderProfileId === profileId;
}
function isOfAccount(held: LoanType, own: HeldAccountInterface): boolean {
    return isProvenEmailAddressOfAccount(own, held.emailAddress);
}
let movable = (held: LoanType, profileId: string): boolean => held.holderProfileId === profileId;
movable = isEditor;
export function last(): void {
`, nil)
}

// handComparedMessage's words, whole: a column of the table's own, one of two relationships, one taken by a
// destructuring, one known through a link, with what has the row and with nothing that names it, and a helper's.
func TestHandComparedCallerSaysWhatToAsk(test *testing.T) {
	test.Parallel()
	opening := func(column string) string {
		return "This compares `" + column + "` with what is the caller's own by hand. An access table already says " +
			"who somebody is by that column: "
	}
	const drift = ". Said twice, the two can drift apart. Ask `await request.isCallerTo("
	twice := strings.Replace(handComparedTables, "Sponsor: {",
		"Reader: { holderProfileId: Caller.profileId }, Sponsor: {", 1)
	for name, row := range map[string]struct {
		source string
		tables string
		want   string
	}{
		"a column of its own": {
			source: "    loan.holderProfileId === account.profileId;", tables: handComparedTables,
			want: opening("loan.holderProfileId") + "`LoanAccess.Holder`" + drift +
				"LoanAccess.Holder, loan)` instead, with the relationship meant here.",
		},
		"a row reached by a path": {
			source: "    mapping.loan?.holderProfileId === account.profileId;\n}\n" +
				"declare const mapping: { loan?: LoanType };\nexport function last(): void {",
			tables: handComparedTables,
			want: opening("mapping.loan?.holderProfileId") + "`LoanAccess.Holder`" + drift +
				"LoanAccess.Holder, mapping.loan)` instead, with the relationship meant here.",
		},
		"two relationships": {
			source: "    loan.holderProfileId === account.profileId;", tables: twice,
			want: opening("loan.holderProfileId") + "`LoanAccess.Holder`, `LoanAccess.Reader`" + drift +
				"LoanAccess.Holder, loan)` instead, with the relationship meant here.",
		},
		"a destructured column": {
			source: "    const { holderProfileId: held } = loan;\n    held === account.profileId;",
			tables: handComparedTables,
			want: opening("holderProfileId") + "`LoanAccess.Holder`" + drift +
				"LoanAccess.Holder, found)` instead, with the relationship meant here.",
		},
		"a column of a row a call returns": {
			source: "    (await find({}))!.holderProfileId === account.profileId;", tables: handComparedTables,
			want: opening("holderProfileId") + "`LoanAccess.Holder`" + drift +
				"LoanAccess.Holder, found)` instead, with the relationship meant here.",
		},
		"through a link": {
			source: "    wide.visit.deviceKey === request.deviceId;\n}\n" +
				"declare const wide: LoanType & { visit: VisitType };\nexport function last(): void {",
			tables: handComparedTables,
			want: opening("wide.visit.deviceKey") + "`LoanAccess.Guest` (through its `visit`)" + drift +
				"LoanAccess.Guest, wide)` instead, handing it what has this row as its `visit`.",
		},
		"through a link a const holds": {
			source: "    const came = lent.visit;\n    came.deviceKey === request.deviceId;",
			tables: handComparedTables,
			want: opening("came.deviceKey") + "`LoanAccess.Guest` (through its `visit`)" + drift +
				"LoanAccess.Guest, lent)` instead, handing it what has this row as its `visit`.",
		},
		"through a link a destructuring takes": {
			source: "    const { visit: { deviceKey } } = lent;\n    deviceKey === request.deviceId;",
			tables: handComparedTables,
			want: opening("deviceKey") + "`LoanAccess.Guest` (through its `visit`)" + drift +
				"LoanAccess.Guest, found)` instead, handing it what has this row as its `visit`.",
		},
		"a name that is no identifier": {
			source: "    loan.holderProfileId === account.profileId;",
			tables: strings.Replace(handComparedTables, "Holder: {", "'Lent \\'Out\\' To': {", 1),
			want: opening("loan.holderProfileId") + "`LoanAccess['Lent \\'Out\\' To']`" + drift +
				"LoanAccess['Lent \\'Out\\' To'], loan)` instead, with the relationship meant here.",
		},
		"a helper": {
			source: "    isMine(loan, account.profileId);\n}\n" +
				"function isMine(held: LoanType, id: string): boolean {\n    return held.holderProfileId === id;",
			tables: handComparedTables,
			want: "`isMine` compares `held.holderProfileId` with what is the caller's own, which this call hands it. " +
				"An access table already says who somebody is by that column: `LoanAccess.Holder`" + drift +
				"LoanAccess.Holder, ...)` here instead, with the relationship meant and what was found.",
		},
	} {
		result := handComparedRun(test, row.source, map[string]string{handComparedTablesFile: row.tables})
		if len(result.Diagnostics) != 1 {
			test.Errorf("%s: %d findings, want 1", name, len(result.Diagnostics))
			continue
		}
		if got := result.Diagnostics[0].Message.Description; got != row.want {
			test.Errorf("%s: the message is\n%s\nwant\n%s", name, got, row.want)
			continue
		}
		rule_testing.RecordAssertedCase(test, result)
	}
}

// Base's files can move to any folder of Base's, and Nexus's to any of Nexus's: each name is known by the library that
// declares it.
func TestHandComparedCallerFollowsALibrarysFoldersWhenTheyMove(test *testing.T) {
	test.Parallel()
	files := handComparedFiles(`
    loan.holderProfileId === account.profileId; // reported
    lent.visit.deviceKey === request.deviceId; // reported
    isSameEmailAddress(loan.emailAddress, provenEmailAddressFromRequest(request)); // reported
`, nil)
	moved := map[string]string{}
	renames := strings.NewReplacer(
		"base/source/foundation/access-control/", "base/source/access/",
		"base/source/foundation/api/", "base/source/served/",
		"nexus/source/api/", "nexus/source/access/table/",
		"nexus/source/schema/", "nexus/source/shape/",
		"nexus/source/email/", "nexus/source/address/",
	)
	for name, text := range files {
		moved[renames.Replace(name)] = renames.Replace(text)
	}
	if moved["libraries/base/source/access/SessionContext.ts"] == "" || len(moved) != len(files) {
		test.Fatal("the files didn't move, so this proves nothing")
	}
	for name, project := range map[string]map[string]string{"before": files, "after": moved} {
		result := rule_testing.RunTypedFiles(test, ConsistencyNoHandComparedCaller, project, handComparedSubject)
		if len(result.Diagnostics) != 3 {
			test.Errorf("%s: %d findings, want 3", name, len(result.Diagnostics))
		}
	}
}

// A table is read however it is written: the entity through a re-export, a renamed import or a const of hints, the
// relationships in a const or spread, and Nexus's own functions by another name.
func TestHandComparedCallerReadsATableHoweverItIsWritten(test *testing.T) {
	test.Parallel()
	const comparison = "    loan.holderProfileId === account.profileId;"
	table := func(imports string, call string) string {
		return "import { Access, Caller } from '@nexus/source/api/Access';\n" + imports + "\n" + call + "\n"
	}
	const said = "{ namedBy: 'id', notFound: 'None', relationships: { Holder: { holderProfileId: Caller.profileId } } }"
	const entity = "import { LoanEntitySchema } from '@project/source/loan/Entities';"
	for name, row := range map[string]struct {
		files map[string]string
		// isUnread is a table the rule reads nothing from.
		isUnread bool
	}{
		"not exported": {files: map[string]string{
			handComparedTablesFile: table(entity, "const LoanAccess = Access.fromEntity(LoanEntitySchema, "+said+
				");\nvoid LoanAccess;"),
		}},
		"an entity through a star re-export and a renamed one": {files: map[string]string{
			"source/loan/Barrel.ts": "export * from './Entities';\n",
			"source/loan/Named.ts":  "export { LoanEntitySchema as Lent } from './Barrel';\n",
			handComparedTablesFile: table("import { Lent as Held } from '@project/source/loan/Named';",
				"export const LoanAccess = Access.fromEntity(Held, "+said+");"),
		}},
		"an entity by its module's namespace": {files: map[string]string{
			handComparedTablesFile: table("import * as Entities from '@project/source/loan/Entities';",
				"export const LoanAccess = Access.fromEntity(Entities.LoanEntitySchema, "+said+");"),
		}},
		"an entity a const gives hints": {files: map[string]string{
			"source/loan/Hinted.ts": "import { withStorageHints } from '@nexus/source/data/EntityStorage';\n" + entity +
				"\nexport const HintedSchema = withStorageHints(LoanEntitySchema, {});\n",
			handComparedTablesFile: table("import { HintedSchema } from '@project/source/loan/Hinted';",
				"export const LoanAccess = Access.fromEntity(HintedSchema, "+said+");"),
		}},
		"relationships in a const, and one spread": {files: map[string]string{
			handComparedTablesFile: table(entity, "const held = { holderProfileId: Caller.profileId } as const;\n"+
				"const relationships = { Holder: { ...held } };\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+
				"{ namedBy: 'id', notFound: 'None', relationships } satisfies object);"),
		}},
		"what is the caller's in a const of the column's name": {files: map[string]string{
			handComparedTablesFile: table(entity, "const holderProfileId = Caller.profileId;\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+
				"{ namedBy: 'id', notFound: 'None', relationships: { Holder: { holderProfileId } } });"),
		}},
		"Nexus's function by its own name": {files: map[string]string{
			handComparedTablesFile: "import { accessFromEntity as made, Caller as Ours } from " +
				"'@nexus/source/api/Access';\n" + entity + "\nexport const LoanAccess = made(LoanEntitySchema, " +
				strings.Replace(said, "Caller.", "Ours.", 1) + ");\n",
		}},
		"held to something that isn't the caller's own": {isUnread: true, files: map[string]string{
			handComparedTablesFile: table(entity, "export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+
				"{ namedBy: 'id', notFound: 'None', "+
				"relationships: { Gift: { isGift: true, holderProfileId: null } } });"),
		}},
		"another key of the table than its relationships": {isUnread: true, files: map[string]string{
			handComparedTablesFile: table(entity, "export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+
				"{ namedBy: 'id', notFound: 'None', relationships: {}, "+
				"groups: { Holders: { holderProfileId: Caller.profileId } } } as never);"),
		}},
		"a column a spread held, let go of after it": {isUnread: true, files: map[string]string{
			handComparedTablesFile: table(entity, "const held = { holderProfileId: Caller.profileId };\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, { namedBy: 'id', notFound: 'None', "+
				"relationships: { Holder: { ...held, holderProfileId: null } } });"),
		}},
		"a relationship with a part nobody can read": {isUnread: true, files: map[string]string{
			handComparedTablesFile: table(entity, "declare const more: object;\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, { namedBy: 'id', notFound: 'None', "+
				"relationships: { Holder: { holderProfileId: Caller.profileId, ...more } } });"),
		}},
		"a relationship with a name worked out": {isUnread: true, files: map[string]string{
			handComparedTablesFile: table(entity, "const name = 'isGift';\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, { namedBy: 'id', notFound: 'None', "+
				"relationships: { Holder: { holderProfileId: Caller.profileId, [name]: true } } });"),
		}},
		"a project's own Caller": {isUnread: true, files: map[string]string{
			handComparedTablesFile: strings.Replace(table(entity, "const Caller = { profileId: 'nobody' };\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+said+");"),
				"Access, Caller", "Access", 1),
		}},
		"a project's own Access": {isUnread: true, files: map[string]string{
			handComparedTablesFile: strings.Replace(table(entity, "const Access = { fromEntity: (entity: object, "+
				"said: object) => ({ entity, said }) };\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+said+");"),
				"Access, Caller", "Caller", 1),
		}},
		"a table in a test": {isUnread: true, files: map[string]string{
			handComparedTablesFile: "",
			"source/loan/tests/LoanAccess.Test.ts": table(entity,
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+said+");"),
		}},
		"modules that export each other's in a circle": {isUnread: true, files: map[string]string{
			"source/loan/One.ts": "export { Loop } from './Two';\n",
			"source/loan/Two.ts": "export { Loop } from './One';\n",
			handComparedTablesFile: table("// @ts-expect-error the two lead nowhere\nimport { Loop } from './One';",
				"export const LoanAccess = Access.fromEntity(Loop, "+said+");"),
		}},
		"a const read in its own initializer": {isUnread: true, files: map[string]string{
			handComparedTablesFile: table(entity, "const relationships: object = { ...relationships };\n"+
				"export const LoanAccess = Access.fromEntity(LoanEntitySchema, "+
				"{ namedBy: 'id', notFound: 'None', relationships } as never);"),
		}},
	} {
		result := handComparedRun(test, comparison, row.files)
		want := 1
		if row.isUnread {
			want = 0
		}
		if len(result.Diagnostics) != want {
			test.Errorf("%s: %d findings, want %d", name, len(result.Diagnostics), want)
		}
	}
}

// Two tables that go by one column are named by their files' paths, never by the order the program loaded them in, and
// a relationship said twice is named once.
func TestHandComparedCallerNamesTablesByTheirFiles(test *testing.T) {
	test.Parallel()
	table := func(name string) string {
		return strings.Replace(handComparedTables, "const LoanAccess", "const "+name, 1)
	}
	for name, changes := range map[string]map[string]string{
		"loaded in order": {
			handComparedTablesFile: table("Second"), "source/loan/A.ts": table("First"),
		},
		"loaded the other way round": {
			handComparedTablesFile: table("Second"), "source/loan/A.ts": table("First"),
			"source/loan/0.ts": "export * from './LoanAccess';\n",
		},
	} {
		result := handComparedRun(test, "    loan.holderProfileId === account.profileId;", changes)
		if len(result.Diagnostics) != 1 {
			test.Errorf("%s: %d findings, want 1", name, len(result.Diagnostics))
			continue
		}
		if got := result.Diagnostics[0].Message.Description; !strings.Contains(got,
			"column: `First.Holder`, `Second.Holder`. Said twice") {
			test.Errorf("%s: the message is %s", name, got)
		}
	}
}

// Test material is never judged, nor a JavaScript file: the same comparison reports in the file beside them.
func TestHandComparedCallerJudgesTheProductsTypeScript(test *testing.T) {
	test.Parallel()
	const source = "    return loan.holderProfileId === account.profileId;"
	files := handComparedFiles(source, nil)
	for name, want := range map[string]int{
		handComparedSubject:                     1,
		"source/loan/tests/LoanService.Test.ts": 0,
		"source/loan/tests/LoanFixtures.ts":     0,
	} {
		project := maps.Clone(files)
		project[name] = files[handComparedSubject]
		result := rule_testing.RunTypedFiles(test, ConsistencyNoHandComparedCaller, project, name)
		if len(result.Diagnostics) != want {
			test.Errorf("%s: %d findings, want %d", name, len(result.Diagnostics), want)
		}
	}
	script := maps.Clone(files)
	script["source/loan/Script.js"] = "/** @param {import('./Entities').LoanType} loan\n" +
		" * @param {import('@base/source/foundation/access-control/SessionContext').AccountContextInterface}" +
		" account\n" +
		" */\n" +
		"export function isMine(loan, account) { return loan.holderProfileId === account.profileId; }\n"
	// Counted here and not by ExpectClean, which would show it to a reader as the way to write one.
	if result := rule_testing.RunTypedFiles(test, ConsistencyNoHandComparedCaller, script,
		"source/loan/Script.js"); len(result.Diagnostics) != 0 {
		test.Errorf("a JavaScript file: %d findings, want none", len(result.Diagnostics))
	}
}

// Each name the caller's own is read by keeps a file judged, written out here so that one forgotten in the rule is
// seen. It is a name or a string of the file's, never part of a longer one or a word in a comment.
func TestHandComparedCallerJudgesAFileByItsNames(test *testing.T) {
	test.Parallel()
	declines := func(source string) bool {
		return ConsistencyNoHandComparedCaller.FindsNothingIn(
			rule_testing.Run(test, ConsistencyNoHandComparedCaller, "Names.ts", source).SourceFile)
	}
	for _, name := range []string{
		"profileId", "actorId", "deviceId", "getProfile", "heldDeviceIdFromRequest", "provenEmailAddressFromRequest",
		"provenEmailAddressesFromAccount", "provenPrimaryEmailAddressFromAccount", "emailAddressesOfAccountAlone",
		"isProvenEmailAddressOfAccount", "isUnderProvenPrimaryEmailAddress", "fromEntity", "accessFromEntity",
	} {
		for _, source := range []string{
			"export const read = held." + name + ";", "export const read = held['" + name + "'];",
			"export { " + name + " as other } from './Held';",
		} {
			if declines(source) {
				test.Errorf("a file that reads %s is never judged: %s", name, source)
			}
		}
	}
	if !declines("// The profileId of the caller.\nexport const isSame = loan.holderProfileId === visit.deviceKey;") {
		test.Error("a file with none of the names is judged")
	}
}

// A function of Base's that another file gives a name of its own is found by what declares it, but only in a file that
// is judged for another name: a known limit.
func TestHandComparedCallerMissesARenamedFunctionAlone(test *testing.T) {
	test.Parallel()
	for beside, want := range map[string]int{"": 0, "export type { AccountContextInterface as profileId } from " +
		"'@base/source/foundation/access-control/SessionContext';\n": 1} {
		result := handComparedRun(test, "", map[string]string{
			"source/Renamed.ts": "export { heldDeviceIdFromRequest as deviceOf } from " +
				"'@base/source/foundation/api/BaseApiImplement';\n",
			handComparedSubject: beside + "import { deviceOf } from '@project/source/Renamed';\n" +
				"import type { LoanType, VisitType } from '@project/source/loan/Entities';\n" +
				"export const isHere = (lent: LoanType & { visit: VisitType }, " +
				"request: Parameters<typeof deviceOf>[0]) =>\n    lent.visit.deviceKey === deviceOf(request);\n",
		})
		if len(result.Diagnostics) != want {
			test.Errorf("beside %q: %d findings, want %d", beside, len(result.Diagnostics), want)
		}
	}
}

// A project whose table could be judged by, and whose Base declares none of the names the caller's own is known by,
// says it was skipped. One with no table, and one with no Base, have nothing to say.
func TestHandComparedCallerSaysItWasSkipped(test *testing.T) {
	test.Parallel()
	// A project that takes only a clock from Base, and compares with a name of its own.
	const subject = "import type { LoanType } from '@project/source/loan/Entities';\n" +
		"import { now } from '@base/source/Clock';\n" +
		"export const isMine = (loan: LoanType, profileId: string) => loan.holderProfileId === profileId && now();\n"
	for name, row := range map[string]struct {
		changes   map[string]string
		isSkipped bool
	}{
		"a table and none of the names": {isSkipped: true},
		"a table and one of the names":  {changes: map[string]string{handComparedSessionFile: handComparedSession}},
		"a table's own file, with no other word": {isSkipped: true, changes: map[string]string{
			handComparedSubject: "import { Access } from '@nexus/source/api/Access';\n" +
				"import { AddressToActBy } from '@project/source/loan/AddressToActBy';\n" +
				"import { LoanEntitySchema } from '@project/source/loan/Entities';\n" +
				"export const Lent = Access.fromEntity(LoanEntitySchema, { namedBy: 'id', notFound: 'None', " +
				"relationships: { Recipient: { emailAddress: AddressToActBy } } });\n",
		}},
		"none of the names and no table": {changes: map[string]string{handComparedTablesFile: ""}},
		"a table and no Base": {changes: map[string]string{
			"libraries/base/source/Clock.ts": "", "source/Clock.ts": "export const now = () => true;\n",
			handComparedSubject: strings.Replace(subject, "@base/source/Clock", "@project/source/Clock", 1),
		}},
	} {
		changes := map[string]string{
			handComparedSessionFile: "", handComparedRequestFile: "",
			"libraries/base/source/Clock.ts": "export const now = () => true;\n",
			handComparedSubject:              subject,
		}
		maps.Copy(changes, row.changes)
		result := handComparedRun(test, "", changes)
		// Counted here and not by ExpectClean, which would show a skipped project to a reader as clean code.
		if len(result.Diagnostics) != 0 {
			test.Errorf("%s: %d findings, want none", name, len(result.Diagnostics))
		}
		skipped := slices.ContainsFunc(slices.Collect(maps.Keys(result.Notes)), func(note string) bool {
			return note == "skipped: the project has an access table, and Base declares no name the caller's own is "+
				"known by"
		})
		if skipped != row.isSkipped || !row.isSkipped && len(result.Notes) != 0 {
			test.Errorf("%s: the notes are %v, want it skipped to be %t", name, result.Notes, row.isSkipped)
		}
	}
}
