package nexus

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// What is known of one name may rest on another that is still being asked about. It's no answer for a name that is
// asked about later, from somewhere else. Each program was found by holding the walk to one that keeps nothing.
func TestNamesThatRestOnEachOtherAreAskedAboutFromEachSide(test *testing.T) {
	test.Parallel()

	const level = "function level(rows: EntryInterface[]): number { rows[0]!.position = 0; return rows.length; }"
	const row = "interface RowInterface { rows: RowInterface[]; count: number }"
	const first = "function clear(row: RowInterface): number { row.rows[0]!.count = 0; return 1; }"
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
		{"an outer name that goes round through a part of itself, asked about on the way to that part", []string{
			row, first,
			"let outer!: RowInterface;",
			"export function run(home: RowInterface, isNew: boolean): number {",
			"let other!: RowInterface; let part: RowInterface = other.rows[0]!;",
			"let name: RowInterface = isNew ? home : outer;",
			"other = outer; name = { ...other };",
			"const keep = (): void => { other = { ...home }.rows[0]!; }; use(keep);",
			"const count = clear(name); outer = { ...home, ...part }; return count; }",
		}, []string{"call clear(name)"}},
		{"two outer names written from each other's parts, one handed over beside a copy of the caller's", []string{
			row, first,
			"let one!: RowInterface; let two!: RowInterface;",
			"export function run(home: RowInterface, away: RowInterface, isNew: boolean): number {",
			"let name: RowInterface = { ...away, ...home }; let both: RowInterface = away.rows[0]!;",
			"one = two; both = { ...one, ...name };",
			"while(isNew) { name = { ...name, ...one }; }",
			"const count = clear(two ?? name); two = both; return count; }",
		}, []string{"copy clear(two ?? name)"}},
	})
}

// An answer that rests on a name is used again only where the same is still being asked about, by the same walk or by
// the next one of the same call. Each program is asked for every place in the value it hands over, one after the other.
func TestAnAnswerIsUsedAgainOnlyWhereItHolds(test *testing.T) {
	test.Parallel()

	const declared = "interface RowInterface { rows: RowInterface[]; count: number }\n" +
		"declare function level(rows: RowInterface[]): number;\ndeclare function use(value: unknown): void;\n"
	const head = "export function run(first: RowInterface[], isNew: boolean): number {\n"
	for _, row := range []struct {
		name   string
		source string
		want   []string
	}{
		{"names that go round through one that outlives the function", "let outer!: RowInterface[];\n" + head +
			"let three!: RowInterface[]; let name: RowInterface[] = three[0]!.rows; let one!: RowInterface[];\n" +
			"while(isNew) { one = three; }\nfirst.forEach(() => { three = first; });\nthree = outer;\n" +
			"name = outer.concat(one);\nlevel(name);\nouter = one; return 1; }",
			[]string{"0:", "1:first", "2:first", "0 rows:", "1 rows:first"}},
		{"a name that is nobody's in one place and the caller's in another", head +
			"let four!: RowInterface[]; let three: RowInterface[] = [...four[0]!.rows];\n" +
			"let name!: RowInterface[]; let zero: RowInterface[] = three;\n" +
			"const keep = (): void => { name = [...zero, ...four]; }; use(keep);\n" +
			"zero = first; zero[0] = three[0]!; four = zero;\nwhile(isNew) { four = four; level(name); }\nreturn 1; }",
			[]string{"0:", "1:", "2:", "0 rows:", "1 rows:first"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			var got []string
			asked := CorrectnessNoCallerDataMutation
			asked.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindCallExpression: func(node *ast.Node) {
					if callee := node.Expression(); callee.Kind != ast.KindIdentifier || callee.Text() != "level" {
						return
					}
					for _, place := range []struct {
						name     string
						depth    int
						property string
					}{{"0", 0, ""}, {"1", 1, ""}, {"2", 2, ""}, {"0 rows", 0, "rows"}, {"1 rows", 1, "rows"}} {
						walk := callerDataMutationNewWalk(ruleContext.Program, nil, true)
						walk.call = node
						var names []string
						for _, reached := range correctnessNoCallerDataMutationOrigins(
							ruleContext, node.Arguments()[0], place.depth, place.property, walk,
						) {
							names = append(names, reached.parameter.Name())
						}
						slices.Sort(names)
						got = append(got, place.name+":"+strings.Join(slices.Compact(names), " "))
					}
				}}
			}
			rule_testing.RunTyped(test, asked, correctnessNoCallerDataMutationFile, declared+row.source)
			if !slices.Equal(got, row.want) {
				test.Errorf("want %q, got %q", row.want, got)
			}
		})
	}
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

