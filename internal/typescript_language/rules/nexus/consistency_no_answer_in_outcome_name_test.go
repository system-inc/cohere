package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// answerNameOutcomes declares the marker the way Nexus does, beside the shapes its transports mark: a union held in
// TransportOutcomeType, an interface extending the marker and one extending that, and a request answering a Promise.
const answerNameOutcomes = `export interface TransportOutcomeInterface {}
export type TransportOutcomeType<Value> = Value & TransportOutcomeInterface;
export interface SuccessInterface<Value> { outcome: 'Success'; value: Value }
export interface FailureInterface { outcome: 'Failure'; message: string }
export type ApiOutcomeType<Value> = TransportOutcomeType<SuccessInterface<Value> | FailureInterface>;
export interface ServerResponseInterface extends TransportOutcomeInterface { status: number }
export interface StreamResponseInterface extends ServerResponseInterface { frames: string[] }
export interface FormAnswerInterface { text: string }
export declare function submitForm(text: string): Promise<ApiOutcomeType<FormAnswerInterface>>;
export declare function serve(path: string): ServerResponseInterface;
`

// answerNameConfiguration gives a row's program lib's DOM, which declares the platform's Response.
const answerNameConfiguration = `{ "compilerOptions": { "strict": true, "target": "ES2022", ` +
	`"lib": ["ES2022", "DOM"], "types": [] }, "include": ["**/*.ts"] }`

// answerNameFixture is the program every row runs in: the outcomes above, and a library that declares names of its own
// over an outcome it marks.
func answerNameFixture(source string) map[string]string {
	return map[string]string{
		"subject.ts":    source,
		"tsconfig.json": answerNameConfiguration,
		"node_modules/call-kit/index.d.ts": `export interface TransportOutcomeInterface {}
export interface SentInterface extends TransportOutcomeInterface { status: number }
export interface CallOptionsInterface {
    lastAnswer?: SentInterface;
}
export declare function send(url: string): SentInterface;
export declare function call(url: string, options?: CallOptionsInterface): void;
export interface CallerInterface {
    answered: SentInterface;
}
`,
		"outcomes.ts": answerNameOutcomes,
	}
}

// answerNameReports runs the rule on one row and gives its findings, each as its message id and the text of its range.
func answerNameReports(test *testing.T, source string) (rule_testing.Result, []string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoAnswerInOutcomeName,
		answerNameFixture(source),
		"subject.ts",
	)
	reported := []string{}
	for _, diagnostic := range result.Diagnostics {
		reported = append(reported, diagnostic.Message.Id+" "+
			strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
	}
	return result, reported
}

// answerNameCase is one row: its source and the findings it gives.
type answerNameCase struct {
	name   string
	source string
	want   []string
}

