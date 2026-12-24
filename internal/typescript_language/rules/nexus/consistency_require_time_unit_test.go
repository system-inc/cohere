package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// timeUnitFixture is the program every row runs in: lib, a library whose options and contract declare times of their
// own spelling, an interface of ours another file declares, and a time module declaring an Instant and a Duration as
// the design's classes, and a number brand as Nexus's NumberIntegerType is.
func timeUnitFixture(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"types": [] }, "include": ["**/*.ts"] }`,
		"node_modules/request-kit/index.d.ts": `export interface RequestOptionsInterface {
    url: string;
    timeout?: number;
    retryDelay?: number;
}
export declare function get(url: string, options?: RequestOptionsInterface): void;
export interface PollerInterface {
    interval: number;
    startedAt: number;
}
`,
		"time.ts": `export class Instant {
    #nanoseconds: bigint;
    private constructor(nanoseconds: bigint) { this.#nanoseconds = nanoseconds; }
    equals(other: Instant): boolean { return this.#nanoseconds === other.#nanoseconds; }
}
export class Duration {
    #nanoseconds: bigint;
    private constructor(nanoseconds: bigint) { this.#nanoseconds = nanoseconds; }
    equals(other: Duration): boolean { return this.#nanoseconds === other.#nanoseconds; }
}
export type NumberIntegerType = number & { readonly NumberInteger: undefined };
`,
		"retry.ts": `export interface RetryInterface {
    timeout: number;
    createdAt: number;
    age: number;
    count: number;
    waitInSeconds: number;
}
`,
	}
}

// expectTimeUnitReports runs the rule on one file of the fixture and asserts its findings, each as its message id and
// the text of its range, through ExpectFindings or ExpectClean so every row is a case the documentation can show.
func expectTimeUnitReports(test *testing.T, source string, want []string) {
	test.Helper()
	expectTimeUnitReportsIn(test, timeUnitFixture("subject.ts", source), want)
}

// expectTimeUnitReportsIn is expectTimeUnitReports for the subject.ts of a program of its own.
func expectTimeUnitReportsIn(test *testing.T, files map[string]string, want []string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireTimeUnit, files, "subject.ts")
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

// timeUnitCase is one row: its source and the findings it gives.
type timeUnitCase struct {
	name   string
	source string
	want   []string
}

// runTimeUnitCases runs each row as its own parallel subtest.
func runTimeUnitCases(test *testing.T, cases []timeUnitCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectTimeUnitReports(test, row.source, row.want)
		})
	}
}

// A number whose name says it is a time, and names no unit, is asked to be a Duration for a span and an Instant for a
// moment, wherever it is declared.
func TestConsistencyRequireTimeUnitReportsATimeHeldAsABareNumber(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name:   "a span and a moment as members",
			source: `export interface RetryInterface { timeout: number; createdAt: number }`,
			want:   []string{"duration timeout", "instant createdAt"},
		},
		{
			name: "a name opening with expires, a moment, a span, or either",
			source: `export interface TokenInterface {
    expiresAt: number; expires_at: number; expiresIn: number; expiresAfter: number; expires: number; expiresOn: number;
}`,
			want: []string{
				"instant expiresAt", "instant expires_at", "duration expiresIn", "duration expiresAfter",
				"instantOrDuration expires", "instantOrDuration expiresOn",
			},
		},
		{
			name:   "optional, or a union with undefined or null",
			source: `export interface RetryInterface { retryDelay: number | undefined; maximumAge?: number; startTime: number | null }`,
			want:   []string{"duration retryDelay", "unitOrDuration maximumAge", "instantOrDuration startTime"},
		},
		{
			name: "a number brand",
			source: `import type { NumberIntegerType } from './time';
export interface CacheInterface { cacheTtl: NumberIntegerType }`,
			want: []string{"duration cacheTtl"},
		},
		{
			name:   "a parameter",
			source: `export function poll(interval: number, pollDuration = 5): number { return interval + pollDuration; }`,
			want:   []string{"duration interval", "duration pollDuration"},
		},
		{
			name: "a variable, inferred, at the top or local, and a renaming or array binding",
			source: `export const elapsed = 5;
export function wait(row: { span: number }, pair: [number]): number {
    let lastSeenAt = 0;
    const { span: startTime } = row;
    const [backoffInterval] = pair;
    return lastSeenAt + startTime + backoffInterval;
}`,
			want: []string{
				"duration elapsed",
				"instant lastSeenAt",
				"instantOrDuration startTime",
				"duration backoffInterval",
			},
		},
		{
			name: "a class's property, private field, getter and parameter property",
			source: `export class Session {
    idleTimeout = 30;
    #renewedAt = 0;
    get sessionAge(): number { return this.#renewedAt; }
    constructor(private readonly lockDuration: number) {}
}`,
			want: []string{
				"duration idleTimeout",
				"instant #renewedAt",
				"unitOrDuration sessionAge",
				"duration lockDuration",
			},
		},
		{
			name:   "a key of an untyped literal, quoted or not",
			source: `export const cache = { staleTtl: 60, 'flushInterval': 10, label: 'x' };`,
			want:   []string{"duration staleTtl", "duration 'flushInterval'"},
		},
		{
			name:   "a quoted key no identifier could spell names something outside the language",
			source: `export const directives = { 'max-age': 60, 'retry-delay': 5, 'idleTimeout': 1 };`,
			want:   []string{"duration 'idleTimeout'"},
		},
		{
			name:   "an opening word decides before an ending word",
			source: `export interface RunInterface { elapsedTime: number; expiresAt: number; jobElapsed: number }`,
			want:   []string{"duration elapsedTime", "instant expiresAt", "duration jobElapsed"},
		},
		{
			name: "a name ending in two words that say a time together",
			source: `export interface LimitInterface { resetAfter: number; retryAfter?: number }
export interface ClipInterface { timeStart: number; timeEnd: number | null }
export interface WindowInterface { bucketResetAfter: number }
export const RETRY_AFTER = 5;
export interface PartInterface { clipTimeStart: number; clipTimeEnd: number }`,
			want: []string{
				"duration resetAfter", "duration retryAfter", "duration timeStart", "duration timeEnd",
				"duration bucketResetAfter", "duration RETRY_AFTER", "duration clipTimeStart", "duration clipTimeEnd",
			},
		},
		{
			name:   "a name in capitals, its words split at underscores",
			source: `export const DEFAULT_TIMEOUT = 5000; export const CACHE_TTL = 60;`,
			want:   []string{"duration DEFAULT_TIMEOUT", "duration CACHE_TTL"},
		},
		{
			name:   "a unit without In names none",
			source: `export interface RetryInterface { delayMilliseconds: number; secondsTimeout: number }`,
			want:   []string{"duration secondsTimeout"},
		},
		{
			name:   "an age offers its unit beside the Duration",
			source: `export interface PersonInterface { age: number; cacheAge?: number; ageInYears: number }`,
			want:   []string{"unitOrDuration age", "unitOrDuration cacheAge"},
		},
		{
			name: "a position read off the default library under a time's name",
			source: `export function locate(text: string, items: string[]): number {
    const insertAt = text.indexOf('x');
    const at = items.findIndex((item) => item === 'x');
    const lastAt = items.length;
    const startTime = (text.search(/x/));
    const [firstAt = text.lastIndexOf('x')] = [] as number[];
    return insertAt + at + lastAt + startTime + firstAt;
}`,
			want: []string{
				"position insertAt",
				"position at",
				"position lastAt",
				"position startTime",
				"position firstAt",
			},
		},
		{
			name: "a position of our own, or one a loop counts, is a time's name only",
			source: `class Ledger { indexOf(entry: string): number { return entry.length; } length = 0; }
export function locate(ledger: Ledger, text: string): number {
    const foundAt = ledger.indexOf('x');
    const endAt = ledger.length;
    let total = 0;
    for (let at = 0; at < text.length; at += 1) { total += at; }
    const shiftedAt = text.indexOf('x') + 1;
    const stampedAt = Date.now();
    const sizedAt = new Set<number>().size;
    return foundAt + endAt + total + shiftedAt + stampedAt + sizedAt;
}`,
			want: []string{
				"instant foundAt",
				"instant endAt",
				"instant at",
				"instant shiftedAt",
				"instant stampedAt",
				"instant sizedAt",
			},
		},
		{
			name:   "In before a word that is no unit names none",
			source: `export interface VisitInterface { checkInTime: number; signInAt: number }`,
			want:   []string{"instantOrDuration checkInTime", "instant signInAt"},
		},
		{
			name:   "a key of an untyped literal in an array",
			source: `export const cases = [{ input: 'a', timeout: 5 }];`,
			want:   []string{"duration timeout"},
		},
	})
}

// A name that names its unit, a time that is a Duration, an Instant or text, a name with no time word, and a function,
// give nothing.
func TestConsistencyRequireTimeUnitLeavesUnitsTimeValuesAndOtherNames(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "In and a unit, anywhere in the name",
			source: `export interface RetryInterface {
    timeoutInMilliseconds: number;
    expiresInSeconds: number;
    elapsedInNanoseconds: number;
    retryDelayInMicroseconds: number;
    lockInMinutesTimeout: number;
    windowInHours: number;
    ageInDays: number;
    cycleInWeeks: number;
    ageInYears: number;
    tenureInMonths: number;
    CACHE_TTL_IN_SECONDS: number;
}`,
			want: []string{},
		},
		{
			name: "an Instant, a Duration and text",
			source: `import type { Duration, Instant } from './time';
export interface RowInterface { createdAt: Instant; updatedAt: string; delay: Duration; expiresAt?: Instant | null }`,
			want: []string{},
		},
		{
			name:   "no time word, by whole words",
			source: `export interface PulseInterface { heartbeat: number; format: number; page: number; runtime: number; status: number }`,
			want:   []string{},
		},
		{
			name: "one word of two that say a time only together, or both with a word between or after",
			source: `export interface CountInterface {
    reset: number; retry: number; after: number; start: number; end: number; when: number;
    rowsAfter: number; lineStart: number; lineEnd: number; resetCount: number; retryLimit: number;
    timeZoneOffset: number; resetRowsAfter: number; timeOfStart: number;
    retryAfterCount: number; timeStartIndex: number;
}`,
			want: []string{},
		},
		{
			name: "two words that say a time together, with a unit, or held as a Duration or text",
			source: `import type { Duration } from './time';
export interface LimitInterface { retryAfterInSeconds: number; resetAfter: Duration }
export interface ClipInterface { timeStartInMilliseconds: number; timeEnd: string }`,
			want: []string{},
		},
		{
			name:   "functions and methods are named by their verbs",
			source: `export function formatTime(): string { return ''; } export function startedAt(): number { return 0; } export class Clock { elapsed(): number { return 0; } }`,
			want:   []string{},
		},
		{
			name: "a type, an enum's member and an import are no values of ours",
			source: `import { type NumberIntegerType as RetryDelay } from './time';
export type CreatedAt = number;
export type CacheTtl = RetryDelay;
export enum Defaults { timeout = 5, createdAt = 0 }`,
			want: []string{},
		},
		{
			name: "types other than a number",
			source: `export enum RetryDelay { Short = 1, Long = 2 }
export const enum Cadence { Slow = 1 }
export interface RunInterface {
    retryDelay: RetryDelay;
    cadenceInterval: Cadence.Slow;
    createdAt: bigint;
    timeout: number | string;
    expiresAt: Date;
    onTimeout: () => number;
    startTime: any;
    endTime: unknown;
    pauseDuration: undefined | null;
    holdInterval: { seconds: 1 } & { exact: true };
}
export function wait<Span>(delay: Span & number): void { void delay; }`,
			want: []string{},
		},
		{
			name:   "a destructured member takes the member's name",
			source: `export function read(row: { timeout: number }): number { const { timeout } = row; return timeout; }`,
			want:   []string{"duration timeout"},
		},
	})
}

// A name a library, lib or an External type declares, or one repeating a declaration of ours judged elsewhere, gives
// nothing; a name of ours beside it still does.
func TestConsistencyRequireTimeUnitLeavesNamesDeclaredElsewhere(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "a library's options passed, and its members implemented",
			source: `import { get, type PollerInterface } from 'request-kit';
get('https://example.com', { url: 'x', timeout: 5, retryDelay: 1 });
export class Poller implements PollerInterface { interval = 5; startedAt = 0; }`,
			want: []string{},
		},
		{
			name:   "lib's members",
			source: `export const entry: Partial<PerformanceEntry> = { startTime: 0, duration: 5 };`,
			want:   []string{},
		},
		{
			name: "an External type's members, and its keys",
			source: `export interface TokenResponseExternalInterface { expires_in: number; expiresAt: number }
export type CookieExternalType = { maxAge: number };
export const token: TokenResponseExternalInterface = { expires_in: 3600, expiresAt: 0 };`,
			want: []string{},
		},
		{
			name: "a member added to a library's interface",
			source: `declare module 'request-kit' { interface PollerInterface { stoppedAt: number } }
export {};`,
			want: []string{},
		},
		{
			name: "a member our own base declares is judged at the base",
			source: `export interface RetryInterface { timeout: number }
export class Retry implements RetryInterface { timeout = 5; }
export interface WideRetryInterface extends RetryInterface { timeout: number }`,
			want: []string{"duration timeout"},
		},
		{
			name: "a key a declared member of ours types follows the member",
			source: `export interface RetryInterface { timeoutInMilliseconds: number; delay: number }
export const retry: RetryInterface = { timeoutInMilliseconds: 5, delay: 1 };`,
			want: []string{"duration delay"},
		},
		{
			name:   "a setter beside its getter",
			source: `export class Lease { #span = 0; get leaseDuration(): number { return this.#span; } set leaseDuration(value: number) { this.#span = value; } }`,
			want:   []string{"duration leaseDuration"},
		},
		{
			name:   "a Record's entries name entries",
			source: `export const timeouts: Record<string, number> = { connectTimeout: 5, 'readTimeout': 10 };`,
			want:   []string{},
		},
		{
			name:   "a key of a literal under unknown is the literal's",
			source: `export const payload: unknown = { timeout: 5 };`,
			want:   []string{"duration timeout"},
		},
		{
			// A literal is never a string, so lib's String.prototype.at gives its key nothing (loom's J-ts2pfzz).
			name: "a key returned as our interface or a string follows the interface's member",
			source: `export interface StageReportInterface { stage: string; at: number }
export function reportOf(text: string): StageReportInterface | string {
    return text === '' ? 'no stage' : { stage: text, at: 1 };
}`,
			want: []string{"instant at"},
		},
	})
}

// A member typed by reference to another's, `Source['key']`, is left to its source under the source's name, and under
// a time's name of its own is judged as the time its source's name says.
func TestConsistencyRequireTimeUnitFollowsAMemberTakenByReference(test *testing.T) {
	test.Parallel()
	retry := `import type { RetryInterface } from './retry';
`
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "a property signature under its source's name, alone or beside undefined and null",
			source: retry + `export interface WaitInterface { timeout: RetryInterface['timeout'] }
export interface MaybeWaitInterface { timeout: RetryInterface['timeout'] | undefined }
export interface NullWaitInterface { timeout?: (RetryInterface['timeout']) | null }`,
			want: []string{},
		},
		{
			name: "a class's field under its source's name, alone or beside undefined and null",
			source: retry + `export class Wait { timeout: RetryInterface['timeout'] = 5; }
export class MaybeWait { timeout: RetryInterface['timeout'] | undefined; }
export class NullWait { #timeout: RetryInterface['timeout'] | null = null; read() { return this.#timeout; } }`,
			want: []string{},
		},
		{
			name: "a parameter property under its source's name, alone or beside undefined and null",
			source: retry + `export class Wait { constructor(readonly timeout: RetryInterface['timeout']) {} }
export class MaybeWait { constructor(readonly timeout: RetryInterface['timeout'] | undefined) {} }
export class NullWait { constructor(readonly timeout: RetryInterface['timeout'] | null) {} }`,
			want: []string{},
		},
		{
			name: "a getter under its source's name, alone or beside undefined and null",
			source: retry + `export class Wait { get timeout(): RetryInterface['timeout'] { return 5; } }
export class MaybeWait { get timeout(): RetryInterface['timeout'] | undefined { return undefined; } }
export class NullWait { get timeout(): RetryInterface['timeout'] | null { return null; } }`,
			want: []string{},
		},
		{
			name: "a property signature under a name of its own, alone or beside undefined and null",
			source: retry + `export interface WaitInterface { endTime: RetryInterface['timeout'] }
export interface MaybeWaitInterface { endTime: RetryInterface['timeout'] | undefined }
export interface NullWaitInterface { endTime?: (RetryInterface['timeout']) | null }`,
			want: []string{"duration endTime", "duration endTime", "duration endTime"},
		},
		{
			name: "a class's field under a name of its own, alone or beside undefined and null",
			source: retry + `export class Wait { endTime: RetryInterface['timeout'] = 5; }
export class MaybeWait { endTime: RetryInterface['timeout'] | undefined; }
export class NullWait { #endTime: RetryInterface['timeout'] | null = null; read() { return this.#endTime; } }`,
			want: []string{"duration endTime", "duration endTime", "duration #endTime"},
		},
		{
			name: "a parameter property under a name of its own, alone or beside undefined and null",
			source: retry + `export class Wait { constructor(readonly endTime: RetryInterface['timeout']) {} }
export class MaybeWait { constructor(readonly endTime: RetryInterface['timeout'] | undefined) {} }
export class NullWait { constructor(readonly endTime: RetryInterface['timeout'] | null) {} }`,
			want: []string{"duration endTime", "duration endTime", "duration endTime"},
		},
		{
			name: "a getter under a name of its own, alone or beside undefined and null",
			source: retry + `export class Wait { get endTime(): RetryInterface['timeout'] { return 5; } }
export class MaybeWait { get endTime(): RetryInterface['timeout'] | undefined { return undefined; } }
export class NullWait { get endTime(): RetryInterface['timeout'] | null { return null; } }`,
			want: []string{"duration endTime", "duration endTime", "duration endTime"},
		},
		{
			name: "NonNullable under its source's name, around a union, in parentheses and nested",
			source: retry + `export interface WaitInterface { timeout: NonNullable<RetryInterface['timeout']> }
export interface UnionWaitInterface { timeout: NonNullable<RetryInterface['timeout'] | null> }
export interface ParenthesizedWaitInterface { timeout: (NonNullable<(RetryInterface['timeout'])>) }
export interface NestedWaitInterface { timeout: NonNullable<NonNullable<RetryInterface['timeout']> | undefined> }
export interface NullWaitInterface { timeout: NonNullable<RetryInterface['timeout']> | null }
export class Wait { get timeout(): NonNullable<RetryInterface['timeout']> { return 5; } }`,
			want: []string{},
		},
		{
			name: "NonNullable under a name of its own, around a union, in parentheses and nested",
			source: retry + `export interface WaitInterface { endTime: NonNullable<RetryInterface['timeout']> }
export interface UnionWaitInterface { endTime: NonNullable<RetryInterface['timeout'] | null> }
export interface ParenthesizedWaitInterface { endTime: (NonNullable<(RetryInterface['timeout'])>) }
export interface NestedWaitInterface { endTime: NonNullable<NonNullable<RetryInterface['timeout']> | undefined> }
export interface NullWaitInterface { endTime: NonNullable<RetryInterface['timeout']> | null }
export class Wait { get endTime(): NonNullable<RetryInterface['timeout']> { return 5; } }`,
			want: []string{
				"duration endTime",
				"duration endTime",
				"duration endTime",
				"duration endTime",
				"duration endTime",
				"duration endTime",
			},
		},
		{
			name: "a NonNullable of our own, and another of the library's types, are not followed",
			source: retry + `type NonNullable<Value> = Value;
export interface WaitInterface { timeout: NonNullable<RetryInterface['timeout']> }
export interface EndInterface { endTime: NonNullable<RetryInterface['timeout']> }
export interface AwaitedInterface { endTime: Awaited<RetryInterface['timeout']> }`,
			want: []string{"duration timeout", "instantOrDuration endTime", "instantOrDuration endTime"},
		},
		{
			name: "a source that says a moment, an age, no time, and its unit",
			source: retry + `export interface WaitInterface {
    openDuration: RetryInterface['createdAt'];
    waitTime: RetryInterface['age'];
    delay: RetryInterface['count'];
    startedAt: RetryInterface['waitInSeconds'];
}`,
			want: []string{
				"instant openDuration",
				"unitOrDuration waitTime",
				"duration delay",
				"instant startedAt",
			},
		},
		{
			name: "a source that could be either leaves the name its own kind",
			source: `interface RunInterface { startTime: number }
export interface WaitInterface { delay: RunInterface['startTime']; stoppedAt: RunInterface['startTime'] }
export interface EndInterface { endTime: RunInterface['startTime'] }`,
			want: []string{
				"instantOrDuration startTime", "duration delay", "instant stoppedAt", "instantOrDuration endTime",
			},
		},
		{
			name: "a library's member, and a name that says no time",
			source: `import type { RequestOptionsInterface } from 'request-kit';
export interface WaitInterface {
    timeout: RequestOptionsInterface['timeout'];
    limit: RequestOptionsInterface['timeout'];
    startTime: RequestOptionsInterface['retryDelay'];
}`,
			want: []string{"duration startTime"},
		},
		{
			name: "a parameter, a variable, a union of more, and a key that is no literal choose their own name",
			source: retry + `type TimeoutKeyType = 'timeout';
export function wait(timeout: RetryInterface['timeout']): number { return timeout; }
export const timeout: RetryInterface['timeout'] = 5;
export interface WaitInterface { timeout: RetryInterface['timeout'] | RetryInterface['age'] }
export interface KeyedWaitInterface { timeout: RetryInterface[TimeoutKeyType] }`,
			want: []string{"duration timeout", "duration timeout", "duration timeout", "duration timeout"},
		},
	})
}

