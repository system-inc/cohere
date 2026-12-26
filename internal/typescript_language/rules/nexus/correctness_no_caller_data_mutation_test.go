package nexus

import (
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const correctnessNoCallerDataMutationFile = "/repository/source/CorrectnessNoCallerDataMutation.ts"

// correctnessNoCallerDataMutationHostFile stands in for a host's types: a declaration file, which is
// where the DOM's, a package's and `@types/*` declarations live. The fixture program's lib is ES2022,
// so the DOM itself is not there to write to. It brings in the array methods of ES2023, `toSorted` and
// its kin, which that lib is a year too old for.
const correctnessNoCallerDataMutationHostFile = "/repository/source/Host.d.ts"

var correctnessNoCallerDataMutationHost = strings.Join([]string{
	"/// <reference lib=\"es2023.array\" />",
	"interface CanvasContextInterface { fillStyle: string; lineWidth: number }",
	"interface PortInterface { onmessage: ((data: unknown) => void) | null }",
	"interface HostElementInterface { style: { color: string }; dataset: Record<string, string>; classNames: string[] }",
	"declare namespace Atlas { interface Map { marks: string[] } }",
	"declare function structuredClone<Value>(value: Value): Value;",
	"declare module 'react' {",
	"    export function useState<State>(initial: State | (() => State)): [State, (next: State | ((held: State) => State)) => void];",
	"    export function useReducer<State, Action>(reducer: (held: State, action: Action) => State, initial: State): [State, (action: Action) => void];",
	"    export function useRef<Value>(initial: Value): { current: Value };",
	"}",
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

// correctnessNoCallerDataMutationHelperSource is the prelude and lines as they are written, for a row about helpers: a
// function that only its file calls, or that gives nothing back and only changes what it was handed, is quiet, and its
// calls are judged.
func correctnessNoCallerDataMutationHelperSource(lines ...string) string {
	return correctnessNoCallerDataMutationPrelude + strings.Join(lines, "\n") + "\n"
}

// correctnessNoCallerDataMutationSource is the prelude and lines, for a row about which writes count. Every block that
// follows a parenthesis, so every function that gives nothing back, starts with a call of `use`, which can't be read.
// None of them is then there for the change alone, and a row that exports its functions and stays silent does so for
// the reason it names. A block that starts by giving an answer is left as it's written, since its function isn't there
// for the change either and may be a callback read by its shape.
func correctnessNoCallerDataMutationSource(lines ...string) string {
	return correctnessNoCallerDataMutationPrelude + strings.NewReplacer(
		") { return ", ") { return ",
		") {", ") { use(0);",
		"): void {", "): void { use(0);",
		"): void => {", "): void => { use(0);",
		"): Promise<void> {", "): Promise<void> { use(0);",
	).Replace(strings.Join(lines, "\n")) + "\n"
}

func correctnessNoCallerDataMutationRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
		correctnessNoCallerDataMutationFile:     sourceText,
		correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
	}, correctnessNoCallerDataMutationFile)
}

// correctnessNoCallerDataMutationMarkerImports imports every marker the rule reads from the marker files
// (contractMarkerProgram), for a subject run by correctnessNoCallerDataMutationRunMarked.
const correctnessNoCallerDataMutationMarkerImports = "import type " +
	"{ InstallsAccessorType, MutatedType, ProcessStateType } from './Markers';\n"

// correctnessNoCallerDataMutationRunMarked runs sourceText, after the marker imports, beside the host's types and
// the marker files.
func correctnessNoCallerDataMutationRunMarked(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, contractMarkerProgram(map[string]string{
		correctnessNoCallerDataMutationFile:     correctnessNoCallerDataMutationMarkerImports + sourceText,
		correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
	}), correctnessNoCallerDataMutationFile)
}

