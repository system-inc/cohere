package nexus

import (
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const correctnessRequireResponseStatusCheckFile = "/repository/source/CorrectnessRequireResponseStatusCheck.ts"

// correctnessRequireResponseStatusCheckNetworkServiceFile is where the fixture's `paths` map
// `@structure/source/services/network/NetworkService`. The folders above it are a stand-in vendor
// library named otherwise, which shows the match reads the alias and not the folder's name.
const correctnessRequireResponseStatusCheckNetworkServiceFile = "/repository/libraries/toolkit/source/services/network/NetworkService.ts"

// correctnessRequireResponseStatusCheckTsconfig is a project that reaches the house library by its alias, as every
// house project does, so the rule finds the library's module where the program's `paths` map it.
const correctnessRequireResponseStatusCheckTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@structure/*": ["./repository/libraries/toolkit/*"] }
	},
	"include": ["**/*.ts"]
}`

// correctnessRequireResponseStatusCheckNetworkService is the smallest class the rule tracks: a
// `NetworkService` with the two request methods it names, in the file it names, and an exported
// instance. Both methods hand back whatever Response fetch resolved with, whatever its status.
var correctnessRequireResponseStatusCheckNetworkService = strings.Join([]string{
	`/// <reference lib="dom" />`,
	"export class NetworkService {",
	"    origin = 'https://catalog.example.org';",
	"    request(input: RequestInfo | URL, options?: RequestInit): Promise<Response> {",
	"        return fetch(input, options);",
	"    }",
	"    baseApiRequest(path: string, options?: RequestInit): Promise<Response> {",
	"        return this.request(new URL(path, this.origin), options);",
	"    }",
	"}",
	"export const networkService = new NetworkService();",
}, "\n")

// correctnessRequireResponseStatusCheckPrelude declares every name the cases use, so the checker
// resolves each one and no verdict rests on an unresolved identifier. The DOM library supplies the
// platform's `fetch` and `Response`, exactly as lib.dom does in the trees.
var correctnessRequireResponseStatusCheckPrelude = strings.Join([]string{
	`/// <reference lib="dom" />`,
	"import { networkService } from '../libraries/toolkit/source/services/network/NetworkService';",
	"interface HoldInterface { id: string; title: string }",
	"declare const url: string;",
	"declare const urls: string[];",
	"declare const flag: boolean;",
	"declare const results: unknown[];",
	"declare function use(value: unknown): void;",
	"declare function parseResponse(response: Response): Promise<unknown>;",
	"declare function pipe(stream: ReadableStream<Uint8Array>): Promise<void>;",
	"declare const scanArchive: { signedDownload(path: string): Promise<Response> };",
	"",
}, "\n")

func correctnessRequireResponseStatusCheckSource(lines ...string) string {
	return correctnessRequireResponseStatusCheckPrelude + strings.Join(lines, "\n") + "\n"
}

func correctnessRequireResponseStatusCheckRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, CorrectnessRequireResponseStatusCheck, map[string]string{
		"tsconfig.json": correctnessRequireResponseStatusCheckTsconfig,
		correctnessRequireResponseStatusCheckFile:               sourceText,
		correctnessRequireResponseStatusCheckNetworkServiceFile: correctnessRequireResponseStatusCheckNetworkService,
	}, correctnessRequireResponseStatusCheckFile)
}

// correctnessRequireResponseStatusCheckFinding is one finding as its message id and the text it
// points at.
type correctnessRequireResponseStatusCheckFinding struct {
	id   string
	span string
}

// correctnessRequireResponseStatusCheckExpect asserts the findings in source order. The harness
// trims the subject file before writing it, so spans are read from the program's own text.
func correctnessRequireResponseStatusCheckExpect(
	test *testing.T,
	result rule_testing.Result,
	want []correctnessRequireResponseStatusCheckFinding,
) {
	test.Helper()
	diagnostics := append(result.Diagnostics[:0:0], result.Diagnostics...)
	sort.SliceStable(diagnostics, func(left int, right int) bool {
		return diagnostics[left].Range.Pos() < diagnostics[right].Range.Pos()
	})
	sorted := result
	sorted.Diagnostics = diagnostics
	wantIds := make([]string, 0, len(want))
	for _, finding := range want {
		wantIds = append(wantIds, finding.id)
	}
	rule_testing.ExpectFindings(test, sorted, wantIds...)
	text := result.SourceFile.Text()
	var got []correctnessRequireResponseStatusCheckFinding
	for _, diagnostic := range diagnostics {
		got = append(got, correctnessRequireResponseStatusCheckFinding{
			diagnostic.Message.Id,
			text[diagnostic.Range.Pos():diagnostic.Range.End()],
		})
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
	}
	if len(got) != len(want) {
		test.Fatalf("expected %d findings %v, got %d %v", len(want), want, len(got), got)
	}
	for index := range want {
		if got[index] != want[index] {
			test.Fatalf("finding %d is %v, want %v (all: %v)", index, got[index], want[index], got)
		}
	}
}

