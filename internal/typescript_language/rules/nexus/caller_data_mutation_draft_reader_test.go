package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationDraftPackage is a library that hands out drafts, typed as Redux Toolkit and Immer type theirs, with
// what else a library may say beside one. The `-` before `readonly` is what makes a draft of it.
const callerDataMutationDraftPackage = `declare module 'drafts' {
    type PrimitiveType = string | number | boolean | null | undefined;
    type IsPlainArray<T extends readonly any[]> = T extends readonly (infer U)[] ? U[] extends T ? true : false : false;
    type WritableNonArrayDraft<T> = {
        -readonly [K in keyof T]: T[K] extends infer V ? V extends object ? Draft<V> : V : never
    };
    type WritableDraft<T> = T extends readonly any[]
        ? number extends T['length']
            ? IsPlainArray<T> extends true ? Draft<T[number]>[] : WritableNonArrayDraft<T>
            : WritableNonArrayDraft<T>
        : WritableNonArrayDraft<T>;
    export type Draft<T> = T extends PrimitiveType ? T : T extends Function ? T
        : T extends ReadonlyMap<infer K, infer V> ? Map<Draft<K>, Draft<V>>
        : T extends ReadonlySet<infer V> ? Set<Draft<V>>
        : T extends object ? WritableDraft<T> : T;
    export type Immutable<T> = T extends PrimitiveType ? T : { readonly [K in keyof T]: Immutable<T[K]> };
    export type Writable<T> = { -readonly [K in keyof T]: T[K] };
    export type Producer<T> = (draft: Draft<T>) => Draft<T> | number | undefined;

    export interface PayloadAction<P = void> { payload: P; type: string }
    export type CaseReducer<S = any, A = { type: string }> = (state: Draft<S>, action: A) => S | void | Draft<S>;
    type CaseReducerWithPrepare<S, A> = { reducer: CaseReducer<S, A>; prepare(...given: any[]): { payload: any } };
    interface ReducerDefinition { _reducerDefinitionType: string }
    export type SliceCaseReducers<S> = Record<string, ReducerDefinition> |
        Record<string, CaseReducer<S, PayloadAction<any>> | CaseReducerWithPrepare<S, PayloadAction<any>>>;
    type Validated<S, R extends SliceCaseReducers<S>> = R & {
        [K in keyof R]: R[K] extends { reducer(state: S, action?: infer A): any }
            ? { prepare(...given: never[]): Omit<A, 'type'> } : {}
    };
    interface Creators<S> { reducer(step: CaseReducer<S, PayloadAction<any>>): CaseReducer<S, PayloadAction<any>> }
    interface SliceOptions<S, R extends SliceCaseReducers<S>> {
        name: string; initialState: S | (() => S); reducers: Validated<S, R> | ((creators: Creators<S>) => R);
    }
    export const createSlice: <S, R extends SliceCaseReducers<S>>(options: SliceOptions<S, R>) => { caseReducers: R };

    export function inOrder<S, R extends CaseReducer<S>[]>(state: S, reducers: R): R;
    export function reducersOf<S, R extends SliceCaseReducers<S>>(state: S, reducers: Validated<S, R>): R;
    export class Slice<S, R extends SliceCaseReducers<S>> { constructor(options: SliceOptions<S, R>); caseReducers: R }
    export function oneOf<S, F extends CaseReducer<S>>(state: S, options: { reducer: F }): F;
    export function inSteps<S>(state: S, steps: ((state: Draft<S>) => number)[]): S;
    export function named<S>(name: string, state: S, options: { step(state: Draft<S>): number }): S;
    export function mixed<S>(
        name: string, drafts: { step(state: Draft<S>): number }, plain: { state: S; step(state: S): number },
    ): S;
    export class Store<S> { constructor(options: { state: S; step(state: Draft<S>): number }); state: S }

    export function answers<S>(options: { state: S; step(state: S): Draft<S> | number }): S;
    export function beside<S>(options: { state: S; step(state: S, draft: Draft<S>): number }): S;
    export function usually<S, D = Draft<S>>(options: { state: S; step(state: D): number }): S;
    export function finished<S, D = Draft<S>>(options: { state: S; step(state: D): number }): D;
    export class Usual<S, D = Draft<S>> { constructor(options: { state: S; step(state: D): number }); state: S }
    export function silent<S>(options: { state: S; step(state: S) }): S;
    export function bare<S>(options: { state: S; step(state): S | number | void }): S;
    export function picked<S>(
        options: { state: S; step(state: Pick<S, keyof S>): Pick<S, keyof S> | number | void },
    ): S;
    export function begun<S, D = Draft<S>>(options: { state: D; step(state: D): number }): S;
    export function madeBy<S, D = Draft<S>>(options: { make(): D; step(state: D): number }): S;
    export function bound<D = Draft<object>, E extends D = D>(options: { state: E; step(state: D): number }): E;
    export function itself<S, D = D>(options: { state: S; step(state: D): number }): S;
    export function untold<S, D>(options: { state: S; step(state: D): number }): S;
    export type Taking = <D extends { tasks: unknown[] } = Draft<{ tasks: unknown[] }>>(state: D) => number;
    export function merged<S>(options: { state: S; step(state: S, next: S): S | number | void }): S;
    export function returned<S>(options: { state: S; step(state: S): S | number | undefined }): S;
    export function heard<S>(options: { state: S; step(state: S): number | void }): S;
    export function paged<S>(options: { state: S; step(states: S[]): S | S[] | number | void }): S;
    export const curried: {
        <F extends (...given: any[]) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): (state: S) => S;
        <S>(state: S, step: (state: Draft<S>) => number): S;
    };
    export const plainly: {
        <F extends (...given: any[]) => any>(step: F): F;
        <S>(step: (state: S) => number): (state: S) => S;
    };
    export const mostly: {
        <F extends (...given: any[]) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): (state: S) => S;
        <S>(step: (state: S) => number, name?: string): (state: S) => S;
    };
    export const twiceBound: {
        <F extends (...given: any[]) => any>(step: F): F;
        <F extends (...given: any[]) => any>(step: F, name?: string): F;
        <S>(step: (state: Draft<S>) => number): S;
    };
    export const orNothing: {
        <F extends (...given: any[]) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): S;
        (step: () => number): void;
    };
    export const listTaking: {
        <F extends (given: any[]) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): S;
    };
    export const untypedTaking: {
        <F extends (...given) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): S;
    };
    export const shaped: {
        <F extends (...given: { title: string; tasks: any[] }[]) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): S;
    };
    export const paired: {
        <F extends (...given: [{ title: string; tasks: any[] }]) => any>(step: F): F;
        <S>(step: (state: Draft<S>) => number): S;
    };
    export function change<S, D = Draft<S>>(state: S, step: (state: D) => void): S;
    export function look<S>(state: S, step: (state: S) => void): S;
    export function bounded<F extends (...given: any[]) => any>(step: F): F;
    export function build<S>(state: S, step: ((state: Draft<S>) => number) | (new (state: S) => object)): S;
    export function tied<S>(options: { state: S; step(this: Draft<S>, state: S): number }): S;
    export function either<S>(options: { state: S; step(state: S | Draft<S>): number }): S;
    export function eitherStep<S>(options: {
        state: S; step: { (state: Draft<S>): number } | { (state: S): number }
    }): S;
    export function listed<S>(options: { state: S; step(states: Draft<S>[]): number }): S;
    export function all<S>(options: { state: S; step(...states: Draft<S>[]): number }): S;
    type Held<T> = { [K in keyof T]: T[K] };
    export function held<S>(options: { state: S; step(state: Held<Draft<S>>): number }): S;
    export function frozen<S>(options: { state: S; step(state: Immutable<S>): number }): S;
    type Again<T> = T extends Function ? Again<string> : WritableNonArrayDraft<T>;
    export function again<S>(options: { state: S; step(state: Again<S>): number }): S;
    export function many<S>(...options: { state: S; step(state: Draft<S>): number }[]): S;
}
`