// correctnessNoCallerDataMutationExpect asserts the reported text in source order, and that no
// finding carries a fix. A refused contract tag (`contractTag`) is named by its tag alone, `@mutates`,
// since its range runs on through the tag's comment. A call that hands a helper the caller's data
// (`callerDataHandedOn`) is named with `call ` before it, and one that hands it a copy that still shares some
// (`sharedInsideCopy`) with `copy `.
func correctnessNoCallerDataMutationExpect(test *testing.T, result rule_testing.Result, want ...string) {
	test.Helper()
	// The shared assertion by message id, which proves the rule can fire; the checks below hold each
	// finding's exact text.
	if len(want) > 0 {
		wantIds := make([]string, len(want))
		for index := range wantIds {
			wantIds[index] = callerDataMutationWritten.Id
			if strings.HasPrefix(want[index], "@") {
				wantIds[index] = correctnessNoCallerDataMutationContractTag.Id
			}
			if strings.HasPrefix(want[index], "call ") {
				wantIds[index] = callerDataMutationHandedOn.Id
			}
			if strings.HasPrefix(want[index], "copy ") {
				wantIds[index] = callerDataMutationSharedInsideCopy.Id
			}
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
		covered := text[diagnostic.Range.Pos():diagnostic.Range.End()]
		switch diagnostic.Message.Id {
		case callerDataMutationWritten.Id:
		case correctnessNoCallerDataMutationContractTag.Id:
			covered = strings.Fields(covered)[0]
		case callerDataMutationHandedOn.Id:
			covered = "call " + covered
		case callerDataMutationSharedInsideCopy.Id:
			covered = "copy " + covered
		default:
			test.Fatalf("unexpected message id %q", diagnostic.Message.Id)
		}
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
		got = append(got, covered)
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
	return correctnessNoCallerDataMutationHelperSource(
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
	correctnessNoCallerDataMutationExpect(test, result, "into.checkouts")
}

func TestCorrectnessNoCallerDataMutationStaysSilentOnFixedAddCirculation(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationAddCirculation(true)),
	)
}

// The ordinary case each way, in as few words as it takes, which makes them the two the documentation shows: a function
// that answers with its caller's own list in another order, and one that's there to add to the list it's handed. Each
// is a program by itself, since the documentation shows one of those before any that has other files.
func TestCorrectnessNoCallerDataMutationTellsAnAnswerFromAHelper(test *testing.T) {
	test.Parallel()

	run := func(source string) rule_testing.Result {
		return rule_testing.RunTyped(
			test, CorrectnessNoCallerDataMutation, correctnessNoCallerDataMutationFile, source,
		)
	}
	result := run("export function inOrder(names: string[]): string[] {\n    return names.sort();\n}\n")
	correctnessNoCallerDataMutationExpect(test, result, "names.sort")
	rule_testing.ExpectClean(test, run(
		"export function addName(names: string[], name: string): void {\n    names.push(name);\n}\n",
	))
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
			"export function oldestFirst(messages: MessageInterface[]): MessageInterface[] {",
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
			"export function step(entry: EntryInterface, other: EntryInterface, cache: Record<string, number>): void {",
			"    entry.position++;",
			"    --other.position;",
			"    delete cache[entry.status];",
			"}",
		}, []string{"entry.position", "other.position", "cache[entry.status]"}},
		{"a destructured parameter", []string{
			"export function settle({ entry }: { entry: EntryInterface }): void {",
			"    entry.status = 'done';",
			"}",
		}, []string{"entry.status"}},
		{"collections reached through a state hub", []string{
			"export function teardown(hub: HubInterface, second: HubInterface, third: HubInterface, last: HubInterface): void {",
			"    hub.watchersByPath.delete('a');",
			"    second.seen.add('a');",
			"    third.watchersByPath.clear();",
			"    last.debounceTimer = null;",
			"}",
		}, []string{
			"hub.watchersByPath.delete", "second.seen.add", "third.watchersByPath.clear", "last.debounceTimer",
		}},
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
		{"a local helper's parameter, handed the function's own table", []string{
			"export function count(rows: string[]): Record<string, number> {",
			"    const totals: Record<string, number> = {};",
			"    const note = function(bucket: Record<string, number>, key: string) { bucket[key] = (bucket[key] ?? 0) + 1; };",
			"    for(const row of rows) note(totals, row);",
			"    return totals;",
			"}",
		}},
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

