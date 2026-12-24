package nexus

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The platform's Date's home as nexus has it, beside an Instant that makes no Date, and the file each case judges.
const (
	nativeDateFile         = "libraries/nexus/source/time/NativeDate.ts"
	nativeDateInstantClass = "export declare class Instant {\n    static fromDate(date: Date): Instant;\n" +
		"    static fromMillisecondsSinceUnixEpoch(milliseconds: number): Instant;\n" +
		"    toMillisecondsSinceUnixEpoch(): number;\n}\n"
	nativeDateFixture = `import type { Instant } from '@nexus/source/time/Instant';
export type NativeDateType = Pick<Date, 'getTime' | 'getUTCDay'>;
interface NativeDateInterface extends Pick<DateConstructor, 'now' | 'UTC'> {
    new (value: number | string): NativeDateType;
}
export const NativeDate: NativeDateInterface = Date;
export function libraryDateFromInstant(instant: Instant): Date {
    return new Date(instant.toMillisecondsSinceUnixEpoch());
}
`
	// nativeDateWorkers is a package's global declarations, reached by the tsconfig's `types`, as Cloudflare's are.
	nativeDateWorkers = `interface Headers { get(name: string): string | null }
interface BucketHTTPMetadata { contentType?: string; cacheExpiry?: Date }
interface BucketPutOptions { httpMetadata?: BucketHTTPMetadata | Headers }
declare abstract class BucketObject {
    readonly key: string;
    readonly uploaded: Date;
    readonly httpMetadata?: BucketHTTPMetadata;
}
declare abstract class Bucket { put(key: string, value: string, options?: BucketPutOptions): Promise<BucketObject> }
interface QueueMessage<Body = unknown> { readonly id: string; readonly timestamp: Date; readonly body: Body }
`
	// nativeDateAssert is nexus's Assert.equal and its fake, whose mapped types stand between a literal and the
	// library's own property.
	nativeDateAssert = `
export type AssertReadonlyType<Value, Depth extends readonly unknown[] = []> = Depth['length'] extends 8
    ? Value
    : Value extends RegExp | ((...values: never[]) => unknown)
      ? Value
      : Value extends object
        ? { readonly [Key in keyof Value]: AssertReadonlyType<Value[Key], [...Depth, unknown]> }
        : Value;
export declare const Assert: {
    readonly equal: <Value>(
        actual: AssertReadonlyType<Value>,
        expected: AssertReadonlyType<Value>,
        reason?: string,
    ) => void;
};
export type TestFakeGivenType<Interface> = { readonly [Member in keyof Interface]?: Interface[Member] };
export declare function fakeOf<Interface>(name: string, given: TestFakeGivenType<Interface>): Interface;
`
	nativeDateHeader = "import { Instant } from '@nexus/source/time/Instant';\n" +
		"import { libraryDateFromInstant } from '@nexus/source/time/NativeDate';\n" +
		"declare const at: Instant;\ndeclare const flag: boolean;\ndeclare const bucket: Bucket;\n" +
		"export const used = [Instant, libraryDateFromInstant, at, flag, bucket];\n"
)

// nativeDateFiles is the fixture's program with source as the subject at subject.
func nativeDateFiles(subject string, source string) map[string]string {
	tsconfig := strings.Replace(noDateTsconfig, `"types": []`, `"types": ["workerish"]`, 1)
	files := noDateFiles(subject, source, map[string]string{
		"tsconfig.json":                           tsconfig,
		instantCapabilityFile:                     nativeDateInstantClass,
		"libraries/nexus/source/errors/Assert.ts": nativeDateAssert,
		"node_modules/workerish/index.d.ts":       nativeDateWorkers,
		"node_modules/workerish/package.json":     `{ "name": "workerish", "types": "index.d.ts" }`,
	})
	if subject != nativeDateFile {
		files[nativeDateFile] = nativeDateFixture
	}
	return files
}

// runNativeDateCases runs each case below header and expects its findings, or none.
func runNativeDateCases(test *testing.T, header string, cases []noDateCase) {
	test.Helper()
	for _, nativeCase := range cases {
		test.Run(nativeCase.name, func(test *testing.T) {
			test.Parallel()
			subject := nativeCase.subject
			if subject == "" {
				subject = noDateSubject
			}
			files := nativeDateFiles(subject, header+nativeCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, subject)
			if len(nativeCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, nativeCase.wantIds...)
		})
	}
}

