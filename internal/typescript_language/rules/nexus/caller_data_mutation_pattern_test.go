package nexus

import (
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationRouteTypes are the shapes the rows about patterns take apart: a caller's route, with a stop of its
// own, lists, tables and collections of them, and some of a host's objects.
var callerDataMutationRouteTypes = strings.Join([]string{
	"import { useState } from 'react';",
	"type StopType = { note: string; tags: string[] };",
	"type RouteType = {",
	"    stops: string[]; tail: StopType; list: StopType[]; fixed: readonly StopType[]; maybe?: string[];",
	"    pair: [StopType, StopType]; rows: StopType[][]; byId: Record<string, StopType>; seen: Set<string>;",
	"    marks: Set<StopType>; byName: Map<string, StopType>; steps: Generator<StopType>; panel: PanelInterface;",
	"    element: HostElementInterface; result: PromiseFulfilledResult<StopType>; loose: any;",
	"    tables: PromiseFulfilledResult<Record<string, StopType>>; fixedById: Readonly<Record<string, StopType>>;",
	"};",
	"type ShelfType = { [id: string]: StopType };",
	"interface BadgeInterface extends HostElementInterface { label: string }",
	"class GaugeClass {",
	"    #names: string[] = [];",
	"    get names(): string[] { return this.#names; }",
	"    set names(next: string[]) { this.#names = next; }",
	"}",
	"declare const spare: StopType;",
	"",
}, "\n")

// callerDataMutationInRoute is a function that gives an answer around some statements, handed a route, a key, a table,
// a host's element and two objects that hold more than data. It's no helper, so a write in it to what its caller owns
// is reported where it stands.
func callerDataMutationInRoute(statements string) string {
	return callerDataMutationRouteTypes + strings.Join([]string{
		"export function changed(",
		"    route: RouteType, key: string, shelf: ShelfType, element: HostElementInterface,",
		"    badge: BadgeInterface, gauge: GaugeClass,",
		"): number {",
		"    const made: StopType = { note: '', tags: [] };",
		"    const fresh: { spare?: StopType } = {};",
		"    " + statements,
		"    use([made, fresh]);",
		"    return 1;",
		"}",
		"",
	}, "\n")
}

// callerDataMutationPairHelpers are helpers the pairs can hand a part to, each changing it in one way.
var callerDataMutationPairHelpers = strings.Join([]string{
	"function strip(stop: StopType): void { stop.note = ''; }",
	"function tag(held: { tags: string[] }): void { held.tags.push('a'); }",
	"function clearTags(held: { tags: string[] }): void { held.tags = []; }",
	"function stripAll(list: StopType[]): void { for(const stop of list) stop.note = ''; }",
	"function flip(list: StopType[]): void { list.reverse(); }",
	"function stripTail(held: { tail: StopType }): void { held.tail.note = ''; }",
	"function stripAt(table: Record<string, StopType>, key: string): void { table[key]!.note = ''; }",
	"function label(names: string[]): void { names.push('a'); }",
	"function mark(data: Record<string, string>): void { data['x'] = '1'; }",
	"",
}, "\n")

// callerDataMutationPair is a part taken by a pattern and the same part taken by its dotted form, each with the same
// write to it or handed to the same helper, and the text the findings cover in both, one to a line, empty where both
// are quiet.
type callerDataMutationPair struct {
	name    string
	pattern string
	dotted  string
	want    string
}

// callerDataMutationRunPairs runs both sides of each pair and wants the same of them.
func callerDataMutationRunPairs(test *testing.T, pairs []callerDataMutationPair) {
	test.Helper()
	for _, pair := range pairs {
		for _, side := range []struct{ name, statements string }{
			{"by a pattern", pair.pattern}, {"by a dot", pair.dotted},
		} {
			test.Run(pair.name+"/"+side.name, func(test *testing.T) {
				test.Parallel()
				result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
					callerDataMutationInRoute(side.statements), callerDataMutationPairHelpers))
				if pair.want == "" {
					rule_testing.ExpectClean(test, result)
					return
				}
				correctnessNoCallerDataMutationExpect(test, result, strings.Split(pair.want, "\n")...)
			})
		}
	}
}

