package nexus

import (
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const correctnessNoCallerDataMutationFile = "/repository/source/CorrectnessNoCallerDataMutation.ts"

// correctnessNoCallerDataMutationHostFile stands in for a host's types: a declaration file, which is
// where the DOM's, a package's and `@types/*` declarations live. The fixture program's lib is ES2022,
// so the DOM itself is not there to write to.
const correctnessNoCallerDataMutationHostFile = "/repository/source/Host.d.ts"

var correctnessNoCallerDataMutationHost = strings.Join([]string{
	"interface CanvasContextInterface { fillStyle: string; lineWidth: number }",
	"interface PortInterface { onmessage: ((data: unknown) => void) | null }",
	"interface HostElementInterface { style: { color: string }; dataset: Record<string, string>; classNames: string[] }",
	"",
}, "\n")

var correctnessNoCallerDataMutationPrelude = strings.Join([]string{
	"interface CirculationInterface { checkouts: number; returns: number; lateFees: number }",
	"interface DiffInterface { path: string }",
	"interface MessageInterface { createdAt: number; body: string }",
	"interface EntryInterface { status: string; position: number; child?: EntryInterface }",
	"interface HubInterface { watchersByPath: Map<string, number>; seen: Set<string>; debounceTimer: number | null }",
	"interface RequestInterface { headers: Record<string, string> }",
	"interface PanelInterface { canvas: CanvasContextInterface; label: string }",
	"declare function use(value: unknown): void;",
	"",
}, "\n")

func correctnessNoCallerDataMutationSource(lines ...string) string {
	return correctnessNoCallerDataMutationPrelude + strings.Join(lines, "\n") + "\n"
}

func correctnessNoCallerDataMutationRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
		correctnessNoCallerDataMutationFile:     sourceText,
		correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
	}, correctnessNoCallerDataMutationFile)
}

// correctnessNoCallerDataMutationExpect asserts the reported text in source order, and that no
// finding carries a fix.
func correctnessNoCallerDataMutationExpect(test *testing.T, result rule_testing.Result, want ...string) {
	test.Helper()
	// The shared assertion by message id, which proves the rule can fire; the checks below hold each
	// finding's exact text.
	if len(want) > 0 {
		wantIds := make([]string, len(want))
		for index := range wantIds {
			wantIds[index] = correctnessNoCallerDataMutationId
		}
		rule_testing.ExpectFindings(test, result, wantIds...)
	}
	diagnostics := append(result.Diagnostics[:0:0], result.Diagnostics...)
	sort.SliceStable(diagnostics, func(left int, right int) bool {
		return diagnostics[left].Range.Pos() < diagnostics[right].Range.Pos()
	})
	text := result.SourceFile.Text()
	var got []string
	for _, diagnostic := range diagnostics {
		if diagnostic.Message.Id != correctnessNoCallerDataMutationId {
			test.Fatalf("unexpected message id %q", diagnostic.Message.Id)
		}
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
		got = append(got, text[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	if len(got) != len(want) {
		test.Fatalf("expected %d findings %q, got %d %q", len(want), want, len(got), got)
	}
	for index := range want {
		if got[index] != want[index] {
			test.Fatalf("finding %d is %q, want %q", index, got[index], want[index])
		}
	}
}

// correctnessNoCallerDataMutationAddCirculation adds one branch library's circulation into a running
// total, the kind of write the ruling names: two counters added into the caller's object and a third
// written from a call that reads it. `fixed` returns the sum instead of writing it into the caller's
// total.
func correctnessNoCallerDataMutationAddCirculation(fixed bool) string {
	if fixed {
		return correctnessNoCallerDataMutationSource(
			"declare function assessLateFees(circulation: CirculationInterface): number;",
			"export function addCirculation(total: CirculationInterface, from: CirculationInterface): CirculationInterface {",
			"    const sum = { checkouts: total.checkouts + from.checkouts, returns: total.returns + from.returns, lateFees: 0 };",
			"    return { ...sum, lateFees: assessLateFees(sum) };",
			"}",
		)
	}
	return correctnessNoCallerDataMutationSource(
		"declare function assessLateFees(circulation: CirculationInterface): number;",
		"export function addCirculation(into: CirculationInterface, from: CirculationInterface): void {",
		"    into.checkouts += from.checkouts;",
		"    into.returns += from.returns;",
		"    into.lateFees = assessLateFees(into);",
		"}",
	)
}

func TestCorrectnessNoCallerDataMutationFiresOnAddCirculation(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationAddCirculation(false))
	correctnessNoCallerDataMutationExpect(test, result, "into.checkouts", "into.returns", "into.lateFees")
}

func TestCorrectnessNoCallerDataMutationStaysSilentOnFixedAddCirculation(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationAddCirculation(true)),
	)
}

func TestCorrectnessNoCallerDataMutationFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"an accumulator array pushed", []string{
			"export function checkFile(diffs: DiffInterface[], path: string): void {",
			"    diffs.push({ path });",
			"}",
		}, []string{"diffs.push"}},
		{"a caller's list sorted and returned", []string{
			"export function mergeOldestFirst(messages: MessageInterface[]): MessageInterface[] {",
			"    return messages.sort(function(left, right) { return left.createdAt - right.createdAt; });",
			"}",
		}, []string{"messages.sort"}},
		{"a record's key written through a property", []string{
			"export function sign(request: RequestInterface, host: string): void {",
			"    request.headers['host'] = host;",
			"}",
		}, []string{"request.headers['host']"}},
		{"a computed key into a record parameter", []string{
			"export function flatten(object: Record<string, unknown>, result: Record<string, unknown> = {}): Record<string, unknown> {",
			"    for(const [key, value] of Object.entries(object)) result[key] = value;",
			"    return result;",
			"}",
		}, []string{"result[key]"}},
		{"a key of a Partial Record", []string{
			"type VerdictType = 'Matches' | 'Differs';",
			"export function fileSample(samples: Partial<Record<VerdictType, DiffInterface[]>>, verdict: VerdictType, diff: DiffInterface): void {",
			"    const bucket = samples[verdict] ?? [];",
			"    bucket.push(diff);",
			"    samples[verdict] = bucket;",
			"}",
		}, []string{"samples[verdict]"}},
		{"an element of an array parameter", []string{
			"export function parseInto(out: (string | null)[], offset: number): void {",
			"    out[offset] = null;",
			"}",
		}, []string{"out[offset]"}},
		{"updates and a delete", []string{
			"export function step(entry: EntryInterface, cache: Record<string, number>): void {",
			"    entry.position++;",
			"    --entry.position;",
			"    delete cache[entry.status];",
			"}",
		}, []string{"entry.position", "entry.position", "cache[entry.status]"}},
		{"a destructured parameter", []string{
			"export function settle({ entry }: { entry: EntryInterface }): void {",
			"    entry.status = 'done';",
			"}",
		}, []string{"entry.status"}},
		{"collections reached through a state hub", []string{
			"export function teardown(hub: HubInterface, path: string): void {",
			"    hub.watchersByPath.delete(path);",
			"    hub.seen.add(path);",
			"    hub.watchersByPath.clear();",
			"    hub.debounceTimer = null;",
			"}",
		}, []string{"hub.watchersByPath.delete", "hub.seen.add", "hub.watchersByPath.clear", "hub.debounceTimer"}},
		{"a Set and a Map passed down a recursion", []string{
			"export function collect(name: string, seen: Set<string>, depths: Map<string, number>): void {",
			"    seen.add(name);",
			"    depths.set(name, seen.size);",
			"}",
		}, []string{"seen.add", "depths.set"}},
		{"through a non-null assertion, in a class method", []string{
			"export class Walker {",
			"    visit(entry: EntryInterface): void {",
			"        entry.child!.status = 'seen';",
			"    }",
			"}",
		}, []string{"entry.child!.status"}},
		{"a project class's field", []string{
			"export class ConnectionClass { heartbeat: number | null = null; }",
			"export function arm(connection: ConnectionClass): void {",
			"    connection.heartbeat = 1;",
			"}",
		}, []string{"connection.heartbeat"}},
		{"a project property reached past a host object's", []string{
			"export function rename(panel: PanelInterface): void {",
			"    panel.canvas.fillStyle = 'red';",
			"    panel.label = 'Panel';",
			"}",
		}, []string{"panel.label"}},
		{"a local helper's parameter", []string{
			"export function count(rows: string[]): Record<string, number> {",
			"    const totals: Record<string, number> = {};",
			"    const note = function(bucket: Record<string, number>, key: string) { bucket[key] = (bucket[key] ?? 0) + 1; };",
			"    for(const row of rows) note(totals, row);",
			"    return totals;",
			"}",
		}, []string{"bucket[key]"}},
		{"a mutating call whose result is used", []string{
			"export function append(diffs: DiffInterface[]): number {",
			"    return diffs.push({ path: '' });",
			"}",
		}, []string{"diffs.push"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(testCase.lines...))
			correctnessNoCallerDataMutationExpect(test, result, testCase.want...)
		})
	}
}

func TestCorrectnessNoCallerDataMutationStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"a host object's property, declared in a declaration file", []string{
			"export function paint(context: CanvasContextInterface, port: PortInterface): void {",
			"    context.fillStyle = 'red';",
			"    context.lineWidth += 1;",
			"    port.onmessage = null;",
			"}",
		}},
		{"a host object reached from project data", []string{
			"export function paint(panel: PanelInterface, element: HostElementInterface): void {",
			"    panel.canvas.fillStyle = 'red';",
			"    element.style.color = 'blue';",
			"    element.dataset['state'] = 'open';",
			"    element.classNames.push('open');",
			"}",
		}},
		{"a default-library object's property", []string{
			"export function rewind(pattern: RegExp, error: Error): void {",
			"    pattern.lastIndex = 0;",
			"    error.message = 'wrapped: ' + error.message;",
			"}",
		}},
		{"a default-library typed array", []string{
			"export function write(buffer: Uint8Array, offset: number): void {",
			"    buffer[offset] = 0;",
			"    buffer.fill(0);",
			"}",
		}},
		{"a forEach callback's element", []string{
			"export function settleAll(entries: EntryInterface[]): void {",
			"    entries.forEach(function(entry) { entry.status = 'done'; });",
			"    entries.forEach((entry) => { entry.position = 0; });",
			"}",
		}},
		{"a reduce accumulator", []string{
			"export function group(diffs: DiffInterface[]): Record<string, DiffInterface[]> {",
			"    return diffs.reduce(function(groups: Record<string, DiffInterface[]>, diff) {",
			"        (groups[diff.path] ??= []).push(diff);",
			"        groups[diff.path] = groups[diff.path] ?? [];",
			"        return groups;",
			"    }, {});",
			"}",
		}},
		{"a callback handed to new", []string{
			"declare class RunnerClass { constructor(step: (entry: EntryInterface) => void) }",
			"export function run(): RunnerClass {",
			"    return new RunnerClass(function(entry) { entry.status = 'done'; });",
			"}",
		}},
		{"a function invoked on the spot", []string{
			"export function settle(): EntryInterface {",
			"    const holder = { status: '', position: 0 };",
			"    (function(entry: EntryInterface) { entry.status = 'done'; })(holder);",
			"    return holder;",
			"}",
		}},
		{"a parameter reassigned to a copy first", []string{
			"export function settle(entry: EntryInterface): EntryInterface {",
			"    entry = { ...entry };",
			"    entry.status = 'done';",
			"    return entry;",
			"}",
		}},
		{"a parameter reassigned in a default", []string{
			"export function settle(entry: EntryInterface, unused = (entry = { ...entry })): EntryInterface {",
			"    use(unused);",
			"    entry.status = 'done';",
			"    return entry;",
			"}",
		}},
		{"a project class's setter", []string{
			"export class GaugeClass {",
			"    #value = 0;",
			"    set value(next: number) { this.#value = Math.max(0, next); }",
			"    get value(): number { return this.#value; }",
			"}",
			"export function reset(gauge: GaugeClass): void {",
			"    gauge.value = 0;",
			"}",
		}},
		{"a local value, not a parameter", []string{
			"export function build(): DiffInterface[] {",
			"    const diffs: DiffInterface[] = [];",
			"    diffs.push({ path: '' });",
			"    const entry = { status: '', position: 0 };",
			"    entry.status = 'done';",
			"    return diffs;",
			"}",
		}},
		{"a copy sorted, not the caller's list", []string{
			"export function oldestFirst(messages: MessageInterface[]): MessageInterface[] {",
			"    return messages.slice().sort(function(left, right) { return left.createdAt - right.createdAt; });",
			"}",
			"export function oldestFirstSpread(messages: MessageInterface[]): MessageInterface[] {",
			"    return [...messages].sort(function(left, right) { return left.createdAt - right.createdAt; });",
			"}",
		}},
		{"reads of a parameter", []string{
			"export function describe(entry: EntryInterface, diffs: DiffInterface[]): string {",
			"    use(diffs.length);",
			"    use(diffs.includes(diffs[0]!));",
			"    return entry.status;",
			"}",
		}},
		{"a write through this", []string{
			"export class Counter {",
			"    count = 0;",
			"    add(amount: number): void { this.count += amount; }",
			"}",
		}},
		{"a write through a cast", []string{
			"export function force(entry: EntryInterface): void {",
			"    (entry as { status: string }).status = 'done';",
			"}",
		}},
		{"a parameter typed any", []string{
			"export function anything(value: any): void {",
			"    value.status = 'done';",
			"    value.items.push(1);",
			"}",
		}},
		{"a project type whose push is its own", []string{
			"interface RecorderInterface { push(value: string): void; set(key: string): void }",
			"export function record(recorder: RecorderInterface): void {",
			"    recorder.push('a');",
			"    recorder.set('b');",
			"}",
		}},
		{"a parameter shadowed by a local", []string{
			"export function settle(entry: EntryInterface): void {",
			"    use(entry);",
			"    {",
			"        const entry = { status: '', position: 0 };",
			"        entry.status = 'done';",
			"    }",
			"}",
		}},
		{"an array's length, which the default library declares", []string{
			"export function truncate(diffs: DiffInterface[]): void {",
			"    diffs.length = 0;",
			"}",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(
				test,
				correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(testCase.lines...)),
			)
		})
	}
}

// correctnessNoCallerDataMutationHubs declares process state three ways, an interface, a class and a
// type alias, each with a reason, beside an untagged interface of the same shape and the near misses
// the match must not reach.
var correctnessNoCallerDataMutationHubs = strings.Join([]string{
	"/**",
	" * The live observer, one per process.",
	" * @processState every helper updates its counters",
	" */",
	"interface ObserverInterface { count: number; names: string[] }",
	"/** @processState the feed's one connection table */",
	"class FeedHub { count = 0; names: string[] = [] }",
	"/** @processState shared by every report */",
	"type ReportHubType = { count: number; names: string[] };",
	"interface PlainInterface { count: number; names: string[] }",
	"interface ExtendedObserverInterface extends ObserverInterface { label: string }",
	"",
}, "\n")

// A write through a parameter whose declared type is process state is exempt, through an interface, a
// class and a type alias, and through a collection method as well as an assignment.
func TestCorrectnessNoCallerDataMutationExemptsProcessState(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		correctnessNoCallerDataMutationHubs,
		"export function observe(observer: ObserverInterface) { observer.count += 1; observer.names.push('x'); }",
		"export function feed(hub: FeedHub) { hub.count = 2; }",
		"export function report(hub: ReportHubType) { hub.count++; }",
	))
	rule_testing.ExpectClean(test, result)
}

// The match is exact: only the tagged type itself. Each of these is a different type, so each write
// reports, in the same file as the exempt ones (#dz42gce).
func TestCorrectnessNoCallerDataMutationProcessStateIsExact(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		correctnessNoCallerDataMutationHubs,
		"export function plain(state: PlainInterface) { state.count = 1; }",
		"export function union(state: ObserverInterface | PlainInterface) { state.count = 1; }",
		"export function partial(state: Partial<ObserverInterface>) { state.count = 1; }",
		"export function readonly(state: Readonly<ObserverInterface>) { state.names.push('x'); }",
		"export function many(states: ObserverInterface[]) { states.push({ count: 0, names: [] }); }",
		"export function extended(state: ExtendedObserverInterface) { state.count = 1; }",
		"export function optional(state?: ObserverInterface) { if(state) { state.count = 1; } }",
	))
	correctnessNoCallerDataMutationExpect(test, result,
		"state.count", "state.count", "state.count", "state.names.push", "states.push", "state.count", "state.count")
}

// A bare tag is reported where it is written, and it exempts nothing: the write through its type
// still reports.
func TestCorrectnessNoCallerDataMutationReportsABareProcessStateTag(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		"/** The hub. @processState */",
		"interface BareHubInterface { count: number }",
		"export function touch(hub: BareHubInterface) { hub.count = 1; }",
	))
	rule_testing.ExpectFindings(test, result, "processStateWithoutReason", correctnessNoCallerDataMutationId)
}

