package nexus

import (
	"fmt"
	"strings"
	"testing"
)

// What is known of one name may rest on another that is still being asked about. It's no answer for a name that is
// asked about later, from somewhere else. Each program was found by holding the walk to one that keeps nothing.
func TestNamesThatRestOnEachOtherAreAskedAboutFromEachSide(test *testing.T) {
	test.Parallel()

	const level = "function level(rows: EntryInterface[]): number { rows[0]!.position = 0; return rows.length; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a list joined of two names, each written from it", []string{
			level,
			"export function run(second: EntryInterface[], isNew: boolean): number {",
			"let first: EntryInterface[] = second; let last: EntryInterface[] = [...second];",
			"const both: EntryInterface[] = first.concat(last);",
			"let kept: EntryInterface[] = both; kept = last; first = kept;",
			"const keep = (third: EntryInterface[]): void => { last = isNew ? both : isNew ? third : first; }; use(keep);",
			"return level(both); }",
		}, []string{"copy level(both)"}},
		{"a list joined of two names, one of them declared bare", []string{
			level,
			"export function run(second: EntryInterface[], isNew: boolean): number {",
			"let first: EntryInterface[] = second; let last!: EntryInterface[];",
			"const both: EntryInterface[] = first.concat(last);",
			"let kept: EntryInterface[] = both; kept = last; first = kept;",
			"const keep = (third: EntryInterface[]): void => { last = isNew ? both : isNew ? third : first; }; use(keep);",
			"return level(both); }",
		}, []string{"copy level(both)"}},
		{"a name of an outer function's, given an inner one's list", []string{
			level,
			"export function around(early: EntryInterface[]): void {",
			"let outer: EntryInterface[] = early;",
			"function run(second: EntryInterface[]): number {",
			"let inner: EntryInterface[] = outer; let name: EntryInterface[] = inner.concat(early);",
			"const one = (): void => { name = inner; level(name); }; use(one);",
			"const two = (): void => { outer = second ?? inner; }; use(two);",
			"const three = (): void => { name = second; inner = outer; }; use(three);",
			"return 1; }",
			"use(run); }",
		}, []string{"call level(name)", "copy level(name)"}},
		{"a name of the module's, given a list of two that are written from each other", []string{
			level,
			"let held!: EntryInterface[];",
			"export function run(first: EntryInterface[], second: EntryInterface[]): number {",
			"let one: EntryInterface[] = first; let two: EntryInterface[] = second;",
			"let name: EntryInterface[] = two; name = held;",
			"held = [...one]; two = one;",
			"const keep = (): void => { one = two; }; use(keep);",
			"return level(name); }",
		}, nil},
		{"an outer function's name, given a list that is dropped beside a name being asked about", []string{
			level,
			"export function around(early: EntryInterface[]): void {",
			"let outer: EntryInterface[] = [...early];",
			"function run(first: EntryInterface[]): number {",
			"let name: EntryInterface[] = outer; let other: EntryInterface[] = first;",
			"name = name.slice(1); other = other.slice(1);",
			"level(name);",
			"outer = [...name, ...other];",
			"return 1; }",
			"use(run); }",
		}, []string{"copy level(name)"}},
	})
}

// A name that takes a part of itself, `at = at[key]`, isn't asked about once more for the part, so what is put under
// its own keys on the way doesn't make it new.
func TestANameThatStepsIntoWhatItFills(test *testing.T) {
	test.Parallel()

	const node = "interface NodeInterface { [key: string]: NodeInterface }"
	const fill = "function fill(node: NodeInterface): number { node['done'] = {}; return 1; }"
	const head = "export function put(root: NodeInterface, path: string[]): number {"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a deep set, which makes what is missing", []string{
			node, fill, head,
			"let at = root; for(const key of path) { if(!at[key]) at[key] = {}; at = at[key]!; }",
			"return fill(at); }",
		}, []string{"call fill(at)"}},
		{"a deep step that makes nothing", []string{
			node, fill, head,
			"let at = root; for(const key of path) { at = at[key]!; }",
			"return fill(at); }",
		}, []string{"call fill(at)"}},
		{"a deep set in a tree of the function's own", []string{
			node, fill, head,
			"let at: NodeInterface = {}; for(const key of path) { if(!at[key]) at[key] = {}; at = at[key]!; }",
			"use(root); return fill(at); }",
		}, nil},
	})
}

// The list a module kept from an earlier call may be another caller's, so a name that may hold it is nobody's.
func TestAListTheModuleKeepsAndGivesBack(test *testing.T) {
	test.Parallel()

	again := func(rows string, kept string) []string {
		return []string{
			"function level(rows: EntryInterface[]): number { rows[0]!.position = 0; return rows.length; }",
			"let last: EntryInterface[] | undefined;",
			"export function again(entries: EntryInterface[], isSame: boolean): number {",
			rows + " const count = level(rows!); last = " + kept + "; return count; }",
		}
	}
	const either = "let rows: EntryInterface[] | undefined = entries; if(isSame) rows = last;"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"kept by the name itself, which is still being asked about and adds nothing", again(either, "rows"),
			[]string{"call level(rows!)"}},
		{"kept from the parameter, which the module outlives, so the name may hold an earlier call's",
			again(either, "entries"), nil},
		{"kept from the parameter, and a choice of the two, where one that is the caller's is enough",
			again("const rows = isSame ? last : entries;", "entries"), []string{"call level(rows!)"}},
	})
}

// Names that are all written from each other are gone through in every order until the walk has worked out as many
// places as it may, and each of them once more at most after that.
func TestATangleOfVeryManyNamesComesToAnEnd(test *testing.T) {
	test.Parallel()

	const names = 60
	// What one name may cost once the walk takes any answer: the name, what it's given, and the parts of that.
	const perName = 10
	var declared strings.Builder
	var given strings.Builder
	for index := range names {
		fmt.Fprintf(&declared, "let name%d = home;\n", index)
		fmt.Fprintf(&given, "name%d = isNew ? name%d : [...name%d, ...name%d];\n",
			index, (index+1)%names, (index+3)%names, (index+7)%names)
	}
	source := correctnessNoCallerDataMutationPrelude +
		"function level(entries: EntryInterface[]): number {\n" +
		"for(const entry of entries) entry.position = 0; return 1; }\n" +
		"export function reset(home: EntryInterface[], isNew: boolean): number {\n" + declared.String() +
		"while(isNew) {\n" + given.String() + "level(name0); }\nreturn 1; }"
	most := callerDataMutationMostPlaces + perName*names
	if opened := callerDataMutationOpened(test, source); opened <= callerDataMutationMostPlaces || opened > most {
		test.Errorf("%d places were worked out, want more than %d and at most %d",
			opened, callerDataMutationMostPlaces, most)
	}
	if found := correctnessNoCallerDataMutationRun(test, source).Diagnostics; len(found) != 1 {
		test.Errorf("want one finding, got %d", len(found))
	}
}
