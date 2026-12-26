package typescript

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unsafeReturnRouter is an installed package that takes handlers, and wants what stands in the place of % back of each.
const unsafeReturnRouter = `export type Handler = (context: any) => %;
export type Answer = %;
export type Later<T> = T | Promise<T>;
export interface Options { run: (context: any) => %; act(context: any): %; value: any; bare?(context: any) }
export interface Router {
	get(path: string, handler: (context: any) => %): void;
	alias(handler: Handler): void;
	answer(handler: (context: any) => Answer): void;
	maybe(handler: ((context: any) => %) | null): void;
	later(handler: (context: any) => Later<%>): void;
	either(handler: (context: any) => % | Promise<%>): void;
	promised(handler: (context: any) => Promise<%>): void;
	list(handlers: Handler[]): void;
	rest(...handlers: Handler[]): void;
	table(options: Partial<Options>): void;
	then(run: (value: any) => %): Promise<any>;
	either2(handler: ((context: any) => %) | ((context: any) => string)): void;
	both(handler: { (first: string): %; (first: number): string }): void;
	over(event: 'text', handler: (context: any) => string): void;
	over(event: string, handler: (context: any) => %): void;
	overTable(options: { run: (context: any) => string }): void;
	overTable(options: { run: (context: any) => % }): void;
	overList(handlers: ((context: any) => string)[]): void;
	overList(handlers: Handler[]): void;
	overLoose(event: 'ready', handler: () => void): void;
	overLoose(event: 'path', path: string): void;
	overLoose(event: 'late', handler: () => void | Promise<void>): void;
	overLoose(event: 'seen', handler: () => unknown): void;
	overLoose<R>(event: number, handler: () => R): R;
	overLoose(event: string, handler: (context: any) => %): void;
	given<R = %>(handler: (context: any) => R): R;
	held<T extends (context: any) => %>(handler: T): T;
	whole(value: %): void;
	missing(handler: (context: any) => import('absent').Absent): void;
}
export declare const router: Router;
export declare class Box<T> { constructor(value: T); on(handler: (context: any) => T): void }
export declare class Client { constructor(handler: Handler) }
export declare class Server {
	constructor(name: 'text', handler: (context: any) => string);
	constructor(name: string, handler: Handler);
}
export interface Twice { (first: string): %; (first: number): % }
export declare function heldTable<T extends Record<string, (...given: any[]) => %>>(table: T): T;
export declare function heldPair<A extends Handler, B extends Handler>(one: A, two: B): [A, B];
export declare function heldBeside<T extends Handler>(plain: Handler, kept: T): T;
export declare function heldOver<T extends Handler>(name: string, handler: T): T;
export declare function heldOver<T extends Handler>(handler: T): T;
export interface Mock<F extends (...given: any[]) => any> { (...given: Parameters<F>): ReturnType<F> }
export declare function mock<F extends (...given: any[]) => %>(implementation: F): Mock<F>;
export interface Transformer { from: (value: any) => % }
export interface Column<T> { readonly name: string; readonly held: T }
export declare function column<T>(name: string, transformer?: Transformer): Column<T>;
export declare function loader(options: { load: () => Promise<%> }): void;
export interface Events { data: Handler; text: (context: any) => string }
export declare function listen<Name extends keyof Events>(name: Name, handler: Events[Name]): void;
`

// unsafeReturnLibraryOpening is what each program below stands after.
const unsafeReturnLibraryOpening = `import { router, Box, Client, Server } from 'router';
import { heldTable, heldPair, heldBeside, heldOver, mock, column, loader, listen } from 'router';
import type { Handler, Options, Transformer, Twice } from 'router';
declare const flag: boolean;
declare const loose: any[];
declare const loaded: Promise<any>;
declare const rows: { name: any }[];
declare const given: Handler | undefined;
declare const theirs: Handler;
declare function pick<T>(one: T, two: T): T;
declare function mine(handler: (context: any) => any): void;
declare function takes(handler: Handler): void;
declare function load<T>(read: () => T): T;
`

// unsafeReturnLibraryFiles is a project whose file.ts is source after the opening, with a router that wants wanted.
func unsafeReturnLibraryFiles(source string, wanted string) map[string]string {
	return map[string]string{
		"tsconfig.json": `{
	"compilerOptions": {
		"strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], "module": "ESNext", "moduleResolution": "Bundler",
		"moduleDetection": "force", "types": [], "skipLibCheck": true
	},
	"include": ["*.ts"]
}`,
		"node_modules/router/package.json": `{ "name": "router", "version": "1.0.0", "types": "index.d.ts" }`,
		"node_modules/router/index.d.ts":   strings.ReplaceAll(unsafeReturnRouter, "%", wanted),
		"file.ts":                          unsafeReturnLibraryOpening + source,
	}
}

