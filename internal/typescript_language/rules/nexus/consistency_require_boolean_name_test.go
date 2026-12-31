package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// booleanNameFixture is the program every row runs in: lib's DOM, a library whose options, handler and attribute
// types declare booleans of their own spelling, and an External interface's file.
func booleanNameFixture(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"jsx": "preserve", "types": [] }, "include": ["**/*.ts", "**/*.tsx"] }`,
		"node_modules/client-kit/index.d.ts": `export interface ClientOptionsInterface {
    url: string;
    keepalive?: boolean;
}
export declare function createClient(options: ClientOptionsInterface): void;
export interface HandlerInterface {
    enabled: boolean;
}
export interface ButtonAttributesInterface {
    disabled?: boolean;
    autoFocus?: boolean;
}
`,
		// A dialog library's own properties, which name their state plainly and report its changes.
		"node_modules/dialog-kit/index.d.ts": `export interface DialogKitProperties {
    open?: boolean;
    onOpenChange?(open: boolean): void;
}
export interface DialogKitHandlersInterface {
    onOpenChange?(open: boolean): void;
}
`,
		// Stand-ins for Next's config type, better-sqlite3's constructor options and Node's overloaded https.get, the
		// shapes whose keys a package decides (#986p9jm).
		"node_modules/config-kit/index.d.ts": `export interface BuildConfigInterface {
    output?: string;
    typescript?: { ignoreBuildErrors?: boolean };
    experimental?: { minify?: { server?: boolean } };
    images?: { remotePatterns?: { secure?: boolean }[] };
}
export interface DatabaseOptionsInterface {
    readonly?: boolean;
    fileMustExist?: boolean;
}
declare class Database {
    constructor(path: string, options?: DatabaseOptionsInterface);
}
export default Database;
export interface RequestOptionsInterface {
    rejectUnauthorized?: boolean;
    timeout?: number;
}
export declare function get(options: RequestOptionsInterface, callback?: () => void): void;
export declare function get(url: string, options: RequestOptionsInterface, callback?: () => void): void;
`,
	}
}

// booleanNameDependencyShapes is those three shapes, a nested config under `satisfies`, a constructor's
// options and an overloaded call's, written against the package named, which the fixture declares or doesn't.
func booleanNameDependencyShapes(packageName string) string {
	return `// @ts-ignore the package may be missing, which is the row's point
import Database, { get, type BuildConfigInterface } from '` + packageName + `';
const spread = { output: 'standalone' };
export default {
    ...spread,
    typescript: { ignoreBuildErrors: true },
    experimental: { minify: { server: false } },
    images: { remotePatterns: [{ secure: true }] },
} satisfies BuildConfigInterface;
export const database = new Database('usage.db', { readonly: true, fileMustExist: true });
get('https://example.com', { rejectUnauthorized: true, timeout: 1 }, function() {});
`
}

// expectBooleanNameReports runs the rule on one file of the fixture and asserts its findings, each as its message id
// and the text of its range, through ExpectFindings or ExpectClean so every row is a case the documentation can show.
func expectBooleanNameReports(test *testing.T, subjectFileName string, source string, want []string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyRequireBooleanName,
		booleanNameFixture(subjectFileName, source),
		subjectFileName,
	)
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

// booleanNameCase is one row: a file's name, its source, and the findings it gives.
type booleanNameCase struct {
	name     string
	fileName string
	source   string
	want     []string
}

// runBooleanNameCases runs each row as its own parallel subtest.
func runBooleanNameCases(test *testing.T, cases []booleanNameCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fileName := row.fileName
			if fileName == "" {
				fileName = "subject.ts"
			}
			expectBooleanNameReports(test, fileName, row.source, row.want)
		})
	}
}

// A boolean that describes state, wherever it is declared, opens with is, has or can as a whole word.
func TestConsistencyRequireBooleanNameReportsStateThatIsNoQuestion(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "a property typed by its initializer, static or not",
			source: `export class Gate { open = true; static closed = false; }`,
			want:   []string{"stateQuestion open", "stateQuestion closed"},
		},
		{
			name:   "an interface member, optional or nullable",
			source: `export interface PanelStateInterface { open: boolean; visible?: boolean; empty: boolean | null }`,
			want:   []string{"stateQuestion open", "stateQuestion visible", "stateQuestion empty"},
		},
		{
			name:   "a class's property, private field and getter",
			source: `export class Batch { ready = false; #committed = false; get empty(): boolean { return this.#committed; } }`,
			want:   []string{"stateQuestion ready", "stateQuestion #committed", "stateQuestion empty"},
		},
		{
			name:   "a class's property assigned in its constructor",
			source: `export class Batch { readonly sealed: boolean; constructor(count: number) { this.sealed = count > 0; } }`,
			want:   []string{"stateQuestion sealed"},
		},
		{
			name:   "a constructor's parameter property",
			source: `export class Batch { constructor(private readonly sealed: boolean) {} }`,
			want:   []string{"stateQuestion sealed"},
		},
		{
			name:   "a key of an untyped literal, quoted or not",
			source: `export const page = { truncated: true, 'complete': false, count: 1 };`,
			want:   []string{"stateQuestion truncated", "stateQuestion 'complete'"},
		},
		{
			name:   "is, has and can only as whole words",
			source: `export interface FlagsInterface { isolated: boolean; hashed: boolean; cancel: boolean }`,
			want:   []string{"stateQuestion isolated", "stateQuestion hashed", "stateQuestion cancel"},
		},
		{
			name: "allows, owns and requires only as whole words with another after them",
			source: `export interface PostStateInterface {
    allows: boolean; owned: boolean; required: boolean; ownership: boolean }
export class Attachment { requires = false; }`,
			want: []string{
				"stateQuestion allows", "stateQuestion owned", "stateQuestion required", "stateQuestion ownership",
				"stateQuestion requires",
			},
		},
		{
			name: "changes as the things and not the verb",
			source: `export interface DraftStateInterface {
    changes: boolean; changesPending: boolean; changesNotSaved: boolean; changesOnly: boolean; changesSinceSave: boolean;
    changesSaved: boolean; changed: boolean; exchangesKeys: boolean }`,
			want: []string{
				"stateQuestion changes", "stateQuestion changesPending", "stateQuestion changesNotSaved",
				"stateQuestion changesOnly", "stateQuestion changesSinceSave", "stateQuestion changesSaved",
				"stateQuestion changed", "stateQuestion exchangesKeys",
			},
		},
		{
			name:     "a test's untyped payload",
			fileName: "Verifier.test.ts",
			source:   `export const cases = [{ input: 'a', valid: true }];`,
			want:     []string{"stateQuestion valid"},
		},
		{
			name:   "a flag with no companion field is no envelope",
			source: `export interface LookupInterface { success: boolean; count: number }`,
			want:   []string{"stateQuestion success"},
		},
		{
			name:   "an alias naming a bag's type makes no member an option",
			source: `export interface PanelStateInterface { open: boolean; isShown: boolean } export type PanelOptionsType = PanelStateInterface;`,
			want:   []string{"stateQuestion open"},
		},
		{
			name: "Options or Settings mid-name makes no bag",
			source: `export interface SettingsPanelStateInterface { open: boolean }
export interface OptionsMenuInterface { visible: boolean }`,
			want: []string{"stateQuestion open", "stateQuestion visible"},
		},
	})
}