// A part of the caller's data that is taken by a pattern is the caller's own as much as one taken by a dot.
func TestAPartTakenByAPatternReportsAsItsDottedFormDoes(test *testing.T) {
	test.Parallel()

	callerDataMutationRunPairs(test, []callerDataMutationPair{
		{"a list", "const { stops } = route; stops.push('a');",
			"const stops = route.stops; stops.push('a');", "stops.push"},
		{"an object", "const { tail } = route; tail.note = '';",
			"const tail = route.tail; tail.note = '';", "tail.note"},
		{"a list one further in", "const { tail: { tags } } = route; tags.push('a');",
			"const tags = route.tail.tags; tags.push('a');", "tags.push"},
		{"an element", "const [first] = route.list; first!.note = '';",
			"const first = route.list[0]; first!.note = '';", "first!.note"},
		{"a Set", "const { seen } = route; seen.add('a');",
			"const seen = route.seen; seen.add('a');", "seen.add"},
		{"a table's member, by a key", "const { [key]: stop } = route.byId; stop!.note = '';",
			"const stop = route.byId[key]; stop!.note = '';", "stop!.note"},
		{"a part of each element, in a loop", "for(const { tags } of route.list) tags.push('a');",
			"for(const stop of route.list) { const tags = stop.tags; tags.push('a'); }", "tags.push"},
		{"the elements that are left", "const [, ...others] = route.list; for(const other of others) other.note = '';",
			"const others = route.list.slice(1); for(const other of others) other.note = '';", "other.note"},

		{"under another name", "const { stops: names } = route; names.push('a');",
			"const names = route.stops; names.push('a');", "names.push"},
		{"by a name in quotes", "const { 'stops': names } = route; names.push('a');",
			"const names = route['stops']; names.push('a');", "names.push"},
		{"by a name in brackets", "const { ['stops']: names } = route; names.push('a');",
			"const names = route['stops']; names.push('a');", "names.push"},
		{"by a `let` that is never written again", "let { stops } = route; stops.push('a');",
			"let stops = route.stops; stops.push('a');", "stops.push"},
		{"out of what a pattern took", "const { tail } = route; const { tags } = tail; tags.push('a');",
			"const tail = route.tail; const tags = tail.tags; tags.push('a');", "tags.push"},
		{"a readonly table's member, by a key", "const { [key]: stop } = route.fixedById; stop!.note = '';",
			"const stop = route.fixedById[key]; stop!.note = '';", "stop!.note"},
		{"a table's member, by its name", "const { ada } = route.byId; ada!.note = '';",
			"const ada = route.byId['ada']; ada!.note = '';", "ada!.note"},
		{"a table's member, by its name, one further in", "const { byId: { ada } } = route; ada!.note = '';",
			"const ada = route.byId['ada']; ada!.note = '';", "ada!.note"},
		{"a member of a table the project declares", "const { ada } = shelf; ada!.note = '';",
			"const ada = shelf['ada']; ada!.note = '';", "ada!.note"},
		{"a member of each table in a list", "for(const { ada } of [route.byId]) ada!.note = '';",
			"for(const table of [route.byId]) { const ada = table['ada']; ada!.note = ''; }", "ada!.note"},
		{"an element that isn't the first", "const [, second] = route.pair; second.note = '';",
			"const second = route.pair[1]; second.note = '';", "second.note"},
		{"an element of a readonly list", "const [first] = route.fixed; first!.note = '';",
			"const first = route.fixed[0]; first!.note = '';", "first!.note"},
		{"an element by its number", "const { 0: first } = route.list; first!.note = '';",
			"const first = route.list[0]; first!.note = '';", "first!.note"},
		{"the elements of a written list that are left",
			"const [...others] = [made, route.tail]; for(const other of others) other.note = '';",
			"const others = [made, route.tail].slice(0); for(const other of others) other.note = '';", "other.note"},
		{"a property of a type that only wraps the project's",
			"const kept: Readonly<RouteType> = route; const { stops } = kept; stops.push('a');",
			"const kept: Readonly<RouteType> = route; const stops = kept.stops; stops.push('a');", "stops.push"},
		{"an element of an element", "const [[first]] = route.rows; first!.note = '';",
			"const first = route.rows[0]![0]; first!.note = '';", "first!.note"},
		{"an element of a list one further in", "const { list: [first] } = route; first!.note = '';",
			"const first = route.list[0]; first!.note = '';", "first!.note"},
		{"a value out of each pair of a Map", "for(const [, stop] of route.byName) stop.note = '';",
			"for(const pair of route.byName) { const stop = pair[1]; stop.note = ''; }", "stop.note"},
		{"an element of those that are left", "const [, ...[second]] = route.list; second!.note = '';",
			"const second = route.list.slice(1)[0]; second!.note = '';", "second!.note"},
		{"a part of what a search finds",
			"const { tags } = route.list.find((stop) => stop.note === '')!; tags.push('a');",
			"const tags = route.list.find((stop) => stop.note === '')!.tags; tags.push('a');", "tags.push"},
		{"the caller's own beside a new one",
			"const [first, second] = [made, route.tail]; use(first); second.note = '';",
			"const second = [made, route.tail][1]!; second.note = '';", "second.note"},
		{"a project's object beside a host's",
			"const { panel } = route; panel.canvas.fillStyle = 'red'; panel.label = '';",
			"const panel = route.panel; panel.canvas.fillStyle = 'red'; panel.label = '';", "panel.label"},
	})
}