// expectUnsafeReturn holds what the rule reports of file.ts in files: the text reported, or nothing where it's empty.
func expectUnsafeReturn(test *testing.T, files map[string]string, reported string, setup func(directory string)) {
	test.Helper()
	result := rule_testing.RunTypedFilesWithSetup(test, NoUnsafeReturn, files, "file.ts", setup)
	text := rule_testing.FixtureText(files["file.ts"])
	var found []string
	for _, diagnostic := range result.Diagnostics {
		found = append(found, text[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	if got := strings.Join(found, "\n"); got != reported {
		test.Errorf("reported %q, want %q", got, reported)
	}
}

// TestNoUnsafeReturnGivesALibraryItsAny: where a library writes `any` as what it wants back of a function, an `any`
// returned to it is quiet, however the function is handed over (#e48t363). Where the library wants `string` in the very
// same place, it's reported.
func TestNoUnsafeReturnGivesALibraryItsAny(test *testing.T) {
	test.Parallel()
	const count = "context.count"
	const statement = "return context.count;"
	for name, row := range map[string]struct{ source, reported string }{
		"by itself":              {"router.get('/', (context) => context.count);", count},
		"a function expression":  {"router.get('/', function (context) { return context.count; });", statement},
		"a list":                 {"router.get('/', () => loose);", "loose"},
		"an async one":           {"router.get('/', async (context) => context.count);", count},
		"an async one's promise": {"router.get('/', async () => loaded);", "loaded"},
		"a generator's end": {
			"router.get('/', function* (context) { yield 1; return context.count; });", statement,
		},
		"behind the library's alias": {"router.alias((context) => context.count);", count},
		"an alias of what's wanted":  {"router.answer((context) => context.count);", count},
		"where nothing will do too":  {"router.maybe((context) => context.count);", count},
		"now or later":               {"router.later((context) => context.count);", count},
		"now or later, async":        {"router.later(async (context) => context.count);", count},
		"or a promise":               {"router.either((context) => context.count);", count},
		"or a promise, async":        {"router.either(async (context) => context.count);", count},
		"a promise, async":           {"router.promised(async (context) => context.count);", count},
		"in a list":                  {"router.list([(context) => context.count]);", count},
		"one of the rest":            {"router.rest(() => 1 as never, (context) => context.count);", count},
		"in a property":              {"router.table({ run: (context) => context.count });", count},
		"as a method":                {"router.table({ act(context) { return context.count; } });", statement},
		"in a typed variable":        {"const handler: Handler = (context) => context.count;", count},
		"in a typed object":          {"const options: Partial<Options> = { run: (context) => context.count };", count},
		"in a typed field":           {"class Mine { handler: Handler = (context) => context.count; }", count},
		"given back":                 {"function make(): Handler { return (context) => context.count; }", count},
		"handed to a function of the project's that takes the library's": {
			"takes((context) => context.count);", count,
		},
		"in the place of a missing one, typed": {
			"const handler: Handler = given ?? ((context) => context.count);", count,
		},
		"told as what's held": {"const same = router.held<Handler>((context) => context.count);", count},
		"handed to a class":   {"new Client((context) => context.count);", count},
		"put on a typed list": {"const all: Handler[] = []; all.push((context) => context.count);", count},
		"put in a typed map": {
			"const all = new Map<string, Handler>(); all.set('a', (context) => context.count);", count,
		},
		"chosen by a name": {"listen('data', (context) => context.count);", count},
		"yielded": {
			"function* make(): Generator<Handler> { yield (context) => context.count; }", count,
		},
		"cast": {"const handler = ((context) => context.count) as Handler;", count},
		"assigned to what's called at once": {
			"let twice: Twice; (twice = (context: any) => context.count)(1);", count,
		},
		"assigned to one of two, called at once": {
			"let twice: Twice = () => 1 as never; (flag ? twice : (twice = (context: any) => context.count))(1);",
			count,
		},
		"in brackets, beside such overloads": {
			"router.overLoose('data', ((context) => context.count));", count,
		},
		"beside overloads that want nothing, a path or whatever comes": {
			"router.overLoose('data', (context) => context.count);", count,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectUnsafeReturn(test, unsafeReturnLibraryFiles(row.source, "any"), "", nil)
			expectUnsafeReturn(test, unsafeReturnLibraryFiles(row.source, "string"), row.reported, nil)
		})
	}
}

// TestNoUnsafeReturnGivesTheLanguageItsAny: TypeScript's own declarations count as a library's (#e48t363).
func TestNoUnsafeReturnGivesTheLanguageItsAny(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a reviver":  "const read = JSON.parse('', (key, value) => value);",
		"a proxy":    "const seen = new Proxy({}, { get(target, key) { return Reflect.get(target, key); } });",
		"a listener": "document.addEventListener('click', () => loose[0]);",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectUnsafeReturn(test, unsafeReturnLibraryFiles(source, "any"), "", nil)
		})
	}
}

