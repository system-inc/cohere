package nexus

import (
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const correctnessNoCallbackInParseTryFile = "/repository/source/CorrectnessNoCallbackInParseTry.ts"

// The rule knows nexus's parser by the module that declares it, where the fixture's `paths` map
// `@nexus/source/structured-text/json/Json`.
const correctnessNoCallbackInParseTryJsonFile = "/repository/nexus/source/structured-text/json/Json.ts"

// correctnessNoCallbackInParseTryTsconfig is a project that reaches the house library by its alias, as every
// house project does, so the rule finds the library's module where the program's `paths` map it.
const correctnessNoCallbackInParseTryTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./repository/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

const correctnessNoCallbackInParseTryLookalikeFile = "/repository/source/LocalJson.ts"

const correctnessNoCallbackInParseTryModuleJsonFile = "/repository/source/ModuleJson.d.ts"

// correctnessNoCallbackInParseTryModuleJson is an interface named `JSON` with a `parse` method, in a
// declaration file that is a module rather than the global scope: not the platform's JSON.
var correctnessNoCallbackInParseTryModuleJson = strings.Join([]string{
	"export interface JSON { parse(text: string): unknown }",
	"export declare const ModuleJson: JSON;",
}, "\n")

// correctnessNoCallbackInParseTryJson is a small pair of the two parsers the rule names, written for this
// test: `parseJson` returns an outcome and never throws, and `parseJsonOrThrow` throws on text that is
// not JSON or not the expected shape.
var correctnessNoCallbackInParseTryJson = strings.Join([]string{
	"export type GuardType<ValueType> = (value: unknown) => value is ValueType;",
	"export type JsonParseOutcomeType<ValueType = unknown> = { outcome: 'Parsed'; value: ValueType } | { outcome: 'Invalid'; message: string };",
	"export function parseJson<ValueType = unknown>(text: string, context: string, isValue?: GuardType<ValueType>): JsonParseOutcomeType<ValueType> {",
	"    let value: unknown;",
	"    try {",
	"        value = JSON.parse(text);",
	"    }",
	"    catch {",
	"        return { outcome: 'Invalid', message: context + ' is not JSON' };",
	"    }",
	"    if(isValue !== undefined && !isValue(value)) {",
	"        return { outcome: 'Invalid', message: context + ' is JSON of the wrong shape' };",
	"    }",
	"    return { outcome: 'Parsed', value: value as ValueType };",
	"}",
	"export function parseJsonOrThrow<ValueType>(text: string, context: string, isValue: GuardType<ValueType>): ValueType {",
	"    const outcome = parseJson(text, context, isValue);",
	"    if(outcome.outcome === 'Parsed') return outcome.value;",
	"    throw new Error(outcome.message);",
	"}",
}, "\n")

// correctnessNoCallbackInParseTryLookalike is a function of the same name outside nexus, which is
// not the parser this rule reads.
var correctnessNoCallbackInParseTryLookalike = strings.Join([]string{
	"export function parseJsonOrThrow(text: string): unknown {",
	"    return text.length;",
	"}",
}, "\n")

// correctnessNoCallbackInParseTryPrelude declares every name the cases use, so the checker resolves
// each one and no verdict rests on an unresolved identifier.
var correctnessNoCallbackInParseTryPrelude = strings.Join([]string{
	"import { parseJson, parseJsonOrThrow } from '../nexus/source/structured-text/json/Json';",
	"import type { GuardType } from '../nexus/source/structured-text/json/Json';",
	"import { parseJsonOrThrow as parseLocalJson } from './LocalJson';",
	"import { parseJsonOrThrow as parseCheckedJson } from '../nexus/source/structured-text/json/Json';",
	"import { ModuleJson } from './ModuleJson';",
	"interface SettingsInterface { theme: string }",
	"interface MessageInterface { type: string }",
	"declare const isSettings: GuardType<SettingsInterface>;",
	"declare const isMessage: GuardType<MessageInterface>;",
	"declare function use(value: unknown): void;",
	"declare function setTimeout(callback: () => void, milliseconds: number): number;",
	"",
}, "\n")

func correctnessNoCallbackInParseTrySource(lines ...string) string {
	return correctnessNoCallbackInParseTryPrelude + strings.Join(lines, "\n") + "\n"
}

func correctnessNoCallbackInParseTryRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, CorrectnessNoCallbackInParseTry, map[string]string{
		"tsconfig.json":                               correctnessNoCallbackInParseTryTsconfig,
		correctnessNoCallbackInParseTryFile:           sourceText,
		correctnessNoCallbackInParseTryJsonFile:       correctnessNoCallbackInParseTryJson,
		correctnessNoCallbackInParseTryLookalikeFile:  correctnessNoCallbackInParseTryLookalike,
		correctnessNoCallbackInParseTryModuleJsonFile: correctnessNoCallbackInParseTryModuleJson,
	}, correctnessNoCallbackInParseTryFile)
}

