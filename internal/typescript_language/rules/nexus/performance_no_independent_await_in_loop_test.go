package nexus

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const performanceNoIndependentAwaitInLoopFile = "/repository/source/PerformanceNoIndependentAwaitInLoop.ts"

const performanceNoIndependentAwaitInLoopTestdata = "testdata/performance_no_independent_await_in_loop"

// performanceNoIndependentAwaitInLoopPrelude declares every name the synthetic cases use, so the
// checker resolves each one and no verdict rests on an unresolved identifier.
var performanceNoIndependentAwaitInLoopPrelude = strings.Join([]string{
	"declare const items: string[];",
	"declare const groups: string[][];",
	"declare const record: Record<string, string>;",
	"declare const stream: AsyncIterable<string>;",
	"declare const options: { retries: number };",
	"declare const callbacks: Array<(settings?: { retries: number }) => Promise<void>>;",
	"declare const namedHooks: Array<[string, (name: string) => Promise<void>]>;",
	"declare const tasks: Array<{ name: string; run(): Promise<number> }>;",
	"declare const console: { log(...values: unknown[]): void; warn(...values: unknown[]): void };",
	"declare const process: { stdout: { write(text: string): void; clearLine(direction: number): void } };",
	"declare const logger: { info(...values: unknown[]): void };",
	"declare const StandardOutput: { writeLine(text: string): void; writeValues(...values: unknown[]): void };",
	"declare const StandardError: { writeLine(text: string): void; writeValues(...values: unknown[]): void };",
	"declare const Log: { error(...values: unknown[]): void; warning(...values: unknown[]): void; information(...values: unknown[]): void; debug(...values: unknown[]): void };",
	"declare const fileSystem: { appendFile(path: string, text: string): Promise<void> };",
	"declare function fetchItem(item: string): Promise<number>;",
	"declare function fetchWith(item: string, settings: { retries: number }): Promise<number>;",
	"declare function loadItems(): Promise<string[]>;",
	"declare function sleep(milliseconds: number): Promise<void>;",
	"declare function setTimeout(callback: (value?: unknown) => void, milliseconds: number): unknown;",
	"declare function reportProgress(done: number): void;",
	"declare function printSection(item: string): Promise<void>;",
	"declare function openHandle(item: string): { [Symbol.asyncDispose](): Promise<void> };",
	// Callees with bodies, for the one-level scan. Each is named so that the loop-body name list
	// alone cannot decide it, which is what makes the callee scan the thing under test.
	"async function quietOnSuccess(item: string): Promise<void> { try { await fetchItem(item); } catch (error) { console.log('failed', item, error); } }",
	"async function warnsWhenEmpty(item: string): Promise<void> { if (!item) console.error('empty'); await fetchItem(item); }",
	"async function withTimeout(item: string): Promise<void> { setTimeout(() => undefined, 1000); await fetchItem(item); }",
	"async function generateWithProgress(item: string): Promise<void> { console.log('generating ' + item); await fetchItem(item); }",
	"const announce = async (item: string): Promise<void> => { process.stdout.write(item); await fetchItem(item); };",
	"async function pacedSend(item: string): Promise<void> { await sleep(100); await fetchItem(item); }",
	"async function reportsToStandardError(item: string): Promise<void> { if (!item) StandardError.writeLine('empty'); await fetchItem(item); }",
	"async function showsEachItem(item: string): Promise<void> { StandardOutput.writeLine(item); await fetchItem(item); }",
	"async function reportsFailureToTheLog(item: string): Promise<void> { if (!item) Log.error('empty'); await fetchItem(item); }",
	"async function cautionsThroughTheLog(item: string): Promise<void> { if (!item) Log.warning('empty'); await fetchItem(item); }",
	"async function noticesEachItem(item: string): Promise<void> { Log.information(item); await fetchItem(item); }",
	"async function tracesEachItem(item: string): Promise<void> { Log.debug(item); await fetchItem(item); }",
	"",
}, "\n")

// performanceNoIndependentAwaitInLoopSource wraps body lines in an async function after the prelude.
func performanceNoIndependentAwaitInLoopSource(bodyLines ...string) string {
	return performanceNoIndependentAwaitInLoopPrelude +
		"export async function subject(): Promise<unknown> {\n" +
		strings.Join(bodyLines, "\n") + "\n" +
		"    return undefined;\n" +
		"}\n"
}

// Whole files, one shape each, with the finding count each must produce: the loops that fire because
// nothing carries between their iterations, and the pagination, polling, retry, printed output,
// accumulators and shared documents that keep a loop sequential on purpose. The directory is read
// and compared against this table both ways, so a fixture added without a verdict, or a verdict
// whose file went missing, fails rather than going unread.
var performanceNoIndependentAwaitInLoopWholeFiles = map[string]int{
	"fires/WeatherStationHealth.ts":         2,
	"fires/EditorShortcutPlugins.ts":        1,
	"fires/LibraryCatalogFeeds.ts":          1,
	"fires/PrecinctTurnoutLookup.ts":        1,
	"silent/ShopOrdersPagination.ts":        0,
	"silent/PhotoAlbumPaginate.ts":          0,
	"silent/TranscodeJobPolling.ts":         0,
	"silent/ProjectorLampRetry.ts":          0,
	"silent/NextFreeSnapshotName.ts":        0,
	"silent/RecipeBookPrinter.ts":           0,
	"silent/WarehouseManifestImport.ts":     0,
	"silent/PreStartedDownloads.ts":         0,
	"silent/NewsletterDigests.ts":           0,
	"silent/ConcertProgramPages.ts":         0,
	"silent/SensorReadingsInBatches.ts":     0,
	"silent/ShipmentLedgerCallbacks.ts":     0,
	"silent/PrecinctTallyPrivateName.ts":    0,
	"silent/PrecinctTallyPrivateKeyword.ts": 0,
}

func TestPerformanceNoIndependentAwaitInLoopWholeFiles(test *testing.T) {
	test.Parallel()

	var onDisk []string
	for _, directory := range []string{"fires", "silent"} {
		entries, readDirectoryError := os.ReadDir(filepath.Join(performanceNoIndependentAwaitInLoopTestdata, directory))
		if readDirectoryError != nil {
			test.Fatalf("reading %s: %v", directory, readDirectoryError)
		}
		for _, entry := range entries {
			onDisk = append(onDisk, directory+"/"+entry.Name())
		}
	}
	var inTable []string
	for name := range performanceNoIndependentAwaitInLoopWholeFiles {
		inTable = append(inTable, name)
	}
	sort.Strings(onDisk)
	sort.Strings(inTable)
	if strings.Join(onDisk, ",") != strings.Join(inTable, ",") {
		test.Fatalf("testdata and verdict table disagree:\n  on disk:  %v\n  in table: %v", onDisk, inTable)
	}

	for name, wantCount := range performanceNoIndependentAwaitInLoopWholeFiles {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source, readError := os.ReadFile(filepath.Join(performanceNoIndependentAwaitInLoopTestdata, name))
			if readError != nil {
				test.Fatal(readError)
			}
			result := rule_testing.RunTyped(
				test,
				PerformanceNoIndependentAwaitInLoop,
				"/repository/source/"+filepath.Base(name),
				string(source),
			)
			if wantCount == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			want := make([]string, wantCount)
			for index := range want {
				want[index] = "independentAwaitInLoop"
			}
			rule_testing.ExpectFindings(test, result, want...)
			for _, diagnostic := range result.Diagnostics {
				reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if !strings.HasPrefix(reported, "for(const ") || !strings.HasSuffix(reported, ")") {
					test.Errorf("finding should span the loop header, got %q", reported)
				}
			}
		})
	}
}

