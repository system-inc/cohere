package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// durationAtNameId is the rule's one message.
const durationAtNameId = "durationAtName"

// The imports a row's source opens with: nexus's Duration, and its Instant beside it.
const (
	durationAtNameDuration = "import { Duration } from '@nexus/source/time/Duration';\n"
	durationAtNameBoth     = durationAtNameDuration + "import { Instant } from '@nexus/source/time/Instant';\n"
)

// durationAtNameFiles is a program of nexus as it is today, both classes at their own modules, and a library whose
// box holds whatever type it is given under a moment's name, with source at subject.
func durationAtNameFiles(subject string, source string) map[string]string {
	files := timeClassShapes()[1].program(subject, source)
	files["node_modules/box-kit/index.d.ts"] = "export interface BoxInterface<Held> {\n    openedAt: Held;\n}\n"
	return files
}

// durationAtNameCase is one source, and the names it is reported at, none where it is silent.
type durationAtNameCase struct {
	name   string
	source string
	want   []string
}

// expectDurationAtNames runs the rule over files and holds it to the names reported, in order, each with no rewrite.
func expectDurationAtNames(
	test *testing.T,
	files map[string]string,
	subject string,
	want []string,
) rule_testing.Result {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, ConsistencyNoDurationAtName, files, subject)
	reported := []string{}
	for _, finding := range result.Diagnostics {
		reported = append(reported, result.SourceFile.Text()[finding.Range.Pos():finding.Range.End()])
	}
	if !slices.Equal(reported, want) {
		test.Fatalf("reported %q, want %q", reported, want)
	}
	rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	if len(want) == 0 {
		rule_testing.ExpectClean(test, result)
		return result
	}
	rule_testing.ExpectFindings(test, result, slices.Repeat([]string{durationAtNameId}, len(want))...)
	return result
}

// runDurationAtNameCases runs each row below header as its own parallel subtest.
func runDurationAtNameCases(test *testing.T, header string, cases []durationAtNameCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := durationAtNameFiles(instantSubject, header+row.source)
			expectDurationAtNames(test, files, instantSubject, row.want)
		})
	}
}

// A name ending in At that holds a Duration is reported wherever a name is declared, and however its type is written.
func TestConsistencyNoDurationAtNameReportsAMomentHeldAsALength(test *testing.T) {
	test.Parallel()
	runDurationAtNameCases(test, durationAtNameDuration, []durationAtNameCase{
		{"a member", "export interface RowInterface { createdAt: Duration }\n", []string{"createdAt"}},
		{"optional, or with undefined or null", "export interface RowInterface { startedAt?: Duration; " +
			"endedAt: Duration | undefined; seenAt: Duration | null }\n",
			[]string{"startedAt", "endedAt", "seenAt"}},
		{"a parameter", "export function since(startedAt: Duration): Duration { return startedAt; }\n",
			[]string{"startedAt"}},
		{"a variable, inferred, and a renaming or array binding", `const lastSeenAt = Duration.fromSeconds(1);
export function read(row: { span: Duration }, pair: [Duration]): Duration[] {
    let resumedAt = lastSeenAt.add(row.span);
    const { span: endedAt } = row;
    const [openedAt] = pair;
    return [resumedAt, endedAt, openedAt];
}
`, []string{"lastSeenAt", "resumedAt", "endedAt", "openedAt"}},
		{"a class's property, private field, getter and parameter property", `export class Session {
    idleAt = Duration.fromSeconds(1);
    #renewedAt = Duration.fromSeconds(2);
    get expiresAt(): Duration { return this.#renewedAt; }
    constructor(private readonly lockedAt: Duration) {}
}
`, []string{"idleAt", "#renewedAt", "expiresAt", "lockedAt"}},
		{"a key of an untyped literal, quoted or not",
			"const age = Duration.fromSeconds(1);\nexport const row = { startedAt: age, 'endedAt': age };\n",
			[]string{"startedAt", "'endedAt'"}},
		{"a key in brackets of a literal, an interface and a class", `const age = Duration.fromSeconds(1);
export const row = { ['startedAt']: age, ['age']: age };
export interface RowInterface { ['createdAt']?: Duration; ['updatedAt']: string }
export class Row { ['seenAt'] = age; ['endedAt'](): Duration { return age; } }
`, []string{"'startedAt'", "'createdAt'", "'seenAt'"}},
		{"a name in capitals", "export const STARTED_AT = Duration.fromSeconds(1);\n", []string{"STARTED_AT"}},
		{"an alias of Duration", "type SpanType = Duration;\nexport interface RowInterface { createdAt: SpanType }\n",
			[]string{"createdAt"}},
		{"a type that extends it", "interface LapInterface extends Duration { readonly lap: number }\n" +
			"export interface RowInterface { createdAt: LapInterface }\n", []string{"createdAt"}},
		{"an intersection with it",
			"export interface RowInterface { createdAt: Duration & { readonly lap: number } }\n",
			[]string{"createdAt"}},
		{"a type parameter it bounds",
			"export function hold<Span extends Duration>(passedAt: Span): Span { return passedAt; }\n",
			[]string{"passedAt"}},
	})
	runDurationAtNameCases(test, durationAtNameBoth, []durationAtNameCase{
		{"beside an Instant", "export interface RowInterface { createdAt: Duration | Instant | null }\n",
			[]string{"createdAt"}},
	})
}