// A state's name that is a question, and a name that is no boolean, a function or a read, give nothing.
func TestConsistencyRequireBooleanNameLeavesQuestionsAndOtherNames(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "is, has and can",
			source: `export class Panel { isOpen = true; } export interface ListInterface { hasItems: boolean; canEdit?: boolean; is_shown: boolean }`,
			want:   []string{},
		},
		{
			name: "allows, owns and requires, with what they are said of",
			source: `export interface PostInterface {
    allowsVotes: boolean; requiresMembership?: boolean; allows_replies: boolean }
export class Attachment { ownsFile = true; get requiresReview(): boolean { return this.ownsFile; } }
export const model = { requiresMembership: true };`,
			want: []string{},
		},
		{
			name: "changes, with what it changes",
			source: `export interface RouteInterface {
    changesCurrentIdentity: boolean; changesOwner?: boolean; changes_price: boolean }
export class Action { changesSession = true; }
export const route = { changesCurrentIdentity: true };`,
			want: []string{},
		},
		{
			name: "a boolean variable may be plain, local or at the top, bound or assigned later",
			source: `export const loading = true;
export let done = false;
export function scan(values: number[], row: { a: boolean }, pair: [boolean]): boolean {
    let found;
    found = values.length > 0;
    const { a: ready } = row;
    const [open] = pair;
    return found && ready && open;
}`,
			want: []string{},
		},
		{
			name: "a refused word on a variable that is no boolean",
			source: `export function scan(values: number[]): string {
    const shouldLabel = 'yes';
    let wasCount;
    wasCount = values.length;
    let didMix;
    didMix = values.length > 0;
    didMix = 'none';
    return shouldLabel + String(wasCount) + String(didMix);
}`,
			want: []string{},
		},
		{
			name:   "names of other types",
			source: `export const mode = { loading: 'yes' }; export interface ModeInterface { open: boolean | string; done: () => boolean }`,
			want:   []string{},
		},
		{
			name:   "functions and methods are predicates",
			source: `export function empty(): boolean { return true; } export class Box { full(): boolean { return false; } } export interface ProbeInterface { ready(): boolean }`,
			want:   []string{},
		},
		{
			name:   "a read and a write of a member",
			source: `export function toggle(element: HTMLButtonElement): boolean { element.disabled = true; return element.hidden; }`,
			want:   []string{},
		},
		{
			name:   "a destructured member takes the member's name",
			source: `export function read(row: { done: boolean }): boolean { const { done } = row; return done; }`,
			want:   []string{},
		},
	})
}

// A member of a bag named ...Options or ...Settings, or of a parameter's inline type, names its behavior plainly.
func TestConsistencyRequireBooleanNameReportsOptionsAskedAsQuestions(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "a member of an Options interface",
			source: `export interface CopyOptionsInterface { isRecursive: boolean; overwrite: boolean }`,
			want:   []string{"optionPlain isRecursive"},
		},
		{
			name:   "a member of a Settings type and a Settings class",
			source: `export type PoolSettingsType = { canRetry?: boolean }; export class CacheSettings { hasCache = true; }`,
			want:   []string{"optionPlain canRetry", "optionPlain hasCache"},
		},
		{
			name: "an option that says what it allows, owns or requires rather than naming the behavior",
			source: `export interface FieldOptionsInterface {
    allowsEmpty: boolean; requiresReview: boolean; allowZero: boolean; requires: boolean }
export class PoolSettings { ownsSocket = true; }`,
			want: []string{"optionPlain allowsEmpty", "optionPlain requiresReview", "optionPlain ownsSocket"},
		},
		{
			name:   "a member of a parameter's inline type",
			source: `export function copy(source: string, options: { isForce: boolean; deep: boolean }): string { return source; }`,
			want:   []string{"optionPlain isForce"},
		},
		{
			name:   "a member of a type literal in a bag's member",
			source: `export interface RequestOptionsInterface { retry: { hasJitter: boolean } }`,
			want:   []string{"optionPlain hasJitter"},
		},
		{
			name:   "a parameter's inline type in a method signature",
			source: `export interface RunnerInterface { run(options: { isDetached: boolean }): void }`,
			want:   []string{"optionPlain isDetached"},
		},
		{
			name:   "a function in a .ts file is no component",
			source: `export function Button(properties: { isLoading: boolean }): null { return null; }`,
			want:   []string{"optionPlain isLoading"},
		},
		{
			name:     "a function with two parameters is no component",
			fileName: "Button.tsx",
			source:   `export function Button(properties: { isLoading: boolean }, other: number): null { return null; }`,
			want:     []string{"optionPlain isLoading"},
		},
	})
}

// An option named plainly, and a component's inline properties, which are no option bag, give nothing.
func TestConsistencyRequireBooleanNameLeavesPlainOptions(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "plain members of bags",
			source: `export interface CopyOptionsInterface { recursive: boolean } export type PoolSettingsType = { jitter?: boolean };`,
			want:   []string{},
		},
		{
			name:   "a plain member of a parameter's inline type",
			source: `export function copy(options: { overwrite: boolean }): boolean { return options.overwrite; }`,
			want:   []string{},
		},
		{
			name:   "an option about changes, the things or the verb",
			source: `export interface ReportOptionsInterface { changesSummary: boolean; changesOnly: boolean; changesOwner: boolean }`,
			want:   []string{},
		},
		{
			name:     "a component's inline properties are no option bag",
			fileName: "Button.tsx",
			source:   `export function Button(properties: { isLoading: boolean }): null { return null; }`,
			want:     []string{},
		},
	})
}