func TestPerformanceNoIndependentAwaitInLoopFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"a for-of pushing each awaited result", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { results.push(await fetchItem(item)); }",
		}},
		{"the indexed form with i++", []string{
			"    for (let index = 0; index < items.length; index++) { await fetchItem(items[index]); }",
		}},
		{"the indexed form with ++i", []string{
			"    for (let index = 0; index < items.length; ++index) { await fetchItem(items[index]); }",
		}},
		{"the indexed form with i += 1, reading the index as a value too", []string{
			"    for (let index = 0; index < items.length; index += 1) { await fetchWith(items[index], { retries: index }); }",
		}},
		{"an element write into an outer record", []string{
			"    const summary: Record<string, number> = {};",
			"    for (const item of items) { summary[item] = await fetchItem(item); }",
		}},
		{"a Map set", []string{
			"    const values = new Map<string, number>();",
			"    for (const item of items) { values.set(item, await fetchItem(item)); }",
		}},
		{"a loop-invariant outer value read by the await", []string{
			"    for (const item of items) { await fetchWith(item, options); }",
		}},
		{"a validation throw that reads no awaited value", []string{
			"    for (const item of items) { if (!item) throw new Error('empty'); await fetchItem(item); }",
		}},
		{"a continue on an awaited value, which only skips this item", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { const value = await fetchItem(item); if (value < 0) continue; results.push(value); }",
		}},
		{"a catch that records and continues", []string{
			"    const results: number[] = [];",
			"    const failures: string[] = [];",
			"    for (const item of items) {",
			"        try { results.push(await fetchItem(item)); }",
			"        catch (error) { failures.push(String(error)); continue; }",
			"    }",
		}},
		{"a break that leaves only an inner switch", []string{
			"    const results: string[] = [];",
			"    for (const item of items) {",
			"        switch (await fetchItem(item)) { case 1: break; default: results.push(item); }",
			"    }",
		}},
		{"a throw caught inside the body", []string{
			"    const failures: string[] = [];",
			"    for (const item of items) {",
			"        try { if ((await fetchItem(item)) < 0) throw new Error(item); }",
			"        catch (error) { failures.push(String(error)); }",
			"    }",
		}},
		{"a body-local let reassigned within the iteration", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { let value = await fetchItem(item); value += 1; results.push(value); }",
		}},
		{"a property of the loop's own item written from the await", []string{
			"    const rows = items.map((name) => ({ name, value: 0 }));",
			"    for (const row of rows) { row.value = await fetchItem(row.name); }",
		}},
		{"an awaited Promise.all inside the body is still one wait per item", []string{
			"    for (const item of items) { await Promise.all(item.split(',').map((part) => fetchItem(part))); }",
		}},
		{"a Promise.all over the chunk filtered first, a list computed from the item", []string{
			"    for (const group of groups) { await Promise.all(group.filter((item) => item !== '').map((item) => fetchItem(item))); }",
		}},
		{"a Promise.all over a list from outside the loop, once per item", []string{
			"    for (const group of groups) { await Promise.all(items.map((item) => fetchItem(item + group.length))); }",
		}},
		{"a Promise.race over the chunk, which settles on the first rather than all", []string{
			"    for (const group of groups) { await Promise.race(group.map((item) => fetchItem(item))); }",
		}},
		{"a Promise.all over the chunk beside a second await per chunk", []string{
			"    for (const group of groups) { await Promise.all(group.map((item) => fetchItem(item))); await fetchItem(group.join(',')); }",
		}},
		{"an await on a nested loop's iterable belongs to the outer loop", []string{
			"    const results: string[] = [];",
			"    for (const item of items) { for (const part of await loadItems()) { results.push(item + part); } }",
		}},
		{"an await on a value computed from the item, not the item itself", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { results.push(await fetchItem(item)); }",
		}},
		{"a called function that reports failure only from its catch", []string{
			"    for (const item of items) { await quietOnSuccess(item); }",
		}},
		{"a called function whose only console call is an error report", []string{
			"    for (const item of items) { await warnsWhenEmpty(item); }",
		}},
		{"a called function whose only standard-error write is an error report", []string{
			"    for (const item of items) { await reportsToStandardError(item); }",
		}},
		{"a called function whose only log is an error", []string{
			"    for (const item of items) { await reportsFailureToTheLog(item); }",
		}},
		{"a called function whose only log is a debug diagnostic", []string{
			"    for (const item of items) { await tracesEachItem(item); }",
		}},
		{"a called function whose only log is a warning", []string{
			"    for (const item of items) { await cautionsThroughTheLog(item); }",
		}},
		{"a catch in the body that logs a warning about the one item that failed", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { try { results.push(await fetchItem(item)); } catch (error) { Log.warning('failed', item, error); } }",
		}},
		{"a called function whose setTimeout is a request timeout", []string{
			"    for (const item of items) { await withTimeout(item); }",
		}},
		{"a catch in the body that warns about the one item that failed", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { try { results.push(await fetchItem(item)); } catch (error) { console.warn('failed', item, error); } }",
		}},
		{"a sink by prefix whose receiver the body never reads back", []string{
			"    const document = { pages: [] as string[], addPage(name: string): void { this.pages.push(name); } };",
			"    for (const item of items) { const value = await fetchItem(item); document.addPage(item + value); }",
		}},
		{"a nested for await waits inside this loop's iteration", []string{
			"    const results: string[] = [];",
			"    for (const item of items) { for await (const line of stream) { results.push(item + line); } }",
		}},
		{"an await using disposes once per iteration", []string{
			"    for (const item of items) { await using handle = openHandle(item); }",
		}},
		{"a cache on this filled while a different member of this is awaited", []string{
			"    const service = {",
			"        cache: new Map<string, number>(),",
			"        fetch(item: string): Promise<number> { return fetchItem(item); },",
			"        async warm(): Promise<void> { for (const item of items) { this.cache.set(item, await this.fetch(item)); } },",
			"    };",
			"    await service.warm();",
		}},
		{"a method called on the item, which is the item's own work", []string{
			"    const results: number[] = [];",
			"    for (const task of tasks) { results.push(await task.run()); }",
		}},
		{"a callback called beside a second await that is the loop's own", []string{
			"    for (const callback of callbacks) { await callback(); await fetchItem('audit'); }",
		}},
		{"a function called with the item, not the item called", []string{
			"    for (const callback of callbacks) { await fetchWith(String(callback), options); }",
		}},
		{"a method named like a sink prefix but lower-case after it", []string{
			"    const book = { label: 'x', address(name: string): string { return name; } };",
			"    for (const item of items) { await fetchItem(book.address(item) + book.label); }",
		}},
		// `#cache` and `cache` are two members, so filling one while reading the other carries nothing.
		{"a private cache filled while only its plain-named twin is read", []string{
			"    class Warmer {",
			"        #cache = new Map<string, number>();",
			"        cache = new Map<string, number>();",
			"        async warm(): Promise<void> { for (const item of items) { this.#cache.set(item, await fetchItem(item + this.cache.size)); } }",
			"    }",
			"    await new Warmer().warm();",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				PerformanceNoIndependentAwaitInLoop,
				performanceNoIndependentAwaitInLoopFile,
				performanceNoIndependentAwaitInLoopSource(testCase.lines...),
			)
			rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
		})
	}
}

