//go:build cohere_rules

package driver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// commentedShape is a source a rule reports, with a comment where the rule's fix writes none.
type commentedShape struct {
	rule   string
	source string
}

// commentedShapes is a shape of each rule whose fix leaves a comment out in some place, as the sweep of the rules'
// fixtures finds them (rule_testing). One whose rule learns to keep the comment there goes from this list.
var commentedShapes = []commentedShape{
	{"@typescript-eslint/array-type", "export let x: Array<null /* why */>;"},
	{"@typescript-eslint/consistent-generic-constructors", "class Foo<T> { value?: T; }\n" +
		"export const a: /* why */ Foo<number> = new Foo();"},
	// Written back before the type arguments, the comment took them for its own words.
	{"@typescript-eslint/consistent-generic-constructors", "class Foo<T> { value?: T; }\n" +
		"export const a: // why\n    Foo<number> = new Foo();"},
	{"@typescript-eslint/consistent-type-assertions", "declare const b: unknown;\n" +
		"export const x = <string> /* why */ b;"},
	{"@typescript-eslint/consistent-type-definitions", "export type T = /* why */ { x: number };"},
	{"@typescript-eslint/consistent-type-exports", "type A = 1;\nconst v = 4;\nexport { A, /* why */ v };"},
	{"@typescript-eslint/consistent-type-imports", "import Thing, { /* why */ } from 'thing';\n" +
		"export let a: Thing | undefined;"},
	{"@typescript-eslint/method-signature-style", "export interface I { m(/* why */): void; }"},
	{"@typescript-eslint/no-confusing-void-expression", "declare function say(): void;\n" +
		"export const f = (a: boolean) => (a ? say() : say() /* why */);"},
	{"@typescript-eslint/no-duplicate-type-constituents", "export type T = string[] | string[/* why */];"},
	{"@typescript-eslint/no-import-type-side-effects", "import { type /* why */ Kind } from 'thing';\n" +
		"export const a: Kind = 'b';"},
	{"@typescript-eslint/no-meaningless-void-operator", "void /* why */ (() => {})();"},
	{"@typescript-eslint/no-unnecessary-boolean-literal-compare", "declare const x: boolean;\n" +
		"export const y = x /* why */ === true;"},
	{"@typescript-eslint/no-unnecessary-qualifier", "export enum A {\n    B,\n    C = A /* why */.B,\n}"},
	{"@typescript-eslint/no-unused-vars", "import Unused /* why */ from 'thing';\nexport const a = 1;"},
	{"@typescript-eslint/no-useless-default-assignment", "export const [a = /* why */ undefined] = [1];"},
	{"@typescript-eslint/no-useless-empty-export", "export const a = 1;\nexport /* why */ {};"},
	{"@typescript-eslint/non-nullable-type-assertion-style", "declare const a: string | null;\n" +
		"export const b = a as /* why */ string;"},
	{"@typescript-eslint/prefer-as-const", "export let a: /* why */ 2 = 2;"},
	{"@typescript-eslint/prefer-function-type", "export interface Foo<T> /* why */ {\n    (bar: T): string;\n}"},
	// Written back before the type, the comment took all of it for its own words.
	{"@typescript-eslint/prefer-function-type", "export interface Foo {\n    (): string; // why\n}"},
	{"@typescript-eslint/prefer-includes", "export const f = (a: string) => a.indexOf('b') < /* why */ 0;"},
	{"@typescript-eslint/prefer-reduce-type-parameter", "export const a = [1].reduce((all, one) => all.concat(one), " +
		"[] /* why */ as number[]);"},
	{"@typescript-eslint/prefer-regexp-exec", "export const a = 'something'.match(/thing/ /* why */);"},
	{"@typescript-eslint/prefer-return-this-type", "export class Foo<T> {\n    value?: T;\n" +
		"    f(): Foo<T /* why */> {\n        return this;\n    }\n}"},
	{"logical-assignment-operators", "let a = 0;\nif /* why */ (a) a = 1;\nexport const b = a;"},
	{"nexus/consistency-no-multiline-arrow-function", "export const run = async /* why */ (a: Promise<void>) => {\n" +
		"    await a;\n};"},
	{"nexus/import-require-node-namespace", "import { /* why */ join } from 'node:path';\n" +
		"export const path = join('a', 'b');"},
	{"no-debugger", "debugger /* why */;"},
	{"no-else-return", "export function f(a: boolean) { if (a) { return 1; } else /* why */ { return 2; } }"},
	{"no-extra-bind", "export const a = function() {}.bind(function /* why */ () {});"},
	{"no-implicit-coercion", "declare const a: number;\nexport const b = !!/* why */ a;"},
	{"no-unneeded-ternary", "declare const a: number;\nexport const b = a ? a /* why */ : 1;"},
	{"object-shorthand", "export const a = { x: () /* why */ => { return; } };"},
	{"operator-assignment", "let x = 1;\nx = (x + 2 /* why */);\nexport const y = x;"},
	{"prefer-object-spread", "export const a = Object.assign /* why */ ({}, { b: 1 });"},
	{"prefer-template", "declare const a: string;\nexport const b = a + ('b' + 'c' /* why */) + a;"},
	{"react/jsx-curly-brace-presence", "export const a = <p title={/* why */ <b></b>}>a</p>;"},
	{"react/jsx-no-target-blank", "export const a = <a href='http://a.com' target='_blank' rel={/* why */ 5}>a</a>;"},
	{"react/jsx-no-useless-fragment", "export const a = </* why */><p>a</p></>;"},
	{"react/self-closing-comp", "export const a = <div></div /* why */>;"},
	{"strict", "'use strict' /* why */;\nexport const a = 1;"},
	{"structure/react-component-no-separate-named-export", "const Button = () => <button>a</button>;\n" +
		"export { Button /* why */ };"},
}

