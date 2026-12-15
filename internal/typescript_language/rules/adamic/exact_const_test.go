package adamic

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// exactConstProbe reports exactConst's answer for the argument of each `probe(...)` call, `exact` or `inexact`,
// so a row asserts the answer itself rather than the absence of one.
var exactConstProbe = rule.Rule[rule.NoOptions]{
	Name:             "test/exact-const",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				call := node.AsCallExpression()
				if call.Expression.Kind != ast.KindIdentifier || call.Expression.Text() != "probe" ||
					len(call.Arguments.Nodes) != 1 {
					return
				}
				if exactConst(ruleContext.TypeChecker, call.Arguments.Nodes[0]) {
					ruleContext.ReportNode(node, rule.Message{Id: "exact"})
					return
				}
				ruleContext.ReportNode(node, rule.Message{Id: "inexact"})
			},
		}
	},
}

// exactConstProbeDeclaration declares the probe each fixture calls.
const exactConstProbeDeclaration = "declare function probe(value: unknown): void;\n"

// TestExactConstAnswersForOneFile: Adamic.md#shapes.exact-const-spread with Adamic's loosenings on #m9vy9pw (a
// getter or method with a literal key, a fresh literal spread inside) and ruling (c)'s member paths, each way.
func TestExactConstAnswersForOneFile(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		answer string
	}{
		"a plain const":          {`const First = { a: 1 }; probe(First);`, "exact"},
		"as const":               {`const First = { a: 1 } as const; probe(First);`, "exact"},
		"satisfies":              {`const First = { a: 1 } satisfies { a: number }; probe(First);`, "exact"},
		"wrapped every way":      {`const First = (({ a: 1 }) as const) satisfies { a: number }; probe(First);`, "exact"},
		"parentheses at the use": {`const First = { a: 1 }; probe((First));`, "exact"},
		"shorthand, string and number keys": {
			`const b = 2; const First = { b, 'c-d': 3, 4: 5 }; probe(First);`, "exact",
		},
		"a getter with a literal key": {`const First = { get a(): number { return 1; } }; probe(First);`, "exact"},
		"a method with a literal key": {`const First = { run(): void {} }; probe(First);`, "exact"},
		"a spread of an exact const":  {`const Inner = { a: 1 }; const First = { ...Inner, b: 2 }; probe(First);`, "exact"},
		"a spread of a fresh literal": {`const First = { ...{ a: 1 }, b: 2 }; probe(First);`, "exact"},
		"a diamond, not a cycle": {
			`const Root = { r: 1 }; const Left = { ...Root, l: 2 }; const Right = { ...Root, s: 3 };
const Both = { ...Left, ...Right }; probe(Both);`,
			"exact",
		},
		"a member path":           {`const X = { types: { a: 1 } } as const; probe(X.types);`, "exact"},
		"a deep member path":      {`const X = { query: { fields: { a: 1 } } } as const; probe(X.query.fields);`, "exact"},
		"a member naming a const": {`const Inner = { a: 1 }; const X = { inner: Inner } as const; probe(X.inner);`, "exact"},
		"a spread of a member path": {
			`const X = { types: { a: 1 } } as const; const First = { ...X.types, b: 2 }; probe(First);`, "exact",
		},

		"an annotation":       {`const First: { a: number } = { a: 1 }; probe(First);`, "inexact"},
		"a let":               {`let First = { a: 1 }; probe(First);`, "inexact"},
		"a var":               {`var First = { a: 1 }; probe(First);`, "inexact"},
		"a declared const":    {`declare const First: { a: number }; probe(First);`, "inexact"},
		"a destructured name": {`const { inner } = { inner: { a: 1 } }; probe(inner);`, "inexact"},
		"a call":              {`declare function make(): { a: number }; const First = make(); probe(First);`, "inexact"},
		"an as to a type":     {`const First = { a: 1 } as { a: number }; probe(First);`, "inexact"},
		"a computed key":      {`const First = { ['a']: 1 }; probe(First);`, "inexact"},
		"a computed method":   {`const First = { ['run'](): void {} }; probe(First);`, "inexact"},
		"a setter":            {`const First = { set a(value: number) {} }; probe(First);`, "inexact"},
		"a proto field":       {`const First = { __proto__: null, a: 1 }; probe(First);`, "inexact"},
		"a spread of a value": {
			`declare const base: { z: number }; const First = { ...base, a: 1 }; probe(First);`, "inexact",
		},
		"a fresh literal spread holding a computed key": {`const First = { ...{ ['a']: 1 } }; probe(First);`, "inexact"},
		"a writable member":                             {`const X = { types: { a: 1 } }; probe(X.types);`, "inexact"},
		"a readonly member of an inexact const": {
			`const X: { readonly types: { a: number } } = { types: { a: 1 } }; probe(X.types);`, "inexact",
		},
		"a member holding a call": {
			`declare function make(): { a: number }; const X = { types: make() } as const; probe(X.types);`, "inexact",
		},
		"a member holding an inexact literal": {
			`const X = { types: { ['a']: 1 } } as const; probe(X.types);`, "inexact",
		},
		"an element access":        {`const X = { types: { a: 1 } } as const; probe(X['types']);`, "inexact"},
		"a const spreading itself": {`const Left = { ...Left, a: 1 }; probe(Left);`, "inexact"},
		"two consts spreading each other": {
			`const Left = { ...Right, a: 1 }; const Right = { ...Left, b: 2 }; probe(Left);`, "inexact",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runAdamic(test, exactConstProbe, exactConstProbeDeclaration+fixture.source),
				fixture.answer)
		})
	}
}