// correctnessNoCallbackInParseTryExpect asserts the findings in source order, by the text each one
// points at. The harness trims the subject file before writing it, so spans are read from the
// program's own text.
func correctnessNoCallbackInParseTryExpect(test *testing.T, result rule_testing.Result, want []string) {
	test.Helper()
	diagnostics := append(result.Diagnostics[:0:0], result.Diagnostics...)
	sort.SliceStable(diagnostics, func(left int, right int) bool {
		return diagnostics[left].Range.Pos() < diagnostics[right].Range.Pos()
	})
	wantIds := make([]string, 0, len(want))
	for range want {
		wantIds = append(wantIds, correctnessNoCallbackInParseTryId)
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
	text := result.SourceFile.Text()
	for index, diagnostic := range diagnostics {
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
		if got := text[diagnostic.Range.Pos():diagnostic.Range.End()]; got != want[index] {
			test.Fatalf("finding %d is %q, want %q", index, got, want[index])
		}
	}
}

// correctnessNoCallbackInParseTrySensorFeed splits a weather station's sensor feed into lines, the first
// shape the sweep found (`#wv045mc`). Before the fix one try holds the parse and the caller's handler, and
// the catch hands the line to the garbled-line fallback; after it, nexus `parseJson` decides and the
// handler runs outside any try.
func correctnessNoCallbackInParseTrySensorFeed(fixed bool) string {
	header := []string{
		"interface ReadingInterface { sensor: string; value: number }",
		"declare const isReading: GuardType<ReadingInterface>;",
		"export function splitReadingLines(",
		"    pending: string,",
		"    received: string,",
		"    onReading: (reading: unknown) => void,",
		"    onGarbled?: (line: string) => void,",
		"): string {",
		"    const lines = (pending + received).split('\\n');",
		"    const partialLine = lines.pop() || '';",
		"",
		"    for(const line of lines) {",
		"        if(!line.trim()) continue;",
	}
	body := []string{
		"        try {",
		"            const reading: unknown = JSON.parse(line);",
		"            onReading(reading);",
		"        }",
		"        catch {",
		"            onGarbled?.(line);",
		"        }",
	}
	if fixed {
		body = []string{
			"        const lineParse = parseJson(line, 'sensor feed line', isReading);",
			"        if(lineParse.outcome === 'Invalid') {",
			"            onGarbled?.(line);",
			"            continue;",
			"        }",
			"        onReading(lineParse.value);",
		}
	}
	footer := []string{
		"    }",
		"",
		"    return partialLine;",
		"}",
	}
	return correctnessNoCallbackInParseTrySource(append(append(header, body...), footer...)...)
}

// correctnessNoCallbackInParseTryOrderFeed drains a shop's order feed chunk by chunk, the second shape
// the sweep found. Before the fix the handler runs inside the parse try under an empty catch; after it, a
// `'Parsed'` outcome gates the handler.
func correctnessNoCallbackInParseTryOrderFeed(fixed bool) string {
	body := []string{
		"            try {",
		"                const envelope = JSON.parse(line) as OrderEnvelopeInterface;",
		"                onOrder(envelope);",
		"            }",
		"            catch {",
		"                // A keep-alive or a cut-off frame, so there is nothing to hand on.",
		"            }",
	}
	if fixed {
		body = []string{
			"            // A keep-alive, a cut-off frame or a frame that is not an order envelope is passed over",
			"            const lineParse = parseJson(line, 'order feed line', isOrderEnvelope);",
			"            if(lineParse.outcome === 'Parsed') onOrder(lineParse.value);",
		}
	}
	lines := []string{
		"interface OrderEnvelopeInterface {",
		"    order?: { number: string; total: number; giftNote?: string; placedAt?: string };",
		"}",
		"declare const isOrderEnvelope: GuardType<OrderEnvelopeInterface>;",
		"export function drainOrderFeed(",
		"    chunks: string[],",
		"    onOrder: (envelope: OrderEnvelopeInterface) => void,",
		"): void {",
		"    let unread = '';",
		"    for(const chunk of chunks) {",
		"        unread += chunk;",
		"        let lineEnd = unread.indexOf('\\n');",
		"        while(lineEnd !== -1) {",
		"            const line = unread.substring(0, lineEnd).trim();",
		"            unread = unread.substring(lineEnd + 1);",
		"            lineEnd = unread.indexOf('\\n');",
		"            if(line.length === 0) continue;",
	}
	lines = append(lines, body...)
	lines = append(lines, "        }", "    }", "}")
	return correctnessNoCallbackInParseTrySource(lines...)
}

// The first shape, `#wv045mc`: the handler inside the parse try is reported, and the fallback in the
// catch is not.
func TestCorrectnessNoCallbackInParseTryFiresOnSensorFeed(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallbackInParseTryRun(test, correctnessNoCallbackInParseTrySensorFeed(false))
	correctnessNoCallbackInParseTryExpect(test, result, []string{"onReading(reading)"})
}

func TestCorrectnessNoCallbackInParseTryStaysSilentOnFixedSensorFeed(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoCallbackInParseTryRun(test, correctnessNoCallbackInParseTrySensorFeed(true)),
	)
}

