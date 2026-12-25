package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// correctnessNoCallerDataMutationMarkerRow is a subject's imports and lines, after the rule's prelude, and the written
// text each finding covers in source order.
type correctnessNoCallerDataMutationMarkerRow struct {
	name    string
	imports string
	lines   []string
	want    []string
}

// correctnessNoCallerDataMutationRunMarkerRows runs each row as the subject beside the marker files and extra, holding
// it to the findings it names.
func correctnessNoCallerDataMutationRunMarkerRows(
	test *testing.T,
	extra map[string]string,
	rows []correctnessNoCallerDataMutationMarkerRow,
) {
	test.Helper()
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				correctnessNoCallerDataMutationFile: row.imports + "\n" +
					correctnessNoCallerDataMutationSource(row.lines...),
				correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
			}
			for name, source := range extra {
				files[name] = source
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, contractMarkerProgram(files),
				correctnessNoCallerDataMutationFile)
			correctnessNoCallerDataMutationExpect(test, result, row.want...)
		})
	}
}

// A parameter annotated MutatedType is an out-parameter by contract, as `@mutates` names one: read from the annotation
// as written, through a renamed import, a namespace import, a re-export and one non-generic alias, in the function
// itself and in every method overriding or implementing a marked one. A name declared in another shape, a generic
// alias wrapping the marker and a union holding it are no marker, so the write reports, as it does through an
// unmarked parameter and through the marked function's other parameter. A `@mutates` tag beside a marker exempts
// nothing and is reported, while the marker still exempts its own parameter (#6bjfem3).
func TestCorrectnessNoCallerDataMutationReadsTheMutatedMarker(test *testing.T) {
	test.Parallel()

	contract := strings.Join([]string{
		"import type { MutatedType } from './Markers';",
		"export interface RecordInterface { status: string; list: number[] }",
		"export abstract class JobBase { abstract run(entity: MutatedType<RecordInterface>, other: RecordInterface): void; }",
		"export interface ProcessorInterface { process(record: MutatedType<RecordInterface>): void; }",
		"",
	}, "\n")
	correctnessNoCallerDataMutationRunMarkerRows(test, map[string]string{"/repository/source/Contract.ts": contract},
		[]correctnessNoCallerDataMutationMarkerRow{
			{"an unmarked parameter, the baseline", "",
				[]string{"export function fill(into: number[]): void { into.push(1); }"},
				[]string{"into.push"}},
			{"the marker", "import type { MutatedType } from './Markers';",
				[]string{"export function fill(into: MutatedType<number[]>): void { into.push(1); into[0] = 2; }"},
				nil},
			{"a renamed import", "import type { MutatedType as OutType } from './Markers';",
				[]string{"export function fill(into: OutType<number[]>): void { into.push(1); }"},
				nil},
			{"a namespace import", "import type * as Markers from './Markers';",
				[]string{"export function fill(into: Markers.MutatedType<number[]>): void { into.push(1); }"},
				nil},
			{"a re-export", "import type { MutatedType } from './Reexport';",
				[]string{"export function fill(into: MutatedType<number[]>): void { into.push(1); }"},
				nil},
			{"one non-generic alias", "import type { MutatedType } from './Markers';",
				[]string{
					"type BufferType = MutatedType<number[]>;",
					"export function fill(into: BufferType): void { into.push(1); }",
				},
				nil},
			{"a destructured parameter", "import type { MutatedType } from './Markers';",
				[]string{
					"interface TallyInterface { counts: number[] }",
					"export function fill({ counts }: MutatedType<TallyInterface>): void { counts.push(1); }",
				},
				nil},
			{"an override of a marked abstract method, and an implementation of a marked interface method",
				"import { JobBase } from './Contract';\nimport type { ProcessorInterface, RecordInterface } from './Contract';",
				[]string{
					"export class SendJob extends JobBase {",
					"    run(record: RecordInterface, other: RecordInterface): void { record.status = 'sent'; other.status = 'x'; }",
					"}",
					"export class Processor implements ProcessorInterface {",
					"    process(record: RecordInterface): void { record.list.push(1); }",
					"}",
				},
				[]string{"other.status"}},
			{"the marked function's other parameter", "import type { MutatedType } from './Markers';",
				[]string{
					"export function add(into: MutatedType<number[]>, from: number[]): void {",
					"    into.push(1); from.push(1);",
					"}",
				},
				[]string{"from.push"}},
			{"a same-named alias that is no identity", "import type { MutatedType } from './NotIdentity';",
				[]string{"export function fill(into: MutatedType<number[]>): void { into.push(1); }"},
				[]string{"into.push"}},
			{"a same-named identity with a constraint", "import type { MutatedType } from './Constrained';",
				[]string{"export function fill(into: MutatedType<number[]>): void { into.push(1); }"},
				[]string{"into.push"}},
			{"a same-named identity with a default", "import type { MutatedType } from './Defaulted';",
				[]string{"export function fill(into: MutatedType<number[]>): void { into.push(1); }"},
				[]string{"into.push"}},
			{"a generic alias wrapping the marker", "import type { LocalMutatedType } from './Wrapper';",
				[]string{"export function fill(into: LocalMutatedType<number[]>): void { into.push(1); }"},
				[]string{"into.push"}},
			{"a union holding the marker", "import type { MutatedType } from './Markers';",
				[]string{
					"export function fill(into: MutatedType<number[]> | undefined): void {",
					"    if (into) { into.push(1); }",
					"}",
				},
				[]string{"into.push"}},
			{"the tag beside the marker", "import type { MutatedType } from './Markers';",
				[]string{
					"/** @mutates from the caller hands its running total to be added to */",
					"export function add(into: MutatedType<number[]>, from: number[]): void { into.push(1); from.push(1); }",
				},
				[]string{"@mutates", "from.push"}},
		})
}

