package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// replacedWordMessage is fetch's message in policy/ReplacedWords.json, which every finding ends on.
const replacedWordMessage = "Code asks through Http.request and its typed members; an adapter sends. fetch is the " +
	"platform's name, said only where we hand a library the function it demands."

// replacedWordFixture is the program every identifier row runs in: the DOM's global fetch, a library whose parameter,
// abstract class and exports spell the word, and a stand-in for Cloudflare's workers types, whose ExportedHandler and
// Fetcher name a `fetch` member the runtime calls.
func replacedWordFixture(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"types": [] }, "include": ["**/*.ts", "**/*.tsx"] }`,
		"node_modules/client-kit/index.d.ts": `export interface ClientOptionsInterface {
    url: string;
    fetch?: typeof globalThis.fetch;
    refetchOnWindowFocus?: boolean;
}
export interface QueryResultInterface {
    data: unknown;
    refetch(): void;
}
export declare function createClient(options: ClientOptionsInterface): QueryResultInterface;
export declare function fetchThing(): number;
export declare abstract class Handler {
    abstract fetch(request: Request): Promise<Response>;
}
export interface RequestModeInterface {
    mode?: string;
}
`,
		"node_modules/workers-stand-in/index.d.ts": `export interface ExportedHandler {
    fetch?(request: Request): Promise<Response>;
}
export interface Fetcher {
    fetch(input: RequestInfo | URL, initial?: RequestInit): Promise<Response>;
}
`,
	}
}

// replacedWordReports runs the rule on one file of the fixture and gives the text of every finding's range.
func replacedWordReports(test *testing.T, subjectFileName string, source string) []string {
	test.Helper()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoReplacedWord,
		replacedWordFixture(subjectFileName, source),
		subjectFileName,
	)
	reported := []string{}
	for _, diagnostic := range result.Diagnostics {
		// A node's range may open on its leading space, so the text is trimmed to the node's own.
		reported = append(
			reported,
			strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]),
		)
	}
	return reported
}

// A name we declare holding fetch, inside any of its words, is reported once, at its declaration.
func TestConsistencyNoReplacedWordReportsOurNames(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"a function", `export function fetchUser(): void {}`, []string{"fetchUser"}},
		{"its last word", `export const standInFetch = 1;`, []string{"standInFetch"}},
		{"a middle word", `export const isFetchOk = true;`, []string{"isFetchOk"}},
		{
			"a local named fetch, at its declaration and not its call",
			`export function shadow(): number { const fetch = (): number => 1; return fetch(); }`,
			[]string{"fetch"},
		},
		{
			"words built on it",
			`export const refetchTickets = 1; export const isRefetching = true; export const isFetchable = true; ` +
				`export const fetcher = 1; export const prefetchedWatcher = 1;`,
			[]string{"refetchTickets", "isRefetching", "isFetchable", "fetcher", "prefetchedWatcher"},
		},
		{
			"members of our interface",
			`export interface OwnOptionsInterface { fetch: () => void; fetchedAt: number }`,
			[]string{"fetch", "fetchedAt"},
		},
		{"a quoted key an identifier could spell", `export const table = { 'fetchedAt': 1 };`, []string{"'fetchedAt'"}},
		{"a snake case key", `export const row = { fetched_at: 1 };`, []string{"fetched_at"}},
		{
			"a private member",
			`export class Reader { #fetchRows(): number { return 1; } read(): number { return this.#fetchRows(); } }`,
			[]string{"#fetchRows"},
		},
		// No type names the key, so it is ours, whatever shape its value has.
		{
			"an untyped key shaped like a binding",
			`export const binding = { fetch: (input: RequestInfo | URL): Promise<Response> => ` +
				`Promise.resolve(new Response(String(input))) };`,
			[]string{"fetch"},
		},
		{
			"a handler's member with no contract",
			`export class PlainWorker { fetch = (request: Request): Promise<Response> => ` +
				`Promise.resolve(new Response(request.url)); }`,
			[]string{"fetch"},
		},
		{
			"a library's property destructured under its own name",
			`import { createClient } from 'client-kit'; export const { refetch } = createClient({ url: 'u' });`,
			[]string{"refetch"},
		},
		// The External type's members are the outside grammar's; its own name is ours, as every naming rule reads it.
		{
			"an External type's own name",
			`export interface FetchReplyExternalInterface { fetched: boolean }`,
			[]string{"FetchReplyExternalInterface"},
		},
		// A Record over the project's own key union keeps its keys ours, as the union's literals are.
		{
			"keys a Record over the project's own alias makes",
			`type ClientOption = 'fetch' | 'refetchInterval'; ` +
				`export const options: Readonly<Record<ClientOption, number>> = { fetch: 1, refetchInterval: 2 };`,
			[]string{"'fetch'", "'refetchInterval'", "fetch", "refetchInterval"},
		},
		// orm is read only as a whole word, in any case.
		{"orm as a name's first word", `export const ormAdapter = 1;`, []string{"ormAdapter"}},
		{"an Orm class", `export class Orm {}`, []string{"Orm"}},
		{"orm as a name's last word", `export function userOrm(): void {}`, []string{"userOrm"}},
		// Its plural is an entry of its own, read whole as orm is.
		{"orms as a name's last word", `export const userOrms = 1;`, []string{"userOrms"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := replacedWordReports(test, "subject.ts", testCase.source); !slices.Equal(got, testCase.want) {
				test.Errorf("reported %q, want %q", got, testCase.want)
			}
		})
	}
}