func correctnessRequireResponseStatusCheckBody(span string) correctnessRequireResponseStatusCheckFinding {
	return correctnessRequireResponseStatusCheckFinding{correctnessRequireResponseStatusCheckBodyId, span}
}

func correctnessRequireResponseStatusCheckDiscard(span string) correctnessRequireResponseStatusCheckFinding {
	return correctnessRequireResponseStatusCheckFinding{correctnessRequireResponseStatusCheckDiscardId, span}
}

// correctnessRequireResponseStatusCheckHoldQueue is a library's hold-queue read request, the
// shape the rule was built on in `#3twjf7k`: a request function whose result a cache keeps, which
// parses the body straight after the request. On a 401 or a 500 the error body parses, `data.holds`
// is `undefined`, and that is cached as the queue. `check` is the line the fix adds between the
// request and the parse; empty is the unfixed request.
func correctnessRequireResponseStatusCheckHoldQueue(check string) string {
	return correctnessRequireResponseStatusCheckSource(
		"export function useHoldQueueRequest() {",
		"    return {",
		"        cacheKey: 'holds-ready',",
		"        request: async function(): Promise<HoldInterface[]> {",
		"            const response = await networkService.request('/api/holds?ready=true');",
		check,
		"            const data = (await response.json()) as { holds: HoldInterface[] };",
		"            return data.holds;",
		"        },",
		"    };",
		"}",
	)
}

// correctnessRequireResponseStatusCheckCirculationDesk is a circulation desk's two write actions,
// each awaiting a `POST` and returning nothing, so a write the server rejects reports success.
// `fixed` keeps each Response and throws when it is not ok.
func correctnessRequireResponseStatusCheckCirculationDesk(fixed bool) string {
	request := func(path string, body string) []string {
		call := []string{
			"    await networkService.request('" + path + "', {",
			"        method: 'POST',",
			"        body: " + body + ",",
			"    });",
		}
		if !fixed {
			return call
		}
		call[0] = "    const response = await networkService.request('" + path + "', {"
		return append(call,
			"    if(!response.ok) {",
			"        throw new Error(`"+path+" failed with ${response.status}`);",
			"    }",
		)
	}
	lines := []string{
		"async function postCheckout(variables: { copyId: string; patronId: string | null }): Promise<void> {",
	}
	lines = append(lines, request("/api/circulation/checkout", "JSON.stringify(variables)")...)
	lines = append(
		lines,
		"}",
		"async function postRenewalRule(variables: { shelfId: string; patronGroup: string; branchId: string }): Promise<void> {",
	)
	lines = append(
		lines,
		request("/api/circulation/renewal-rules", "JSON.stringify({ ...variables, limit: 'Two', source: 'Desk' })")...,
	)
	lines = append(lines, "}", "export const actions = { postCheckout, postRenewalRule };")
	return correctnessRequireResponseStatusCheckSource(lines...)
}

// The hold queue before the fix: the parse is reported, and nothing else is.
func TestCorrectnessRequireResponseStatusCheckFiresOnHoldQueue(test *testing.T) {
	test.Parallel()

	result := correctnessRequireResponseStatusCheckRun(test, correctnessRequireResponseStatusCheckHoldQueue(""))
	correctnessRequireResponseStatusCheckExpect(test, result, []correctnessRequireResponseStatusCheckFinding{
		correctnessRequireResponseStatusCheckBody("response.json()"),
	})
}