// correctnessNoCallerDataMutationContracts declares out-parameters by contract the ways the marker is
// written: on an abstract method a scheduler's jobs override, the record the scheduler saves once the
// job returns, and on an interface method a processor implements.
var correctnessNoCallerDataMutationContracts = strings.Join([]string{
	"interface JobRecordInterface { status: string; attempts: number; log: string[] }",
	"interface JobContextInterface { now: number; seen: string[] }",
	"abstract class ScheduledExecutable {",
	"    // Runs one job. The scheduler persists the record after run returns.",
	"    protected abstract run(entity: MutatedType<JobRecordInterface>, context: JobContextInterface): void;",
	"}",
	"interface ProcessorInterface {",
	"    // The processor saves the record afterwards.",
	"    process(record: MutatedType<JobRecordInterface>): void;",
	"}",
	"",
}, "\n")

// A write through the marked parameter is exempt in an override, which may rename it, in an override
// of that override, and in an implementation of a marked interface method, through an assignment, an
// update and a collection call. Another parameter of the same method still reports (#tnn31qs).
func TestCorrectnessNoCallerDataMutationExemptsAnOutParameterByContract(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationSource(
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

// What the marker does not reach: a method that shares the marked method's name and parameter names but
// overrides nothing, one that shares an interface method's name without implementing it, the marked
// parameter's neighbour, a plain function, and a parameter at another position under the marked name.
func TestCorrectnessNoCallerDataMutationOutParameterIsExact(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationSource(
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

// The marked method itself honors its own marker, for the marked parameter only.
func TestCorrectnessNoCallerDataMutationHonorsAMethodsOwnContract(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationSource(
		"export class Totals {",
		"    // The caller hands its running total to be added to.",
		"    add(into: MutatedType<CirculationInterface>, from: CirculationInterface): void {",
		"        into.checkouts += from.checkouts;",
		"        from.checkouts = 0;",
		"    }",
		"}",
	))
	correctnessNoCallerDataMutationExpect(test, result, "from.checkouts")
}

// A method whose name stands in brackets, `[Symbol.dispose]` or `['close']`, honors its own marker as any
// other does, in a class and in an object. The exemption is counted under the name as it's written.
func TestCorrectnessNoCallerDataMutationHonorsAContractOfAMethodNamedInBrackets(test *testing.T) {
	test.Parallel()

	const written = "(entry: MutatedType<EntryInterface>, other: EntryInterface): void { use(0); entry.status = ''; other.status = ''; }"
	const keyed = "declare const key: unique symbol;"
	for _, row := range []struct {
		name  string
		lines []string
		noted string
	}{
		{"by a symbol, in a class",
			[]string{keyed, "export class Shelf { [key]" + written + " }"}, "Shelf.[ key ](entry)"},
		{"by a symbol's own name, in a class",
			[]string{"export class Shelf { [Symbol.iterator]" + written + " }"}, "Shelf.[ Symbol . iterator ](entry)"},
		{"by a text, in a class",
			[]string{"export class Shelf { ['close']" + written + " }"}, "Shelf.[ 'close' ](entry)"},
		{"by a symbol, in an object",
			[]string{keyed, "export const shelf = { [key]" + written + " };"}, "[ key ](entry)"},
		{"by a text, in an object",
			[]string{"export const shelf = { ['close']" + written + " };"}, "[ 'close' ](entry)"},
		{"by a private name, handed on", []string{
			"export class Shelf { #close" + written + " closer(): unknown { return this.#close; } }",
		}, "Shelf.#close(entry)"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoCallerDataMutationRunMarked(test,
				correctnessNoCallerDataMutationHelperSource(row.lines...))
			correctnessNoCallerDataMutationExpect(test, result, "other.status")
			for note := range result.Notes {
				if strings.HasPrefix(note, row.noted+" in ") {
					return
				}
			}
			test.Errorf("want the exemption counted under %q, got notes %v", row.noted, result.Notes)
		})
	}
}

// A function declaration's own marker exempts the parameter it marks, in that function alone, as a Go
// function's `// Mutates:` comment does: an unmarked twin still reports, so does a function beside the
// marked one whose parameter shares the marked name, and so does the marked function's other parameter
// (#y9xw4jk).
func TestCorrectnessNoCallerDataMutationHonorsAFunctionsOwnContract(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"the marked function", []string{
			"export function fill(into: MutatedType<number[]>): void { into[0] = 1; }",
		}, nil},
		{"the same function unmarked", []string{
			"export function fill(into: number[]): void { into[0] = 1; }",
		}, []string{"into[0]"}},
		{"an unmarked function beside a marked one", []string{
			"export function fill(into: MutatedType<number[]>): void { into[0] = 1; }",
			"export function clear(into: number[]): void { into[0] = 0; }",
		}, []string{"into[0]"}},
		{"the marked function's other parameter", []string{
			"export function add(into: MutatedType<CirculationInterface>, from: CirculationInterface): void {",
			"    into.checkouts += from.checkouts;",
			"    into.returns++;",
			"    from.checkouts = 0;",
			"}",
		}, []string{"from.checkouts"}},
		{"a marker on the function's other parameter", []string{
			"export function times(into: number[], vector: MutatedType<number[]>): void { into[0] = vector[0]!; }",
		}, []string{"into[0]"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			source := correctnessNoCallerDataMutationSource(testCase.lines...)
			correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRunMarked(test, source),
				testCase.want...)
		})
	}
}

