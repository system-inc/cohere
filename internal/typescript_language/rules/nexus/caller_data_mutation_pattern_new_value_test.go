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

// Where a helper is only handed something new, what a pattern takes is judged as its dotted form is as well: a part of
// the new value is the caller's own, and what `...rest` makes is a new value itself, whoever takes it from there.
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
	reverse := []string{"items.reverse"}
	push := []string{"items.push"}
	pairs := []callerDataMutationMeeting{
		{"a part of a new copy, which is the caller's own", settle("const { tail } = route; tail.note = '';"),
			settle("const tail = route.tail; tail.note = '';"), []string{"tail.note"}},
		{"a list of a new copy, which is the caller's own", settle("const { stops } = route; stops.push('a');"),
			settle("const stops = route.stops; stops.push('a');"), []string{"stops.push"}},
		{"parts that are only read", settleList("const [first, ...others] = items; use([first, others]);"),
			settleList("const first = items[0]; const others = items.slice(1); use([first, others]);"), nil},
		{"what is left, let out", settleList("const [, ...others] = items; held = others;"),
			settleList("const others = items.slice(1); held = others;"), nil},
		{"the new value itself, let out through a written list", settleList("const [same] = [items]; held = same;"),
			settleList("const same = [items][0]; held = same;"), push},
		{"the new value itself, let out as a default", settleList("const { kept = items } = other; held = kept;"),
			settleList("const kept = other.kept ?? items; held = kept;"), push},

		{"the caller's part, taken back", turned("let { stops } = route; stops = turn(stops); return stops;"),
			turned("let stops = route.stops; stops = turn(stops); return stops;"), reverse},
		{"one that may be the caller's", turned("const { maybe = [] } = route; return turn(maybe);"),
			turned("const maybe = route.maybe ?? []; return turn(maybe);"), reverse},
		{"a copy's part", turned("const copy = { ...route }; const { stops } = copy; return turn(stops);"),
			turned("const copy = { ...route }; const stops = copy.stops; return turn(stops);"), reverse},
		{"what is left of a list", turned("const [first, ...rest] = list; use(first); return turn(rest);"),
			turned("const rest = list.slice(1); return turn(rest);"), nil},
		{"what is left of a list, read again",
			turned("const [, ...rest] = list; const next = turn(rest); return [rest, next];"),
			turned("const rest = list.slice(1); const next = turn(rest); return [rest, next];"), reverse},
		{"what is left of what is left",
			turned("const [, ...others] = list; const [, ...rest] = others; return turn(rest);"),
			turned("const others = list.slice(1); const rest = others.slice(1); return turn(rest);"), nil},
		{"what is left of each list in a loop",
			turned("for(const [, ...rest] of route.rows) use(turn(rest)); return 1;"),
			turned("for(const row of route.rows) { const rest = row.slice(1); use(turn(rest)); } return 1;"), nil},
		{"what is left of a helper's own answer", turned("const [, ...rest] = turn([...list]); return turn(rest);"),
			turned("const made = turn([...list]); const rest = made.slice(1); return turn(rest);"), nil},
		{"what is left of a list, to a helper that keeps it", kept("const [, ...rest] = list; return keep(rest);"),
			kept("const rest = list.slice(1); return keep(rest);"), reverse},
		{"what is left of each list, to a helper that keeps it",
			kept("for(const [, ...rest] of [list]) keep(rest); return 1;"),
			kept("for(const row of [list]) { const rest = row.slice(1); keep(rest); } return 1;"), reverse},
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
	const early = " const kept: string[] = []; if(!stops[0]) return kept; kept.push(...stops); return kept;"
	pairs = append(pairs, []callerDataMutationMeeting{
		{"a maker that gives back a part of what it's handed", made("const { stops } = route; return stops;"),
			made("const stops = route.stops; return stops;"), reverse},
		{"a maker that gives back what is left", made("const [, ...rest] = route.stops; return rest;"),
			made("const rest = route.stops.slice(1); return rest;"), nil},
		{"a maker with an early way out and a part it only reads",
			made("const { stops } = route;" + early), made("const stops = route.stops;" + early), nil},
		{"a ring that hands itself the caller's part",
			ring("const { stops } = route; if(left) walk(stops, route, left - 1);"),
			ring("const stops = route.stops; if(left) walk(stops, route, left - 1);"), push},
		{"a ring that hands itself the caller's part in a callback",
			ring("route.list.forEach(({ tags }) => { walk(tags, route, left - 1); });"),
			ring("route.list.forEach((stop) => { const tags = stop.tags; walk(tags, route, left - 1); });"), push},
		{"a ring that walks on with its own list in a callback",
			ring("route.list.forEach(({ note }) => { use(note); walk(items, route, left - 1); });"),
			ring("route.list.forEach((stop) => { use(stop.note); walk(items, route, left - 1); });"), nil},
		{"a ring that hands its list to a callback's pattern",
			ring("[[items, left] as const].forEach(([each]) => { use(each.length); });"),
			ring("[[items, left] as const].forEach((pair) => { const each = pair[0]; use(each.length); });"), push},
	}...)
	rows := make([]callerDataMutationRow, 0, 2*len(pairs))
	for _, pair := range pairs {
		rows = append(rows,
			callerDataMutationRow{pair.name + ", by a pattern", pair.pattern, pair.want},
			callerDataMutationRow{pair.name + ", by a dot", pair.dotted, pair.want},
		)
	}
	callerDataMutationRunRows(test, rows)
}