// correctnessNoCallerDataMutationContracts declares out-parameters by contract the ways the tag is
// written: on an abstract method a scheduler's jobs override, the record the scheduler saves once the
// job returns, and on an interface method a processor implements.
var correctnessNoCallerDataMutationContracts = strings.Join([]string{
	"interface JobRecordInterface { status: string; attempts: number; log: string[] }",
	"interface JobContextInterface { now: number; seen: string[] }",
	"abstract class ScheduledExecutable {",
	"    /**",
	"     * Runs one job.",
	"     * @mutates entity the scheduler persists the record after run returns",
	"     */",
	"    protected abstract run(entity: JobRecordInterface, context: JobContextInterface): void;",
	"}",
	"interface ProcessorInterface {",
	"    /** @mutates record the processor saves it afterwards */",
	"    process(record: JobRecordInterface): void;",
	"}",
	"",
}, "\n")

// A write through the tagged parameter is exempt in an override, which may rename it, in an override
// of that override, and in an implementation of a tagged interface method, through an assignment, an
// update and a collection call. Another parameter of the same method still reports (#tnn31qs).
func TestCorrectnessNoCallerDataMutationExemptsAnOutParameterByContract(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		correctnessNoCallerDataMutationContracts,
		"export class SendEmails extends ScheduledExecutable {",
		"    protected run(job: JobRecordInterface, context: JobContextInterface): void {",
		"        job.status = 'sent';",
		"        job.log.push('sent');",
		"        context.seen.push('sent');",
		"    }",
		"}",
		"export class RetryEmails extends SendEmails {",
		"    protected override run(record: JobRecordInterface, context: JobContextInterface): void {",
		"        record.attempts++;",
		"        use(context);",
		"    }",
		"}",
		"export class Processor implements ProcessorInterface {",
		"    process(record: JobRecordInterface): void { record.status = 'done'; }",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result, "context.seen.push")
}

// What the tag does not reach: a method that shares the tagged method's name and parameter names but
// overrides nothing, one that shares an interface method's name without implementing it, the tagged
// parameter's neighbour, a plain function, and a parameter at another position under the tagged name.
func TestCorrectnessNoCallerDataMutationOutParameterIsExact(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		correctnessNoCallerDataMutationContracts,
		"export class LooksAlike {",
		"    run(entity: JobRecordInterface, context: JobContextInterface): void { entity.status = 'x'; use(context); }",
		"}",
		"export class Unrelated {",
		"    process(record: JobRecordInterface): void { record.status = 'x'; }",
		"}",
		"export class Swapped extends ScheduledExecutable {",
		"    protected run(context: JobRecordInterface, entity: JobContextInterface): void { use(context); entity.seen.push('x'); }",
		"}",
		"export function free(entity: JobRecordInterface): void { entity.status = 'x'; }",
	))
	correctnessNoCallerDataMutationExpect(
		test,
		result,
		"entity.status",
		"record.status",
		"entity.seen.push",
		"entity.status",
	)
}

// The tagged method itself honors its own tag, for the named parameter only.
func TestCorrectnessNoCallerDataMutationHonorsAMethodsOwnContract(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		"export class Totals {",
		"    /** @mutates into the caller hands its running total to be added to */",
		"    add(into: CirculationInterface, from: CirculationInterface): void {",
		"        into.checkouts += from.checkouts;",
		"        from.checkouts = 0;",
		"    }",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result, "from.checkouts")
}

// A tag without a reason, and one naming no parameter of its method, are each reported where they are
// written and exempt nothing, so the override's write still reports.
func TestCorrectnessNoCallerDataMutationReportsAnUnusableMutatesTag(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string
		tag  string
		want string
	}{
		{"no reason", "/** @mutates entity */", "mutatesWithoutReason"},
		{"a misspelled parameter", "/** @mutates entitty the scheduler persists it */", "mutatesUnknownParameter"},
		{"no parameter at all", "/** @mutates */", "mutatesUnknownParameter"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
				"interface JobRecordInterface { status: string }",
				"abstract class Base {",
				"    "+testCase.tag,
				"    abstract run(entity: JobRecordInterface): void;",
				"}",
				"export class Child extends Base {",
				"    run(entity: JobRecordInterface): void { entity.status = 'x'; }",
				"}",
			))
			rule_testing.ExpectFindings(test, result, testCase.want, correctnessNoCallerDataMutationId)
		})
	}
}

// A function declaration's own tag exempts the parameter it names, in that function alone, as a Go
// function's `// Mutates:` comment does: an untagged twin still reports, so does a function beside the
// tagged one whose parameter shares the tagged name, and so does the tagged function's other parameter
// (#y9xw4jk).
func TestCorrectnessNoCallerDataMutationHonorsAFunctionsOwnContract(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"the tagged function", []string{
			"/** @mutates into the caller reuses the buffer */ function fill(into: number[]): void { into[0] = 1; }",
		}, nil},
		{"the same function untagged", []string{
			"function fill(into: number[]): void { into[0] = 1; }",
		}, []string{"into[0]"}},
		{"an untagged function beside a tagged one", []string{
			"/** @mutates into the caller reuses the buffer */ function fill(into: number[]): void { into[0] = 1; }",
			"function clear(into: number[]): void { into[0] = 0; }",
		}, []string{"into[0]"}},
		{"the tagged function's other parameter", []string{
			"/** @mutates into the caller hands its running total to be added to */",
			"export function add(into: CirculationInterface, from: CirculationInterface): void {",
			"    into.checkouts += from.checkouts;",
			"    into.returns++;",
			"    from.checkouts = 0;",
			"}",
		}, []string{"from.checkouts"}},
		{"a tag naming the function's other parameter", []string{
			"/** @mutates vector the caller reuses the buffer */",
			"export function times(into: number[], vector: number[]): void { into[0] = vector[0]!; }",
		}, []string{"into[0]"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(testCase.lines...)),
				testCase.want...,
			)
		})
	}
}