// Where the dotted form is quiet, so is the pattern, and for the same reason: the part is a host's, it may be
// something new, or the function made what it's taken from.
func TestAPartTakenByAPatternIsQuietAsItsDottedFormIs(test *testing.T) {
	test.Parallel()

	callerDataMutationRunPairs(test, []callerDataMutationPair{
		{"a host's table", "const { dataset } = element; dataset['x'] = '1';",
			"const dataset = element.dataset; dataset['x'] = '1';", ""},
		{"a host's list", "const { classNames } = element; classNames.push('a');",
			"const classNames = element.classNames; classNames.push('a');", ""},
		{"a host's object", "const { style } = element; style.color = 'red';",
			"const style = element.style; style.color = 'red';", ""},
		{"a host's table, in a project's object", "const { element: { dataset } } = route; dataset['x'] = '1';",
			"const dataset = route.element.dataset; dataset['x'] = '1';", ""},
		{"a project's part in what a host holds", "const { result: { value: { tags } } } = route; tags.push('a');",
			"const tags = route.result.value.tags; tags.push('a');", ""},
		{"what a host holds, though it's of a project's type", "const { value } = route.result; value.note = '';",
			"const value = route.result.value; value.note = '';", ""},
		{"a member of a table a host holds", "const { value: { ada } } = route.tables; ada!.note = '';",
			"const ada = route.tables.value['ada']; ada!.note = '';", ""},
		{"a host's list, in a type the project adds to", "const { classNames } = badge; classNames.push('a');",
			"const classNames = badge.classNames; classNames.push('a');", ""},
		{"a list behind a setter", "const { names } = gauge; names.push('a');",
			"const names = gauge.names; names.push('a');", ""},
		{"a host's object taken by a pattern from each in a list",
			"for(const { dataset } of [element]) dataset['x'] = '1';",
			"for(const each of [element]) { const dataset = each.dataset; dataset['x'] = '1'; }", ""},

		{"one that may be new", "const { maybe = [] } = route; maybe.push('a');",
			"const maybe = route.maybe ?? []; maybe.push('a');", ""},
		{"one in what may be new", "const { tail: { tags } = made } = route; tags.push('a');",
			"const tags = (route.tail ?? made).tags; tags.push('a');", ""},
		{"an element that may be new", "const [first = made] = route.list; first.note = '';",
			"const first = route.list[0] ?? made; first.note = '';", ""},
		{"an element of a written list that may be new", "const [first = made] = [route.list[0]]; first.note = '';",
			"const first = [route.list[0]][0] ?? made; first.note = '';", ""},
		{"an element of a written list's list that may be new",
			"const [[first] = [made]] = [[route.tail]]; first.note = '';",
			"const first = ([[route.tail]][0] ?? [made])[0]!; first.note = '';", ""},

		{"a list in the properties that are left", "const { tail, ...rest } = route; use(tail); rest.stops.push('a');",
			"const rest = { ...route }; rest.stops.push('a');", ""},
		{"one of the properties that are left", "const { tail, ...rest } = route; use(tail); rest.stops = [];",
			"const rest = { ...route }; rest.stops = [];", ""},
		{"the list of elements that are left",
			"const [first, ...others] = route.list; use(first); others.push(made); others[0] = made;",
			"const others = route.list.slice(1); others.push(made); others[0] = made;", ""},

		{"a copy with a list of its own",
			"const copy = { ...route, stops: [...route.stops] }; const { stops } = copy; stops.push('a');",
			"const copy = { ...route, stops: [...route.stops] }; const stops = copy.stops; stops.push('a');", ""},
		{"one given a list of its own", "let { stops } = route; stops = [...stops]; stops.push('a');",
			"let stops = route.stops; stops = [...stops]; stops.push('a');", ""},
		{"one that may be new, given an element taken off a list",
			"let { spare } = fresh; if(!spare) spare = [...route.list].shift(); spare!.note = '';",
			"let spare = fresh.spare; if(!spare) spare = [...route.list].shift(); spare!.note = '';", ""},
		{"one of each element, given a list of its own",
			"for(let { tags } of route.list) { tags = [...tags]; tags.push('a'); }",
			"for(const stop of route.list) { let tags = stop.tags; tags = [...tags]; tags.push('a'); }", ""},
		{"a new element beside the caller's", "const [first] = [made, ...route.list]; first.note = '';",
			"const first = [made, ...route.list][0]!; first.note = '';", ""},
		{"a new element beside the caller's, by its number",
			"const { 1: second } = [route.tail, made]; second.note = '';",
			"const second = [route.tail, made][1]!; second.note = '';", ""},
		{"a part of a new element beside the caller's", "const [{ tags }] = [made, route.tail]; tags.push('a');",
			"const tags = [made, route.tail][0]!.tags; tags.push('a');", ""},
		{"a new object's part", "const { stops } = { stops: ['b'] }; stops.push('a');",
			"const stops = { stops: ['b'] }.stops; stops.push('a');", ""},
		{"a part of an `any`", "const { loose } = route; const { list } = loose; list.push('a');",
			"const list = route.loose.list; list.push('a');", ""},
		{"a part of an `any`, under a name with a type",
			"const { loose } = route; const { list } = loose; const names: string[] = list; names.push('a');",
			"const list = route.loose.list; const names: string[] = list; names.push('a');", ""},
		{"a part of what a call gives back", "const { tail } = structuredClone(route); tail.note = '';",
			"const tail = structuredClone(route).tail; tail.note = '';", ""},
	})
}

// A pattern takes some things apart that no brackets reach, and those are left alone, though a form with a spread
// reports some. What `useState` gives back is React's, and what goes through a sequence isn't known to be a list.
func TestAnArrayPatternIsFollowedIntoAListAlone(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a list, for comparison", []string{
			callerDataMutationInRoute("const [first] = route.list; first!.note = '';"),
		}, []string{"first!.note"}},
		{"a Set", []string{callerDataMutationInRoute("const [first] = route.marks; first!.note = '';")}, nil},
		{"a Set's elements that are left", []string{
			callerDataMutationInRoute("const [, ...others] = route.marks; others[0]!.note = '';"),
		}, nil},
		{"a Map", []string{callerDataMutationInRoute("const [pair] = route.byName; pair![1].note = '';")}, nil},
		{"a value out of a Map's first pair", []string{
			callerDataMutationInRoute("const [[, stop]] = route.byName; stop!.note = '';"),
		}, nil},
		{"a generator", []string{callerDataMutationInRoute("const [first] = route.steps; first!.note = '';")}, nil},
		{"a list or a Set", []string{
			callerDataMutationRouteTypes,
			"export function either(stops: StopType[] | Set<StopType>): number { const [first] = stops; first!.note = ''; return 1; }",
		}, nil},
		{"one of two kinds of list", []string{
			callerDataMutationRouteTypes,
			"export function either(stops: StopType[] | [StopType]): number { const [first] = stops; first!.note = ''; return 1; }",
		}, []string{"first!.note"}},
		{"a list of a type parameter's", []string{
			callerDataMutationRouteTypes,
			"export function all<ListType extends StopType[]>(stops: ListType): number { const [first] = stops; first!.note = ''; return 1; }",
		}, []string{"first!.note"}},
		{"React's state, in a component whose props are the parameter", []string{
			callerDataMutationRouteTypes,
			"export function Page(props: RouteType): string {",
			"    const [tail, setTail] = useState(props.tail);",
			"    const [stops, setStops] = useState<string[]>(() => props.stops);",
			"    const onClick = () => { tail.note = ''; stops.push('a'); setTail(tail); setStops(stops); };",
			"    use(onClick);",
			"    return tail.note;",
			"}",
		}, nil},
	})
}