// A name with another last word, a type that is no Duration alone, and a name that says what a function does, give
// nothing.
func TestConsistencyNoDurationAtNameLeavesLengthsMomentsAndOtherTypes(test *testing.T) {
	test.Parallel()
	runDurationAtNameCases(test, durationAtNameDuration, []durationAtNameCase{
		{"a length named as one", "export interface RowInterface { age: Duration; responseTime: Duration; " +
			"expiresIn: Duration; createdAtOffset: Duration }\n", nil},
		{"a word that only ends in the letters",
			"export interface RowInterface { heartbeat: Duration; flat: Duration; format: Duration }\n", nil},
		{"a last word of several that only ends in the letters",
			"export interface RowInterface { lastHeartbeat: Duration; responseFormat: Duration }\n", nil},
		{"At alone", "export const at = Duration.fromSeconds(1);\nexport const below = Duration.fromSeconds(2);\n",
			nil},
		{"a quoted key no identifier could spell",
			"export const row = { 'started-at': Duration.fromSeconds(1) };\n", nil},
		{"a number, text and nothing known", "export interface RowInterface { createdAt: number; updatedAt: string; " +
			"seenAt: any; readAt: unknown; endedAt: null }\n" +
			"export const length = Duration.fromSeconds(1);\n", nil},
		{"beside a number, text or a Date", "export interface RowInterface { createdAt: Duration | number; " +
			"updatedAt: Duration | string; endedAt: Duration | Date }\n", nil},
		{"a value that holds or answers one", "export interface RowInterface { createdAt: () => Duration; " +
			"seenAt: Duration[]; readAt: Promise<Duration>; madeAt: typeof Duration }\n", nil},
		{"a function and a method", "export function startedAt(): Duration { return Duration.fromSeconds(1); }\n" +
			"export interface ClockInterface { endedAt(): Duration }\n", nil},
		{"a type", "export type CreatedAt = Duration;\n", nil},
	})
	runDurationAtNameCases(test, durationAtNameBoth, []durationAtNameCase{
		{"an Instant", "export interface RowInterface { createdAt: Instant; endedAt?: Instant | null }\n" +
			"export const age = Duration.fromSeconds(1);\n", nil},
	})
}