func TestPerformanceNoIndependentAwaitInLoopStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		// The loop is not a walk over a collection.
		{"a while", []string{
			"    while (items.length > 0) { await fetchItem(items[0]); }",
		}},
		{"a do-while", []string{
			"    do { await fetchItem(items[0]); } while (items.length > 0);",
		}},
		{"a for await", []string{
			"    for await (const item of stream) { await fetchItem(item); }",
		}},
		{"a for-in", []string{
			"    for (const key in record) { await fetchItem(key); }",
		}},
		{"a for bounded by an attempt count", []string{
			"    for (let attempt = 0; attempt < 3; attempt++) { await fetchItem('probe'); }",
		}},
		{"a for with no header", []string{
			"    for (;;) { await fetchItem('probe'); }",
		}},
		{"an indexed for bounded with <=", []string{
			"    for (let index = 0; index <= items.length; index++) { await fetchItem(items[index] ?? ''); }",
		}},
		{"a for bounded by a property that is not a length", []string{
			"    for (let attempt = 0; attempt < options.retries; attempt++) { await fetchItem('probe'); }",
		}},
		{"an indexed for stepping by two", []string{
			"    for (let index = 0; index < items.length; index += 2) { await fetchItem(items[index]); }",
		}},

		// The loop does not itself wait.
		{"an await only on the for-of iterable", []string{
			"    const results: string[] = [];",
			"    for (const item of await loadItems()) { results.push(item); }",
		}},
		{"an await only inside a callback written in the body", []string{
			"    const tasks: Array<() => Promise<void>> = [];",
			"    for (const item of items) { tasks.push(async () => { await fetchItem(item); }); }",
		}},
		{"an await only inside a nested while, which does not report either", []string{
			"    for (const group of groups) { while (group.length > 0) { await fetchItem(group[0] ?? ''); } }",
		}},

		// Loop-carried state.
		{"the indexed form writing its index in the body", []string{
			"    for (let index = 0; index < items.length; index++) { await fetchItem(items[index]); index++; }",
		}},
		{"an outer variable reassigned from the await", []string{
			"    let cursor = '';",
			"    for (const item of items) { cursor = String(await fetchItem(item + cursor)); }",
		}},
		{"an outer variable reassigned from the await through a cast", []string{
			"    let latest: unknown = 0;",
			"    for (const item of items) { (latest as unknown) = await fetchItem(item); }",
		}},
		{"an outer counter incremented", []string{
			"    let count = 0;",
			"    for (const item of items) { await fetchItem(item); count++; }",
		}},
		{"an outer accumulator added to", []string{
			"    let total = 0;",
			"    for (const item of items) { total += await fetchItem(item); }",
		}},
		{"an outer property incremented", []string{
			"    const summary = { count: 0 };",
			"    for (const item of items) { await fetchItem(item); summary.count++; }",
		}},
		{"an outer property added to", []string{
			"    const summary = { total: 0 };",
			"    for (const item of items) { summary.total += await fetchItem(item); }",
		}},
		{"an outer binding written by destructuring", []string{
			"    let first = 0;",
			"    for (const item of items) { [first] = [await fetchItem(item)]; }",
		}},
		{"a var declared in the body", []string{
			"    for (const item of items) { var previous = await fetchItem(item); }",
		}},
		{"a collection read back in the body", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { results.push(await fetchItem(item + results.length)); }",
		}},
		{"an Object.assign target read back", []string{
			"    const merged: Record<string, number> = {};",
			"    for (const item of items) { Object.assign(merged, { [item]: await fetchWith(item, { retries: Object.keys(merged).length }) }); }",
		}},
		{"a set consulted before it is filled", []string{
			"    const seen = new Set<string>();",
			"    for (const item of items) { if (seen.has(item)) continue; seen.add(item); await fetchItem(item); }",
		}},
		{"a queue that grows while it is walked", []string{
			"    const queue = [...items];",
			"    for (const item of queue) { const value = await fetchItem(item); if (value > 0) queue.push(item + value); }",
		}},
		{"a stack consumed by the body", []string{
			"    const stack = [...items];",
			"    for (const item of items) { await fetchItem(stack.pop() ?? item); }",
		}},
		{"an outer property written and read back as a cursor", []string{
			"    const cursor = { after: '' };",
			"    for (const item of items) { const value = await fetchItem(item + cursor.after); cursor.after = String(value); }",
		}},

		// An exit on an awaited value.
		{"a return on an awaited value, which is find-first", []string{
			"    for (const item of items) { if ((await fetchItem(item)) > 0) return item; }",
		}},
		{"a break on a value derived from the await", []string{
			"    for (const item of items) { const value = await fetchItem(item); const done = value > 9; if (done) break; }",
		}},
		{"a throw on a value derived from the await", []string{
			"    for (const item of items) { const value = await fetchItem(item); if (value < 0) throw new Error(item); }",
		}},
		{"a return from a bare catch whose try awaits", []string{
			"    for (const item of items) { try { await fetchItem(item); } catch { return; } }",
		}},
		{"an unconditional return of the awaited value", []string{
			"    for (const item of items) { return await fetchItem(item); }",
		}},
		{"an unconditional throw built from an awaited value", []string{
			"    for (const item of items) { const value = await fetchItem(item); throw new Error(String(value)); }",
		}},
		{"a return inside a nested while whose test reads an awaited value", []string{
			"    for (const item of items) { const value = await fetchItem(item); while (value > 0) { return item; } }",
		}},
		{"a return under a case whose label reads an awaited value", []string{
			"    for (const item of items) { const value = await fetchItem(item); switch (item) { case String(value): return item; } }",
		}},
		{"a flag set from the caught error and read after the try", []string{
			"    for (const item of items) {",
			"        let failed = false;",
			"        try { await fetchItem(item); } catch (error) { failed = error instanceof Error; }",
			"        if (failed) return;",
			"    }",
		}},
		{"an exit on a value an inner loop carries backward from an await", []string{
			"    for (const item of items) {",
			"        await fetchItem(item);",
			"        let previous = 0;",
			"        let latest = 0;",
			"        for (const part of groups[0] ?? []) { previous = latest; latest = await fetchItem(part); }",
			"        if (previous > 9) return;",
			"    }",
		}},
		{"a rethrow from a catch whose try awaits", []string{
			"    for (const item of items) { try { await fetchItem(item); } catch (error) { throw error; } }",
		}},
		{"a return inside a try that awaits first and swallows failure", []string{
			"    for (const item of items) { try { await fetchItem(item); return item; } catch { } }",
		}},
		{"a labeled continue to an outer loop on an awaited value", []string{
			"    outer: for (const group of groups) {",
			"        for (const item of group) { if ((await fetchItem(item)) > 0) continue outer; }",
			"    }",
		}},
		{"an unconditional break reached only past an awaited continue", []string{
			"    for (const item of items) { const value = await fetchItem(item); if (value < 0) { continue; } break; }",
		}},
		{"a break inside a switch on an awaited value that names this loop", []string{
			"    scan: for (const item of items) {",
			"        switch (await fetchItem(item)) { case 1: break scan; default: break; }",
			"    }",
		}},

		// An ordered side effect.
		{"console output", []string{
			"    for (const item of items) { console.log(item); await fetchItem(item); }",
		}},
		{"a line written through nexus's standard output", []string{
			"    for (const item of items) { StandardOutput.writeLine(item); await fetchItem(item); }",
		}},
		{"values written through nexus's standard error in the body", []string{
			"    for (const item of items) { StandardError.writeValues('item', item); await fetchItem(item); }",
		}},
		{"information logged through nexus's log in the body", []string{
			"    for (const item of items) { Log.information(item); await fetchItem(item); }",
		}},
		{"a debug line logged through nexus's log in the body", []string{
			"    for (const item of items) { Log.debug(item); await fetchItem(item); }",
		}},
		{"a warning logged through nexus's log in the body", []string{
			"    for (const item of items) { Log.warning('slow', item); await fetchItem(item); }",
		}},
		{"an error logged through nexus's log in the body", []string{
			"    for (const item of items) { Log.error('empty', item); await fetchItem(item); }",
		}},
		{"a called function that logs each item as information", []string{
			"    for (const item of items) { await noticesEachItem(item); }",
		}},
		{"a called function that prints through nexus's standard output", []string{
			"    for (const item of items) { await showsEachItem(item); }",
		}},
		{"a write to stdout", []string{
			"    for (const item of items) { process.stdout.write(item); await fetchItem(item); }",
		}},
		{"a sleep between items", []string{
			"    for (const item of items) { await sleep(250); await fetchItem(item); }",
		}},
		{"a setTimeout delay", []string{
			"    for (const item of items) { await new Promise((resolve) => setTimeout(resolve, 100)); await fetchItem(item); }",
		}},
		{"a progress callback", []string{
			"    for (const item of items) { await fetchItem(item); reportProgress(1); }",
		}},
		{"a logger call", []string{
			"    for (const item of items) { logger.info(item); await fetchItem(item); }",
		}},
		{"an append to one file", []string{
			"    for (const item of items) { await fileSystem.appendFile('/tmp/out.txt', String(await fetchItem(item))); }",
		}},
		{"console output inside a callback the iteration runs", []string{
			"    for (const item of items) { const value = await fetchItem(item); [value].forEach((each) => console.log(each)); }",
		}},
		{"a stdout cursor move", []string{
			"    for (const item of items) { process.stdout.clearLine(0); await fetchItem(item); }",
		}},
		{"progress output from a catch in the body", []string{
			"    const results: number[] = [];",
			"    for (const item of items) { try { results.push(await fetchItem(item)); } catch (error) { console.log('skipped', item); } }",
		}},
		{"a print call", []string{
			"    for (const item of items) { await printSection(item); }",
		}},

		// The loop awaits work started before it began.
		{"awaiting the for-of item itself", []string{
			"    const pending = items.map((item) => fetchItem(item));",
			"    const results: number[] = [];",
			"    for (const promise of pending) { results.push(await promise); }",
		}},
		{"awaiting the indexed element itself", []string{
			"    const pending = items.map((item) => fetchItem(item));",
			"    const results: number[] = [];",
			"    for (let index = 0; index < pending.length; index++) { results.push(await pending[index]); }",
		}},

		// The loop is the bounded pool: each element is a chunk whose items start together.
		{"a Promise.all over the chunk the loop iterates", []string{
			"    const results: number[] = [];",
			"    for (const group of groups) { results.push(...(await Promise.all(group.map((item) => fetchItem(item))))); }",
		}},
		{"a Promise.allSettled over the chunk the loop iterates", []string{
			"    for (const group of groups) { await Promise.allSettled(group.map((item) => fetchItem(item))); }",
		}},
		{"a Promise.all over the indexed chunk", []string{
			"    for (let index = 0; index < groups.length; index++) { await Promise.all(groups[index].map((item) => fetchItem(item))); }",
		}},

		// The loop calls each element, code it was handed rather than work it starts on an item.
		{"awaiting the for-of item called", []string{
			"    for (const callback of callbacks) { await callback(); }",
		}},
		{"awaiting the for-of item called with an argument", []string{
			"    for (const callback of callbacks) { await callback(options); }",
		}},
		{"awaiting the for-of item called optionally", []string{
			"    for (const callback of callbacks) { await callback?.(); }",
		}},
		{"awaiting a destructured element called", []string{
			"    for (const [name, hook] of namedHooks) { await hook(name); }",
		}},
		{"awaiting the indexed element called", []string{
			"    for (let index = 0; index < callbacks.length; index++) { await callbacks[index](); }",
		}},

		// The ordered effect lives one call down.
		{"a called function that prints progress", []string{
			"    for (const item of items) { await generateWithProgress(item); }",
		}},
		{"a called arrow function that prints progress", []string{
			"    for (const item of items) { await announce(item); }",
		}},
		{"a called function that paces itself", []string{
			"    for (const item of items) { await pacedSend(item); }",
		}},

		// A collection-building prefix makes the receiver a sink.
		{"a shared document built page by page and handed to the await", []string{
			"    const document = { pages: [] as string[], addPage(name: string): void { this.pages.push(name); } };",
			"    for (const item of items) { document.addPage(item); await fetchWith(item, { retries: document.pages.length }); }",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				PerformanceNoIndependentAwaitInLoop,
				performanceNoIndependentAwaitInLoopFile,
				performanceNoIndependentAwaitInLoopSource(testCase.lines...),
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A yield hands results out in order, and it needs a generator rather than the shared wrapper.
func TestPerformanceNoIndependentAwaitInLoopStaysSilentOnYield(test *testing.T) {
	test.Parallel()

	source := performanceNoIndependentAwaitInLoopPrelude +
		"export async function* subject(): AsyncGenerator<number> {\n" +
		"    for (const item of items) { yield await fetchItem(item); }\n" +
		"}\n"
	rule_testing.ExpectClean(test, rule_testing.RunTyped(
		test,
		PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopFile,
		source,
	))

	// Control: the same loop collecting rather than yielding reports, so the silence above is the yield.
	control := performanceNoIndependentAwaitInLoopPrelude +
		"export async function* subject(): AsyncGenerator<number> {\n" +
		"    const results: number[] = [];\n" +
		"    for (const item of items) { results.push(await fetchItem(item)); }\n" +
		"    yield* results;\n" +
		"}\n"
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(
		test,
		PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopFile,
		control,
	),
		"independentAwaitInLoop")
}

// A plain `=` into an outer member that an await follows is state the awaited work can read without naming it, so
// the loop runs in order (#bae3gzm). Outer is the checker's answer for the chain's root. A write the await does not
// follow is a sink as before, and a member of a binding the iteration declares is no one else's.
func TestPerformanceNoIndependentAwaitInLoopReadsAnOuterMemberSetBeforeTheAwait(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name    string
		source  string
		reports bool
	}{
		// Nexus's test proctor runs each test file under its own argv.
		{"argv set before each import", strings.Join([]string{
			"declare const files: string[];",
			"declare const process: { argv: string[]; execPath: string };",
			"export async function subject(): Promise<void> {",
			"    for (const file of files) {",
			"        process.argv = [process.execPath, file];",
			"        await import(file);",
			"    }",
			"}",
			"",
		}, "\n"), false},
		{"an outer member set after the await, which nothing reads", performanceNoIndependentAwaitInLoopSource(
			"    const summary = { last: '' };",
			"    for (const item of items) { await fetchItem(item); summary.last = item; }",
		), true},
		// The callback's await runs when the callback is called, not in this iteration, so it follows no write.
		{"an outer member set after the await, then a callback that awaits", performanceNoIndependentAwaitInLoopSource(
			"    const summary = { last: '' };",
			"    for (const item of items) {",
			"        await fetchItem(item);",
			"        summary.last = item;",
			"        callbacks.push(async () => { await fetchItem(item); });",
			"    }",
		), true},
		{"a member of a loop-local set before the await", performanceNoIndependentAwaitInLoopSource(
			"    for (const item of items) { const settings = { retries: 0 }; settings.retries = 3; await fetchWith(item, settings); }",
		), true},
		{"a private member of the instance set before the await", performanceNoIndependentAwaitInLoopSource(
			"    class Runner {",
			"        #current = '';",
			"        async #load(): Promise<number> { return fetchItem(this.#current); }",
			"        async run(): Promise<void> { for (const item of items) { this.#current = item; await this.#load(); } }",
			"    }",
			"    await new Runner().run();",
		), false},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				PerformanceNoIndependentAwaitInLoop,
				performanceNoIndependentAwaitInLoopFile,
				testCase.source,
			)
			if testCase.reports {
				rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The callee scan follows an import to the function's source through the checker's alias
// resolution. The control imports a function from the same module that does not print, so the
// silence is the printing rather than the import.
func TestPerformanceNoIndependentAwaitInLoopFollowsAnImportedCallee(test *testing.T) {
	test.Parallel()

	printer := strings.Join([]string{
		"declare const console: { log(...values: unknown[]): void };",
		"export async function renderRow(item: string): Promise<void> { console.log(item); }",
		"export async function storeRow(item: string): Promise<number> { return item.length; }",
		"",
	}, "\n")
	subject := func(callee string) string {
		return strings.Join([]string{
			"import { " + callee + " } from './Printer';",
			"declare const items: string[];",
			"export async function subject(): Promise<void> {",
			"    for (const item of items) { await " + callee + "(item); }",
			"}",
			"",
		}, "\n")
	}

	silent := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop, map[string]string{
		"/repository/source/Printer.ts": printer,
		"/repository/source/Subject.ts": subject("renderRow"),
	}, "/repository/source/Subject.ts")
	rule_testing.ExpectClean(test, silent)

	control := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop, map[string]string{
		"/repository/source/Printer.ts": printer,
		"/repository/source/Subject.ts": subject("storeRow"),
	}, "/repository/source/Subject.ts")
	rule_testing.ExpectFindings(test, control, "independentAwaitInLoop")
}