// Each place in a list that is written out is known, in one list and in every list of a loop's, so a new object there
// is told from the caller's beside it. Where a spread hides the places, or one of the lists isn't written out, any
// element may be the one.
func TestAPlaceInAWrittenListIsKnownToAPattern(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"the new one of each pair", []string{callerDataMutationInRoute(
			"for(const [into, from] of [[made, route.tail], [spare, route.pair[0]]]) into!.note = from!.note;",
		)}, nil},
		{"the caller's one of each pair", []string{callerDataMutationInRoute(
			"for(const [from, into] of [[made, route.tail], [spare, route.pair[0]]]) into!.note = from!.note;",
		)}, []string{"into!.note"}},
		{"the caller's in one pair alone", []string{callerDataMutationInRoute(
			"for(const [into] of [[made], [route.tail]]) into!.note = '';",
		)}, []string{"into!.note"}},
		{"the new one of a pair in a pair", []string{callerDataMutationInRoute(
			"const [[into, from]] = [[made, route.tail]]; into!.note = from!.note;",
		)}, nil},
		{"the caller's one of a pair in a pair", []string{callerDataMutationInRoute(
			"const [[from, into]] = [[made, route.tail]]; into!.note = from!.note;",
		)}, []string{"into!.note"}},
		{"beside a pair that isn't written out", []string{callerDataMutationInRoute(
			"for(const [into] of [[made], route.pair]) into!.note = '';",
		)}, []string{"into!.note"}},
		{"after a spread", []string{callerDataMutationInRoute(
			"const [, into] = [...route.list, made]; into!.note = '';",
		)}, []string{"into!.note"}},
	})
}

// A part taken by a pattern and handed to a helper is judged as its dotted form handed to that helper is. More is
// followed there than where a write stands: one of two values, a default among them, what `...rest` still shares, and
// an element of anything that gives them one by one.
func TestAPartHandedToAHelperReportsAsItsDottedFormDoes(test *testing.T) {
	test.Parallel()

	callerDataMutationRunPairs(test, []callerDataMutationPair{
		{"an object", "const { tail } = route; strip(tail);", "const tail = route.tail; strip(tail);",
			"call strip(tail)"},
		{"a list one further in", "const { tail: { tags } } = route; label(tags);",
			"const tags = route.tail.tags; label(tags);", "call label(tags)"},
		{"the caller's own beside a new one", "const [first, second] = [made, route.tail]; use(first); strip(second);",
			"const second = [made, route.tail][1]!; strip(second);", "call strip(second)"},
		{"one that may be new", "const { maybe = [] } = route; label(maybe);",
			"const maybe = route.maybe ?? []; label(maybe);", "call label(maybe)"},
		{"one in what may be new", "const { tail: { tags } = made } = route; label(tags);",
			"const tags = (route.tail ?? made).tags; label(tags);", "call label(tags)"},
		{"an element that may be new", "const [first = made] = route.list; strip(first);",
			"const first = route.list[0] ?? made; strip(first);", "call strip(first)"},
		{"a new one where the default is the caller's", "const { spare = route.tail } = fresh; strip(spare);",
			"const spare = fresh.spare ?? route.tail; strip(spare);", "call strip(spare)"},
		{"a new one's part where the default is the caller's",
			"const { spare: { tags } = route.tail } = fresh; label(tags);",
			"const tags = (fresh.spare ?? route.tail).tags; label(tags);", "call label(tags)"},
		{"a new element where the default is the caller's", "const [first = route.tail] = [made]; strip(first);",
			"const first = [made][0] ?? route.tail; strip(first);", "call strip(first)"},
		{"a `let` given the caller's again", "let { tail } = route; tail = route.list[0]!; strip(tail);",
			"let tail = route.tail; tail = route.list[0]!; strip(tail);", "call strip(tail)"},
		{"a `let` that may be new at first", "let { maybe = [] } = route; maybe = route.stops; label(maybe);",
			"let maybe = route.maybe ?? []; maybe = route.stops; label(maybe);", "call label(maybe)"},
		{"a callback's own, given the caller's again",
			"route.list.forEach(({ tags }) => { tags = route.stops; label(tags); });",
			"route.list.forEach((stop) => { let tags = stop.tags; tags = route.stops; label(tags); });",
			"call label(tags)"},
		{"what is left of a list", "const [, ...others] = route.list; stripAll(others);",
			"const others = route.list.slice(1); stripAll(others);", "copy stripAll(others)"},
		{"what is left of an object", "const { stops, ...rest } = route; use(stops); stripTail(rest);",
			"const rest = { ...route }; stripTail(rest);", "copy stripTail(rest)"},
		{"what is left of an object one further in", "const { tail: { ...rest } } = route; tag(rest);",
			"const rest = { ...route.tail }; tag(rest);", "copy tag(rest)"},
		{"what is left of each object in a loop", "for(const { note, ...rest } of route.list) tag(rest);",
			"for(const stop of route.list) { const rest = { ...stop }; tag(rest); }", "copy tag(rest)"},
		{"a table given a member", "const { byId } = route; stripAt(byId, key); byId[key] = made;",
			"const byId = route.byId; stripAt(byId, key); byId[key] = made;", "call stripAt(byId, key)"},
		{"a table's member, by a key", "const { [key]: stop } = route.byId; strip(stop!);",
			"const stop = route.byId[key]; strip(stop!);", "call strip(stop!)"},
		{"a member of a table's copy, by a key",
			"const copy = { ...route.byId }; const { [key]: stop } = copy; strip(stop!);",
			"const copy = { ...route.byId }; const stop = copy[key]; strip(stop!);", "call strip(stop!)"},
		{"a readonly table's member, by a key", "const { [key]: stop } = route.fixedById; strip(stop!);",
			"const stop = route.fixedById[key]; strip(stop!);", "call strip(stop!)"},
		{"a readonly table's member, by a name in quotes", "const { 'ada': ada } = route.fixedById; strip(ada!);",
			"const ada = route.fixedById['ada']; strip(ada!);", "call strip(ada!)"},
		{"a Set's element", "const [first] = route.marks; strip(first!);",
			"const first = [...route.marks][0]; strip(first!);", "call strip(first!)"},
		{"a value out of each pair of a Map", "for(const [, stop] of route.byName) strip(stop);",
			"for(const pair of route.byName) { const stop = pair[1]; strip(stop); }", "call strip(stop)"},
		{"a value out of each of a table's entries", "for(const [, stop] of Object.entries(route.byId)) strip(stop);",
			"for(const pair of Object.entries(route.byId)) { const stop = pair[1]; strip(stop); }", "call strip(stop)"},
		{"a new object's part that is the caller's", "const { tail } = { tail: route.tail }; strip(tail);",
			"const tail = { tail: route.tail }.tail; strip(tail);", "call strip(tail)"},
	})
}