// A function's MutatedType marker covers a write through its parameter wherever the write sits in its
// body: in an arrow handed to forEach, in a nested function declaration, or in an object literal's
// method, each of which captures the outer parameter rather than declaring one. The exemption asks the
// written root's own parameter, so the function the write sits in does not matter. Each shape runs
// unmarked first, where the write reports, then with the parameter's annotation, written as annotation,
// marked. A nested function's own parameter that shares the marked name is a different parameter, and
// the outer marker does not reach it, here in one that is handed on and so is judged where it writes.
// The last two are the shapes real callers write: a counter bumped on an element found inside a filter
// callback, and a ledger written by a nested worker draining a queue of the parameter's elements
// (#ww5zhq2).
func TestCorrectnessNoCallerDataMutationMutatesCoversNestedWrites(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		parameter  string
		annotation string
		lines      []string
		want       []string
		markedWant []string
	}{
		{"an arrow passed to forEach", "into", "TallyInterface", []string{
			"export function tallyAll(into: TallyInterface, names: string[]): void {",
			"    names.forEach((name) => { into.count += name.length; });",
			"}",
		}, []string{"into.count"}, nil},
		{"a nested function declaration", "into", "TallyInterface", []string{
			"export function tallyAll(into: TallyInterface, names: string[]): void {",
			"    function note(name: string): void { into.log.push(name); into.count++; }",
			"    for(const name of names) note(name);",
			"}",
		}, []string{"into.log.push"}, nil},
		{"an object literal's method", "into", "TallyInterface", []string{
			"export function tallyAll(into: TallyInterface, names: string[]): void {",
			"    const tally = { add(name: string) { into.count += name.length; } };",
			"    for(const name of names) tally.add(name);",
			"}",
		}, []string{"into.count"}, nil},
		{"a nested function's own parameter of the marked name", "into", "TallyInterface", []string{
			"export function tallyAll(into: TallyInterface, names: string[]): void {",
			"    function reset(into: TallyInterface): void { into.count = 0; }",
			"    const made = { count: 1, log: [] };",
			"    reset(made);",
			"    use([names, made, into, reset]);",
			"}",
		}, []string{"into.count"}, []string{"into.count"}},
		{"an element found inside a filter callback", "exclusions", "TallyInterface[]", []string{
			"export function withoutExcluded(sentences: string[], exclusions: TallyInterface[]): string[] {",
			"    return sentences.filter(function(sentence) {",
			"        const exclusion = exclusions.find((entry) => sentence.includes(entry.log[0] ?? ''));",
			"        if(exclusion === undefined) return true;",
			"        exclusion.count++;",
			"        return false;",
			"    });",
			"}",
		}, []string{"exclusion.count"}, nil},
		{"a nested worker draining the parameter's elements", "state", "{ tallies: TallyInterface[] }", []string{
			"export async function runAll(state: { tallies: TallyInterface[] }, execute: () => Promise<number>): Promise<void> {",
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

			unmarked := correctnessNoCallerDataMutationSource(
				append([]string{"interface TallyInterface { count: number; log: string[] }"}, testCase.lines...)...,
			)
			// The outer function's parameter is the first one written so.
			written := testCase.parameter + ": " + testCase.annotation
			if !strings.Contains(unmarked, written) {
				test.Fatalf("the fixture declares no %q", written)
			}
			marked := strings.Replace(unmarked, written,
				testCase.parameter+": MutatedType<"+testCase.annotation+">", 1)
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRunMarked(test, unmarked),
				testCase.want...,
			)
			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRunMarked(test, marked),
				testCase.markedWant...,
			)
		})
	}
}

