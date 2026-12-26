package nexus

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationSourced is a value that comes from more than one of a function's lists, changed by a helper or
// where it stands.
type callerDataMutationSourced struct {
	name string
	// sources are the lists it may come from, by their names.
	sources []string
	// body is what the function does.
	body string
	// at is what each finding covers, as callerDataMutationRow has it.
	at string
	// isEverys says each of the lists has to be the caller's for any to be, as for a name that is written again.
	isEverys bool
}

// callerDataMutationSourcedHelpers are the helpers a sourced value is handed to.
var callerDataMutationSourcedHelpers = []string{
	"function strip(entry: EntryInterface): number { entry.status = ''; return 1; }",
	"function level(entries: EntryInterface[]): number { for(const entry of entries) entry.position = 0; return 1; }",
	"function levelAll(...entries: EntryInterface[]): number { for(const entry of entries) entry.position = 0; return 1; }",
	"function levelSet(entries: Set<EntryInterface>): number { for(const entry of entries) entry.position = 0; return 1; }",
	"function clear(cart: { items?: EntryInterface[] }): number { cart.items!.pop(); return 1; }",
}

// callerDataMutationTwo and callerDataMutationThree are the lists of a value that comes from two and from three.
var (
	callerDataMutationTwo   = []string{"home", "away"}
	callerDataMutationThree = []string{"home", "away", "spare"}
)

// callerDataMutationSourcedHanded are values that are handed to a helper.
var callerDataMutationSourcedHanded = []callerDataMutationSourced{
	{"two spreads", callerDataMutationTwo, "level([...home, ...away]);", "copy level([...home, ...away])", false},
	{"three spreads", callerDataMutationThree, "level([...home, ...away, ...spare]);",
		"copy level([...home, ...away, ...spare])", false},
	{"two elements", callerDataMutationTwo, "level([home[0]!, away[0]!]);", "call level([home[0]!, away[0]!])", false},
	{"an element beside two spreads", callerDataMutationThree, "const all = [home[0]!, ...away, ...spare]; level(all);",
		"", false},
	{"a `??`", callerDataMutationTwo, "level(home ?? away);", "call level(home ?? away)", false},
	{"a `||` of three", callerDataMutationThree, "level(home || away || spare);", "call level(home || away || spare)",
		false},
	{"a choice", callerDataMutationTwo, "level(isNew ? home : away);", "call level(isNew ? home : away)", false},
	{"a choice in a choice", callerDataMutationThree, "level(isNew ? home : isOld ? away : spare);",
		"call level(isNew ? home : isOld ? away : spare)", false},
	{"a concat", callerDataMutationTwo, "level(home.concat(away));", "copy level(home.concat(away))", false},
	{"a concat of two onto one", callerDataMutationThree, "level(home.concat(away, spare));",
		"copy level(home.concat(away, spare))", false},
	{"a concat of single elements", callerDataMutationTwo, "level(made.concat(home[0]!, away[0]!));",
		"call level(made.concat(home[0]!, away[0]!))", false},
	{"`Object.assign` of two onto a new one", callerDataMutationTwo, "level(Object.assign([], home, away));",
		"copy level(Object.assign([], home, away))", false},
	{"`Object.assign` onto one of them", callerDataMutationTwo, "level(Object.assign(made, home, away));",
		"copy level(Object.assign(made, home, away))", false},
	{"`toSpliced`", callerDataMutationTwo, "level(home.toSpliced(0, 1, ...away));",
		"copy level(home.toSpliced(0, 1, ...away))", false},
	{"the lists in a list", callerDataMutationTwo, "level([home, away].flat());", "copy level([home, away].flat())",
		false},
	{"a Set of both", callerDataMutationTwo, "levelSet(new Set([...home, ...away]));",
		"copy levelSet(new Set([...home, ...away]))", false},
	{"what an object holds", callerDataMutationTwo, "clear({ items: isNew ? home : away });",
		"call clear({ items: isNew ? home : away })", false},
	{"what an object may spread over another", callerDataMutationTwo,
		"const usual: { items: EntryInterface[] } = { items: home }; " +
			"const given: { items?: EntryInterface[] } = { items: away }; clear({ ...usual, ...given });",
		"copy clear({ ...usual, ...given })", false},
	{"a pattern's part with a default", callerDataMutationTwo,
		"const holder: { items?: EntryInterface[] } = { items: home }; const { items = away } = holder; level(items);",
		"call level(items)", false},
	{"a pattern in a loop's head", callerDataMutationTwo,
		"for(const [entry] of [[home[0]!], [away[0]!]]) strip(entry!);", "call strip(entry!)", false},
	{"a loop over both", callerDataMutationTwo, "for(const entry of [...home, ...away]) strip(entry);",
		"call strip(entry)", false},
	{"a callback's element", callerDataMutationTwo, "[...home, ...away].forEach((entry) => strip(entry));",
		"call strip(entry)", false},
	{"a reducer's running value", callerDataMutationTwo,
		"home.reduce((kept, entry) => { strip(kept); return entry; }, away[0]!);", "call strip(kept)", false},
	{"the elements a method runs a helper on", callerDataMutationTwo, "[...home, ...away].forEach(strip);",
		"call [...home, ...away].forEach(strip)", false},
	{"arguments that a rest parameter takes", callerDataMutationThree, "levelAll(home[0]!, ...away, spare[0]!);",
		"call levelAll(home[0]!, ...away, spare[0]!)", false},
	{"a list spread over arguments", callerDataMutationTwo, "levelAll(...[...home, ...away]);",
		"call levelAll(...[...home, ...away])", false},
	{"an element of both", callerDataMutationTwo, "strip([...home, ...away][0]!);",
		"call strip([...home, ...away][0]!)", false},
	{"a name written again", callerDataMutationTwo, "let entries = home; if(isNew) entries = away; level(entries);",
		"call level(entries)", true},
	{"a name written again, twice", callerDataMutationThree,
		"let entries = home; if(isNew) entries = away; if(isOld) entries = spare; level(entries);",
		"call level(entries)", true},
	{"two names written from each other", callerDataMutationTwo,
		"let one = home; let other = away; while(isNew) { const held = one; one = other; other = held; } level(one);",
		"call level(one)", true},
}