// Handing a part to a helper changes nobody's data where its dotted form changes nobody's.
func TestAPartHandedToAHelperIsQuietAsItsDottedFormIs(test *testing.T) {
	test.Parallel()

	callerDataMutationRunPairs(test, []callerDataMutationPair{
		{"a host's table", "const { dataset } = element; mark(dataset);",
			"const dataset = element.dataset; mark(dataset);", ""},
		{"a host's list", "const { classNames } = element; label(classNames);",
			"const classNames = element.classNames; label(classNames);", ""},
		{"a host's table, in a project's object", "const { element: { dataset } } = route; mark(dataset);",
			"const dataset = route.element.dataset; mark(dataset);", ""},
		{"a host's table, of each in a loop", "for(const { dataset } of [element]) mark(dataset);",
			"for(const each of [element]) { const dataset = each.dataset; mark(dataset); }", ""},
		{"what a host holds, though it's of a project's type", "const { value } = route.result; strip(value);",
			"const value = route.result.value; strip(value);", ""},
		{"a new element beside the caller's", "const [first] = [made, route.tail]; strip(first);",
			"const first = [made, route.tail][0]!; strip(first);", ""},
		{"a new element beside the caller's, or another", "const [first = made] = [made, route.tail]; strip(first);",
			"const first = [made, route.tail][0] ?? made; strip(first);", ""},
		{"a new element beside the caller's, by a `let`",
			"let [first] = [made, route.tail]; first = route.tail; strip(first);",
			"let first = [made, route.tail][0]!; first = route.tail; strip(first);", ""},
		{"a new one or another", "const { spare = made } = fresh; strip(spare);",
			"const spare = fresh.spare ?? made; strip(spare);", ""},
		{"the list that is left, turned around", "const [, ...others] = route.list; others.reverse(); flip(others);",
			"const others = route.list.slice(1); others.reverse(); flip(others);", ""},
		{"the object that is left, given another part",
			"const { stops, ...rest } = route; use(stops); rest.tail = made; stripTail(rest);",
			"const rest = { ...route }; rest.tail = made; stripTail(rest);", ""},
		{"the object that is left, whose own part is set",
			"const { note, ...rest } = route.tail; use(note); clearTags(rest);",
			"const rest = { ...route.tail }; clearTags(rest);", ""},
		{"a part given a list of its own, whose write is reported",
			"const { tail } = route; tail.tags = []; tag(tail);",
			"const tail = route.tail; tail.tags = []; tag(tail);", "tail.tags"},
		{"a new table's member, by a key",
			"const copy = { ada: made }; const { [key as 'ada']: stop } = copy; strip(stop);",
			"const copy = { ada: made }; const stop = copy[key as 'ada']; strip(stop);", ""},
		{"a part of an `any`", "const { loose } = route; const { list } = loose; label(list);",
			"const list = route.loose.list; label(list);", ""},
	})
}