// correctnessNoCallerDataMutationSettling is a function for each write, all of which are handed a list of entries and
// start alike.
func correctnessNoCallerDataMutationSettling(start string, writes ...string) []string {
	functions := make([]string, len(writes))
	for index, write := range writes {
		functions[index] = "export function settle" + strconv.Itoa(index) + "(entries: EntryInterface[]) { " +
			start + " " + write + " }"
	}
	return functions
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

			// A parameter has one finding, so each write stands in a function of its own.
			result := correctnessNoCallerDataMutationRun(test, correctnessNoCallerDataMutationSource(
				correctnessNoCallerDataMutationSettling(
					"const queue: EntryInterface[] = "+expression+"; const alias = queue;",
					"for(const entry of alias) entry.position++;",
					"alias[0]!.status = 'done';",
					"alias.find(entry => true)!.position += 1;",
					"alias.at(-1)!.status = 'done';",
				)...,
			))
			correctnessNoCallerDataMutationExpect(
				test,
				result,
				"entry.position",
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
				return correctnessNoCallerDataMutationSource(correctnessNoCallerDataMutationSettling(
					"const queue = "+source+";",
					"for(const entry of queue) entry.status = 'done';",
					"queue[0]!.position++;",
					"queue.find(entry => true)!.status = 'done';",
					"queue.at(0)!.position++;",
				)...)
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
			"direct selection, by what it holds",
			"entries.find(entry => true)!.status = 'done';",
			[]string{"entries.find(entry => true)!.status"},
		},
		{"direct selection, by its place", "entries.at(0)!.position++;", []string{"entries.at(0)!.position"}},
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
			"reassigned parameter through a cast",
			"(entries as unknown) = entries.map(entry => ({ ...entry })); entries.slice()[0]!.status = 'done';",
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
	correctnessNoCallerDataMutationExpect(test, result, "batch.itemsShelved")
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
			"export function touch(entries: number[][], others: number[][]) { entries.slice().at(0)!.push(1); others.find(entry => true)!.push(2); }",
			[]string{"entries.slice().at(0)!.push", "others.find(entry => true)!.push"},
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
			"interface State { entries: EntryInterface[] } export function touch(state: ProcessStateType<State>) { const queue = state.entries.slice(); queue[0]!.position++; }",
			nil,
		},
		{
			"out parameter",
			"export class Job {\n run(state: MutatedType<{ entries: EntryInterface[] }>) { const queue = state.entries.filter(entry => true); for(const entry of queue) entry.position++; } }",
			nil,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			correctnessNoCallerDataMutationExpect(
				test,
				correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationSource(testCase.source)),
				testCase.want...,
			)
			if len(testCase.want) == 0 {
				// Plant a caller-owned element write beside the silent fixture.
				planted := correctnessNoCallerDataMutationSource(testCase.source,
					"export function plant(entries: EntryInterface[]) { entries.slice()[0]!.status = 'done'; }")
				correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRunMarked(test, planted),
					"entries.slice()[0]!.status")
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
			[]string{"batch.itemsShelved"},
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
			"initialized pop while, popped through a cast",
			"const queue = state.batches.slice(); let batch = queue.pop(); while(batch !== undefined) { batch.finished = true; (batch as unknown) = queue.pop(); }",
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
			"reassigned fresh element through a cast",
			"const queue = state.batches.slice(); let batch = queue.shift(); (batch as unknown) = { itemsShelved: 0, finished: false }; batch!.finished = true;",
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
// live beside its entities: a column decorator marked as installing an accessor, an overloaded one marked on its
// first declaration, a relation decorator and a label decorator that install nothing, and one carrying the
// `@installsAccessor` tag the marker replaced, which is read nowhere.
const correctnessNoCallerDataMutationColumnsFile = "/repository/source/Columns.ts"