// A component's boolean property with a change handler of its own beside it is state, so it asks, and the message names
// the handler (#5j9ataw).
func TestConsistencyRequireBooleanNameReportsAComponentsStateWithAChangeHandler(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:     "a handler in the same interface",
			fileName: "Panel.tsx",
			source: `export interface PanelPropertiesInterface { open: boolean; onOpenChange(open: boolean): void }
export function Panel(properties: PanelPropertiesInterface): null { return null; }`,
			want: []string{"changeHandler open"},
		},
		{
			name:     "a handler taking a boolean among others, or a setter's update",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties {
    checked?: boolean;
    onCheckedChange?: (checked: boolean | 'Indeterminate') => void;
    visible?: boolean;
    onVisibleChange?: (update: boolean | ((previous: boolean) => boolean)) => void;
}
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{"changeHandler checked", "changeHandler visible"},
		},
		{
			name:     "a handler that takes nothing, unknown or any",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties {
    open: boolean;
    onOpenChange: () => void;
    pinned: boolean;
    onPinnedChange: (value: unknown) => void;
    muted: boolean;
    // eslint-disable-next-line
    onMutedChange: (value: any) => void;
}
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{"changeHandler open", "changeHandler pinned", "changeHandler muted"},
		},
		{
			name:     "a handler inherited from an interface it extends",
			fileName: "Panel.tsx",
			source: `interface DismissablePropertiesInterface { onOpenChange?(open: boolean): void }
export interface PanelPropertiesInterface extends DismissablePropertiesInterface { open: boolean }
export function Panel(properties: PanelPropertiesInterface): null { return null; }`,
			want: []string{"changeHandler open"},
		},
		{
			name:     "a handler a library's type brings",
			fileName: "Panel.tsx",
			source: `import type { DialogKitHandlersInterface } from 'dialog-kit';
export type PanelProperties = DialogKitHandlersInterface & { open?: boolean };
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{"changeHandler open"},
		},
		{
			name:     "an inline type",
			fileName: "Panel.tsx",
			source: `type HandlerType = (open: boolean) => void;
export const Panel = (properties: { open: boolean; onOpenChange: HandlerType }): null => null;`,
			want: []string{"changeHandler open"},
		},
		{
			name:     "a type a component takes through an Omit, whatever it is called",
			fileName: "Panel.tsx",
			source: `export interface PanelShapeInterface { label: string; open: boolean; onOpenChange(open: boolean): void }
export function Panel(properties: Omit<PanelShapeInterface, 'label'>): null { return null; }`,
			want: []string{"changeHandler open"},
		},
		{
			name:     "a type named as a component's properties are, whose component sits in another file",
			fileName: "PanelTypes.tsx",
			source:   `export interface PanelProperties { open: boolean; onOpenChange(open: boolean): void }`,
			want:     []string{"changeHandler open"},
		},
	})
}

// Any other boolean property of a component may be plain or a question, since an instruction to it sits beside its
// state and nothing in the type tells the two apart. A starting value is one of them: nothing changes it, so it has no
// handler.
func TestConsistencyRequireBooleanNameLeavesAComponentsPlainProperties(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:     "instructions, the DOM's own word, a question, and a state with no handler",
			fileName: "Panel.tsx",
			source: `export interface PanelPropertiesInterface {
    showHeader?: boolean;
    closeOnSelect: boolean;
    submitOnEnter?: boolean | undefined;
    disabled?: boolean;
    isOpen: boolean;
    loading: boolean;
}
export function Panel(properties: PanelPropertiesInterface): null { return null; }
export const Card = (properties: { loading: boolean; disabled: boolean }): null => null;`,
			want: []string{},
		},
		{
			name:     "a question with its handler, and the starting value beside it, asked or plain",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties {
    isOpen?: boolean;
    onOpenChange?: (isOpen: boolean) => void;
    defaultIsOpen?: boolean;
    defaultOpen?: boolean;
}
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{},
		},
		{
			name:     "a handler for another property",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties { showHeader: boolean; onOpenChange(isOpen: boolean): void }
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{},
		},
		{
			name:     "a handler of its name that reports something else",
			fileName: "Menu.tsx",
			source: `export interface MenuProperties { search?: boolean; onSearchChange?: (searchTerm: string) => void }
export function Menu(properties: MenuProperties): null { return null; }`,
			want: []string{},
		},
		{
			name:     "a member named like a handler that is no function",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties { open: boolean; onOpenChange: string }
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{},
		},
		{
			name:     "one alternative of a union",
			fileName: "Button.tsx",
			source: `export type ButtonLinkVariantType = { label: string } & (
    | { asChild: true; href?: never }
    | { asChild?: never; href: string; skipLocalePrefix?: boolean }
);
export function Button(properties: ButtonLinkVariantType): null { return null; }`,
			want: []string{},
		},
		{
			name:     "a component whose properties are generic",
			fileName: "Table.tsx",
			source: `export interface TableShapeInterface<Row> { rows: Row[]; fillViewport?: boolean }
export function Table<Row,>(properties: TableShapeInterface<Row>): null { return null; }`,
			want: []string{},
		},
		{
			name:     "a type named as a component's properties are, whose component sits in another file",
			fileName: "PanelTypes.tsx",
			source: `export interface PanelPropertiesInterface { showHeader: boolean }
export type CardPropertiesType = { showBorder: boolean };`,
			want: []string{},
		},
		{
			name:     "a library's own open and onOpenChange, taken whole and declared again",
			fileName: "Dialog.tsx",
			source: `import type { DialogKitProperties } from 'dialog-kit';
export interface DialogProperties extends DialogKitProperties { open?: boolean }
export function Dialog(properties: DialogProperties): null { return null; }
export function Sheet(properties: DialogKitProperties): null { return null; }`,
			want: []string{},
		},
	})
}

// What is no component's own property is judged as it is anywhere: a member of an object handed to a component, a type
// no component takes, a file that can hold no component. The refused words are refused in a component's too.
func TestConsistencyRequireBooleanNameJudgesWhatIsNoComponentsOwnProperty(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:     "refused words",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties {
    shouldShow: boolean;
    wasOpened: boolean;
    onWasOpenedChange(opened: boolean): void;
}
export function Panel(properties: PanelProperties): null { return null; }`,
			want: []string{"refusedWord shouldShow", "refusedWord wasOpened"},
		},
		{
			name:     "members of the objects handed to it, in a list, inline, or as a type argument",
			fileName: "Table.tsx",
			source: `export interface TableColumnInterface { sortable: boolean }
export interface TableRowInterface { selected: boolean }
export interface TableProperties<Row> { columns: TableColumnInterface[]; rows: Row[]; footer: { sticky: boolean } }
export function Table(properties: TableProperties<TableRowInterface>): null { return null; }`,
			want: []string{"stateQuestion sortable", "stateQuestion selected", "stateQuestion sticky"},
		},
		{
			name:     "a member of an object handed to it that shares the name of its own property",
			fileName: "Menu.tsx",
			source: `export interface MenuItemInterface { selected: boolean }
export interface MenuProperties { selected?: boolean; items: MenuItemInterface[]; footer: { selected: boolean } }
export function Menu(properties: MenuProperties): null { return null; }`,
			want: []string{"stateQuestion selected", "stateQuestion selected"},
		},
		{
			name:     "a type no component takes, a context's value among them",
			fileName: "Panel.tsx",
			source: `export interface PanelContextValueInterface { open: boolean; onOpenChange(open: boolean): void }
export function Panel(properties: { label: string }): null { return null; }
export function usePanel(value: PanelContextValueInterface): boolean { return value.open; }`,
			want: []string{"stateQuestion open"},
		},
		{
			name:   "a plain module's type named Properties",
			source: `export interface RequestParameterProperties { required: boolean }`,
			want:   []string{"stateQuestion required"},
		},
	})
}

// A member or a literal's key that opens with a verb of command, and says what it acts on, says what to do, so it may
// be plain beside the content its type holds.
func TestConsistencyRequireBooleanNameLeavesACommandAndWhatItActsOn(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"allowOverflow", "avoidCollisions", "disableSelection", "distributeLeftoverSpace", "enableSorting",
		"fillTrailingColumn", "hideHeader", "keepExpanded", "showSettingsDialog",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectBooleanNameReports(test, "subject.ts",
				"export interface ColumnInterface { readonly title: string; readonly "+name+"?: boolean }", []string{})
		})
	}
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a class's members, private and in its constructor",
			source: `export class Column {
    enableSorting = true;
    #hideHeader = false;
    constructor(private readonly fillTrailingColumn: boolean) {}
    get showFooter(): boolean { return this.#hideHeader && this.fillTrailingColumn; }
}`,
			want: []string{},
		},
		{
			name:   "a key of an untyped literal, quoted or not",
			source: `export const column = { title: 'Name', enableSorting: true, 'hideHeader': false };`,
			want:   []string{},
		},
		{
			name:   "a participle after show says what to show",
			source: `export interface ListInterface { title: string; showArchived: boolean; showSelected: boolean }`,
			want:   []string{},
		},
		{
			// A fill that is pending is a state, and so may be a skip that was requested. Either verb acts on what its
			// next word picks out as often, `skipFailed`, so the rule trusts them and misses these two.
			name: "a noun that is one of the verbs, which is missed",
			source: `export interface PrescriptionInterface {
    name: string; fillPending: boolean; skipRequested: boolean }`,
			want: []string{},
		},
	})
}