// The second shape, a new copy of the first, under an empty catch.
func TestCorrectnessNoCallbackInParseTryFiresOnOrderFeed(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallbackInParseTryRun(test, correctnessNoCallbackInParseTryOrderFeed(false))
	correctnessNoCallbackInParseTryExpect(test, result, []string{"onOrder(envelope)"})
}

func TestCorrectnessNoCallbackInParseTryStaysSilentOnFixedOrderFeed(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoCallbackInParseTryRun(test, correctnessNoCallbackInParseTryOrderFeed(true)),
	)
}

func TestCorrectnessNoCallbackInParseTryFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"a Node-style callback given the parse and its failure", []string{
			"export function readSettings(text: string, callback: (error: Error | null, settings?: unknown) => void): void {",
			"    try {",
			"        callback(null, JSON.parse(text));",
			"    }",
			"    catch {",
			"        callback(new Error('settings are not JSON'));",
			"    }",
			"}",
		}, []string{"callback(null, JSON.parse(text))"}},
		{"a callback that supplies the text, through nexus parseJsonOrThrow", []string{
			"export function loadSettings(read: () => string): SettingsInterface | null {",
			"    try {",
			"        return parseJsonOrThrow(read(), 'settings', isSettings);",
			"    }",
			"    catch {",
			"        return null;",
			"    }",
			"}",
		}, []string{"read()"}},
		{"nexus parseJsonOrThrow imported under another name", []string{
			"export function emit(line: string, onMessage: (message: MessageInterface) => void): void {",
			"    try {",
			"        onMessage(parseCheckedJson(line, 'line', isMessage));",
			"    }",
			"    catch {}",
			"}",
		}, []string{"onMessage(parseCheckedJson(line, 'line', isMessage))"}},
		{"a callback run before the parse", []string{
			"export function start(text: string, onStart: () => void): unknown {",
			"    try {",
			"        onStart();",
			"        return JSON.parse(text);",
			"    }",
			"    catch {",
			"        return undefined;",
			"    }",
			"}",
		}, []string{"onStart()"}},
		{"a callback destructured from a parameter", []string{
			"export function Editor({ text, onChange }: { text: string; onChange: (value: unknown) => void }): string {",
			"    try {",
			"        onChange(JSON.parse(text));",
			"        return '';",
			"    }",
			"    catch {",
			"        return 'Invalid JSON';",
			"    }",
			"}",
		}, []string{"onChange(JSON.parse(text))"}},
		{"an optional callback called with ?.", []string{
			"export function emit(text: string, onMessage?: (message: unknown) => void): void {",
			"    try {",
			"        const message: unknown = JSON.parse(text);",
			"        onMessage?.(message);",
			"    }",
			"    catch {}",
			"}",
		}, []string{"onMessage?.(message)"}},
		{"a non-null asserted, parenthesized callback", []string{
			"export function emit(text: string, onMessage: ((message: unknown) => void) | undefined): void {",
			"    try {",
			"        (onMessage!)(JSON.parse(text));",
			"    }",
			"    catch {}",
			"}",
		}, []string{"(onMessage!)(JSON.parse(text))"}},
		{"a catch binding that is never read", []string{
			"export function emit(text: string, onMessage: (message: unknown) => void): boolean {",
			"    try {",
			"        onMessage(JSON.parse(text));",
			"        return true;",
			"    }",
			"    catch(error) {",
			"        return false;",
			"    }",
			"}",
		}, []string{"onMessage(JSON.parse(text))"}},
		{"middleware handing on to next inside the body parse", []string{
			"export function parseBody(body: string, request: { body?: unknown }, next: () => void, fail: (status: number) => void): void {",
			"    try {",
			"        request.body = JSON.parse(body);",
			"        next();",
			"    }",
			"    catch {",
			"        fail(400);",
			"    }",
			"}",
		}, []string{"next()"}},
		{"a fallback in a nested try's catch still reaches the outer catch", []string{
			"export function emit(text: string, onUnparseable: (text: string) => void): unknown {",
			"    try {",
			"        const value: unknown = JSON.parse(text);",
			"        try {",
			"            use(value);",
			"        }",
			"        catch {",
			"            onUnparseable(text);",
			"        }",
			"        return value;",
			"    }",
			"    catch {",
			"        return null;",
			"    }",
			"}",
		}, []string{"onUnparseable(text)"}},
		{"a callback inside a nested try with no catch of its own", []string{
			"export function emit(text: string, onMessage: (message: unknown) => void, onDone: () => void): void {",
			"    try {",
			"        try {",
			"            onMessage(JSON.parse(text));",
			"        }",
			"        finally {",
			"            onDone();",
			"        }",
			"    }",
			"    catch {}",
			"}",
		}, []string{"onMessage(JSON.parse(text))", "onDone()"}},
		{"a local class named Promise is not the platform's", []string{
			"class Promise {",
			"    constructor(executor: (resolve: (value: unknown) => void) => void) { executor(use); }",
			"}",
			"export function load(text: string): Promise {",
			"    return new Promise(function(resolve) {",
			"        try {",
			"            resolve(JSON.parse(text));",
			"        }",
			"        catch {}",
			"    });",
			"}",
		}, []string{"resolve(JSON.parse(text))"}},
		{"two callbacks in one guarded block", []string{
			"export function emit(text: string, onMessage: (message: unknown) => void, onDone: () => void): void {",
			"    try {",
			"        onMessage(JSON.parse(text));",
			"        onDone();",
			"    }",
			"    catch {}",
			"}",
		}, []string{"onMessage(JSON.parse(text))", "onDone()"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoCallbackInParseTryRun(test, correctnessNoCallbackInParseTrySource(testCase.lines...))
			correctnessNoCallbackInParseTryExpect(test, result, testCase.want)
		})
	}
}

func TestCorrectnessNoCallbackInParseTryStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"the parse in the try and the callback after it", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void, onUnparseable?: (line: string) => void): void {",
			"    let message: unknown;",
			"    try {",
			"        message = JSON.parse(line);",
			"    }",
			"    catch {",
			"        onUnparseable?.(line);",
			"        return;",
			"    }",
			"    onMessage(message);",
			"}",
		}},
		{"a catch that rethrows what is not a SyntaxError", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        onMessage(JSON.parse(line));",
			"    }",
			"    catch(error) {",
			"        if(!(error instanceof SyntaxError)) throw error;",
			"    }",
			"}",
		}},
		{"a catch that hands the error on as itself", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void, onError: (error: unknown) => void): void {",
			"    try {",
			"        onMessage(JSON.parse(line));",
			"    }",
			"    catch(error) {",
			"        onError(error);",
			"    }",
			"}",
		}},
		{"a catch that reads the error through shorthand", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): unknown {",
			"    try {",
			"        onMessage(JSON.parse(line));",
			"        return null;",
			"    }",
			"    catch(error) {",
			"        return { error };",
			"    }",
			"}",
		}},
		{"a destructured catch binding", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): string {",
			"    try {",
			"        onMessage(JSON.parse(line));",
			"        return '';",
			"    }",
			"    catch({ message }) {",
			"        return 'failed';",
			"    }",
			"}",
		}},
		{"the platform Promise's resolve and reject", []string{
			"export function load(text: string): Promise<unknown> {",
			"    return new Promise(function(resolve, reject) {",
			"        try {",
			"            resolve(JSON.parse(text));",
			"        }",
			"        catch {",
			"            reject(new Error('not JSON'));",
			"        }",
			"    });",
			"}",
		}},
		{"the platform Promise's resolve, through an arrow in parentheses", []string{
			"export function load(text: string): Promise<unknown> {",
			"    return new Promise(((resolve) => {",
			"        try {",
			"            resolve(JSON.parse(text));",
			"        }",
			"        catch {}",
			"    }));",
			"}",
		}},
		{"the callback deferred in a closure", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        const message: unknown = JSON.parse(line);",
			"        setTimeout(() => onMessage(message), 0);",
			"    }",
			"    catch {}",
			"}",
		}},
		{"the callback inside a nested try that catches it first", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        const message: unknown = JSON.parse(line);",
			"        try {",
			"            onMessage(message);",
			"        }",
			"        catch(error) {",
			"            use(error);",
			"        }",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a method on a parameter", []string{
			"export function emit(line: string, logger: { info(value: unknown): void }): void {",
			"    try {",
			"        logger.info(JSON.parse(line));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"an any parameter", []string{
			"export function emit(line: string, handler: any): void {",
			"    try {",
			"        handler(JSON.parse(line));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a local function", []string{
			"export function emit(line: string): void {",
			"    const handle = (message: unknown) => use(message);",
			"    try {",
			"        handle(JSON.parse(line));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a local object named JSON", []string{
			"const JSON = { parse(text: string): unknown { return text; } };",
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        onMessage(JSON.parse(line));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a JSON interface declared in a module, not the global one", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        onMessage(ModuleJson.parse(line));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"JSON.stringify, which is not a parse", []string{
			"export function emit(value: unknown, onText: (text: string) => void): void {",
			"    try {",
			"        onText(JSON.stringify(value));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a parseJsonOrThrow that is not nexus's", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        onMessage(parseLocalJson(line));",
			"    }",
			"    catch {}",
			"}",
		}},
		{"nexus parseJson, which never throws", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        const lineParse = parseJson(line, 'line');",
			"        if(lineParse.outcome === 'Parsed') onMessage(lineParse.value);",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a try with no catch", []string{
			"export function emit(line: string, onMessage: (message: unknown) => void, onDone: () => void): void {",
			"    try {",
			"        onMessage(JSON.parse(line));",
			"    }",
			"    finally {",
			"        onDone();",
			"    }",
			"}",
		}},
		{"a callback in a try that parses nothing", []string{
			"export function emit(message: unknown, onMessage: (message: unknown) => void): void {",
			"    try {",
			"        onMessage(message);",
			"    }",
			"    catch {}",
			"}",
		}},
		{"a callback in the finally of the parse try", []string{
			"export function emit(line: string, onDone: () => void): unknown {",
			"    try {",
			"        return JSON.parse(line);",
			"    }",
			"    catch {",
			"        return null;",
			"    }",
			"    finally {",
			"        onDone();",
			"    }",
			"}",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(
				test,
				correctnessNoCallbackInParseTryRun(test, correctnessNoCallbackInParseTrySource(testCase.lines...)),
			)
		})
	}
}

