package nexus

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationDraftPlaces is what the rows of places read besides the rest: a table that takes a draft, and
// generic functions that hand nobody one.
const callerDataMutationDraftPlaces = `declare const flag: boolean;
declare function call<T>(give: () => T): T;
declare function identity<T>(value: T): T;
declare function change(kind: 'plain', step: { run(state: BoardType): void }): void;
declare function change(kind: 'draft', step: { run(state: Draft<BoardType>): void }): void;
`

// TestADraftIsAskedOfWhatIsWritten: which signature a place wants is read from the library's declaration, through a
// choice, a spread and a function that gives the reducers back, and never from the program's other functions. Of two
// functions that could stand for each other TypeScript keeps the one declared first, so each row that has a table runs
// with it above and below (#90sahcq).
func TestADraftIsAskedOfWhatIsWritten(test *testing.T) {
	test.Parallel()
	const reducers = "{ added(state: BoardType): void { state.tasks.push(more); } }"
	const table = "const shared = { added(state: Draft<BoardType>): void { use(state); } };\n"
	slice := func(given string) string {
		return "export function made() { return createSlice({ name: 'board', initialState: board, reducers: " + given +
			" }); }\n"
	}
	generic := func(called string) string { return "export const made = () => " + called + ";\n" }
	written := []string{"state.tasks.push"}
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"a slice, one of two tables":       {slice("flag ? " + reducers + " : shared"), nil},
		"a slice, the other of two tables": {slice("flag ? shared : " + reducers), nil},
		"a slice, spread beside a table": {
			slice("{ ...shared, ...{ taken(state: BoardType): void { state.tasks.pop(); } } }"), nil,
		},
		"a slice, given back beside a table":   {slice("() => (flag ? " + reducers + " : shared)"), nil},
		"a call that wants nothing":            {generic("call(() => (flag ? " + reducers + " : shared))"), written},
		"a call that wants nothing, the other": {generic("call(() => (flag ? shared : " + reducers + "))"), written},
		"a call that wants nothing, in returns": {
			generic("call(() => { if(flag) { return shared; } return " + reducers + "; })"), written,
		},
		"a list in a call that wants nothing": {generic("identity([" + reducers + ", shared])"), written},
	} {
		callerDataMutationRunDraftRow(test, name+", the table above", callerDataMutationDraftPackage,
			callerDataMutationDraftPlaces+table+row.source, row.want...)
		callerDataMutationRunDraftRow(test, name+", the table below", callerDataMutationDraftPackage,
			callerDataMutationDraftPlaces+row.source+table, row.want...)
	}
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"reducers that a function gives back": {slice("() => (" + reducers + ")"), nil},
		"reducers for another slice too":      {slice("{ ...(flag && " + reducers + ") }"), nil},
		"reducers that a satisfies checks as plain": {
			slice(reducers + " satisfies Record<string, (state: BoardType) => void>"), nil,
		},
		"a slice whose types are written": {
			"export const slice = createSlice<BoardType, { added(state: BoardType): void }>({ name: 'board', " +
				"initialState: board, reducers: " + reducers + " });", nil,
		},
		"a draft's type written at a call": {
			"identity<Record<string, CaseReducer<BoardType>>>(" + reducers + ");", nil,
		},
		"a plain type written at a call": {
			"identity<Record<string, (state: BoardType) => void>>(" + reducers + ");", written,
		},
		"the overload that hands over a draft": {
			"change('draft', { run(state: BoardType): void { state.tasks.push(more); } });", nil,
		},
		"the overload that hands over the state": {
			"change('plain', { run(state: BoardType): void { state.tasks.push(more); } });", written,
		},
		// What identity gives back is what it was given, and nothing says so that can be read.
		"reducers handed through a function of the project's": {slice("identity(" + reducers + ")"), written},
		"options handed through a function of the project's": {
			"createSlice(identity({ name: 'board', initialState: board, reducers: " + reducers + " }));", written,
		},
	} {
		callerDataMutationRunDraftRow(test, name, callerDataMutationDraftPackage,
			callerDataMutationDraftPlaces+row.source, row.want...)
	}
}