// A function's `@mutates` tag covers a write through its parameter wherever the write sits in its
// body: in an arrow handed to forEach, in a nested function declaration, or in an object literal's
// method, each of which captures the outer parameter rather than declaring one. The exemption asks the
// written root's own parameter, so the function the write sits in does not matter. Each shape runs
// untagged first, where the write reports, then with the tag. A nested function's own parameter that
// shares the tagged name is a different parameter, and the outer tag does not reach it. The last two
// are the shapes real callers write: a counter bumped on an element found inside a filter callback,
// and a ledger written by a nested worker draining a queue of the parameter's elements (#ww5zhq2).
func TestCorrectnessNoCallerDataMutationMutatesCoversNestedWrites(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		parameter  string
		lines      []string
		want       []string
		taggedWant []string
	}{
		{"an arrow passed to forEach", "into", []string{
			"function tallyAll(into: TallyInterface, names: string[]): void {",
			"    names.forEach((name) => { into.count += name.length; });",
			"}",
		}, []string{"into.count"}, nil},
		{"a nested function declaration", "into", []string{
			"function tallyAll(into: TallyInterface, names: string[]): void {",
			"    function note(name: string): void { into.log.push(name); into.count++; }",
			"    for(const name of names) note(name);",
			"}",
		}, []string{"into.log.push", "into.count"}, nil},
		{"an object literal's method", "into", []string{
			"function tallyAll(into: TallyInterface, names: string[]): void {",
			"    const tally = { add(name: string) { into.count += name.length; } };",
			"    for(const name of names) tally.add(name);",
			"}",
		}, []string{"into.count"}, nil},
		{"a nested function's own parameter of the tagged name", "into", []string{
			"function tallyAll(into: TallyInterface, names: string[]): void {",
			"    function reset(into: TallyInterface): void { into.count = 0; }",
			"    use(names);",
			"    reset({ count: 1, log: [] });",
			"    use(into);",
			"}",
		}, []string{"into.count"}, []string{"into.count"}},
		{"an element found inside a filter callback", "exclusions", []string{
			"function withoutExcluded(sentences: string[], exclusions: TallyInterface[]): string[] {",
			"    return sentences.filter(function(sentence) {",
			"        const exclusion = exclusions.find((entry) => sentence.includes(entry.log[0] ?? ''));",
			"        if(exclusion === undefined) return true;",
			"        exclusion.count++;",
			"        return false;",
			"    });",
			"}",
		}, []string{"exclusion.count"}, nil},
		{"a nested worker draining a queue of the parameter's elements", "state", []string{
			"async function runAll(state: { tallies: TallyInterface[] }, execute: () => Promise<number>): Promise<void> {",
			"    const queue = state.tallies.filter((tally) => tally.count === 0);",
			"    async function worker(): Promise<void> {",
			"        for(let tally = queue.shift(); tally !== undefined; tally = queue.shift()) {",
			"            tally.count += await execute();",
			"        }",
			"    }",
			"    await Promise.all([worker(), worker()]);",
			"}",
		}, []string{"tally.count"}, nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			fixture := func(tag string) string {
				return correctnessNoCallerDataMutationSource(
					append(
						[]string{"interface TallyInterface { count: number; log: string[] }", tag},
						testCase.lines...,
					)...,
				)
			}
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(test, fixture("")),
				testCase.want...,
			)
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(
					test,
					fixture("/** @mutates "+testCase.parameter+" the caller keeps the tally */"),
				),
				testCase.taggedWant...,
			)
		})
	}
}

// On a function declaration as on a method, a tag without a reason, and one naming no parameter of
// its function, are each reported where they are written and exempt nothing, so the write still
// reports.
func TestCorrectnessNoCallerDataMutationReportsAnUnusableMutatesTagOnAFunction(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string
		tag  string
		want string
	}{
		{"no reason", "/** @mutates into */", "mutatesWithoutReason"},
		{"a name no parameter has", "/** @mutates buffer the caller reuses the buffer */", "mutatesUnknownParameter"},
		{"no parameter at all", "/** @mutates */", "mutatesUnknownParameter"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
				testCase.tag,
				"export function fill(into: number[]): void { into[0] = 1; }",
			))
			rule_testing.ExpectFindings(test, result, testCase.want, correctnessNoCallerDataMutationId)
		})
	}
}

// Each identity fixture is also a control for its fresh-object counterpart below: changing the
// source of an element must change whether the write is reported (#c7r06cq).
func TestCorrectnessNoCallerDataMutationArrayIdentity(test *testing.T) {
	test.Parallel()

	for _, expression := range []string{
		"entries.filter(entry => entry.position > 0)",
		"entries.slice()",
		"entries.map(entry => entry)",
		"entries.map(function(entry) { return entry; })",
		"[...entries]",
		"entries.concat([])",
		"([] as EntryInterface[]).concat(entries)",
		"entries.filter(entry => true).sort((a, b) => a.position - b.position)",
		"entries.slice().reverse()",
		"[entries[0]!]",
		"entries.concat(entries[0]!)",
		"entries.slice().map(entry => entry).filter(entry => true)",
	} {
		test.Run(expression, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
				"export function settle(entries: EntryInterface[]) {",
				"    const queue: EntryInterface[] = "+expression+";",
				"    const alias = queue;",
				"    for(const entry of alias) { entry.position++; entry.status = 'done'; }",
				"    alias[0]!.status = 'done';",
				"    alias.find(entry => true)!.position += 1;",
				"    alias.at(-1)!.status = 'done';",
				"}",
			))
			correctnessNoCallerDataMutationExpect(
				test,
				result,
				"entry.position",
				"entry.status",
				"alias[0]!.status",
				"alias.find(entry => true)!.position",
				"alias.at(-1)!.status",
			)
		})
	}
}