// callerDataMutationDraftImports are the names a row may use of the library, and the shapes of its state.
const callerDataMutationDraftImports = `import { createSlice, inOrder, reducersOf, Slice, oneOf } from 'drafts';
import { inSteps, named, mixed, Store } from 'drafts';
import { merged, returned, heard, paged, curried, plainly, mostly, bounded, change, look, build, tied } from 'drafts';
import * as bounds from 'drafts';
import { answers, beside, usually, begun, madeBy, bound, itself, untold } from 'drafts';
import { finished, Usual, silent, bare, picked } from 'drafts';
import { either, eitherStep, listed, all, held, frozen, again, many } from 'drafts';
import type { CaseReducer, Draft, PayloadAction, Producer, SliceCaseReducers, Taking, Writable } from 'drafts';
interface TaskType { id: string; done: boolean; tags: string[] }
interface BoardType { title: string; tasks: TaskType[] }
declare const board: BoardType;
declare const more: TaskType;
declare function use(value: unknown): void;
`

// callerDataMutationRunDraftRow runs a row's lines beside the library as it's given, held to what each finding covers.
func callerDataMutationRunDraftRow(test *testing.T, name string, library string, source string, want ...string) {
	test.Helper()
	test.Run(name, func(test *testing.T) {
		test.Parallel()
		files := contractMarkerProgram(map[string]string{
			correctnessNoCallerDataMutationFile: "import type { MutatedType } from './Markers';\n" +
				callerDataMutationDraftImports + source + "\n",
			correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
			"/repository/source/Drafts.d.ts":        library,
		})
		result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, files,
			correctnessNoCallerDataMutationFile)
		correctnessNoCallerDataMutationExpect(test, result, want...)
		if len(want) == 0 {
			rule_testing.ExpectClean(test, result)
		}
	})
}

// callerDataMutationSlice is a slice over a state, with one reducer as it's written.
func callerDataMutationSlice(state string, first string, reducer string) string {
	return "const initialState: " + state + " = " + first + ";\n" +
		"export const slice = createSlice({ name: 'board', initialState, reducers: { " + reducer + " } });"
}