// After the fix: a failed request throws before the parse, and nothing fires.
func TestCorrectnessRequireResponseStatusCheckStaysSilentOnFixedHoldQueue(test *testing.T) {
	test.Parallel()

	result := correctnessRequireResponseStatusCheckRun(test, correctnessRequireResponseStatusCheckHoldQueue(
		"            if(!response.ok) { throw new Error(`Hold queue request failed with ${response.status}`); }",
	))
	rule_testing.ExpectClean(test, result)
}

// The circulation desk before the fix: both writes drop their Response.
func TestCorrectnessRequireResponseStatusCheckFiresOnCirculationDesk(test *testing.T) {
	test.Parallel()

	result := correctnessRequireResponseStatusCheckRun(
		test,
		correctnessRequireResponseStatusCheckCirculationDesk(false),
	)
	correctnessRequireResponseStatusCheckExpect(test, result, []correctnessRequireResponseStatusCheckFinding{
		correctnessRequireResponseStatusCheckDiscard(
			"await networkService.request('/api/circulation/checkout', {\n        method: 'POST',\n        body: JSON.stringify(variables),\n    });",
		),
		correctnessRequireResponseStatusCheckDiscard(
			"await networkService.request('/api/circulation/renewal-rules', {\n        method: 'POST',\n        body: JSON.stringify({ ...variables, limit: 'Two', source: 'Desk' }),\n    });",
		),
	})
}

func TestCorrectnessRequireResponseStatusCheckStaysSilentOnFixedCirculationDesk(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessRequireResponseStatusCheckRun(test, correctnessRequireResponseStatusCheckCirculationDesk(true)),
	)
}