// One finding per loop however many awaits it holds, and an await in a nested loop is reported at
// the nested loop rather than at the one around it.
func TestPerformanceNoIndependentAwaitInLoopReportsTheInnermostLoopOnce(test *testing.T) {
	test.Parallel()

	twoAwaits := performanceNoIndependentAwaitInLoopSource(
		"    const results: number[] = [];",
		"    for (const item of items) { results.push(await fetchItem(item)); results.push(await fetchItem(item + item)); }",
	)
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(
		test,
		PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopFile,
		twoAwaits,
	),
		"independentAwaitInLoop")

	nested := performanceNoIndependentAwaitInLoopSource(
		"    const results: number[] = [];",
		"    for (const group of groups) {",
		"        for (const item of group) { results.push(await fetchItem(item)); }",
		"    }",
	)
	result := rule_testing.RunTyped(
		test,
		PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopFile,
		nested,
	)
	rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
	reported := result.SourceFile.Text()[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if reported != "for (const item of group)" {
		test.Fatalf("expected the inner loop's header, got %q", reported)
	}
}

// The span is the header, so a suppression goes above the loop, and the message is asserted whole.
func TestPerformanceNoIndependentAwaitInLoopSpanAndMessage(test *testing.T) {
	test.Parallel()

	source := performanceNoIndependentAwaitInLoopSource(
		"    for (let index = 0; index < items.length; index++)",
		"    {",
		"        await fetchItem(items[index]);",
		"    }",
	)
	result := rule_testing.RunTyped(
		test,
		PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopFile,
		source,
	)
	rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
	diagnostic := result.Diagnostics[0]
	reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
	if reported != "for (let index = 0; index < items.length; index++)" {
		test.Fatalf("span: got %q", reported)
	}
	if diagnostic.Message.Description != messagePerformanceNoIndependentAwaitInLoop().Description {
		test.Fatalf("message: got %q", diagnostic.Message.Description)
	}
	for _, phrase := range []string{
		"Promise.all",
		"bounded",
		"cohere-disable-next-line nexus/performance-no-independent-await-in-loop -- ",
	} {
		if !strings.Contains(diagnostic.Message.Description, phrase) {
			test.Errorf("message should mention %q", phrase)
		}
	}
	if strings.ContainsRune(diagnostic.Message.Description, '\u2014') {
		test.Errorf("message carries an em-dash")
	}
}

