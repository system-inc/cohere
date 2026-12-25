package nexus

import (
	"testing"
)

// callerDataMutationMeeting is a program with a part taken by a pattern and the same one with the part taken by a dot,
// and the text the findings cover in both.
type callerDataMutationMeeting struct {
	name    string
	pattern []string
	dotted  []string
	want    []string
}

// Where a helper is handed something new, what a pattern takes is judged as its dotted form is as well: a part of a
// copy is still the caller's own, and what `...rest` makes is a new value itself, whoever takes it from there.
func TestAPatternWhereAValueIsNew(test *testing.T) {
	test.Parallel()

	// in is a function that is no helper, handed a route and a list.
	in := func(statements string) string {
		return "export function changed(route: RouteType, list: string[]): unknown { " + statements + " }"
	}
	// settle is a helper that is handed a copy of a route, or of a list, by a call in a function of its own.
	settle := func(statements string) []string {
		return []string{
			callerDataMutationRouteTypes,
			"function settle(route: RouteType): unknown { " + statements + " return route.list.length; }",
			in("return settle({ ...route });"),
		}
	}
	settleList := func(statements string) []string {
		return []string{
			callerDataMutationRouteTypes, "let held: unknown; use(held);",
			"function settle(items: string[], other: { kept?: string[] }): number { items.push('a'); " + statements +
				" return items.length; }",
			in("return settle([...list], {});"),
		}
	}
	// turned is a function that hands something to `turn`, and kept one that hands it to a helper that keeps it.
	turned := func(statements string) []string {
		return []string{callerDataMutationRouteTypes, callerDataMutationTurn, in(statements)}
	}
	kept := func(statements string) []string {
		return []string{
			callerDataMutationRouteTypes, "let held: unknown; use(held);",
			"function keep(items: string[]): number { items.reverse(); held = items; return 1; }", in(statements),
		}
	}
	settled := []string{"copy settle({ ...route })"}
	pairs := []callerDataMutationMeeting{
		{"a part of a new copy, which is the caller's own", settle("const { tail } = route; tail.note = '';"),
			settle("const tail = route.tail; tail.note = '';"), settled},
		{"a list of a new copy, which is the caller's own", settle("const { stops } = route; stops.push('a');"),
			settle("const stops = route.stops; stops.push('a');"), settled},
		{"parts that are only read", settleList("const [first, ...others] = items; use([first, others]);"),
			settleList("const first = items[0]; const others = items.slice(1); use([first, others]);"), nil},
		{"what is left, let out", settleList("const [, ...others] = items; held = others;"),
			settleList("const others = items.slice(1); held = others;"), nil},
		{"the new value itself, let out through a written list", settleList("const [same] = [items]; held = same;"),
			settleList("const same = [items][0]; held = same;"), nil},
		{"the new value itself, let out as a default", settleList("const { kept = items } = other; held = kept;"),
			settleList("const kept = other.kept ?? items; held = kept;"), nil},

		{"the caller's part, taken back", turned("let { stops } = route; stops = turn(stops); return stops;"),
			turned("let stops = route.stops; stops = turn(stops); return stops;"), []string{"call turn(stops)"}},
		{"one that may be the caller's", turned("const { maybe = [] } = route; return turn(maybe);"),
			turned("const maybe = route.maybe ?? []; return turn(maybe);"), []string{"call turn(maybe)"}},
		{"a copy's part", turned("const copy = { ...route }; const { stops } = copy; return turn(stops);"),
			turned("const copy = { ...route }; const stops = copy.stops; return turn(stops);"),
			[]string{"call turn(stops)"}},
		{"what is left of a list", turned("const [first, ...rest] = list; use(first); return turn(rest);"),
			turned("const rest = list.slice(1); return turn(rest);"), nil},
		{"what is left of a list, read again",
			turned("const [, ...rest] = list; const next = turn(rest); return [rest, next];"),
			turned("const rest = list.slice(1); const next = turn(rest); return [rest, next];"), nil},
		{"what is left of what is left",
			turned("const [, ...others] = list; const [, ...rest] = others; return turn(rest);"),
			turned("const others = list.slice(1); const rest = others.slice(1); return turn(rest);"), nil},
		{"what is left of each list in a loop",
			turned("for(const [, ...rest] of route.rows) use(turn(rest)); return 1;"),
			turned("for(const row of route.rows) { const rest = row.slice(1); use(turn(rest)); } return 1;"), nil},
		{"what is left of a helper's own answer", turned("const [, ...rest] = turn([...list]); return turn(rest);"),
			turned("const made = turn([...list]); const rest = made.slice(1); return turn(rest);"), nil},
		{"what is left of a list, to a helper that keeps it", kept("const [, ...rest] = list; return keep(rest);"),
			kept("const rest = list.slice(1); return keep(rest);"), nil},
		{"what is left of each list, to a helper that keeps it",
			kept("for(const [, ...rest] of [list]) keep(rest); return 1;"),
			kept("for(const row of [list]) { const rest = row.slice(1); keep(rest); } return 1;"), nil},
	}
	// made is a helper handed what a function makes, and ring one that calls itself with what a statement says.
	made := func(statements string) []string {
		return []string{
			callerDataMutationRouteTypes, callerDataMutationTurn,
			"function made(route: RouteType): string[] { " + statements + " }", in("return turn(made(route));"),
		}
	}
	ring := func(statements string) []string {
		return []string{
			callerDataMutationRouteTypes,
			"const walk = (items: string[], route: RouteType, left: number): number => { items.push('a'); use(left); " +
				statements + " return left; };",
			in("return walk([], route, 2);"),
		}
	}
	walked := []string{"call walk([], route, 2)"}
	const early = " const kept: string[] = []; if(!stops[0]) return kept; kept.push(...stops); return kept;"
	pairs = append(pairs, []callerDataMutationMeeting{
		{"a maker that gives back a part of what it's handed", made("const { stops } = route; return stops;"),
			made("const stops = route.stops; return stops;"), nil},
		{"a maker that gives back what is left", made("const [, ...rest] = route.stops; return rest;"),
			made("const rest = route.stops.slice(1); return rest;"), nil},
		{"a maker with an early way out and a part it only reads",
			made("const { stops } = route;" + early), made("const stops = route.stops;" + early), nil},
		{"a ring that hands itself the caller's part",
			ring("const { stops } = route; if(left) walk(stops, route, left - 1);"),
			ring("const stops = route.stops; if(left) walk(stops, route, left - 1);"), walked},
		{"a ring that hands itself the caller's part in a callback",
			ring("route.list.forEach(({ tags }) => { walk(tags, route, left - 1); });"),
			ring("route.list.forEach((stop) => { const tags = stop.tags; walk(tags, route, left - 1); });"), walked},
		{"a ring that walks on with its own list in a callback",
			ring("route.list.forEach(({ note }) => { use(note); walk(items, route, left - 1); });"),
			ring("route.list.forEach((stop) => { use(stop.note); walk(items, route, left - 1); });"), nil},
		{"a ring that hands its list to a callback's pattern",
			ring("[[items, left] as const].forEach(([each]) => { use(each.length); });"),
			ring("[[items, left] as const].forEach((pair) => { const each = pair[0]; use(each.length); });"), nil},
	}...)
	callerDataMutationRunMeetings(test, pairs)
}