// TestALibrarysDraftMayBeWrittenTo: a library hands its draft over to be written to, whatever the state is and however
// the function is written (#90sahcq). Each row is run a second time over the same library without the `-` before
// `readonly`, which then hands over the state itself, and the write is reported.
func TestALibrarysDraftMayBeWrittenTo(test *testing.T) {
	test.Parallel()
	const empty = "{ title: '', tasks: [] }"
	added := func(state string, first string, write string) string {
		return callerDataMutationSlice(state, first, "added(state, action: PayloadAction<TaskType>) { "+
			""+write+" return; }")
	}
	inBoard := func(reducer string) string { return callerDataMutationSlice("BoardType", empty, reducer) }
	const push = "state.tasks.push"
	for name, row := range map[string]struct{ source, reported string }{
		"a state that is an object": {added("BoardType", empty, "state.tasks.push(action.payload);"), push},
		"a property of the state":   {added("BoardType", empty, "state.title = action.payload.id;"), "state.title"},
		"a state with fields that can only be read": {
			added("{ readonly title: string; readonly tasks: readonly TaskType[] }", empty,
				"state.title = ''; state.tasks.push(action.payload);"), "state.title",
		},
		"a state that is a list": {added("TaskType[]", "[]", "state.push(action.payload);"), "state.push"},
		"an element of a list":   {added("TaskType[]", "[]", "state[0]!.done = true;"), "state[0]!.done"},
		"a list of strings":      {added("string[]", "[]", "state.push(action.payload.id);"), "state.push"},
		"a list of lists":        {added("TaskType[][]", "[]", "state[0]!.push(action.payload);"), "state[0]!.push"},
		"a tuple": {
			added("[TaskType[], number]", "[[], 0]", "state[0].push(action.payload);"), "state[0].push",
		},
		"a Map": {
			added("Map<string, TaskType>", "new Map()", "state.set(action.payload.id, action.payload);"), "state.set",
		},
		"a Set": {added("Set<string>", "new Set()", "state.add(action.payload.id);"), "state.add"},
		"a state or nothing": {
			added("BoardType | null", "null as BoardType | null", "if(state) state.tasks.push(action.payload);"), push,
		},
		"a list or nothing": {
			added("TaskType[] | null", "null as TaskType[] | null", "if(state) state.push(action.payload);"),
			"state.push",
		},
		"a state of two shapes": {
			added("{ kind: 'a'; tasks: TaskType[] } | { kind: 'b' }", "{ kind: 'b' } as { kind: 'a'; "+
				"tasks: TaskType[] } | { kind: 'b' }",
				"if(state.kind === 'a') state.tasks.push(action.payload);"), push,
		},
		"a table, typed by hand": {
			callerDataMutationSlice("Record<string, TaskType>", "{}",
				"added(state: Record<string, TaskType>, action: PayloadAction<TaskType>) { "+
					"state[action.payload.id] = action.payload; }"),
			"state[action.payload.id]",
		},

		"a method, typed by hand": {inBoard("added(state: BoardType) { state.tasks.push(more); }"), push},
		"a list, typed by hand": {
			callerDataMutationSlice("TaskType[]", "[]", "added(state: TaskType[]) { state.push(more); }"), "state.push",
		},
		"an arrow":                {inBoard("added: (state) => { state.tasks.push(more); }"), push},
		"an arrow, typed by hand": {inBoard("added: (state: BoardType) => { state.tasks.push(more); }"), push},
		"an arrow in parentheses": {inBoard("added: ((state: BoardType) => { state.tasks.push(more); })"), push},
		"a function expression":   {inBoard("added: function(state) { state.tasks.push(more); }"), push},
		"a name in quotes":        {inBoard("'board/added'(state: BoardType) { state.tasks.push(more); }"), push},
		"a part that a pattern takes": {
			inBoard("added({ tasks }) { tasks.push(more); }"), "tasks.push",
		},
		"a reducer beside its prepare": {
			inBoard("added: { reducer(state: BoardType, action: PayloadAction<TaskType>) { " +
				"state.tasks.push(action.payload); }, " +
				"prepare: (id: string) => ({ payload: { id, done: false, tags: [] as string[] } }) }"), push,
		},
		"one that says what it takes as `this`": {
			inBoard("added(this: void, state: BoardType) { state.tasks.push(more); }"), push,
		},
		"options that satisfy a type": {
			"export const slice = createSlice({ name: 'board', initialState: board, reducers: { " +
				"added(state: BoardType) { state.tasks.push(more); } } satisfies Record<string, unknown> " +
				"});", push,
		},
		"a list of reducers that keep their own types": {
			"export const kept = inOrder(board, [(state: BoardType) => { state.tasks.push(more); }]);", push,
		},
		"reducers that aren't the first argument": {
			"export const kept = reducersOf(board, { added(state: BoardType) { state.tasks.push(more); } });", push,
		},
		"one reducer that keeps its own type": {
			"export const kept = oneOf(board, { reducer(state: BoardType) { state.tasks.push(more); } });", push,
		},
		"reducers handed to a class": {
			"export const kept = new Slice({ name: 'board', initialState: board, " +
				"reducers: { added(state: BoardType) { state.tasks.push(more); } } });", push,
		},
		"a list of steps": {
			"export const next = inSteps(board, [(state: BoardType) => state.tasks.push(more)]);", push,
		},
		"options that aren't the first argument": {
			"export const next = named('board', board, { step: (state: BoardType) => state.tasks.push(more) });", push,
		},
		"options among any number": {
			"export const next = many({ state: board, step: (state) => state.tasks.length }, " +
				"{ state: board, step: (state: BoardType) => state.tasks.push(more) });", push,
		},
		"a type that names itself on the way": {
			"export const next = again({ state: board, step: (state: BoardType) => state.tasks.push(more) });", push,
		},
		"a draft that a type parameter stands for": {
			"export const next = usually({ state: board, step(state: BoardType) { return state.tasks.push(more); } });",
			push,
		},
		"a draft that a type parameter stands for, given back": {
			"export const next = finished({ state: board, step(state: BoardType) { " +
				"return state.tasks.push(more); } });", push,
		},
		"options handed to a class": {
			"export const store = new Store({ state: board, step: (state: BoardType) => " +
				"state.tasks.push(more) });", push,
		},

		"a named reducer with the library's type": {
			"export const added: CaseReducer<BoardType> = (state) => { state.tasks.push(more); return state; };", push,
		},
		"a named reducer of a list": {
			"export const added: CaseReducer<TaskType[]> = (state) => { state.push(more); return state; " +
				"};", "state.push",
		},
		"a named reducer, typed by hand": {
			"export const added: Producer<BoardType> = (state: BoardType) => state.tasks.push(more);", push,
		},
		"a table of the library's type": {
			"export const steps: Record<string, Producer<TaskType[]>> = { added(state) { return state.push(more); } };",
			"state.push",
		},
		"a parameter with the library's type": {
			"export function add(state: Draft<BoardType>): number { return state.tasks.push(more); }", push,
		},
		"a parameter that is a list, with the library's type": {
			"export function add(state: Draft<TaskType[]> | undefined): number { " +
				"return state ? state.push(more) : 0; }",
			"state.push",
		},
		"a parameter with an alias for the library's type": {
			"type BoardDraftType = (Draft<BoardType>);\n" +
				"export function add(state: BoardDraftType | null): number { return state!.tasks.push(more); }",
			"state!.tasks.push",
		},
		// Nobody made a draft here: the value is the caller's. Whoever writes this type says that they'll write to it,
		// as one who writes MutatedType does.
		"a parameter with a package's type that makes anything writable": {
			"export function close(state: Writable<BoardType>): number { return state.tasks.push(more); }", push,
		},
		"handed to a helper": {
			"function add(tasks: TaskType[]): number { return tasks.push(more); }\n" +
				inBoard("added(state: BoardType) { add(state.tasks); }"), "call add(state.tasks)",
		},
		"handed to a helper with the library's type": {
			"function add(state: Draft<BoardType>): number { return state.tasks.push(more); }\n" +
				inBoard("added(state) { add(state); }"), "call add(state)",
		},
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, row.source)
		callerDataMutationRunDraftRow(test, name+", which is the state itself",
			strings.ReplaceAll(callerDataMutationDraftPackage, "-readonly", ""), row.source, row.reported)
	}
}

