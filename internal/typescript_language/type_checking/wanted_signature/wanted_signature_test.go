package wanted_signature_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/wanted_signature"
)

// wantedLibrary is what the rows call. A signature is known by what it takes: a Theirs, or one of the others.
const wantedLibrary = `declare module 'steps' {
	export interface Theirs { count: number }
	export interface Plain { count: number }
	export type Step = (given: Theirs) => void;
	export type PlainStep = (given: Plain) => void;
	export type Table = Record<string, Step>;

	export function step(run: Step): void;
	export function plain(run: PlainStep): void;
	export function later(name: string, run: Step): void;
	export function either(run: Step | PlainStep): void;
	export function overloaded(kind: 'plain', run: PlainStep): void;
	export function overloaded(kind: 'theirs', run: Step): void;
	export function table<T extends Table>(options: { name?: string; steps: T; step?: PlainStep }): T;
	export function list(steps: Step[]): void;
	export function pair(steps: [PlainStep, Step]): void;
	export function every(name: string, ...steps: Step[]): void;
	export function rest(...given: [PlainStep, string, Step]): void;
	export function lazy<T extends Table>(give: () => T): T;
	export function lazyStep(give: () => Step): void;
	export function lazyLater(give: () => PlainStep | Promise<Step>): void;
	export function lazyMethod(options: { give(): Step }): void;
	export function twice(give: () => () => Step): void;
	export class Store { constructor(options: { step: Step }) }
	export const made: { on(run: Step): void; steps: Step[]; settings: { step: Step } };

	export function keep<T>(value: T): T;
	export function call<T>(give: () => T): T;
	export function pick<T>(one: T, two: T): T;
	export function keepEither<T extends Step | PlainStep>(run: T): T;
	export function keepOrStep<T extends Step>(run: T | Step): T;
	export function mapped<T extends Table>(table: { [Name in keyof T]: T[Name] }): T;

	export class Box<T> {
		constructor(first?: T);
		steps: T[];
		plain: Step[];
		take(run: T): void;
		on(run: Step): void;
	}
	export type Take<T> = (run: T) => void;
	export const take: Take<Step>;

	export interface Events { theirs: Step; plain: PlainStep }
	export function on<Name extends keyof Events>(name: Name, run: Events[Name]): void;
	export function named<Name extends string>(name: Name, run: Name extends 'theirs' ? Step : PlainStep): void;
	export function byName<Name extends keyof Events, T>(name: Name, run: T): T;
	export interface Bus<All> { on<Name extends keyof All>(name: Name, run: All[Name]): void }
	export const bus: Bus<Events>;
	export function busOf<All>(all: All): Bus<All>;
}
declare namespace JSX {
	interface Element {}
	interface IntrinsicElements { button: { onPress(given: import('steps').Plain): void } }
	interface ElementAttributesProperty { props: {} }
}
`

// wantedDeclarations is what every row reads. The function asked about is the one whose parameter is called mine, or
// wherever the name mineByName stands.
const wantedDeclarations = `import { step, plain, later, either, overloaded, table, list, pair, every } from 'steps';
import { rest, lazy, lazyStep, lazyLater, lazyMethod, twice, Store, made, keep, call } from 'steps';
import { pick, keepEither, keepOrStep, mapped, Box, take, on, named, byName, bus, busOf } from 'steps';
import type { Step, PlainStep, Table, Theirs, Plain, Events } from 'steps';
declare const flag: boolean;
declare const other: Step;
declare const none: Step | undefined;
declare const names: [string];
declare const firstTwo: [PlainStep, string];
declare const manySteps: [string, ...Step[]];
declare function List(props: { onStep: Step; children?: unknown }): JSX.Element;
declare class Rows { constructor(props: { onStep: Step }); props: { onStep: Step } }
function mineByName(given: Plain): void { void given; }
const theirs = { added(given: Theirs): void { void given; } };
`