// The rule declares the checker and declines a file without one, rather than reporting from an
// unbound tree. Pinned so a later revert of the guard fails loudly rather than going vacuously
// green; the control is the same source reporting under the typed harness.
func TestPerformanceNoIndependentAwaitInLoopDeclinesWithoutAChecker(test *testing.T) {
	test.Parallel()

	if !PerformanceNoIndependentAwaitInLoop.NeedsTypeChecker {
		test.Fatal("the rule resolves bindings through the checker and must declare it")
	}
	source := performanceNoIndependentAwaitInLoopSource(
		"    for (const item of items) { await fetchItem(item); }",
	)
	rule_testing.ExpectClean(
		test,
		rule_testing.Run(test, PerformanceNoIndependentAwaitInLoop, performanceNoIndependentAwaitInLoopFile, source),
	)
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(
		test,
		PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopFile,
		source,
	),
		"independentAwaitInLoop")
}

// performanceNoIndependentAwaitInLoopBug stands in for nexus's Bug module, the check and the record as nexus writes
// them.
const performanceNoIndependentAwaitInLoopBug = `
export function isBug(value: unknown): boolean {
    return value instanceof TypeError;
}
export function rethrowIfBug(error: unknown): void {
    if(isBug(error)) {
        throw error;
    }
}
export function recordIfBug(error: unknown, record: (bug: Error) => void): boolean {
    if(!isBug(error) || !(error instanceof Error)) {
        return false;
    }
    record(error);
    return true;
}
`

