package typescript

// consistentTypeImportsCleanCases are upstream's forty applicable passing inputs, verbatim.
//
// Four further passing cases exist upstream and are deliberately absent: block two of its corpus
// is four `.vue`, `.astro` and `.svelte` files asserting that the rule declines a template
// language it cannot parse. Our tree compiles TypeScript, those extensions never reach a rule
// here, and a fixture naming one would assert the harness rather than the rule.
var consistentTypeImportsCleanCases = []consistentTypeImportsCase{
	{
		source:  "\n              import Foo from 'foo';\n              const foo: Foo = new Foo();\n            ",
		options: "",
	},
	{
		source:  "\n              import foo from 'foo';\n              const foo: foo.Foo = foo.fn();\n            ",
		options: "",
	},
	{
		source:  "\n              import { A, B } from 'foo';\n              const foo: A = B();\n              const bar = new A();\n            ",
		options: "",
	},
	{
		source:  "\n              import Foo from 'foo';\n                  ",
		options: "",
	},
	{
		source:  "\n              import { A, B } from 'foo';\n              const b = B;\n            ",
		options: "",
	},
	{
		source:  "\n              import { A, B, C as c } from 'foo';\n              const d = c;\n            ",
		options: "",
	},
	{
		source:  "\n              import {} from 'foo'; // empty\n            ",
		options: "",
	},
	{
		source:  "\n              let foo: import('foo');\n              let bar: import('foo').Bar;\n            ",
		options: "{\"disallowTypeAnnotations\": false}",
	},
	{
		source:  "\n              import Foo from 'foo';\n              let foo: Foo;\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
	},
	{
		source:  "\n              import * as Type from 'foo' assert { type: 'json' };\n              const a: typeof Type = Type;\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
	},
	{
		source:  "\n              import { type A } from 'foo';\n              type T = A;\n            ",
		options: "",
	},
	{
		source:  "\n              import { type A, B } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "",
	},
	{
		source:  "\n              import { type A, type B } from 'foo';\n              type T = A;\n              type Z = B;\n            ",
		options: "",
	},
	{
		source:  "\n              import { B } from 'foo';\n              import { type A } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "",
	},
	{
		source:  "\n              import { B, type A } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\"}",
	},
	{
		source:  "\n              import { B } from 'foo';\n              import type A from 'baz';\n              type T = A;\n              const b = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\"}",
	},
	{
		source:  "\n              import { type B } from 'foo';\n              import type { A } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\"}",
	},
	{
		source:  "\n              import { B, type C } from 'foo';\n              import type A from 'baz';\n              type T = A;\n              type Z = C;\n              const b = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
	},
	{
		source:  "\n              import { B } from 'foo';\n              import type { A } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
	},
	{
		source:  "\n              import { B } from 'foo';\n              import { A } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"no-type-imports\"}",
	},
	{
		source:  "\n              import Type from 'foo';\n\n              export { Type }; // is a value export\n              export default Type; // is a value export\n            ",
		options: "",
	},
	{
		source:  "\n              import type Type from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "",
	},
	{
		source:  "\n              import { Type } from 'foo';\n\n              export { Type }; // is a value export\n              export default Type; // is a value export\n            ",
		options: "",
	},
	{
		source:  "\n              import type { Type } from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "",
	},
	{
		source:  "\n              import * as Type from 'foo';\n\n              export { Type }; // is a value export\n              export default Type; // is a value export\n            ",
		options: "",
	},
	{
		source:  "\n              import type * as Type from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "",
	},
	{
		source:  "\n              import Type from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
	},
	{
		source:  "\n              import { Type } from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
	},
	{
		source:  "\n              import * as Type from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
	},
	{
		source:  "\n              import React from 'react';\n\n              export const ComponentFoo: React.FC = () => {\n                return <div>Foo Foo</div>;\n              };\n            ",
		options: "",
	},
	{
		source:  "\n              import Default, * as Rest from 'module';\n              const a: typeof Default = Default;\n              const b: typeof Rest = Rest;\n            ",
		options: "",
	},
	{
		source:  "\n              import type * as constants from './constants';\n\n              export type Y = {\n                [constants.X]: ReadonlyArray<string>;\n              };\n            ",
		options: "",
	},
	{
		source:  "\n              import A from 'foo';\n              export = A;\n            ",
		options: "",
	},
	{
		source:  "\n              import type A from 'foo';\n              export = A;\n            ",
		options: "",
	},
	{
		source:  "\n              import type A from 'foo';\n              export = {} as A;\n            ",
		options: "",
	},
	{
		source:  "\n              import { type A } from 'foo';\n              export = {} as A;\n            ",
		options: "",
	},
	{
		source:  "\n              import type T from 'mod';\n              const x = T;\n            ",
		options: "",
	},
	{
		source:  "\n              import type { T } from 'mod';\n              const x = T;\n            ",
		options: "",
	},
	{
		source:  "\n              import { type T } from 'mod';\n              const x = T;\n            ",
		options: "",
	},
	{
		source:  "import { Bar } from './bar';\nexport type { Baz } from './baz';\n\nexport class Foo extends Bar {}\n",
		options: "",
	},
}

