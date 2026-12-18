package react

// Rows for hir.UnwrapPreservesMemoization: a verdict per shape the design names, the ten real sites the probe found
// reading Identical where upstream's memoization changes, each reduced and written fresh, and a row per
// array-callback method. Every row's exact source was compiled through babel-plugin-react-compiler 1.0.0 with
// each memo unwrapped, `useMemo(() => value, deps)` as `value` and `useCallback(fn, deps)` as `fn`, and its comment
// says what upstream does. A row reading Undecided must never read Identical: that is the fix it keeps from a
// fixer.

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unwrapRowPrelude declares what the rows' components read, in every row's file.
const unwrapRowPrelude = `import {memo, useMemo, useCallback, useState, useEffect, useRef} from 'react';

declare function addCommas(value: number): string;
declare function buildOptions(labels: {night: string}): {id: string; name: string}[];
declare function useLabels(): {night: string; title: string};
declare function useModel(): {columns: {id: string}[]};
declare function splitText(text: string, separator: string): {offset: number; text: string}[];
declare function useIssueRequest(id: string | null): {issue?: {title: string; status: string; occurrences: {id: string; stack: string}[]}; refresh: () => Promise<void>};
declare function useSetStatusRequest(): {execute: (input: {id: string; kind: string}) => Promise<void>};
declare const Context: any;
declare const Dialog: any;
declare const Pie: any;
declare const statuses: string[];
declare const Reviews: {id: string; featured: boolean; image?: string}[];
declare const Clock: {nowAsDate(): Date};
`

// unwrapRow is one memo call and the verdict on unwrapping it.
type unwrapRow struct {
	name string
	// source is the component, after unwrapRowPrelude.
	source string
	// function names the function holding the row's one memo call.
	function string
	state    hir.UnwrapState
	// reason is text the verdict's reason holds.
	reason string
}