// A member that renames its source is a number where the source, in another file, is one, and a Duration where the
// source becomes one, so the finding goes with it.
func TestConsistencyRequireTimeUnitFollowsItsSourcesType(test *testing.T) {
	test.Parallel()
	files := timeUnitFixture("subject.ts", `import type { RetryInterface } from './retry';
export interface WaitInterface { endTime: RetryInterface['timeout'] }`)
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireTimeUnit, files, "subject.ts")
	rule_testing.ExpectFindings(test, result, "duration")
	files["retry.ts"] = `import type { Duration } from './time';
export interface RetryInterface { timeout: Duration }`
	result = rule_testing.RunTypedFiles(test, ConsistencyRequireTimeUnit, files, "subject.ts")
	rule_testing.ExpectClean(test, result)
}

// A value that shows whether it is a moment or a span decides before the name does, and one that doesn't leaves the
// name its own kind.
func TestConsistencyRequireTimeUnitReadsWhichTimeTheValueShows(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "one moment taken from another",
			source: `export function measure(startedAt: Date, row: { readonly endedAt: Date }, beganAt: number) {
    const start = performance.now();
    const loadTime = performance.now() - start;
    const drawTime = (Date.now()) - (startedAt.getTime());
    const sinceTime = row.endedAt.getTime() - beganAt;
    const spentAt = Date.now() - beganAt;
    const ownAge = Date.now() - beganAt;
    return [loadTime, drawTime, sinceTime, spentAt, ownAge];
}`,
			want: []string{
				"instant beganAt", "duration loadTime", "duration drawTime", "duration sinceTime", "duration spentAt",
				"unitOrDuration ownAge",
			},
		},
		{
			name: "of a member, a private field and a name that says its unit",
			source: `export class Page {
    #openedAt = 0;
    #closedAtInMilliseconds = 0;
    readonly openTime = this.#closedAtInMilliseconds - this.#openedAt;
    readonly shown = { showTime: (window.performance.now() - this.#openedAt) };
    wait(waitTime = this.#closedAtInMilliseconds - this.#openedAt) { return waitTime; }
}`,
			want: []string{
				"instant #openedAt", "duration openTime", "duration showTime", "duration waitTime",
			},
		},
		{
			name: "of a const handed on, as a shorthand key, a key and another name",
			source: `export function measure(startedAt: number, waitTime: number) {
    const spent = (Date.now() - startedAt);
    const loadTime = spent;
    let drawTime = Date.now() - startedAt;
    drawTime = 5;
    return [{ loadTime: spent }, { drawTime }, { waitTime }, loadTime];
}
export function report(startedAt: number) {
    const loadTime = Date.now() - startedAt;
    return { loadTime };
}`,
			want: []string{
				"instant startedAt", "instantOrDuration waitTime", "duration loadTime", "duration drawTime",
				"duration loadTime", "instantOrDuration drawTime", "instantOrDuration waitTime",
				"instant startedAt", "duration loadTime", "duration loadTime",
			},
		},
		{
			name: "a reading of the clock",
			source: `const startTime = Date.now();
const endTime = (new Date().getTime());
const timeout = globalThis.Date.now();
const age = Date.now();
export const all = [startTime, endTime, timeout, age];`,
			want: []string{"instant startTime", "instant endTime", "instant timeout", "instant age"},
		},
		{
			name: "a value that shows neither",
			source: `const opened = 5;
let moved = Date.now();
moved = 5;
declare const waitTime: number;
declare const table: Record<string, number>;
const WARNING_TIME = 5 * 60 * 1000;
const pageTime = performance.now();
const page = performance;
const framePageTime = window.performance.now();
const namedPageTime = page.now();
const openTime = Date.now() - 5000;
const leftTime = 5000 - Date.now();
const heldTime = Date.now() - opened;
const movedTime = Date.now() - moved;
const windowTime = Date.now() - waitTime;
const tableTime = Date.now() - table['openedAt'];
const laterTime = Date.now() + Date.now();
export const all = [
    WARNING_TIME, pageTime, framePageTime, namedPageTime, openTime, leftTime, heldTime, movedTime, windowTime, tableTime, laterTime,
];`,
			want: []string{
				"instantOrDuration waitTime", "instantOrDuration WARNING_TIME", "instantOrDuration pageTime",
				"instantOrDuration framePageTime", "instantOrDuration namedPageTime", "instantOrDuration openTime",
				"instantOrDuration leftTime", "instantOrDuration heldTime", "instantOrDuration movedTime",
				"instantOrDuration windowTime", "instantOrDuration tableTime", "instantOrDuration laterTime",
			},
		},
		{
			name: "a clock of our own, and a function that only shares a clock's name",
			source: `class Counter { now(): number { return 1; } getTime(): number { return 1; } }
const counter = new Counter();
function now(): number { return 1; }
const startTime = counter.now();
const endTime = counter.getTime();
const ownTime = now();
const loadTime = counter.now() - counter.getTime();
const parsedTime = Date.parse('2026-01-01');
export const all = [startTime, endTime, ownTime, loadTime, parsedTime];`,
			want: []string{
				"instantOrDuration startTime", "instantOrDuration endTime", "instantOrDuration ownTime",
				"instantOrDuration loadTime", "instantOrDuration parsedTime",
			},
		},
	})
}