// TestNoUnsafeReturnReportsAnAnyNoLibraryAskedFor: the `any` is reported where a library didn't write it as what it
// wants back of the function, and where whoever writes the function could do better (#e48t363).
func TestNoUnsafeReturnReportsAnAnyNoLibraryAskedFor(test *testing.T) {
	test.Parallel()
	const count = "context.count"
	for name, row := range map[string]struct{ source, reported string }{
		"worked out, a list's map":   {"const names = rows.map((row) => row.name);", "row.name"},
		"worked out, a function":     {"const name = load(() => rows[0]!.name);", "rows[0]!.name"},
		"worked out, a then":         {"const name = loaded.then((data) => data.name);", "data.name"},
		"worked out, over a default": {"const same = router.given((context) => context.count);", count},
		"beside a library's, worked out": {
			"const same = load(() => (flag ? (context: any) => context.count : theirs));", count,
		},
		"after a library's, worked out": {
			"const same = load(() => (flag ? theirs : (context: any) => context.count));", count,
		},
		"beside a library's, in two returns": {
			"const same = load(() => { if (flag) { return (context: any) => context.count; } return theirs; });",
			count,
		},
		"beside a library's, in a table": {
			"const same = load(() => (flag ? { run: (context: any) => context.count } : { run: theirs }));", count,
		},
		"beside a library's, in one call": {"const same = pick((context: any) => context.count, theirs);", count},
		"after a library's, in one call":  {"const same = pick(theirs, (context: any) => context.count);", count},
		"beside a library's, held": {
			"const same = router.held(flag ? (context: any) => context.count : theirs);", count,
		},
		"put on a list nobody typed": {
			"const all = [theirs]; all.push((context: any) => context.count);", count,
		},
		// The list's type is written, in Held, and isn't looked for through a pattern.
		"put on a list taken out of what holds it": {
			"interface Held { all: Handler[] } declare const held: Held; const { all } = held; " +
				"all.push((context) => context.count);", count,
		},
		"chosen by a name, where that gives text": {"listen('text', (context) => context.count);", count},
		"handed back as it came": {
			"const same = router.held((context: any) => context.count);", count,
		},
		"told by the project":   {"new Box<any>(1).on((context) => context.count);", count},
		"wanted by the project": {"mine((context) => context.count);", count},
		"wanted by the project's own type": {
			"const own: (context: any) => any = (context) => context.count;", count,
		},
		"another type on the function": {
			"const options: Partial<Options> = { run: (context): string => context.count };", count,
		},
		"any where a promise of it is wanted": {"router.promised((context) => context.count);", count},
		"one of two functions, where the other gives text": {
			"router.either2((context: any) => context.count);", count,
		},
		"one of two signatures, where the other gives text": {
			"router.both((context: any) => context.count);", count,
		},
		"an overload that wants text, passed over": {
			"router.over('text', (context) => context.count);", count,
		},
		"an overload that wants text, passed over, in brackets": {
			"router.over('text', ((context) => context.count));", count,
		},
		"an overload that wants text in an object, passed over": {
			"router.overTable({ run: (context) => context.count });", count,
		},
		"an overload that wants text in a list, passed over": {
			"router.overList([(context) => context.count]);", count,
		},
		"an overload that wants text, passed over for one of two": {
			"router.over('text', flag ? (context) => context.count : () => '');", count,
		},
		"an overload that wants text, passed over in the place of a missing one": {
			"router.over('text', given ?? ((context) => context.count));", count,
		},
		"an overload of a class that wants text, passed over": {
			"new Server('text', (context) => context.count);", count,
		},
		"a place that takes anything": {"router.whole((context: any) => context.count);", count},
		"a getter, whose object wants any": {
			"router.table({ get value() { return loose[0]; } });", "return loose[0];",
		},
		"a library that writes no type": {
			"router.table({ bare(context) { return context.count; } });", "return context.count;",
		},
		"a type the library can't find": {"router.missing((context) => context.count);", count},
		"a table that satisfies": {
			"const table = { run: (context) => context.count } satisfies Record<string, Handler>;", count,
		},
		"behind a chain that takes any, where a type is promised": {
			"function read(): Promise<string> { return router.then((data) => data.name); }",
			"return router.then((data) => data.name);",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectUnsafeReturn(test, unsafeReturnLibraryFiles(row.source, "any"), row.reported, nil)
		})
	}
}