// A pattern in a callback's own parameter takes a part of each element, and is judged as the part taken by a dot is. A
// default of the parameter itself is read on neither side.
func TestAPartACallbacksPatternTakesIsJudgedAsItsDottedForm(test *testing.T) {
	test.Parallel()

	callerDataMutationRunPairs(test, []callerDataMutationPair{
		{"a part", "route.list.forEach(({ tags }) => { const kept = tags; label(kept); });",
			"route.list.forEach((stop) => { const kept = stop.tags; label(kept); });", "call label(kept)"},
		{"a part one further in", "[route].forEach(({ tail: { tags } }) => { const kept = tags; label(kept); });",
			"[route].forEach((each) => { const kept = each.tail.tags; label(kept); });", "call label(kept)"},
		{"one that may be new", "[route].forEach(({ maybe = [] }) => { const kept = maybe; label(kept); });",
			"[route].forEach((each) => { const kept = each.maybe ?? []; label(kept); });", "call label(kept)"},
		{"a new one where the default is the caller's",
			"[fresh].forEach(({ spare = route.tail }) => { const kept = spare; strip(kept); });",
			"[fresh].forEach((each) => { const kept = each.spare ?? route.tail; strip(kept); });", "call strip(kept)"},
		{"what is left of an object",
			"[route].forEach(({ stops, ...rest }) => { use(stops); stripTail(rest); });",
			"[route].forEach((each) => { const rest = { ...each }; stripTail(rest); });", "copy stripTail(rest)"},
		{"what is left of a list", "route.rows.forEach(([, ...others]) => stripAll(others));",
			"route.rows.forEach((row) => { const others = row.slice(1); stripAll(others); });",
			"copy stripAll(others)"},
		{"an element", "route.rows.forEach(([first]) => strip(first!));",
			"route.rows.forEach((row) => { const first = row[0]; strip(first!); });", "call strip(first!)"},
		{"a value of a table's entries", "Object.entries(route.byId).forEach(([, stop]) => strip(stop));",
			"Object.entries(route.byId).forEach((pair) => { const stop = pair[1]; strip(stop); });",
			"call strip(stop)"},
		{"a value of a Map's pairs", "[...route.byName].forEach(([, stop]) => strip(stop));",
			"[...route.byName].forEach((pair) => { const stop = pair[1]; strip(stop); });", "call strip(stop)"},
		{"a value of a Map", "route.byName.forEach(({ tags }) => label(tags));",
			"route.byName.forEach((stop) => { const tags = stop.tags; label(tags); });", "call label(tags)"},
		{"a reduce's element", "route.list.reduce((count, { tags }) => { label(tags); return count; }, 0);",
			"route.list.reduce((count, stop) => { const tags = stop.tags; label(tags); return count; }, 0);",
			"call label(tags)"},
		{"a reduce's running value that starts from the first",
			"route.list.reduce(({ tags }, stop) => { label(tags); return stop; });",
			"route.list.reduce((all, stop) => { const tags = all.tags; label(tags); return stop; });",
			"call label(tags)"},
		{"a member of a table's copy, by a key",
			"[{ ...route.byId }].forEach(({ [key]: stop }) => strip(stop!));",
			"[{ ...route.byId }].forEach((table) => { const stop = table[key]; strip(stop!); });",
			"call strip(stop!)"},
		{"the caller's own, with a new default for the parameter",
			"[route.tail].forEach(({ tags } = made) => label(tags));",
			"[route.tail].forEach((stop = made) => { const tags = stop.tags; label(tags); });", "call label(tags)"},
		{"the caller's own element, with a new default for the parameter",
			"[route.list].forEach(([first] = [made]) => strip(first!));",
			"[route.list].forEach((list = [made]) => { const first = list[0]; strip(first!); });",
			"call strip(first!)"},

		{"a host's table", "[element].forEach(({ dataset }) => mark(dataset));",
			"[element].forEach((each) => { const dataset = each.dataset; mark(dataset); });", ""},
		{"a host's table, in a project's object", "[route].forEach(({ element: { dataset } }) => mark(dataset));",
			"[route].forEach((each) => { const dataset = each.element.dataset; mark(dataset); });", ""},
		{"a host's table, of a reduce's element",
			"[element].reduce((count, { dataset }) => { mark(dataset); return count; }, 0);",
			"[element].reduce((count, each) => { const dataset = each.dataset; mark(dataset); return count; }, 0);",
			""},
		{"what a host holds, though it's of a project's type", "[route.result].forEach(({ value }) => strip(value));",
			"[route.result].forEach((each) => { const value = each.value; strip(value); });", ""},
		{"a reduce's running value that starts from a new one",
			"route.list.reduce(({ tags }) => { label(tags); return made; }, made);",
			"route.list.reduce((all) => { const tags = all.tags; label(tags); return made; }, made);", ""},
		{"a new element, with the caller's own for the parameter's default",
			"[[made]].forEach(([first] = [route.tail]) => strip(first!));",
			"[[made]].forEach((list = [route.tail]) => { const first = list[0]; strip(first!); });", ""},
		{"a part given a list of its own, whose write isn't followed",
			"[route].forEach(({ tail }) => { tail.tags = []; tag(tail); });",
			"[route].forEach((each) => { const tail = each.tail; tail.tags = []; tag(tail); });", ""},
		{"one given a list of its own", "route.list.forEach(({ tags }) => { tags = [...tags]; label(tags); });",
			"route.list.forEach((stop) => { let tags = stop.tags; tags = [...tags]; label(tags); });", ""},
		{"a part of an `any`", "[route.loose].forEach(({ list }) => label(list));",
			"[route.loose].forEach((loose) => { const list = loose.list; label(list); });", ""},
		{"a part written where it's taken", "route.list.forEach(({ tags }) => { tags.push('a'); });",
			"route.list.forEach((stop) => { stop.tags.push('a'); });", ""},
	})
}