func TestCorrectnessNoCallerDataMutationArrayFreshObjects(test *testing.T) {
	test.Parallel()

	for _, expression := range []string{
		"entries.map(entry => ({ ...entry }))",
		"entries.map(function(entry) { return { ...entry }; })",
		"entries.map(entry => { entry = { ...entry }; return entry; })",
		"entries.map(entry => ({ status: entry.status, position: entry.position }))",
		"entries.slice().map(entry => ({ ...entry })).filter(entry => true)",
		"[...entries.map(entry => ({ ...entry }))]",
		"entries.map(entry => ({ ...entry })).concat([])",
	} {
		test.Run(expression, func(test *testing.T) {
			test.Parallel()

			fixture := func(source string) string {
				return correctnessNoCallerDataMutationSource(
					"export function settle(entries: EntryInterface[]) {",
					"    const queue = "+source+";",
					"    for(const entry of queue) entry.status = 'done';",
					"    queue[0]!.position++;",
					"    queue.find(entry => true)!.status = 'done';",
					"    queue.at(0)!.position++;",
					"}",
				)
			}
			rule_testing.ExpectClean(test, correctnessNoCallerDataMutationRun(test, fixture(expression)))
			// Plant: the same four writes now land on the original elements.
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(test, fixture("entries.map(entry => entry)")),
				"entry.status",
				"queue[0]!.position",
				"queue.find(entry => true)!.status",
				"queue.at(0)!.position",
			)
		})
	}
}

func TestCorrectnessNoCallerDataMutationArrayBoundaries(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string
		body string
		want []string
	}{
		{
			"copy container",
			"const queue = entries.slice(); queue.sort(); queue.reverse(); queue.push(entries[0]!); queue[0] = entries[1]!;",
			nil,
		},
		{
			"direct selection",
			"entries.find(entry => true)!.status = 'done'; entries.at(0)!.position++;",
			[]string{"entries.find(entry => true)!.status", "entries.at(0)!.position"},
		},
		{"selected local", "const entry = entries.slice()[0]!; entry.status = 'done';", []string{"entry.status"}},
		{"direct alias", "const alias = entries; alias.push({ status: '', position: 0 });", []string{"alias.push"}},
		{
			"reassigned alias",
			"let queue = entries.slice(); queue = [{ status: '', position: 0 }]; queue[0]!.status = 'done';",
			nil,
		},
		{
			"reassigned element",
			"for(let entry of entries.slice()) { entry = { ...entry }; entry.status = 'done'; }",
			nil,
		},
		{
			"reassigned parameter",
			"entries = entries.map(entry => ({ ...entry })); entries.slice()[0]!.status = 'done';",
			nil,
		},
		{
			"nested collection",
			"const queue = entries.slice(); queue[0]!.child!.status = 'done';",
			[]string{"queue[0]!.child!.status"},
		},
		{
			"shadowed element",
			"const queue = entries.slice(); { const queue = [{ status: '', position: 0 }]; queue[0]!.status = 'done'; } use(queue);",
			nil,
		},
		{"inline index", "entries.slice()[0]!.status = 'done';", []string{"entries.slice()[0]!.status"}},
		{
			"concat argument",
			"const queue = [{ status: '', position: 0 }].concat(entries); for(const entry of queue) entry.status = 'done';",
			[]string{"entry.status"},
		},
		{
			"literal fresh slot",
			"const queue = [{ status: '', position: 0 }, ...entries]; queue[0]!.status = 'done';",
			nil,
		},
		{
			"concat fresh slot",
			"const queue = [{ status: '', position: 0 }].concat(entries); queue[0]!.status = 'done';",
			nil,
		},
		{
			"last fresh slot",
			"const queue = [...entries, { status: '', position: 0 }]; queue.at(-1)!.status = 'done';",
			nil,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			fixture := func(body string) string {
				return correctnessNoCallerDataMutationSource(
					"export function settle(entries: EntryInterface[]) { " + body + " }",
				)
			}
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(test, fixture(testCase.body)),
				testCase.want...,
			)
			// Plant for every silent boundary, in the same function and with the same parameter.
			if len(testCase.want) == 0 {
				correctnessNoCallerDataMutationExpect(
					test,
					correctnessNoCallerDataMutationRun(test, fixture("entries[0]!.status = 'done';")),
					"entries[0]!.status",
				)
			}
		})
	}
}

// A shelving progress record: the queue is new, the batches are the caller's.
func TestCorrectnessNoCallerDataMutationShelvingBatches(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
		"interface BatchInterface { itemsShelved: number; finished: boolean }",
		"export function shelveReturnBatches(state: { batches: BatchInterface[] }, items: number) {",
		"    const queue = state.batches.filter(batch => !batch.finished).sort((a, b) => a.itemsShelved - b.itemsShelved);",
		"    for(const batch of queue) { batch.itemsShelved += items; batch.finished = true; }",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result, "batch.itemsShelved", "batch.finished")
}

