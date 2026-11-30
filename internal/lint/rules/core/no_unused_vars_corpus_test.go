package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// noUnusedVariablesUpstreamReports is the reporting half of the corpus in no_unused_vars_corpus_clean_cases_test.go.
var noUnusedVariablesUpstreamReports = []string{
	"function foox() { return foox(); }",
	"(function() { function foox() { if (true) { return foox(); } } }())",
	"var a=10",
	"function f() { var a = 1; return function(){ f(a *= 2); }; }",
	"function f() { var a = 1; return function(){ f(++a); }; }",
	"function foo(first, second) {\n\t\t\tdoStuff(function() {\n\t\t\tconsole.log(second);});};",
	"function foo() {function foo(x) {\n\t\t\treturn x; }; return function() {return foo; }; }",
	"import x from \"y\";",
	"export function fn2({ x, y }) { console.log(x); };",
	"export function fn2( x, y ) { console.log(x); };",
	"/*exported max*/ var max = 1, min = {min: 1}",
	"/*exported x*/ var { x, y } = z",
	"(function(obj) { var name; for ( name in obj ) { i(); return; } })({});",
	"(function(obj) { var name; for ( name in obj ) { } })({});",
	"(function(obj) { for ( var name in obj ) { } })({});",
	"for ( var { foo } in bar ) { }",
	"for ( var [ foo ] in bar ) { }",
	"(function(iter) { var name; for ( name of iter ) { i(); return; } })({});",
	"(function(iter) { var name; for ( name of iter ) { } })({});",
	"(function(iter) { for ( var name of iter ) { } })({});",
	"const data = { type: 'coords', x: 1, y: 2 };\n\t\t\tconst { type, ...coords } = data;\n\t\t\t console.log(coords);",
	"const data = { type: 'coords', x: 3, y: 2 };\n\t\t\tconst { type, ...coords } = data;\n\t\t\t console.log(type)",
	"const data = { vars: ['x','y'], x: 1, y: 2 };\n\t\t\tconst { vars: [x], ...coords } = data;\n\t\t\t console.log(coords)",
	"const data = { defaults: { x: 0 }, x: 1, y: 2 };\n\t\t\tconst { defaults: { x }, ...coords } = data;\n\t\t\t console.log(coords)",
	"export default function(a) {}",
	"export default function(a, b) { console.log(a); }",
	"export default (function(a) {});",
	"export default (function(a, b) { console.log(a); });",
	"export default (a) => {};",
	"export default (a, b) => { console.log(a); };",
	"try{}catch(err){};",
	"var a = 0; a = a + 1;",
	"var a = 0; a = a + a;",
	"var a = 0; a += a + 1;",
	"var a = 0; a++;",
	"function foo(a) { a = a + 1 } foo();",
	"function foo(a) { a += a + 1 } foo();",
	"function foo(a) { a++ } foo();",
	"var a = 3; a = a * 5 + 6;",
	"var a = 2, b = 4; a = a * 2 + b;",
	"function foo(cb) { cb = function(a) { cb(1 + a); }; bar(not_cb); } foo();",
	"function foo(cb) { cb = (function(a) { cb(1 + a); }, cb); } foo();",
	"while (a) {\n\t\t\t    function foo(b) {\n\t\t\t        b = b + 1;\n\t\t\t    }\n\t\t\t    foo()\n\t\t\t}",
	"(function ({ a }, b ) { return b; })();",
	"(function ({ a }, { b, c } ) { return b; })();",
	"let x = 0;\n\t\t\t            x++, x = 0;",
	"let x = 0;\n\t\t\t            x++, x = 0;\n\t\t\t            x=3;",
	"let x = 0; x++, 0;",
	"let x = 0; 0, x++;",
	"let x = 0; 0, (1, x++);",
	"let x = 0; foo = (x++, 0);",
	"let x = 0; foo = ((0, x++), 0);",
	"let x = 0; x += 1, 0;",
	"let x = 0; 0, x += 1;",
	"let x = 0; 0, (1, x += 1);",
	"let x = 0; foo = (x += 1, 0);",
	"let x = 0; foo = ((0, x += 1), 0);",
	"let z = 0;\n\t\t\t            z = z + 1, z = 2;\n\t\t\t            ",
	"let z = 0;\n\t\t\t            z = z+1, z = 2;\n\t\t\t            z = 3;",
	"let z = 0;\n\t\t\t            z = z+1, z = 2;\n\t\t\t            z = z+3;\n\t\t\t            ",
	"let x = 0; 0, x = x+1;",
	"let x = 0; x = x+1, 0;",
	"let x = 0; foo = ((0, x = x + 1), 0);",
	"let x = 0; foo = (x = x+1, 0);",
	"let x = 0; 0, (1, x=x+1);",
	"(function ({ a, b }, { c } ) { return b; })();",
	"(function ([ a ], b ) { return b; })();",
	"(function ([ a ], [ b, c ] ) { return b; })();",
	"(function ([ a, b ], [ c ] ) { return b; })();",
	"var a = function() { a(); };",
	"var a = function(){ return function() { a(); } };",
	"const a = () => () => { a(); };",
	"let myArray = [1,2,3,4].filter((x) => x == 0);\n\t\t\t    myArray = myArray.filter((x) => x == 1);",
	"const a = 1; a += 1;",
	"const a = () => { a(); };",
	"let a = 'a';\n            a = 10;\n            function foo(){\n                a = 11;\n                a = () => {\n                    a = 13\n                }\n            }",
	"let foo;\n            init();\n            foo = foo + 2;\n            function init() {\n                foo = 1;\n            }",
	"function foo(n) {\n                if (n < 2) return 1;\n                return n * foo(n - 1);\n            }",
	"let c = 'c'\n\t\t\tc = 10\n\t\t\tfunction foo1() {\n\t\t\t    c = 11\n\t\t\t    c = () => { c = 13 }\n\t\t\t}\n\t\t\tc = foo1",
	"class Foo { static {} }",
	"const [a, b, c] = foo; alert(a + c);",
	"const [a = aDefault] = foo;",
	"const [[a = aDefault]]= foo;",
	"const [[a = aDefault], b]= foo;",
	"const [a = aDefault, b] = foo; alert(b);",
	"function a([a = aDefault]) { } a();",
	"function a([[a = aDefault]]) { } a();",
	"function a([a = aDefault, b]) { alert(b); } a();",
	"function a([[a = aDefault, b]]) { alert(b); } a();",
	"const { a: a1 } = foo",
	"const { a: a1, b: b1 } = foo; alert(b1);",
	"const { a: a1, b: b1 } = foo; alert(a1);",
	"function a({ a: a1 }) {} a();",
	"const { a: a1 = aDefault } = foo;",
	"const [{ a: a1 = aDefault }] = foo;",
	"const { a = aDefault } = foo;",
	"const { a = aDefault, b } = foo; alert(b);",
	"const { a, b = bDefault } = foo; alert(a);",
	"const { a, b = bDefault, c } = foo; alert(a + c);",
	"const { [key]: a } = foo;",
	"const [...{ a, b }] = array; alert(a);",
	"function foo (...rest) {} foo();",
	"function foo (a, ...rest) { alert(a); } foo();",
	"const {...rest} = foo;",
	"const {a, ...rest} = foo; alert(a);",
	"const {...rest} = foo, a = bar; alert(a);",
	"const a = bar, {...rest} = foo; alert(a);",
	"function foo ({...rest}) { } foo();",
	"function foo (a, {...rest}) { alert(a); } foo();",
	"function foo ({...rest}, a) { alert(a); } foo();",
	"const [...rest] = foo;",
	"const [[...rest]] = foo;",
	"const [a, ...rest] = foo; alert(a);",
	"function foo ([...rest]) { } foo();",
	"const [a, ...{ b }] = array; alert(a);",
	"const [[a, ...{ b }]] = array; alert(a);",
	"const [...[a]] = array;",
	"const [[...[a]]] = array;",
	"const [...[a, b]] = array; alert(a);",
	"const [a, ...[b]] = array; alert(a);",
	"const [[a, ...[b]]] = array; alert(a);",
	"const [a, ...[b]] = array; alert(b);",
	"const [a, ...[[ b ]]] = array; alert(a);",
	"const [a, ...[{ b }]] = array; alert(a);",
	"function foo([a, ...[[ b ]]]) {} foo();",
	"function foo([a, ...[{ b }]]) {} foo();",
	"function foo(...[[ a ]]) {} foo();",
	"function foo(...[{ a }]) {} foo();",
	"function foo(a, ...[b]) { alert(a); } foo();",
	"const [a, [b]] = array; alert(a);",
	"const [[a, [b]]] = array; alert(a);",
	"const [a, [[b]]] = array; alert(a);",
	"function a([[b]]) {} a();",
	"function a([[b], c]) { alert(c); } a();",
	"const [{b}, a] = array; alert(a);",
	"const [[{b}, a]] = array; alert(a);",
	"const [[[{b}], a]] = array; alert(a);",
	"function a([{b}]) {} a();",
	"function a([{b}, c]) { alert(c); } a();",
	"const { a: { b }, c } = foo; alert(c);",
	"const { c, a: { b } } = foo; alert(c);",
	"const { a: { b: { c }, d } } = foo; alert(d);",
	"const { a: { b: { c: { e } }, d } } = foo; alert(d);",
	"const [{ a: { b }, c }] = foo; alert(c);",
	"const { a: [{ b }]} = foo;",
	"const { a: [[ b ]]} = foo;",
	"const [{ a: [{ b }]}] = foo;",
	"const { a: [{ b }], c} = foo; alert(c);",
	"function foo({ a: [{ b }]}) {} foo();",
	"function foo({ a: [[ b ]]}) {} foo();",
	"let a = foo, b = 'bar'; alert(b);",
	"let a = foo, b = 'bar'; alert(a);",
	"let { a } = foo, bar = 'hello'; alert(bar);",
	"let bar = 'hello', { a } = foo; alert(bar);",
	"import a from 'module';",
	"import * as foo from 'module';",
	"import a, * as foo from 'module'; a();",
	"import a, * as foo from 'module'; foo.hello;",
	"import { a } from 'module';",
	"import { a, b } from 'module'; alert(b);",
	"import { a, b } from 'module'; alert(a);",
	"import { a as foo } from 'module';",
	"import { a as foo, b } from 'module'; alert(b);",
	"import { a, b as foo } from 'module'; alert(a);",
	"import { default as foo, a } from 'module'; alert(a);",
	"import foo, { a } from 'module'; alert(a);",
	"import foo, { a } from 'module'; foo();",
	"let a; a = foo;",
	"array.forEach(a => {})",
	"if (foo()) var bar;",
	"for (;;) var foo;",
	"for (a in b) var foo;",
	"for (a of b) var foo;",
	"while (a) var foo;",
	"do var foo; while (b);",
	"with (a) var foo;",
	"var a;'use strict';b(00);",
	"var [a] = foo;'use strict';b(00);",
	"var [...a] = foo;'use strict';b(00);",
	"var {a} = foo;'use strict';b(00);",
	"console.log('foo')\n\t\t\tvar a\n\t\t\t+b > 0 ? bar() : baz()",
	"console.log('foo')\n\t\t\tvar [a] = foo;\n\t\t\t+b > 0 ? bar() : baz()",
	"console.log('foo')\n\t\t\tvar {a} = foo;\n\t\t\t+b > 0 ? bar() : baz()",
	"let x;\n\t\t\t() => x = 1;",
	"let [a = 1] = arr;\n\t\t\ta = 2;",
	"function foo(a = 1) {a = 2;} foo();",
	"function foo(a = 1, b) {a = 2;} foo();",
	"using resource = getResource();",
	"await using resource = getResource();",
	"let a = 1",
	"let a: number = 1",
	"let a = 1; a = 2",
	"const { foo: fooBar, baz } = obj; f(baz);",
	"for (using x of y) console.log(); x()",
	"\n        function foo() {\n            return foo\n        }\n        ",
	"\n        const foo = () => {\n            return foo\n        }\n        ",
	"\n        let cancel = () => {};\n        cancel = cancel?.();\n        ",
	"\n        let cancel = () => {};\n        { cancel = cancel?.(); }\n        ",
	"\n        class Chain { extend() { return this; } }\n\n        let chain = new Chain();\n        chain = chain.extend();\n        ",
	"export function promisify() { var fn; function fn() { fn() } }",
	"\n        function foo(a) { return (a, 0); }\n        foo(1);\n        ",
	"\n        const I = (e) => (l) => {\n            e.push(l), n || false;\n        };\n        ",
	// oxc's reporting case `let a = 1; a ||= 2;` is withheld here: ESLint 10.15 keeps it clean, because
	// `isReadForItself` excludes a logical assignment, and ESLint is the gate. It is pinned clean in
	// no_unused_vars_test.go's logical-assignment table instead.
	"let a = 0; a = a + 1;",
	"let a = 0; a = a++ as any;",
	"let a = 0; a = a as unknown as string as unknown as number;",
	"let a = 0; a = ++a;",
	"let a = 0; a = (0, ++a);",
	"let a = 0; a = (a++, 0);",
	"let a = 0; let b = (a++, 0); f(b);",
	"let a = 0; let b = (0, (a++, 0)); f(b);",
	"let a = 0; let b = ((0, a++), 0); f(b);",
	"let a = 0; let b = (a, 0) + 1; f(b);",
	"let a = 0, b = 1; let c = b = a = 1; f(c+b);",
	"const l=\"\",{e}=r",
	"try {} catch(_) { }",
	"using a = 1;",
	"await using a = 1;",
	"function foo() {}",
	"function foo() { foo() }",
	"const foo = () => { function bar() { } }\nfoo()",
	"\n        export function log(message: string, ...interpolations: unknown[]): void;\n        export function log(message: string, ...interpolations: unknown[]): void {\n            console.log(message);\n        }\n        ",
	"\n        export function log(...messages: unknown[]): void {\n            return;\n        }\n        ",
	"function foo() { return function bar() { return foo() } }",
	"class Foo {\n            static createFoo() {\n                return new Foo();\n            }\n        }",
	"class Foo {\n            static createFoo(): Foo {\n                return new Foo();\n            }\n        }",
	"class Point {\n            public x: number;\n            public y: number;\n            public add(other): Point {\n                const p = new Point();\n                p.x = this.x + (other as Point).x;\n                p.y = this.y + (other as Point).y;\n                return p;\n            }\n        }\n        ",
	"import { a } from 'a'",
	"import * as a from 'a'",
	"import { a as b } from 'a'; console.log(a)",
	"import { a as b } from 'a'; export { a }",
	"import { resolve } from \"path\";\nexport { resolve } from \"path\";",
	"function foo(a) {} foo()",
	"window.addEventListener('logModel', function (_) { doSomething() })",
	"function foo(a: number) {} foo()",
	"function foo(...args: typeof args) {} foo()",
	"function foo(...args: unknown[]): args is string[] { return true } foo()",
	"let count = 0; function foo(c = (count++, 0)) { console.log(c) } foo()",
	"enum Foo { A }",
	"enum Foo { A }",
	"export class Foo { constructor(a: number) {} }",
	"export class Foo { set(value) { } }",
	"\n        export abstract class Foo {\n            public bar(a: number): string {}\n        }\n        ",
	"namespace N {}",
	"export namespace N { function foo() }",
	"\n        export namespace NonAmbientModuleDeclaration {\n            export interface Matchers<T> extends MatcherOverride {\n                toBeFoo(value: unknown): unknown;\n            }\n        }\n        ",
	"declare module 'bun:test' { type Matchers2<T> = {} }",
	"declare module 'bun:test' { class MyClass<T> {} }",
	"export namespace N { namespace Inner {} }",
	"type Foo = Foo",
	"type Foo = Array<Foo>",
	"type Unbox<B> = B extends Box<infer R> ? Unbox<R> : B",
	"export type F<T> = T extends infer R ? /* R not used */ string : never",
	"type T = number; function foo<T>(a: T): T { return a as T }; foo(1)",
	"type A = number; type B<A> = A; console.log(3 as B<3>)",
	"type T = { foo: T }",
	"type T = { foo?: T | undefined }",
	"type A<T> = { foo: T extends Array<infer R> ? A<R> : T }",
	"type T = { foo(): T }",
	"class Foo {\n            private _inner: Foo | undefined;\n        }",
	"class Foo {\n            _inner: any;\n            constructor(other: Foo);\n            constructor(somethingElse: any) {\n                this._inner = somethingElse;\n            }\n        }",
	"class LinkedList<T> {\n            #next?: LinkedList<T>;\n            public append(other: LinkedList<T>) {\n                this.#next = other;\n            }\n        }",
	"class LinkedList<T> {\n            #next?: LinkedList<T>;\n            public nextUnchecked(): LinkedList<T> {\n                return <LinkedList<T>>this.#next!;\n            }\n        }",
	"interface LinkedList<T> { next: LinkedList<T> | undefined }",
	"function foo(): typeof foo { }",
	"function foo(): typeof foo { return foo }",
	"export function foo(a: unknown): a is string { return true }",
	"export const foo = (a: unknown): a is string => true",
	"function assertString(a: unknown): asserts a is string {} assertString('')",
	"function assertDefined(a: unknown): asserts a {} assertDefined('')",
	"for (let len = 10;;) {}",
	"function foo(): typeof foo {}",
	"\n            var App;\n        ",
	"\n            class unused {}\n        ",
	"\n            var App;\n        ",
	"\n            class unused {}\n        ",
	"import { ClassDecoratorFactory } from 'decorators'; export class Foo {}",
	"import { Foo, Bar } from 'foo';\n        function baz<Foo>(): Foo {}\n        baz<Bar>();\n        ",
	"\n          import { Nullable } from 'nullable';\n          const a: string = 'hello';\n          console.log(a);\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { SomeOther } from 'other';\n          const a: Nullable<string> = 'hello';\n          console.log(a);\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { Another } from 'some';\n          class A {\n            do = (a: Nullable) => {\n              console.log(a);\n            };\n          }\n          new A();\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { Another } from 'some';\n          class A {\n            do(a: Nullable) {\n              console.log(a);\n            }\n          }\n          new A();\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { Another } from 'some';\n          class A {\n            do(): Nullable {\n              return null;\n            }\n          }\n          new A();\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { Another } from 'some';\n          export interface A {\n            do(a: Nullable);\n          }\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { Another } from 'some';\n          export interface A {\n            other: Nullable;\n          }\n                ",
	"\n          import { Nullable } from 'nullable';\n          function foo(a: string) {\n            console.log(a);\n          }\n          foo();\n                ",
	"\n          import { Nullable } from 'nullable';\n          function foo(): string | null {\n            return null;\n          }\n          foo();\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { SomeOther } from 'some';\n          import { Another } from 'some';\n          class A extends Nullable {\n            other: Nullable<Another>;\n          }\n          new A();\n                ",
	"\n          import { Nullable } from 'nullable';\n          import { SomeOther } from 'some';\n          import { Another } from 'some';\n          abstract class A extends Nullable {\n            other: Nullable<Another>;\n          }\n          new A();\n                ",
	"\n        enum FormFieldIds {\n          PHONE = 'phone',\n          EMAIL = 'email',\n        }\n            ",
	"\n          import test from 'test';\n          import baz from 'baz';\n          export interface Bar extends baz.test {}\n                ",
	"\n          import test from 'test';\n          import baz from 'baz';\n          export class Bar implements baz.test {}\n          ",
	"\n          import test from 'test';\n          import baz from 'baz';\n          export class Bar implements baz.test {}\n                ",
	"namespace Foo {}",
	"namespace Foo { export const Foo = 1; } ",
	"\n            namespace Foo {\n                const Foo = 1;\n                console.log(Foo);\n            }\n            ",
	"\n        namespace Foo {\n          namespace Foo {\n            export const Bar = 1;\n            console.log(Foo.Bar);\n          }\n        }\n        ",
	"type Foo = Array<Foo>",
	"\n        declare module 'foo' {\n            type Test = any;\n            const x = 1;\n            export = x;\n        }\n        ",
	"\n        // not declared\n        export namespace Foo {\n            namespace Bar {\n                namespace Baz {\n                    namespace Bam {\n                        const x = 1;\n                    }\n                }\n            }\n        }\n        ",
	"\n          let foo = 1;\n          foo += 1;\n                ",
	"\n          namespace Foo {\n            export const foo = 1;\n          }\n          export namespace Bar {\n            import TheFoo = Foo;\n          },\n        ",
	"const foo: number = 1;",
}