// TestCorrectnessNoDateLeavesALibrarysDateFromItsHome: the Date libraryDateFromInstant makes is left alone given
// straight to a library, through a choice, a union of what the library takes, a fake or an assertion's mapped type, or
// returned in an object of the library's type. Anywhere else it is kept, and a function of that name declared anywhere
// else has no such edge.
func TestCorrectnessNoDateLeavesALibrarysDateFromItsHome(test *testing.T) {
	test.Parallel()
	runNativeDateCases(test, nativeDateHeader, []noDateCase{
		{name: "a property of one type of a union", source: "export const put = bucket.put('key', 'value', " +
			"{ httpMetadata: { cacheExpiry: libraryDateFromInstant(at) } });\n"},
		{name: "chosen, or undefined, inside a choice of its own", source: "export const put = bucket.put('key', " +
			"'value', {\n    httpMetadata: flag ? undefined : { cacheExpiry: flag ? undefined : " +
			"libraryDateFromInstant(at) },\n});\n"},
		{name: "a fake of a library's class", source: "import { fakeOf } from '@nexus/source/errors/Assert';\n" +
			"export const fake = fakeOf<BucketObject>('object', " +
			"{ key: 'a', uploaded: libraryDateFromInstant(at) });\n"},
		{name: "what an assertion expects of a library's metadata",
			source: "import { Assert } from '@nexus/source/errors/Assert';\n" +
				"export function check(object: BucketObject): void {\n    const httpMetadata = object.httpMetadata;\n" +
				"    Assert.equal(httpMetadata, { contentType: 'text/plain', cacheExpiry: " +
				"libraryDateFromInstant(at) });\n}\n"},
		{name: "a library's message our function returns", source: "export function message(): QueueMessage {\n" +
			"    return { id: 'a', timestamp: libraryDateFromInstant(at), body: undefined };\n}\n"},
		{name: "a library's parameter, imported under another name",
			source: "import { libraryDateFromInstant as dateOf } from '@nexus/source/time/NativeDate';\n" +
				"import { formatDay } from 'calendarish';\nexport const label = formatDay(dateOf(at));\n"},
		{name: "bound to our variable", source: "export const day = libraryDateFromInstant(at);\n",
			wantIds: []string{noDateToDateKept}},
		{name: "a choice bound to our variable", source: "export const day = flag ? undefined : " +
			"libraryDateFromInstant(at);\n", wantIds: []string{noDateToDateKept}},
		{name: "what a choice asks", source: "import { formatDay } from 'calendarish';\n" +
			"export const label = formatDay(libraryDateFromInstant(at) ? 1 : 0);\n",
			wantIds: []string{noDateToDateKept}},
		{name: "what another is missing for", source: "import { formatDay } from 'calendarish';\n" +
			"declare const days: number | undefined;\n" +
			"export const label = formatDay(days ?? libraryDateFromInstant(at));\n" +
			"export const other = formatDay(days || (libraryDateFromInstant(at)));\n"},
		{name: "what another operator reads", source: "import { formatDay } from 'calendarish';\n" +
			"export const label = formatDay(libraryDateFromInstant(at) && 1);\n",
			wantIds: []string{noDateToDateKept}},
		{name: "a property of ours", source: "interface OrderInterface { readonly placed: object }\n" +
			"export const order: OrderInterface = { placed: libraryDateFromInstant(at) };\n",
			wantIds: []string{noDateToDateKept}},
		{name: "a property ours in one type of a union and the library's in another",
			source: "interface OrderInterface { cacheExpiry: object }\n" +
				"export const order: OrderInterface | BucketHTTPMetadata = { cacheExpiry: " +
				"libraryDateFromInstant(at) };\n", wantIds: []string{noDateToDateKept}},
		{name: "a look-alike of ours", source: "import { formatDay } from 'calendarish';\n" +
			"const own = { libraryDateFromInstant: (): ReturnType<typeof libraryDateFromInstant> => {\n" +
			"    throw new Error('none');\n} };\nexport const label = formatDay(own.libraryDateFromInstant());\n",
			wantIds: []string{noDateHeld}},
	})
}

