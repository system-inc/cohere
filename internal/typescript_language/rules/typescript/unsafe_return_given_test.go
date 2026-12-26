package typescript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unsafeReturnGivenDeclarations is a loose list, the types that want `unknown[]` of a function, and what hands one on.
const unsafeReturnGivenDeclarations = `declare const loose: any[];
type Load = () => unknown[];
type Loaders = Record<'rows', Load>;
declare const given: Load | undefined;
declare const options: { rows?: Load };
declare function take(loaders: Loaders): Loaders;
declare function define<Table extends Loaders>(table: Table): Table;
`

// TestNoUnsafeReturnHearsWhatCallersGet: a place that wants `unknown[]` of a function and leaves the function its own
// type gives its callers an `any[]`, so the return is reported there (#emes4g6). Each row is run twice, with nothing in
// the place of % and with an annotation there, which gives the callers the `unknown[]` and is quiet.
func TestNoUnsafeReturnHearsWhatCallersGet(test *testing.T) {
	test.Parallel()
	const statement = "return loose;"
	for name, row := range map[string]struct{ source, reported string }{
		"a table that satisfies a type":  {"const loaders = { rows: ()% => loose } satisfies Loaders;", "loose"},
		"an arrow that satisfies a type": {"const load = (()% => loose) satisfies Load;", "loose"},
		"a method in a table that satisfies": {
			"const loaders = { rows()% { return loose; } } satisfies Loaders;", statement,
		},
		"a default export that satisfies": {
			"export default { all: { rows: ()% => loose } } satisfies { all: Loaders };", "loose",
		},
		"a list that satisfies": {"const loads = [()% => loose] satisfies Load[];", "loose"},
		"a constant table that satisfies": {
			"const loaders = { rows: ()% => loose } as const satisfies Loaders;", "loose",
		},
		"a table that satisfies in one that does too": {
			"const all = { all: { rows: ()% => loose } satisfies Loaders } satisfies { all: Loaders };", "loose",
		},
		"a table that satisfies one type under another": {
			"const loaders: Record<'rows', () => any[]> = { rows: ()% => loose } satisfies Loaders;", "loose",
		},
		"a table that satisfies, handed to what gives it back": {
			"const loaders = define({ rows: ()% => loose } satisfies Loaders);", "loose",
		},
		"a table handed to what gives it back": {"const loaders = define({ rows: ()% => loose });", "loose"},
		"a function given back by one that satisfies": {
			"const make = (() => { return ()% => loose; }) satisfies () => Load;", "loose",
		},
		"a function given back by one that satisfies, with no parentheses": {
			"const make = function () { return ()% => loose; } satisfies () => Load;", "loose",
		},
		"a function yielded by one that satisfies": {
			"const make = function* () { yield ()% => loose; } satisfies () => Generator<Load>;", "loose",
		},
		"a function called at once, whose list satisfies": {
			"const rows = (()% => loose)() satisfies unknown[];", "loose",
		},
		"a class's field, where the class satisfies": {
			"const Store = (class { static rows = ()% => loose; }) satisfies { rows: Load };", "loose",
		},
		"after a comma, where the whole satisfies": {
			"const load = (options.rows?.(), ()% => loose) satisfies Load;", "loose",
		},
		"after an and, where the whole satisfies": {
			"const load = (given && (()% => loose)) satisfies Load | undefined;", "loose",
		},
		"in the place of a missing one":       {"const load = given ?? (()% => loose);", "loose"},
		"in the place of a missing one, ored": {"const load = given || (()% => loose);", "loose"},
		"in the place of a missing one, taken apart": {
			"declare const all: Loaders | undefined; const { rows } = all ?? { rows: ()% => loose };", "loose",
		},
		"a default in a pattern": {"const { rows = ()% => loose } = options;", "loose"},
		"what a parameter's pattern takes apart, in the place of a missing one": {
			"declare const all: Loaders | undefined; function count({ rows } = all ?? { rows: ()% => loose }) " +
				"{ return rows().length; }", "loose",
		},
		"a default in a parameter's pattern": {
			"declare function on(use: (options: { rows?: Load }) => number): void; " +
				"on(({ rows = ()% => loose }) => rows().length);", "loose",
		},
	} {
		runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
			name: {
				unsafeReturnGivenDeclarations + strings.ReplaceAll(row.source, "%", ""), []string{row.reported},
			},
			name + ", annotated": {
				unsafeReturnGivenDeclarations + strings.ReplaceAll(row.source, "%", ": unknown[]"), nil,
			},
		})
	}
	runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
		"an async arrow in a table that satisfies": {
			"declare const loose: any[]; " +
				"const loaders = { rows: async () => loose } satisfies Record<string, () => Promise<unknown[]>>;",
			[]string{"loose"},
		},
		"an async arrow in a table that satisfies, annotated": {
			"declare const loose: any[]; const loaders = { rows: async (): Promise<unknown[]> => loose } " +
				"satisfies Record<string, () => Promise<unknown[]>>;", nil,
		},
		"an any in a table that satisfies unknown": {
			"const readers = { json: (text: string) => JSON.parse(text) } " +
				"satisfies Record<string, (text: string) => unknown>;",
			[]string{"JSON.parse(text)"},
		},
		"an any in a table that satisfies unknown, annotated": {
			"const readers = { json: (text: string): unknown => JSON.parse(text) } " +
				"satisfies Record<string, (text: string) => unknown>;", nil,
		},
	})
}