// callerDataMutationRunMeetings runs both programs of each pair and wants the same of them.
func callerDataMutationRunMeetings(test *testing.T, pairs []callerDataMutationMeeting) {
	test.Helper()
	rows := make([]callerDataMutationRow, 0, 2*len(pairs))
	for _, pair := range pairs {
		rows = append(rows,
			callerDataMutationRow{pair.name + ", by a pattern", pair.pattern, pair.want},
			callerDataMutationRow{pair.name + ", by a dot", pair.dotted, pair.want},
		)
	}
	callerDataMutationRunRows(test, rows)
}

// What `...rest` makes is new in a parameter's own pattern as it is in the body, and what lies in it is the caller's.
func TestWhatARestMakesInAParametersOwnPattern(test *testing.T) {
	test.Parallel()

	// deal is a function that is no helper, with a parameter and a body, beside `turn`, which is handed a new list too.
	deal := func(parameter string, statements string) []string {
		return []string{
			callerDataMutationRouteTypes, callerDataMutationTurn, "use(turn([1]));",
			"export function deal(" + parameter + "): unknown { " + statements + " }",
		}
	}
	const keep = "let held: unknown; use(held);\n" +
		"function keep(kept: string[]): number { kept.reverse(); held = kept; return 1; }"
	const list = "[first, ...rest]: string[]"
	const stops = "[first, ...rest]: StopType[]"
	const slice = "const rest = row.slice(1); "
	callerDataMutationRunMeetings(test, []callerDataMutationMeeting{
		{"a list, turned around there", deal(list, "use(first); rest.reverse(); return rest;"),
			deal("row: string[]", slice+"rest.reverse(); return rest;"), nil},
		{"a list, handed to a helper", deal(list, "use(first); return turn(rest);"),
			deal("row: string[]", slice+"return turn(rest);"), nil},
		{"a list, handed to a helper and read again",
			deal(list, "use(first); const next = turn(rest); return [rest, next];"),
			deal("row: string[]", slice+"const next = turn(rest); return [rest, next];"), nil},
		{"a list, handed to a helper in a loop",
			deal(list, "use(first); for(const at of [1, 2]) use([at, turn(rest)]); return 1;"),
			deal("row: string[]", slice+"for(const at of [1, 2]) use([at, turn(rest)]); return 1;"), nil},
		{"a list given another new one, handed to a helper",
			deal(list, "if(!first) rest = []; return turn(rest);"),
			deal("row: string[]", "let rest = row.slice(1); if(!row[0]) rest = []; return turn(rest);"), nil},
		{"an element of a list", deal(stops, "use(first); rest[0]!.note = ''; return rest;"),
			deal("row: StopType[]", slice+"rest[0]!.note = ''; return rest;"), []string{"rest[0]!.note"}},
		{"each element of a list", deal(stops, "use(first); for(const each of rest) each.note = ''; return rest;"),
			deal("row: StopType[]", slice+"for(const each of rest) each.note = ''; return rest;"),
			[]string{"each.note"}},
		{"an object, one of whose parts is set",
			deal("{ tail, ...rest }: RouteType", "use(tail); rest.stops = []; return rest;"),
			deal("route: RouteType", "const rest = { ...route }; rest.stops = []; return rest;"), nil},
		{"an object one further in",
			deal("{ tail: { note, ...rest } }: RouteType", "use(note); rest.tags = []; return rest;"),
			deal("route: RouteType", "const rest = { ...route.tail }; rest.tags = []; return rest;"), nil},
		{"a list in a callback's pattern, handed to a helper",
			deal("rows: string[][]", "return rows.map(([first, ...rest]) => { use(first); return turn(rest); });"),
			deal("rows: string[][]", "return rows.map((row) => { "+slice+"return turn(rest); });"), nil},
		{"a list, handed to a helper that keeps it", append(deal(list, "use(first); return keep(rest);"), keep),
			append(deal("row: string[]", slice+"return keep(rest);"), keep), nil},
		// The first value is known to be new, and which one it holds at the call isn't, so nothing is said.
		{"a list given the caller's, handed to a helper",
			deal(list+", other: string[]", "use(first); rest = other; return turn(rest);"),
			deal("row: string[], other: string[]", "let rest = row.slice(1); rest = other; return turn(rest);"), nil},
		{"a list that may be given the caller's, handed to a helper",
			deal(list+", other: string[]", "if(!first) rest = other; return turn(rest);"),
			deal("row: string[], other: string[]",
				"let rest = row.slice(1); if(!row[0]) rest = other; return turn(rest);"), nil},
	})
	callerDataMutationRunRows(test, []callerDataMutationRow{
		// Through a spread this would be quiet, since a direct write isn't followed into what a copy shares.
		{"a list in what is left of an object", []string{
			callerDataMutationRouteTypes,
			"export function deal({ tail, ...rest }: RouteType): unknown { use(tail); rest.stops.push('a'); return rest; }",
		}, []string{"rest.stops.push"}},
		{"what a quiet helper changes of its own list, and of an element", []string{
			callerDataMutationRouteTypes,
			"function drop([, ...rest]: StopType[]): void { rest.pop(); }",
			"function strip([, ...rest]: StopType[]): void { rest[0]!.note = ''; }",
			"export function deal(route: RouteType): RouteType { drop(route.list); strip(route.list); return route; }",
		}, []string{"call strip(route.list)"}},
	})
}