// TestNoUnsafeReturnReportsAnAnyALibraryHandsBack: a library may take any function, `T extends (context: any) => any`,
// and give it back as it came. Its `any` is then only what it allows, and whoever uses the function gets the `any` it
// returns, so each is reported (#e48t363). The rows are of many shapes since the type wanted while TypeScript works `T`
// out is the library's own.
func TestNoUnsafeReturnReportsAnAnyALibraryHandsBack(test *testing.T) {
	test.Parallel()
	const count = "context.count"
	const name = "context.name"
	const twoReturns = "(context) => { if (flag) { return context.count; } return context.name; }"
	const two = "return context.count;\nreturn context.name;"
	for shape, row := range map[string]struct{ source, reported string }{
		"two returns":        {"const same = router.held(" + twoReturns + ");", two},
		"two returns, async": {"const same = router.held(async " + twoReturns + ");", two},
		"two unlike returns": {
			"const same = router.held((context) => { if (flag) { return { isKnown: false }; } return context.name; });",
			"return context.name;",
		},
		"a mock, two unlike returns": {
			"const same = mock((context) => { if (flag) { return { isKnown: false }; } return context.name; });",
			"return context.name;",
		},
		"three returns": {
			"const same = router.held((context) => { if (flag) { return context.count; } " +
				"if (context.last) { return ''; } return context.name; });", two,
		},
		"held, and held again": {"const same = router.held(router.held(" + twoReturns + "));", two},
		"held in what's worked out": {
			"const same = router.given(() => router.held((context) => context.count));", count,
		},
		"held in what only takes it": {"router.get('/', router.held((context) => context.count));", count},
		"a function given back by one that's held": {
			"const same = router.held(() => (context: any) => context.count);", count,
		},
		"a table":              {"const same = heldTable({ run: (context) => context.count });", count},
		"a table, two returns": {"const same = heldTable({ run: " + twoReturns + " });", two},
		"a table's method": {
			"const same = heldTable({ run(context) { return context.count; } });", "return context.count;",
		},
		"a mock":              {"const same = mock((context) => context.count);", count},
		"a mock, two returns": {"const same = mock(" + twoReturns + ");", two},
		"a mock in a table":   {"const same = heldTable({ run: mock((context) => context.count) });", count},
		"two in one call": {
			"const same = heldPair((context) => context.count, (context) => context.name);", count + "\n" + name,
		},
		"beside one that's only taken": {
			"const same = heldBeside((context) => context.count, (context) => context.name);", name,
		},
		"overloads":                     {"const same = heldOver('one', (context) => context.count);", count},
		"where the library's is wanted": {"const same: Handler = router.held((context) => context.count);", count},
	} {
		test.Run(shape, func(test *testing.T) {
			test.Parallel()
			expectUnsafeReturn(test, unsafeReturnLibraryFiles(row.source, "any"), row.reported, nil)
		})
	}
}

// TestNoUnsafeReturnLetsGoWhatALibraryHandsOn: a library may want `any` back of a function and hand the result on under
// a type of its own. Nobody hears then that the value was never checked, and the rule is quiet of it on purpose
// (#e48t363). The page says so, and that a check inside the function helps. Where the library wants a type, it's
// reported.
func TestNoUnsafeReturnLetsGoWhatALibraryHandsOn(test *testing.T) {
	test.Parallel()
	const postage = " const postage = column<number>('postage', price);"
	const row = "{ name: string }"
	for name, each := range map[string]struct{ source, wanted, reported string }{
		"a column": {"const price: Transformer = { from: (value) => value ?? 0 };" + postage, "any", ""},
		"a column, a number wanted": {
			"const price: Transformer = { from: (value) => value ?? 0 };" + postage, "number", "value ?? 0",
		},
		"a column, checked inside": {
			"const price: Transformer = { from: (value: unknown) => { " +
				"if (typeof value !== 'string') { throw new Error('not a price'); } return Number(value); } };" +
				postage,
			"any", "",
		},
		"an async loader":               {"loader({ load: async () => loose[0] });", "any", ""},
		"an async loader, a row wanted": {"loader({ load: async () => loose[0] });", row, "loose[0]"},
		"an async loader of a promise":  {"loader({ load: async () => loaded });", "any", ""},
		"an async loader of a promise, a row wanted": {
			"loader({ load: async () => loaded });", row, "loaded",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectUnsafeReturn(test, unsafeReturnLibraryFiles(each.source, each.wanted), each.reported, nil)
		})
	}
}

