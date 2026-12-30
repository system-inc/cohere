package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationMessageDeclared is what each program of TestAFindingSaysWhatToDo starts with.
const callerDataMutationMessageDeclared = `import { useState } from 'react';
type MutatedType<Value> = Value;
interface OrderInterface { lines: string[] }
interface LineInterface { text: string }
function add(lines: string[], line: string): void { lines.push(line); }
function blank(order: OrderInterface): void { order.lines.push(''); }
function clear(lines: LineInterface[]): void { for(const line of lines) line.text = ''; }
`

// callerDataMutationMessageRow is a program, the whole message it gets, and the program again with each piece of that
// advice taken.
type callerDataMutationMessageRow struct {
	name   string
	source string
	want   string
	taken  []string
}

// callerDataMutationMessageCallerRows change what belongs to a function's caller, which a marker can say is meant.
var callerDataMutationMessageCallerRows = []callerDataMutationMessageRow{
	{
		"a parameter written directly",
		`export function closed(lines: string[]) { return lines.push(''); }`,
		"This changes `lines`, which belongs to this function's caller: if that's meant, say so in its type, " +
			"`lines: MutatedType<...>`. If it isn't, change a copy, or return what changed and let the caller " +
			"write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed(lines: MutatedType<string[]>) { return lines.push(''); }`,
			`export function closed(lines: string[]) { return [...lines].push(''); }`,
			`export function closed(lines: string[]) { return [...lines, '']; }`,
		},
	},
	{
		"a parameter handed to a helper",
		`export function closed(lines: string[]) { add(lines, ''); return lines.length; }`,
		"`add` changes `lines`, which belongs to this function's caller: if that's meant, say so in its type, " +
			"`lines: MutatedType<...>`. If it isn't, hand `add` a copy, or return what changed and let the caller " +
			"write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed(lines: MutatedType<string[]>) { add(lines, ''); return lines.length; }`,
			`export function closed(lines: string[]) { const all = [...lines]; add(all, ''); return all.length; }`,
		},
	},
	{
		"a name a parameter's pattern takes, written directly",
		`export function closed({ lines }: OrderInterface) { return lines.push(''); }`,
		"This changes `lines`, which belongs to this function's caller: if that's meant, say so in the type of " +
			"the pattern it's taken by: `MutatedType<...>`. If it isn't, change a copy, or return what changed and " +
			"let the caller write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed({ lines }: MutatedType<OrderInterface>) { return lines.push(''); }`,
			`export function closed({ lines }: OrderInterface) { return [...lines].push(''); }`,
		},
	},
	{
		"a name a list's pattern takes",
		`export function closed([first]: LineInterface[]) { if(first) first.text = ''; return first; }`,
		"This changes `first`, which belongs to this function's caller: if that's meant, say so in the type of " +
			"the pattern it's taken by: `MutatedType<...>`. If it isn't, change a copy, or return what changed and " +
			"let the caller write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed([first]: MutatedType<LineInterface[]>) { if(first) first.text = ''; return first; }`,
			`export function closed([first]: LineInterface[]) { return first && { ...first, text: '' }; }`,
		},
	},
	{
		"another name a pattern gives a part, handed to a helper",
		`export function closed({ lines: rows }: OrderInterface) { add(rows, ''); return 1; }`,
		"`add` changes `rows`, which belongs to this function's caller: if that's meant, say so in the type of " +
			"the pattern it's taken by: `MutatedType<...>`. If it isn't, hand `add` a copy, or return what changed " +
			"and let the caller write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed({ lines: rows }: MutatedType<OrderInterface>) { add(rows, ''); return 1; }`,
			`export function closed({ lines: rows }: OrderInterface) { add([...rows], ''); return 1; }`,
		},
	},
	{
		"a name a parameter's pattern takes, handed to a helper",
		`export function closed({ lines }: OrderInterface) { add(lines, ''); return 1; }`,
		"`add` changes `lines`, which belongs to this function's caller: if that's meant, say so in the type of " +
			"the pattern it's taken by: `MutatedType<...>`. If it isn't, hand `add` a copy, or return what changed " +
			"and let the caller write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed({ lines }: MutatedType<OrderInterface>) { add(lines, ''); return 1; }`,
			`export function closed({ lines }: OrderInterface) { add([...lines], ''); return 1; }`,
		},
	},
	{
		"a copy that shares a property",
		`export function closed(order: OrderInterface) { blank({ ...order }); return 1; }`,
		"`blank` changes `lines`, which a copy still shares with `order`, and `order` belongs to this function's " +
			"caller: copy `lines` as well. If the change is meant, keep the copy and mark `order`'s parameter " +
			"`MutatedType<...>`. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed(order: OrderInterface) { blank({ ...order, lines: [...order.lines] }); return 1; }`,
			`export function closed(order: MutatedType<OrderInterface>) { blank({ ...order }); return 1; }`,
		},
	},
	{
		"a part of a list, which shares its elements",
		`export function closed(lines: LineInterface[]) { const top = lines.slice(0, 2); clear(top); return top; }`,
		"`clear` changes elements that a copy still shares with `lines`, which belongs to this function's caller: " +
			"copy each one as well. If the change is meant, keep the copy and mark `lines`'s parameter " +
			"`MutatedType<...>`. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed(lines: LineInterface[]) {
				const top = lines.slice(0, 2).map((line) => ({ ...line })); clear(top); return top;
			}`,
			`export function closed(lines: MutatedType<LineInterface[]>) {
				const top = lines.slice(0, 2); clear(top); return top;
			}`,
		},
	},
	{
		"a table's values, which are its own",
		`export function closed(table: Record<string, LineInterface>) { clear(Object.values(table)); return 1; }`,
		"`clear` changes elements that a copy still shares with `table`, which belongs to this function's caller: " +
			"copy each one as well. If the change is meant, keep the copy and mark `table`'s parameter " +
			"`MutatedType<...>`. `type MutatedType<Value> = Value` is all the declaration it needs.",
		[]string{
			`export function closed(table: Record<string, LineInterface>) {
				clear(Object.values(table).map((line) => ({ ...line }))); return 1;
			}`,
			`export function closed(table: MutatedType<Record<string, LineInterface>>) {
				clear(Object.values(table)); return 1;
			}`,
		},
	},
}

// callerDataMutationMessageReactRows change React's state or a component's properties, where no marker makes it right.
var callerDataMutationMessageReactRows = []callerDataMutationMessageRow{
	{
		"React's state",
		`export function Page() {
			const [lines, setLines] = useState<string[]>([]);
			return <b onClick={() => { add(lines, ''); setLines(lines); }}>{lines.length}</b>;
		}`,
		"`add` changes `lines`, which React holds as state: the old state changes too, so React may see nothing to " +
			"draw again. Hand `add` a copy, and give the copy to the setter.",
		[]string{`export function Page() {
			const [lines, setLines] = useState<string[]>([]);
			return <b onClick={() => { const all = [...lines]; add(all, ''); setLines(all); }}>{lines.length}</b>;
		}`},
	},
	{
		"a copy that shares a property with React's state",
		`export function Page() {
			const [order, setOrder] = useState<OrderInterface>({ lines: [] });
			const close = () => { const next = { ...order }; blank(next); setOrder(next); };
			return <b onClick={close}>{order.lines.length}</b>;
		}`,
		"`blank` changes `lines`, which a copy still shares with `order`, and React holds `order` as state: copy " +
			"`lines` as well.",
		[]string{`export function Page() {
			const [order, setOrder] = useState<OrderInterface>({ lines: [] });
			const close = () => { const next = { ...order, lines: [...order.lines] }; blank(next); setOrder(next); };
			return <b onClick={close}>{order.lines.length}</b>;
		}`},
	},
	{
		"a copy that shares its elements with React's state",
		`export function Page() {
			const [lines, setLines] = useState<LineInterface[]>([]);
			const close = () => { const next = [...lines]; clear(next); setLines(next); };
			return <b onClick={close}>{lines.length}</b>;
		}`,
		"`clear` changes elements that a copy still shares with `lines`, which React holds as state: copy each one " +
			"as well.",
		[]string{`export function Page() {
			const [lines, setLines] = useState<LineInterface[]>([]);
			const close = () => { const next = lines.map((line) => ({ ...line })); clear(next); setLines(next); };
			return <b onClick={close}>{lines.length}</b>;
		}`},
	},
	{
		"a component's properties, handed to a helper",
		`export function Lines({ lines }: OrderInterface) { add(lines, ''); return <b>{lines.length}</b>; }`,
		"`add` changes `lines`, which belongs to the component that rendered this one, and nothing tells it: hand " +
			"`add` a copy, or call back with what should change.",
		[]string{
			`export function Lines({ lines }: OrderInterface) {
				const all = [...lines]; add(all, ''); return <b>{all.length}</b>;
			}`,
			`export function Lines(properties: { lines: string[]; onAdd: (line: string) => void }) {
				return <b onClick={() => properties.onAdd('')}>{properties.lines.length}</b>;
			}`,
		},
	},
	{
		"a component's properties, written directly",
		`export function Lines(properties: OrderInterface) {
			properties.lines.sort(); return <b>{properties.lines.length}</b>;
		}`,
		"This changes `properties`, which belongs to the component that rendered this one, and nothing tells it: " +
			"change a copy, or call back with what should change.",
		[]string{`export function Lines(properties: OrderInterface) {
			const lines = [...properties.lines].sort(); return <b>{lines.length}</b>;
		}`},
	},
	{
		"a copy that shares a property with a component's",
		`export function Lines(properties: OrderInterface) { blank({ ...properties }); return <b />; }`,
		"`blank` changes `lines`, which a copy still shares with `properties`, and `properties` belongs to the " +
			"component that rendered this one: copy `lines` as well.",
		[]string{`export function Lines(properties: OrderInterface) {
			blank({ ...properties, lines: [...properties.lines] }); return <b />;
		}`},
	},
	{
		"a copy that shares its elements with a component's",
		`export function Lines({ lines }: { lines: LineInterface[] }) { clear([...lines]); return <b />; }`,
		"`clear` changes elements that a copy still shares with `lines`, which belongs to the component that " +
			"rendered this one: copy each one as well.",
		[]string{`export function Lines({ lines }: { lines: LineInterface[] }) {
			clear(lines.map((line) => ({ ...line }))); return <b />;
		}`},
	},
	{
		"what a function with a capital is handed beside something else, which no component is",
		`export function Closed(lines: string[], line: string) { return lines.push(line); }`,
		"This changes `lines`, which belongs to this function's caller: if that's meant, say so in its type, " +
			"`lines: MutatedType<...>`. If it isn't, change a copy, or return what changed and let the caller " +
			"write it. `type MutatedType<Value> = Value` is all the declaration it needs.",
		nil,
	},
}

// Each finding says whose data is changed, by its name there, and what to do, and a program that does what it says is
// clean.
func TestAFindingSaysWhatToDo(test *testing.T) {
	test.Parallel()

	const file = "/repository/source/Page.tsx"
	run := func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
			file:                                    callerDataMutationMessageDeclared + source,
			correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
		}, file)
	}
	for _, rows := range [][]callerDataMutationMessageRow{
		callerDataMutationMessageCallerRows,
		callerDataMutationMessageReactRows,
	} {
		for _, row := range rows {
			test.Run(row.name, func(test *testing.T) {
				test.Parallel()
				result := run(test, row.source)
				if len(result.Diagnostics) != 1 || result.Diagnostics[0].Message.Description != row.want {
					test.Fatalf("want the one finding %q, got %v", row.want, result.Diagnostics)
				}
				for _, taken := range row.taken {
					rule_testing.ExpectClean(test, run(test, taken))
				}
			})
		}
	}
}

// Findings at one call each name whose data it is, and what's a name for React's state is the state's own wherever the
// name that is handed over stands for a copy or for something else as well.
func TestFindingsAtOneCallNameEachItsOwn(test *testing.T) {
	test.Parallel()

	const page = `export function Page(lines: LineInterface[], isNew: boolean) {
		const [cart, setCart] = useState<LineInterface[]>([]);
		const [kept, setKept] = useState<LineInterface[]>([]);
		const onClick = () => { BODY setCart([]); setKept([]); };
		return <b onClick={onClick}>{cart.length + kept.length + (isNew ? 1 : 0)}</b>;
	}`
	const updater = `export function Page() {
		const [TAKEN, setOrder] = useState<OrderInterface>({ lines: [] });
		return <b onClick={() => { setOrder((current) => { const next = HANDED; blank(next); return next; }); }} />;
	}`
	in := func(body string) string { return strings.Replace(page, "BODY", body, 1) }
	updating := func(taken string, handed string) string {
		return strings.NewReplacer("TAKEN", taken, "HANDED", handed).Replace(updater)
	}
	for _, row := range []struct {
		name   string
		source string
		want   []string
	}{
		{"two parameters in one copy", `export function closed(home: LineInterface[], away: LineInterface[]) {
			clear([...home, ...away]); return 1;
		}`, []string{
			"elements that a copy still shares with `away`, which belongs to this function's caller",
			"elements that a copy still shares with `home`, which belongs to this function's caller",
		}},
		{"two objects in one copy", `export function closed(one: OrderInterface, two: Partial<OrderInterface>) {
			blank({ ...one, ...two }); return 1;
		}`, []string{
			"`lines`, which a copy still shares with `one`, and `one` belongs to this function's caller",
			"`lines`, which a copy still shares with `two`, and `two` belongs to this function's caller",
		}},
		{"React's state and a parameter in one copy", in("clear([...cart, ...lines]);"), []string{
			"elements that a copy still shares with `cart`, which React holds as state",
			"elements that a copy still shares with `lines`, which belongs to this function's caller",
		}},
		{"a choice of two of React's", in("clear(isNew ? cart : kept);"), []string{
			"`cart`, which React holds as state", "`kept`, which React holds as state",
		}},
		{"a name for two of React's", in("let all = cart; if(isNew) all = kept; clear(all);"), []string{
			"`cart`, which React holds as state", "`kept`, which React holds as state",
		}},
		{"a name for one of React's", in("const all = cart; clear(all);"),
			[]string{"`all`, which React holds as state"}},
		{"a part of a name for one of React's",
			updating("order", "{ lines: [] }; const all = order; add(all.lines, '')"),
			[]string{"`all`, which React holds as state"}},
		{"one of React's with no name where it's handed over", in("clear(isNew ? cart : []);"),
			[]string{"`cart`, which React holds as state"}},
		{"the state in its updater, by the name it has there", updating("order", "current"),
			[]string{"`next`, which React holds as state"}},
		{"a copy in the updater", updating("order", "{ ...current }"),
			[]string{"`lines`, which a copy still shares with `order`, and React holds `order` as state"}},
		{"a copy in the updater of a state that is never named", updating("", "{ ...current }"),
			[]string{"`lines`, which a copy still shares with `state`, and React holds `state` as state"}},
		{"a copy in the updater of a state that is taken apart", updating("{ lines }", "{ ...current }"),
			[]string{"`lines`, which a copy still shares with `state`, and React holds `state` as state"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, map[string]string{
				"/repository/source/Page.tsx":           callerDataMutationMessageDeclared + row.source,
				correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
			}, "/repository/source/Page.tsx")
			if len(result.Diagnostics) != len(row.want) {
				test.Fatalf("want %d findings, got %v", len(row.want), result.Diagnostics)
			}
			for index, want := range row.want {
				if got := result.Diagnostics[index].Message.Description; !strings.Contains(got, " changes "+want+":") {
					test.Errorf("finding %d reads %q, want it to change %q", index, got, want)
				}
			}
		})
	}
}

// A function with a capital is a component only in a file that can hold one.
func TestAFindingSpeaksOfAComponentInAFileThatHoldsThem(test *testing.T) {
	test.Parallel()

	const source = `export function Closed(order: { lines: string[] }) { return order.lines.push(''); }`
	for file, whose := range map[string]string{
		"/repository/source/Closed.tsx": "which belongs to the component that rendered this one",
		"/repository/source/Closed.ts":  "which belongs to this function's caller",
	} {
		result := rule_testing.RunTyped(test, CorrectnessNoCallerDataMutation, file, source)
		if len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message.Description, whose) {
			test.Errorf("in %s, want the one finding to say %q, got %v", file, whose, result.Diagnostics)
		}
	}
}