// A parameter annotated ProcessStateType is process state, as a type tagged `@processState` is: read from the
// annotation as written, through a renamed import, a namespace import, a re-export, and one non-generic alias whose
// body is the marker, the form a hub's type is declared once in. A name declared in another shape, a generic alias
// wrapping the marker, an unmarked parameter of the same type and a name destructured from a marked parameter report.
// A type tagged `@processState` beside a marked parameter exempts nothing and is reported, while the marker still
// exempts its own (#6bjfem3).
func TestCorrectnessNoCallerDataMutationReadsTheProcessStateMarker(test *testing.T) {
	test.Parallel()

	correctnessNoCallerDataMutationRunMarkerRows(test, nil, []correctnessNoCallerDataMutationMarkerRow{
		{"an unmarked parameter, the baseline", "",
			[]string{"export function watch(hub: HubInterface): void { hub.seen.add('a'); hub.debounceTimer = 1; }"},
			[]string{"hub.seen.add", "hub.debounceTimer"}},
		{"the marker", "import type { ProcessStateType } from './Markers';",
			[]string{
				"export function watch(hub: ProcessStateType<HubInterface>): void {",
				"    hub.seen.add('a'); hub.debounceTimer = 1;",
				"}",
			},
			nil},
		// The marker is on the parameter's type whether the parameter is optional or not, where the tag read the
		// checker's type, which adds `undefined` and loses the alias.
		{"an optional parameter", "import type { ProcessStateType } from './Markers';",
			[]string{
				"export function watch(hub?: ProcessStateType<HubInterface>): void {",
				"    if (hub) { hub.debounceTimer = 1; }",
				"}",
			},
			nil},
		{"a renamed import", "import type { ProcessStateType as SharedType } from './Markers';",
			[]string{"export function watch(hub: SharedType<HubInterface>): void { hub.debounceTimer = 1; }"},
			nil},
		{"a namespace import", "import type * as Markers from './Markers';",
			[]string{
				"export function watch(hub: Markers.ProcessStateType<HubInterface>): void {",
				"    hub.debounceTimer = 1;",
				"}",
			},
			nil},
		{"a re-export", "import type { ProcessStateType } from './Reexport';",
			[]string{"export function watch(hub: ProcessStateType<HubInterface>): void { hub.debounceTimer = 1; }"},
			nil},
		{"one non-generic alias, the hub's type declared once", "import type { ProcessStateType } from './Markers';",
			[]string{
				"type LiveHubType = ProcessStateType<HubInterface>;",
				"export function watch(hub: LiveHubType): void { hub.seen.add('a'); }",
				"export function settle(hub: LiveHubType): void { hub.debounceTimer = null; }",
			},
			nil},
		{"the same type unmarked beside a marked parameter", "import type { ProcessStateType } from './Markers';",
			[]string{
				"export function watch(hub: ProcessStateType<HubInterface>): void { hub.debounceTimer = 1; }",
				"export function settle(hub: HubInterface): void { hub.debounceTimer = null; }",
			},
			[]string{"hub.debounceTimer"}},
		{"a name destructured from a marked parameter", "import type { ProcessStateType } from './Markers';",
			[]string{"export function watch({ seen }: ProcessStateType<HubInterface>): void { seen.add('a'); }"},
			[]string{"seen.add"}},
		{"a same-named alias that is no identity", "import type { ProcessStateType } from './NotIdentity';",
			[]string{"export function watch(hub: ProcessStateType<HubInterface>): void { hub.debounceTimer = 1; }"},
			[]string{"hub.debounceTimer"}},
		{"a generic alias wrapping the marker", "import type { LocalProcessStateType } from './Wrapper';",
			[]string{
				"export function watch(hub: LocalProcessStateType<HubInterface>): void {",
				"    hub.debounceTimer = 1;",
				"}",
			},
			[]string{"hub.debounceTimer"}},
		{"the tag beside the marker", "import type { ProcessStateType } from './Markers';",
			[]string{
				"/** @processState the feed's one connection table */",
				"interface FeedHubInterface { count: number }",
				"export function feed(hub: FeedHubInterface): void { hub.count = 1; }",
				"export function watch(hub: ProcessStateType<HubInterface>): void { hub.debounceTimer = 1; }",
			},
			[]string{"@processState", "hub.count"}},
	})
}