// A name is judged once, where it was chosen: a setter beside its getter, a member its base declares, a key its
// contextual type gives and a read of a member repeat it, a record's key names an entry, and a name a library or an
// External type declares is never ours.
func TestConsistencyNoDurationAtNameJudgesANameWhereItIsDeclared(test *testing.T) {
	test.Parallel()
	runDurationAtNameCases(test, durationAtNameDuration, []durationAtNameCase{
		{"a setter beside its getter", `export class Lease {
    #span = Duration.fromSeconds(1);
    get leasedAt(): Duration { return this.#span; }
    set leasedAt(value: Duration) { this.#span = value; }
}
`, []string{"leasedAt"}},
		{"a member our own base declares", `export interface RowInterface { createdAt: Duration }
export class Row implements RowInterface { createdAt = Duration.fromSeconds(1); }
`, []string{"createdAt"}},
		{"a key a declared member types, and a read", `export interface RowInterface { createdAt: Duration }
export const row: RowInterface = { createdAt: Duration.fromSeconds(1) };
export const { createdAt } = row;
export const age = row.createdAt;
`, []string{"createdAt"}},
		{"a member typed by reference under its source's name, alone, beside null and through NonNullable",
			`export interface RowInterface { createdAt?: Duration }
export interface CopyInterface { createdAt: RowInterface['createdAt'] }
export interface NullCopyInterface { createdAt: RowInterface['createdAt'] | null }
export interface WrittenCopyInterface { createdAt: NonNullable<RowInterface['createdAt']> }
`, []string{"createdAt"}},
		{"a member typed by reference under a name of its own is judged by it",
			`export interface RowInterface { age?: Duration }
export interface CopyInterface { createdAt: NonNullable<RowInterface['age']> }
`, []string{"createdAt"}},
		{"a record's entry",
			"export const spans: Record<string, Duration> = { startedAt: Duration.fromSeconds(1) };\n", nil},
		{"a key in brackets that names a record's entry, or repeats its source",
			`export const spans: Record<string, Duration> = { ['startedAt']: Duration.fromSeconds(1) };
export interface RowInterface { createdAt: Duration }
export interface CopyInterface { ['createdAt']: RowInterface['createdAt'] }
`, []string{"createdAt"}},
		{"an External type's member", "export interface RowExternalInterface { createdAt: Duration }\n" +
			"export const row: RowExternalInterface = { createdAt: Duration.fromSeconds(1) };\n", nil},
		{"a library's member", "import type { BoxInterface } from 'box-kit';\n" +
			"export class Box implements BoxInterface<Duration> { openedAt = Duration.fromSeconds(1); }\n", nil},
	})
}

// Every file is judged: a test, nexus's own time modules, and Duration's own among them, since a class names its
// values as any file does.
func TestConsistencyNoDurationAtNameJudgesEveryFile(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		subject string
		source  string
		want    []string
	}{
		{"a test", "source/orders/Orders.Test.ts",
			durationAtNameDuration + "export const startedAt = Duration.fromSeconds(1);\n", []string{"startedAt"}},
		{"nexus's Deadline", timeFolder + "Deadline.ts",
			durationAtNameDuration + "export class Deadline {\n    readonly #passesAt = Duration.fromSeconds(1);\n" +
				"    remaining(): Duration { return this.#passesAt; }\n}\n", []string{"#passesAt"}},
		{"Duration's own module", durationClassFile,
			durationClassFixture + "export const startedAt = Duration.fromSeconds(1);\n", []string{"startedAt"}},
		{"Instant's own module", instantCapabilityFile, durationAtNameDuration + instantClassFixture +
			"export interface RowInterface { createdAt: Duration | Instant }\n", []string{"createdAt"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectDurationAtNames(test, durationAtNameFiles(row.subject, row.source), row.subject, row.want)
		})
	}
}

// Duration is the class the program's nexus module exports, by its symbol: one of the project's own under the same
// name is none, whether or not the program's nexus has one, and nexus's own declared in another file and exported
// through the module is.
func TestConsistencyNoDurationAtNameKnowsDurationByItsModule(test *testing.T) {
	test.Parallel()
	ownClass := "import { Duration } from '../world/Duration';\n"
	row := "export interface RowInterface { createdAt: Duration }\n"
	withOwnClass := func() map[string]string {
		files := durationAtNameFiles(instantSubject, ownClass+row)
		files["source/world/Duration.ts"] = durationClassFixture
		return files
	}
	test.Run("a class of the project's own", func(test *testing.T) {
		test.Parallel()
		expectDurationAtNames(test, withOwnClass(), instantSubject, nil)
	})
	test.Run("a class of the project's own and no nexus one", func(test *testing.T) {
		test.Parallel()
		files := withOwnClass()
		maps.DeleteFunc(files, func(name string, _ string) bool { return name == durationClassFile })
		result := expectDurationAtNames(test, files, instantSubject, nil)
		if skipped := skippedNotes(result); len(skipped) != 0 {
			test.Fatalf("a program with no Duration module is one the rule isn't about, and it says %q", skipped)
		}
	})
	test.Run("a class exported through the module", func(test *testing.T) {
		test.Parallel()
		files := durationAtNameFiles(instantSubject, durationAtNameDuration+row)
		files[durationClassFile] = "export { Duration } from './value/Duration';\n"
		files[timeFolder+"value/Duration.ts"] = durationClassFixture
		expectDurationAtNames(test, files, instantSubject, []string{"createdAt"})
	})
}