// callerDataMutationSourcedWritten are values that are written where they stand.
var callerDataMutationSourcedWritten = []callerDataMutationSourced{
	{"an element of two spreads", callerDataMutationTwo, "[...home, ...away][0]!.position = 0;",
		"[...home, ...away][0]!.position", false},
	{"an element of three spreads", callerDataMutationThree, "[...home, ...away, ...spare][0]!.position = 0;",
		"[...home, ...away, ...spare][0]!.position", false},
	{"one found among two", callerDataMutationTwo, "[home[0]!, away[0]!].find(use)!.position = 0;",
		"[home[0]!, away[0]!].find(use)!.position", false},
	{"the last of a concat", callerDataMutationTwo, "home.concat(away).pop()!.position = 0;",
		"home.concat(away).pop()!.position", false},
	{"a loop over both", callerDataMutationTwo, "for(const entry of [...home, ...away]) entry.position = 0;",
		"entry.position", false},
	{"a pattern in a loop's head", callerDataMutationTwo,
		"for(const [entry] of [[home[0]!], [away[0]!]]) entry!.position = 0;", "entry!.position", false},
	{"what is taken out of a list of both, again and again", callerDataMutationTwo,
		"const queue = [...home, ...away]; let entry = queue.shift(); " +
			"while(entry) { entry.position = 0; entry = queue.shift(); }", "entry.position", false},
}

// row is a function of a name that holds the value, exported where head says so. of gives the type of the parameter
// that each list is, or nothing for a new list of the function's own.
func (sourced callerDataMutationSourced) row(name string, head string, of func(source string) string) []string {
	var parameters strings.Builder
	var own strings.Builder
	own.WriteString("const made: EntryInterface[] = []; ")
	for _, source := range sourced.sources {
		if given := of(source); given != "" {
			fmt.Fprintf(&parameters, "%s: %s, ", source, given)
		} else {
			// Its length isn't known, since `[...home, ...away][0]` is `home`'s alone where that is known to hold one.
			fmt.Fprintf(&own, "const %s: EntryInterface[] = made.map((entry) => ({ ...entry })); ", source)
		}
	}
	return append(slices.Clone(callerDataMutationSourcedHelpers), fmt.Sprintf(
		"%s function %s(%sisNew: boolean, isOld: boolean): number { %s%s use(isNew || isOld || made); return 1; }",
		head, name, parameters.String(), own.String(), sourced.body,
	))
}