// correctnessNoCallerDataMutationMarkedColumns declares column decorators whose return type says they install an
// accessor, each way the marker can be reached, beside the shapes that are no marker and one carrying the tag the
// marker replaced, which is read nowhere.
var correctnessNoCallerDataMutationMarkedColumns = strings.Join([]string{
	"import type { InstallsAccessorType } from './Markers';",
	"import type { InstallsAccessorType as AccessorType } from './Markers';",
	"import type * as Markers from './Markers';",
	"import type { InstallsAccessorType as ReexportedType } from './Reexport';",
	"import type { InstallsAccessorType as NotIdentityType } from './NotIdentity';",
	"import type { LocalInstallsAccessorType } from './Wrapper';",
	"type ColumnDecoratorType = InstallsAccessorType<PropertyDecorator>;",
	"export function Column(type: string): InstallsAccessorType<PropertyDecorator> { return () => type; }",
	"export function RenamedColumn(type: string): AccessorType<PropertyDecorator> { return () => type; }",
	"export function QualifiedColumn(type: string): Markers.InstallsAccessorType<PropertyDecorator> { return () => type; }",
	"export function ReexportedColumn(type: string): ReexportedType<PropertyDecorator> { return () => type; }",
	"export function AliasedColumn(type: string): ColumnDecoratorType { return () => type; }",
	"export function NotIdentityColumn(type: string): NotIdentityType<PropertyDecorator> { return () => type; }",
	"export function WrappedColumn(type: string): LocalInstallsAccessorType<PropertyDecorator> { return () => type; }",
	"export function Label(text: string): PropertyDecorator { return () => text; }",
	"/** @installsAccessor every column gets a setter that records it as changed */",
	"export function TaggedColumn(type: string): PropertyDecorator { return () => type; }",
	"",
}, "\n")