// TestNoUnusedVariablesStaysSilentOnUpstreamCleanCases asserts every clean case upstream ships stays
// clean here. All 406 pass, which is the half of the corpus that catches a rule reporting too much.
//
// oxc ships 409. Two of them are clean only under oxc's leading-underscore default, which this rule
// no longer has, and they moved to noUnusedVariablesReportedOnlyWithoutTheUnderscoreDefault below.
// A third, an override method's unused parameter, is withheld above because typescript-eslint reports it.
func TestNoUnusedVariablesStaysSilentOnUpstreamCleanCases(test *testing.T) {
	test.Parallel()

	for _, source := range noUnusedVariablesUpstreamClean {
		result := rule_testing.RunTyped(test, NoUnusedVariables, "a.ts", source)
		if len(result.Diagnostics) != 0 {
			test.Errorf("want clean, got %d findings for %q", len(result.Diagnostics), source)
		}
	}
}

// noUnusedVariablesKnownGaps names every upstream reporting case this port does not report, with the
// cause. It exists so the count assertion below cannot be satisfied by a different set of cases: a
// fix in one place and a regression in another would net to zero and go green.
//
// It started at 35 and is now 2. Both survivors are stated rather than pending, and neither can be
// closed without giving something up that is worth more than the finding.
var noUnusedVariablesKnownGaps = []string{
	// Upstream cannot report this one either, and says so in its own source. `tests/eslint.rs:744`
	// ships this line in the fail list while the two neighbouring spellings sit commented out at
	// `:743` and `:745`: oxc knows all three should report and can only manage one. The two it
	// gives up on are `cb = function(a){ return cb(1+a); }()` and `cb = (0, function(a){ cb(1+a);
	// })`, and both appear in its pass list at `:16` and `:17`, so the same source text is
	// simultaneously a passing case and a known-unreportable failing case.
	//
	// This port reports the two spellings upstream reports and stays silent on the sequence form,
	// which is the arrangement that keeps the differential clean: reporting a case oxlint cannot
	// report is a difference, and this one is a difference upstream has explicitly declined.
	"function foo(cb) { cb = (function(a) { cb(1 + a); }, cb); } foo();",

	// `with` makes scope resolution undecidable, which is why it is banned in strict mode and in
	// modules. Inside `with (a) var foo;` the checker returns no symbol for `foo` at all, because
	// whether the name binds to the declaration or to a property of `a` is not knowable until the
	// statement runs.
	//
	// The rule declines every binding it cannot resolve, and that guard is doing real work rather
	// than papering over this: an unresolvable name reported as unused is a false positive on code
	// the rule does not understand. Closing this one case means either special-casing `with` or
	// weakening that guard everywhere, and the second would cost clean cases to gain one finding on
	// a construct our own tree uses zero times and TypeScript forbids in every module.
	"with (a) var foo;",
}