var unwrapRows = []unwrapRow{
	{
		// Upstream: Identical.
		name: "a pure computation",
		source: `export function Pure(properties: {price: number; quantity: number}) {
  const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
  return <p>{total}</p>;
}
`,
		function: "Pure",
		state:    hir.UnwrapIdentical,
		reason:   "",
	},
	{
		// Upstream: the unwrapped hook calls no hook and writes no JSX, so infer mode stops compiling it and its array
		// is fresh every render.
		name: "a hook returning a fresh array",
		source: `export function useLinks(properties: {items: {id: string}[]}) {
  return useMemo(() => properties.items.reduce(function(links: string[], item) {
    links.push(item.id);
    return links;
  }, []), [properties.items]);
}
`,
		function: "useLinks",
		state:    hir.UnwrapDifferent,
		reason:   "infer mode stops compiling it",
	},
	{
		// Upstream: Different; unwrapped, the date is read every render.
		name: "a snapshot of the clock",
		source: `export function Snapshot() {
  const now = useMemo(() => Clock.nowAsDate(), []);
  return <time>{now.toISOString()}</time>;
}
`,
		function: "Snapshot",
		state:    hir.UnwrapDifferent,
		reason:   "",
	},
	{
		// Upstream: Identical; the callback reads the ref, which isn't a read during render.
		name: "a ref read inside a callback",
		source: `export function Focus(properties: {label: string}) {
  const input = useRef<HTMLInputElement>(null);
  const focus = useCallback(() => {
    input.current?.focus();
  }, []);
  return <button onClick={focus}>{properties.label}</button>;
}
`,
		function: "Focus",
		state:    hir.UnwrapIdentical,
		reason:   "",
	},
	{
		// Upstream: Identical.
		name: "a callback in an effect's dependencies",
		source: `export function Loader(properties: {load: () => void}) {
  const load = useCallback(() => {
    properties.load();
  }, [properties]);
  useEffect(() => {
    load();
  }, [load]);
  return <span />;
}
`,
		function: "Loader",
		state:    hir.UnwrapIdentical,
		reason:   "",
	},
	{
		// Upstream: Identical.
		name: "a side effect inside a callback",
		source: `export function Logger(properties: {label: string}) {
  const log = useCallback(() => {
    console.log(properties.label);
  }, [properties.label]);
  return <button onClick={log}>{properties.label}</button>;
}
`,
		function: "Logger",
		state:    hir.UnwrapIdentical,
		reason:   "",
	},
	{
		// Upstream: Identical. The value is the callback itself, neither the receiver nor a capture of one, so the
		// array-callback path doesn't apply.
		name: "a memo value handed to map as its callback",
		source: `export function Doubler(properties: {values: number[]}) {
  const double = useMemo(() => (value: number) => value * 2, []);
  return <p>{properties.values.map(double).join(',')}</p>;
}
`,
		function: "Doubler",
		state:    hir.UnwrapIdentical,
		reason:   "",
	},
	{
		// Upstream compiles the callback handed to `memo`; hir.Compilation can't reach it, so the unwrap is undecided.
		name: "a memo inside a memo callback",
		source: `export const Card = memo(function Card(properties: {label: string; count: number}) {
  const doubled = useMemo(() => properties.count * 2, [properties.count]);
  return <p>{properties.label}{doubled}</p>;
});
`,
		function: "Card",
		state:    hir.UnwrapUndecided,
		reason:   "reads the function holding it as Undecided",
	},
	{
		// Reduced from a Structure site. Upstream: Different; unwrapped, the items' range grows into the map.
		name: "Accordion's items mapped",
		source: `export function Shelf(properties: {items: {title: string}[]; label?: string}) {
  const items = useMemo(
    function() {
      return properties.items.map((item) => ({title: item.title, open: false}));
    },
    [properties.items],
  );
  const rendered = items.map(function(item) {
    return <li>{item.title}{properties.label}</li>;
  });
  return <ul>{rendered}</ul>;
}
`,
		function: "Shelf",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.map`",
	},
	{
		// Reduced from a www site. Upstream: Different.
		name: "StackPackageSelector's options found",
		source: `export function PackagePicker() {
  const labels = useLabels();
  const [chosen, setChosen] = useState('');
  const options = useMemo(function() {
    return buildOptions(labels);
  }, [labels]);
  return (
    <div onClick={function(value: string) {
      const found = options.find(function(option) { return option.id === value; });
      if(found) setChosen(found.id);
    }}>
      {options.map(function(option) { return <b key={option.id}>{option.name}{chosen}</b>; })}
    </div>
  );
}
`,
		function: "PackagePicker",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.map`",
	},
	{
		// Reduced from a www site. Upstream: Different.
		name: "ReviewsContent's reviews filtered",
		source: `export function ReviewList(properties: {featuredOnly: boolean; limit?: number}) {
  const filtered = useMemo(function() {
    let reviews = Reviews;
    if(properties.featuredOnly) {
      reviews = reviews.filter(function(review) { return review.featured; });
    }
    if(properties.limit) {
      reviews = reviews.slice(0, properties.limit);
    }
    return reviews;
  }, [properties.featuredOnly, properties.limit]);
  const images = filtered.filter(function(review) { return review.image; });
  return <ul data-count={images.length}>{filtered.map(function(review) { return <li key={review.id}>{review.id}</li>; })}</ul>;
}
`,
		function: "ReviewList",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.filter`",
	},
	{
		// Reduced from a Structure site. Upstream: Different.
		name: "AnimatedText's tokens mapped",
		source: `export function Words(properties: {text: string; mode?: 'Word' | 'Line'; className?: string}) {
  const mode = properties.mode ?? 'Word';
  const tokens = useMemo(function() {
    switch(mode) {
      case 'Line':
        return splitText(properties.text, '\n');
      default:
        return splitText(properties.text, ' ');
    }
  }, [properties.text, mode]);
  return <p className={properties.className}>{tokens.map(function(token) { return <span key={token.offset}>{token.text}</span>; })}</p>;
}
`,
		function: "Words",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.map`",
	},
	{
		// Reduced from a Structure site. Upstream: Different.
		name: "NotificationsContainer's references captured by a map callback",
		source: `export function Notices(properties: {notices?: {id: string; text: string}[]}) {
  const [hovered, setHovered] = useState(false);
  const references = useMemo(function() {
    return new WeakMap<object, HTMLDivElement>();
  }, []);
  const notices = properties.notices ?? [];
  return (
    <div onMouseEnter={function() { setHovered(true); }}>
      {notices.map(function(notice) {
        return <div key={notice.id} data-hovered={hovered} ref={function(element) { if(element) references.set(notice, element); }}>{notice.text}</div>;
      })}
    </div>
  );
}
`,
		function: "Notices",
		state:    hir.UnwrapUndecided,
		reason:   "captured by the callback handed to `.map`",
	},
	{
		// Reduced from a Structure site. Upstream: Different.
		name: "ObjectTable's lookup captured by a map callback",
		source: `export function FieldTable(properties: {columns?: {name: string; label: string}[]; entries: {key: string; value: string}[]}) {
  const columns = properties.columns;
  const byName = useMemo(function() {
    if(!columns) return undefined;
    const map = new Map<string, {name: string; label: string}>();
    for(const column of columns) {
      map.set(column.name, column);
    }
    return map;
  }, [columns]);
  return <table>{properties.entries.map(function(entry) { return <tr key={entry.key}><td>{byName?.get(entry.key)?.label}</td><td>{entry.value}</td></tr>; })}</table>;
}
`,
		function: "FieldTable",
		state:    hir.UnwrapUndecided,
		reason:   "captured by the callback handed to `.map`",
	},
	{
		// Reduced from a Structure site. Upstream: Different.
		name: "Metrics' series found from a map callback",
		source: `export function MetricsChart(properties: {sources: {id: string; color: string}[]; metrics: Map<string, number[]>}) {
  const sources = properties.sources;
  const metricsById = properties.metrics;
  const withMetrics = useMemo(function() {
    return sources.flatMap(function(source) {
      const metrics = metricsById.get(source.id);
      if(!metrics) return [];
      return [{id: source.id, color: source.color, metrics}];
    });
  }, [sources, metricsById]);
  const ordered = sources.map(function(source) {
    return withMetrics.find(function(current) { return current.id === source.id; });
  });
  return <svg data-count={withMetrics.length}>{ordered.map(function(entry) { return entry ? <path key={entry.id} stroke={entry.color} /> : null; })}</svg>;
}
`,
		function: "MetricsChart",
		state:    hir.UnwrapUndecided,
		reason:   "captured by the callback handed to `.map`",
	},
	{
		// Reduced from a Structure site, whose real form upstream reads as Different (its dependencies widen from
		// `properties` to its paths); this reduction upstream reads as Identical, and the row holds the path the real
		// site takes.
		name: "SystemLogIssueDialog's handler captured by a map callback",
		source: `export function IssueDialog(properties: {issueId: string | null; onOpenChange: (open: boolean) => void; onChanged?: () => void}) {
  const request = useIssueRequest(properties.issueId);
  const setRequest = useSetStatusRequest();
  const occurrences = request.issue?.occurrences ?? [];
  const currentStatus = request.issue?.status;
  const onChanged = properties.onChanged;
  const setStatus = useCallback(async function(status: string) {
    if(!properties.issueId) return;
    await setRequest.execute({id: properties.issueId, kind: status});
    await request.refresh();
    onChanged?.();
  }, [properties.issueId, setRequest, request, onChanged]);
  return (
    <Dialog open={properties.issueId !== null} onOpenChange={properties.onOpenChange}>
      {request.issue ? <h2>{request.issue.title}</h2> : null}
      {statuses.map(function(status) {
        return <button key={status} data-active={currentStatus === status} onClick={function() { void setStatus(status); }}>{status}</button>;
      })}
      {occurrences.map(function(occurrence) { return <pre key={occurrence.id}>{occurrence.stack}</pre>; })}
    </Dialog>
  );
}
`,
		function: "IssueDialog",
		state:    hir.UnwrapUndecided,
		reason:   "captured by the callback handed to `.map`",
	},
	{
		// Reduced from a Structure site. Upstream: Different; unwrapped, `firstId` is a plain local and the loop's
		// scope goes.
		name: "Table's context binding",
		source: `export function Grid(properties: {cell: string; children: unknown}) {
  const model = useModel();
  let firstId: string | undefined;
  for (let index = 0; index < model.columns.length; index++) {
    if (model.columns[index]?.id === 'select') {
      firstId = model.columns[index + 1]?.id;
      break;
    }
  }
  const value = useMemo(function() {
    return {model, styling: {cell: properties.cell, firstId}};
  }, [model, properties.cell, firstId]);
  return <Context.Provider value={value}>{properties.children}</Context.Provider>;
}
`,
		function: "Grid",
		state:    hir.UnwrapUndecided,
		reason:   "the only closure over the context binding `firstId`",
	},
	{
		// Table's shape with a second closure reading `firstId`, so the binding stays context once the factory is
		// gone and the context gate doesn't apply. Upstream: SameChecks, every cache check kept and only code the
		// memo kept alive changing; the port reads Identical, the same memoization.
		name: "a context binding another closure also reads",
		source: `export function SharedGrid(properties: {cell: string; children: unknown}) {
  const model = useModel();
  let firstId: string | undefined;
  for (let index = 0; index < model.columns.length; index++) {
    if (model.columns[index]?.id === 'select') {
      firstId = model.columns[index + 1]?.id;
      break;
    }
  }
  const value = useMemo(function() {
    return {model, styling: {cell: properties.cell, firstId}};
  }, [model, properties.cell, firstId]);
  const describe = function() { return 'first ' + firstId; };
  return <Context.Provider value={value} title={describe()}>{properties.children}</Context.Provider>;
}
`,
		function: "SharedGrid",
		state:    hir.UnwrapIdentical,
		reason:   "",
	},
	{
		// Reduced from a Structure site. Upstream: Different; the formatter only reads `total`, so the JSX freezes
		// nothing and `addCommas(total)` grows its range across `useState`.
		name: "ChoiceDistribution's total read by a closure",
		source: `export function ChartB(properties: {rows: {count: number}[]}) {
  const total = useMemo(function() {
    return properties.rows.reduce(function(sum, row) { return sum + row.count; }, 0);
  }, [properties.rows]);
  const [active, setActive] = useState(0);
  return <section><Pie active={active} formatter={function(value: number) { return value / total; }} /><b>{addCommas(total)}</b></section>;
}
`,
		function: "ChartB",
		state:    hir.UnwrapUndecided,
		reason:   "captured by a closure and handed to a call with no signature",
	},
	{
		// Upstream: Different.
		name: "the receiver of map",
		source: `export function RowsMap(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{rows.map(function(row) { return <li key={row.id}>{row.label}</li>; })}</ul>;
}
`,
		function: "RowsMap",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.map`",
	},
	{
		// Upstream: Different.
		name: "the receiver of flatMap",
		source: `export function RowsFlatMap(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{rows.flatMap(function(row) { return [<li key={row.id}>{row.label}</li>]; })}</ul>;
}
`,
		function: "RowsFlatMap",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.flatMap`",
	},
	{
		// Upstream: Different.
		name: "the receiver of filter",
		source: `export function RowsFilter(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{rows.filter(function(row) { return row.label !== ''; }).length}</ul>;
}
`,
		function: "RowsFilter",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.filter`",
	},
	{
		// Upstream: Different.
		name: "the receiver of every",
		source: `export function RowsEvery(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{String(rows.every(function(row) { return row.label !== ''; }))}</ul>;
}
`,
		function: "RowsEvery",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.every`",
	},
	{
		// Upstream: Different.
		name: "the receiver of some",
		source: `export function RowsSome(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{String(rows.some(function(row) { return row.label === ''; }))}</ul>;
}
`,
		function: "RowsSome",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.some`",
	},
	{
		// Upstream: Different.
		name: "the receiver of find",
		source: `export function RowsFind(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{rows.find(function(row) { return row.id === properties.selected; })?.label}</ul>;
}
`,
		function: "RowsFind",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.find`",
	},
	{
		// Upstream: Different.
		name: "the receiver of findIndex",
		source: `export function RowsFindIndex(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{rows.findIndex(function(row) { return row.id === properties.selected; })}</ul>;
}
`,
		function: "RowsFindIndex",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.findIndex`",
	},
	{
		// Upstream: Different.
		name: "the receiver of forEach",
		source: `export function RowsForEach(properties: {items: {id: string; label: string}[]; selected: string}) {
  const rows = useMemo(function() {
    return properties.items.slice();
  }, [properties.items]);
  return <ul>{(function() { const labels: string[] = []; rows.forEach(function(row) { labels.push(row.label); }); return labels.join(','); })()}</ul>;
}
`,
		function: "RowsForEach",
		state:    hir.UnwrapUndecided,
		reason:   "the receiver of `.forEach`",
	},
}

func TestUnwrapVerdicts(test *testing.T) {
	test.Parallel()
	for _, row := range unwrapRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			verdict := unwrapOfRow(test, row)
			if verdict.State != row.state {
				test.Fatalf("verdict %s (%s), want %s", verdict.State, verdict.Reason, row.state)
			}
			if !strings.Contains(verdict.Reason, row.reason) {
				test.Errorf("reason %q, want it to hold %q", verdict.Reason, row.reason)
			}
		})
	}
}

// unwrapOfRow is the verdict on the one memo call in the row's function, read through a next.config that turns the
// compiler on.
func unwrapOfRow(test *testing.T, row unwrapRow) hir.UnwrapVerdict {
	test.Helper()
	var verdict hir.UnwrapVerdict
	asked := false
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		function := functionNamed(sourceFile, row.function)
		if function == nil {
			test.Fatalf("the row holds no function %q", row.function)
		}
		call := memoCallIn(function)
		if call == nil {
			test.Fatalf("%s holds no useMemo or useCallback", row.function)
		}
		compilation := hir.Compilation(ruleContext, ruleContext.Program, call)
		verdict = hir.UnwrapPreservesMemoization(ruleContext, compilation, call)
		asked = true
	})
	rule_testing.RunTypedFiles(test, harness, map[string]string{
		"react.d.ts":       preserveManualMemoizationReactDeclarations,
		"next.config.ts":   compilerOn,
		compilationRowFile: unwrapRowPrelude + "\n" + row.source,
	}, compilationRowFile)
	if !asked {
		test.Fatal("the harness never asked for a verdict, so this row would prove nothing")
	}
	return verdict
}

// memoCallIn is the first useMemo or useCallback call in function, bare or read off `React`.
func memoCallIn(function *ast.Node) *ast.Node {
	var found *ast.Node
	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if found != nil {
			return
		}
		if node.Kind == ast.KindCallExpression {
			callee := ast.SkipParentheses(node.AsCallExpression().Expression)
			name := ""
			switch callee.Kind {
			case ast.KindIdentifier:
				name = callee.Text()
			case ast.KindPropertyAccessExpression:
				name = callee.AsPropertyAccessExpression().Name().Text()
			}
			if name == "useMemo" || name == "useCallback" {
				found = node
				return
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return found != nil
		})
	}
	visit(function)
	return found
}