// TestNoUnsafeReturnGivesAComponentItsAny: a component's property is read from the library's declaration as a call's
// argument is (#e48t363).
func TestNoUnsafeReturnGivesAComponentItsAny(test *testing.T) {
	test.Parallel()
	const count = "context.count"
	for name, row := range map[string]struct{ element, reported string }{
		"any wanted":                  {"<Widget run={(context) => context.count} />", ""},
		"text wanted":                 {"<Widget name={(context) => context.count} />", count},
		"any function taken":          {"<Held run={(context: any) => context.count} />", count},
		"two overloads, one for text": {"<Either run={(context) => context.count} />", count},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := unsafeReturnLibraryFiles("", "any")
			files["tsconfig.json"] = strings.NewReplacer(`"strict"`, `"jsx": "preserve", "strict"`, `*.ts"`, `*.tsx"`).
				Replace(files["tsconfig.json"])
			files["node_modules/router/index.d.ts"] += `declare global { namespace JSX {
	interface Element { type: string }
	interface ElementAttributesProperty { props: object }
} }
export declare function Widget(properties: { run?: Handler; name?: (context: any) => string }): JSX.Element;
export declare function Held<T extends Handler>(properties: { run: T }): JSX.Element;
export declare function Either(properties: { run: (context: any) => string }): JSX.Element;
export declare function Either(properties: { run: Handler }): JSX.Element;
`
			delete(files, "file.ts")
			files["file.tsx"] = "import { Widget, Held, Either } from 'router';\n" +
				"export const page = " + row.element + ";\n"
			result := rule_testing.RunTypedFiles(test, NoUnsafeReturn, files, "file.tsx")
			text := rule_testing.FixtureText(files["file.tsx"])
			var found []string
			for _, diagnostic := range result.Diagnostics {
				found = append(found, text[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if got := strings.Join(found, "\n"); got != row.reported {
				test.Errorf("reported %q, want %q", got, row.reported)
			}
		})
	}
}

// TestNoUnsafeReturnAsksWhoseDeclarationItIs: a declaration file of the project's own, and one of a package it links
// into node_modules, are the project's to mend, so an `any` they want is reported (#e48t363).
func TestNoUnsafeReturnAsksWhoseDeclarationItIs(test *testing.T) {
	test.Parallel()
	const declared = "export declare function on(handler: (context: any) => any): void;\n"
	const manifest = `{ "name": "shop", "version": "1.0.0", "types": "index.d.ts" }`
	for name, row := range map[string]struct {
		from, reported string
		files          map[string]string
		setup          func(directory string)
	}{
		"an installed package": {
			from: "shop",
			files: map[string]string{
				"node_modules/shop/package.json": manifest, "node_modules/shop/index.d.ts": declared,
			},
		},
		"an installed package's source": {
			from: "shop", reported: "context.count",
			files: map[string]string{
				"node_modules/shop/package.json": `{ "name": "shop", "version": "1.0.0", "types": "index.ts" }`,
				"node_modules/shop/index.ts": "export function on(handler: (context: any) => any): void " +
					"{ handler(1); }\n",
			},
		},
		"the project's own": {
			from: "./own", reported: "context.count", files: map[string]string{"own.d.ts": declared},
		},
		"a linked package": {
			from: "shop", reported: "context.count",
			files: map[string]string{"packages/shop/package.json": manifest, "packages/shop/index.d.ts": declared},
			setup: func(directory string) {
				link := filepath.Join(directory, "node_modules", "shop")
				if linkError := os.Symlink(filepath.Join(directory, "packages", "shop"), link); linkError != nil {
					test.Error(linkError)
				}
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := unsafeReturnLibraryFiles("on((context) => context.count);", "any")
			files["file.ts"] = "import { on } from '" + row.from + "';\n" + files["file.ts"]
			maps.Copy(files, row.files)
			expectUnsafeReturn(test, files, row.reported, row.setup)
		})
	}
}
