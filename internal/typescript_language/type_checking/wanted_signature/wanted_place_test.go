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
	export const made: { on(run: Step): void };

	export function maybe(run: Step | false): void;
	export function oneOrMany(run: Step | PlainStep[]): void;
	export function keep<T>(value: T): T;
	export class Kept<T> { constructor(value: T); value: T }
	export function call<T>(give: () => T): T;
}
declare namespace JSX {
	interface Element {}
	interface IntrinsicElements { button: { onPress(given: import('steps').Plain): void } }
	interface ElementAttributesProperty { props: {} }
}
`

// wantedPicked is another file of the project, which hands out one of two.
const wantedPicked = `import type { Step, PlainStep } from 'steps';
declare const flag: boolean;
declare const ours: { run(step: PlainStep): void };
declare const yours: { run(step: Step): void };
export const picked = flag ? ours : yours;
`

// wantedDeclarations is what every row reads. The function asked about is the one whose parameter is called mine, or
// wherever the name mineByName stands.
const wantedDeclarations = `import { step, plain, later, either, overloaded, table, list, pair, every } from 'steps';
import { maybe, oneOrMany } from 'steps';
import { rest, lazy, lazyStep, lazyLater, lazyMethod, twice, Store, made, keep, Kept, call } from 'steps';
import type { Step, PlainStep, Table, Theirs, Plain } from 'steps';
declare const flag: boolean;
declare const other: Step;
declare const none: Step | undefined;
declare const names: [string];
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
				taken := declaration.Parameters()[0].Type()
				if taken == nil || taken.Kind != ast.KindTypeReference {
					takes = append(takes, "Untyped")
					continue
				}
				takes = append(takes, taken.AsTypeReferenceNode().TypeName.Text())
			}
			slices.Sort(takes)
			// The rules' rows hold what these answer. Here they meet every kind of place, JSX among them.
			wanted_signature.DeclarationsOfOverloads(ruleContext.TypeChecker, function)
			wanted_signature.VariableHolding(function)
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

func runWantedRows(test *testing.T, want string, rows map[string]string) {
	test.Helper()
	for name, program := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, wantedProbe, map[string]string{
				"file.tsx":     wantedDeclarations + program,
				"library.d.ts": wantedLibrary,
				"picked.ts":    wantedPicked,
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

		"a call":                        `step((mine) => {});`,
		"a call, by its name":           `step(mineByName);`,
		"a call of a function":          `step(function(mine) {});`,
		"a second argument":             `later('a', (mine) => {});`,
		"an overload":                   `overloaded('theirs', (mine) => {});`,
		"a method of a library's":       `made.on((mine) => {});`,
		"a new":                         `new Store({ step(mine) {} });`,
		"an object":                     `table({ steps: { added: (mine) => {} } });`,
		"an object's method":            `table({ steps: { added(mine) {} } });`,
		"an object's name in quotes":    `table({ steps: { 'added'(mine: Plain) {} } });`,
		"a list":                        `list([other, (mine) => {}]);`,
		"a list spread into a list":     `list([other, ...[(mine: Plain) => {}]]);`,
		"a list spread in if":           `list([...(flag ? [(mine: Plain) => {}] : [])]);`,
		"a rest parameter":              `every('a', other, (mine) => {});`,
		"before a spread":               `every('a', (mine: Plain) => {}, ...[other]);`,
		"a type written at the call":    `keep<Step>((mine) => {});`,
		"a table written at the call":   `keep<{ steps: Table }>({ steps: { added(mine) {} } });`,
		"a type written at a new":       `new Kept<Step>((mine) => {});`,
		"a type its options hold it to": `table<{ added: PlainStep }>({ steps: { added(mine: Plain) {} } });`,

		"brackets":               `step(((mine) => {}));`,
		"an exclamation mark":    `step(((mine: Plain) => {})!);`,
		"the one side of ? :":    `step(flag ? (mine) => {} : other);`,
		"the other side of ? :":  `step(flag ? other : (mine) => {});`,
		"the right of &&":        `maybe(flag && ((mine: Plain) => {}));`,
		"the right of ??":        `step(none ?? ((mine) => {}));`,
		"the right of ||":        `step(none || ((mine) => {}));`,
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
		"after a spread in the arguments": `later(...names, (mine) => {});`,
		"in a spread in the arguments":    `oneOrMany(...([(mine: Plain) => {}] as const));`,
		"a type worked out at the call":   `const held: Kept<Step> = new Kept((mine: Plain) => {});`,
		// HTML's own elements are declared by no function, so there is no parameter to read.
		"a JSX attribute of HTML": `const shown = <button onPress={(mine) => {}} />;`,

		// TypeScript refuses these three, and a file is asked about while somebody is still writing it.
		"the left of &&":      `step(((mine: Plain) => {}) && other);`,
		"the left of a comma": `step((((mine: Plain) => {}), other));`,
		"the question of ? :": `step(((mine: Plain) => {}) ? other : other);`,

		"a variable with no type":  `let held = other; held = (mine) => {};`,
		"a field nobody typed":     `const held = { step: other }; held.step = (mine) => {};`,
		"a name nobody declared":   `nowhere.run((mine: Plain) => {});`,
		"a name the library lacks": `import { missing } from 'steps'; missing((mine: Plain) => {});`,
		"compared":                 `const held: boolean = ((mine: Plain) => {}) === other;`,
		"a parameter nobody typed": `function start(run = other) { run({ count: 1 }); } start((mine: Plain) => ` +
			`{});`,
		"a default of nobody's type":      `function start(run = (mine: Plain) => {}) { void run; }`,
		"a function of the program's own": `function make() { return (mine: Plain) => {}; }`,
		"a return nobody typed": `function start(give: typeof make) { void give; } function make() { return other; } ` +
			`start(() => (mine: Plain) => {});`,
	})
}