// TestWhatIsNoDraftIsStillReported: a library that names a draft somewhere and hands this parameter something else, a
// type of the project's own, what stands beside a draft, and a draft's helper that is handed a caller's own data
// (#90sahcq).
func TestWhatIsNoDraftIsStillReported(test *testing.T) {
	test.Parallel()
	const push = "state.tasks.push"
	const step = "{ state: board, step(state: BoardType) { return state.tasks.push(more); } }"
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"a draft that is given back":                      {"answers(" + step + ");", []string{push}},
		"a draft beside it":                               {"beside(" + step + ");", []string{push}},
		"a type parameter that the caller's own state is": {"begun(" + step + ");", []string{push}},
		"a type parameter that another function makes": {
			"madeBy({ make: () => board, step(state: BoardType) { return state.tasks.push(more); } });", []string{push},
		},
		"a type parameter that bounds the state": {
			"bound(" + step + ");", []string{push},
		},
		"a type parameter that stands for itself":  {"itself(" + step + ");", []string{push}},
		"a type parameter that stands for nothing": {"untold(" + step + ");", []string{push}},
		"a type parameter of a class": {
			"export const usual = new Usual({ state: board, step(state: BoardType) { return state.tasks.push(more); " +
				"} });", []string{push},
		},
		"a type parameter of the project's own function": {
			"declare function own<S, D = Draft<S>>(options: { state: S; step(state: D): number }): S;\n" +
				"own(" + step + ");", []string{push},
		},
		"a type parameter that whoever calls the function picks": {
			"export const take: Taking = (state: { tasks: unknown[] }) => state.tasks.push(more);", []string{push},
		},
		"a draft or the state":          {"either(" + step + ");", []string{push}},
		"a step that may take either":   {"eitherStep(" + step + ");", []string{push}},
		"a draft in another type":       {"held(" + step + ");", []string{push}},
		"a state that can only be read": {"frozen(" + step + ");", []string{push}},
		"a draft that is handed over as `this`": {
			"tied(" + step + ");", []string{push},
		},
		"a draft or a word": {
			"export function add(state: Draft<BoardType> | 'none'): number { " +
				"return state === 'none' ? 0 : state.tasks.push(more); }", []string{push},
		},
		"a type that names itself": {
			"type AgainType<T> = T extends string ? AgainType<number> : T;\n" +
				"export function add(state: AgainType<BoardType>): number { return state.tasks.push(more); }",
			[]string{push},
		},
		"a class, where a function would be handed a draft": {
			"class Added { constructor(state: BoardType) { state.tasks.push(more); } }\nbuild(board, Added);",
			[]string{push},
		},
		"a function with no name": {
			"export default function(state: BoardType): number { return state.tasks.push(more); }", []string{push},
		},
		"a list the library made of them": {"listed({ state: board, step: (states: BoardType[]) => " +
			"states.push(board) });", []string{"states.push"}},
		"the draft beside it, and the state": {
			"beside({ state: board, step(state: BoardType, draft) { " +
				"return draft.tasks.push(more) + state.tasks.push(more); } });",
			[]string{push},
		},
		// Which parameter an argument goes to isn't asked past a spread.
		"options after a spread": {
			"declare const given: [string, BoardType];\n" +
				"export const next = named(...given, { step: (state: BoardType) => state.tasks.push(more) });",
			[]string{push},
		},
		"a plain state after a spread that hands over a draft's options": {
			"declare const given: [string, { step(state: BoardType): number }];\n" +
				"mixed(...given, { state: board, step(state: BoardType) { return state.tasks.push(more); } " +
				"});", []string{push},
		},
		"under a name that's worked out": {
			"declare const key: 'added';\n" + callerDataMutationSlice("BoardType", "{ title: '', tasks: [] }",
				"[key](state: BoardType) { state.tasks.push(more); return state; }"), []string{push},
		},

		"what an action holds, taken by a pattern": {
			callerDataMutationSlice("BoardType", "{ title: '', tasks: [] }", "added(state: BoardType, { "+
				"payload }: PayloadAction<TaskType>) "+
				"{ state.tasks.push(payload); payload.tags.push('new'); }"), []string{"payload.tags.push"},
		},
		"what an action of the project's holds": {
			callerDataMutationSlice("BoardType", "{ title: '', tasks: [] }", "added(state: BoardType, action: { "+
				"payload: TaskType; type: string }) "+
				"{ state.tasks.push(action.payload); action.payload.tags.push('new'); "+
				"}"), []string{"action.payload.tags.push"},
		},
		"a helper handed the draft and what an action holds": {
			"function add(state: BoardType, task: TaskType): number { task.tags.push('new'); " +
				"return state.tasks.push(task); }\n" +
				callerDataMutationSlice("BoardType", "{ title: '', tasks: [] }",
					"added(state: BoardType, { payload }: PayloadAction<TaskType>) { add(state, payload); }"),
			[]string{"call add(state, payload)"},
		},
		"a draft's helper, handed a caller's own": {
			"function add(state: Draft<BoardType>): number { return state.tasks.push(more); }\n" +
				"export function added(plan: BoardType): BoardType { add(plan); return plan; " +
				"}", []string{"call add(plan)"},
		},
		"a named reducer that only the file calls, handed a caller's own": {
			"const add: Producer<BoardType> = (state) => state.tasks.push(more);\n" +
				"export function added(plan: BoardType): BoardType { add(plan); return plan; " +
				"}", []string{"call add(plan)"},
		},

		"what an action holds, where a reducer takes all together": {
			callerDataMutationSlice("BoardType", "{ title: '', tasks: [] }",
				"added(...given: [BoardType, { payload: TaskType; type: string }]) "+
					"{ given[1].payload.tags.push('new'); }"),
			[]string{"given[1].payload.tags.push"},
		},
		"options handed to something nobody typed": {
			"declare const loose: any;\nloose(" + step + ");", []string{push},
		},

		"a type of the project's own": {
			"type WritableType<Value> = { -readonly [Key in keyof Value]: Value[Key] };\n" +
				"export function add(state: WritableType<BoardType>): number { return state.tasks.push(more); " +
				"}", []string{push},
		},
		"a type of the project's own, wanted in its place": {
			"type WritableType<Value> = { -readonly [Key in keyof Value]: Value[Key] };\n" +
				"export const steps: Record<string, (state: WritableType<BoardType>) => number> = { add(state) { " +
				"return state.tasks.push(more); } };",
			[]string{push},
		},
		"an object of the project's own": {
			"export const steps = { add(state: BoardType): number { return state.tasks.push(more); } " +
				"};", []string{push},
		},
		"a class of the project's own": {
			"export class Steps { add(state: BoardType): number { return state.tasks.push(more); } }", []string{push},
		},
		"an alias that leads back to itself": {
			"type LoopType = LoopType[] | BoardType;\n" +
				"export function add(state: LoopType & BoardType): number { return state.tasks.push(more); " +
				"}", []string{push},
		},
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, row.source, row.want...)
	}
	// The overload that's chosen says that it hands over a list, so what the other one does isn't asked.
	// A rest parameter gathers what it's handed, the draft among it, and which of it is the draft isn't followed.
	callerDataMutationRunDraftRow(test, "all that a named step is handed", callerDataMutationDraftPackage,
		"function added(...states: BoardType[]): number { return states[0]!.tasks.push(more); }\n"+
			"inSteps(board, [added]);", "states[0]!.tasks.push")
	callerDataMutationRunDraftRow(test, "a list, where another overload hands over a draft",
		callerDataMutationDraftPackage, "function added(state: TaskType[]): number { return state.push(more); }\n"+
			"bounds.listTaking(added);", "state.push")
	callerDataMutationRunDraftRow(test, "a list of every draft", callerDataMutationDraftPackage,
		"all({ state: board, step: (...states) => { states[0]!.tasks.push(more); return 1; } "+
			"});", "states[0]!.tasks.push")
}