// A name that is not ours, a use of one, and a word in capitals are never reported.
func TestConsistencyNoReplacedWordLeavesOthersNamesAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		fileName string
		source   string
	}{
		{
			"the platform's fetch called",
			"subject.ts",
			`export function read(url: string): Promise<Response>[] { ` +
				`return [fetch(url), globalThis.fetch(url), window.fetch(url)]; }`,
		},
		{
			"a library's export imported and called",
			"subject.ts",
			`import { fetchThing } from 'client-kit'; export const thing = fetchThing();`,
		},
		{
			"a library's member called",
			"subject.ts",
			`import { createClient } from 'client-kit'; createClient({ url: 'u' }).refetch();`,
		},
		{
			"an External interface's members",
			"subject.ts",
			`export interface PlatformExternalInterface { fetch: (url: string) => Promise<Response>; ` +
				`refetchInterval: number; nested: { fetched: boolean } }`,
		},
		// A Record over an External alias makes its keys from the alias's literals, the outside grammar's (#9qsswva).
		{
			"keys a Record over an External alias makes",
			"subject.ts",
			`type ClientOptionExternalType = 'fetch' | 'refetchInterval'; ` +
				`export const options: Readonly<Record<ClientOptionExternalType, number>> = { fetch: 1, refetchInterval: 2 };`,
		},
		{
			"keys a library's parameter declares",
			"subject.ts",
			`import { createClient } from 'client-kit'; ` +
				`export const client = createClient({ url: 'u', fetch: globalThis.fetch, refetchOnWindowFocus: false });`,
		},
		{
			"a library's abstract method implemented",
			"subject.ts",
			`import { Handler } from 'client-kit'; export class PageHandler extends Handler { ` +
				`fetch(request: Request): Promise<Response> { return Promise.resolve(new Response(request.url)); } }`,
		},
		{
			"a handler that implements ExportedHandler",
			"subject.ts",
			`import type { ExportedHandler } from 'workers-stand-in'; ` +
				`export class Worker implements ExportedHandler { fetch = (request: Request): Promise<Response> => ` +
				`Promise.resolve(new Response(request.url)); }`,
		},
		{
			"a binding that satisfies Fetcher",
			"subject.ts",
			`import type { Fetcher } from 'workers-stand-in'; export const binding = { ` +
				`fetch: (input: RequestInfo | URL): Promise<Response> => ` +
				`Promise.resolve(new Response(String(input))) } satisfies Fetcher;`,
		},
		{
			"a binding a declared return type names",
			"subject.ts",
			`import type { Fetcher } from 'workers-stand-in'; export function binding(): Fetcher { return { ` +
				`fetch: (input: RequestInfo | URL): Promise<Response> => ` +
				`Promise.resolve(new Response(String(input))) }; }`,
		},
		{
			"words in capitals",
			"subject.ts",
			`export const FETCH_HEAD = 'FETCH_HEAD'; export const environment = { GIT_NO_LAZY_FETCH: '1' };`,
		},
		{"a route's Next.js export", "app/page.tsx", `export const fetchCache = 'force-no-store';`},
		// A quoted key no identifier could spell names a header, a rule or a path, someone else's spelling.
		{
			"quoted keys no identifier could spell",
			"subject.ts",
			`export const headers = { 'sec-fetch-mode': 'cors', 'sec-fetch-site': 'same-origin' }; ` +
				`export const rules = { 'structure/network-no-direct-fetch': 'off', 'network-no-direct-fetch': 'off' };`,
		},
		{"no word of it", "subject.ts", `export const request = 1; export function send(): void {}`},
		// orm and orms are read only as whole words, and these hold their letters inside one.
		{"format", "subject.ts", `export const format = 1;`},
		{"platform", "subject.ts", `export const platform = 1;`},
		{"normalize", "subject.ts", `export function normalize(): void {}`},
		{"transformer", "subject.ts", `export const transformer = 1;`},
		{"performance", "subject.ts", `export const performance = 1;`},
		{"forms", "subject.ts", `export const forms = 1;`},
		{"platforms", "subject.ts", `export const platforms = 1;`},
		{"orm in capitals", "subject.ts", `export const ORM_VERSION = '1';`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := replacedWordReports(test, testCase.fileName, testCase.source); len(got) != 0 {
				test.Errorf("reported %q, want nothing", got)
			}
		})
	}
}