// wantedProbe reports each function asked about, under the types that the wanted signatures take.
var wantedProbe = rule.Rule[rule.NoOptions]{
	Name:             "test-wanted-signature",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		report := func(function *ast.Node) {
			var takes []string
			for _, declaration := range wanted_signature.DeclarationsOf(ruleContext.TypeChecker, function) {
				takes = append(takes, declaration.Parameters()[0].Type().AsTypeReferenceNode().TypeName.Text())
			}
			slices.Sort(takes)
			said := strings.Join(takes, " and ")
			if said == "" {
				said = "Nothing"
			}
			ruleContext.ReportNode(function, rule.Message{Id: said, Description: said})
		}
		function := func(node *ast.Node) {
			parameters := node.Parameters()
			if len(parameters) != 0 && ast.IsIdentifier(parameters[0].Name()) && parameters[0].Name().Text() == "mine" {
				report(node)
			}
		}
		return rule.Listeners{
			ast.KindArrowFunction:      function,
			ast.KindFunctionExpression: function,
			ast.KindMethodDeclaration:  function,
			ast.KindIdentifier: func(node *ast.Node) {
				if node.Text() == "mineByName" && node.Parent.Kind != ast.KindFunctionDeclaration {
					report(node)
				}
			},
		}
	},
}

// heldProbe reports each arrow whose parameter is called mine, under whether the place only holds it to what it wants,
// and whether a written type or a call wants it.
var heldProbe = rule.Rule[rule.NoOptions]{
	Name:             "test-held-function",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{ast.KindArrowFunction: func(node *ast.Node) {
			if len(node.Parameters()) == 0 || node.Parameters()[0].Name().Text() != "mine" {
				return
			}
			wanted := wanted_signature.Of(ruleContext.TypeChecker, node)
			said := "Given"
			if wanted.IsHeld {
				said = "Held"
			}
			if wanted.Call != nil {
				said += " by a call"
			}
			if len(wanted.Declarations) == 0 {
				said = "Nothing"
			}
			ruleContext.ReportNode(node, rule.Message{Id: said, Description: said})
		}}
	},
}

func runWantedRows(test *testing.T, want string, rows map[string]string) {
	test.Helper()
	runProbeRows(test, wantedProbe, want, rows)
}

func runProbeRows(test *testing.T, probe rule.Rule[rule.NoOptions], want string, rows map[string]string) {
	test.Helper()
	for name, program := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, probe, map[string]string{
				"file.tsx":     wantedDeclarations + program,
				"library.d.ts": wantedLibrary,
			}, "file.tsx")
			rule_testing.ExpectFindings(test, result, want)
		})
	}
}