// TestWhatALibraryTakesBackOrNothing: a library that takes back what it handed over, or `void`, has the function change
// that, as Redux Toolkit's `merge` does (#90sahcq). Only the first thing it hands over, and only where giving nothing
// back is `void`: `undefined` is given back as a value.
func TestWhatALibraryTakesBackOrNothing(test *testing.T) {
	test.Parallel()
	const push = "state.tasks.push"
	const step = "{ state: board, step(state: BoardType) { return state.tasks.push(more); } }"
	const added = "function added(state: BoardType): number { return state.tasks.push(more); }\n"
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"the state or nothing": {"merged(" + step + ");", nil},
		"the state or nothing, from a function that gives nothing back": {
			"merged({ state: board, step(state, next) { state.tasks.push(...next.tasks); } });", nil,
		},
		"the state or nothing, by its name": {added + "merged({ state: board, step: added });", nil},
		"the state or nothing, by its name, and called by hand": {
			added + "merged({ state: board, step: added });\n" +
				"export function planned(plan: BoardType): BoardType { added(plan); return plan; }", []string{push},
		},
		"what's handed over beside the state": {
			"merged({ state: board, step(state, next) { next.tasks.push(more); state.title = next.title; } });",
			[]string{"next.tasks.push"},
		},
		"the state or undefined":    {"returned(" + step + ");", []string{push}},
		"something else or nothing": {"heard(" + step + ");", []string{push}},
		"a list or nothing": {
			"paged({ state: board, step(states: BoardType[]) { return states.push(board); } });",
			[]string{"states.push"},
		},
		"where the library doesn't say what it takes back": {"silent(" + step + ");", []string{push}},
		"where the library doesn't say what it hands over": {"bare(" + step + ");", []string{push}},
		"more than a name, or nothing":                     {"picked(" + step + ");", []string{push}},
		"a type of the project's own": {
			"declare function own(options: { step(state: BoardType): BoardType | number | void }): void;\n" +
				"own({ step(state: BoardType) { return state.tasks.push(more); } });", []string{push},
		},
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, row.source, row.want...)
	}
}