// Every verb the rule knows opens an order, whatever it acts on, and one that is a noun too still does where the word
// after it isn't how the thing went, or isn't the last (#s2d1p37).
func TestConsistencyRequireBooleanNameTrustsEachVerb(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"activateCoupon", "agreeToTerms", "allowVotes", "avoidCollisions", "createAccount", "deleteFiles",
		"disableCache", "distributeEvenly", "enableSorting", "excludeDrafts", "fillWidth", "forceRefresh",
		"giveAccess", "hideHeader", "holdOrder", "includeDrafts", "keepFiles", "loadSession", "makeDefault",
		"matchCase", "notifyUser", "pauseSubscription", "rebuildNow", "regenerateReport", "returnReceipt",
		"reuseExistingTask", "runDetached", "saveCard", "scheduleDelivery", "setDefault", "showHeader",
		"skipValidation", "startManually", "summarizeChapters",
		"useCache", "stopOnError", "logErrors", "syncOnLoad", "cancelAtPeriodEnd", "updateProfile", "retryFailed",
		"deleteFailed", "skipCompleted", "includePending", "startPaused", "loadFailedOrders", "returnRequestedItems",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectBooleanNameReports(test, "subject.ts",
				"export interface JobInterface { readonly title: string; readonly "+name+"?: boolean }", []string{})
		})
	}
}

// A name that opens with even if and says what may hold tells the act to go ahead anyway, so it is a command wherever
// one may be (#amebs15).
func TestConsistencyRequireBooleanNameLeavesEvenIfAndWhatMayHold(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a type's member and a class's",
			source: `export interface CancelInterface { title: string; evenIfShipped?: boolean; evenIfAnothersCard: boolean }
export class Cancel { evenIfShipped = true; }`,
			want: []string{},
		},
		{
			name:   "a key of an untyped literal, quoted or not",
			source: `export const cancel = { title: 'Order', evenIfShipped: true, 'evenIfAnothersCard': false };`,
			want:   []string{},
		},
	})
	runInstructionCases(test, []instructionCase{
		{
			name: "a schema's field, unmarked and marked",
			source: `export const CancelFields = {
    evenIfShipped: Schema.boolean(),
    evenIfAnothersCard: Schema.boolean().instruction(),
};`,
			want: []string{},
		},
		{
			name:   "a schema's field that stops at even if",
			source: `export const CancelFields = { evenIf: Schema.boolean() };`,
			want:   []string{"fieldQuestion evenIf"},
		},
	})
}

// A noun and how it went is state, though the noun is one of the verbs. A verb by itself says nothing of what it acts
// on, and a word that as often names a thing, says how one is, or says what is true of it opens no order.
func TestConsistencyRequireBooleanNameReportsANounAndHowItWent(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"holdExpired", "loadFailed", "matchFound", "pauseRequested", "returnRequested", "runFinished",
		"saveSucceeded", "scheduleEnded", "startPending", "loadCompleted", "runDone", "loadReady",
		"cancelRequested", "syncEnabled", "updateAvailable", "resetPending", "sendFailed",
		"pause", "activate", "notify", "loads", "loadsSession",
		"emailVerified", "accountLocked", "voteCounted", "blockHeld", "trackMuted", "readOnly", "needReview",
		"supportThreads", "containErrors", "correctAnswer", "duplicateRow",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectBooleanNameReports(test, "subject.ts",
				"export interface JobInterface { readonly title: string; readonly "+name+"?: boolean }",
				[]string{"stateQuestion " + name})
		})
	}
}