func TestCorrectnessNoCallerDataMutationArrayDataKinds(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
		want   []string
	}{
		{
			"record elements",
			"export function touch(entries: Record<string, number>[], key: string) { entries.slice()[0]![key] = 1; }",
			[]string{"entries.slice()[0]![key]"},
		},
		{
			"array elements",
			"export function touch(entries: number[][]) { entries.slice().at(0)!.push(1); entries.find(entry => true)!.push(2); }",
			[]string{"entries.slice().at(0)!.push", "entries.find(entry => true)!.push"},
		},
		{
			"readonly input",
			"export function touch(entries: readonly EntryInterface[]) { const queue = entries.filter(entry => true); for(const entry of queue) entry.status = 'done'; }",
			[]string{"entry.status"},
		},
		{
			"project lookalikes",
			"interface Factory { slice(): EntryInterface[]; find(): EntryInterface; at(index: number): EntryInterface } export function touch(entries: Factory) { entries.slice()[0]!.status = 'done'; entries.find().status = 'done'; entries.at(0).position++; }",
			nil,
		},
		{
			"host record alias",
			"export function touch(element: HostElementInterface) { const data = element.dataset; data['state'] = 'open'; }",
			nil,
		},
		{
			"host array alias",
			"export function touch(element: HostElementInterface) { const names = element.classNames; names.push('open'); }",
			nil,
		},
		{
			"host elements",
			"export function touch(entries: CanvasContextInterface[]) { entries.slice()[0]!.fillStyle = 'red'; }",
			nil,
		},
		{
			"process state",
			"/** @processState progress is shared by the process */ interface State { entries: EntryInterface[] } export function touch(state: State) { const queue = state.entries.slice(); queue[0]!.position++; }",
			nil,
		},
		{
			"out parameter",
			"export class Job {\n /** @mutates state the scheduler saves progress */\n run(state: { entries: EntryInterface[] }) { const queue = state.entries.filter(entry => true); for(const entry of queue) entry.position++; } }",
			nil,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(testCase.source)),
				testCase.want...,
			)
			if len(testCase.want) == 0 {
				// Plant a caller-owned element write beside the silent fixture.
				correctnessNoCallerDataMutationExpect(
					test,
					correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(testCase.source,
						"export function plant(entries: EntryInterface[]) { entries.slice()[0]!.status = 'done'; }")),
					"entries.slice()[0]!.status",
				)
			}
		})
	}
}

func TestCorrectnessNoCallerDataMutationArrayRemoval(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string
		body string
		want []string
	}{
		{
			"shelving for header",
			"const queue = state.batches.filter(batch => !batch.finished).sort((a, b) => a.itemsShelved - b.itemsShelved); for(let batch = queue.shift(); batch !== undefined; batch = queue.shift()) { batch.itemsShelved += items; if(items < cartLimit) batch.finished = true; }",
			[]string{"batch.itemsShelved", "batch.finished"},
		},
		{
			"pop while",
			"const queue = state.batches.slice(); let batch; while((batch = queue.pop()) !== undefined) { batch.itemsShelved += items; }",
			[]string{"batch.itemsShelved"},
		},
		{
			"initialized pop while",
			"const queue = state.batches.slice(); let batch = queue.pop(); while(batch !== undefined) { batch.finished = true; batch = queue.pop(); }",
			[]string{"batch.finished"},
		},
		{
			"splice indexed",
			"const queue = state.batches.slice(); queue.splice(0, 1)[0]!.itemsShelved = 1;",
			[]string{"queue.splice(0, 1)[0]!.itemsShelved"},
		},
		{
			"splice iteration",
			"const queue = state.batches.slice(); for(const batch of queue.splice(0, 1)) batch.finished = true;",
			[]string{"batch.finished"},
		},
		{
			"direct shift",
			"const queue = state.batches.slice(); queue.shift()!.finished = true;",
			[]string{"queue.shift()!.finished"},
		},
		{
			"fresh literal",
			"const queue = [{ itemsShelved: 0, finished: false }]; for(let batch = queue.shift(); batch !== undefined; batch = queue.shift()) batch.finished = true;",
			nil,
		},
		{
			"fresh map",
			"const queue = state.batches.map(batch => ({ ...batch })); for(let batch = queue.shift(); batch !== undefined; batch = queue.shift()) batch.finished = true;",
			nil,
		},
		{
			"fresh pop",
			"const queue = state.batches.map(batch => ({ ...batch })); let batch; while((batch = queue.pop()) !== undefined) batch.finished = true;",
			nil,
		},
		{
			"fresh splice",
			"const queue = state.batches.map(batch => ({ ...batch })); queue.splice(0, 1)[0]!.finished = true;",
			nil,
		},
		{
			"reassigned fresh element",
			"const queue = state.batches.slice(); let batch = queue.shift(); batch = { itemsShelved: 0, finished: false }; batch.finished = true;",
			nil,
		},
		{
			"destructured reassignment",
			"const queue = state.batches.slice(); let batch = queue.shift(); ({ batch } = { batch: { itemsShelved: 0, finished: false } }); batch.finished = true;",
			nil,
		},
		{
			"mixed origins",
			"const queue = state.batches.slice(); const fresh = [{ itemsShelved: 0, finished: false }]; let batch = queue.shift(); batch = fresh.shift(); if(batch) batch.finished = true;",
			nil,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			fixture := func(body string) string {
				return correctnessNoCallerDataMutationSource(
					"interface BatchInterface { itemsShelved: number; finished: boolean }",
					"export async function shelveReturnBatches(state: { batches: BatchInterface[] }, "+
						"items: number, cartLimit: number) { "+
						body+
						" }")
			}
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRun(test, fixture(testCase.body)),
				testCase.want...,
			)
			if len(testCase.want) == 0 {
				// Plant: replacing the fresh source with caller elements makes the write observable.
				correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRun(
					test,
					fixture("const queue = state.batches.slice(); queue.shift()!.finished = true;"),
				), "queue.shift()!.finished")
			}
		})
	}
}

// correctnessNoCallerDataMutationColumnsFile declares an ORM's decorators in a module of their own, as Base's
// live beside its entities: a column decorator tagged as installing an accessor, an overloaded one tagged on its
// first declaration, a relation decorator and a label decorator that install nothing, and a bare tag.
const correctnessNoCallerDataMutationColumnsFile = "/repository/source/Columns.ts"