// TestAReducerPutInByItsName: a function whose name stands only where a library hands over a draft is handed one
// (#90sahcq). Each quiet row has a twin whose function is also called by hand, with a caller's own data.
func TestAReducerPutInByItsName(test *testing.T) {
	test.Parallel()
	const added = "function added(state: BoardType): number { return state.tasks.push(more); }\n"
	const arrow = "const added = (state: BoardType): number => state.tasks.push(more);\n"
	const reducer = "function added(state: BoardType): void { state.tasks.push(more); }\n"
	const table = "const steps: Record<string, Producer<BoardType>> = "
	const byHand = "\nexport function planned(plan: BoardType): BoardType { added(plan); return plan; }"
	written := []string{"state.tasks.push"}
	for name, source := range map[string]string{
		"a function, by its name":                             added + "inSteps(board, [added]);",
		"an arrow, by its name":                               arrow + "inSteps(board, [added]);",
		"in options, by its name":                             added + "named('board', board, { step: added });",
		"where a type parameter stands for the draft":         added + "usually({ state: board, step: added });",
		"where only another overload says what it hands over": added + "curried(added);",
		"where two overloads take any function":               added + "bounds.twiceBound(added);",
		"among reducers, under its name": reducer +
			"createSlice({ name: 'board', initialState: board, reducers: { added } });",
		"among reducers, under another one": "const added = " +
			"(state: BoardType): void => { state.tasks.push(more); };\n" +
			"createSlice({ name: 'board', initialState: board, reducers: { put: added } });",
		"in a table of the library's": added + table + "{ added }; export { steps };",
		"as the library's type":       added + "export const step: Producer<BoardType> = added;",
		"in two places": reducer + "createSlice({ name: 'board', initialState: board, reducers: { added } });\n" +
			"createSlice({ name: 'other', initialState: board, reducers: { put: added } });",
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, source)
		callerDataMutationRunDraftRow(test, name+", "+
			"and called by hand", callerDataMutationDraftPackage, source+byHand, written...)
	}
	const step = "inSteps(board, [added]);\n"
	for name, source := range map[string]string{
		"and called with another's draft": added + step + "inSteps(board, [(state) => added(state)]);",
		"and called with another's draft that is typed by hand": added + step +
			"inSteps(board, [(state: BoardType) => added(state)]);",
		"and called by a function that is only handed drafts": added + step +
			"function put(state: BoardType): number { return added(state); }\ninSteps(board, [put]);",
		"and called with a draft that a callback is handed": added + step +
			"change(board, (state) => { added(state); });",
		"and called with each of a draft's parts": "function close(task: TaskType): number { task.done = true; " +
			"return 1; }\ninSteps(more, [close]);\n" +
			"change(board, (state) => { state.tasks.forEach((task) => close(task)); });",
		"and called by itself": "function added(state: BoardType): number { state.tasks.push(more); " +
			"return state.title ? 0 : added(state); }\n" + step,
		"and called with a part of another's draft": "function added(tasks: TaskType[]): number { " +
			"return tasks.push(more); }\ninSteps(board.tasks, [added]);\n" +
			"inSteps(board, [(state) => added(state.tasks)]);",
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, source)
	}
	const planned = "export function planned(plan: BoardType, isNew: boolean): BoardType { "
	for name, source := range map[string]string{
		"and called with a draft or a caller's own": added + step + planned +
			"inSteps(board, [(state) => added(isNew ? state : plan)]); return plan; }",
		"and called by a function that is handed a caller's own": added + step +
			"function put(state: BoardType): number { return added(state); }\ninSteps(board, [put]);\n" +
			planned + "put(plan); return plan; }",
		"and called by an exported one, before one that is handed a draft": added + step +
			"export function put(state: BoardType): number { return added(state); }\n" +
			"inSteps(board, [(state) => added(state)]);",
		"and called by an exported one, after one that is handed a draft": added + step +
			"inSteps(board, [(state) => added(state)]);\n" +
			"export function put(state: BoardType): number { return added(state); }",
		"as a method that a decorator may take the place of, and no library's": "declare function log(value: " +
			"unknown, context: unknown): void;\nexport class Steps { @log private add(state: BoardType): number { " +
			"return state.tasks.push(more); } run(plan: BoardType): number { return this.add(plan); } }",
		"and called with a copy of a caller's own": added + step + planned + "added({ ...plan }); return plan; }",
		"and called with what a callback is handed that's no draft": added + step +
			"look(board, (state) => { added(state); });",
		"and called with something new": added + step +
			"export function made(): number { return added({ title: '', tasks: board.tasks }); }",
		"handed on elsewhere as well": added + "inSteps(board, [added]); use(added);",
		"exported":                    "export " + added + "inSteps(board, [added]);",
		"exported further down":       added + "inSteps(board, [added]); export { added };",
		"in a plain table":            added + "export const steps = { added };",
		"where another overload hands over the state itself": added + "plainly(added);",
		"where one of two other overloads does":              added + "mostly(added);",
		"where nothing says what it's handed":                added + "bounded(added);",
		"where another overload hands over nothing":          added + "bounds.orNothing(added);",
		"where the overload takes functions of one shape":    added + "bounds.shaped(added);",
		"where the overload takes a tuple":                   added + "bounds.paired(added);",
		"where the overload doesn't say what it takes":       added + "bounds.untypedTaking(added);",
		"to a library that hands over the state itself":      added + "answers({ state: board, step: added });",
		"one that is wanted nowhere": "export default (state: BoardType): number => " +
			"state.tasks.push(more);",
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, source, written...)
	}
}