// A Duration module that exports no class Duration is a nexus the rule can't read, so the file is counted as skipped,
// with why, and one it can read skips nothing.
func TestConsistencyNoDurationAtNameSaysWhenItReadsNoDuration(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		duration string
		isSaid   bool
	}{
		{"functions alone", "export const Duration = { fromSeconds: (seconds: number): number => seconds };\n", true},
		{"a type alone", "export interface Duration {\n    readonly seconds: number;\n}\n", true},
		{"the class", durationClassFixture, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := durationAtNameFiles(instantSubject, "export const age = 1;\n")
			files[durationClassFile] = row.duration
			skipped := skippedNotes(expectDurationAtNames(test, files, instantSubject, nil))
			if !row.isSaid {
				if len(skipped) != 0 {
					test.Fatalf("a program whose Duration the rule reads says %q", skipped)
				}
				return
			}
			if len(skipped) != 1 || !strings.Contains(skipped[0], "Duration module exports no class Duration") {
				test.Fatalf("skipped notes are %q, want one that says why", skipped)
			}
		})
	}
}

// The message gives each way out, and names Instant, StopWatch and Deadline only where the program's nexus exports
// them, Instant as the type code holds one by there.
func TestConsistencyNoDurationAtNameNamesOnlyWhatTheProgramHas(test *testing.T) {
	test.Parallel()
	stopWatch := "export declare class StopWatch {\n    static start(): StopWatch;\n}\n"
	deadline := "export declare class Deadline {\n    hasPassed(): boolean;\n}\n"
	namesStopWatch := "`StopWatch` from '@nexus/source/time/StopWatch'"
	namesDeadline := "`Deadline` from '@nexus/source/time/Deadline'"
	plain := "export interface RowInterface { createdAt: Duration }\n"
	markedInstant := "export type InstantType = bigint & { readonly mark: true };\n" +
		"export const Instant = { compare: (left: InstantType, right: InstantType): number => Number(left - right) };\n"
	for _, row := range []struct {
		name string
		// others are the program's files beside Duration, by name, an empty one being taken away.
		others    map[string]string
		source    string
		says      []string
		neverSays []string
	}{
		{"with both", map[string]string{timeFolder + "StopWatch.ts": stopWatch, timeFolder + "Deadline.ts": deadline},
			durationAtNameDuration + plain,
			[]string{`"createdAt" ends in At`, "holds a `Duration`", "an `Instant` from '@nexus/source/time/Instant'",
				"`age`", namesStopWatch, namesDeadline, "`startedReading`"},
			[]string{"as well as", "InstantType"}},
		{"with StopWatch alone", map[string]string{timeFolder + "StopWatch.ts": stopWatch},
			durationAtNameDuration + plain, []string{namesStopWatch, "`startedReading`"}, []string{"Deadline"}},
		{"with Deadline alone", map[string]string{timeFolder + "Deadline.ts": deadline},
			durationAtNameDuration + plain, []string{namesDeadline, "`startedReading`"}, []string{"StopWatch"}},
		{"with neither", nil, durationAtNameDuration + plain, []string{"name it a reading, as `startedReading`"},
			[]string{"StopWatch", "Deadline"}},
		{"with modules that export none", map[string]string{timeFolder + "StopWatch.ts": "export const lap = 0;\n",
			timeFolder + "Deadline.ts": "export interface Deadline {}\n"}, durationAtNameDuration + plain,
			[]string{"`startedReading`"}, []string{"StopWatch", "Deadline"}},
		{"with no Instant", map[string]string{instantCapabilityFile: ""}, durationAtNameDuration + plain,
			[]string{"Hold the moment it names, or name the length"}, []string{"Instant"}},
		{"beside an Instant", nil,
			durationAtNameBoth + "export interface RowInterface { createdAt: Duration | Instant }\n",
			[]string{"can hold a `Duration`, a length of time, as well as an `Instant`"}, nil},
		{"beside a marked bigint", map[string]string{instantCapabilityFile: markedInstant},
			durationAtNameDuration + "import type { InstantType } from '@nexus/source/time/Instant';\n" +
				"export interface RowInterface { createdAt: Duration | InstantType }\n",
			[]string{"as well as an `InstantType`", "an `InstantType` from '@nexus/source/time/Instant'"}, nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := durationAtNameFiles(instantSubject, row.source)
			maps.Copy(files, row.others)
			maps.DeleteFunc(files, func(_ string, contents string) bool { return contents == "" })
			result := expectDurationAtNames(test, files, instantSubject, []string{"createdAt"})
			expectMessage(test, result.Diagnostics[0].Message.Description, row.says, row.neverSays)
		})
	}
}