// performanceNoIndependentAwaitInLoopBugReport stands in for nexus's BugReport module: the report of a bug writes it
// through the caller's write, a call named as a stream write is, or to the log.
const performanceNoIndependentAwaitInLoopBugReport = `
// Dependencies - Nexus
import { recordIfBug } from '@nexus/source/errors/Bug';
import { Log } from '@nexus/source/log/Log';

export function reportIfBug(error: unknown, where: string, write?: (text: string) => void): boolean {
    return recordIfBug(error, function(bug) {
        if(write === undefined) {
            Log.error('Bug', { where }, bug);
            return;
        }
        write('bug in ' + where + ': ' + bug.message);
    });
}
`

// performanceNoIndependentAwaitInLoopBugFiles is a program that reaches nexus's bug functions by its alias, as every
// Structure project does, with subject as the file judged.
func performanceNoIndependentAwaitInLoopBugFiles(subject string) map[string]string {
	return map[string]string{
		"tsconfig.json":                              narrowCatchTsconfig,
		"libraries/nexus/source/errors/Bug.ts":       performanceNoIndependentAwaitInLoopBug,
		"libraries/nexus/source/errors/BugReport.ts": performanceNoIndependentAwaitInLoopBugReport,
		"libraries/nexus/source/log/Log.ts": "export const Log = {\n" +
			"    error(...values: unknown[]): void {\n        void values;\n    },\n};\n",
		"source/Feeds.ts": subject,
	}
}

// performanceNoIndependentAwaitInLoopBugLoop is a loop over feeds whose catch opens with opener and then records the
// failure, the library catalog's shape with a bug function in front.
func performanceNoIndependentAwaitInLoopBugLoop(imports string, opener string) string {
	return imports + `
declare function fetchFeed(feed: string): Promise<number>;

export async function refresh(feeds: string[]): Promise<unknown[]> {
    const results: unknown[] = [];
    for(const feed of feeds) {
        try {
            results.push(await fetchFeed(feed));
        }
        catch(error) {
` + opener + `
            results.push(error);
        }
    }
    return results;
}
`
}

// A bug function writes only on its bug branch, so opening a catch with one leaves the loop's verdict where it was.
// Each opener is known by the declaration it resolves to, as narrow-catch knows it: the baseline is the same loop with
// no opener, and a local function of the report's name that prints is still read as printing.
func TestPerformanceNoIndependentAwaitInLoopReadsBugFunctionsAsQuiet(test *testing.T) {
	test.Parallel()

	reportImport := "// Dependencies - Nexus\nimport { reportIfBug } from '@nexus/source/errors/BugReport';\n"
	checkImport := "// Dependencies - Nexus\nimport { rethrowIfBug } from '@nexus/source/errors/Bug';\n"
	recordImport := "// Dependencies - Nexus\nimport { recordIfBug } from '@nexus/source/errors/Bug';\n"
	namespaceImport := "// Dependencies - Nexus\nimport * as BugReports from '@nexus/source/errors/BugReport';\n"
	fires := []struct {
		name    string
		subject string
	}{
		{"no opener, the baseline", performanceNoIndependentAwaitInLoopBugLoop("", "")},
		{"reportIfBug alone", performanceNoIndependentAwaitInLoopBugLoop(
			reportImport, "            reportIfBug(error, 'one feed');")},
		{"if reportIfBug, continue", performanceNoIndependentAwaitInLoopBugLoop(
			reportImport, "            if(reportIfBug(error, 'one feed')) continue;")},
		{"reportIfBug with its own write", performanceNoIndependentAwaitInLoopBugLoop(
			reportImport, "            if(reportIfBug(error, 'one feed', (text) => results.push(text))) continue;")},
		{"reportIfBug through a namespace", performanceNoIndependentAwaitInLoopBugLoop(
			namespaceImport, "            if(BugReports.reportIfBug(error, 'one feed')) continue;")},
		{"rethrowIfBug", performanceNoIndependentAwaitInLoopBugLoop(
			checkImport, "            rethrowIfBug(error);")},
		{"recordIfBug", performanceNoIndependentAwaitInLoopBugLoop(
			recordImport, "            if(recordIfBug(error, (bug) => results.push(bug))) continue;")},
		{"recordIfBug handed a function that prints", performanceNoIndependentAwaitInLoopBugLoop(
			recordImport+"declare const console: { log(...values: unknown[]): void };\n",
			"            if(recordIfBug(error, (bug) => console.log(bug))) continue;")},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop,
				performanceNoIndependentAwaitInLoopBugFiles(testCase.subject), "source/Feeds.ts")
			rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
		})
	}

	// A function of the report's name that is not nexus's is followed as any callee is, and its write prints.
	localReport := performanceNoIndependentAwaitInLoopBugLoop(
		"declare const process: { stdout: { write(text: string): void } };\n"+
			"function reportIfBug(error: unknown, where: string): boolean {\n"+
			"    process.stdout.write(where);\n    return error instanceof TypeError;\n}\n",
		"            if(reportIfBug(error, 'one feed')) continue;")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopBugFiles(localReport), "source/Feeds.ts"))

	// Output after the opener is output each failure shows, as it is without the opener.
	printsAfter := performanceNoIndependentAwaitInLoopBugLoop(
		recordImport+"declare const process: { stdout: { write(text: string): void } };\n",
		"            if(recordIfBug(error, (bug) => results.push(bug))) continue;\n"+
			"            process.stdout.write(String(error));")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopBugFiles(printsAfter), "source/Feeds.ts"))

	// An argument that isn't a function runs every time the catch does, so its progress output counts.
	progressArgument := performanceNoIndependentAwaitInLoopBugLoop(
		reportImport+"declare function progressLabel(feed: string): string;\n",
		"            if(reportIfBug(error, progressLabel(feed))) continue;")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop,
		performanceNoIndependentAwaitInLoopBugFiles(progressArgument), "source/Feeds.ts"))
}