var correctnessNoCallerDataMutationColumns = strings.Join([]string{
	"import type { InstallsAccessorType } from './Markers';",
	"// Registers a column. Every column gets a setter that records it as changed.",
	"export function Column(kind: string): InstallsAccessorType<PropertyDecorator> {",
	"    return () => kind;",
	"}",
	"// Registers the key. The key column gets a setter as every column does.",
	"export function PrimaryColumn(strategy: 'uuid'): InstallsAccessorType<PropertyDecorator>;",
	"export function PrimaryColumn(strategy: 'serial', size: number): PropertyDecorator;",
	"export function PrimaryColumn(strategy: string): PropertyDecorator {",
	"    return () => strategy;",
	"}",
	"/** Registers a column. @installsAccessor every column gets a setter that records it as changed */",
	"export function TaggedColumn(): PropertyDecorator {",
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
	"import { Column, Column as Field, Label, PrimaryColumn, Relation, TaggedColumn, Tracked } from './Columns';",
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
	"    @TaggedColumn() archived!: boolean;",
	"    @Tracked tracked!: string;",
	"    plain!: string;",
	"}",
	"",
}, "\n")

func correctnessNoCallerDataMutationRunEntity(test *testing.T, lines ...string) rule_testing.Result {
	test.Helper()
	source := "import { Order } from './Order';\n" + strings.Join(lines, "\n") + "\n"
	return rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, contractMarkerProgram(map[string]string{
		correctnessNoCallerDataMutationFile:        source,
		correctnessNoCallerDataMutationColumnsFile: correctnessNoCallerDataMutationColumns,
		"/repository/source/Order.ts":              correctnessNoCallerDataMutationEntity,
	}), correctnessNoCallerDataMutationFile)
}

// The positive baseline: a property whose decorators install nothing is the caller's data, so a write to it
// reports: one decorated by a label, a relation with no accessor, one decorated by a decorator bound to a
// variable, which is not read, and one with no decorator at all.
func TestCorrectnessNoCallerDataMutationReportsAPropertyNoDecoratorInstallsAnAccessorOn(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order, second: Order, third: Order, last: Order): Order {",
		"    order.label = 'settled';",
		"    second.customer = { name: 'Ada' };",
		"    third.tracked = 'yes';",
		"    last.plain = 'yes';",
		"    return order;",
		"}",
	)
	correctnessNoCallerDataMutationExpect(test, result, "order.label", "second.customer", "third.tracked", "last.plain")
}

// An assignment (any operator) or an update of a property a marked decorator decorates is declined, as a
// write through a declared setter is: a call of the decorator or a reference to it, through an import alias,
// among other decorators, on an overloaded function marked once, and by a literal key. Each is counted under
// a note naming the decorator.
func TestCorrectnessNoCallerDataMutationDeclinesAPropertyWrittenThroughAnInstalledAccessor(test *testing.T) {
	test.Parallel()

	result := correctnessNoCallerDataMutationRunEntity(test,
		"export function settle(order: Order): Order {",
		"    order.id = 'order-1';",
		"    order.status = 'settled';",
		"    order.attempts += 1;",
		"    order.attempts++;",
		"    order.note = 'paid';",
		"    order.title = 'Order';",
		"    order['status'] = 'closed';",
		"    return order;",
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
		"export function settle(order: Order, second: Order, third: Order): Order {",
		"    order.meta.reason = 'paid';",
		"    second.tags.push('paid');",
		"    delete (third as { status?: string }).status;",
		"    delete third.meta;",
		"    return order;",
		"}",
	)
	correctnessNoCallerDataMutationExpect(test, result, "order.meta.reason", "second.tags.push", "third.meta")
}

// An `@installsAccessor` tag, reason and all, declines nothing: the write to the property its decorator
// decorates reports, and the tag is reported where it is written, among the marked decorators that are not
// (#6bjfem3).
func TestCorrectnessNoCallerDataMutationReportsAnInstallsAccessorTag(test *testing.T) {
	test.Parallel()

	written := correctnessNoCallerDataMutationRunEntity(test,
		"export function archive(order: Order): Order {",
		"    order.archived = true;",
		"    return order;",
		"}",
	)
	correctnessNoCallerDataMutationExpect(test, written, "order.archived")

	columns := contractMarkerProgram(map[string]string{
		correctnessNoCallerDataMutationColumnsFile: correctnessNoCallerDataMutationColumns,
	})
	declared := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, columns,
		correctnessNoCallerDataMutationColumnsFile)
	correctnessNoCallerDataMutationExpect(test, declared, "@installsAccessor")
}