// TestACallOfOneOfSeveralWantsNothing: a function that's called is itself one TypeScript picked, where two could stand
// for each other. A call that isn't seen to be of one of several is trusted.
func TestACallOfOneOfSeveralWantsNothing(test *testing.T) {
	test.Parallel()
	const apis = `declare const ours: { run(step: PlainStep): void; readonly deep: { run(step: PlainStep): void } };
declare const yours: { run(step: Step): void; readonly deep: { run(step: Step): void } };
declare const maybeOurs: typeof ours | undefined;
declare const steps: { ours(step: PlainStep): void; yours(step: Step): void };
declare const Shown: (props: { onStep: PlainStep }) => JSX.Element;
class Ours { constructor(readonly step: PlainStep) {} }
class Yours { constructor(readonly step: Step) {} }
`
	nothing, theirs := map[string]string{}, map[string]string{}
	for name, program := range map[string]string{
		"in place":              `(flag ? ours : yours).run((mine: Plain) => {});`,
		"in place, turned":      `(flag ? yours : ours).run((mine: Plain) => {});`,
		"in place, ??":          `(maybeOurs ?? yours).run((mine: Plain) => {});`,
		"in place, ||":          `(maybeOurs || yours).run((mine: Plain) => {});`,
		"in place, &&":          `(maybeOurs && yours)!.run((mine: Plain) => {});`,
		"further in":            `(flag ? ours : yours).deep.run((mine: Plain) => {});`,
		"by a key in quotes":    `(flag ? ours : yours)['run']((mine: Plain) => {});`,
		"a function by itself":  `(flag ? steps.ours : steps.yours)((mine: Plain) => {});`,
		"in a constant":         `const api = flag ? ours : yours; api.run((mine: Plain) => {});`,
		"in a constant, turned": `const api = flag ? yours : ours; api.run((mine: Plain) => {});`,
		"in a constant's own": `const api = flag ? ours : yours; const { deep } = api; ` +
			`deep.run((mine: Plain) => {});`,
		"in a let":        `let api = flag ? ours : yours; api.run((mine: Plain) => {});`,
		"in a pattern":    `const { run } = flag ? ours : yours; run((mine: Plain) => {});`,
		"in another file": `import { picked } from './picked'; picked.run((mine: Plain) => {});`,
		"in a parameter's default": `function start(api = flag ? ours : yours) { ` +
			`api.run((mine: Plain) => {}); }`,
		"in a parameter's default, turned": `function start(api = flag ? yours : ours) { ` +
			`api.run((mine: Plain) => {}); }`,
		"in the default of a parameter's pattern": `function start({ run } = flag ? ours : yours) { ` +
			`run((mine: Plain) => {}); }`,
		"in a satisfies": `((flag ? ours : yours) satisfies object).run((mine: Plain) => {});`,
		"a class":        `new (flag ? Ours : Yours)((mine: Plain) => {});`,
		"a component": `const Any = flag ? List : Shown; ` +
			`const held = <Any onStep={(mine: Plain) => {}} />;`,
		"the types written on it": `(flag ? keep : keep)<Step>((mine: Plain) => {});`,
		// TypeScript refuses it, and a file is asked about while somebody is still writing it.
		"one that names itself": `const api = api.deep; api.run((mine: Plain) => {});`,
	} {
		nothing[name] = apis + program
	}
	for name, program := range map[string]string{
		"what a call gave back":    `const make = () => yours; const api = make(); api.run((mine) => {});`,
		"a constant with a type":   `const api: typeof yours = flag ? ours : yours; api.run((mine) => {});`,
		"a constant for another":   `const api = yours; api.run((mine) => {});`,
		"a choice that has a type": `(((flag ? ours : yours) as typeof yours)).run((mine) => {});`,
		"a parameter":              `function start(api: typeof yours) { api.run((mine) => {}); }`,
		"after a comma":            `(void 0, yours).run((mine) => {});`,
		"what was just assigned":   `let api = yours; (api = yours).run((mine) => {});`,
		"a function of every file's": `declare global { function begin(run: Step): void } ` +
			`globalThis.begin((mine) => {});`,
		"a parameter's default": `function start(api = yours) { api.run((mine) => {}); }`,
	} {
		theirs[name] = apis + program
	}
	runWantedRows(test, "Nothing", nothing)
	runWantedRows(test, "Theirs", theirs)
}

// TestEveryWantedSignatureIsNamed: a place that takes one of several has them all, and one that takes another kind has
// that.
func TestEveryWantedSignatureIsNamed(test *testing.T) {
	test.Parallel()
	runWantedRows(test, "Plain and Theirs", map[string]string{
		"either of two":     `either((mine: Plain) => {});`,
		"either, in a type": `const held: Step | PlainStep = (mine: Plain) => {};`,
		// Where in a list a function stands isn't asked, so a pair wants what either of the two is.
		"a pair's second":             `pair([() => {}, (mine) => {}]);`,
		"a rest parameter of a tuple": `rest(() => {}, 'a', (mine) => {});`,
	})
	runWantedRows(test, "Plain", map[string]string{
		"another overload": `overloaded('plain', (mine) => {});`,
		"a satisfies kept": `keep(((mine) => {}) satisfies PlainStep);`,
		"an as in a call":  `step(((mine) => {}) as PlainStep);`,
		"a program's own":  `function start(run: PlainStep) { void run; } start((mine) => {});`,
	})
}