// consistentTypeImportsReportingCases are upstream's sixty-four failing inputs, verbatim, each
// with the message ids the release binary produced for it under that case's own options.
//
// The counts are a measurement rather than a reconstruction. The snapshot holds seventy-nine
// diagnostics against sixty-four inputs, so a fixture asserting one finding per input would be
// wrong on ten of them, and aligning snapshot text to inputs by line is ambiguous here because
// one diagnostic spans lines. Every case below was instead run through the release binary with
// its own options and its findings read off, which reproduced the snapshot total exactly and
// agreed with upstream's pass/fail labelling on all one hundred and four applicable cases.
var consistentTypeImportsReportingCases = []consistentTypeImportsCase{
	{
		source:  "\n              import Foo from 'foo';\n              let foo: Foo;\n              type Bar = Foo;\n              interface Baz {\n                foo: Foo;\n              }\n              function fn(a: Foo): Foo {}\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import Foo from 'foo';\n              let foo: Foo;\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import Foo from 'foo';\n              let foo: Foo;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { A, B } from 'foo';\n              let foo: A;\n              let bar: B;\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { A as a, B as b } from 'foo';\n              let foo: a;\n              let bar: b;\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import Foo from 'foo';\n              type Bar = typeof Foo; // TSTypeQuery\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import foo from 'foo';\n              type Bar = foo.Bar; // TSQualifiedName\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import foo from 'foo';\n              type Baz = (typeof foo.bar)['Baz']; // TSQualifiedName & TSTypeQuery\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import * as A from 'foo';\n              let foo: A.Foo;\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import A, { B } from 'foo';\n              let foo: A;\n              let bar: B;\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import A, {} from 'foo';\n              let foo: A;\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { A, B } from 'foo';\n              const foo: A = B();\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, C } from 'foo';\n              const foo: A = B();\n              let bar: C;\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, C, D } from 'foo';\n              const foo: A = B();\n              type T = { bar: C; baz: D };\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import A, { B, C, D } from 'foo';\n              B();\n              type T = { foo: A; bar: C; baz: D };\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import A, { B } from 'foo';\n              B();\n              type T = A;\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import type Already1Def from 'foo';\n              import type { Already1 } from 'foo';\n              import A, { B } from 'foo';\n              import { C, D, E } from 'bar';\n              import type { Already2 } from 'bar';\n              type T = { b: B; c: C; d: D };\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes", "someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import A, { /* comment */ B } from 'foo';\n              type T = B;\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, C } from 'foo';\n              import { D, E, F, } from 'bar';\n              type T = A | D;\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes", "someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, C } from 'foo';\n              import { D, E, F, } from 'bar';\n              type T = B | E;\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes", "someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, C } from 'foo';\n              import { D, E, F, } from 'bar';\n              type T = C | F;\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes", "someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { Type1, Type2 } from 'named_types';\n              import Type from 'default_type';\n              import * as Types from 'namespace_type';\n              import Default, { Named } from 'default_and_named_type';\n              type T = Type1 | Type2 | Type | Types.A | Default | Named;\n            ",
		options: "",
		ids:     []string{"typeOverValue", "typeOverValue", "typeOverValue", "typeOverValue"},
	},
	{
		source:  "\n              import { Value1, Type1 } from 'named_import';\n              import Type2, { Value2 } from 'default_import';\n              import Value3, { Type3 } from 'default_import2';\n              import Type4, { Type5, Value4 } from 'default_and_named_import';\n              type T = Type1 | Type2 | Type3 | Type4 | Type5;\n            ",
		options: "",
		ids: []string{
			"someImportsAreOnlyTypes",
			"someImportsAreOnlyTypes",
			"someImportsAreOnlyTypes",
			"someImportsAreOnlyTypes",
		},
	},
	{
		source:  "\n              let foo: import('foo');\n              let bar: import('foo').Bar;\n            ",
		options: "",
		ids:     []string{"noImportTypeAnnotations", "noImportTypeAnnotations"},
	},
	{
		source:  "\n              let foo: import('foo');\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"noImportTypeAnnotations"},
	},
	{
		source:  "\n              import type Foo from 'foo';\n              let foo: Foo;\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType"},
	},
	{
		source:  "\n              import type { Foo } from 'foo';\n              let foo: Foo;\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType"},
	},
	{
		source:  "\n              import Type from 'foo';\n\n              export type { Type }; // is a type-only export\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { Type } from 'foo';\n\n              export type { Type }; // is a type-only export\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import * as Type from 'foo';\n\n              export type { Type }; // is a type-only export\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import type Type from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType"},
	},
	{
		source:  "\n              import type { Type } from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType"},
	},
	{
		source:  "\n              import type * as Type from 'foo';\n\n              export { Type }; // is a type-only export\n              export default Type; // is a type-only export\n              export type { Type }; // is a type-only export\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType"},
	},
	{
		source:  "\n              import type /*comment*/ * as AllType from 'foo';\n              import type // comment\n              DefType from 'foo';\n              import type /*comment*/ { Type } from 'foo';\n\n              type T = { a: AllType; b: DefType; c: Type };\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType", "avoidImportType", "avoidImportType"},
	},
	{
		source:  "\n              import Default, * as Rest from 'module';\n              const a: Rest.A = '';\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import Default, * as Rest from 'module';\n              const a: Default = '';\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import Default, * as Rest from 'module';\n              const a: Default = '';\n              const b: Rest.A = '';\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import Default, /*comment*/ * as Rest from 'module';\n              const a: Default = '';\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import Default /*comment1*/, /*comment2*/ { Data } from 'module';\n              const a: Default = '';\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { type A, B } from 'foo';\n              type T = A;\n              const b = B;\n            ",
		options: "{\"prefer\": \"no-type-imports\"}",
		ids:     []string{"avoidImportType"},
	},
	{
		source:  "\n              import { A, B, type C } from 'foo';\n              type T = A | C;\n              const b = B;\n            ",
		options: "{\"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B } from 'foo';\n              let foo: A;\n              let bar: B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { A, B } from 'foo';\n\n              let foo: A;\n              B();\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B } from 'foo';\n              type T = A;\n              B();\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A } from 'foo';\n              import { B } from 'foo';\n              type T = A;\n              type U = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue", "typeOverValue"},
	},
	{
		source:  "\n              import { A } from 'foo';\n              import B from 'foo';\n              type T = A;\n              type U = B;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue", "typeOverValue"},
	},
	{
		source:  "\n              import A, { B, C } from 'foo';\n              type T = B;\n              type U = C;\n              A();\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import A, { B, C } from 'foo';\n              type T = B;\n              type U = C;\n              type V = A;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import A, { B, C as D } from 'foo';\n              type T = B;\n              type U = D;\n              type V = A;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { /* comment */ A, B } from 'foo';\n              type T = A;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { B, /* comment */ A } from 'foo';\n              type T = A;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, C } from 'foo';\n              import type { D } from 'deez';\n\n              const foo: A = B();\n              let bar: C;\n              let baz: D;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import { A, B, type C } from 'foo';\n              import type { D } from 'deez';\n              const foo: A = B();\n              let bar: C;\n              let baz: D;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import A from 'foo';\n              export = {} as A;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import { A } from 'foo';\n              export = {} as A;\n            ",
		options: "{\"fixStyle\": \"inline-type-imports\", \"prefer\": \"type-imports\"}",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n                import Foo from 'foo';\n                class A {\n                  @deco\n                  foo(): Foo {}\n                }\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n                import Foo from 'foo';\n                class A {\n                  foo(@deco foo: Foo) {}\n                }\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n                import Foo from 'foo';\n                class A {\n                  @deco\n                  set foo(value: Foo) {}\n                }\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n                import Foo from 'foo';\n                class A {\n                  @deco\n                  get foo() {}\n\n                  set foo(value: Foo) {}\n                }\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n                import Foo from 'foo';\n                class A {\n                  @deco\n                  get foo() {}\n\n                  set ['foo'](value: Foo) {}\n                }\n            ",
		options: "",
		ids:     []string{"typeOverValue"},
	},
	{
		source:  "\n              import 'foo';\n              import { Foo, Bar } from 'foo';\n              function test(foo: Foo) {}\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n              import {} from 'foo';\n              import { Foo, Bar } from 'foo';\n              function test(foo: Foo) {}\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n            import type {\n              StorageProvider,\n            } from '../../../fundamentals';\n            import {\n              Config,\n              OnEvent,\n              StorageProviderFactory,\n              URLHelper,\n            } from '../../../fundamentals';\n\n            type A = StorageProvider\n            type B = Config\n            type C = OnEvent\n            type D = URLHelper\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
	{
		source:  "\n            import type {\n              TransformResult,\n            } from './plugin'\n            import { defineParallelPlugin,DefineParallelPluginResult } from './plugin'\n\n            type A = TransformResult;\n            type B = DefineParallelPluginResult;\n            const c = defineParallelPlugin()\n            ",
		options: "",
		ids:     []string{"someImportsAreOnlyTypes"},
	},
}
