package typescript

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const librarysPlacesLibrary = `export type Handler = (event: string) => void;
export interface Emitter { on(event: string, listener: (...given: any[]) => void): this }
export interface Button { onpress: (() => void) | null }
export interface Options { onDone?: () => void }
export declare const emitter: Emitter;
export declare const button: Button;
export declare function start(options: Options): void;
export declare function Link(given: { onPress: () => void }): JSX.Element;
export declare class Component { mounted(): void }
export declare class Observer { constructor(changed: () => void) }
declare global {
	function setInterval(run: () => void, wait?: number): number;
	namespace JSX {
		interface Element {}
		interface IntrinsicElements { button: { onClick?: (event: string) => void } }
	}
}
`

const librarysPlacesDeclarations = `import {
	button, Component, emitter, Handler, Link, Observer, Options, start,
} from './library';
interface Panel { mounted(): void }
declare const names: string[];
declare function later(run: () => void): void;
declare function listen(run: Handler): void;
declare function Dialog(given: { onConfirm: () => void; onPress: Handler }): JSX.Element;
`

// librarysPlacesProbe reports each function given back, `save`, by whose place it stands in.
var librarysPlacesProbe = rule.Rule[rule.NoOptions]{
	Name:             "test-librarys-places",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		places := libraryPlaces{voidPlaces{typeChecker: ruleContext.TypeChecker}}
		judge := func(node *ast.Node) {
			messageId := "Ours"
			if places.isLibrarysPlace(node) {
				messageId = "Librarys"
			}
			ruleContext.ReportNode(node, rule.Message{Id: messageId, Description: messageId})
		}
		return rule.Listeners{
			ast.KindArrowFunction: func(node *ast.Node) {
				if ast.IsAsyncFunction(node) {
					judge(node)
				}
			},
			ast.KindMethodDeclaration: func(node *ast.Node) {
				if ast.IsAsyncFunction(node) {
					judge(node)
				}
			},
		}
	},
}

// TestWhosePlaceAFunctionStandsIn: a library's place is where only a library calls the function. Any other is ours,
// whoever's type it has, and so is `forEach`, where the code after it runs too early.
func TestWhosePlaceAFunctionStandsIn(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   string
	}{
		"a timer":                      {`setInterval(async () => {}, 20);`, "Librarys"},
		"a listener":                   {`emitter.on('paid', async () => {});`, "Librarys"},
		"a new of a library's":         {`new Observer(async () => {});`, "Librarys"},
		"an attribute of an element":   {`<button onClick={async () => {}} />;`, "Librarys"},
		"a library's component":        {`<Link onPress={async () => {}} />;`, "Librarys"},
		"a library's options":          {`start({ onDone: async () => {} });`, "Librarys"},
		"a method of its options":      {`start({ async onDone() {} });`, "Librarys"},
		"a property written to":        {`button.onpress = async () => {};`, "Librarys"},
		"a method of its class":        {`class Page extends Component { async mounted() {} }`, "Librarys"},
		"a property of its class":      {`class Page extends Component { mounted = async () => {}; }`, "Librarys"},
		"our own function":             {`later(async () => {});`, "Ours"},
		"our own, of a library's type": {`listen(async () => {});`, "Ours"},
		"our own component":            {`<Dialog onConfirm={async () => {}} onPress={() => {}} />;`, "Ours"},
		"our own component, of a library's type": {
			`<Dialog onConfirm={() => {}} onPress={async () => {}} />;`, "Ours",
		},
		"our own options": {`const options: { onDone: () => void } = { onDone: async () => {} };`, "Ours"},
		"one of two kinds of options": {
			`const options: Options | { onDone: () => void } = { onDone: async () => {} };`, "Ours",
		},
		"our own variable":             {`const run: Handler = async () => {};`, "Ours"},
		"our own variable, written to": {`let run: Handler; run = async () => {};`, "Ours"},
		"written to by a number":       {`declare const all: Handler[]; all[0] = async () => {};`, "Ours"},
		"our own class":                {`class Page implements Panel { async mounted() {} }`, "Ours"},
		"a class of both": {
			`class Page extends Component implements Panel { async mounted() {} }`, "Ours",
		},
		"a class of neither":         {`class Page { async mounted() {} }`, "Ours"},
		"given back":                 {`function make(): Handler { return async () => {}; }`, "Ours"},
		"a list of a library's type": {`const all: Handler[] = []; all.push(async () => {});`, "Ours"},
		"forEach":                    {`names.forEach(async () => {});`, "Ours"},
		"forEach of a map":           {`new Map<string, string>().forEach(async () => {});`, "Ours"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fileName := "file.ts"
			if row.source[0] == '<' {
				fileName = "file.tsx"
			}
			result := rule_testing.RunTypedFiles(test, librarysPlacesProbe, map[string]string{
				fileName: librarysPlacesDeclarations + row.source, "library.d.ts": librarysPlacesLibrary,
			}, fileName)
			rule_testing.ExpectFindings(test, result, row.want)
		})
	}
}