// A value that comes from more than one place is judged for each: every parameter among them that nobody marked has a
// finding of its own, and one that is marked, new, or left to the calls of its function answers for no other.
func TestEverySourceOfAValueIsJudgedByItself(test *testing.T) {
	test.Parallel()

	const list = "EntryInterface[]"
	const marked = "MutatedType<EntryInterface[]>"
	var rows []callerDataMutationRow
	for _, sourced := range slices.Concat(callerDataMutationSourcedHanded, callerDataMutationSourcedWritten) {
		add := func(name string, lines []string, at string, count int) {
			rows = append(rows, callerDataMutationRow{
				sourced.name + ", " + name, lines, slices.Repeat([]string{at}, count),
			})
		}
		if sourced.at == "" {
			// A list that's made of an element and of copies holds both as they are, and each says so in its own words.
			rows = append(rows, callerDataMutationRow{
				sourced.name, sourced.row("reset", "export", func(string) string { return list }),
				[]string{"call level(all)", "copy level(all)", "copy level(all)"},
			})
			continue
		}
		for marks := range 1 << len(sourced.sources) {
			unmarked := 0
			lines := sourced.row("reset", "export", func(source string) string {
				if marks&(1<<slices.Index(sourced.sources, source)) != 0 {
					return marked
				}
				unmarked++
				return list
			})
			add(fmt.Sprintf("marked %b", marks), lines, sourced.at, unmarked)
		}
		for _, alone := range sourced.sources {
			alonesCount := 1
			if sourced.isEverys {
				alonesCount = 0
			}
			add("the others new beside "+alone, sourced.row("reset", "export", func(source string) string {
				if source == alone {
					return list
				}
				return ""
			}), sourced.at, alonesCount)
			var handed []string
			for _, source := range sourced.sources {
				if source == alone {
					handed = append(handed, source)
				} else {
					handed = append(handed, "[]")
				}
			}
			call := fmt.Sprintf("both(%s, true, false)", strings.Join(handed, ", "))
			add("through a helper that is handed new ones beside "+alone, append(
				sourced.row("both", "", func(string) string { return list }),
				fmt.Sprintf("export function run(%s: EntryInterface[]): number { return %s; }", alone, call),
			), "call "+call, 1)
		}
	}
	callerDataMutationRunRows(test, rows)
}

// A place counted from the end of a list is found as one from its start is, and what is taken out of two lists in turn
// is the caller's only where both are.
func TestAPlaceFromTheEndAndTurnsOnTwoLists(test *testing.T) {
	test.Parallel()

	of := func(statements string) []string {
		return []string{"export function reset(home: EntryInterface[]): number { " + statements + " return 1; }"}
	}
	const made = "{ status: '', position: 1 }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"the last but one, which is new", of("[" + made + ", home[0]!].at(-2)!.position = 0;"), nil},
		{"the last but one, which is the caller's", of("[home[0]!, " + made + "].at(-2)!.position = 0;"),
			[]string{"[home[0]!, " + made + "].at(-2)!.position"}},
		{"out of a new list first, and then out of the caller's", of("const queue = [...home]; const own = [" + made +
			"]; let entry = own.shift(); while(entry) { entry.position = 0; entry = queue.shift(); }"), nil},
		{"out of the caller's list first, and then out of a new one", of("const queue = [...home]; const own = [" +
			made + "]; let entry = queue.shift(); while(entry) { entry.position = 0; entry = own.shift(); }"), nil},
	})
}

// What a helper is handed in one place of a call may be nothing, or be the same list twice, and one that hands on parts
// of two parameters is asked about each.
func TestAValueFromTwoPlacesInOtherShapes(test *testing.T) {
	test.Parallel()

	const level = "function level(entries: EntryInterface[]): number { for(const entry of entries) entry.position = 0; return 1; }"
	const move = "function move(cart: CartInterface): string { cart.owner.name = ''; return cart.owner.name; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"one list twice", []string{
			level, "export function reset(home: EntryInterface[]): number { return level([...home, ...home]); }",
		}, []string{"copy level([...home, ...home])"}},
		{"nothing, or another list", []string{
			level,
			"function either(home: EntryInterface[] | null, away: EntryInterface[]): number { return level(home ?? away); }",
			"export function reset(away: EntryInterface[]): number { return either(null, away); }",
		}, []string{"call either(null, away)"}},
		{"nothing, or another list that is marked", []string{
			level,
			"function either(home: EntryInterface[] | null, away: EntryInterface[]): number { return level(home ?? away); }",
			"export function reset(away: MutatedType<EntryInterface[]>): number { return either(null, away); }",
		}, nil},
		{"both at one call of a helper", []string{
			level,
			"function both(home: EntryInterface[], away: EntryInterface[]): number { return level([...home, ...away]); }",
			"export function reset(home: EntryInterface[], away: EntryInterface[]): number { return both(home, away); }",
		}, []string{"call both(home, away)", "call both(home, away)"}},
		{"parts of two parameters under one property that either may bring", []string{
			move,
			"function both(one: CartInterface, two: Partial<CartInterface>): string { return move({ ...one, ...two }); }",
			"export function start(cart: CartInterface): string { return both(cart, {}); }",
			"export function finish(one: CartInterface, two: CartInterface): string { return both({ ...one, owner: { name: '' } }, two); }",
		}, []string{"call both(cart, {})", "call both({ ...one, owner: { name: '' } }, two)"}},
		{"two parts of one parameter", []string{
			level,
			"interface MatchInterface { home: EntryInterface[]; away: EntryInterface[] }",
			"function both(match: MatchInterface): number { return level([...match.home, ...match.away]); }",
			"export function reset(match: MatchInterface): number { return both({ ...match, home: [] }); }",
			"export function again(match: MatchInterface): number { return both({ ...match, away: [] }); }",
		}, []string{"copy both({ ...match, home: [] })", "copy both({ ...match, away: [] })"}},
		{"a name that may hold what an earlier call was handed, beside a list of this one's", []string{
			level,
			"let last: EntryInterface[] = [];",
			"export function reset(home: EntryInterface[]): number { const all = [...last, ...home]; last = home; return level(all); }",
		}, []string{"copy level(all)"}},
	})
}