// TestWhatSomebodyWroteIsWanted: a type written around a function, and the declaration of a call that is handed it,
// each found through all that may stand between.
func TestWhatSomebodyWroteIsWanted(test *testing.T) {
	test.Parallel()
	runWantedRows(test, "Theirs", map[string]string{
		"a variable's type":              `const held: Step = (mine) => {};`,
		"a table's type":                 `const held: Table = { added(mine) {} };`,
		"a table's type, a name put in":  `const held: Table = { added: mineByName };`,
		"a table's type, a name alone":   `const held: Table = { mineByName };`,
		"a field's type":                 `class Held { step: Step = (mine) => {}; }`,
		"a parameter's type":             `function start(run: Step = (mine) => {}) { void run; }`,
		"a pattern's type":               `function start({ run = (mine) => {} }: { run?: Step }) { void run; }`,
		"a return's type":                `function make(): Step { return (mine) => {}; }`,
		"an arrow's return type":         `const make = (): Step => (mine) => {};`,
		"a promised return's type":       `async function make(): Promise<Step> { return (mine) => {}; }`,
		"a type of a function around":    `const make: () => Step = () => (mine) => {};`,
		"an as":                          `const held = ((mine) => {}) as Step;`,
		"a satisfies":                    `const held = { added(mine) {} } satisfies Table;`,
		"a variable assigned to":         `let held: Step; held = (mine) => {};`,
		"a field assigned to":            `declare const held: { step: Step }; held.step = (mine) => {};`,
		"a table assigned to":            `declare const held: Table; held.added = (mine) => {};`,
		"a table assigned to in quotes":  `declare const held: Table; held['added'] = (mine) => {};`,
		"a variable assigned if nothing": `let held: Step | undefined; held ??= (mine) => {};`,
		"a computed name in a table":     `declare const key: string; const held: Table = { [key]: (mine) => {} };`,

		"a call":                       `step((mine) => {});`,
		"a call, by its name":          `step(mineByName);`,
		"a call of a function":         `step(function(mine) {});`,
		"a second argument":            `later('a', (mine) => {});`,
		"an overload":                  `overloaded('theirs', (mine) => {});`,
		"a method of a library's":      `made.on((mine) => {});`,
		"a new":                        `new Store({ step(mine) {} });`,
		"an object":                    `table({ steps: { added: (mine) => {} } });`,
		"an object's method":           `table({ steps: { added(mine) {} } });`,
		"an object's name in quotes":   `table({ steps: { 'added'(mine: Plain) {} } });`,
		"a list":                       `list([other, (mine) => {}]);`,
		"a pair's second":              `pair([() => {}, (mine) => {}]);`,
		"a list spread into a list":    `list([other, ...[(mine: Plain) => {}]]);`,
		"a list spread in if":          `list([...(flag ? [(mine: Plain) => {}] : [])]);`,
		"a rest parameter":             `every('a', other, (mine) => {});`,
		"a rest parameter of a tuple":  `rest(() => {}, 'a', (mine) => {});`,
		"after a spread of a tuple":    `later(...names, (mine) => {});`,
		"after a spread of two":        `rest(...firstTwo, (mine: Plain) => {});`,
		"a list spread into arguments": `rest(...[() => {}, 'a', (mine: Plain) => {}]);`,

		"brackets":               `step(((mine) => {}));`,
		"an exclamation mark":    `step(((mine: Plain) => {})!);`,
		"either side of ? :":     `step(flag ? other : (mine) => {});`,
		"the right of &&":        `either((flag && ((mine: Plain) => {})) as Step);`,
		"the right of ??":        `step(none ?? ((mine) => {}));`,
		"the left of ||":         `step(((mine: Plain) => {}) || other);`,
		"the right of a comma":   `step((void 0, (mine) => {}));`,
		"as const":               `table({ steps: { added(mine: Plain) {} } as const });`,
		"an object spread":       `table({ steps: { ...{ added(mine: Plain) {} } } });`,
		"an object spread in if": `table({ steps: { other, ...(flag && { added(mine: Plain) {} }) } });`,
		"a satisfies that says nothing": `table({ steps: { added(mine: Plain) {} } satisfies Record<string, unknown> ` +
			`});`,

		"given back by an arrow":           `lazy(() => ({ added(mine) {} }));`,
		"given back in braces":             `lazy(() => { return { added(mine) {} }; });`,
		"given back by a method":           `lazyMethod({ give() { return (mine) => {}; } });`,
		"given back by one given back":     `twice(() => () => (mine) => {});`,
		"a JSX attribute":                  `const shown = <List onStep={(mine) => {}} />;`,
		"a JSX attribute, by its name":     `const shown = <List onStep={mineByName}>a</List>;`,
		"a JSX attribute of a class":       `const shown = <Rows onStep={(mine) => {}} />;`,
		"a written type inside a call":     `call(() => { const held: Step = (mine) => {}; return held; });`,
		"a call inside a written type":     `const held: PlainStep = () => { step((mine) => {}); };`,
		"a call inside another":            `plain(() => { step((mine) => {}); });`,
		"a satisfies that a call overrule": `step(((mine: Plain) => {}) satisfies PlainStep);`,
	})
}

// TestNothingIsWantedWhereNobodyWroteIt: what TypeScript works out from the program's own functions isn't taken for
// what somebody asked for, and a place that can't be followed has no answer.
func TestNothingIsWantedWhereNobodyWroteIt(test *testing.T) {
	test.Parallel()
	runWantedRows(test, "Nothing", map[string]string{
		"a constant":               `const held = (mine: Plain) => {};`,
		"an object":                `const held = { added(mine: Plain) {} };`,
		"beside a table in a call": `call(() => (flag ? { added(mine: Plain) {} } : theirs));`,
		"after a table in a call":  `call(() => (flag ? theirs : { added(mine: Plain) {} }));`,
		"beside a table in two returns": `call(() => { if(flag) return theirs; ` +
			`return { added(mine: Plain) {} }; });`,
		"beside a function, out of ??":      `const held = none ?? ((mine) => {});`,
		"a call that keeps what it's given": `const held: Step = keep((mine: Plain) => {});`,
		"a library's options, kept first":   `table(keep({ steps: { added(mine: Plain) {} } }));`,
		"a function's result, called":       `const held: Step = ((mine: Plain) => other)({ count: 1 });`,
		"run at once":                       `const held: Step = (() => (mine: Plain) => {})();`,
		"a promise of one":                  `lazyLater(async () => (mine: Plain) => {});`,
		"a name that's worked out": `declare const key: 'added'; ` +
			`table({ steps: { [key]: (mine: Plain) => {} } });`,
		"after a spread of any length": `every(...manySteps, (mine: Plain) => {});`,
		// HTML's own elements are declared by no function, so there is no parameter to read.
		"a JSX attribute of HTML": `const shown = <button onPress={(mine) => {}} />;`,

		// TypeScript refuses these three, and a file is asked about while somebody is still writing it.
		"the left of &&":      `step(((mine: Plain) => {}) && other);`,
		"the left of a comma": `step((((mine: Plain) => {}), other));`,
		"the question of ? :": `step(((mine: Plain) => {}) ? other : other);`,

		"a variable with no type": `let held = other; held = (mine) => {};`,
		"a field nobody typed":    `const held = { step: other }; held.step = (mine) => {};`,
		"compared":                `const held: boolean = ((mine: Plain) => {}) === other;`,
		"a parameter nobody typed": `function start(run = other) { run({ count: 1 }); } start((mine: Plain) => ` +
			`{});`,
		"a default of nobody's type":      `function start(run = (mine: Plain) => {}) { void run; }`,
		"a function of the program's own": `function make() { return (mine: Plain) => {}; }`,
		"a return nobody typed": `function start(give: typeof make) { void give; } function make() { return other; } ` +
			`start(() => (mine: Plain) => {});`,
	})
}

