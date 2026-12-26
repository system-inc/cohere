package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// booleanOutcomeCase is one shape and what each of the two rules that read a flag says of it: the outcome rule's
// findings, and the boolean name rule's, each as its message id and the text of its range. A flag is one rule's or the
// other's, never both.
type booleanOutcomeCase struct {
	name     string
	source   string
	outcome  []string
	nameRule []string
}

// runBooleanOutcomeCases runs each row through both rules, in a project that has Nexus.
func runBooleanOutcomeCases(test *testing.T, cases []booleanOutcomeCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := fieldNameFixture(row.source)
			files["PaymentFields.ts"] = `import * as Schema from '@nexus/source/schema/Schema';
export const PaymentFields = { isSuccessful: Schema.boolean(), orderId: Schema.string() };
`
			files["LookAlikeSchema.ts"] = `import type { ObjectFieldsType } from '@nexus/source/schema/ObjectSchema';
export declare function output(fields: ObjectFieldsType): void;
`
			judged := rule_testing.RunTypedFiles(test, ConsistencyNoBooleanOutcome, files, "subject.ts")
			expectBooleanOutcomeRow(test, "the outcome rule", judged, row.outcome)
			named := rule_testing.RunTypedFiles(test, ConsistencyRequireBooleanName, files, "subject.ts")
			expectBooleanOutcomeRow(test, "the name rule", named, row.nameRule)
		})
	}
}