// No rule's fix deletes a comment, whichever way the rule builds it: each shape's file is as it was after a run with
// fixes, and its finding names the comment.
func TestNoRulesFixDeletesAComment(test *testing.T) {
	test.Parallel()
	severities := map[string]any{}
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","moduleDetection":"force","jsx":"preserve","lib":["ES2022"],"types":[]},` +
			`"include":["*.ts","*.tsx"],"exclude":["Cohere.ts"]}`,
		"Globals.d.ts": "declare module 'node:path' {\n    export function join(...parts: string[]): string;\n}\n" +
			"declare module 'thing' {\n    export type Kind = string;\n    export default class Thing {}\n}\n" +
			"declare namespace JSX {\n    interface Element {}\n    interface IntrinsicElements {\n" +
			"        [name: string]: object;\n    }\n}\n",
	}
	nameOf := func(index int) string {
		if strings.Contains(commentedShapes[index].source, "</") {
			return fmt.Sprintf("Shape%02d.tsx", index)
		}
		return fmt.Sprintf("Shape%02d.ts", index)
	}
	for index, shape := range commentedShapes {
		severities[shape.rule] = "error"
		files[nameOf(index)] = shape.source + "\n"
	}
	rules, encodeError := json.Marshal(map[string]any{"rules": severities})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	files["Cohere.ts"] = settings_fixture.CohereTypeScript(string(rules))
	root := roundsProject(test, files)

	output, _ := runInProcess(test, root, nil, "--no-format", "--no-cache", "--json")
	held := heldFindingsIn(test, output)
	for index, shape := range commentedShapes {
		name := nameOf(index)
		if reason := held[name+" "+shape.rule].FixHeld.Reason; !strings.Contains(reason, "comment `/* why */`") &&
			!strings.Contains(reason, "comment `// why`") {
			test.Errorf("%s says its fix of %q is held for %q, want the comment", shape.rule, shape.source, reason)
			for line := range strings.SplitSeq(output, "\n") {
				if strings.Contains(line, "/"+name+`"`) {
					test.Log(line)
				}
			}
		}
		if got := readForTest(test, root+"/"+name); !strings.Contains(got, "/* why */") &&
			!strings.Contains(got, "// why\n") {
			test.Errorf("%s: the run left %q of %q", shape.rule, got, shape.source)
		}
	}
}