// TestNoUnsafeReturnHearsThatCallersGetUnknown: the type of a place is given to what stands in it, whatever lies
// between them, `satisfies` among it, so callers have to check the list and the return is quiet (#emes4g6).
func TestNoUnsafeReturnHearsThatCallersGetUnknown(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a typed variable, over the type satisfied": "const loaders: Loaders = " +
			"{ rows: () => loose } satisfies Loaders;",
		"a typed property, over the type satisfied": "const all: { all: Loaders } = " +
			"{ all: { rows: () => loose } satisfies Loaders };",
		"a parameter, over the type satisfied": "take({ rows: () => loose } satisfies Loaders);",
		"a promised type, over the type satisfied": "function all(): Loaders " +
			"{ return { rows: () => loose } satisfies Loaders; }",
		"a cast": "const loaders = { rows: () => loose } as Loaders;",
		"a promised type of what is yielded, in an expression": "function* make(): Generator<Load, number, number> " +
			"{ const next = yield () => loose; return next; }",
		"a promised type of what is yielded, in what satisfies": "const makers = { " +
			"rows: function* (): Generator<Load> { yield () => loose; } } " +
			"satisfies Record<'rows', () => Generator<Load>>;",
		"a cast in what satisfies":     "const loaders = { rows: (() => loose) as Load } satisfies Loaders;",
		"a cast with a type before it": "const loaders = { rows: <Load>(() => loose) } satisfies Loaders;",
		"a parameter in what satisfies": "const all = { all: take({ rows: () => loose }) } " +
			"satisfies { all: Loaders };",
		"a promised type in what satisfies": "const make = ((): Load => () => loose) satisfies () => Load;",
		"a typed field in what satisfies": "const Store = (class { static all: Loaders = { rows: () => loose }; }) " +
			"satisfies { all: Loaders };",
		"a typed variable in what satisfies": "const job = { start() { " +
			"const load: () => Promise<unknown[]> = async () => loose; " +
			"return load; } } satisfies Record<string, () => () => Promise<unknown[]>>;",
		"an assignment in what satisfies": "let kept: Loaders; " +
			"const job = { start: () => { kept = { rows: () => loose }; return 1; } } " +
			"satisfies Record<string, () => number>;",
		"a typed variable, in the place of a missing one": "const load: Load = given ?? (() => loose);",
		"a missing one that is assigned":                  "let load = given; load ??= () => loose;",
		"a typed pattern's default":                       "const { rows = () => loose }: { rows?: Load } = options;",
		"a typed pattern, in the place of a missing one": "declare const all: Loaders | undefined; " +
			"const { rows }: Loaders = all ?? { rows: () => loose };",
		"a typed parameter's pattern, in the place of a missing one": "declare const all: Loaders | undefined; " +
			"function count({ rows }: Loaders = all ?? { rows: () => loose }) { return rows().length; }",
		"a parameter's default, typed by the place": "declare function on(use: (all?: Loaders) => number): void; " +
			"on((all = { rows: () => loose }) => all.rows().length);",
		"a parameter's default, with a type": "function count(all: Loaders = { rows: () => loose }) " +
			"{ return all.rows().length; }",
	} {
		runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
			name: {unsafeReturnGivenDeclarations + source, nil},
		})
	}
}

// TestNoUnsafeReturnHearsThatAPropertyIsTyped: a component's property has the type the component says, also where the
// element stands in something that satisfies a type (#emes4g6).
func TestNoUnsafeReturnHearsThatAPropertyIsTyped(test *testing.T) {
	test.Parallel()
	const page = `declare namespace JSX {
	interface Element { type: string }
	interface ElementAttributesProperty { props: object }
}
declare function Table(properties: { load: () => %[] | null }): JSX.Element;
declare const loose: any[];
export const page = { body: <Table load={() => loose} /> } satisfies { body: JSX.Element };
`
	quiet := strings.ReplaceAll(page, "%", "unknown")
	rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUnsafeReturn, "file.tsx", quiet))
	reported := strings.ReplaceAll(page, "%", "string")
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoUnsafeReturn, "file.tsx", reported), "unsafeReturn")
}