// performanceNoIndependentAwaitInLoopHooks is a module list whose setup hook is declared with doc, the contract each
// case below tags or leaves bare, and a loop over the list calling the hook through receiver's type.
func performanceNoIndependentAwaitInLoopHooks(doc string, declarations string, receiver string) string {
	return `
interface ConfigurationInterface {
    readonly name: string;
}
interface ModuleInterface {
` + doc + `
    onInitialize(configuration: ConfigurationInterface): Promise<void>;
}
` + declarations + `
declare const configuration: ConfigurationInterface;
declare const modules: ` + receiver + `[];
export async function initialize(): Promise<void> {
    for(const module of modules) {
        await module.onInitialize(configuration);
    }
}
`
}

// A `@runsInOrder` tag, reason and all, is refused wherever a doc comment carries it, and declines nothing, so the loop
// it once declined reports beside it: on an interface method called through the interface, through a subclass's
// override and through a class implementing it, on a function declaration and on a module `let`, which no rule read.
// A backticked mention in prose is no tag. The marker alone declining the loop is
// TestPerformanceNoIndependentAwaitInLoopReadsTheRunsInOrderMarker's (#6bjfem3).
func TestPerformanceNoIndependentAwaitInLoopRefusesTheRunsInOrderTag(test *testing.T) {
	test.Parallel()

	tagged := "    /** @runsInOrder a module's setup can rely on every module listed before it */"
	subclass := `
abstract class BaseModule implements ModuleInterface {
    abstract onInitialize(configuration: ConfigurationInterface): Promise<void>;
}
declare function prepare(name: string): Promise<void>;
class StageModule extends BaseModule {
    async onInitialize(configuration: ConfigurationInterface): Promise<void> {
        await prepare(configuration.name);
    }
}
`
	implementer := `
declare function prepare(name: string): Promise<void>;
class LightingModule implements ModuleInterface {
    async onInitialize(configuration: ConfigurationInterface): Promise<void> {
        await prepare(configuration.name);
    }
}
`
	function := `
/** @runsInOrder each step builds on the last */
declare function prepare(name: string): Promise<void>;
declare const names: string[];
export async function initialize(): Promise<void> {
    for(const name of names) {
        await prepare(name);
    }
}
`
	cases := []struct {
		name     string
		source   string
		findings []string
	}{
		{"an untagged interface method, the baseline",
			performanceNoIndependentAwaitInLoopHooks("", "", "ModuleInterface"),
			[]string{"independentAwaitInLoop"}},
		{"a tagged interface method called through the interface",
			performanceNoIndependentAwaitInLoopHooks(tagged, "", "ModuleInterface"),
			[]string{"contractTag", "independentAwaitInLoop"}},
		{"a tagged contract called through a subclass's override of an abstract implementation",
			performanceNoIndependentAwaitInLoopHooks(tagged, subclass, "StageModule"),
			[]string{"contractTag", "independentAwaitInLoop"}},
		{"a tagged contract called through a class that implements it",
			performanceNoIndependentAwaitInLoopHooks(tagged, implementer, "LightingModule"),
			[]string{"contractTag", "independentAwaitInLoop"}},
		{"a tag on a function declaration", function, []string{"contractTag", "independentAwaitInLoop"}},
		{"a tag on a module let",
			"/** @runsInOrder each stage waits for the last */\nlet stage = 0;\nexport function next(): number { return stage + 1; }\n",
			[]string{"contractTag"}},
		{"a backticked mention in prose",
			"/** Says what the `@runsInOrder` tag said. */\nexport const stage = 0;\n",
			nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				PerformanceNoIndependentAwaitInLoop,
				performanceNoIndependentAwaitInLoopFile,
				testCase.source,
			)
			if len(testCase.findings) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.findings...)
		})
	}

	// The refusal names the tag and the marker that replaced it, and says where the reason goes.
	result := rule_testing.RunTyped(test, PerformanceNoIndependentAwaitInLoop, performanceNoIndependentAwaitInLoopFile,
		performanceNoIndependentAwaitInLoopHooks(tagged, "", "ModuleInterface"))
	description := result.Diagnostics[0].Message.Description
	for _, want := range []string{
		"`@runsInOrder` tag is no longer read",
		"`RunsInOrderType<Value>` on the method's return type",
		"keep the tag's reason as an ordinary comment beside the declaration",
	} {
		if !strings.Contains(description, want) {
			test.Errorf("the refusal reads %q, want it to hold %q", description, want)
		}
	}
}

// The marker is read where the method is declared, so a contract imported from another module declines a loop here,
// the same contract imported without its marker does not, and neither does one carrying the tag the marker replaced,
// which is reported in its own module rather than here.
func TestPerformanceNoIndependentAwaitInLoopReadsRunsInOrderAcrossModules(test *testing.T) {
	test.Parallel()

	contract := func(doc string, returned string) string {
		return "import type { RunsInOrderType } from './Markers';\n" +
			"export interface ProcessorInterface {\n" + doc + "\n" +
			"    process(input: string): " + returned + ";\n}\n"
	}
	subject := strings.Join([]string{
		"import type { ProcessorInterface } from './Processor';",
		"declare const processors: ProcessorInterface[];",
		"export async function processAll(input: string): Promise<string[]> {",
		"    const results: string[] = [];",
		"    for(const processor of processors) {",
		"        results.push(...(await processor.process(input)));",
		"    }",
		"    return results;",
		"}",
		"",
	}, "\n")

	baseline := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop, contractMarkerProgram(
		map[string]string{
			"/repository/source/Processor.ts": contract("", "Promise<string[]>"),
			"/repository/source/Subject.ts":   subject,
		}), "/repository/source/Subject.ts")
	rule_testing.ExpectFindings(test, baseline, "independentAwaitInLoop")

	marked := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop, contractMarkerProgram(
		map[string]string{
			"/repository/source/Processor.ts": contract(
				"    // Each processor sends the whole file to one image worker.",
				"RunsInOrderType<Promise<string[]>>",
			),
			"/repository/source/Subject.ts": subject,
		}), "/repository/source/Subject.ts")
	rule_testing.ExpectClean(test, marked)

	tagged := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop, contractMarkerProgram(
		map[string]string{
			"/repository/source/Processor.ts": contract(
				"    /** @runsInOrder each processor sends the whole file to one image worker */", "Promise<string[]>"),
			"/repository/source/Subject.ts": subject,
		}), "/repository/source/Subject.ts")
	rule_testing.ExpectFindings(test, tagged, "independentAwaitInLoop")
}