// A name that only looks like a command is state, and is asked for a question: another form of the verb, the verb by
// itself, a verb that names a state as well, even or if without the other or with nothing after them, and any name
// that says should, did or was.
func TestConsistencyRequireBooleanNameReportsWhatIsNoCommand(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"showsWritten", "enabled", "enabledSorting", "allowed", "hidden", "show", "enable", "hide",
		"open", "openPanel", "close", "closePanel", "clear", "clearFilters", "clean", "cleanOutput",
		"empty", "emptyRows", "complete", "completeRows", "resetPending",
		"even", "evenIf", "evenRows", "evenWhenShipped", "evenlySpaced", "ifShipped", "paidIfShipped",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectBooleanNameReports(test, "subject.ts",
				"export interface ColumnInterface { readonly title: string; readonly "+name+"?: boolean }",
				[]string{"stateQuestion " + name})
		})
	}
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a word no boolean says, after the verb",
			source: `export interface ColumnInterface { showShouldWrap: boolean; hideDidLoad: boolean;
    keepWasSet: boolean; evenIfWasShipped: boolean }`,
			want: []string{
				"refusedWord showShouldWrap", "refusedWord hideDidLoad", "refusedWord keepWasSet",
				"refusedWord evenIfWasShipped",
			},
		},
		{
			name:     "a component's property that reports its changes",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties {
    showPreview: boolean;
    onShowPreviewChange(isShown: boolean): void;
}
export function Panel(properties: PanelProperties) { return <div>{String(properties.showPreview)}</div>; }`,
			want: []string{"changeHandler showPreview"},
		},
		{
			name:     "a component's property that opens with even if and reports its changes",
			fileName: "Panel.tsx",
			source: `export interface PanelProperties {
    evenIfOpen: boolean;
    onEvenIfOpenChange(isEven: boolean): void;
}
export function Panel(properties: PanelProperties) { return <div>{String(properties.evenIfOpen)}</div>; }`,
			want: []string{"changeHandler evenIfOpen"},
		},
	})
}

// A lone parameter may be plain or a question.
func TestConsistencyRequireBooleanNameLeavesLoneParameters(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "plain, a question, inferred, or destructured under a name of its own",
			source: `export function cloneNode(deep: boolean): void {}
export function start(canStartAgain: boolean): void {}
export const send = (force = false): boolean => force;
export function read({ a: keep }: { a: boolean }): boolean { return keep; }`,
			want: []string{},
		},
	})
}

// should, did and was are no word of a boolean's name, in any position.
func TestConsistencyRequireBooleanNameReportsRefusedWords(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "a state's",
			source: `export interface RunStateInterface { shouldRun: boolean }`,
			want:   []string{"refusedWord shouldRun"},
		},
		{
			name:   "an option's",
			source: `export interface RetryOptionsInterface { shouldJitter: boolean }`,
			want:   []string{"refusedWord shouldJitter"},
		},
		{
			name:   "a lone parameter's",
			source: `export function retry(wasCancelled: boolean, didLoad: boolean): void {}`,
			want:   []string{"refusedWord wasCancelled", "refusedWord didLoad"},
		},
		{
			name: "a variable's, at the top, bound, or typed by a later assignment",
			source: `export const shouldRun = true;
export function scan(values: number[], pair: [boolean]): boolean {
    let wasFound;
    wasFound = values.length > 0;
    const [didLoad] = pair;
    return wasFound && didLoad;
}`,
			want: []string{"refusedWord shouldRun", "refusedWord wasFound", "refusedWord didLoad"},
		},
		{
			name:   "anywhere in the name",
			source: `export class View { isShouldRender = true; } export interface SentInterface { hasWasSent: boolean; canDidRetry?: boolean }`,
			want:   []string{"refusedWord isShouldRender", "refusedWord hasWasSent", "refusedWord canDidRetry"},
		},
		{
			name:   "only as a whole word",
			source: `export const flags = { wasmLoaded: true, isWasmReady: true }; export function load(wasmReady: boolean): void {}`,
			want:   []string{"stateQuestion wasmLoaded"},
		},
	})
}

// A name declared by a library, the DOM or an External type, or one repeating a declaration judged elsewhere, gives
// nothing; a name of ours beside it still does.
func TestConsistencyRequireBooleanNameLeavesNamesDeclaredElsewhere(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a library's members, implemented, passed and redeclared",
			source: `import { createClient, type ButtonAttributesInterface, type HandlerInterface } from 'client-kit';
export class Handler implements HandlerInterface { enabled = true; }
createClient({ url: 'x', keepalive: true });
export interface ButtonPropertiesInterface extends ButtonAttributesInterface { disabled?: boolean }`,
			want: []string{},
		},
		{
			name: "a member added to a library's or the global scope's interface",
			source: `declare module 'client-kit' { interface HandlerInterface { visible: boolean } }
declare global { interface Window { debug: boolean } }
export {};`,
			want: []string{},
		},
		{
			name:   "the DOM's members",
			source: `export const element: Partial<HTMLButtonElement> = { disabled: true, hidden: false };`,
			want:   []string{},
		},
		{
			name:   "an External type's members",
			source: `export interface ChargeExternalInterface { paid: boolean; refunded: boolean } export type EventExternalType = { livemode: boolean };`,
			want:   []string{},
		},
		{
			name: "a key a declared member types follows the member",
			source: `export interface PanelStateInterface { isOpen: boolean }
export interface CopyOptionsInterface { recursive: boolean }
export const state: PanelStateInterface = { isOpen: true };
export const options: CopyOptionsInterface = { recursive: true };`,
			want: []string{},
		},
		{
			name: "a key a mapped type gives follows the type",
			source: `type RelationLoadsType = { [Relation in 'role' | 'team']?: boolean };
export const loads: RelationLoadsType = { role: true };`,
			want: []string{},
		},
		{
			name: "a key whose contextual type is unresolved stays quiet",
			source: `// @ts-expect-error the type is missing on purpose
export const loads: MissingLoadsType = { role: true };`,
			want: []string{},
		},
		{
			name:   "an untyped bag is state",
			source: `export const options = { recursive: true };`,
			want:   []string{"stateQuestion recursive"},
		},
		{
			name: "a member our own base declares is judged at the base",
			source: `export interface PanelStateInterface { open: boolean }
export class Panel implements PanelStateInterface { open = true; }
export interface WidePanelStateInterface extends PanelStateInterface { open: boolean }`,
			want: []string{"stateQuestion open"},
		},
		{
			name:   "a setter beside its getter",
			source: `export class Toggle { #held = true; get on(): boolean { return this.#held; } set on(value: boolean) { this.#held = value; } }`,
			want:   []string{"stateQuestion #held", "stateQuestion on"},
		},
		{
			name:   "a shorthand key reading a variable is the literal's",
			source: `const loading = true; export const view = { loading };`,
			want:   []string{"stateQuestion loading"},
		},
		{
			name:   "a shorthand key reading a parameter is the literal's",
			source: `export function wrap(force: boolean) { return { force }; }`,
			want:   []string{"stateQuestion force"},
		},
		{
			name:   "a destructured parameter's member is judged at the member",
			source: `export function run({ shouldRun }: { shouldRun: boolean }): boolean { return shouldRun; }`,
			want:   []string{"refusedWord shouldRun"},
		},
		{
			name:   "a dependency's nested config, constructor options and overloaded options",
			source: booleanNameDependencyShapes("config-kit"),
			want:   []string{},
		},
		{
			name:   "the same shapes with the dependency missing",
			source: booleanNameDependencyShapes("missing-kit"),
			want:   []string{},
		},
		{
			name: "a key handed to a parameter our own code declares any is ours",
			source: `// eslint-disable-next-line
export function send(body: any): void { void body; }
send({ ok: true, inner: { done: false } });`,
			want: []string{"stateQuestion ok", "stateQuestion done"},
		},
		{
			name:   "a result envelope's flag is the outcome rule's",
			source: `export interface LookupResultInterface { success: boolean; error: string }`,
			want:   []string{},
		},
	})
}

// A key its literal's contextual type gives only through an index signature names an entry, a topic, a test case or a
// GraphQL variable, not the boolean's meaning, so it is left alone (#pvndexe). A key nothing types, a key under any or
// unknown, and a member a type declares beside its index signature are still judged, the member at its declaration.
func TestConsistencyRequireBooleanNameLeavesRecordEntries(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a Record of booleans, its keys plain, quoted and shorthand",
			source: `const verbose = true;
export const flags: Record<string, boolean> = { verbose, 'dryRun': false, Marketing: false };`,
			want: []string{},
		},
		{
			name: "GraphQL variables typed as a Record of unknown, a nested input still judged",
			source: `export function mutate(document: string, variables: Readonly<Record<string, unknown>>): void { void document; void variables; }
mutate('mutation', { orderIdentifier: 'o', bearerSession: false, input: { overnightDelivery: true } });`,
			want: []string{"stateQuestion overnightDelivery"},
		},
		{
			name: "a test-case table typed by an index signature",
			source: `interface VerdictTableInterface { [caseName: string]: boolean }
export const verdicts: VerdictTableInterface = { empty: false, padded: true };
export const outcomes: Record<string, Record<string, boolean>> = { 'the worker, shut down': { stopped: true } };`,
			want: []string{},
		},
		{
			name:   "a template index signature",
			source: "export const toggles: { [key: `feature${string}`]: boolean } = { featureSearch: true };",
			want:   []string{},
		},
		{
			name:   "a Record that is one alternative of the contextual type",
			source: `export const flags: Record<string, boolean> | undefined = { verbose: true };`,
			want:   []string{},
		},
		{
			name: "a member declared beside an index signature is judged at its declaration",
			source: `interface PanelFlagsInterface { [name: string]: boolean; open: boolean }
export const flags: PanelFlagsInterface = { open: true, verbose: true };`,
			want: []string{"stateQuestion open"},
		},
		{
			// An assertion skips the excess-property check, so the cast compiles while no index signature applies to
			// the key, and the key is the literal's own.
			name:   "a key a cast's index signature doesn't apply to",
			source: "export const options = { verbose: true } as { [key: `data-${string}`]: boolean };",
			want:   []string{"stateQuestion verbose"},
		},
		{
			name:   "a key of a literal with no contextual type",
			source: `export const flags = { verbose: true };`,
			want:   []string{"stateQuestion verbose"},
		},
		{
			name: "a key under unknown",
			source: `export const payload: unknown = { verbose: true };
export const metadata: Record<string, unknown> = { nested: { kept: true } };`,
			want: []string{"stateQuestion verbose", "stateQuestion kept"},
		},
	})
}