// A finding names the word and says the entry's message, and never calls the word an abbreviation.
func TestConsistencyNoReplacedWordMessageSaysWhatToWrite(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoReplacedWord,
		replacedWordFixture("subject.ts", `export const isRefetching = true;`),
		"subject.ts",
	)
	rule_testing.ExpectFindings(test, result, "replacedWordInName")
	want := `Identifier "isRefetching" says "fetch", a word we have replaced. ` + replacedWordMessage
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
	if strings.Contains(strings.ToLower(result.Diagnostics[0].Message.Description), "abbreviat") {
		test.Error("the message calls the word an abbreviation")
	}
}

// A file's name holding fetch in any of its words is reported once, at the file's start.
func TestConsistencyNoReplacedWordReportsFileNames(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{
		"/project/source/FetchClient.ts",
		"/project/source/prefetch-helpers.ts",
		"/project/source/refetch_queue.ts",
		// The test marker is set aside, and the name is still its own.
		"/project/source/IsFetcher.test.ts",
		// A registered rule's name is set aside, structure/network-no-direct-fetch's, and only that run of words: the
		// word after it is the file's own.
		"/project/source/network-no-direct-fetch-refetch.ts",
	} {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoReplacedWord,
				fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "replacedWordInFileName")
			base := fileName[strings.LastIndex(fileName, "/")+1:]
			want := `File name "` + base + `" says "fetch", a word we have replaced. ` + replacedWordMessage
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// Names spelled without the word, a word in capitals, and the files whose names are not the project's are left alone,
// and so is every file's name when the run hands no project root.
func TestConsistencyNoReplacedWordLeavesFileNamesAlone(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{
		"/project/source/RequestClient.ts",
		"/project/source/FETCH_HEAD.ts",
		// Named for a registered rule, structure/network-no-direct-fetch, whose name is the registry's, in either
		// spelling.
		"/project/source/network-no-direct-fetch.ts",
		"/project/source/NetworkNoDirectFetch.ts",
		"/project/source/FetchClient.Generated.ts",
		"/project/node_modules/library/FetchClient.ts",
		"/project/source/testdata/FetchClient.ts",
	} {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoReplacedWord,
				fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
	test.Run("no project root", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.Run(test, ConsistencyNoReplacedWord, "/project/source/FetchClient.ts",
			"export const Value = 1;\n")
		rule_testing.ExpectClean(test, result)
	})
}

// A file's name says orm only where orm is a whole word of it, and the finding carries that word's own message.
func TestConsistencyNoReplacedWordReadsOrmWholeInFileNames(test *testing.T) {
	test.Parallel()
	for _, reported := range []struct {
		fileName string
		word     string
	}{
		{"/project/source/UserOrm.ts", "orm"},
		{"/project/source/orm-tables.ts", "orm"},
	} {
		test.Run(reported.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoReplacedWord,
				reported.fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "replacedWordInFileName")
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, `says "`+reported.word+`"`) {
				test.Errorf("message = %q, want it to name %q", got, reported.word)
			}
		})
	}
	for _, fileName := range []string{
		"/project/source/Formatter.ts",
		"/project/source/platform-transform.ts",
		"/project/source/NormalizePerformance.ts",
		"/project/source/ORM_VERSION.ts",
	} {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoReplacedWord,
				fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A string literal type we declare holding fetch, at each position nexus/consistency-require-pascal-case-string-literal
// judges, is reported once, whatever its shape: the shape is that rule's question.
func TestConsistencyNoReplacedWordReportsLiteralTypes(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"a type alias's union", `export type StatusType = 'Ready' | 'FetchError';`, []string{"'FetchError'"}},
		{"an interface's member", `export interface JobInterface { kind: 'Refetch' }`, []string{"'Refetch'"}},
		{"a class property", `export class Job { kind: 'Prefetched' = 'Prefetched'; }`, []string{"'Prefetched'"}},
		{"a variable", `export const mode: 'Fetching' = 'Fetching';`, []string{"'Fetching'"}},
		{
			"a parameter and a return type",
			`export function run(mode: 'FetchAll'): 'Fetched' | 'Done' { ` +
				`return mode === 'FetchAll' ? 'Fetched' : 'Done'; }`,
			[]string{"'FetchAll'", "'Fetched'"},
		},
		{"a readonly tuple", `export type StepsType = readonly ['Start', 'Refetch'];`, []string{"'Refetch'"}},
		{"a template literal", "export type ModeType = `Fetch` | `Send`;", []string{"`Fetch`"}},
		// Not PascalCase either, which is the other rule's finding: this one reports its word once.
		{"a lowercase literal", `export type ModeType = 'fetch' | 'send';`, []string{"'fetch'"}},
		// Beside literal types that hold no text: `null`, the booleans, a number and a negative one.
		{
			"beside literals that are no string",
			`export type MaybeType = 'Fetched' | null | true | false | 1 | -1;`,
			[]string{"'Fetched'"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := replacedWordReports(test, "subject.ts", testCase.source); !slices.Equal(got, testCase.want) {
				test.Errorf("reported %q, want %q", got, testCase.want)
			}
		})
	}
}