// Each message names the name and what it should be, and says a number that stays names its unit.
func TestConsistencyRequireTimeUnitNamesWhatTheTimeShouldBe(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyRequireTimeUnit,
		timeUnitFixture("subject.ts", `export interface RetryInterface {
    timeout: number;
    createdAt: number;
    loadTime: number;
    age: number;
}
export const insertAt = 'text'.indexOf('x');`),
		"subject.ts",
	)
	if len(result.Diagnostics) != 5 {
		test.Fatalf("expected 5 findings, got %d", len(result.Diagnostics))
	}
	for index, expected := range []struct{ name, kind, example string }{
		{"timeout", "a Duration", "`maximumAgeInMilliseconds`"},
		{"createdAt", "an Instant", "`lastRefillInMilliseconds`"},
		{"loadTime", "an Instant, and a span, how long it takes, is a Duration", "`loadTimeInMilliseconds`"},
		{"age", "a Duration", "`ageInYears`"},
		{"insertAt", "a position, read off `indexOf`", "`index` or `position`"},
	} {
		description := result.Diagnostics[index].Message.Description
		for _, part := range []string{`"` + expected.name + `"`, expected.kind, expected.example} {
			if !strings.Contains(description, part) {
				test.Errorf("the message for %s doesn't say %s: %s", expected.name, part, description)
			}
		}
	}
}