// The word rules still judge a record key's spelling, since a spelling is ours wherever we write it: the key the
// boolean rule leaves as a Record's entry is the abbreviation rule's finding. The boolean half is compared here rather
// than through ExpectClean, so the documentation never shows `cfg` as a clean case.
func TestConsistencyRequireBooleanNameLeavesARecordKeysSpellingToTheWordRules(test *testing.T) {
	test.Parallel()
	files := booleanNameFixture("subject.ts", `export const flags: Record<string, boolean> = { cfg: true };`)
	quiet := rule_testing.RunTypedFiles(test, ConsistencyRequireBooleanName, files, "subject.ts")
	if len(quiet.Diagnostics) != 0 {
		test.Fatalf("expected the boolean rule to leave the Record's key alone, got %d", len(quiet.Diagnostics))
	}
	result := rule_testing.RunTypedFiles(test, ConsistencyNoAbbreviatedIdentifier, files, "subject.ts")
	covered := []string{}
	for _, diagnostic := range result.Diagnostics {
		covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	if !slices.Equal(covered, []string{"cfg"}) {
		test.Fatalf("expected the abbreviation rule's finding at cfg, got %q", covered)
	}
}

// A key whose contextual type is a type parameter follows the parameter's constraint where the constraint declares
// the key, as a key follows any declared member, at a generic call and under `as T` in a generic body alike; the
// member is judged where the constraint declares it. A key under an unconstrained type parameter, one constrained by
// unknown, or a constraint without the key is the literal's own and judged.
func TestConsistencyRequireBooleanNameFollowsATypeParametersConstraint(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a key the constraint declares, at a call and under as",
			source: `interface ToggleInterface { enabled: boolean }
export function configure<T extends ToggleInterface>(options: T): T { return options; }
configure({ enabled: true });
export function defaults<T extends ToggleInterface>(): T { return { enabled: true } as T; }`,
			want: []string{"stateQuestion enabled"},
		},
		{
			name: "an inline constraint, and one reached through another type parameter",
			source: `export function configure<T extends { isEnabled: boolean }>(options: T): T { return options; }
configure({ isEnabled: true });
export function chained<A extends { isMuted: boolean }, B extends A>(): B { return { isMuted: true } as B; }`,
			want: []string{},
		},
		{
			name: "an unconstrained type parameter",
			source: `export function wrap<T>(value: T): T { return value; }
wrap({ open: true });
export function empty<T>(): T { return { done: true } as T; }`,
			want: []string{"stateQuestion open", "stateQuestion done"},
		},
		{
			name: "a type parameter constrained by unknown",
			source: `export function wrap<T extends unknown>(value: T): T { return value; }
wrap({ ready: true });
export function empty<T extends unknown>(): T { return { live: true } as T; }`,
			want: []string{"stateQuestion ready", "stateQuestion live"},
		},
		{
			name: "a constraint that doesn't declare the key",
			source: `export function count<T extends { total: number }>(value: T): T { return value; }
count({ total: 1, flagged: true });
export function tally<T extends { total: number }>(): T { return { total: 1, marked: true } as T; }`,
			want: []string{"stateQuestion flagged", "stateQuestion marked"},
		},
	})
}

// A key in a generic call's argument is typed with the call resolved, and leaves the call's functions the parameter
// types the call gives them. The checker types a function's parameters once, so the key `ready` is a boolean only where
// no earlier question resolved the call without the object its type parameter is read from.
func TestConsistencyRequireBooleanNameReadsAGenericCallsOwnTypes(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "in the object the type parameter is read from",
			source: `export declare function hold<Value>(value: Value): Value;
const kept = hold({ count: 1, open: true });
export const page = { ready: kept.open, total: kept.count };`,
			want: []string{"stateQuestion open", "stateQuestion ready"},
		},
		{
			name: "in that object, beside a function that takes its type",
			source: `export declare function pipe<Value>(value: Value, read: (value: Value) => unknown): void;
pipe({ count: 1, open: true }, (held) => ({ ready: held.open, total: held.count }));`,
			want: []string{"stateQuestion open", "stateQuestion ready"},
		},
		{
			name: "whose value is a function that takes its parameter's type from a key beside it",
			source: `interface DefinitionInterface<Value> { seed: Value; read: (value: Value) => unknown }
export declare function define<Value>(definition: DefinitionInterface<Value>): void;
define({ seed: { count: 1, open: true }, read: (held) => ({ ready: held.open, total: held.count }) });`,
			want: []string{"stateQuestion open", "stateQuestion ready"},
		},
	})
}

// booleanNameShapeAssertion is Assert.has's signature as Nexus writes it, its shape a `NoInfer` over a union of the
// value's type, a matcher and a shape per key (#wh61c47).
const booleanNameShapeAssertion = `interface MatcherInterface { readonly matcher: string }
type ShapeType<Value> = Value | MatcherInterface |
    (Value extends object ? { readonly [Key in keyof Value]?: ShapeType<Value[Key]> } : never);
declare function has<Value>(actual: Value, shape: NoInfer<ShapeType<Value>>): void;
`

// A key's contextual type is read as the checker reads it when it types the literal: a `NoInfer` as the type it
// wraps, a type parameter as its constraint, and a union of either split into its members, so a key one member
// declares follows that member (#wh61c47). A key under an unknown value is still the literal's own.
func TestConsistencyRequireBooleanNameFollowsWhatAContextualTypeStandsFor(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a key of an asserted shape follows the member the value's type declares",
			source: booleanNameShapeAssertion + `interface WebhookEventInterface { authorized: boolean; path: string }
interface ChargeExternalInterface { paid: boolean }
declare const webhookEvent: WebhookEventInterface;
declare const charge: ChargeExternalInterface;
has(webhookEvent, { authorized: true });
has(charge, { paid: true });`,
			want: []string{"stateQuestion authorized"},
		},
		{
			name: "a key of an asserted shape whose value is unknown is the literal's",
			source: booleanNameShapeAssertion + `declare const body: unknown;
has(body, { authorized: true });`,
			want: []string{"stateQuestion authorized"},
		},
		{
			name: "a key a union constraint's member declares, at a call and under as",
			source: `interface ChargeExternalInterface { paid: boolean }
interface RefundExternalInterface { refunded: boolean }
export function record<T extends ChargeExternalInterface | RefundExternalInterface>(value: T): T { return value; }
record({ paid: true });
export function blank<T extends ChargeExternalInterface | RefundExternalInterface>(): T { return { refunded: false } as T; }`,
			want: []string{},
		},
	})
}

