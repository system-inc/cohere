package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Where the fixture's `paths` map the Nexus modules a boolean field's schema is written with.
const (
	instructionInterfaceFile = "libraries/nexus/source/schema/SchemaInterface.ts"
	instructionBooleanFile   = "libraries/nexus/source/schema/BooleanSchema.ts"
	instructionLiteralFile   = "libraries/nexus/source/schema/LiteralSchema.ts"
	instructionObjectFile    = "libraries/nexus/source/schema/ObjectSchema.ts"
	instructionBuildersFile  = "libraries/nexus/source/schema/Schema.ts"
)

// instructionInterface is Nexus's SchemaInterface module as far as a type is read through it.
const instructionInterface = `export interface SchemaInterface<Output, Input = unknown> {
    readonly typeName: string;
    readonly decode: (value: unknown) => Output;
    readonly getDefault: () => Input | undefined;
    readonly optional: () => SchemaInterface<Output | undefined, Input | undefined>;
}
export type SchemaOutputType<Schema> = Schema extends SchemaInterface<infer Output> ? Output : never;
export type SchemaInputType<Schema> =
    Schema extends SchemaInterface<infer Output, infer Input>
        ? Input | (undefined extends Output ? undefined : never)
        : never;
`

// instructionBoolean is Nexus's BooleanSchema, each modifier answering the class. A row whose Nexus has no mark cuts
// the line that declares it.
const instructionBoolean = `import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export abstract class BaseSchema<Output, Self> implements SchemaInterface<Output, Output> {
    readonly typeName = 'base';
    abstract readonly decode: (value: unknown) => Output;
    abstract readonly getDefault: () => Output | undefined;
    abstract readonly optional: () => SchemaInterface<Output | undefined, Output | undefined>;
    protected abstract make(): Self;
    default(value: Output): Self { void value; return this.make(); }
    description(text: string): Self { void text; return this.make(); }
}
export class BooleanSchema<Admitted extends null | undefined = never>
    extends BaseSchema<boolean | Admitted, BooleanSchema<Admitted>> {
    readonly decode = (value: unknown): boolean | Admitted => value === true;
    readonly getDefault = (): boolean | Admitted | undefined => undefined;
    readonly optional = (): BooleanSchema<Admitted | undefined> => new BooleanSchema<Admitted | undefined>();
    protected make(): BooleanSchema<Admitted> { return new BooleanSchema<Admitted>(); }
    nullable(): BooleanSchema<Admitted | null> { return new BooleanSchema<Admitted | null>(); }
    required(): BooleanSchema<never> { return new BooleanSchema<never>(); }
    instruction(): BooleanSchema<Admitted> { return new BooleanSchema<Admitted>(); }
}
`

// instructionLiteralMethod is the lines that declare a literal's mark, which a Nexus without it lacks.
const instructionLiteralMethod = `    instruction<BooleanValue extends boolean>(
        this: LiteralSchema<BooleanValue, Admitted>,
    ): LiteralSchema<BooleanValue, Admitted>;
`

// instructionLiteral is Nexus's LiteralSchema as far as a chain is read through it. Every literal has the mark's
// method, and only one whose every value is a boolean fits its `this`.
const instructionLiteral = `import { BaseSchema } from '@nexus/source/schema/BooleanSchema';
export type LiteralValueType = string | number | boolean | null;
export declare class LiteralSchema<Value extends LiteralValueType, Admitted extends null | undefined = never>
    extends BaseSchema<Value | Admitted, LiteralSchema<Value, Admitted>> {
    readonly values: readonly Value[];
    readonly decode: (value: unknown) => Value | Admitted;
    readonly getDefault: () => Value | Admitted | undefined;
    readonly optional: () => LiteralSchema<Value, Admitted | undefined>;
    protected make(): LiteralSchema<Value, Admitted>;
    nullable(): LiteralSchema<Value, Admitted | null>;
    in<const Taken extends Value>(values: readonly Taken[]): LiteralSchema<Taken, Admitted>;
` + instructionLiteralMethod + `}
`