// expectBooleanOutcomeRow asserts what one rule said, through ExpectFindings or ExpectClean.
func expectBooleanOutcomeRow(test *testing.T, ruleName string, result rule_testing.Result, want []string) {
	test.Helper()
	reported := []string{}
	wantIds := []string{}
	for _, diagnostic := range result.Diagnostics {
		wantIds = append(wantIds, diagnostic.Message.Id)
		reported = append(reported, diagnostic.Message.Id+" "+
			strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
	}
	if !slices.Equal(reported, want) {
		test.Fatalf("%s: got %q, want %q", ruleName, reported, want)
	}
	if len(want) == 0 {
		rule_testing.ExpectClean(test, result)
		return
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
}

// Each shape says how something went in one boolean, whatever words its names use and wherever it is written.
func TestConsistencyNoBooleanOutcomeReadsAFlagByItsWords(test *testing.T) {
	test.Parallel()
	runBooleanOutcomeCases(test, []booleanOutcomeCase{
		{
			name:    "a method that may be missing",
			source:  `export interface StopReply { success: boolean; error?: string; retry?(): void }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:     "a second flag that says error",
			source:   `export interface SendReply { success: boolean; error: boolean; message: string }`,
			outcome:  []string{"booleanOutcome success: boolean;"},
			nameRule: []string{"stateQuestion error"},
		},
		{
			name: "a handler and a switch beside a companion that may be missing",
			source: `export interface SendReply {
    success: boolean; showErrors: boolean; error?: string; onError?: () => void;
}`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "isError beside what went wrong",
			source:  `export interface CallReply { isError: boolean; message: string; reason?: string }`,
			outcome: []string{"booleanOutcome isError: boolean;"},
		},
		{
			name:    "wasError beside an errorCode",
			source:  `export interface CallReply { wasError: boolean; errorCode?: string }`,
			outcome: []string{"booleanOutcome wasError: boolean;"},
		},
		{
			name:    "isError and a flag that keeps every companion",
			source:  `export interface CallReply { isError: boolean; success: boolean; message: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "isFailure beside a message",
			source:  `export interface CallReply { isFailure: boolean; message: string }`,
			outcome: []string{"booleanOutcome isFailure: boolean;"},
		},
		{
			name:    "a Result whose every field may be missing",
			source:  `export interface SaveResult { success?: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success?: boolean;"},
		},
		{
			name:    "a flag that can't be missing beside what can",
			source:  `export interface SaveReply { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "a use case is no hook",
			source:  `export interface UseCaseResult { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "a value that is no context's",
			source:  `export interface ParsedValue { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "a user is no hook",
			source:  `export interface UserResult { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "messages beside errors that may be missing",
			source:  `export interface ZoneReply { success: boolean; errors?: string[]; messages: string[] }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name: "a name with undefined behind it",
			source: `type OrderId = string | undefined;
export interface PlaceReply { success: boolean; orderId: OrderId; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name: "a companion in the interface's other piece",
			source: `export interface SaveReply { success: boolean }
export interface SaveReply { error?: string }`,
			outcome: []string{"booleanOutcome success: boolean"},
		},
		{
			name:    "success beside error",
			source:  `export interface LookupResult { success: boolean; error: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "isSuccessful beside error",
			source:  `export interface LookupReply { isSuccessful: boolean; error?: string }`,
			outcome: []string{"booleanOutcome isSuccessful: boolean;"},
		},
		{
			name:    "hasSucceeded beside failureReason",
			source:  `export type ChargeType = { hasSucceeded: boolean; failureReason?: string };`,
			outcome: []string{"booleanOutcome hasSucceeded: boolean;"},
		},
		{
			name:    "hasFailed beside errorMessage",
			source:  `export interface UploadReply { hasFailed: boolean; errorMessage?: string }`,
			outcome: []string{"booleanOutcome hasFailed: boolean;"},
		},
		{
			name:    "isFailed beside reason",
			source:  `export interface ImportReply { isFailed: boolean; reason: string }`,
			outcome: []string{"booleanOutcome isFailed: boolean;"},
		},
		{
			name:    "success beside errorMessage",
			source:  `export interface SendReply { success: boolean; errorMessage?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "ok beside failureMessage",
			source:  `export interface SendReply { ok: boolean; failureMessage: string }`,
			outcome: []string{"booleanOutcome ok: boolean;"},
		},
		{
			name:    "what it made is there only when it went well",
			source:  `export interface OrderReply { isSuccessful: boolean; orderId?: string; errorMessage?: string }`,
			outcome: []string{"booleanOutcome isSuccessful: boolean;"},
		},
		{
			name:    "what it made is null when it went wrong",
			source:  `export interface OrderReply { isSuccessful: boolean; orderId: (string | null); error?: string }`,
			outcome: []string{"booleanOutcome isSuccessful: boolean;"},
		},
		{
			name:    "a Result says what it is, whatever is always there",
			source:  `export interface BatchItemResult { id: string; success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "an Outcome before its role suffix does too",
			source:  `export interface BatchItemOutcomeInterface { id: string; success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "wasSuccessful",
			source:  `export interface SendReply { wasSuccessful: boolean; error?: string }`,
			outcome: []string{"booleanOutcome wasSuccessful: boolean;"},
		},
		{
			name:    "isOK in capitals",
			source:  `export interface ParseReply { isOK: boolean; value: string }`,
			outcome: []string{"booleanOutcome isOK: boolean;"},
		},
		{
			name:    "a companion that ends in error",
			source:  `export interface SyncReply { hasFailed: boolean; uploadError?: Error }`,
			outcome: []string{"booleanOutcome hasFailed: boolean;"},
		},
		{
			name:    "didFail",
			source:  `export interface SendReply { didFail: boolean; errorMessage: string }`,
			outcome: []string{"booleanOutcome didFail: boolean;"},
		},
		{
			name:    "errorCode",
			source:  `export interface SaveReply { isSuccessful: boolean; errorCode?: string }`,
			outcome: []string{"booleanOutcome isSuccessful: boolean;"},
		},
		{
			name:    "successful alone, beside validationErrors",
			source:  `export interface SaveReply { successful: boolean; validationErrors: string[] }`,
			outcome: []string{"booleanOutcome successful: boolean;"},
		},
		{
			name:    "a second flag is no sign of a thing",
			source:  `export interface SyncReply { hasSucceeded: boolean; hasFailed: boolean; error?: string }`,
			outcome: []string{"booleanOutcome hasSucceeded: boolean;"},
		},
		{
			name:    "an envelope's code is no sign of a thing",
			source:  `export interface ApiReply { success: boolean; code: number; message: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "an envelope's statusCode is no sign of a thing",
			source:  `export interface ApiReply { success: boolean; statusCode: number; message: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name: "what it inherits may be missing",
			source: `interface BaseReply { requestId?: string; orderId: string | null; couponId: string | undefined }
export interface SendReply extends BaseReply { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name: "what it inherits is a result's own, and a method that may be missing",
			source: `interface BaseReply { code: number; errorMessage: string; hasFailed: boolean; retry?(): void }
export interface SendReply extends BaseReply { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome hasFailed: boolean;", "booleanOutcome success: boolean;"},
		},
		{
			name: "a Result says what it is, whatever it inherits",
			source: `interface Job { id: string }
export interface JobResult extends Job { success: boolean; error?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
		{
			name:    "an envelope's messages are no sign of a thing",
			source:  `export interface Reply { success: boolean; errors: string[]; messages: string[]; note?: string }`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
	})
}

// A flag that is all a result says tells its caller that something went wrong and not what, wherever the shape is the
// whole of what something answers.
func TestConsistencyNoBooleanOutcomeReportsALoneFlagThatIsAWholeResult(test *testing.T) {
	test.Parallel()
	runBooleanOutcomeCases(test, []booleanOutcomeCase{
		{
			name:    "a health check",
			source:  `export const HealthOutputSchema = Schema.output({ ok: Schema.boolean() });`,
			outcome: []string{"loneBooleanOutcome ok: Schema.boolean()"},
		},
		{
			name:    "an output schema",
			source:  `export const SaveOutputSchema = Schema.output({ isSuccessful: Schema.boolean() });`,
			outcome: []string{"loneBooleanOutcome isSuccessful: Schema.boolean()"},
		},
		{
			name:    "an output schema whose flag the name rule would ask to rename",
			source:  `export const SaveOutputSchema = Schema.output({ success: Schema.boolean() }).description('a');`,
			outcome: []string{"loneBooleanOutcome success: Schema.boolean()"},
		},
		{
			name: "an output schema whose field is taken by reference",
			source: `import { PaymentFields } from './PaymentFields';
export const PayOutputSchema = Schema.output({ isSuccessful: PaymentFields.isSuccessful });`,
			outcome: []string{"loneBooleanOutcome isSuccessful: PaymentFields.isSuccessful"},
		},
		{
			name: "the builder imported by its own name, a flag that may be missing",
			source: `import { output as answer } from '@nexus/source/schema/Schema';
export const outputs = [answer({ isSuccessful: Schema.boolean().optional() })];`,
			outcome: []string{"loneBooleanOutcome isSuccessful: Schema.boolean().optional()"},
		},
		{
			name:    "what a function's Promise resolves to",
			source:  `export declare function save(): Promise<{ isSuccessful: boolean }>;`,
			outcome: []string{"loneBooleanOutcome isSuccessful: boolean"},
		},
		{
			name:    "a return type whose flag the name rule would ask to rename",
			source:  `export async function save(): Promise<{ success: boolean }> { return { success: true }; }`,
			outcome: []string{"loneBooleanOutcome success: boolean"},
		},
		{
			name:    "a method's, beside undefined",
			source:  `export interface StoreInterface { save(): Promise<{ isSuccessful: boolean } | undefined> }`,
			outcome: []string{"loneBooleanOutcome isSuccessful: boolean"},
		},
		{
			name:    "a callback's",
			source:  `export interface FormProperties { onSave: () => Promise<{ isSuccessful: boolean }> }`,
			outcome: []string{"loneBooleanOutcome isSuccessful: boolean"},
		},
		{
			name:    "a type named Result",
			source:  `export interface SaveResult { isSuccessful: boolean }`,
			outcome: []string{"loneBooleanOutcome isSuccessful: boolean"},
		},
	})
}

// A flag beside a companion is reported in an output and a return type too, so adding an error to a lone flag doesn't
// quiet it.
func TestConsistencyNoBooleanOutcomeReadsOutputsAndReturnTypes(test *testing.T) {
	test.Parallel()
	runBooleanOutcomeCases(test, []booleanOutcomeCase{
		{
			name:    "a promise named for state",
			source:  `export declare function saveState(): Promise<{ isSuccessful: boolean }>;`,
			outcome: []string{"loneBooleanOutcome isSuccessful: boolean"},
		},
		{
			name:    "a return type's isError beside a message",
			source:  `export declare function save(): Promise<{ isError: boolean; message?: string }>;`,
			outcome: []string{"booleanOutcome isError: boolean;"},
		},
		{
			name: "an output schema's isError beside a message",
			source: `export const SaveOutputSchema = Schema.output({
    isError: Schema.boolean(), message: Schema.string(),
});`,
			outcome: []string{"booleanOutcome isError: Schema.boolean()"},
		},
		{
			name:    "a return type whose every field may be missing",
			source:  `export declare function save(): Promise<{ success?: boolean; error?: string }>;`,
			outcome: []string{"booleanOutcome success?: boolean;"},
		},
		{
			name: "an output schema whose every field may be missing",
			source: `export const SaveOutputSchema = Schema.output({
    success: Schema.boolean().optional(), error: Schema.string().optional(),
});`,
			outcome: []string{"booleanOutcome success: Schema.boolean().optional()"},
		},
		{
			name: "an output schema",
			source: `export const UploadOutputSchema = Schema.output({
    hasFailed: Schema.boolean(), errorMessage: Schema.string(),
});`,
			outcome: []string{"booleanOutcome hasFailed: Schema.boolean()"},
		},
		{
			name: "an output schema whose other field is optional",
			source: `export const OrderOutputSchema = Schema.output({
    isSuccessful: Schema.boolean(), orderId: Schema.string().optional(), count: Schema.number().nullable(),
    errorMessage: Schema.string().optional(),
});`,
			outcome: []string{"booleanOutcome isSuccessful: Schema.boolean()"},
		},
		{
			name:    "a return type",
			source:  `export declare function save(): Promise<{ success: boolean; error?: string }>;`,
			outcome: []string{"booleanOutcome success: boolean;"},
		},
	})
}

// Each of these is ordinary state, or a shape whose naming isn't decided here. Where the flag is no question, the name
// rule asks for one, so nothing goes unsaid.
func TestConsistencyNoBooleanOutcomeLeavesOrdinaryState(test *testing.T) {
	test.Parallel()
	runBooleanOutcomeCases(test, []booleanOutcomeCase{
		{
			name: "a companion it inherits",
			source: `interface BaseReply { error?: string }
export interface SendReply extends BaseReply { isSuccessful: boolean }`,
		},
		{
			name:   "a thing with a method",
			source: `export interface Upload { hasFailed: boolean; errorMessage?: string; retry(): string | null }`,
		},
		{
			name:   "a thing with a function",
			source: `export interface Upload { hasFailed: boolean; errorMessage?: string; retry: () => void }`,
		},
		{
			name:   "a thing with an accessor",
			source: `export interface Asset { get path(): string; hasFailed: boolean; errorMessage?: string }`,
		},
		{
			name: "a thing by a method it inherits",
			source: `interface Closeable { close(): void }
export interface Channel extends Closeable { hasFailed: boolean; errorMessage?: string }`,
		},
		{
			name:   "a handler named for an error",
			source: `export interface UploadControls { hasFailed: boolean; clearError: () => void }`,
		},
		{
			name:   "a handler that may be missing",
			source: `export interface UploadControls { hasFailed: boolean; onError?: () => void }`,
		},
		{
			name:   "a method named error",
			source: `export interface BuildLog { hasFailed: boolean; error(message: string): void }`,
		},
		{
			name:   "a handler beside a companion",
			source: `export interface UploadControls { hasFailed: boolean; error?: string; clearError: () => void }`,
		},
		{
			name:   "a switch named for errors",
			source: `export interface LogView { hasFailed: boolean; showErrors: boolean }`,
		},
		{
			name:   "a switch that may be missing",
			source: `export interface LogView { hasFailed: boolean; showErrors?: boolean }`,
		},
		{
			name:     "two switches",
			source:   `export interface NotificationView { success: boolean; error: boolean }`,
			nameRule: []string{"stateQuestion success", "stateQuestion error"},
		},
		{
			name: "an output's switch named for errors",
			source: `export const LogOutputSchema = Schema.output({
    hasFailed: Schema.boolean(), showErrors: Schema.boolean(),
});`,
		},
		{
			name:   "a toast",
			source: `export interface Toast { isError: boolean; message: string }`,
		},
		{
			name:   "a text field",
			source: `export interface TextField { isError: boolean; value: string }`,
		},
		{
			name:     "a chart",
			source:   `export interface Chart { wasError: boolean; data: number[]; result?: string }`,
			nameRule: []string{"refusedWord wasError"},
		},
		{
			name:   "a change to a job",
			source: `export interface JobChanges { hasFailed?: boolean; errorMessage?: string }`,
		},
		{
			name:     "a filter for jobs",
			source:   `export interface JobFilter { failed?: boolean; reason?: string; before?: string }`,
			nameRule: []string{"stateQuestion failed"},
		},
		{
			name:   "a component's Props",
			source: `export interface BannerProps { hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a component's Props before its role suffix",
			source: `export interface ChipPropsInterface { hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "what a hook answers, named a Result",
			source: `export interface UseUploadResult { hasFailed: boolean; errorMessage?: string }`,
		},
		{
			name:   "what a hook answers, alone in a Result",
			source: `export interface UseSaveResult { hasFailed: boolean }`,
		},
		{
			name:   "a hook's own type",
			source: `export type UseUpload = () => { hasFailed: boolean; errorMessage?: string };`,
		},
		{
			name:   "a promised handle with a method",
			source: `export declare function open(): Promise<{ hasFailed: boolean; error?: string; close(): void }>;`,
		},
		{
			name:   "what a function answers at once",
			source: `export declare function selectUpload(store: string): { hasFailed: boolean; error?: string };`,
		},
		{
			name:   "a flag alone that a function answers at once",
			source: `export const readUpload = (): { hasFailed: boolean } | undefined => undefined;`,
		},
		{
			name:   "what a context holds",
			source: `export interface CheckoutContextValue { hasFailed: boolean; errorMessage: string | null }`,
		},
		{
			name:   "a context by its own name",
			source: `export type CheckoutContextType = { hasFailed: boolean; errorMessage?: string };`,
		},
		{
			name:   "a class with fields on it",
			source: `export interface PluginClass { new (): object; hasFailed: boolean; error?: Error }`,
		},
		{
			name:   "a function with fields on it",
			source: `export interface TrackedCall { (): void; hasFailed: boolean; error?: Error }`,
		},
		{
			name:   "a conversation",
			source: `export interface Conversation { messages: string[]; hasFailed: boolean; errorMessage?: string }`,
		},
		{
			name: "a Result's flag whose other piece holds more",
			source: `export interface MergeResult { isOk: boolean }
export interface MergeResult { commit: string }`,
		},
		{
			name: "a thing by its other piece",
			source: `export interface Parcel { id: string }
export interface Parcel { hasFailed: boolean; errorMessage?: string }`,
		},
		{
			name: "a name with nothing missing behind it",
			source: `type OrderId = string;
export interface PlacedOrder { hasFailed: boolean; orderId: OrderId; error?: string }`,
		},
		{
			name:     "a row whose flag is no question",
			source:   `export interface JobRow { id: string; succeeded: boolean }`,
			nameRule: []string{"stateQuestion succeeded"},
		},
		{
			name:   "a query's State",
			source: `export interface QueryState { isError: boolean; error: Error; data: string; isSuccess: boolean }`,
		},
		{
			name:   "a retry's State",
			source: `export interface RetryState { isError: boolean; failureReason: Error; failureCount: number }`,
		},
		{
			name:   "an error boundary's State",
			source: `export interface BoundaryState { hasError: boolean; error: Error }`,
		},
		{
			name:     "a toggle's State, alone",
			source:   `export interface ToggleState { succeeded: boolean }`,
			nameRule: []string{"stateQuestion succeeded"},
		},
		{
			name:   "a value of something, always there",
			source: `export interface Reading { isOk: boolean; maximumValue: number }`,
		},
		{
			name:   "a job, and how it stands",
			source: `export interface Job { id: string; startedAt: string; hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a job's row with no error",
			source: `export interface JobRow { id: string; hasSucceeded: boolean }`,
		},
		{
			name:     "a run whose flag is no question",
			source:   `export interface Run { startedAt: string; failed: boolean; error?: string }`,
			nameRule: []string{"stateQuestion failed"},
		},
		{
			name:     "a delivery whose flag is no question",
			source:   `export interface Delivery { id: string; success: boolean; error?: string }`,
			nameRule: []string{"stateQuestion success"},
		},
		{
			name:   "a step with a name",
			source: `export interface Step { name: string; hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a thing whose key is written in quotes",
			source: `export interface Step { 'step-name': string; hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a State",
			source: `export interface UploadState { hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a State before its role suffix",
			source: `export type UploadStateType = { hasFailed: boolean; errorMessage: string };`,
		},
		{
			name:   "TanStack Query's two sides of one settled state",
			source: `export interface QueryReply { isError: boolean; error?: Error; isSuccess: boolean }`,
		},
		{
			name:   "TanStack Query's loading",
			source: `export interface QueryReply { isError: boolean; error?: Error; isLoading?: boolean }`,
		},
		{
			name:   "TanStack Query's failure count",
			source: `export interface RetryReply { isError: boolean; failureReason: Error; failureCount: number }`,
		},
		{
			name:   "React's error boundary",
			source: `export interface BoundaryView { hasError: boolean; error: Error }`,
		},
		{
			name:   "a form's field",
			source: `export interface FormField { value: string; hasError: boolean; errorMessage?: string }`,
		},
		{
			name:   "a value of something",
			source: `export interface Reading { isOk: boolean; maximumValue?: number }`,
		},
		{
			name:   "a message of something",
			source: `export interface Thread { hasFailed: boolean; lastMessage?: string }`,
		},
		{
			name:   "a thing that has a code",
			source: `export interface Coupon { name: string; code: string; hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a code of something",
			source: `export interface Coupon { couponCode: string; hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a code beside a flag and no companion",
			source: `export interface Coupon { code: string; hasFailed: boolean }`,
		},
		{
			name:   "what a hook answers",
			source: `export declare function useUpload(): { hasFailed: boolean; errorMessage?: string };`,
		},
		{
			name:     "what a hook a const holds answers, alone",
			source:   `export const useSave = (): { success: boolean } => ({ success: true });`,
			nameRule: []string{"stateQuestion success"},
		},
		{
			name: "a thing by what it inherits",
			source: `interface Job { id: string }
export interface FailedJob extends Job { hasFailed: boolean; errorMessage: string }`,
		},
		{
			name: "a thing by what its second base inherits",
			source: `interface Job { id: string }
interface NightlyJob extends Job { note?: string }
interface Noted { note?: string }
export interface FailedJob extends Noted, NightlyJob { hasFailed: boolean; errorMessage: string }`,
		},
		{
			name: "a base that can't be resolved",
			source: `// @ts-ignore the module is missing, which is the row's point
import type { Job } from './Missing';
export interface FailedJob extends Job { hasFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a chat's messages",
			source: `export interface Thread { hasFailed: boolean; messages: string[] }`,
		},
		{
			name:   "how a part went",
			source: `export interface Upload { hasUploadFailed: boolean; errorMessage: string }`,
		},
		{
			name:   "a question about something else",
			source: `export interface FieldView { isValid: boolean; errorMessage: string }`,
		},
		{
			name:   "a component's properties",
			source: `export interface BannerProperties { isError: boolean; message: string }`,
		},
		{
			name:   "an External interface",
			source: `export interface ChargeExternalInterface { isSuccessful: boolean; errorMessage: string }`,
		},
		{
			name:   "a return type inside an External interface",
			source: `export interface StoreExternalInterface { save(): Promise<{ isSuccessful: boolean }> }`,
		},
		{
			name:   "an External schema",
			source: `export const ChargeExternalSchema = Schema.output({ isSuccessful: Schema.boolean() });`,
		},
		{
			name:     "a literal true",
			source:   `export interface FoundArm { success: true; value: string }`,
			nameRule: []string{"stateQuestion success"},
		},
		{
			name:     "a lone flag of a type that is no result",
			source:   `export interface ToggleView { succeeded: boolean }`,
			nameRule: []string{"stateQuestion succeeded"},
		},
		{
			name: "a Result whose other members are another's",
			source: `interface Named { name: string }
export interface SaveResult extends Named { isSuccessful: boolean }`,
		},
		{
			name:   "an object schema that is no output",
			source: `export const PaymentSchema = Schema.object({ isSuccessful: Schema.boolean() });`,
		},
		{
			name: "a job served as an output",
			source: `export const JobOutputSchema = Schema.output({
    id: Schema.string(), startedAt: Schema.instant(), hasFailed: Schema.boolean(), errorMessage: Schema.string(),
});`,
		},
		{
			name: "an output with a spread, whose fields aren't read",
			source: `import { PaymentFields } from './PaymentFields';
export const PayOutputSchema = Schema.output({
    ...PaymentFields, hasFailed: Schema.boolean(), errorMessage: Schema.string(),
});`,
		},
		{
			name:   "an output's flag that may be null",
			source: `export const PayOutputSchema = Schema.output({ isSuccessful: Schema.boolean().nullable() });`,
		},
		{
			name:   "an output's flag that is only ever true",
			source: `export const PayOutputSchema = Schema.output({ isSuccessful: Schema.literal(true) });`,
		},
		{
			name: "a look-alike of the output builder",
			source: `import * as Local from './LookAlikeSchema';
Local.output({ isSuccessful: Schema.boolean() });`,
		},
		{
			name:   "a job a function finds",
			source: `export declare function getJob(): Promise<{ id: string; hasFailed: boolean; error: string }>;`,
		},
		{
			name:   "a question a function answers",
			source: `export declare function canPost(): Promise<{ isAllowed: boolean }>;`,
		},
		{
			name: "what a function takes",
			source: `export declare function show<Shown extends { hasFailed: boolean }>(
    payment: { isFailed: boolean },
): Shown;`,
			nameRule: []string{"optionPlain isFailed"},
		},
		{
			name: "a Promise of our own",
			source: `interface Promise<Value> { held: Value }
export declare function save(): Promise<{ isSuccessful: boolean }>;`,
		},
		{
			name:   "a list of results",
			source: `export declare function saveAll(): Promise<{ isSuccessful: boolean }[]>;`,
		},
		{
			name:   "one arm of a union a function returns",
			source: `export declare function save(): { isSuccessful: boolean } | { orderId: string };`,
		},
		{
			name:   "a getter",
			source: `export class Payment { get last(): { isSuccessful: boolean } { return { isSuccessful: true }; } }`,
		},
	})
}

// A suggestion is made from the name a reader knows the shape by, its own or its function's.
func TestConsistencyNoBooleanOutcomeNamesTheShapeAndASuggestion(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		source string
		want   []string
	}{
		{"a function", `export declare function saveOrder(): Promise<{ isSuccessful: boolean }>;`,
			[]string{"the return type of saveOrder holds", "SaveOrderOutcomeType"}},
		{"an arrow a const holds", `export const saveOrder = async (): Promise<{ isOk: boolean }> => ({ isOk: true });`,
			[]string{"the return type of saveOrder holds", "SaveOrderOutcomeType"}},
		{"a function with no name", `export default async (): Promise<{ isOk: boolean }> => ({ isOk: true });`,
			[]string{"a function's return type holds"}},
		{"a schema", `export const SaveOutputSchema = Schema.output({ isSuccessful: Schema.boolean() });`,
			[]string{"schema SaveOutputSchema holds", "Suggested name: SaveOutcomeSchema."}},
		{"a schema with no name", `export const all = [Schema.output({ isSuccessful: Schema.boolean() })];`,
			[]string{"an output schema holds"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ConsistencyNoBooleanOutcome, fieldNameFixture(row.source), "subject.ts")
			rule_testing.ExpectFindings(test, result, "loneBooleanOutcome")
			for _, want := range row.want {
				if message := result.Diagnostics[0].Message.Description; !strings.Contains(message, want) {
					test.Errorf("got %q, want it to say %q", message, want)
				}
			}
		})
	}
}

// A type can say by its name that it is a state, unless the name says Result or Outcome, and what a function promises
// can be given such a type.
func TestConsistencyNoBooleanOutcomeSaysHowATypeIsNamedForAState(test *testing.T) {
	test.Parallel()
	const maybe = " says what something is now, and not how an operation went, "
	for _, row := range []struct {
		name   string
		source string
		advice string
	}{
		{"an interface", `export interface UploadSlice { hasFailed: boolean; errorMessage: string | null }`,
			" If `UploadSlice` says what something is now, and not how an operation went, end its name in State."},
		{"an alias", `export type UploadSlice = { hasFailed: boolean; errorMessage: string | null };`,
			" If `UploadSlice` says what something is now, and not how an operation went, end its name in State."},
		{"a type named Result", `export interface UploadResult { hasFailed: boolean; errorMessage?: string }`, ""},
		{"a return type", `export declare function save(): Promise<{ hasFailed: boolean; error?: string }>;`,
			" If what is promised says what something is now, and not how an operation went, " +
				"give it a type whose name ends in State."},
		{"a schema", `export const SaveOutput = Schema.output({
    hasFailed: Schema.boolean(), error: Schema.string(),
});`, ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ConsistencyNoBooleanOutcome, fieldNameFixture(row.source), "subject.ts")
			rule_testing.ExpectFindings(test, result, "booleanOutcome")
			message := result.Diagnostics[0].Message.Description
			if row.advice == "" && strings.Contains(message, maybe) {
				test.Errorf("got %q, want nothing said of State", message)
			}
			if row.advice != "" && !strings.HasSuffix(message, row.advice) {
				test.Errorf("got %q, want it to say %q", message, row.advice)
			}
		})
	}
}

// An interface is judged with the pieces another file declares, for a flag that would be alone and for the thing it
// describes.
func TestConsistencyNoBooleanOutcomeReadsAnInterfacesPiecesInOtherFiles(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		source string
		piece  string
	}{
		{"a flag alone", `export interface MergeResult { isOk: boolean }`, `interface MergeResult { commit: string }`},
		{"a thing", `export interface Parcel { isOk: boolean; error?: string }`, `interface Parcel { id: string }`},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := fieldNameFixture(row.source)
			files["Piece.ts"] = "export {};\ndeclare module './subject' {\n    " + row.piece + "\n}\n"
			result := rule_testing.RunTypedFiles(test, ConsistencyNoBooleanOutcome, files, "subject.ts")
			rule_testing.ExpectClean(test, result)
		})
	}
}

// Where there is no name to make a suggestion from, or the type has the one that would be suggested, the message ends
// without one.
func TestConsistencyNoBooleanOutcomeSuggestsOnlyANameItCanMake(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{"a default export", `export default async (): Promise<{ ok: boolean }> => ({ ok: true });`, ""},
		{"a default export with an error", `export default async (): Promise<{ ok: boolean; error?: string }> => ({
    ok: true,
});`, ""},
		{"a callback", `[1].map(async (): Promise<{ ok: boolean }> => ({ ok: true }));`, ""},
		{"a quoted method", `export declare class Post { 'send-now'(): Promise<{ ok: boolean }> }`, ""},
		{"a private method", `export class Post {
    async #send(): Promise<{ ok: boolean }> { return { ok: true }; }
}`, "SendOutcomeType"},
		{"a leading underscore", `export const _again = async (): Promise<{ ok: boolean }> => ({ ok: true });`,
			"AgainOutcomeType"},
		{"an Output", `export interface SaveOutput { ok: boolean; error?: string }`, "SaveOutcomeType"},
		{"an Outcome", `export interface SaveOutcome { ok: boolean }`, "SaveOutcomeType"},
		{"a schema", `export const SaveOutputSchema = Schema.output({ ok: Schema.boolean() });`, "SaveOutcomeSchema"},
		{"a schema named an Output", `export const SaveOutput = Schema.output({ ok: Schema.boolean() });`,
			"SaveOutcomeSchema"},
		{"a schema with an error", `export const SaveOutput = Schema.output({
    ok: Schema.boolean(), error: Schema.string(),
});`, "SaveOutcomeSchema"},
		{"a schema a function keeps", `export function read() {
    const saveOutput = Schema.output({ ok: Schema.boolean() });
    return saveOutput;
}`, "saveOutcomeSchema"},
		{"a schema already called so", `export const SaveOutcomeSchema = Schema.output({ ok: Schema.boolean() });`,
			""},
		{"the word Outcome alone", `export interface Outcome { ok: boolean }`, ""},
		{"the name it would suggest", `export type SaveOutcomeType = { ok: boolean; error?: string };`, ""},
		{"an interface already called so", `export interface SaveOutcomeType { ok: boolean }`, ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ConsistencyNoBooleanOutcome, fieldNameFixture(row.source), "subject.ts")
			if len(result.Diagnostics) != 1 {
				test.Fatalf("got %d findings, want 1", len(result.Diagnostics))
			}
			message := result.Diagnostics[0].Message.Description
			if row.want == "" && (strings.Contains(message, "Suggested name") || !strings.HasSuffix(message, ".")) {
				test.Errorf("got %q, want it to end without a suggestion", message)
			}
			if row.want != "" && !strings.Contains(message, " Suggested name: "+row.want+".") {
				test.Errorf("got %q, want it to suggest %s", message, row.want)
			}
		})
	}
}

// Without a checker an interface and an alias are judged, each by its own members, and a return type and a schema are
// not.
func TestConsistencyNoBooleanOutcomeJudgesDeclarationsWithoutAChecker(test *testing.T) {
	test.Parallel()
	result := rule_testing.Run(test, ConsistencyNoBooleanOutcome, outcomeFile,
		`interface Job { id: string }
export interface SaveReply extends Job { isSuccessful: boolean; errorMessage?: string }
export declare function save(): { isSuccessful: boolean };
export const SaveOutputSchema = Schema.output({ isSuccessful: Schema.boolean() });
`)
	rule_testing.ExpectFindings(test, result, "booleanOutcome")
}

// A project without strict null checks has no undefined in an optional field's type, so the field's `?` says it.
func TestConsistencyNoBooleanOutcomeReadsAnInheritedOptionalFieldWithoutStrictNullChecks(test *testing.T) {
	test.Parallel()
	files := fieldNameFixture(`interface BaseReply { orderId?: string }
export interface SendReply extends BaseReply { success: boolean; error?: string }`)
	files["tsconfig.json"] = strings.Replace(files["tsconfig.json"], `"strict": true`, `"strict": false`, 1)
	result := rule_testing.RunTypedFiles(test, ConsistencyNoBooleanOutcome, files, "subject.ts")
	rule_testing.ExpectFindings(test, result, "booleanOutcome")
}

// Without strict null checks a type leaves out the null it is written with, so the field is read as written.
func TestConsistencyNoBooleanOutcomeReadsAWrittenNullWithoutStrictNullChecks(test *testing.T) {
	test.Parallel()
	files := fieldNameFixture(`interface BaseReply { orderId: string | null }
export interface SendReply extends BaseReply { success: boolean; couponId: string | null; error?: string }`)
	files["tsconfig.json"] = strings.Replace(files["tsconfig.json"], `"strict": true`, `"strict": false`, 1)
	result := rule_testing.RunTypedFiles(test, ConsistencyNoBooleanOutcome, files, "subject.ts")
	rule_testing.ExpectFindings(test, result, "booleanOutcome")
}

// Without a checker each field is read as it is written.
func TestConsistencyNoBooleanOutcomeReadsWrittenFieldsWithoutAChecker(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		`export interface Upload { hasFailed: boolean; errorMessage?: string; retry(): string | null }`,
		`export interface Asset { get path(): string; hasFailed: boolean; errorMessage?: string }`,
		`export interface UploadControls { hasFailed: boolean; clearError?: () => void }`,
		`export interface LogView { hasFailed: boolean; showErrors: boolean }`,
		`export interface JobChanges { hasFailed?: boolean; errorMessage?: string }`,
	} {
		rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyNoBooleanOutcome, outcomeFile, source))
	}
	result := rule_testing.Run(test, ConsistencyNoBooleanOutcome, outcomeFile,
		`export interface StopReply { success: boolean; error?: string; orderId: string | null; retry?(): void }`)
	rule_testing.ExpectFindings(test, result, "booleanOutcome")
}