// Where the members that declare a key disagree about whose it is, one an outside contract's and one ours, the key
// fails closed and is judged as the literal's own, an index signature beside them notwithstanding. Members that agree
// leave it to their declaration, ours judged there (#wh61c47).
func TestConsistencyRequireBooleanNameJudgesAKeyWhoseDeclarationsDisagree(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "an External member and ours",
			source: `interface ShopExternalInterface { enabled: boolean }
interface ShopStateInterface { enabled: boolean }
export function save(value: ShopExternalInterface | ShopStateInterface): void { void value; }
save({ enabled: true });`,
			want: []string{"stateQuestion enabled", "stateQuestion enabled"},
		},
		{
			name: "an External member and ours beside a Record",
			source: `interface ShopExternalInterface { enabled: boolean }
interface ShopStateInterface { enabled: boolean }
export function save(value: ShopExternalInterface | ShopStateInterface | Record<string, boolean>): void { void value; }
save({ enabled: true });`,
			want: []string{"stateQuestion enabled", "stateQuestion enabled"},
		},
		{
			// The tuple's element is typed by the union of its own elements' types, so the key meets the literal's own
			// property beside lib's String.prototype.at, and the literal owns nothing it declares (#wh61c47).
			name: "a callback's tuple whose literal meets a lib member of its name",
			source: `export interface SeenInterface { by: string; at: boolean }
export function seen(rows: { id: string; reader: string }[]): Map<string, SeenInterface> {
    return new Map(rows.map(function(row) { return [row.id, { by: row.reader, at: true }]; }));
}`,
			want: []string{"stateQuestion at"},
		},
		{
			// The same tuple keyed by a list, whose Array.prototype.at is an object's member, not a primitive's.
			name: "a callback's tuple whose literal meets a list's member of its name",
			source: `export interface SeenInterface { by: string; at: boolean }
export function seen(rows: { tags: string[]; reader: string }[]): Map<string[], SeenInterface> {
    return new Map(rows.map(function(row) { return [row.tags, { by: row.reader, at: true }]; }));
}`,
			want: []string{"stateQuestion at"},
		},
		{
			name: "two External members",
			source: `interface ChargeExternalInterface { paid: boolean }
interface InvoiceExternalInterface { paid: boolean }
export function save(value: ChargeExternalInterface | InvoiceExternalInterface): void { void value; }
save({ paid: true });`,
			want: []string{},
		},
		{
			name: "two members of ours, judged where they are declared",
			source: `interface PanelStateInterface { open: boolean }
interface DrawerStateInterface { open: boolean }
export function show(value: PanelStateInterface | DrawerStateInterface): void { void value; }
show({ open: true });`,
			want: []string{"stateQuestion open", "stateQuestion open"},
		},
	})
}

// An object literal is never a primitive, so a primitive alternative of its contextual type, a branded one among them,
// gives its keys nothing: `{ at }` returned as `RecordInterface | string` fills the interface's `at`, judged once at
// the interface, and a key only the primitive's wrapper names, `String.prototype.at` or `Number.prototype.toFixed`, is
// the literal's own (#wh61c47). Number has no `length`, so a number's row names a member it has.
func TestConsistencyRequireBooleanNameReadsNoPrimitiveAlternative(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a literal returned as our interface or a string",
			source: `interface RequeueRecordInterface { head: string; at: boolean }
export function recordOf(text: string): RequeueRecordInterface | string {
    const at = text.length > 0;
    return { head: text, at };
}
export function eventOf(text: string): RequeueRecordInterface | null | string {
    return text === '' ? null : { head: text, at: true };
}`,
			want: []string{"stateQuestion at"},
		},
		{
			name: "a literal returned as our interface or a branded string",
			source: `interface RequeueRecordInterface { head: string; at: boolean }
type AddressType = string & { readonly brand: 'Address' };
export function recordOf(text: string): RequeueRecordInterface | AddressType {
    return { head: text, at: true };
}`,
			want: []string{"stateQuestion at"},
		},
		{
			name: "a key only a string's members name",
			source: `interface RequeueRecordInterface { head: string }
export function recordOf(text: string): RequeueRecordInterface | string {
    return { head: text, at: true };
}`,
			want: []string{"stateQuestion at"},
		},
		{
			name: "a key only a number's members name",
			source: `interface SizeInterface { label: string }
export function sizeOf(text: string): SizeInterface | number {
    return text === '' ? 0 : { label: text, toFixed: true };
}`,
			want: []string{"stateQuestion toFixed"},
		},
	})
}

// A selection or relation include typed as a mapped type over a known type's keys gives each key a member of its
// source, so the key is judged at the source; over unknown's keys or `object`'s it gives none, and the key is the
// literal's own (ruling 2 on #986p9jm). The shapes are Base's GraphQlSelectionSetType and Nexus's
// DatabaseFindRelationsType.
func TestConsistencyRequireBooleanNameJudgesASelectionAtItsSource(test *testing.T) {
	test.Parallel()
	shapes := `interface OrderInterface { id: string; status: string; items: { id: string }[]; finish(): void }
type SelectionType<T> = Partial<ExtractSelectionType<Required<T>>>;
type ExtractSelectionType<T> = {
    [K in keyof T]: Exclude<T[K], null | undefined> extends readonly (infer U)[]
        ? SelectionType<U>
        : Exclude<T[K], null | undefined> extends object ? SelectionType<Exclude<T[K], null | undefined>> : true;
};
type RelationsType<T> = {
    [K in keyof T as T[K] extends (...values: never[]) => unknown ? never : K]?: T[K] extends readonly (infer U)[] | undefined
        ? boolean | RelationsType<U>
        : T[K] extends object | null | undefined ? boolean | RelationsType<NonNullable<T[K]>> : never;
};
`
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "over a known type's keys",
			source: shapes + `export const selection: SelectionType<OrderInterface> = { id: true, items: { id: true } };
export const relations: RelationsType<OrderInterface> = { items: true };`,
			want: []string{},
		},
		{
			name: "over unknown's keys and object's",
			source: shapes + `export const selection: SelectionType<unknown> = { id: true };
export const relations: RelationsType<object> = { role: true };`,
			want: []string{"stateQuestion id", "stateQuestion role"},
		},
	})
}