// TestATypeParameterIsReadWhereSomebodyFilledItIn: a declaration that takes a `T` says nothing by itself. What was
// written for it counts, in the brackets of the call or on what the method is called on, and so does a key.
func TestATypeParameterIsReadWhereSomebodyFilledItIn(test *testing.T) {
	test.Parallel()
	runWantedRows(test, "Theirs", map[string]string{
		"brackets":                    `keep<Step>((mine) => {});`,
		"brackets, of one of two":     `keepEither<Step>((mine) => {});`,
		"brackets of a new":           `new Box<Step>((mine) => {});`,
		"a list's type":               `const all: Step[] = []; all.push((mine) => {});`,
		"a list that may be missing":  `declare const all: Step[] | undefined; all?.push((mine) => {});`,
		"a list, asserted":            `declare const all: Step[] | undefined; all!.push((mine) => {});`,
		"a list, cast":                `declare const all: unknown; (all as Step[]).push((mine) => {});`,
		"a parameter's list":          `function add(all: Step[]) { all.push((mine) => {}); }`,
		"a field's list":              `class Held { all: Step[] = []; add() { this.all.push((mine) => {}); } }`,
		"a library's list":            `made.steps.push((mine) => {});`,
		"a list in a table":           `declare const all: Record<string, Step[]>; all['a']!.push((mine) => {});`,
		"a map's type":                `declare const all: Map<string, Step>; all.set('a', (mine) => {});`,
		"a map made with brackets":    `const all = new Map<string, Step>(); all.set('a', (mine) => {});`,
		"a set made with brackets":    `const all = new Set<Step>(); all.add((mine) => {});`,
		"a new called at once":        `new Box<Step>().take((mine) => {});`,
		"a list of a typed box":       `declare const box: Box<Step>; box.steps.push((mine) => {});`,
		"a list that no T is in":      `const box = new Box(1); box.on((mine) => {});`,
		"an alias with a T":           `take((mine) => {});`,
		"a list assigned to":          `const all: Step[] = []; all[0] = (mine) => {};`,
		"a library's field, assigned": `made.settings.step = (mine) => {};`,
		"a typed box's, assigned":     `declare const box: Box<Step>; box.steps[0] = (mine) => {};`,
		"a key":                       `on('theirs', (mine) => {});`,
		"a key, in a condition":       `named('theirs', (mine) => {});`,
		"a key of a typed bus":        `bus.on('theirs', (mine) => {});`,
		"yielded":                     `function* make(): Generator<Step> { yield (mine) => {}; }`,
		"yielded, async":              `async function* make(): AsyncGenerator<Step> { yield (mine) => {}; }`,
	})
	runWantedRows(test, "Plain", map[string]string{
		"another key":                `on('plain', (mine) => {});`,
		"another key, in a bus":      `bus.on('plain', (mine) => {});`,
		"another key in a condition": `named('other', (mine) => {});`,
	})
	runWantedRows(test, "Nothing", map[string]string{
		"nobody's brackets":      `keep((mine: Plain) => {});`,
		"beside the other":       `pick((mine: Plain) => {}, other);`,
		"after the other":        `pick(other, (mine: Plain) => {});`,
		"a list nobody typed":    `const all = [other]; all.push((mine: Plain) => {});`,
		"a list kept first":      `const all = keep([other]); all.push((mine: Plain) => {});`,
		"a default nobody typed": `function add(all = [other]) { all.push((mine: Plain) => {}); }`,
		"a box nobody typed":     `const box = new Box(other); box.take((mine: Plain) => {});`,
		"its list":               `const box = new Box(other); box.steps.push((mine: Plain) => {});`,
		"its list, assigned to":  `const box = new Box(other); box.steps[0] = (mine: Plain) => {};`,
		"a bus nobody typed":     `busOf({ theirs: other }).on('theirs', (mine: Plain) => {});`,
		"beside a key":           `byName('theirs', (mine: Plain) => {});`,
		"yielded to nobody":      `function* make() { yield (mine: Plain) => {}; }`,
		"yielded in a call":      `call(function* () { yield other; yield (mine: Plain) => {}; });`,
	})
}