// A literal at a position that names something declared elsewhere, one whose spelling someone outside the project
// decides, text a person reads, a registered rule's name, and a constant in capitals are left alone.
func TestConsistencyNoReplacedWordLeavesLiteralTypesAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
	}{
		{"a type argument", `export type SentType = Extract<'Fetch' | 'Send', 'Send'>;`},
		{"a call's type argument", `declare function hold<Value>(): Value; export const held = hold<'Fetching'>();`},
		{
			"an indexed access",
			`import type { ClientOptionsInterface } from 'client-kit'; ` +
				`export type SendType = ClientOptionsInterface['fetch'];`,
		},
		{"a mapped type's keys", `export type FlagsType = { [Key in 'fetch' | 'send']: boolean };`},
		{"an External interface's literals", `export interface ModeExternalInterface { mode: 'Fetch' | 'refetch' }`},
		// No property holds it, so only the type's name says the spelling is someone else's.
		{"an External type alias's literals", `export type ModeExternalType = 'Fetch' | 'refetch';`},
		{
			"a property a dependency declares",
			`import type { RequestModeInterface } from 'client-kit'; ` +
				`export interface ModeInterface extends RequestModeInterface { mode: 'Fetch' }`,
		},
		{
			"a registered rule's name",
			`export type RuleNameType = 'structure/network-no-direct-fetch' | 'network-no-direct-fetch';`,
		},
		{"text a person reads", `export type ErrorTextType = 'Failed to fetch';`},
		{"a constant in capitals", `export type HeadType = 'FETCH_HEAD';`},
		{"no word of it", `export type ModeType = 'Send' | 'Request';`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := replacedWordReports(test, "subject.ts", testCase.source); len(got) != 0 {
				test.Errorf("reported %q, want nothing", got)
			}
		})
	}
}