// correctnessNoCallerDataMutationMarkedEntity is an entity with one field per decorator.
var correctnessNoCallerDataMutationMarkedEntity = strings.Join([]string{
	"import {",
	"    AliasedColumn, Column, Label, NotIdentityColumn, QualifiedColumn, ReexportedColumn, RenamedColumn,",
	"    TaggedColumn, WrappedColumn,",
	"} from './MarkedColumns';",
	"export class Invoice {",
	"    @Column('text') status!: string;",
	"    @RenamedColumn('text') note!: string;",
	"    @QualifiedColumn('text') title!: string;",
	"    @ReexportedColumn('text') owner!: string;",
	"    @AliasedColumn('text') region!: string;",
	"    @TaggedColumn('text') currency!: string;",
	"    @NotIdentityColumn('text') memo!: string;",
	"    @WrappedColumn('text') reference!: string;",
	"    @Label('shown') label!: string;",
	"}",
	"",
}, "\n")

// A write to a property whose decorator's return type is marked InstallsAccessorType is declined: the marker read
// from the decorator's return type as written, through a renamed import, a namespace import, a re-export and one
// non-generic alias. A decorator whose return type names the marker in another shape or through a generic wrapper, an
// unmarked one, and one tagged `@installsAccessor` the way the marker replaced, leave the write reported (#6bjfem3).
func TestCorrectnessNoCallerDataMutationReadsTheInstallsAccessorMarker(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, contractMarkerProgram(map[string]string{
		correctnessNoCallerDataMutationFile: strings.Join([]string{
			"import { Invoice } from './Invoice';",
			"export function settle(invoice: Invoice): Invoice {",
			"    invoice.status = 'settled';",
			"    invoice.note = 'paid';",
			"    invoice.title = 'Invoice';",
			"    invoice.owner = 'Ada';",
			"    invoice.region = 'north';",
			"    invoice.currency = 'usd';",
			"    invoice.memo = 'x';",
			"    invoice.reference = 'x';",
			"    invoice.label = 'x';",
			"    return invoice;",
			"}",
			"",
		}, "\n"),
		"/repository/source/MarkedColumns.ts": correctnessNoCallerDataMutationMarkedColumns,
		"/repository/source/Invoice.ts":       correctnessNoCallerDataMutationMarkedEntity,
	}), correctnessNoCallerDataMutationFile)
	correctnessNoCallerDataMutationExpect(test, result,
		"invoice.currency", "invoice.memo", "invoice.reference", "invoice.label")
	notes := 0
	for note, count := range result.Notes {
		if strings.Contains(note, "Column in ") {
			notes += count
		}
	}
	if notes != 5 {
		test.Errorf("want 5 writes counted under their decorator, got notes %v", result.Notes)
	}
}

// The note a marked parameter's exemption is counted under names the parameter as its contract does, by the name alone:
// not its type or default, and no comment beside it, which a rule on shapes has no key for.
func TestCorrectnessNoCallerDataMutationNamesAContractsParameterAlone(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, contractMarkerProgram(map[string]string{
		"/repository/source/Contract.ts": strings.Join([]string{
			"import type { MutatedType } from './Markers';",
			"export interface JobInterface { status: string; label: string }",
			"export abstract class JobBase {",
			"    run(/* which */ { status, /* its label */ label = `job-${status}` }: MutatedType<JobInterface>): void {}",
			"    // Ran by the night's queue.",
			"}",
			"",
		}, "\n"),
		correctnessNoCallerDataMutationFile: strings.Join([]string{
			"import { JobBase, type JobInterface } from './Contract';",
			"export class Job extends JobBase {",
			"    override run(job: JobInterface): void { job.status = 'done'; }",
			"}",
			"",
		}, "\n"),
	}), correctnessNoCallerDataMutationFile)
	want := "JobBase.run({ status , label = `job-${ status }` }) in "
	named := 0
	for note, count := range result.Notes {
		if strings.Contains(note, want) {
			named += count
		}
	}
	if named != 1 {
		test.Errorf("want one write counted under %q, got notes %v", want, result.Notes)
	}
}