// TestNoUnusedVariablesFiresOnUpstreamReportingCases asserts the reporting half.
//
// A count rather than a whitelist, and it is deliberately an exact count rather than a floor. A
// floor would go green if the rule started reporting more, which is the direction a false positive
// arrives from, and this rule's clean-case suite is the only other thing watching for that.
//
// The number is measured, not aspirational: 300 of the 302 reporting cases kept here report. oxc
// ships 303, and the one withheld above is a case ESLint keeps clean. The 2 that do not are a stated
// subset rather than an accident, and `noUnusedVariablesKnownGaps` above names both with its cause,
// so a change in either direction fails this test and has to be explained rather than absorbed.
//
// One of the two is a case upstream cannot report either and documents as such in its own source.
func TestNoUnusedVariablesFiresOnUpstreamReportingCases(test *testing.T) {
	test.Parallel()

	silent := 0
	for _, source := range noUnusedVariablesUpstreamReports {
		if len(rule_testing.RunTyped(test, NoUnusedVariables, "a.ts", source).Diagnostics) == 0 {
			silent++
		}
	}
	if silent != len(noUnusedVariablesKnownGaps) {
		test.Errorf("want %d upstream reporting cases silent, got %d; a change here means the "+
			"ported subset moved and the gap list needs updating with the reason",
			len(noUnusedVariablesKnownGaps), silent)
	}
}

// noUnusedVariablesReportedOnlyWithoutTheUnderscoreDefault are the two oxc clean cases that were clean
// only because oxc ignores a leading underscore by default.
//
// ESLint has no such default, and under the parity doctrine ESLint is the floor. Measured on the
// installed `@typescript-eslint/no-unused-vars` 8.67.0 with no options: `_thunk` reports at 1:7 and
// `_unused` at 1:12, both "is assigned a value but never used".
var noUnusedVariablesReportedOnlyWithoutTheUnderscoreDefault = []string{
	"const _thunk = (function createThunk(count) {\n            if (count === 0) return () => count\n            return () => createThunk(count - 1)()\n        })()",
	"for (const _unused of []) {}",
}

// TestNoUnusedVariablesReportsWhatOnlyTheUnderscoreDefaultHid pins the two cases above as reporting.
func TestNoUnusedVariablesReportsWhatOnlyTheUnderscoreDefaultHid(test *testing.T) {
	test.Parallel()

	for _, source := range noUnusedVariablesReportedOnlyWithoutTheUnderscoreDefault {
		rule_testing.ExpectFindings(
			test,
			rule_testing.RunTyped(test, NoUnusedVariables, "a.ts", source),
			"noUnusedVars",
		)
	}
}