// durationFieldSchemas are nexus's schemas of a duration and an instant, each holding the class code does.
const durationFieldSchemas = `import { BaseSchema } from '@nexus/source/schema/BooleanSchema';
import { Duration } from '@nexus/source/time/Duration';
import { Instant } from '@nexus/source/time/Instant';
export declare class DurationSchema<Admitted extends null | undefined = never>
    extends BaseSchema<Duration | Admitted, DurationSchema<Admitted>> {
    readonly decode: (value: unknown) => Duration | Admitted;
    readonly getDefault: () => Duration | Admitted | undefined;
    readonly optional: () => DurationSchema<Admitted | undefined>;
    protected make(): DurationSchema<Admitted>;
    nullable(): DurationSchema<Admitted | null>;
    fromSeconds(): DurationSchema<Admitted>;
}
export declare class InstantSchema extends BaseSchema<Instant, InstantSchema> {
    readonly decode: (value: unknown) => Instant;
    readonly getDefault: () => Instant | undefined;
    readonly optional: () => InstantSchema;
    protected make(): InstantSchema;
}
`

// durationFieldFixture is fieldNameFixture with nexus's time classes, their schemas and builders, and a Fields object
// of another file that holds durations.
func durationFieldFixture(source string) map[string]string {
	files := fieldNameFixture("import { Duration } from '@nexus/source/time/Duration';\n" + source)
	maps.Copy(files, timeClassShapes()[1].files)
	files["libraries/nexus/source/schema/DurationSchema.ts"] = durationFieldSchemas
	files[instructionBuildersFile] = strings.NewReplacer(
		"import { InstantSchema, NumberSchema,",
		"import { DurationSchema, InstantSchema } from '@nexus/source/schema/DurationSchema';\nimport { NumberSchema,",
		"export declare function instant(): InstantSchema;",
		"export declare function instant(): InstantSchema;\nexport declare function duration(): DurationSchema;",
	).Replace(files[instructionBuildersFile])
	files["SpanFields.ts"] = `import * as Schema from '@nexus/source/schema/Schema';
export const SpanFields = { timeout: Schema.duration(), age: Schema.duration() };
export const spanSchema = Schema.duration();
`
	return files
}

// runDurationFieldCases runs each row as its own parallel subtest.
func runDurationFieldCases(test *testing.T, cases []durationAtNameCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectDurationAtNames(test, durationFieldFixture(row.source), "subject.ts", row.want)
		})
	}
}

// A schema's field that holds a Duration is judged as the member it declares is, wherever its object is written and
// whatever modifiers follow it.
func TestConsistencyNoDurationAtNameReadsASchemasField(test *testing.T) {
	test.Parallel()
	runDurationFieldCases(test, []durationAtNameCase{
		{"of an entity, an object and a Fields object",
			`export const JobSchema = Schema.entity('Job', { createdAt: Schema.duration(), title: Schema.string() });
export const PageSchema = Schema.object({ seenAt: Schema.duration() });
export const JobFields = { started_at: Schema.duration(), ['endedAt']: Schema.duration(), 'readAt': Schema.duration() };
`, []string{"createdAt", "seenAt", "started_at", "'endedAt'", "'readAt'"}},
		{"through its modifiers, parentheses and a nested object", `export const JobFields = {
    createdAt: Schema.duration().optional(),
    endedAt: (Schema.duration().fromSeconds()).nullable().description('when it ended').optional(),
    run: Schema.object({ startedAt: Schema.duration().default(Duration.fromSeconds(5)) }),
};
`, []string{"createdAt", "endedAt", "startedAt"}},
		{"that is a const's schema, written out and as a shorthand", `import { spanSchema } from './SpanFields';
const seenAt = Schema.duration();
export const JobFields = { createdAt: spanSchema, seenAt };
`, []string{"createdAt", "seenAt"}},
		{"beside fields spread in", `import { SpanFields } from './SpanFields';
export const JobFields = { ...SpanFields, createdAt: Schema.duration() };
`, []string{"createdAt"}},
		{"that is one of two durations", `declare const isExact: boolean;
export const JobFields = { createdAt: isExact ? Schema.duration() : Schema.duration().optional() };
`, []string{"createdAt"}},
		{"that is a duration or an instant, judged whole as a member's union is", `declare const isExact: boolean;
export const JobFields = { createdAt: isExact ? Schema.duration() : Schema.instant() };
`, []string{"createdAt"}},
		{"taken from another field, under its name and under one of its own",
			`import { SpanFields } from './SpanFields';
const HeldFields = { createdAt: Schema.duration() };
export const JobFields = { createdAt: HeldFields.createdAt.optional(), endedAt: SpanFields.timeout };
`, []string{"createdAt", "endedAt"}},
		{"that holds a moment, a number, text or a list, or is named for its length", `export const JobFields = {
    createdAt: Schema.instant(),
    startedAt: Schema.number(),
    endedAt: Schema.string(),
    seenAt: Schema.array(Schema.duration()),
    age: Schema.duration(),
    at: Schema.duration(),
};
`, nil},
		{"that is a duration or something else", `declare const isExact: boolean;
export const JobFields = {
    createdAt: isExact ? Schema.duration() : Schema.number(),
    endedAt: isExact ? Schema.string() : Schema.duration(),
};
`, nil},
		{"of an outside service's schema",
			"export const RowExternalSchema = Schema.object({ created_at: Schema.duration() });\n", nil},
		{"that is no field: a const, a case's column, and a look-alike's",
			`import { LookAlikeSchema } from './LookAlike';
export const createdAt = Schema.duration();
export const cases = [{ name: 'a length', createdAt: Schema.duration() }];
declare const alike: LookAlikeSchema<Duration>;
export const AlikeFields = { createdAt: alike };
`, nil},
	})
}