// A literal's finding names its value and the word, and says the entry's message.
func TestConsistencyNoReplacedWordLiteralMessageSaysWhatToWrite(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoReplacedWord,
		replacedWordFixture("subject.ts", `export type StatusType = 'Ready' | 'FetchError';`),
		"subject.ts",
	)
	rule_testing.ExpectFindings(test, result, "replacedWordInLiteral")
	want := "The string literal type `'FetchError'` says \"fetch\", a word we have replaced. " +
		replacedWordMessage
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// door is an ordinary word of ours, in a name and in a comment alike, so no entry of policy/ReplacedWords.json holds
// it: overusing a word is the writing skill's to teach, never a rule's to refuse (#k5aqqjd). A name opening on it, a
// literal type, a file named on it and a comment saying it each read clean.
func TestConsistencyNoReplacedWordLeavesDoorAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
	}{
		{"a name opening on it", `export function doorName(): void {}`},
		{"a class", `export class Door {}`},
		{"a type opening on it", `export interface DoorKeeper { open: boolean }`},
		{"a literal type", `export type OutcomeType = 'Door' | 'None';`},
		{"a line comment", "// Opens the door adapter.\nexport const value = 1;"},
		{"a block comment", "/** Walks through doorName, then the doors. */\nexport const value = 1;"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := replacedWordReports(test, "subject.ts", testCase.source); len(got) != 0 {
				test.Errorf("reported %q, want nothing", got)
			}
		})
	}
	test.Run("a file named on it", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunWithOptions(
			test,
			ConsistencyNoReplacedWord,
			"/project/source/DoorKeeper.ts",
			"export const Value = 1;\n",
			consistencyNoFileNameAtProject,
		)
		rule_testing.ExpectClean(test, result)
	})
}

// drizzle is an ordinary word of ours, so no entry of policy/ReplacedWords.json holds it: a library we no longer run
// is kept out of our code by not using it, never by a rule refusing its name (#k5aqqjd). A name holding it, a member,
// a literal type and a file named on it each read clean.
func TestConsistencyNoReplacedWordLeavesDrizzleAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
	}{
		{"a name opening on it", `export const drizzleClient = 1;`},
		{"a type and its member", `export interface DrizzleSchema { drizzled: boolean }`},
		{"a literal type", `export type FailureType = 'DrizzleError' | 'None';`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := replacedWordReports(test, "subject.ts", testCase.source); len(got) != 0 {
				test.Errorf("reported %q, want nothing", got)
			}
		})
	}
	test.Run("a file named on it", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunWithOptions(
			test,
			ConsistencyNoReplacedWord,
			"/project/source/DrizzleSchema.ts",
			"export const Value = 1;\n",
			consistencyNoFileNameAtProject,
		)
		rule_testing.ExpectClean(test, result)
	})
}