// A default in the function's head stands in for a caller who hands over nothing, so a write to what one did hand over
// is reported. In the body, a name with a default may be the new list, and is quiet.
func TestADefaultInAFunctionsHeadIsStillTheCallers(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"in the parameter's own pattern", []string{
			"export function last({ stops = [] }: { stops?: string[] }): string | undefined { return stops.pop(); }",
		}, []string{"stops.pop"}},
		{"of the parameter itself", []string{
			"export function last(stops: string[] = []): string | undefined { return stops.pop(); }",
		}, []string{"stops.pop"}},
		{"in a pattern in the body", []string{
			"export function last(route: { stops?: string[] }): string | undefined {",
			"    const { stops = [] } = route;",
			"    return stops.pop();",
			"}",
		}, nil},
		{"by `??` in the body", []string{
			"export function last(route: { stops?: string[] }): string | undefined {",
			"    const stops = route.stops ?? [];",
			"    return stops.pop();",
			"}",
		}, nil},
		{"a parameter that is given another value", []string{
			"export function last(stops?: string[]): string | undefined { stops = stops ?? []; return stops.pop(); }",
		}, nil},
	})
}

// A part of React's state is followed back through the same patterns, so a call that hands one to a helper is reported,
// as one that hands over the whole state is.
func TestACallThatHandsOnAPartOfReactsStateReports(test *testing.T) {
	test.Parallel()

	for _, row := range []struct{ name, taken, handed, want string }{
		{"the state", "const [tail, setTail] = useState<StopType>(spare);", "tag(tail); setTail(spare);",
			"call tag(tail)"},
		{"the state, or a default", "const [tail = spare, setTail] = useState<StopType | undefined>(spare);",
			"tag(tail); setTail(spare);", "call tag(tail)"},
		{"a part of it, by a pattern in the pattern", "const [{ tail }, setRoute] = useState<RouteType>(route);",
			"tag(tail); setRoute(route);", "call tag(tail)"},
		{"a part of it, by a pattern of its own",
			"const [held, setHeld] = useState<RouteType>(route); const { tail } = held;", "tag(tail); setHeld(route);",
			"call tag(tail)"},
		{"an element of it", "const [held, setHeld] = useState<StopType[]>([]); const [first] = held;",
			"tag(first!); setHeld([]);", "call tag(first!)"},
		{"what is left of it", "const [held, setHeld] = useState<StopType>(spare); const { note, ...rest } = held;",
			"tag({ ...rest, note }); setHeld(spare);", "copy tag({ ...rest, note })"},
		{"a part of it, in its updater", "const [held, setHeld] = useState<RouteType>(route); use(held);",
			"setHeld((current) => { tag(current.tail); return route; });", "call tag(current.tail)"},
		{"a part of it, by its updater's pattern", "const [held, setHeld] = useState<RouteType>(route); use(held);",
			"setHeld(({ tail }) => { tag(tail); return route; });", "call tag(tail)"},
		{"an element of it, by its updater's pattern", "const [held, setHeld] = useState<StopType[]>([]); use(held);",
			"setHeld(([first]) => { tag(first!); return []; });", "call tag(first!)"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
				callerDataMutationRouteTypes,
				"function tag(stop: StopType): void { stop.tags.push('a'); }",
				"declare const route: RouteType;",
				"export function Page(): string { "+row.taken+" "+row.handed+" return ''; }",
			))
			correctnessNoCallerDataMutationExpect(test, result, row.want)
		})
	}
}

// A key worked out as it runs may name a host's own property, which brackets don't tell and a pattern does by what it
// takes apart.
func TestAKeyInAPatternOnAHostsObjectIsQuiet(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"by a name in brackets", []string{
			callerDataMutationInRoute("const { ['dataset']: data } = element; data['x'] = '1';"),
		}, nil},
		{"by a key", []string{callerDataMutationRouteTypes,
			"export function marked(element: HostElementInterface, key: 'dataset'): number {",
			"    const { [key]: data } = element;",
			"    data['x'] = '1';",
			"    return 1;",
			"}",
		}, nil},
		{"by a key, on a project's object", []string{callerDataMutationRouteTypes,
			"export function marked(route: RouteType, key: 'stops'): number {",
			"    const { [key]: names } = route;",
			"    names.push('a');",
			"    return 1;",
			"}",
		}, []string{"names.push"}},
	})
}