func TestCorrectnessRequireResponseStatusCheckFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
		want  []correctnessRequireResponseStatusCheckFinding
	}{
		{
			"the platform fetch, parsed and returned",
			[]string{
				"export async function load() {",
				"    const response = await fetch(url);",
				"    return response.json();",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{
			"fetch reached through globalThis",
			[]string{
				"export async function load() {",
				"    const response = await globalThis.fetch(url);",
				"    return await response.text();",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.text()"),
			},
		},
		{
			"the base API request",
			[]string{
				"export async function load() {",
				"    const response = await networkService.baseApiRequest('/holds');",
				"    return (await response.json()) as HoldInterface[];",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{"a body read inline, on a Response nothing else can see", []string{
			"export async function load() {",
			"    return (await fetch(url)).json();",
			"}",
		}, []correctnessRequireResponseStatusCheckFinding{
			correctnessRequireResponseStatusCheckBody("(await fetch(url)).json()"),
		}},
		{
			"a then callback that parses",
			[]string{
				"export function load() {",
				"    return fetch(url).then(function(response) {",
				"        return response.json();",
				"    });",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{
			"a body field tested in place of the status",
			[]string{
				"export async function load() {",
				"    const response = await fetch(url);",
				"    const data = (await response.json()) as { error?: string };",
				"    if(data.error) {",
				"        use(response.status);",
				"        throw new Error(data.error);",
				"    }",
				"    return data;",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{
			"a check on one branch only",
			[]string{
				"export async function load() {",
				"    const response = await fetch(url);",
				"    if(flag) {",
				"        if(!response.ok) throw new Error('failed');",
				"    }",
				"    return response.json();",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{
			"a catch that returns normally",
			[]string{
				"export async function load() {",
				"    try {",
				"        const response = await fetch(url);",
				"        return await response.json();",
				"    }",
				"    catch {",
				"        return null;",
				"    }",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{"the body streamed", []string{
			"export async function download() {",
			"    const response = await fetch(url);",
			"    if(!response.body) throw new Error('no body');",
			"    await pipe(response.body);",
			"}",
		}, []correctnessRequireResponseStatusCheckFinding{
			correctnessRequireResponseStatusCheckBody("response.body"),
			correctnessRequireResponseStatusCheckBody("response.body"),
		}},
		{
			"a loop that never leaves, so only the next turn ends the Response",
			[]string{
				"export async function poll() {",
				"    while(true) {",
				"        const response = await fetch(url);",
				"        results.push(await response.json());",
				"    }",
				"}",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
		{"a Response awaited as a statement", []string{
			"export async function ping() {",
			"    await fetch(url, { method: 'POST' });",
			"}",
		}, []correctnessRequireResponseStatusCheckFinding{
			correctnessRequireResponseStatusCheckDiscard("await fetch(url, { method: 'POST' });"),
		}},
		{"a Response kept and never referenced", []string{
			"export async function ping() {",
			"    const response = await fetch(url, { method: 'POST' });",
			"}",
		}, []correctnessRequireResponseStatusCheckFinding{
			correctnessRequireResponseStatusCheckDiscard("await fetch(url, { method: 'POST' })"),
		}},
		{
			"a module-level fetch",
			[]string{
				"const response = await fetch(url);",
				"export const configuration = await response.json();",
			},
			[]correctnessRequireResponseStatusCheckFinding{
				correctnessRequireResponseStatusCheckBody("response.json()"),
			},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessRequireResponseStatusCheckRun(
				test,
				correctnessRequireResponseStatusCheckSource(testCase.lines...),
			)
			correctnessRequireResponseStatusCheckExpect(test, result, testCase.want)
		})
	}
}

func TestCorrectnessRequireResponseStatusCheckStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"checked before the parse", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    if(!response.ok) throw new Error(`failed with ${response.status}`);",
			"    return response.json();",
			"}",
		}},
		{"parsed, then checked before the data is used", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    const data = (await response.json()) as { message: string };",
			"    if(!response.ok) throw new Error(data.message);",
			"    return data;",
			"}",
		}},
		{"a status read on every path", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    if(response.status === 204) return null;",
			"    return response.json();",
			"}",
		}},
		{"checked in the ternary that parses", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    return response.ok ? response.json() : null;",
			"}",
		}},
		{"the status short-circuits ahead of the stream", []string{
			"export async function download() {",
			"    const response = await fetch(url);",
			"    if(!response.ok || !response.body) throw new Error('failed');",
			"    await pipe(response.body);",
			"}",
		}},
		{"read to be thrown, never trusted", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    const text = await response.text();",
			"    throw new Error(text);",
			"}",
		}},
		{"handed to a helper", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    return parseResponse(response);",
			"}",
		}},
		{"returned to the caller", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    return response;",
			"}",
		}},
		{"stored in an object", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    const text = await response.text();",
			"    return { response, text };",
			"}",
		}},
		{"a closure reads it, and the graph cannot say when", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    const describe = () => response.status;",
			"    use(describe);",
			"    return response.json();",
			"}",
		}},
		{"a then callback that checks", []string{
			"export function load() {",
			"    return fetch(url).then(function(response) {",
			"        if(!response.ok) throw new Error('failed');",
			"        return response.json();",
			"    });",
			"}",
		}},
		{"the status read inline", []string{
			"export async function ping() {",
			"    return (await fetch(url)).ok;",
			"}",
		}},
		{"headers only, read and kept", []string{
			"export async function etag() {",
			"    const response = await fetch(url, { method: 'HEAD' });",
			"    return response.headers.get('etag');",
			"}",
		}},
		{"a local function named fetch", []string{
			"function fetch(input: string): Promise<Response> {",
			"    return globalThis.fetch(input).then(function(response) {",
			"        if(!response.ok) throw new Error('failed');",
			"        return response;",
			"    });",
			"}",
			"export async function load() {",
			"    const response = await fetch(url);",
			"    return response.json();",
			"}",
		}},
		{"a wrapper that already throws on failure", []string{
			"export async function load() {",
			"    const response = await scanArchive.signedDownload('/scans/page-1.png');",
			"    return response.text();",
			"}",
		}},
		{"a destructured Response", []string{
			"export async function ping() {",
			"    const { ok } = await fetch(url);",
			"    return ok;",
			"}",
		}},
		{"an unawaited fetch statement, a floating promise and not this rule's", []string{
			"export function ping() {",
			"    void fetch(url);",
			"    fetch(url).catch(use);",
			"}",
		}},
		{"a request method on another NetworkService class", []string{
			"class NetworkService {",
			"    request(input: string): Promise<Response> { return globalThis.fetch(input); }",
			"}",
			"const otherService = new NetworkService();",
			"export async function load() {",
			"    const response = await otherService.request(url);",
			"    return response.json();",
			"}",
		}},
		{"the parse method handed on uncalled", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    const read = response.json;",
			"    use(read);",
			"}",
		}},
		{"a clone handed on", []string{
			"export async function load() {",
			"    const response = await fetch(url);",
			"    use(response.clone());",
			"    return response.text();",
			"}",
		}},
		{"each fetch in a loop checked", []string{
			"export async function loadAll() {",
			"    for(const each of urls) {",
			"        const response = await fetch(each);",
			"        if(!response.ok) continue;",
			"        results.push(await response.json());",
			"    }",
			"}",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(test, correctnessRequireResponseStatusCheckRun(
				test,
				correctnessRequireResponseStatusCheckSource(testCase.lines...),
			))
		})
	}
}