// React's state and a parameter in one value are two findings, and marking the parameter leaves the state's.
func TestReactsStateBesideAParameter(test *testing.T) {
	test.Parallel()

	page := func(lines string, body string) []string {
		return []string{
			"import { useState } from 'react';",
			"function level(entries: EntryInterface[]): number { for(const entry of entries) entry.position = 0; return 1; }",
			"export function Page(lines: " + lines + ", isNew: boolean): string {",
			"const [cart, setCart] = useState<EntryInterface[]>([]);",
			"const [kept, setKept] = useState<EntryInterface[]>([]);",
			"const onClick = (): void => { " + body + " setCart([]); setKept([]); };",
			"use(onClick); use(isNew); use(kept); return 'page'; }",
		}
	}
	const list = "EntryInterface[]"
	const marked = "MutatedType<EntryInterface[]>"
	const both = "level([...cart, ...lines]);"
	const three = "level([...lines, ...kept, ...cart]);"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"spread beside each other", page(list, both),
			[]string{"copy level([...cart, ...lines])", "copy level([...cart, ...lines])"}},
		{"spread beside a marked one", page(marked, both), []string{"copy level([...cart, ...lines])"}},
		{"a choice", page(list, "level(isNew ? cart : lines);"),
			[]string{"call level(isNew ? cart : lines)", "call level(isNew ? cart : lines)"}},
		{"two of React's beside a parameter", page(list, three), slices.Repeat(
			[]string{"copy level([...lines, ...kept, ...cart])"}, 3)},
		{"two of React's beside a marked one", page(marked, three), slices.Repeat(
			[]string{"copy level([...lines, ...kept, ...cart])"}, 2)},
		{"the parameter beside a copy all the way down", page(list,
			"level([...cart.map((entry) => ({ ...entry })), ...lines]);"),
			[]string{"copy level([...cart.map((entry) => ({ ...entry })), ...lines])"}},
	})
}

// callerDataMutationDoubling is a function whose list is made of two copies of another, made of two of a third, and so
// on for as many names as links says, and what it does with the last.
func callerDataMutationDoubling(links int, first string, link string, last string) string {
	var body strings.Builder
	for index := range links {
		fmt.Fprintf(&body, "const all%d: EntryInterface[] = %s;\n", index+1,
			strings.ReplaceAll(link, "before", "all"+strconv.Itoa(index)))
	}
	return "function level(entries: EntryInterface[]): number {\n" +
		"for(const entry of entries) entry.position = 0; return 1; }\n" +
		"export function reset(home: EntryInterface[], isNew: boolean): number {\n" + strings.NewReplacer(
		"links;", body.String(), "last", "all"+strconv.Itoa(links)).Replace(first+" "+last) + "\nreturn 1; }"
}

// callerDataMutationOpened is how many places the walk works out from the value a program hands to `level`, in the one
// call it has of it.
func callerDataMutationOpened(test *testing.T, source string) int {
	test.Helper()
	counted := CorrectnessNoCallerDataMutation
	counted.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{ast.KindCallExpression: func(node *ast.Node) {
			if callee := node.Expression(); callee.Kind != ast.KindIdentifier || callee.Text() != "level" {
				return
			}
			walk := callerDataMutationNewWalk(ruleContext.Program, nil, true)
			walk.call = node
			correctnessNoCallerDataMutationOrigins(ruleContext, node.Arguments()[0], 1, "", walk)
			ruleContext.ReportNode(node, rule.Message{Id: strconv.Itoa(walk.opened)})
		}}
	}
	ids := rule_testing.RunTyped(test, counted, correctnessNoCallerDataMutationFile, source).MessageIds()
	if len(ids) != 1 {
		test.Fatalf("want one call of level, got %q", ids)
	}
	opened, wrong := strconv.Atoi(ids[0])
	if wrong != nil {
		test.Fatal(wrong)
	}
	return opened
}