// A member typed by reference to another's, `Source['key']`, keeps its source's verdict: under the same name it is
// judged at the source, and under a name of its own it is judged with the source's kind, state for a state's and an
// option for an Options bag's. One spelled again by hand in a parameter's inline type stays an option, and a Pick
// declares no member here (ruling 4 on #986p9jm).
func TestConsistencyRequireBooleanNameFollowsAMemberTakenByReference(test *testing.T) {
	test.Parallel()
	variant := `interface VariantInterface { isVirtual: boolean; isListed: boolean; archived: boolean }
interface JobOptionsInterface { bearerSession: boolean; recursive: boolean }
`
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a parameter's inline member, alone or beside undefined and null",
			source: variant + `export function update(input: {
    readonly isVirtual?: VariantInterface['isVirtual'];
    readonly isListed?: (VariantInterface['isListed']) | null | undefined;
    readonly archived?: VariantInterface['archived'];
}): void { void input; }`,
			want: []string{"stateQuestion archived"},
		},
		{
			name:   "the same member spelled again by hand",
			source: variant + `export function edit(input: { readonly isVirtual?: boolean }): void { void input; }`,
			want:   []string{"stateQuestion archived", "optionPlain isVirtual"},
		},
		{
			name: "a class's field, getter and parameter property",
			source: variant + `export class OrderRun {
    #bearerSession: JobOptionsInterface['bearerSession'];
    constructor(job: JobOptionsInterface, private readonly recursive: JobOptionsInterface['recursive']) {
        this.#bearerSession = job.bearerSession;
    }
    get bearerSession(): JobOptionsInterface['bearerSession'] { return this.#bearerSession || this.recursive; }
}`,
			want: []string{"stateQuestion archived"},
		},
		{
			name: "a name of its own takes the source's kind",
			source: variant + `export function show(input: { readonly virtual: VariantInterface['isVirtual'] }): void {
    void input;
}
export interface CopyStateInterface { readonly isRecursive: JobOptionsInterface['recursive'] }
export class Mailer { constructor(private readonly hasNotice: JobOptionsInterface['bearerSession']) {} }`,
			want: []string{
				"stateQuestion archived",
				"stateQuestion virtual",
				"optionPlain isRecursive",
				"optionPlain hasNotice",
			},
		},
		{
			name: "NonNullable under its source's name, around a union, in parentheses and nested",
			source: variant + `export function update(input: {
    readonly isVirtual: NonNullable<VariantInterface['isVirtual']>;
    readonly isListed: (NonNullable<(VariantInterface['isListed']) | null>);
}): void { void input; }
export class OrderRun {
    constructor(readonly bearerSession: NonNullable<NonNullable<JobOptionsInterface['bearerSession']> | undefined>) {}
}`,
			want: []string{"stateQuestion archived"},
		},
		{
			name: "NonNullable under a name of its own takes the source's kind",
			source: variant + `export function show(input: {
    readonly virtual: NonNullable<VariantInterface['isVirtual']>;
    readonly listed: (NonNullable<(VariantInterface['isListed']) | null>);
}): void { void input; }
export interface CopyStateInterface {
    readonly isRecursive: NonNullable<NonNullable<JobOptionsInterface['recursive']> | undefined>;
}`,
			want: []string{
				"stateQuestion archived",
				"stateQuestion virtual",
				"stateQuestion listed",
				"optionPlain isRecursive",
			},
		},
		{
			name: "a NonNullable of our own, and another of the library's types, are not followed",
			source: variant + `type NonNullable<Value> = Value;
export interface JobStateInterface { readonly bearerSession: NonNullable<JobOptionsInterface['bearerSession']> }
export interface CopyStateInterface { readonly isRecursive: NonNullable<JobOptionsInterface['recursive']> }
export interface SyncStateInterface { readonly bearerSession: Awaited<JobOptionsInterface['bearerSession']> }`,
			want: []string{"stateQuestion archived", "stateQuestion bearerSession", "stateQuestion bearerSession"},
		},
		{
			name: "a source the checker couldn't resolve",
			source: `// @ts-expect-error the type is missing on purpose
export interface PanelStateInterface { readonly shown: MissingPanelType['open'] }`,
			want: []string{},
		},
		{
			name: "a lone parameter typed by reference is still a binding",
			source: `interface RunInterface { wasCancelled: boolean }
export function retry(wasCancelled: RunInterface['wasCancelled']): void { void wasCancelled; }`,
			want: []string{"refusedWord wasCancelled", "refusedWord wasCancelled"},
		},
		{
			name: "a Pick, a Pick extended, and a literal typed by a Pick",
			source: variant + `type VariantPatchType = Partial<Pick<VariantInterface, 'isVirtual' | 'archived'>>;
export function patch(input: VariantPatchType): void { void input; }
export interface VariantPatchInterface extends Pick<VariantInterface, 'archived'> { archived: boolean }
export const patched: Pick<VariantInterface, 'archived'> = { archived: true };`,
			want: []string{"stateQuestion archived"},
		},
	})
}

// A key written in brackets, `['open']`, declares the name its text spells, so it is judged as the same key without
// them is: by the member's type, the kind of what declares it, its source and the record that gives it.
func TestConsistencyRequireBooleanNameReadsAKeyInBrackets(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "of a literal, an interface and a class",
			source: `export const panel = { ['open']: true, 'closed': true };
export interface PanelInterface { ['open']: boolean; ['shown']?: boolean }
export class Panel { ['open'] = true; get ['shown'](): boolean { return true; } static ['closed']: boolean | null; }`,
			want: []string{
				"stateQuestion 'open'", "stateQuestion 'closed'",
				"stateQuestion 'open'", "stateQuestion 'shown'",
				"stateQuestion 'open'", "stateQuestion 'shown'", "stateQuestion 'closed'",
			},
		},
		{
			name: "of an option",
			source: `export interface CopyOptionsInterface { ['isRecursive']: boolean; ['recursive']: boolean }
export function copy(options: { ['isForced']?: boolean }): void { void options; }`,
			want: []string{"optionPlain 'isRecursive'", "optionPlain 'isForced'"},
		},
		{
			name: "that holds text, or a function, or asks its question",
			source: `export const panel = { ['open']: 'yes', ['isOpen']: true };
export interface PanelInterface { ['open']: string; ['closed']: () => boolean; ['isOpen']: boolean }
export class Panel { ['open'] = 'yes'; ['close'](): boolean { return true; } ['isOpen'] = true; }`,
			want: []string{},
		},
		{
			name: "typed by reference to another's member, under its name and under one of its own",
			source: `interface JobOptionsInterface { bearerSession: boolean }
export interface JobInterface {
    ['bearerSession']: JobOptionsInterface['bearerSession'];
    ['tellUser']: JobOptionsInterface['bearerSession'];
    ['isTold']: JobOptionsInterface['bearerSession'];
}`,
			want: []string{"optionPlain 'isTold'"},
		},
		{
			name:   "that is a result's flag, which the rule about those reads only as a plain key",
			source: `export interface SaveResultInterface { ['success']: boolean; error?: string }`,
			want:   []string{"stateQuestion 'success'"},
		},
		{
			name: "that names a record's entry, or that its declaration gives",
			source: `interface PanelInterface { isOpen: boolean; open: boolean }
export const accounts: Record<string, boolean> = { ['checked']: true };
export const panel: PanelInterface = { ['isOpen']: true, ['open']: true };
export class Panel implements PanelInterface { ['isOpen'] = true; ['open'] = true; }`,
			want: []string{"stateQuestion open"},
		},
	})
}

// A message about an option that opens with a verb of state names the plain verb to write in its place, and one about a
// question names only what to leave out.
func TestConsistencyRequireBooleanNameNamesTheVerbAnOptionOpensWith(test *testing.T) {
	test.Parallel()
	source := `export interface FieldOptionsInterface { allowsEmpty: boolean; isOpen: boolean }`
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyRequireBooleanName,
		booleanNameFixture("subject.ts", source),
		"subject.ts",
	)
	rule_testing.ExpectFindings(test, result, "optionPlain", "optionPlain")
	for index, want := range []string{`plainly, with "allow" and not "allows", as`, `plainly, without "is", as`} {
		if description := result.Diagnostics[index].Message.Description; !strings.Contains(description, want) {
			test.Errorf("the message of option %d says %q, want it to say %q", index, description, want)
		}
	}
}

// An order's verb is never a word that opens a state, and each noun among the verbs is one the rule knows.
func TestBooleanCommandVerbsOpenNoState(test *testing.T) {
	test.Parallel()
	if count := len(booleanCommandVerbs); count < 300 {
		test.Errorf("the rule knows %d verbs, want a few hundred", count)
	}
	for word := range booleanCommandVerbs {
		if booleanQuestionWords[word] || booleanStateVerbs[word] || booleanRefusedWords[word] {
			test.Errorf("%q opens an order and a state", word)
		}
		if word != strings.ToLower(word) {
			test.Errorf("%q isn't in lower case, so no name's word matches it", word)
		}
	}
	for noun := range booleanNounVerbs {
		if !booleanCommandVerbs[noun] {
			test.Errorf("%q is among the nouns and is no verb the rule knows", noun)
		}
	}
}