// TestAFunctionThatIsOnlyHeldIsToldApart: a place may hold a function to a type and leave it its own.
func TestAFunctionThatIsOnlyHeldIsToldApart(test *testing.T) {
	test.Parallel()
	for want, rows := range map[string]map[string]string{
		"Held by a call": {
			"any function of a kind":        `keepEither((mine: Plain) => {});`,
			"any table":                     `table({ steps: { added: (mine) => {} } });`,
			"any table, given back":         `lazy(() => ({ added: (mine) => {} }));`,
			"any table, by its names":       `mapped({ added: (mine: Plain) => {} });`,
			"any function, or theirs":       `keepOrStep((mine: Plain) => {});`,
			"any function, in a satisfies":  `keepEither(((mine: Plain) => {}) satisfies PlainStep);`,
			"any function, one of ours too": `keepEither(flag ? other : (mine: Plain) => {});`,
		},
		"Held": {
			"a satisfies":                `const held = ((mine) => {}) satisfies Step;`,
			"a satisfies around a table": `const held = { added: (mine) => {} } satisfies Table;`,
			"a satisfies in a call":      `keep(((mine) => {}) satisfies Step);`,
		},
		"Given by a call": {
			"a call":              `step((mine) => {});`,
			"a new":               `new Store({ step: (mine) => {} });`,
			"an element":          `const shown = <List onStep={(mine) => {}} />;`,
			"brackets":            `keepEither<Step>((mine) => {});`,
			"a list's type":       `const all: Step[] = []; all.push((mine) => {});`,
			"a key":               `on('theirs', (mine) => {});`,
			"beside any table":    `table({ steps: {}, step: (mine) => {} });`,
			"a function given in": `take((mine) => {});`,
		},
		"Given": {
			"a variable's type":                  `const held: Step = (mine) => {};`,
			"a variable's type over a satisfies": `const held: Step = ((mine) => {}) satisfies Step;`,
			"an as":                              `const held = ((mine) => {}) as Step;`,
			"yielded":                            `function* make(): Generator<Step> { yield (mine) => {}; }`,
		},
	} {
		runProbeRows(test, heldProbe, want, rows)
	}
}

// TestEveryWantedSignatureIsNamed: a place that takes one of several has them all, and one that takes another kind has
// that.
func TestEveryWantedSignatureIsNamed(test *testing.T) {
	test.Parallel()
	runWantedRows(test, "Plain and Theirs", map[string]string{
		"either of two":     `either((mine: Plain) => {});`,
		"either, in a type": `const held: Step | PlainStep = (mine: Plain) => {};`,
		// Where a spread leaves a position in a pair open, it may be either.
		"a pair's, spread in":         `pair([other, ...([(mine: Plain) => {}] as const)]);`,
		"a pair's, after a spread in": `pair([...([other] as const), (mine: Plain) => {}]);`,
	})
	runWantedRows(test, "Plain", map[string]string{
		"another overload": `overloaded('plain', (mine) => {});`,
		"a pair's first":   `pair([(mine) => {}, other]);`,
		"a tuple's first":  `rest((mine) => {}, 'a', other);`,
		"a satisfies kept": `keep(((mine) => {}) satisfies PlainStep);`,
		"an as in a call":  `step(((mine) => {}) as PlainStep);`,
		"a program's own":  `function start(run: PlainStep) { void run; } start((mine) => {});`,
	})
}