// A pattern somebody is still typing is judged without a crash: each one is cut short after every token of it, and each
// token is left out of it, with a write to what it takes, and a helper handed it, still standing below.
func TestAHalfWrittenPatternIsJudged(test *testing.T) {
	test.Parallel()

	const writes = "\n    { part.push('a'); part[0].note = ''; stops.push('a'); rest[0].note = ''; " +
		"tag(part); stripAll(part); label(stops); stripTail(rest); strip(rest); }"
	tokens := regexp.MustCompile(`\.\.\.|\w+|'[^']*'|\S`)
	for _, pattern := range []string{
		"const { stops } = route",
		"const { 'stops': part, ['tail']: other } = route",
		"const { tail: { tags: part } } = route",
		"const { [key]: part } = route.byId",
		"const { maybe: part = [], ...rest } = route",
		"const { list: [{ tags: part }] } = route",
		"const [, ...part] = route.list",
		"const [[first, part], ...[rest]] = [[made, route.tail], made]",
		"for(const { tags: part } of route.list)",
		"for(const [part, rest] of [[made, route.tail]])",
		"route.list.forEach(({ tags: part = [], ...rest }) =>",
		"route.rows.forEach(([{ tags: part }, ...rest] = []) =>",
	} {
		test.Run(pattern, func(test *testing.T) {
			test.Parallel()
			for _, token := range tokens.FindAllStringIndex(pattern, -1) {
				for _, written := range []string{pattern[:token[1]], pattern[:token[0]] + pattern[token[1]:]} {
					correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
						callerDataMutationInRoute(written+writes), callerDataMutationPairHelpers))
				}
			}
		})
	}
}

// What somebody stated about a parameter reaches a part of it taken by a pattern, as it reaches one taken by a dot, and
// so does what a parameter is: a reduce's own running value, or a set a recursion owns.
func TestAPartTakenByAPatternIsExemptAsItsDottedFormIs(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name string
		// lines hold <part> where the part is taken.
		lines   []string
		pattern string
		dotted  string
		want    []string
	}{
		{"process state", []string{
			"export function mark(route: ProcessStateType<RouteType>): number { <part>; stops.push('a'); return 1; }",
		}, "const { stops } = route", "const stops = route.stops", nil},
		{"an out-parameter by contract", []string{
			"export function mark(route: MutatedType<RouteType>): number { <part>; stops.push('a'); return 1; }",
		}, "const { stops } = route", "const stops = route.stops", nil},
		{"an unmarked parameter beside a marked one", []string{
			"export function mark(route: RouteType, other: MutatedType<RouteType>): number { <part>; stops.push('a'); use(other); return 1; }",
		}, "const { stops } = route", "const stops = route.stops", []string{"stops.push"}},
		{"the running value of a reduce", []string{
			"export function named(list: StopType[]): StopType {",
			"    return list.reduce<StopType>((all, stop) => { <part>; tags.push(stop.note); return all; }, { note: '', tags: [] });",
			"}",
		}, "const { tags } = all", "const tags = all.tags", nil},
		{"a set a recursion owns", []string{
			"type NodeType = { children: NodeType[] };",
			"export function walk(node: NodeType, held: { seen: Set<NodeType> } = { seen: new Set() }): number {",
			"    <part>;",
			"    seen.add(node);",
			"    for(const child of node.children) walk(child, held);",
			"    return seen.size;",
			"}",
		}, "const { seen } = held", "const seen = held.seen", nil},
		{"a parameter that is written again", []string{
			"export function mark(route: RouteType): number { route = { ...route }; <part>; stops.push('a'); return 1; }",
		}, "const { stops } = route", "const stops = route.stops", nil},
		{"a helper that does nothing more", []string{
			"export function mark(route: RouteType): void { <part>; stops.push('a'); }",
		}, "const { stops } = route", "const stops = route.stops", nil},
		{"a call of a helper that hands on its caller's", []string{
			"function mark(route: RouteType): void { <part>; stops.push('a'); }",
			"export function marked(route: RouteType, other: RouteType, last: RouteType): RouteType {",
			"    mark(route);",
			"    mark({ ...other });",
			"    mark({ ...last, stops: [] });",
			"    return route;",
			"}",
		}, "const { stops } = route", "const stops = route.stops",
			[]string{"call mark(route)", "copy mark({ ...other })"}},
		{"a call of a helper that hands it a new list, or one of the caller's elements", []string{
			"function clear(list: StopType[]): void { <part>; if(first) first.note = ''; }",
			"export function cleared(list: StopType[]): number { clear([{ ...list[0]! }]); clear([...list]); return 1; }",
		}, "const [first] = list", "const first = list[0]", []string{"copy clear([...list])"}},
		{"a call of a helper that changes the elements left, with a new list or one of the caller's", []string{
			"function clear(list: StopType[]): void { <part>; for(const other of others) other.note = ''; }",
			"export function cleared(list: StopType[]): number { clear([{ ...list[0]! }]); clear([...list]); return 1; }",
		}, "const [, ...others] = list", "const others = list.slice(1)", []string{"copy clear([...list])"}},
		{"a call of a helper that hands it a table's copy", []string{
			"function clear(byId: Record<string, StopType>, key: string): void { <part>; if(stop) stop.note = ''; }",
			"export function cleared(byId: Record<string, StopType>): number { clear({ ...byId }, 'ada'); return 1; }",
		}, "const { [key]: stop } = byId", "const stop = byId[key]", []string{"copy clear({ ...byId }, 'ada')"}},
	} {
		for _, side := range []struct{ name, take string }{{"by a pattern", row.pattern}, {"by a dot", row.dotted}} {
			test.Run(row.name+"/"+side.name, func(test *testing.T) {
				test.Parallel()
				result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
					callerDataMutationRouteTypes,
					strings.Replace(strings.Join(row.lines, "\n"), "<part>", side.take, 1),
				))
				correctnessNoCallerDataMutationExpect(test, result, row.want...)
				if len(row.want) == 0 {
					rule_testing.ExpectClean(test, result)
				}
			})
		}
	}
}