// TestARecipeCalledWithinAnother: a recipe that is given to a library by its name, and called in the file as well, is
// judged there by what the call hands over: a draft, or anything found in one (#90sahcq).
func TestARecipeCalledWithinAnother(test *testing.T) {
	test.Parallel()
	const tree = "interface TreeType { open: boolean; kids: TreeType[] }\ndeclare const tree: TreeType;\n"
	const shut = tree + "function shut(node: TreeType): number { node.open = false; return 1; }\n" +
		"change(tree, shut);\n"
	written := []string{"node.open"}
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"on the whole draft":  {shut + "change(tree, (draft) => { shut(draft); });", nil},
		"on a part of it":     {shut + "change(tree, (draft) => { shut(draft.kids[0]!); });", nil},
		"on an item found in": {shut + "change(tree, (draft) => { shut(draft.kids.find((kid) => kid.open)!); });", nil},
		"on an item found in it, under a name": {
			shut + "change(tree, (draft) => { const kid = draft.kids.find((one) => one.open); if(kid) shut(kid); });",
			nil,
		},
		"in a loop over it": {
			shut + "change(tree, (draft) => { for(const kid of draft.kids) shut(kid); });", nil,
		},
		"by a callback for each of its items": {
			shut + "change(tree, (draft) => { draft.kids.forEach((kid) => shut(kid)); });", nil,
		},
		"by its name for each of its items": {
			shut + "change(tree, (draft) => { draft.kids.forEach(shut); });", nil,
		},
		"by its name for some of its items": {
			shut + "change(tree, (draft) => { draft.kids.filter((kid) => kid.open).forEach(shut); });", nil,
		},
		"from another named recipe": {
			shut + "function reset(node: TreeType): number { return shut(node); }\nchange(tree, reset);", nil,
		},
		"by itself, down a tree": {
			tree + "function shut(node: TreeType): number { node.open = false; " +
				"for(const kid of node.kids) shut(kid); return 1; }\nchange(tree, shut);", nil,
		},
		// `reset` is judged at its call, where a callback's parameter says nothing, and is then asked who hands it on,
		// where that parameter is the answer. What `kid` holds is kept for each of the two by itself.
		"through a helper that writes as well, by a name given twice": {
			tree + "function reset(node: TreeType): number { node.open = false; return shut(node); }\n" +
				"function shut(node: TreeType): number { node.open = false; return 1; }\nchange(tree, shut);\n" +
				"change(tree, (draft) => { let kid = draft.kids[0]!; if(kid.open) kid = draft.kids[1]!; " +
				"reset(kid); });", nil,
		},
		"by one that it calls itself": {
			tree + "function shut(node: TreeType): number { node.open = false; return flip(node); }\n" +
				"function flip(node: TreeType): number { return node.kids.length ? shut(node) : 0; }\n" +
				"change(tree, shut);", nil,
		},
		"by itself, by its name": {
			tree + "function shut(node: TreeType): number { node.open = false; node.kids.forEach(shut); " +
				"return 1; }\nchange(tree, shut);", nil,
		},
		"on what the recipe was made from": {
			shut + "export function closed(base: TreeType) { return change(base, () => { shut(base); }); }", written,
		},
		"for each of a caller's own": {
			shut + "export function closed(nodes: TreeType[]) { nodes.forEach((node) => shut(node)); return nodes; }",
			written,
		},
		"by its name for some of a caller's own": {
			shut + "export function closed(nodes: TreeType[]) { " +
				"nodes.filter((node) => node.open).forEach(shut); return nodes; }", written,
		},
		"by its name for each of a caller's own": {
			shut + "export function closed(nodes: TreeType[]) { nodes.forEach(shut); return nodes; }", written,
		},
		"on what React holds": {
			shut + "import { useState } from 'react';\nexport function Page(): string { " +
				"const [held, setHeld] = useState<TreeType>(tree); shut(held); setHeld(held); return ''; }", written,
		},
		"by itself, and never by a library": {
			tree + "function shut(node: TreeType): number { node.open = false; use(shut); " +
				"for(const kid of node.kids) shut(kid); return 1; }", written,
		},
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, row.source, row.want...)
	}
}