// runAnswerNameCases runs each row as its own parallel subtest, through ExpectFindings or ExpectClean so every row is
// a case the documentation can show.
func runAnswerNameCases(test *testing.T, cases []answerNameCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result, reported := answerNameReports(test, row.source)
			if !slices.Equal(reported, row.want) {
				test.Fatalf("got %q, want %q", reported, row.want)
			}
			if len(row.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			wantIds := []string{}
			for _, finding := range row.want {
				wantIds = append(wantIds, strings.Fields(finding)[0])
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// A name of ours that holds what a request came back as is reported wherever it is declared.
func TestConsistencyNoAnswerInOutcomeNameReportsANameHoldingAnOutcome(test *testing.T) {
	test.Parallel()
	runAnswerNameCases(test, []answerNameCase{
		{
			name: "a variable, inferred through a request's Promise, awaited or not",
			source: `import { submitForm } from './outcomes';
export async function send(): Promise<string> {
    const answered = await submitForm('yes');
    const answering = submitForm('no');
    const answeredAgain = await answering;
    return answered.outcome + answeredAgain.outcome;
}`,
			want: []string{
				"valueNamedAnswer answered",
				"valueNamedAnswer answering",
				"valueNamedAnswer answeredAgain",
			},
		},
		{
			name: "a parameter, annotated or typed by its callback",
			source: `import type { ApiOutcomeType, ServerResponseInterface } from './outcomes';
export function statusOf(answer: ServerResponseInterface): number { return answer.status; }
export function every(outcomes: ApiOutcomeType<string>[]): boolean {
    return outcomes.every((answer) => answer.outcome === 'Success');
}`,
			want: []string{"valueNamedAnswer answer", "valueNamedAnswer answer"},
		},
		{
			name: "a renaming binding and an array's",
			source: `import type { ServerResponseInterface } from './outcomes';
export function read(call: { response: ServerResponseInterface }, all: ServerResponseInterface[]): number {
    const { response: lastAnswer } = call;
    const [firstAnswer] = all;
    return lastAnswer.status + (firstAnswer?.status ?? 0);
}`,
			want: []string{"valueNamedAnswer lastAnswer", "valueNamedAnswer firstAnswer"},
		},
		{
			name: "a member, optional or null, a private field, an accessor and a parameter property",
			source: `import type { ServerResponseInterface } from './outcomes';
export interface CallInterface { lastAnswer?: ServerResponseInterface; firstAnswer: ServerResponseInterface | null }
export class Call {
    #answer: ServerResponseInterface | undefined;
    get currentAnswer(): ServerResponseInterface | undefined { return this.#answer; }
    set nextAnswer(value: ServerResponseInterface) { this.#answer = value; }
    constructor(private readonly openingAnswer: ServerResponseInterface) { this.#answer = this.openingAnswer; }
}`,
			want: []string{
				"valueNamedAnswer lastAnswer",
				"valueNamedAnswer firstAnswer",
				"valueNamedAnswer #answer",
				"valueNamedAnswer currentAnswer",
				"valueNamedAnswer nextAnswer",
				"valueNamedAnswer openingAnswer",
			},
		},
		{
			name: "a key of a literal nothing types, quoted or not",
			source: `import { serve } from './outcomes';
export const calls = {
    answer: serve('/'),
    'secondAnswer': serve('/'),
    ['thirdAnswer']: serve('/'),
    'x-answer': serve('/'),
};`,
			want: []string{
				"valueNamedAnswer answer",
				"valueNamedAnswer 'secondAnswer'",
				"valueNamedAnswer 'thirdAnswer'",
			},
		},
		{
			name: "each form of the word, anywhere in the name",
			source: `import { serve } from './outcomes';
export const answers = [serve('/')];
export const lastAnsweredCall = serve('/');
export const ANSWER_OF_SERVER = serve('/');`,
			want: []string{
				"valueNamedAnswer answers",
				"valueNamedAnswer lastAnsweredCall",
				"valueNamedAnswer ANSWER_OF_SERVER",
			},
		},
	})
}

// A type is an outcome through a base type, an implemented one, an intersection, a whole union, a constraint, a
// Promise and an array.
func TestConsistencyNoAnswerInOutcomeNameReadsAnOutcomeThroughItsType(test *testing.T) {
	test.Parallel()
	runAnswerNameCases(test, []answerNameCase{
		{
			name: "the marker itself, an interface that extends it, and one that extends that",
			source: `import type { ServerResponseInterface, StreamResponseInterface } from './outcomes';
import type { TransportOutcomeInterface } from './outcomes';
export declare const anyAnswer: TransportOutcomeInterface;
export declare const answer: ServerResponseInterface;
export declare const streamAnswer: StreamResponseInterface;`,
			want: []string{
				"valueNamedAnswer anyAnswer",
				"valueNamedAnswer answer",
				"valueNamedAnswer streamAnswer",
			},
		},
		{
			name: "a class that implements an outcome, a class extending it, and never the class itself",
			source: `import type { ServerResponseInterface } from './outcomes';
export class PageResponse implements ServerResponseInterface { status = 200; }
export class ErrorPageResponse extends PageResponse { reason = ''; }
export const answer = new PageResponse();
export const errorAnswer = new ErrorPageResponse();
export const answerClass = PageResponse;`,
			want: []string{"valueNamedAnswer answer", "valueNamedAnswer errorAnswer"},
		},
		{
			name: "a type of ours that extends the platform's Response and carries the marker",
			source: `import type { TransportOutcomeInterface } from './outcomes';
export interface PageResponseInterface extends Response, TransportOutcomeInterface { path: string }
export class CachedResponse extends Response implements TransportOutcomeInterface { age = 0; }
export declare const pageAnswer: PageResponseInterface;
export const cachedAnswer = new CachedResponse();`,
			want: []string{"valueNamedAnswer pageAnswer", "valueNamedAnswer cachedAnswer"},
		},
		{
			name: "any member of an intersection, and every member of a union",
			source: `import type { FormAnswerInterface } from './outcomes';
import type { ServerResponseInterface, StreamResponseInterface } from './outcomes';
export declare const signedAnswer: ServerResponseInterface & { signature: string };
export declare const eitherAnswer: ServerResponseInterface | StreamResponseInterface;
export declare const answerOrFetched: ServerResponseInterface | Response;
export declare const answerOrResponse: ServerResponseInterface | FormAnswerInterface;
export declare const answerOrText: string | ServerResponseInterface;`,
			want: []string{"valueNamedAnswer signedAnswer", "valueNamedAnswer eitherAnswer"},
		},
		{
			name: "undefined and null set aside, and nothing left once they are",
			source: `import type { ServerResponseInterface } from './outcomes';
export declare const answer: ServerResponseInterface | null | undefined;
export declare const noAnswer: null | undefined;
export declare const missingAnswer: undefined;`,
			want: []string{"valueNamedAnswer answer"},
		},
		{
			name: "one arm of an outcome, narrowed to it",
			source: `import { submitForm } from './outcomes';
export async function send(): Promise<string> {
    const sent = await submitForm('yes');
    if (sent.outcome === 'Failure') {
        const failedAnswer = sent;
        return failedAnswer.message;
    }
    return '';
}`,
			want: []string{"valueNamedAnswer failedAnswer"},
		},
		{
			name: "a type parameter's constraint, and one with none",
			source: `import type { ServerResponseInterface } from './outcomes';
export function read<Sent extends ServerResponseInterface, Other>(answer: Sent, otherAnswer: Other): Sent {
    void otherAnswer;
    return answer;
}`,
			want: []string{"valueNamedAnswer answer"},
		},
		{
			name: "an array, a tuple and a Promise, held in each other",
			source: `import type { ServerResponseInterface, StreamResponseInterface } from './outcomes';
export declare const answers: readonly ServerResponseInterface[];
export declare const answerPair: [ServerResponseInterface, StreamResponseInterface];
export declare const pendingAnswers: Promise<Promise<ServerResponseInterface>[]>;
export declare const answerWithPath: [ServerResponseInterface, string];
export declare const answersByPath: Map<string, ServerResponseInterface>;`,
			want: []string{
				"valueNamedAnswer answers",
				"valueNamedAnswer answerPair",
				"valueNamedAnswer pendingAnswers",
			},
		},
		{
			name: "a type that holds itself ends",
			source: `export interface AnswerTreeInterface extends Array<AnswerTreeInterface> { depth: number }
export type NestedAnswerType = string | NestedAnswerType[];
export declare const answerTree: AnswerTreeInterface;
export declare const nestedAnswer: NestedAnswerType;`,
			want: []string{},
		},
	})
}

// A function says what it does, so one whose outcome comes back keeps its name, however it is declared or held, and
// what it takes is judged as any parameter is.
func TestConsistencyNoAnswerInOutcomeNameLeavesFunctions(test *testing.T) {
	test.Parallel()
	runAnswerNameCases(test, []answerNameCase{
		{
			name: "a function that answers a form's question by a request",
			source: `import { submitForm } from './outcomes';
export function answerWith(time: string) { return submitForm(time); }
export async function answered(code: string) { return submitForm(code); }`,
			want: []string{},
		},
		{
			name: "a method, of a class, a type and a literal, and an overload",
			source: `import { serve, type ServerResponseInterface } from './outcomes';
export class Server { answer(path: string): ServerResponseInterface { return serve(path); } }
export interface ServerInterface {
    answer(path: string): ServerResponseInterface;
    answer(path: number): Response;
}
export const table = { answerNow() { return serve('/'); }, ['answerThen']() { return serve('/'); } };`,
			want: []string{},
		},
		{
			name: "a name that holds a function, and a list of them",
			source: `import { serve, type ServerResponseInterface } from './outcomes';
export interface CallInterface { onAnswer?: () => ServerResponseInterface }
export const answer = () => serve('/');
export const answerLater = async (path: string) => serve(path);
export const held = function answerAgain(): Response { return new Response(); };
export function first(answers: (() => Response)[], answerOf: () => Response): Response {
    const firstAnswer = answers[0];
    return firstAnswer ? firstAnswer() : answerOf();
}`,
			want: []string{},
		},
		{
			name: "a function's parameter that holds an outcome is judged, whatever the function is named",
			source: `import type { ServerResponseInterface } from './outcomes';
export function responseFromAnswer(answer: ServerResponseInterface): Response {
    return new Response(null, { status: answer.status });
}
export function onAnswer(response: ServerResponseInterface): void { void response; }`,
			want: []string{"valueNamedAnswer answer"},
		},
	})
}

// A true answer, a value an outcome holds, and a name with no word of ours in it give nothing.
func TestConsistencyNoAnswerInOutcomeNameLeavesTrueAnswers(test *testing.T) {
	test.Parallel()
	runAnswerNameCases(test, []answerNameCase{
		{
			name: "a success's output, and what a form, a ticket and a prompt hold",
			source: `import { submitForm, type FormAnswerInterface } from './outcomes';
export interface TicketInterface { answer: string; answeredAt?: Date; answers: FormAnswerInterface[] }
export async function send(promptAnswer: string): Promise<string> {
    const sent = await submitForm(promptAnswer);
    if (sent.outcome === 'Failure') { return sent.message; }
    const answer = sent.value;
    return answer.text;
}
export function answerPrompt(text: string): FormAnswerInterface { return { text }; }`,
			want: []string{},
		},
		{
			name: "an outcome with another name, and a word that only holds the letters",
			source: `import { serve } from './outcomes';
export const response = serve('/');
export const unanswered = serve('/');
export const answerer = serve('/');`,
			want: []string{},
		},
		{
			// It's the platform's type, and what a project calls one is its own word.
			name: "the platform's Response, and a type of ours that extends it with no marker",
			source: `export class CachedResponse extends Response { age = 0; }
export async function read(cachedAnswer: CachedResponse, answers: Response[]): Promise<boolean> {
    const answer = await fetch('/');
    return answer.ok && cachedAnswer.ok && answers.length > 0;
}`,
			want: []string{},
		},
		{
			name: "any, unknown and a let with no type at its declaration",
			source: `import { serve } from './outcomes';
export declare const answer: any;
export declare const otherAnswer: unknown;
export function read(): number { let lastAnswer; lastAnswer = serve('/'); return lastAnswer.status; }`,
			want: []string{},
		},
		{
			name: "a type's own name holds no value",
			source: `import type { ServerResponseInterface } from './outcomes';
export interface AnswerInterface extends ServerResponseInterface { path: string }
export type AnsweredType = ServerResponseInterface;
export class Answer implements ServerResponseInterface { status = 200; }`,
			want: []string{},
		},
		{
			name: "a same-named interface that is no marker",
			source: `export interface TransportOutcomeInterface { outcome: string }
export interface SentInterface extends TransportOutcomeInterface { path: string }
export declare const answer: SentInterface;`,
			want: []string{},
		},
	})
}

// A name someone else declares, and one that repeats a declaration of ours judged elsewhere, give nothing.
func TestConsistencyNoAnswerInOutcomeNameLeavesNamesDeclaredElsewhere(test *testing.T) {
	test.Parallel()
	runAnswerNameCases(test, []answerNameCase{
		{
			name: "a library's options passed, and its members implemented, beside a name of our own",
			source: `import { call, send, type CallerInterface } from 'call-kit';
call('/', { lastAnswer: send('/') });
export class Caller implements CallerInterface { answered = send('/'); }
export const sentAnswer = send('/');`,
			want: []string{"valueNamedAnswer sentAnswer"},
		},
		{
			name: "an External type's members, and its keys",
			source: `import { serve, type ServerResponseInterface } from './outcomes';
export interface CallExternalInterface { answer: ServerResponseInterface }
export const call: CallExternalInterface = { answer: serve('/') };`,
			want: []string{},
		},
		{
			name: "a member of ours is judged at its declaration, once",
			source: `import { serve, type ServerResponseInterface } from './outcomes';
export interface CallInterface { lastAnswer: ServerResponseInterface }
export interface WideCallInterface extends CallInterface { lastAnswer: ServerResponseInterface }
export class Call implements CallInterface { lastAnswer = serve('/'); }
export const call: CallInterface = { lastAnswer: serve('/') };
export function read({ lastAnswer }: CallInterface): number { return lastAnswer.status; }`,
			want: []string{"valueNamedAnswer lastAnswer"},
		},
		{
			name: "a member typed by reference under its source's name, alone, beside null and through NonNullable",
			source: `import type { ServerResponseInterface } from './outcomes';
export interface CallInterface { lastAnswer?: ServerResponseInterface }
export interface CopyInterface { lastAnswer: CallInterface['lastAnswer'] }
export interface NullCopyInterface { lastAnswer: CallInterface['lastAnswer'] | null }
export interface SentCopyInterface { lastAnswer: NonNullable<CallInterface['lastAnswer']> }`,
			want: []string{"valueNamedAnswer lastAnswer"},
		},
		{
			name: "a member typed by reference under a name of its own is judged by it",
			source: `import type { ServerResponseInterface } from './outcomes';
export interface CallInterface { response?: ServerResponseInterface }
export interface CopyInterface { answer: NonNullable<CallInterface['response']> }`,
			want: []string{"valueNamedAnswer answer"},
		},
		{
			name: "a NonNullable of our own is not followed",
			source: `import type { ServerResponseInterface } from './outcomes';
type NonNullable<Value> = Value;
export interface CallInterface { lastAnswer: ServerResponseInterface }
export interface CopyInterface { lastAnswer: NonNullable<CallInterface['lastAnswer']> }`,
			want: []string{"valueNamedAnswer lastAnswer", "valueNamedAnswer lastAnswer"},
		},
		{
			name: "a mapped type's keys are its own",
			source: `import { serve, type ServerResponseInterface } from './outcomes';
type StepType = 'firstAnswer' | 'lastAnswer';
export const responses: { [Step in StepType]: ServerResponseInterface } = {
    firstAnswer: serve('/'),
    lastAnswer: serve('/'),
};`,
			want: []string{},
		},
		{
			name: "a Record's keys name entries",
			source: `import { serve, type ServerResponseInterface } from './outcomes';
export const byQuestion: Record<string, ServerResponseInterface> = { firstAnswer: serve('/') };`,
			want: []string{},
		},
	})
}

// The message names the name and offers both words, and offers no edit, since which word fits is the author's to say.
func TestConsistencyNoAnswerInOutcomeNameOffersBothWords(test *testing.T) {
	test.Parallel()
	result, _ := answerNameReports(test, `import { serve } from './outcomes';
export const answered = serve('/');`)
	want := []string{
		`"answered" holds what a request came back as, and a request is responded to, not answered. Name it ` +
			`with "response" for what the other side sent back, or "outcome" for how the request ended. A form, ` +
			`a ticket or a prompt is what has an answer.`,
	}
	got := []string{}
	for _, diagnostic := range result.Diagnostics {
		got = append(got, diagnostic.Message.Description)
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Errorf("%q offers an edit, want none", diagnostic.Message.Description)
		}
	}
	if !slices.Equal(got, want) {
		test.Errorf("got %q, want %q", got, want)
	}
}