// An ECMAScript private member is read as its TypeScript-private twin: followed through the checker the same way, and
// matched against the name lists without its `#`, so `this.#write()` is the stream write `this.write()` is. Every case
// runs in both spellings and expects one verdict, `{declare}`, `{declareStatic}` and `{declareGet}` standing where a
// member is declared and `{access}` where it is reached.
func TestPerformanceNoIndependentAwaitInLoopReadsPrivateNamesAsTheirTwins(test *testing.T) {
	test.Parallel()

	spellings := []struct {
		name          string
		declare       string
		declareStatic string
		declareGet    string
		access        string
	}{
		{"a private name", "#", "static #", "get #", "#"},
		{"the TypeScript-private twin", "private ", "private static ", "private get ", ""},
	}

	cases := []struct {
		name    string
		lines   []string
		reports bool
	}{
		{"a called method that writes through the class's private writer", []string{
			"    const lines: string[] = [];",
			"    class Ledger {",
			"        {declare}write(line: string): void { lines.push(line); }",
			"        note(line: string): void { this.{access}write(line); }",
			"    }",
			"    const ledger = new Ledger();",
			"    for (const item of items) { const value = await fetchItem(item); ledger.note(item + value); }",
		}, false},
		{"a private writer called in the body", []string{
			"    const lines: string[] = [];",
			"    class Ledger {",
			"        {declare}write(line: string): void { lines.push(line); }",
			"        async record(): Promise<void> { for (const item of items) { this.{access}write(String(await fetchItem(item))); } }",
			"    }",
			"    await new Ledger().record();",
		}, false},
		{"a private method named as pacing, whose body does not pace", []string{
			"    class Courier {",
			"        {declare}waitTurn(): Promise<void> { return Promise.resolve(); }",
			"        async deliver(): Promise<void> { for (const item of items) { await this.{access}waitTurn(); await fetchItem(item); } }",
			"    }",
			"    await new Courier().deliver();",
		}, false},
		{"a private method that prints each item", []string{
			"    class Board {",
			"        {declare}announce(item: string): void { console.log(item); }",
			"        async post(): Promise<void> { for (const item of items) { this.{access}announce(item); await fetchItem(item); } }",
			"    }",
			"    await new Board().post();",
		}, false},
		{"a private field holding a function that prints each item", []string{
			"    class Board {",
			"        {declare}announce = (item: string): void => { console.log(item); };",
			"        async post(): Promise<void> { for (const item of items) { this.{access}announce(item); await fetchItem(item); } }",
			"    }",
			"    await new Board().post();",
		}, false},
		{"a private static method that prints each item", []string{
			"    class Board {",
			"        {declareStatic}announce(item: string): void { console.log(item); }",
			"        static async post(): Promise<void> { for (const item of items) { Board.{access}announce(item); await fetchItem(item); } }",
			"    }",
			"    await Board.post();",
		}, false},
		{"a private method that prints, called on another instance of the class", []string{
			"    class Board {",
			"        {declare}announce(item: string): void { console.log(item); }",
			"        async relay(other: Board): Promise<void> { for (const item of items) { other.{access}announce(item); await fetchItem(item); } }",
			"    }",
			"    await new Board().relay(new Board());",
		}, false},
		{"a private method that consumes the class's state", []string{
			"    class Cursor {",
			"        {declare}next(): string { return items[0] ?? ''; }",
			"        async walk(): Promise<void> { for (const item of items) { await fetchItem(item + this.{access}next()); } }",
			"    }",
			"    await new Cursor().walk();",
		}, false},
		{"a private method whose declaration says it runs in order", []string{
			"    type RunsInOrderType<Value> = Value;",
			"    class Pipeline {",
			"        // Each stage reads what the stage before it stored.",
			"        async {declare}stage(item: string): RunsInOrderType<Promise<void>> { await fetchItem(item); }",
			"        async run(): Promise<void> { for (const item of items) { await this.{access}stage(item); } }",
			"    }",
			"    await new Pipeline().run();",
		}, false},
		{"a private getter answering a printer, which is not followed", []string{
			"    class Board {",
			"        {declareGet}announcer(): (item: string) => void { return (item) => console.log(item); }",
			"        async post(): Promise<void> { for (const item of items) { this.{access}announcer(item); await fetchItem(item); } }",
			"    }",
			"    await new Board().post();",
		}, true},
		{"a called method arming the class's own private timer, a request timeout", []string{
			"    class Client {",
			"        {declare}setTimeout(milliseconds: number): void { void milliseconds; }",
			"        async send(item: string): Promise<number> { this.{access}setTimeout(1000); return fetchItem(item); }",
			"    }",
			"    const client = new Client();",
			"    const results: number[] = [];",
			"    for (const item of items) { results.push(await client.send(item)); }",
		}, true},
		{"a private method that only reads, which links no iteration to another", []string{
			"    class Registry {",
			"        readonly values = new Map<string, number>();",
			"        async {declare}lookUp(item: string): Promise<number> { return fetchItem(item); }",
			"        async refresh(): Promise<void> { for (const item of items) { this.values.set(item, await this.{access}lookUp(item)); } }",
			"    }",
			"    await new Registry().refresh();",
		}, true},
	}

	for _, testCase := range cases {
		for _, spelling := range spellings {
			test.Run(testCase.name+", "+spelling.name, func(test *testing.T) {
				test.Parallel()
				lines := make([]string, len(testCase.lines))
				for index, line := range testCase.lines {
					lines[index] = strings.NewReplacer(
						"{declareStatic}", spelling.declareStatic,
						"{declareGet}", spelling.declareGet,
						"{declare}", spelling.declare,
						"{access}", spelling.access,
					).Replace(line)
				}
				result := rule_testing.RunTyped(
					test,
					PerformanceNoIndependentAwaitInLoop,
					performanceNoIndependentAwaitInLoopFile,
					performanceNoIndependentAwaitInLoopSource(lines...),
				)
				if testCase.reports {
					rule_testing.ExpectFindings(test, result, "independentAwaitInLoop")
					return
				}
				rule_testing.ExpectClean(test, result)
			})
		}
	}
}

// A global another script declares is not the loop's own element, wherever that script puts it: at its start, or at
// the very offsets this loop's header binds its element at. Taken for the element, `send` read as a callback the loop
// was handed, and the loop went unreported.
func TestPerformanceNoIndependentAwaitInLoopTakesNoOtherScriptsGlobalForItsElement(test *testing.T) {
	test.Parallel()

	subject := "export async function run(items: readonly { name: string; place: string }[]): Promise<void> {\n" +
		"\tfor (const { name, place } of items) {\n\t\tawait send(name, place);\n\t}\n}\n"
	// The declaration, ` send: any`, starts right after `var`, and is shorter than the binding it is laid over.
	header := strings.Index(subject, "const {")
	for name, padding := range map[string]int{
		"at its start":            0,
		"at the header's offsets": header - len("declare var"),
	} {
		result := rule_testing.RunTypedVerbatimFilesBound(test,
			rule_testing.EntryOf(test, PerformanceNoIndependentAwaitInLoop).Unconfigured,
			map[string]string{
				"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
					`"moduleDetection": "auto", "types": [] }, "include": ["**/*.ts"] }`,
				"Sender.ts": strings.Repeat(" ", padding) + "declare var send: any;\n",
				"Caller.ts": subject,
			}, "Caller.ts")
		if len(result.Diagnostics) != 1 {
			test.Errorf("%s: %d findings, want one", name, len(result.Diagnostics))
		}
	}
}