// instructionObject is Nexus's object schema with the types its keys are read through, copied as Nexus writes them
// (ObjectSchema.ts and ObjectFieldsBuilds.ts): an output's `as` clauses and the flattening over them, a merge's
// Omit and Pick, and a partial's fields.
const instructionObject = `import type { SchemaInputType, SchemaInterface, SchemaOutputType } from '@nexus/source/schema/SchemaInterface';
export type ObjectFieldsType = Readonly<Record<string, SchemaInterface<unknown>>>;
type FlattenedObjectType<ObjectType> = { [Key in keyof ObjectType]: ObjectType[Key] };
export type ObjectSchemaOutputType<Fields extends ObjectFieldsType> = FlattenedObjectType<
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
export type ObjectSchemaInputType<Fields extends ObjectFieldsType> = FlattenedObjectType<
    {
        [Key in keyof Fields as undefined extends SchemaInputType<Fields[Key]> ? never : Key]: SchemaInputType<
            Fields[Key]
        >;
    } & {
        [Key in keyof Fields as undefined extends SchemaInputType<Fields[Key]> ? Key : never]?: SchemaInputType<
            Fields[Key]
        >;
    }
>;
export type PartialObjectFieldsType<Fields extends ObjectFieldsType> = {
    [Key in keyof Fields]: SchemaInterface<SchemaOutputType<Fields[Key]> | undefined>;
};
type RequiredKeysType<ObjectType> = {
    [Key in keyof ObjectType]-?: object extends Pick<ObjectType, Key> ? never : Key;
}[keyof ObjectType];
type OptionalKeysType<ObjectType> = Exclude<keyof ObjectType, RequiredKeysType<ObjectType>>;
export type MergedFieldsType<Fields, Additional> = Omit<Fields, keyof Additional> &
    Pick<Additional, RequiredKeysType<Additional>> & {
        [Key in keyof Pick<Fields, Extract<OptionalKeysType<Additional>, keyof Fields>>]:
            Fields[Key] | Exclude<Additional[Key], undefined>;
    } & {
        [Key in Exclude<OptionalKeysType<Additional>, keyof Fields>]?: Additional[Key];
    };
export declare class ObjectSchema<Fields extends ObjectFieldsType>
    implements SchemaInterface<ObjectSchemaOutputType<Fields>, ObjectSchemaInputType<Fields>> {
    get fields(): Fields;
    readonly typeName: string;
    readonly decode: (value: unknown) => ObjectSchemaOutputType<Fields>;
    readonly getDefault: () => ObjectSchemaInputType<Fields> | undefined;
    readonly optional: () => SchemaInterface<
        ObjectSchemaOutputType<Fields> | undefined, ObjectSchemaInputType<Fields> | undefined>;
    merge<Additional extends ObjectFieldsType>(fields: Additional): ObjectSchema<MergedFieldsType<Fields, Additional>>;
    partial(): ObjectSchema<PartialObjectFieldsType<Fields>>;
}
`

// instructionBuilders is Nexus's Schema module, the builders a file writes a field with.
const instructionBuilders = `import { BooleanSchema } from '@nexus/source/schema/BooleanSchema';
import type { LiteralSchema, LiteralValueType } from '@nexus/source/schema/LiteralSchema';
import type { ObjectFieldsType, ObjectSchema } from '@nexus/source/schema/ObjectSchema';
export function boolean(): BooleanSchema { return new BooleanSchema(); }
export declare function literal<const Value extends LiteralValueType>(...values: Value[]): LiteralSchema<Value>;
export declare function input<Fields extends ObjectFieldsType>(fields: Fields): ObjectSchema<Fields>;
export declare function output<Fields extends ObjectFieldsType>(fields: Fields): ObjectSchema<Fields>;
export declare function entity<Fields extends ObjectFieldsType>(name: string, fields: Fields): ObjectSchema<Fields>;
`

// instructionHeader is the imports every subject writes a field and its type with.
const instructionHeader = `import * as Schema from '@nexus/source/schema/Schema';
import type { SchemaInputType, SchemaOutputType } from '@nexus/source/schema/SchemaInterface';
`