// nexus's parser is the one the program's `paths` map `@nexus/source/structured-text/json/Json` to, never a file merely
// ending in its path (#cqzwpnc): with the alias mapping another folder, the same file is a look-alike, and a callback
// in its try is not this rule's.
func TestCorrectnessNoCallbackInParseTryReadsNexusByItsAlias(test *testing.T) {
	test.Parallel()

	subject := correctnessNoCallbackInParseTrySource(
		"export function emit(line: string, onMessage: (message: MessageInterface) => void): void {",
		"    try {",
		"        onMessage(parseJsonOrThrow(line, 'line', isMessage));",
		"    }",
		"    catch {}",
		"}",
	)
	files := func(tsconfig string) map[string]string {
		return map[string]string{
			"tsconfig.json":                               tsconfig,
			correctnessNoCallbackInParseTryFile:           subject,
			correctnessNoCallbackInParseTryJsonFile:       correctnessNoCallbackInParseTryJson,
			correctnessNoCallbackInParseTryLookalikeFile:  correctnessNoCallbackInParseTryLookalike,
			correctnessNoCallbackInParseTryModuleJsonFile: correctnessNoCallbackInParseTryModuleJson,
		}
	}
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, CorrectnessNoCallbackInParseTry,
		files(correctnessNoCallbackInParseTryTsconfig), correctnessNoCallbackInParseTryFile), "callbackInParseTry")
	elsewhere := strings.Replace(correctnessNoCallbackInParseTryTsconfig, "./repository/nexus/*",
		"./repository/libraries/nexus/*", 1)
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoCallbackInParseTry,
		files(elsewhere), correctnessNoCallbackInParseTryFile))
}