// Whether a property is data is asked of the list it's taken from, which may be made of itself. That comes to an end,
// as half-written code has to.
func TestAListMadeOfItselfComesToAnEnd(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, correctnessNoCallerDataMutationRun(test,
		"export function run(first: { rows: unknown }[]): number {\n"+
			"var rows = [...first, ...rows][0].rows;\nrows.count = 1; return 1; }"))
	correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRun(test,
		"interface NodeInterface { [key: string]: NodeInterface[] }\n"+
			"export function run(first: NodeInterface[]): number {\n"+
			"var rows: NodeInterface[] = [...first, ...rows][0]!['next']!;\nrows.push({}); return 1; }"), "rows.push")
}

// callerDataMutationTangle is sixty names that all start as a list, and what gives each of them one of three others.
func callerDataMutationTangle(start string) (declared string, given string) {
	const names = 60
	var starts strings.Builder
	var writes strings.Builder
	for index := range names {
		fmt.Fprintf(&starts, "let name%d = %s;\n", index, start)
		fmt.Fprintf(&writes, "name%d = isNew ? name%d : [...name%d, ...name%d];\n",
			index, (index+1)%names, (index+3)%names, (index+7)%names)
	}
	return starts.String(), writes.String()
}

// A call's second argument is walked after its first. What was found of a name on the way through the first, while
// another was still being asked about, isn't kept for the second: past as many places as a walk may work out it would
// be taken as it is, and what the other name holds would go unsaid.
func TestATangleTakesNothingUnfinishedFromTheArgumentBefore(test *testing.T) {
	test.Parallel()

	declared, given := callerDataMutationTangle("spare")
	each := "copy both(mixed, [...name0, ...inner])"
	callerDataMutationRunRows(test, []callerDataMutationRow{{"beside a name that may be new", []string{
		"function both(one: EntryInterface[], two: EntryInterface[]): number {",
		"for(const entry of one) entry.position = 0; for(const entry of two) entry.position = 0; return 1; }",
		"export function reset(",
		"home: EntryInterface[], away: EntryInterface[], spare: EntryInterface[], isNew: boolean): number {",
		declared, "let inner = home; let outer = away; let mixed = outer;",
		"while(isNew) {", given, "inner = [...inner, ...outer]; outer = [...outer, ...inner];",
		"mixed = [{ status: '', position: 1 }]; both(mixed, [...name0, ...inner]); }", "return 1; }",
	}, []string{each, each, each}}})
}

// Names that are all written from each other are gone through in every order until the walk has worked out as many
// places as it may, and each of them once more at most after that.
func TestATangleOfVeryManyNamesComesToAnEnd(test *testing.T) {
	test.Parallel()

	const names = 60
	// What one name may cost once the walk takes any answer: the name, what it's given, and the parts of that.
	const perName = 10
	declared, given := callerDataMutationTangle("home")
	source := correctnessNoCallerDataMutationPrelude +
		"function level(entries: EntryInterface[]): number {\n" +
		"for(const entry of entries) entry.position = 0; return 1; }\n" +
		"export function reset(home: EntryInterface[], isNew: boolean): number {\n" + declared +
		"while(isNew) {\n" + given + "level(name0); }\nreturn 1; }"
	most := callerDataMutationMostPlaces + perName*names
	if opened := callerDataMutationOpened(test, source); opened <= callerDataMutationMostPlaces || opened > most {
		test.Errorf("%d places were worked out, want more than %d and at most %d",
			opened, callerDataMutationMostPlaces, most)
	}
	if found := correctnessNoCallerDataMutationRun(test, source).Diagnostics; len(found) != 1 {
		test.Errorf("want one finding, got %d", len(found))
	}
}