// instructionFixture is a project that reaches Nexus by its alias, holding the subject after the header, a Fields
// object of another file, and Nexus's schema modules, their BooleanSchema given.
func instructionFixture(booleanSchema string, source string) map[string]string {
	return map[string]string{
		"subject.ts": instructionHeader + source,
		"BillingFields.ts": `import * as Schema from '@nexus/source/schema/Schema';
export const pauseSchema = Schema.boolean().instruction();
export const BillingFields = {
    pause: Schema.boolean().instruction(),
    isPaused: Schema.boolean(),
};
`,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], "types": [], ` +
			`"module": "ESNext", "moduleResolution": "bundler", ` +
			`"paths": { "@nexus/*": ["./libraries/nexus/*"] } }, "include": ["**/*.ts"] }`,
		instructionInterfaceFile: instructionInterface,
		instructionBooleanFile:   booleanSchema,
		instructionLiteralFile:   instructionLiteral,
		instructionObjectFile:    instructionObject,
		instructionBuildersFile:  instructionBuilders,
	}
}

// expectInstructionReports runs the rule on the subject and asserts its findings, each as its message id and the text
// of its range.
func expectInstructionReports(test *testing.T, files map[string]string, want []string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireBooleanName, files, "subject.ts")
	reported := []string{}
	for _, diagnostic := range result.Diagnostics {
		reported = append(reported, diagnostic.Message.Id+" "+
			strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
	}
	if !slices.Equal(reported, want) {
		test.Fatalf("got %q, want %q", reported, want)
	}
	if len(want) == 0 {
		rule_testing.ExpectClean(test, result)
		return
	}
	wantIds := []string{}
	for _, finding := range want {
		wantIds = append(wantIds, strings.Fields(finding)[0])
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
}

// instructionCase is one row: its source after the header, and the findings it gives.
type instructionCase struct {
	name   string
	source string
	want   []string
}

// runInstructionCases runs each row against today's Nexus as its own parallel subtest.
func runInstructionCases(test *testing.T, cases []instructionCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectInstructionReports(test, instructionFixture(instructionBoolean, row.source), row.want)
		})
	}
}

// instructionJob is an entity holding an instruction beside state, and the types its rows are read as.
const instructionJob = `const JobEntitySchema = Schema.entity('Job', {
    bearerSession: Schema.boolean().instruction().default(true),
    holdSend: Schema.boolean().optional().instruction().nullable(),
    isDone: Schema.boolean(),
});
type JobType = SchemaOutputType<typeof JobEntitySchema>;
type JobInputType = SchemaInputType<typeof JobEntitySchema>;
`

// A marked field's key is an option's name, judged where the field is written, whatever follows the mark in its chain
// and wherever the field is held (#7aaykyw).
func TestConsistencyRequireBooleanNameReadsAMarkedFieldAsAnOption(test *testing.T) {
	test.Parallel()
	runInstructionCases(test, []instructionCase{
		{
			name: "a question's name on a marked field, a plain name on one, and state",
			source: `export const BillingFields = {
    isPaused: Schema.boolean().instruction(),
    pause: Schema.boolean().instruction(),
    isDone: Schema.boolean(),
};`,
			want: []string{"instructionPlain isPaused"},
		},
		{
			name: "a refused word on a marked field, and on one with no mark",
			source: `export const BillingFields = { shouldPause: Schema.boolean().instruction() };
export const StateFields = { shouldPause: Schema.boolean() };`,
			want: []string{"refusedWord shouldPause", "refusedWord shouldPause"},
		},
		{
			name: "modifiers before and after the mark, quoted and in parentheses",
			source: `export const BillingFields = {
    isPaused: Schema.boolean().optional().instruction().default(true).nullable(),
    'hasNotice': (Schema.boolean().instruction()).description('tell them'),
    canRebill: Schema.boolean()['instruction'](),
};`,
			want: []string{"instructionPlain isPaused", "instructionPlain 'hasNotice'", "instructionPlain canRebill"},
		},
		{
			name: "handed to a builder, whose record of schemas gives the key by its index signature",
			source: `export const PauseInputSchema = Schema.input({
    isPaused: Schema.boolean().instruction(),
    pause: Schema.boolean().instruction(),
});`,
			want: []string{"instructionPlain isPaused"},
		},
		{
			name: "held in a const of this file, of another, and written as a shorthand",
			source: `import { pauseSchema } from './BillingFields';
const isRebilled = Schema.boolean().instruction();
const isDone = Schema.boolean();
export const BillingFields = { isRebilled, isDone, isPaused: pauseSchema.optional(), pause: pauseSchema };`,
			want: []string{"instructionPlain isRebilled", "instructionPlain isPaused"},
		},
		{
			name: "taken from another field under a name chosen here",
			source: `import { BillingFields } from './BillingFields';
export const PauseFields = {
    isHeld: BillingFields.pause.nullable(),
    canHold: BillingFields['pause'],
    hold: BillingFields.pause,
    isStopped: BillingFields.isPaused,
};`,
			want: []string{"instructionPlain isHeld", "instructionPlain canHold"},
		},
		{
			name: "taken from a field written as a shorthand",
			source: `import { pauseSchema } from './BillingFields';