// A key written in brackets, `['timeout']`, declares the name its text spells, so it is judged as the same key without
// them is: by the member's type, its source, its initializer and the record that gives it.
func TestConsistencyRequireTimeUnitReadsAKeyInBrackets(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "of a literal, an interface and a class",
			source: `export const cache = { ['timeout']: 5, 'idleTimeout': 5 };
export interface CacheInterface { ['timeout']: number; ['createdAt']?: number }
export class Cache {
    ['timeout'] = 5;
    get ['maximumAge'](): number { return 5; }
    static ['startTime']: number | null;
}`,
			want: []string{
				"duration 'timeout'", "duration 'idleTimeout'",
				"duration 'timeout'", "instant 'createdAt'",
				"duration 'timeout'", "unitOrDuration 'maximumAge'", "instantOrDuration 'startTime'",
			},
		},
		{
			name: "that holds text, or a function, or says no time or its unit",
			source: `export const cache = { ['timeout']: '5s', ['count']: 5, ['ageInYears']: 5 };
export interface CacheInterface { ['timeout']: string; ['interval']: () => number }
export class Cache { ['timeout'] = '5s'; ['delay'](): number { return 5; } }`,
			want: []string{},
		},
		{
			name: "typed by reference to another's member, under its name and under one of its own",
			source: `import type { RetryInterface } from './retry';
export interface WaitInterface { ['timeout']: RetryInterface['timeout']; ['endTime']: RetryInterface['timeout'] }`,
			want: []string{"duration 'endTime'"},
		},
		{
			name:   "that holds a position read off the default library",
			source: `export const found = { ['insertAt']: 'text'.indexOf('x') };`,
			want:   []string{"position 'insertAt'"},
		},
		{
			name: "that names a record's entry, or that its declaration gives",
			source: `import type { RetryInterface } from './retry';
export const limits: Record<string, number> = { ['timeout']: 5 };
export const retry: Partial<RetryInterface> = { ['timeout']: 5 };
export class Retry implements Pick<RetryInterface, 'timeout'> { ['timeout'] = 5; }`,
			want: []string{},
		},
	})
}