// TestCorrectnessNoDateKeepsTheNativeDateForTests: what the home exports beside libraryDateFromInstant is imported by a
// test, a file in a tests folder and the test tripwires alone. Any other file is reported at each name it takes, or
// once where it takes the whole module, by the alias or a relative path, as a value or a type.
func TestCorrectnessNoDateKeepsTheNativeDateForTests(test *testing.T) {
	test.Parallel()
	home := "'@nexus/source/time/NativeDate'"
	uses := "import { NativeDate, type NativeDateType } from " + home + ";\n" +
		"export const made: NativeDateType = new NativeDate(NativeDate.now());\n"
	runNativeDateCases(test, "", []noDateCase{
		{name: "the home itself", subject: nativeDateFile, source: nativeDateFixture},
		{name: "a test", subject: "source/orders/Orders.Test.ts", source: uses},
		{name: "a fixture in a tests folder", subject: "source/orders/tests/OrdersFixture.ts", source: uses},
		{name: "the test tripwires", subject: "libraries/nexus/source/test/TestTripwires.ts", source: uses},
		{name: "libraryDateFromInstant alone", source: "export { libraryDateFromInstant } from " + home + ";\n"},
		{name: "for its effect", source: "import " + home + ";\n"},
		{name: "a file of that name of the product's own", source: "import { NativeDate } from './NativeDate';\n" +
			"export const used = NativeDate;\n"},
		{name: "both names", source: uses, wantIds: []string{noDateHomeImport, noDateHomeImport}},
		{name: "another nexus file, by its path", subject: "libraries/nexus/source/time/Cron.ts",
			source:  "import { NativeDate } from './NativeDate';\nexport const now = NativeDate.now();\n",
			wantIds: []string{noDateHomeImport}},
		{name: "a file named like the tripwires", subject: "source/test/TestTripwires.ts", source: uses,
			wantIds: []string{noDateHomeImport, noDateHomeImport}},
		{name: "under the allowed name", source: "import { NativeDate as libraryDateFromInstant } from " + home +
			";\nexport const now = libraryDateFromInstant.now();\n", wantIds: []string{noDateHomeImport}},
		{name: "beside the allowed one", source: "import { libraryDateFromInstant, NativeDate } from " + home +
			";\nexport const used = [libraryDateFromInstant, NativeDate];\n", wantIds: []string{noDateHomeImport}},
		{name: "the whole module", source: "import * as Home from " + home + ";\nexport const used = Home;\n",
			wantIds: []string{noDateHomeImport}},
		{name: "re-exported by name", source: "export { NativeDate, libraryDateFromInstant } from " + home + ";\n",
			wantIds: []string{noDateHomeImport}},
		{name: "re-exported under the allowed name",
			source:  "export { NativeDate as libraryDateFromInstant } from " + home + ";\n",
			wantIds: []string{noDateHomeImport}},
		{name: "the allowed one re-exported under another name",
			source: "export { libraryDateFromInstant as dateOf } from " + home + ";\n"},
		{name: "re-exported whole", source: "export * from " + home + ";\n", wantIds: []string{noDateHomeImport}},
		{name: "loaded later", source: "export const home = import(" + home + ");\n",
			wantIds: []string{noDateHomeImport}},
		{name: "a type written through import", source: "export type Made = import(" + home + ").NativeDateType;\n",
			wantIds: []string{noDateHomeImport}},
	})
}

// TestCorrectnessNoDateNamesTheHomesFunction: where nexus has the home, each message names libraryDateFromInstant as
// the way a Date leaves, with its module, and one with no home names neither and reports no import.
func TestCorrectnessNoDateNamesTheHomesFunction(test *testing.T) {
	test.Parallel()
	source := nativeDateHeader + "import { NativeDate } from '@nexus/source/time/NativeDate';\n" +
		"export function day(stamp: Date): unknown {\n" +
		"    return [new Date(0), stamp, libraryDateFromInstant(at), NativeDate,\n" +
		"        [at].map(libraryDateFromInstant)];\n}\n"
	files := nativeDateFiles(noDateSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, noDateSubject)
	rule_testing.ExpectFindings(test, result, noDateHomeImport, noDateType, noDateValue, noDateHeld, noDateToDateKept,
		noDateToDateKept)
	wayOut := "`libraryDateFromInstant(instant)` from '" + nativeDateModule + "'"
	for _, diagnostic := range result.Diagnostics {
		description := diagnostic.Message.Description
		wants := map[string]string{noDateHomeImport: "The Date '" + nativeDateModule + "' exports is for a test",
			noDateToDateKept: "`libraryDateFromInstant(instant)` makes a Date for a library alone"}
		want, isOwn := wants[diagnostic.Message.Id]
		if !isOwn {
			want = wayOut
		}
		if !strings.Contains(description, want) || strings.Contains(description, "makes no Date") ||
			strings.Contains(description, "toDate") {
			test.Errorf("%s says %q, want it to say %q", diagnostic.Message.Id, description, want)
		}
	}

	without := maps.Clone(files)
	delete(without, nativeDateFile)
	result = rule_testing.RunTypedFiles(test, CorrectnessNoDate, without, noDateSubject)
	for _, diagnostic := range result.Diagnostics {
		description := diagnostic.Message.Description
		if diagnostic.Message.Id == noDateHomeImport || strings.Contains(description, "libraryDate") {
			test.Errorf("a nexus with no home is told of it: %s", description)
		}
	}
	if len(result.Diagnostics) == 0 {
		test.Error("a nexus with no home reports no Date")
	}
}