const HoldFields = { pauseSchema };
export const PauseFields = { isPaused: HoldFields.pauseSchema, pause: HoldFields.pauseSchema };`,
			want: []string{"instructionPlain isPaused"},
		},
		{
			name: "taken from another field of its name, judged at that one",
			source: `const BillingFields = { isPaused: Schema.boolean().instruction() };
const BillingInputSchema = Schema.input({ isPaused: BillingFields.isPaused.optional() });
export const PauseInputSchema = Schema.input({ isPaused: BillingInputSchema.fields.isPaused });`,
			want: []string{"instructionPlain isPaused"},
		},
		{
			name: "marked again where it is taken from a marked field of its name, judged once",
			source: `const BillingFields = { isPaused: Schema.boolean().instruction() };
export const PauseInputSchema = Schema.input({ isPaused: BillingFields.isPaused.instruction() });`,
			want: []string{"instructionPlain isPaused"},
		},
		{
			name: "a question's name chosen again over a plain field between",
			source: `const BillingFields = { isPaused: Schema.boolean().instruction() };
const HoldFields = { hold: BillingFields.isPaused };
export const PauseFields = { isPaused: HoldFields.hold };`,
			want: []string{"instructionPlain isPaused", "instructionPlain isPaused"},
		},
		{
			name: "marked where it is taken from an unmarked field of its name",
			source: `import { BillingFields } from './BillingFields';
export const PauseInputSchema = Schema.input({ isPaused: BillingFields.isPaused.instruction() });`,
			want: []string{"instructionPlain isPaused"},
		},
	})
}

// A chain with no mark, or one that can't be read to it, and a mark that isn't Nexus's leave the field's key as it was.
func TestConsistencyRequireBooleanNameLeavesAFieldItCannotReadAsMarked(test *testing.T) {
	test.Parallel()
	runInstructionCases(test, []instructionCase{
		{
			name: "a helper's schema, a parameter's, a let's, a destructured, a declared and a computed one",
			source: `import { BillingFields } from './BillingFields';
import type { BooleanSchema } from '@nexus/source/schema/BooleanSchema';
function filled(schema: BooleanSchema): BooleanSchema { return schema; }
let held = Schema.boolean().instruction();
declare const declared: BooleanSchema;
const { pause } = BillingFields;
export function fieldsOf(given: BooleanSchema, name: 'pause' | 'isPaused') {
    return {
        isFilled: filled(Schema.boolean().instruction()),
        isGiven: given,
        isHeld: held,
        isPaused: pause,
        isDeclared: declared,
        isNamed: BillingFields[name],
    };
}`,
			want: []string{},
		},
		{
			name: "a method of the mark's name on a class of the project's own",
			source: `class Flag { instruction(): Flag { return this; } }
export const flags = { isPaused: new Flag().instruction() };`,
			want: []string{},
		},
		{
			name:   "modifiers and no mark",
			source: `export const StateFields = { isDone: Schema.boolean().optional().default(false).nullable() };`,
			want:   []string{},
		},
		{
			name: "a method of the mark's name that answers a boolean's schema, on what is none",
			source: `import type { BooleanSchema } from '@nexus/source/schema/BooleanSchema';
class Flags { instruction(): BooleanSchema { return Schema.boolean(); } }
export const StateFields = { isPaused: new Flags().instruction() };`,
			want: []string{},
		},
		{
			name: "a computed member whose variable has a marked field's name",
			source: `import { BillingFields } from './BillingFields';
export function fieldsOf(pause: 'isPaused') { return { isHeld: BillingFields[pause] }; }`,
			want: []string{},
		},
		{
			name: "a destructured name whose default is marked, which may hold either",
			source: `import type { BooleanSchema } from '@nexus/source/schema/BooleanSchema';
declare const given: { held?: BooleanSchema };
const { held = Schema.boolean().instruction() } = given;
export const StateFields = { isHeld: held };`,
			want: []string{},
		},
		{
			name: "consts that name each other",
			source: `import type { BooleanSchema } from '@nexus/source/schema/BooleanSchema';
const first: BooleanSchema = second;
const second: BooleanSchema = first;
export const fields = { isPaused: first };`,
			want: []string{},
		},
	})
}

// A key a schema's type gives follows its field, so it is judged at the field alone, plain or not, and a member of the
// same literal nothing declares is still the literal's own.
func TestConsistencyRequireBooleanNameLeavesAKeyToItsMarkedField(test *testing.T) {
	test.Parallel()
	runInstructionCases(test, []instructionCase{
		{
			name: "a literal of an entity's output, its input, a Pick and a Partial",
			source: instructionJob + `export const job: JobType = {
    bearerSession: true, holdSend: null, isDone: false };
