package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// fieldNameClasses are Nexus's classes for a schema of a number, of text and of an instant, each reaching
// SchemaInterface through the base every class extends, as Nexus writes them.
const fieldNameClasses = `import { BaseSchema } from '@nexus/source/schema/BooleanSchema';
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export declare class NumberSchema<Admitted extends null | undefined = never>
    extends BaseSchema<number | Admitted, NumberSchema<Admitted>> {
    readonly decode: (value: unknown) => number | Admitted;
    readonly getDefault: () => number | Admitted | undefined;
    readonly optional: () => NumberSchema<Admitted | undefined>;
    protected make(): NumberSchema<Admitted>;
    nullable(): NumberSchema<Admitted | null>;
    integer(): NumberSchema<Admitted>;
    is<const Value extends number>(value: Value): NumberSchema<Admitted> & SchemaInterface<Value | Admitted>;
}
export declare class StringSchema extends BaseSchema<string, StringSchema> {
    readonly decode: (value: unknown) => string;
    readonly getDefault: () => string | undefined;
    readonly optional: () => SchemaInterface<string | undefined, string | undefined>;
    protected make(): StringSchema;
}
export declare class InstantInstance { readonly nanoseconds: bigint }
export declare class InstantSchema implements SchemaInterface<InstantInstance, InstantInstance> {
    readonly typeName: string;
    readonly decode: (value: unknown) => InstantInstance;
    readonly getDefault: () => InstantInstance | undefined;
    readonly optional: () => SchemaInterface<InstantInstance | undefined, InstantInstance | undefined>;
}
`

// fieldNameFixture is instructionFixture with the builders the time rule's fields are written with, a Fields object
// of another file, and a class whose shape is a schema's and whose declaration says it is none.
func fieldNameFixture(source string) map[string]string {
	files := instructionFixture(instructionBoolean, source)
	files["libraries/nexus/source/schema/NumberSchema.ts"] = fieldNameClasses
	files[instructionBuildersFile] = instructionBuilders +
		`import { InstantSchema, NumberSchema, StringSchema } from '@nexus/source/schema/NumberSchema';
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export declare function number(): NumberSchema;
export declare function string(): StringSchema;
export declare function instant(): InstantSchema;
export declare function array<Item>(item: SchemaInterface<Item>): SchemaInterface<Item[]>;
export declare function object<Fields extends ObjectFieldsType>(fields: Fields): ObjectSchema<Fields>;
`
	files["RetryFields.ts"] = `import * as Schema from '@nexus/source/schema/Schema';
export const RetryFields = { timeout: Schema.number(), count: Schema.number(), stale: Schema.boolean() };
export const waitSchema = Schema.number();
`
	files["LookAlike.ts"] = `export interface SchemaInterface<Output> { readonly held: Output }
export declare class LookAlikeSchema<Output> implements SchemaInterface<Output> { readonly held: Output }
`
	return files
}

// fieldNameCase is one row: its source after the header, and the findings each rule gives.
type fieldNameCase struct {
	name   string
	source string
	want   []string
}

// runFieldNameCases runs each row through judged, each finding as its message id and the text of its range.
func runFieldNameCases(test *testing.T, judged rule.Rule[rule.NoOptions], cases []fieldNameCase) {
	test.Helper()
	runFieldNameCasesIn(test, judged, "subject.ts", cases)
}