// TestADraftIsAskedOfNoChoice: where the function that's called is itself one of two, TypeScript keeps the one declared
// first, so nobody is taken to hand over a draft, whichever of the two stands above the other (#90sahcq).
func TestADraftIsAskedOfNoChoice(test *testing.T) {
	test.Parallel()
	const ours = "const ours = { steps(given: { added(state: BoardType): void }): void { use(given); } };\n"
	const theirs = "const theirs = { steps(given: { added(state: Draft<BoardType>): void }): void { use(given); } };\n"
	const reducers = "{ added(state: BoardType): void { state.tasks.push(more); } }"
	written := []string{"state.tasks.push"}
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"in place":      {"(flag ? ours : theirs).steps(" + reducers + ");\n", written},
		"in a constant": {"const api = flag ? ours : theirs;\napi.steps(" + reducers + ");\n", written},
		"what a call gave back": {
			"const make = () => theirs;\nconst api = make();\napi.steps(" + reducers + ");\n", nil,
		},
		"a constant with a type": {
			"const api: typeof theirs = flag ? ours : theirs;\napi.steps(" + reducers + ");\n", nil,
		},
	} {
		callerDataMutationRunDraftRow(test, name+", ours above", callerDataMutationDraftPackage,
			callerDataMutationDraftPlaces+ours+theirs+row.source, row.want...)
		callerDataMutationRunDraftRow(test, name+", theirs above", callerDataMutationDraftPackage,
			callerDataMutationDraftPlaces+theirs+ours+row.source, row.want...)
	}
}

// TestAFileNobodyImportsMovesNoDraft: two files that import each other are read in an order that a third file sets by
// naming one of them, and a reducer's answer stays the same (#90sahcq).
func TestAFileNobodyImportsMovesNoDraft(test *testing.T) {
	test.Parallel()
	const own = "import { shared } from './Shared';\n" + callerDataMutationDraftImports + callerDataMutationDraftPlaces
	const reducers = "{ added(state: BoardType): void { state.tasks.push(more); } }"
	for name, row := range map[string]struct {
		made string
		want []string
	}{
		"a slice": {
			"export const made = () => createSlice({ name: 'board', initialState: board, reducers: flag ? " + reducers +
				" : shared });\n", nil,
		},
		"a call that wants nothing": {
			"export const made = () => call(() => (flag ? " + reducers + " : shared));\n", []string{"state.tasks.push"},
		},
	} {
		files := contractMarkerProgram(map[string]string{
			correctnessNoCallerDataMutationFile: own + row.made,
			"/repository/source/Shared.ts": "import type { Draft } from 'drafts';\n" +
				"import { made } from './CorrectnessNoCallerDataMutation';\n" +
				"interface BoardType { title: string; tasks: { id: string; done: boolean; tags: string[] }[] }\n" +
				"export const shared = { added(state: Draft<BoardType>): void { void state; } };\n" +
				"export const run = () => made();\n",
			correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
			"/repository/source/Drafts.d.ts":        callerDataMutationDraftPackage,
		})
		for third, text := range map[string]string{
			"no third file": "",
			"a third that names this one": "import { made } from './CorrectnessNoCallerDataMutation';\n" +
				"export const first = made;\n",
			"a third that names the other": "import { shared } from './Shared';\n" +
				"export const first = shared;\n",
		} {
			test.Run(name+", "+third, func(test *testing.T) {
				test.Parallel()
				all := maps.Clone(files)
				if text != "" {
					all["/repository/source/AFirst.ts"] = text
				}
				correctnessNoCallerDataMutationExpect(test, rule_testing.RunTypedFiles(test,
					CorrectnessNoCallerDataMutation, all, correctnessNoCallerDataMutationFile), row.want...)
			})
		}
	}
}