// TestExactConstFollowsImports: an import, a re-export and a namespace import are followed to the declaration
// in its own file and judged there, and a const exact in its own file stays so at every name for it.
func TestExactConstFollowsImports(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		files  map[string]string
		answer string
	}{
		"a named import": {map[string]string{
			"First.ts": `export const First = { a: 1 } as const;`,
			"Case.ts":  exactConstProbeDeclaration + "import { First } from './First.ts';\nprobe(First);",
		}, "exact"},
		"a re-export": {map[string]string{
			"First.ts":  `export const First = { a: 1 } as const;`,
			"Errors.ts": `export { First as Renamed } from './First.ts';`,
			"Case.ts":   exactConstProbeDeclaration + "import { Renamed } from './Errors.ts';\nprobe(Renamed);",
		}, "exact"},
		"a namespace import": {map[string]string{
			"First.ts": `export const First = { a: 1 };`,
			"Case.ts":  exactConstProbeDeclaration + "import * as Namespace from './First.ts';\nprobe(Namespace.First);",
		}, "exact"},
		"a member path through a namespace import": {map[string]string{
			"Schema.ts": `export const Schema = { types: { a: 1 } } as const;`,
			"Case.ts": exactConstProbeDeclaration +
				"import * as Namespace from './Schema.ts';\nprobe(Namespace.Schema.types);",
		}, "exact"},
		"an imported const spreading another file's": {map[string]string{
			"Inner.ts": `export const Inner = { a: 1 };`,
			"First.ts": "import { Inner } from './Inner.ts';\nexport const First = { ...Inner, b: 2 };",
			"Case.ts":  exactConstProbeDeclaration + "import { First } from './First.ts';\nprobe(First);",
		}, "exact"},
		"an imported let": {map[string]string{
			"First.ts": `export let First = { a: 1 };`,
			"Case.ts":  exactConstProbeDeclaration + "import { First } from './First.ts';\nprobe(First);",
		}, "inexact"},
		"an imported const with a computed key": {map[string]string{
			"First.ts": `export const First = { ['a']: 1 };`,
			"Case.ts":  exactConstProbeDeclaration + "import * as Namespace from './First.ts';\nprobe(Namespace.First);",
		}, "inexact"},
		"a writable member through a namespace import": {map[string]string{
			"Schema.ts": `export const Schema = { types: { a: 1 } };`,
			"Case.ts": exactConstProbeDeclaration +
				"import * as Namespace from './Schema.ts';\nprobe(Namespace.Schema.types);",
		}, "inexact"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.RunTypedFilesWithSetup(test, exactConstProbe, fixture.files, "Case.ts", writeAdamicSupport(test)),
				fixture.answer)
		})
	}
}