export const given: JobInputType = { bearerSession: true, isDone: false };
export const picked: Pick<JobType, 'bearerSession'> = { bearerSession: true };
export const part: Partial<JobType> = { bearerSession: true };`,
			want: []string{},
		},
		{
			name: "a key under unknown has no field",
			source: instructionJob + `export const body: unknown = { bearerSession: true };
export const job = { bearerSession: true } satisfies Partial<JobType>;`,
			want: []string{"stateQuestion bearerSession"},
		},
	})
}

// A member typed from a marked field is an option: its field's name repeats the field's, and a name of its own is
// plain. Each way a Fields object reaches the type keeps the field's declaration, which a row proves (#7aaykyw).
func TestConsistencyRequireBooleanNameFollowsAMemberTypedFromAMarkedField(test *testing.T) {
	test.Parallel()
	runInstructionCases(test, []instructionCase{
		{
			name: "a getter, a private field and a parameter property, by the field's name and by their own",
			source: instructionJob + `export class JobRun {
    #notify: JobType['bearerSession'];
    constructor(private readonly isHeld: JobType['holdSend'], notify: boolean) { this.#notify = notify; }
    get bearerSession(): JobType['bearerSession'] { return this.#notify; }
    get userTold(): JobType['bearerSession'] | undefined { return this.isHeld ?? undefined; }
    get isTold(): JobType['bearerSession'] { return this.#notify; }
}`,
			want: []string{"instructionPlain isHeld", "instructionPlain isTold"},
		},
		{
			name: "one typed as a bare boolean is state",
			source: instructionJob + `export class JobRun {
    constructor(readonly job: JobType) {}
    get bearerSession(): boolean { return this.job.bearerSession; }
}`,
			want: []string{"stateQuestion bearerSession"},
		},
		{
			name: "an alias of the field's type, and the type of the field's own schema",
			source: `import { BillingFields, pauseSchema } from './BillingFields';
` + instructionJob + `type BearerSessionType = JobType['bearerSession'];
type NoticeType = BearerSessionType | null;
export interface RunInterface {
    bearerSession: BearerSessionType;
    readonly userTold?: NoticeType;
    isTold: NoticeType;
    pause: SchemaOutputType<typeof BillingFields.pause>;
    hold: SchemaOutputType<typeof pauseSchema>;
    isHeld: SchemaOutputType<typeof pauseSchema>;
    isNoted: SchemaOutputType<typeof JobEntitySchema.fields.bearerSession>;
}`,
			want: []string{"instructionPlain isTold", "instructionPlain isHeld", "instructionPlain isNoted"},
		},
		{
			name: "the field's type with null taken away, by the field's name and by its own",
			source: instructionJob + `type HeldType = NonNullable<JobType['holdSend']>;
export interface RunInterface {
    holdSend: NonNullable<JobType['holdSend']>;
    autoDispose: NonNullable<JobType['holdSend']>;
    isHeld: NonNullable<JobType['holdSend']>;
    isPaused: HeldType;
}`,
			want: []string{"instructionPlain isHeld", "instructionPlain isPaused"},
		},
		{
			name: "a NonNullable of our own around the field's type is state",
			source: instructionJob + `type NonNullable<Value> = Value & {};
export interface RunInterface {
    autoDispose: NonNullable<JobType['bearerSession']>;
    isHeld: NonNullable<JobType['bearerSession']>;
}`,
			want: []string{"stateQuestion autoDispose"},
		},
		{
			name: "the output of a schema's type, and aliases that name each other, reach no field",
			source: `import type { BooleanSchema } from '@nexus/source/schema/BooleanSchema';
type FirstType = SecondType;
type SecondType = FirstType;
export interface RunInterface { isHeld: SchemaOutputType<BooleanSchema>; isLost: FirstType }`,
			want: []string{},
		},
		{
			name: "a member typed from a member typed from the field",
			source: instructionJob + `interface NoticeInterface { bearerSession: JobType['bearerSession'] }
export interface RunInterface { userTold: NoticeInterface['bearerSession']; isTold: NoticeInterface['bearerSession'] }`,
			want: []string{"instructionPlain isTold"},
		},
		{
			name: "through a spread, a merge, a merge over a field, a partial, a Pick and an Omit",
			source: `import { BillingFields } from './BillingFields';
const SpreadSchema = Schema.input({ ...BillingFields, isDone: Schema.boolean() });
const MergedSchema = Schema.input({ isDone: Schema.boolean() }).merge(BillingFields);
const KeptSchema = Schema.input(BillingFields).merge({ isDone: Schema.boolean() });
const PartialSchema = Schema.input(BillingFields).partial();
type SpreadType = SchemaOutputType<typeof SpreadSchema>;
type MergedType = SchemaOutputType<typeof MergedSchema>;
type KeptType = SchemaOutputType<typeof KeptSchema>;
type PartialType = SchemaOutputType<typeof PartialSchema>;
export interface RunInterface {
    isSpread: SpreadType['pause'];
    isMerged: MergedType['pause'];
    isKept: KeptType['pause'];
    isPartial: PartialType['pause'];
    isPicked: Pick<SpreadType, 'pause'>['pause'];
    isLeft: Omit<SpreadType, 'isDone'>['pause'];
    isReadonly: Readonly<Partial<SpreadType>>['pause'];
}`,
			want: []string{
				"instructionPlain isSpread",
				"instructionPlain isMerged",
				"instructionPlain isKept",
				"instructionPlain isPartial",
				"instructionPlain isPicked",
				"instructionPlain isLeft",
				"instructionPlain isReadonly",
			},
		},
		{
			name: "a field laid over by an unmarked one is state",
			source: `import { BillingFields } from './BillingFields';
const PauseSchema = Schema.input({ ...BillingFields, pause: Schema.boolean() });
export interface RunInterface { isHeld: SchemaOutputType<typeof PauseSchema>['pause'] }`,
			want: []string{"fieldQuestion pause"},
		},
		{
			name: "a union of two schemas' fields, marked in both and in one",
			source: `const FirstSchema = Schema.input({ pause: Schema.boolean().instruction() });
const SecondSchema = Schema.input({ pause: Schema.boolean().instruction() });
const ThirdSchema = Schema.input({ pause: Schema.boolean() });
type BothType = SchemaOutputType<typeof FirstSchema> | SchemaOutputType<typeof SecondSchema>;
type OneType = SchemaOutputType<typeof FirstSchema> | SchemaOutputType<typeof ThirdSchema>;
export interface RunInterface { isHeld: BothType['pause']; isStopped: OneType['pause'] }`,
			want: []string{"fieldQuestion pause", "instructionPlain isHeld"},
		},
		{
			name: "a boolean a mapped type says of each field is state",
			source: `import { BillingFields } from './BillingFields';
type RefusedType = { [Key in keyof typeof BillingFields]: boolean };
export interface FormInterface { isPauseRefused: RefusedType['pause'] }`,
			want: []string{},
		},
		{
			name: "a value a marked schema decodes is no field",
			source: `import { BillingFields } from './BillingFields';
const read = { isHeld: BillingFields.pause.decode(true) };
export interface RunInterface { isStopped: (typeof read)['isHeld'] }`,
			want: []string{},
		},
		{
			name: "a key a mapped type renames has no declaration to follow",
			source: instructionJob +
				"type HeldType = { [Key in keyof JobType as `held${Capitalize<Key>}`]: JobType[Key] };" + `
export interface RunInterface { isHeld: HeldType['heldNotifyUser'] }`,
			want: []string{},
		},
	})
}

// An unmarked field and a member typed from one are state, and where either is asked for a question the message names
// the mark, the remedy for a field that says what to do.
func TestConsistencyRequireBooleanNameNamesTheMarkForAnUnmarkedField(test *testing.T) {
	test.Parallel()
	source := `const JobEntitySchema = Schema.entity('Job', {
    bearerSession: Schema.boolean(), isDone: Schema.boolean() });
type JobType = SchemaOutputType<typeof JobEntitySchema>;
type BearerSessionType = JobType['bearerSession'];
export interface RunInterface { userTold: JobType['bearerSession']; bearerSession: BearerSessionType; done: boolean }`
	runInstructionCases(test, []instructionCase{
		{
			name:   "by reference and by an alias, a bare boolean beside them",
			source: source,
			want: []string{
				"fieldQuestion bearerSession", "fieldQuestion userTold", "fieldQuestion bearerSession",
				"stateQuestion done",
			},
		},
		{
			name: "a field's key and a member written in brackets",
			source: `const JobEntitySchema = Schema.entity('Job', {
    bearerSession: Schema.boolean(),
    pause: Schema.boolean().instruction(),
});
type JobType = SchemaOutputType<typeof JobEntitySchema>;
export const BillingFields = { ['isHeld']: Schema.boolean().instruction(), ['hold']: Schema.boolean().instruction() };
export interface RunInterface { ['userTold']: JobType['bearerSession']; ['isPaused']: JobType['pause'] }`,
			want: []string{
				"fieldQuestion bearerSession", "instructionPlain 'isHeld'", "fieldQuestion 'userTold'",
				"instructionPlain 'isPaused'",
			},
		},
		{
			name: "a field named by a command and what it acts on, unmarked and marked",
			source: `export const SettingsFields = {
    enableReceiptEmail: Schema.boolean(),
    allowZero: Schema.boolean().optional(),
    hidePromotions: Schema.boolean().instruction(),
};`,
			want: []string{},
		},
		{
			name: "a field whose words are no command",
			source: `export const SettingsFields = {
    enabled: Schema.boolean(),
    actionSucceeded: Schema.boolean(),
    show: Schema.boolean(),
    overnightDelivery: Schema.boolean(),
};`,
			want: []string{
				"fieldQuestion enabled", "fieldQuestion actionSucceeded", "fieldQuestion show",
				"fieldQuestion overnightDelivery",
			},
		},
		{
			name: "a member typed from a field, under a command of its own",
			source: `const JobEntitySchema = Schema.entity('Job', { isTotaled: Schema.boolean() });
type JobType = SchemaOutputType<typeof JobEntitySchema>;
export interface ReportInterface { title: string; showTotals: JobType['isTotaled']; totals: JobType['isTotaled'] }`,
			want: []string{"fieldQuestion totals"},
		},
		{
			name: "a boolean a mapped type says of each field takes no mark",
			source: `const FormFields = { pause: Schema.boolean() };
type RefusedType = { [Key in keyof typeof FormFields]: boolean };
export interface FormInterface { pauseRefused: RefusedType['pause'] }`,
			want: []string{"fieldQuestion pause", "stateQuestion pauseRefused"},
		},
	})
	test.Run("the message", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunTypedFiles(
			test, ConsistencyRequireBooleanName, instructionFixture(instructionBoolean, source), "subject.ts")
		if len(result.Diagnostics) != 4 {
			test.Fatalf("expected 4 findings, got %d", len(result.Diagnostics))
		}
		// The field's own finding and its member's name the mark, and the bare boolean's doesn't.
		for index, isMarkNamed := range []bool{true, true, true, false} {
			description := result.Diagnostics[index].Message.Description
			if strings.Contains(description, "mark it `.instruction()` and name it plainly") != isMarkNamed {
				test.Errorf("finding %d names the mark: %t is wrong: %s", index, !isMarkNamed, description)
			}
		}
	})
}

// A program whose Nexus has no instruction method, or that reaches no Nexus by its alias, is judged as it was: no
// field is an option, and no message names a method the program lacks.
func TestConsistencyRequireBooleanNameReadsNoMarkWithoutNexusMethod(test *testing.T) {
	test.Parallel()
	source := `const JobEntitySchema = Schema.entity('Job', {
    bearerSession: Schema.boolean(), isDone: Schema.boolean() });
type JobType = SchemaOutputType<typeof JobEntitySchema>;
export interface RunInterface { userTold: JobType['bearerSession']; isTold: JobType['bearerSession'] }`
	test.Run("an older Nexus", func(test *testing.T) {
		test.Parallel()
		older := strings.Replace(instructionBoolean,
			"    instruction(): BooleanSchema<Admitted> { return new BooleanSchema<Admitted>(); }\n", "", 1)
		if older == instructionBoolean {
			test.Fatal("the older Nexus still declares instruction")
		}
		files := instructionFixture(older, source)
		delete(files, "BillingFields.ts")
		expectInstructionReports(test, files, []string{"stateQuestion bearerSession", "stateQuestion userTold"})
	})
	test.Run("a schema class of the project's own", func(test *testing.T) {
		test.Parallel()
		files := instructionFixture(instructionBoolean, "")
		files["subject.ts"] = strings.ReplaceAll(instructionHeader, "@nexus/", "./local/") +
			`export const BillingFields = { isPaused: Schema.boolean().instruction() };`
		for path, text := range files {
			if local, isNexus := strings.CutPrefix(path, "libraries/nexus/"); isNexus {
				files["local/"+local] = strings.ReplaceAll(text, "@nexus/source/schema/", "./")
			}
		}
		expectInstructionReports(test, files, []string{})
	})
}

// A field that is only ever true, or only ever false, takes the mark as a boolean's does, and one that may hold
// anything else doesn't, so its message never names a mark that wouldn't compile (#e1b3m1e).
func TestConsistencyRequireBooleanNameReadsALiteralsMark(test *testing.T) {
	test.Parallel()
	runInstructionCases(test, []instructionCase{
		{
			name: "under a plain name, before and after its modifiers",
			source: `export const LandingFields = {
    final: Schema.literal(true).instruction(),
    stale: Schema.literal(false).instruction(),
    pause: Schema.literal(true, false).instruction(),
    rekey: Schema.literal(true).nullable().instruction(),
    release: Schema.literal(true).optional().instruction().default(true).nullable(),
    witness: Schema.literal(true, false).instruction().in([true]),
};`,
			want: []string{},
		},
		{
			name: "under a question's name",
			source: `export const LandingFields = {
    isFinal: Schema.literal(true).instruction(),
    isReleased: Schema.literal(true, false).nullable().instruction().optional(),
};`,
			want: []string{"instructionPlain isFinal", "instructionPlain isReleased"},
		},
		{
			name: "unmarked, whose message names the mark",
			source: `export const LandingFields = {
    final: Schema.literal(true),
    pause: Schema.literal(true, false),
    release: Schema.literal(true).nullable().optional(),
    isStale: Schema.literal(false),
};`,
			want: []string{"fieldQuestion final", "fieldQuestion pause", "fieldQuestion release"},
		},
		{
			name: "of a boolean or null, which takes no mark",
			source: `const LandingEntitySchema = Schema.entity('Landing', { final: Schema.literal(true, null) });
type LandingType = SchemaOutputType<typeof LandingEntitySchema>;
export interface RunInterface { release: LandingType['final'] }`,
			want: []string{"stateQuestion final", "stateQuestion release"},
		},
		{
			name: "through a const, another field and a member typed from it",
			source: `const releaseSchema = Schema.literal(true).instruction();
const HeldFields = { release: releaseSchema, final: Schema.literal(true) };
export const KickFields = {
    release: HeldFields.release,
    isFreed: HeldFields.release,
    isHeld: releaseSchema.optional(),
};
const LandingEntitySchema = Schema.entity('Landing', HeldFields);
type LandingType = SchemaOutputType<typeof LandingEntitySchema>;
export interface RunInterface {
    isReleased: LandingType['release'];
    free: LandingType['release'];
    end: LandingType['final'];
}`,
			want: []string{
				"fieldQuestion final", "instructionPlain isFreed", "instructionPlain isHeld",
				"instructionPlain isReleased", "fieldQuestion end",
			},
		},
		{
			name: "that is one of two schemas, each of which takes it, and one that doesn't",
			source: `declare const isExact: boolean;
export const LandingFields = {
    final: isExact ? Schema.boolean() : Schema.literal(true),
    release: isExact ? Schema.boolean() : Schema.literal(true, null),
};`,
			want: []string{"fieldQuestion final", "stateQuestion release"},
		},
		{
			name: "a call that doesn't compile marks nothing",
			source: `export const LandingFields = {
    // @ts-expect-error text is no boolean
    isPlain: Schema.literal('Plain').instruction(),
    // @ts-expect-error null is no boolean
    isFinal: Schema.literal(true, null).instruction(),
};`,
			want: []string{},
		},
		{
			name: "a literal class of the project's own",
			source: `import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
declare class LiteralSchema<Value> implements SchemaInterface<Value, Value> {
    readonly typeName: string;
    readonly decode: (value: unknown) => Value;
    readonly getDefault: () => Value | undefined;
    readonly optional: () => SchemaInterface<Value | undefined, Value | undefined>;
    instruction(): LiteralSchema<Value>;
}
declare const held: LiteralSchema<true>;
export const LandingFields = { isFinal: held.instruction(), final: held };`,
			want: []string{"stateQuestion final"},
		},
	})
	test.Run("a Nexus whose literal has no mark", func(test *testing.T) {
		test.Parallel()
		files := instructionFixture(instructionBoolean, `export const LandingFields = {
    final: Schema.literal(true),
    isStale: Schema.literal(false),
    pause: Schema.boolean().instruction(),
    hold: Schema.boolean(),
};`)
		files[instructionLiteralFile] = strings.Replace(instructionLiteral, instructionLiteralMethod, "", 1)
		expectInstructionReports(test, files, []string{"stateQuestion final", "fieldQuestion hold"})
	})
}