// A parameter that takes every argument, `...stops`, is a new list at each call, and what lies in it is the caller's.
func TestAParameterThatTakesEveryArgument(test *testing.T) {
	test.Parallel()

	const flip = "function flip(stops: StopType[]): void { stops.reverse(); }"
	const clear = "function clear(stops: StopType[]): void { stops[0]!.note = ''; }"
	const flipAll = "function flipAll(...stops: StopType[]): void { stops.reverse(); }"
	const clearAll = "function clearAll(...stops: StopType[]): void { stops[0]!.note = ''; }"
	newest := func(statements string, helpers ...string) []string {
		return append(helpers, callerDataMutationRouteTypes,
			"export function newest(...stops: StopType[]): StopType[] { "+statements+" return stops; }")
	}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"its list", newest("stops.reverse();"), nil},
		{"its list, under another name", newest("const held = stops; held.reverse();"), nil},
		{"an element of it", newest("stops[0]!.note = '';"), []string{"stops[0]!.note"}},
		{"its list, handed to a helper", newest("flip(stops);", flip), nil},
		{"its elements, handed to a helper", newest("clear(stops);", clear), []string{"call clear(stops)"}},
		{"its list, spread over a helper's own", newest("flipAll(...stops);", flipAll), nil},
		{"its elements, spread over a helper's own", newest("clearAll(...stops);", clearAll),
			[]string{"call clearAll(...stops)"}},
		{"its list, which takes a helper's answer back", newest("stops = flipped(stops);",
			"function flipped(stops: StopType[]): StopType[] { stops.reverse(); return [...stops]; }"), nil},
		{"its elements, which take a helper's answer back", newest("stops = cleared(stops);",
			"function cleared(stops: StopType[]): StopType[] { stops[0]!.note = ''; return [...stops]; }"),
			[]string{"call cleared(stops)"}},
		{"what a pattern leaves of it", []string{
			callerDataMutationRouteTypes,
			"export function newest(...[first, ...others]: StopType[]): unknown { others.reverse(); return [first, others]; }",
		}, nil},
		{"an element of what a pattern leaves of it", []string{
			callerDataMutationRouteTypes,
			"export function newest(...[, ...others]: StopType[]): unknown { others[0]!.note = ''; return others; }",
		}, []string{"others[0]!.note"}},
	})
}