// A list made of two copies of another, made of two of a third, comes to a thousand copies of the first in ten names.
// Each name is asked about once all the same, whether the first is the caller's, new, or still being asked about.
func TestADoublingChainIsWalkedOnce(test *testing.T) {
	test.Parallel()

	const links = 16
	// What one link may cost: the name, what it's declared with, and the parts of that.
	const perLink = 8
	for _, start := range []struct {
		name, first string
		finds       int
	}{
		{"the caller's", "const all0 = home; links;", 1},
		{"new", "const all0: EntryInterface[] = []; links;", 0},
		{"still being asked about", "let turn = home; " +
			"while(isNew) { const all0 = turn; links; turn = last; level(turn); }", 1},
		{"still being asked about, and new at last", "let turn = home; " +
			"while(isNew) { const all0 = turn; links; turn = last; level(turn); turn = []; }", 0},
	} {
		for _, link := range []string{
			"[...before, ...before]", "isNew ? before : before", "before.concat(before)", "before ?? before",
			"[before[0]!, before[1]!]", "Object.assign([], before, before)",
		} {
			test.Run(start.name+", by "+link, func(test *testing.T) {
				test.Parallel()
				last := "level(last);"
				if strings.Contains(start.first, "level(") {
					last = ""
				}
				source := correctnessNoCallerDataMutationPrelude +
					callerDataMutationDoubling(links, start.first, link, last)
				if opened := callerDataMutationOpened(test, source); opened < links || opened > perLink*links {
					test.Errorf("%d places were worked out, want from %d to %d", opened, links, perLink*links)
				}
				if found := correctnessNoCallerDataMutationRun(test, source).Diagnostics; len(found) != start.finds {
					test.Errorf("want %d findings, got %d", start.finds, len(found))
				}
			})
		}
	}
}

// Which expression stands in a place of such a list is found without writing the list out.
func TestThePlacesOfADoublingListAreReadOnce(test *testing.T) {
	test.Parallel()

	const links = 16
	for _, row := range []struct {
		name  string
		first string
		last  string
		want  []string
	}{
		{"the first of the caller's", "const all0 = home; links;", "last[0]!.position = 0;",
			[]string{"last[0]!.position"}},
		{"the last of the caller's", "const all0 = home; links;", "last.at(-1)!.position = 0;",
			[]string{"last.at(-1)!.position"}},
		{"one of a list of new ones", "const all0 = [{ status: '', position: 1 }]; links;",
			"last[3]!.position = 0;", nil},
		{"one of a list of none", "const all0: EntryInterface[] = []; links;", "last[3]!.position = 0;", nil},
		{"each of a loop over pairs", "const all0 = home; links;",
			"const pairs = [[home[0]!]]; const four = [...pairs, ...pairs]; for(const [entry] of [...four, ...four]) entry!.position = 0;",
			[]string{"entry!.position"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			source := correctnessNoCallerDataMutationPrelude +
				callerDataMutationDoubling(links, row.first, "[...before, ...before]", row.last)
			var want []string
			for _, at := range row.want {
				want = append(want, strings.ReplaceAll(at, "last", "all"+strconv.Itoa(links)))
			}
			correctnessNoCallerDataMutationExpect(test, correctnessNoCallerDataMutationRun(test, source), want...)

			counted := CorrectnessNoCallerDataMutation
			counted.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
					if node.Name().Kind != ast.KindIdentifier || node.Name().Text() != "all"+strconv.Itoa(links) {
						return
					}
					for _, wanted := range []int{0, 1, -1, 4} {
						slots := correctnessNoCallerDataMutationKnownSlots(
							ruleContext, node.Initializer(), wanted, map[*ast.Node][]*ast.Node{})
						if len(slots) > max(1, wanted) {
							ruleContext.ReportNode(node, rule.Message{Id: fmt.Sprintf("%d of %d", len(slots), wanted)})
						}
					}
				}}
			}
			if ids := rule_testing.RunTyped(
				test, counted, correctnessNoCallerDataMutationFile, source,
			).MessageIds(); len(ids) != 0 {
				test.Errorf("more slots were read than are wanted: %q", ids)
			}
		})
	}
}