// TestReducersKeptInAnObject: reducers written in an object of their own, under a `const`, are handed drafts where
// every place that names the `const` hands them over (#90sahcq).
func TestReducersKeptInAnObject(test *testing.T) {
	test.Parallel()
	const reducers = "const reducers = { added(state: BoardType) { state.tasks.push(more); } };\n"
	const slice = "createSlice({ name: 'board', initialState: board, reducers });\n"
	const spread = "createSlice({ name: 'board', initialState: board, reducers: { ...reducers } });\n"
	written := []string{"state.tasks.push"}
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"handed over by its name": {reducers + slice, nil},
		"handed over above":       {slice + reducers, nil},
		"spread in":               {reducers + spread, nil},
		"handed over twice":       {reducers + slice + spread, nil},
		"an arrow": {
			"const reducers = { added: (state: BoardType) => { state.tasks.push(more); } };\n" + slice, nil,
		},
		"as const": {
			"const reducers = { added(state: BoardType) { state.tasks.push(more); } } as const;\n" + slice, nil,
		},
		"beside its prepare": {
			"const reducers = { added: { reducer(state: BoardType) { state.tasks.push(more); }, " +
				"prepare: () => ({ payload: 1 }) } };\n" + slice, nil,
		},
		"the options whole": {
			"const options = { name: 'board', initialState: board, reducers: { added(state: BoardType) { " +
				"state.tasks.push(more); } } };\ncreateSlice(options);", nil,
		},
		"in a list": {
			"const steps = [(state: BoardType) => state.tasks.push(more)];\ninSteps(board, steps);", nil,
		},
		"where a type says what it is": {
			"const steps = { added(state: BoardType) { return state.tasks.push(more); } };\n" +
				"export const typed: Record<string, Producer<BoardType>> = steps;", nil,
		},
		"where a type says that it's the state itself": {
			"const steps = { added(state: BoardType) { return state.tasks.push(more); } };\n" +
				"export const typed: Record<string, (state: BoardType) => number> = steps;", written,
		},
		"called by hand as well": {
			reducers + slice + "export function planned(plan: BoardType) { reducers.added(plan); return plan; }",
			written,
		},
		"handed on elsewhere as well": {reducers + slice + "use(reducers);", written},
		"exported":                    {"export " + reducers + slice, written},
		"exported further down":       {reducers + slice + "export { reducers };", written},
		"named nowhere": {
			"const steps = { added(state: BoardType) { return state.tasks.push(more); } };", nil,
		},
		"in a `let`": {strings.Replace(reducers, "const", "let", 1) + slice, written},
		"taken apart where it's written": {
			"const { added } = { added(state: BoardType) { return state.tasks.push(more); } };\n" +
				"inSteps(board, [added]);", written,
		},
		"with a type of its own": {
			"const reducers: { added(state: BoardType): void } = { added(state: BoardType) { " +
				"state.tasks.push(more); } };\n" + slice, written,
		},
		"cast to a type of its own": {
			"const reducers = { added(state: BoardType) { state.tasks.push(more); } } as " +
				"{ added(state: BoardType): void };\n" + slice, written,
		},
		"what an action holds": {
			"const reducers = { added(state: BoardType, { payload }: PayloadAction<TaskType>) { " +
				"state.tasks.push(payload); payload.tags.push('new'); } };\n" + slice, []string{"payload.tags.push"},
		},
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage, row.source, row.want...)
	}
}

// TestReducersInAScript: a script's names are every file's, so reducers in an object there may be named by another file
// and are reported (#90sahcq). The same file is a module once it exports anything.
func TestReducersInAScript(test *testing.T) {
	test.Parallel()
	const library = `declare namespace Board {
    type Draft<S> = { -readonly [K in keyof S]: S[K] };
    function slice<S>(options: { state: S; reducers: Record<string, (state: Draft<S>) => number> }): S;
}
`
	const configuration = `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
		`"moduleDetection": "auto", "types": [] }, "include": ["*.ts"] }`
	const script = "interface PlanType { tasks: string[] }\ndeclare const plan: PlanType;\n" +
		"const reducers = { added(state: PlanType): number { return state.tasks.push(''); } };\n" +
		"Board.slice({ state: plan, reducers });\n"
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"a script": {script, []string{"state.tasks.push"}},
		"a module": {script + "export {};\n", nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedVerbatimFilesBound(test,
				rule.Bind(CorrectnessNoCallerDataMutation, rule.Given[rule.NoOptions]{}),
				map[string]string{"tsconfig.json": configuration, "Board.d.ts": library, "Page.ts": row.source},
				"Page.ts")
			correctnessNoCallerDataMutationExpect(test, result, row.want...)
		})
	}
}

// TestAReducerWhoseNameIsHalfWritten: a function whose name isn't there yet, or stands twice, is asked where it's named
// all the same, and nothing is made of it (#90sahcq).
func TestAReducerWhoseNameIsHalfWritten(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a function with no name":       "function (state: BoardType): number { return state.tasks.push(more); }",
		"a constant with no name":       "const = (state: BoardType): number => state.tasks.push(more);",
		"a constant named by a keyword": "const new = (state: BoardType): number => state.tasks.push(more);",
		"a function named by a keyword": "function new(state: BoardType): number { return state.tasks.push(more); }",
		"a function with nothing after it": "function added(state: BoardType) { state.tasks.push(more); " +
			"return 1; } inSteps(board, [added",
		"a name that stands twice": "const added = 1; function added(state: BoardType): number { " +
			"return state.tasks.push(more); } " +
			"inSteps(board, [added]);",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			// Whether it's reported isn't held, since what TypeScript makes of such code may change. That it comes back
			// is.
			rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, contractMarkerProgram(map[string]string{
				correctnessNoCallerDataMutationFile:     callerDataMutationDraftImports + source + "\n",
				correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
				"/repository/source/Drafts.d.ts":        callerDataMutationDraftPackage,
			}), correctnessNoCallerDataMutationFile)
		})
	}
}