// The message says what a field holds, not what its schema is: a length alone, or a length beside a moment.
func TestConsistencyNoDurationAtNameSaysWhatAFieldHolds(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		value     string
		says      []string
		neverSays []string
	}{
		{"a duration", "Schema.duration()", []string{`"createdAt" ends in At`, "holds a `Duration`"},
			[]string{"as well as"}},
		{"a duration or an instant", "isExact ? Schema.duration() : Schema.instant()",
			[]string{"can hold a `Duration`, a length of time, as well as an `Instant`"}, nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := durationFieldFixture("declare const isExact: boolean;\nexport const other = isExact;\n" +
				"export const JobFields = { createdAt: " + row.value + " };\n")
			result := expectDurationAtNames(test, files, "subject.ts", []string{"createdAt"})
			expectMessage(test, result.Diagnostics[0].Message.Description, row.says, row.neverSays)
		})
	}
}

// A field holds a number or a Duration, so nexus/consistency-require-time-unit and this rule never report the same one.
func TestConsistencyNoDurationAtNameNeverReportsATimeUnitsField(test *testing.T) {
	test.Parallel()
	files := durationFieldFixture(`import { RetryFields } from './RetryFields';
import { SpanFields } from './SpanFields';
declare const isExact: boolean;
export const JobFields = {
    createdAt: Schema.number(),
    updatedAt: Schema.duration(),
    seenAt: Schema.instant(),
    startedAt: isExact ? Schema.number() : Schema.duration(),
    endedAt: isExact ? Schema.instant() : Schema.duration(),
    readAt: isExact ? Schema.number() : Schema.instant(),
    sentAt: RetryFields.timeout,
    openedAt: SpanFields.timeout,
};
`)
	namesOf := func(result rule_testing.Result) []string {
		names := []string{}
		for _, finding := range result.Diagnostics {
			names = append(names, result.SourceFile.Text()[finding.Range.Pos():finding.Range.End()])
		}
		return names
	}
	numbers := namesOf(rule_testing.RunTypedFiles(test, ConsistencyRequireTimeUnit, files, "subject.ts"))
	durations := namesOf(rule_testing.RunTypedFiles(test, ConsistencyNoDurationAtName, files, "subject.ts"))
	if want := []string{"createdAt", "sentAt"}; !slices.Equal(numbers, want) {
		test.Errorf("the time rule reported %q, want %q", numbers, want)
	}
	if want := []string{"updatedAt", "endedAt", "openedAt"}; !slices.Equal(durations, want) {
		test.Errorf("this rule reported %q, want %q", durations, want)
	}
	for _, name := range durations {
		if slices.Contains(numbers, name) {
			test.Errorf("both rules reported %q", name)
		}
	}
}