// runFieldNameCasesIn is runFieldNameCases with each row's source in a file of the given name.
func runFieldNameCasesIn(
	test *testing.T,
	judged rule.Rule[rule.NoOptions],
	fileName string,
	cases []fieldNameCase,
) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := fieldNameFixture(row.source)
			source := files["subject.ts"]
			delete(files, "subject.ts")
			files[fileName] = source
			result := rule_testing.RunTypedFiles(test, judged, files, fileName)
			reported := []string{}
			wantIds := []string{}
			for _, diagnostic := range result.Diagnostics {
				wantIds = append(wantIds, diagnostic.Message.Id)
				reported = append(reported, diagnostic.Message.Id+" "+
					strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
			}
			if !slices.Equal(reported, row.want) {
				test.Fatalf("got %q, want %q", reported, row.want)
			}
			if len(row.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// A schema's field that holds a number is judged as the member it declares is, wherever its object is written and
// whatever modifiers follow it.
func TestConsistencyRequireTimeUnitReadsASchemasField(test *testing.T) {
	test.Parallel()
	runFieldNameCases(test, ConsistencyRequireTimeUnit, []fieldNameCase{
		{
			name: "of an entity, an object and a Fields object",
			source: `export const JobEntitySchema = Schema.entity('Job', { startedAt: Schema.number(), title: Schema.string() });
export const PageSchema = Schema.object({ timeout: Schema.number(), age: Schema.number() });
export const JobFields = { created_at: Schema.number(), ['retryDelay']: Schema.number(), 'expiresIn': Schema.number() };`,
			want: []string{
				"instant startedAt", "duration timeout", "unitOrDuration age",
				"instant created_at", "duration 'retryDelay'", "duration 'expiresIn'",
			},
		},
		{
			name: "through its modifiers, parentheses and a nested object",
			source: `export const JobFields = {
    startedAt: Schema.number().optional(),
    endedAt: (Schema.number().integer()).nullable().description('when it ended').optional(),
    run: Schema.object({ timeout: Schema.number().default(5) }),
};`,
			want: []string{"instant startedAt", "instant endedAt", "duration timeout"},
		},
		{
			name: "that is a const's schema, written out and as a shorthand",
			source: `import { waitSchema } from './RetryFields';
const delay = Schema.number();
export const JobFields = { waitTime: waitSchema, delay };`,
			want: []string{"instantOrDuration waitTime", "duration delay"},
		},
		{
			name: "beside fields spread in",
			source: `import { RetryFields } from './RetryFields';
export const JobFields = { ...RetryFields, startedAt: Schema.number() };`,
			want: []string{"instant startedAt"},
		},
		{
			name:   "narrowed to one value, and beside a field that is",
			source: `export const JobFields = { startedAt: Schema.number(), timeout: Schema.number().is(5) };`,
			want:   []string{"instant startedAt", "duration timeout"},
		},
		{
			name: "that is one of two schemas, and beside one a type parameter gives",
			source: `import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
declare const isExact: boolean;
export function pageOf<ItemSchema extends SchemaInterface<unknown>>(item: ItemSchema) {
    return Schema.object({
        item,
        startedAt: isExact ? Schema.number() : Schema.number().optional(),
        endedAt: isExact ? Schema.number() : Schema.string(),
    });
}
export function delayOf<DelaySchema extends SchemaInterface<number>>(delay: DelaySchema) {
    return Schema.object({ delay });
}`,
			want: []string{"instant startedAt", "duration delay"},
		},
		{
			name: "typed as SchemaInterface itself",
			source: `import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
declare const held: SchemaInterface<number | undefined>;
export const JobFields = { startedAt: held };`,
			want: []string{"instant startedAt"},
		},
		{
			name: "taken from another field, under its name and under one of its own",
			source: `import { RetryFields } from './RetryFields';
export const JobFields = {
    timeout: RetryFields.timeout.optional(),
    endTime: RetryFields.timeout,
    startTime: RetryFields['count'].nullable(),
};
export const CopyFields = { timeout: (RetryFields['timeout']) };`,
			want: []string{"duration endTime", "instantOrDuration startTime"},
		},
		{
			name: "that is no field: an ordinary key keeps its own time, whatever its value is read from",
			source: `declare const timing: { readonly elapsed: number };
export const report = { startedAt: timing.elapsed };`,
			want: []string{"duration elapsed", "instant startedAt"},
		},
		{
			name: "built by a helper another member of its name holds",
			source: `const builders = { timeout: { make: () => Schema.number() } };
export const JobFields = { timeout: builders.timeout.make() };`,
			want: []string{"duration timeout"},
		},
		{
			name: "that holds a schema or something else",
			source: `declare const isExact: boolean;
export const JobFields = { startedAt: isExact ? Schema.number() : 'never' };`,
			want: []string{},
		},
		{
			name: "that holds text, an instant or a list, names its unit, or says no time",
			source: `export const JobFields = {
    createdAt: Schema.string(),
    startedAt: Schema.instant(),
    timeout: Schema.array(Schema.number()),
    ageInYears: Schema.number(),
    count: Schema.number(),
};`,
			want: []string{},
		},
		{
			name: "of an outside service's schema",
			source: `export const TokenExternalSchema = Schema.object({
    expires_in: Schema.number(),
    session: Schema.object({ created_at: Schema.number() }),
});`,
			want: []string{},
		},
		{
			name: "that is no field: a const, a case's column, and a look-alike's",
			source: `import { LookAlikeSchema } from './LookAlike';
export const timeout = Schema.number();
export const cases = [{ name: 'a number', timeout: Schema.number() }];
declare const alike: LookAlikeSchema<number>;
export const AlikeFields = { timeout: alike };
export const readers = { timeout: Schema.number(), read() { return 5; } };`,
			want: []string{},
		},
		{
			name: "that its declaration names",
			source: `import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
interface RetryFieldsInterface { timeout: SchemaInterface<number> }
export const JobFields: RetryFieldsInterface = { timeout: Schema.number() };`,
			want: []string{},
		},
	})
}

// A schema's field that holds a boolean is state, asked for a question in a message that names the mark for one that
// says what to do, and a marked field is left its plain name.
func TestConsistencyRequireBooleanNameReadsASchemasField(test *testing.T) {
	test.Parallel()
	runFieldNameCases(test, ConsistencyRequireBooleanName, []fieldNameCase{
		{
			name: "of an entity, an object and a Fields object",
			source: `export const JobEntitySchema = Schema.entity('Job', { done: Schema.boolean(), isSent: Schema.boolean() });
export const PageSchema = Schema.object({ found: Schema.boolean() });
export const JobFields = { is_new: Schema.boolean(), ['paused']: Schema.boolean(), 'stale': Schema.boolean() };`,
			want: []string{
				"fieldQuestion done", "fieldQuestion found", "fieldQuestion 'paused'", "fieldQuestion 'stale'",
			},
		},
		{
			name: "through its modifiers, and as a shorthand",
			source: `const sent = Schema.boolean();
export const JobFields = { sent, done: Schema.boolean().optional().default(true).nullable() };`,
			want: []string{"fieldQuestion sent", "fieldQuestion done"},
		},
		{
			name:   "with a refused word",
			source: `export const JobFields = { wasSent: Schema.boolean(), isShouldRun: Schema.boolean() };`,
			want:   []string{"refusedWord wasSent", "refusedWord isShouldRun"},
		},
		{
			name: "that is marked, written out, taken from another field, and as a shorthand",
			source: `import { BillingFields, pauseSchema } from './BillingFields';
const notify = Schema.boolean().instruction();
export const JobFields = {
    overnight: Schema.boolean().instruction().optional(),
    pause: BillingFields.pause,
    hold: BillingFields.pause.optional(),
    stop: pauseSchema,
    notify,
};
const pause = BillingFields.pause;
export const HoldFields = { pause };`,
			want: []string{},
		},
		{
			name: "taken from another field, under its name and under one of its own",
			source: `import { RetryFields } from './RetryFields';
export const JobFields = { stale: RetryFields.stale.optional(), old: RetryFields.stale };`,
			want: []string{"fieldQuestion old"},
		},
		{
			name: "that is no field: a const, a case's column, and a list's",
			source: `export const paused = Schema.boolean();
export const cases = [{ name: 'a boolean', schema: Schema.boolean() }];
export const ListFields = { flags: Schema.array(Schema.boolean()) };`,
			want: []string{},
		},
		{
			name:   "of an outside service's schema",
			source: `export const AnswerExternalSchema = Schema.object({ success: Schema.boolean() });`,
			want:   []string{},
		},
	})
}