// A `fetch` that is ambient but not global, a method of a typed client declared in a namespace, is
// some other function, which may well throw on an error status. Only the global one is the platform's.
func TestCorrectnessRequireResponseStatusCheckIgnoresANamespacedFetch(test *testing.T) {
	test.Parallel()

	declarations := strings.Join([]string{
		`/// <reference lib="dom" />`,
		"declare namespace strictClient {",
		"    function fetch(input: string): Promise<Response>;",
		"}",
	}, "\n")
	subject := strings.Join([]string{
		`/// <reference lib="dom" />`,
		"export async function load(url: string) {",
		"    const response = await strictClient.fetch(url);",
		"    return response.json();",
		"}",
	}, "\n")
	rule_testing.ExpectClean(
		test,
		rule_testing.RunTypedFiles(test, CorrectnessRequireResponseStatusCheck, map[string]string{
			"/repository/types/strict-client.d.ts": declarations,
			"/repository/source/Load.ts":           subject,
		}, "/repository/source/Load.ts"),
	)
}

// `fetch` as `@types/node` declares it: inside `declare global` in a module, not in a global script.
// Typed this way the platform's fetch must still be recognized, and lib.dom is left out so the node
// declaration is the only one.
func TestCorrectnessRequireResponseStatusCheckRecognizesTheNodeDeclaration(test *testing.T) {
	test.Parallel()

	globals := strings.Join([]string{
		"export {};",
		"declare global {",
		"    interface Response { readonly ok: boolean; readonly status: number; json(): Promise<unknown>; text(): Promise<string> }",
		"    function fetch(input: string, init?: { method?: string }): Promise<Response>;",
		"}",
	}, "\n")
	subject := strings.Join([]string{
		"export async function load(url: string) {",
		"    const response = await fetch(url);",
		"    return response.json();",
		"}",
		"export async function loadChecked(url: string) {",
		"    const response = await fetch(url);",
		"    if(!response.ok) throw new Error('failed');",
		"    return response.json();",
		"}",
	}, "\n")
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireResponseStatusCheck, map[string]string{
		"/repository/types/node/web-globals/fetch.d.ts": globals,
		"/repository/source/Load.ts":                    subject,
	}, "/repository/source/Load.ts")
	correctnessRequireResponseStatusCheckExpect(test, result, []correctnessRequireResponseStatusCheckFinding{
		correctnessRequireResponseStatusCheckBody("response.json()"),
	})
}

// Structure's NetworkService is the module the program's `paths` map
// `@structure/source/services/network/NetworkService` to, never a file merely ending in its path (#cqzwpnc): with the
// alias mapping another folder, the same class is a look-alike, and a body read through it is not this rule's.
func TestCorrectnessRequireResponseStatusCheckReadsStructureByItsAlias(test *testing.T) {
	test.Parallel()

	subject := correctnessRequireResponseStatusCheckSource(
		"export async function load() {",
		"    const response = await networkService.baseApiRequest('/holds');",
		"    return (await response.json()) as HoldInterface[];",
		"}",
	)
	files := func(tsconfig string) map[string]string {
		return map[string]string{
			"tsconfig.json": tsconfig,
			correctnessRequireResponseStatusCheckFile: subject,
			correctnessRequireResponseStatusCheckNetworkServiceFile://
			correctnessRequireResponseStatusCheckNetworkService,
		}
	}
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, CorrectnessRequireResponseStatusCheck,
		files(correctnessRequireResponseStatusCheckTsconfig), correctnessRequireResponseStatusCheckFile),
		"bodyReadWithoutStatusCheck")
	elsewhere := strings.Replace(correctnessRequireResponseStatusCheckTsconfig, "./repository/libraries/toolkit/*",
		"./repository/libraries/structure/*", 1)
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessRequireResponseStatusCheck,
		files(elsewhere), correctnessRequireResponseStatusCheckFile))
}