var correctnessNoCallerDataMutationColumns = strings.Join([]string{
	"/** Registers a column. @installsAccessor every column gets a setter that records it as changed */",
	"export function Column(kind: string): PropertyDecorator {",
	"    return () => kind;",
	"}",
	"/** Registers the key. @installsAccessor the key column gets a setter as every column does */",
	"export function PrimaryColumn(strategy: 'uuid'): PropertyDecorator;",
	"export function PrimaryColumn(strategy: 'serial', size: number): PropertyDecorator;",
	"export function PrimaryColumn(strategy: string): PropertyDecorator {",
	"    return () => strategy;",
	"}",
	"/** Registers a column with a setter. @installsAccessor */",
	"export function BareColumn(): PropertyDecorator {",
	"    return () => undefined;",
	"}",
	"export function Relation(target: string): PropertyDecorator {",
	"    return () => target;",
	"}",
	"export function Label(text: string): PropertyDecorator {",
	"    return () => text;",
	"}",
	"export const Tracked: PropertyDecorator = () => undefined;",
	"",
}, "\n")

// correctnessNoCallerDataMutationEntity is an entity whose fields are decorated each way, imported from the
// decorators' module, one of them under an alias.
var correctnessNoCallerDataMutationEntity = strings.Join([]string{
	"import { BareColumn, Column, Column as Field, Label, PrimaryColumn, Relation, Tracked } from './Columns';",
	"export interface CustomerInterface { name: string }",
	"export class Order {",
	"    @PrimaryColumn('uuid') id!: string;",
	"    @Column('text') status!: string;",
	"    @Column('integer') attempts!: number;",
	"    @Field('text') note!: string;",
	"    @Label('shown') @Column('text') title!: string;",
	"    @Column('json') meta!: { reason: string };",
	"    @Column('json') tags!: string[];",
	"    @Relation('customer') customer!: CustomerInterface;",
	"    @Label('shown') label!: string;",
	"    @BareColumn() archived!: boolean;",
	"    @Tracked tracked!: string;",
	"    plain!: string;",
	"}",
	"",
}, "\n")

func correctnessNoCallerDataMutationRunEntity(test *testing.T, lines ...string) rule_testing.Result {
	test.Helper()
	source := "import { Order } from './Order';\n" + strings.Join(lines, "\n") + "\n"
	return rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
		correctnessNoCallerDataMutationFile:        source,
		correctnessNoCallerDataMutationColumnsFile: correctnessNoCallerDataMutationColumns,
		"/repository/source/Order.ts":              correctnessNoCallerDataMutationEntity,
	}, correctnessNoCallerDataMutationFile)
}

// The positive baseline: a property whose decorators install nothing is the caller's data, so a write to it
// reports: one decorated by a label, a relation with no accessor, one decorated by a decorator bound to a
// variable, which is not read, and one with no decorator at all.
func TestCorrectnessNoCallerDataMutationReportsAPropertyNoDecoratorInstallsAnAccessorOn(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order) {",
		"    order.label = 'settled';",
		"    order.customer = { name: 'Ada' };",
		"    order.tracked = 'yes';",
		"    order.plain = 'yes';",
		"}",
	)
	correctnessNoCallerDataMutationExpect(test, result, "order.label", "order.customer", "order.tracked", "order.plain")
}

// An assignment (any operator) or an update of a property a tagged decorator decorates is declined, as a
// write through a declared setter is: a call of the decorator or a reference to it, through an import alias,
// among other decorators, on an overloaded function tagged once, and by a literal key. Each is counted under
// a note naming the decorator.
func TestCorrectnessNoCallerDataMutationDeclinesAPropertyWrittenThroughAnInstalledAccessor(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order) {",
		"    order.id = 'order-1';",
		"    order.status = 'settled';",
		"    order.attempts += 1;",
		"    order.attempts++;",
		"    order.note = 'paid';",
		"    order.title = 'Order';",
		"    order['status'] = 'closed';",
		"}",
	)
	rule_testing.ExpectClean(test, result)
	notes := 0
	for note, count := range result.Notes {
		if strings.HasPrefix(note, "Column in ") || strings.HasPrefix(note, "PrimaryColumn in ") {
			notes += count
		}
	}
	if notes != 7 {
		test.Errorf("want 7 writes counted under their decorator, got notes %v", result.Notes)
	}
}

// Only the decorated property itself is written through the accessor. A write into its value, a collection
// call on it and a `delete` of it reach no setter, so each still reports.
func TestCorrectnessNoCallerDataMutationInstalledAccessorReachesOnlyTheProperty(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order) {",
		"    order.meta.reason = 'paid';",
		"    order.tags.push('paid');",
		"    delete (order as { status?: string }).status;",
		"    delete order.meta;",
		"}",
	)
	correctnessNoCallerDataMutationExpect(test, result, "order.meta.reason", "order.tags.push", "order.meta")
}

// A bare `@installsAccessor` is reported where it is written, and it declines nothing: the write to the
// property its decorator decorates still reports.
func TestCorrectnessNoCallerDataMutationReportsABareInstallsAccessorTag(test *testing.T) {
	test.Parallel()

	written := correctnessNoCallerDataMutationRunEntity(test,
		"export function archive(order: Order) {",
		"    order.archived = true;",
		"}",
	)
	correctnessNoCallerDataMutationExpect(test, written, "order.archived")

	declared := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
		correctnessNoCallerDataMutationColumnsFile: correctnessNoCallerDataMutationColumns,
	}, correctnessNoCallerDataMutationColumnsFile)
	rule_testing.ExpectFindings(test, declared, "installsAccessorWithoutReason")
}
