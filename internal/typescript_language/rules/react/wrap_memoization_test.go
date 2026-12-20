package react

// Rows for hir.WrapPreservesMemoization (#7c2y6ad). The verdict on a bare value is meant to be the verdict the
// redundant-memo rule reads on the same value wrapped, so the rows hold the two together: every unwrap row whose memo
// unwraps into a declaration, unwrapped as the fixer writes it, and pairs measured through babel-plugin-react-compiler
// 1.0.0, each compiled wrapped and bare, whose comment says what upstream does.

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// constructionReactDeclarations is the `react` module the pairs and the construction rows import.
const constructionReactDeclarations = `declare module 'react' {
  export type ReactNode = unknown;
  export interface Context<T> { Provider: (properties: { value: T; children?: ReactNode }) => ReactNode }
  export function createContext<T>(value: T): Context<T>;
  export function useMemo<T>(compute: () => T, deps: unknown[]): T;
  export function useCallback<T extends (...args: any[]) => any>(callback: T, deps: unknown[]): T;
  export function useEffect(effect: () => void | (() => void), deps?: unknown[]): void;
}
`

// wrapPair is one value written wrapped and bare, and the verdict both ways.
type wrapPair struct {
	name    string
	wrapped string
	bare    string
	// binding is the `const` the memo initializes.
	binding string
	state   hir.UnwrapState
}

var wrapPairs = []wrapPair{
	{
		// Upstream: Identical.
		name: "a callback an effect and a handler read",
		wrapped: `import { useCallback, useEffect } from 'react';
declare function fetchItem(id: string): void;
export function Panel(properties: { id: string }) {
  const load = useCallback(() => {
    fetchItem(properties.id);
  }, [properties.id]);
  useEffect(() => {
    load();
  }, [load]);
  return <button onClick={load}>{properties.id}</button>;
}
`,
		bare:    panelSource,
		binding: "load",
		state:   hir.UnwrapIdentical,
	},
	{
		// Upstream: Identical.
		name: "an object an effect reads",
		wrapped: `import { useEffect, useMemo } from 'react';
declare function search(query: { id: string }): void;
export function Results(properties: { id: string }) {
  const query = useMemo(() => ({ id: properties.id }), [properties.id]);
  useEffect(() => {
    search(query);
  }, [query]);
  return <p>{properties.id}</p>;
}
`,
		bare:    resultsSource,
		binding: "query",
		state:   hir.UnwrapIdentical,
	},
	{
		// Upstream: Identical.
		name: "a context provider's value",
		wrapped: `import { createContext, useMemo, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { theme: string; children: ReactNode }) {
  const value = useMemo(() => ({ theme: properties.theme }), [properties.theme]);
  return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`,
		bare:    themeShellSource,
		binding: "value",
		state:   hir.UnwrapIdentical,
	},
	{
		// Upstream: Different; wrapped, the push after it lands outside the memo's scope, and bare, inside.
		name: "an object mutated after it is built",
		wrapped: `import { useEffect, useMemo } from 'react';
declare function search(query: { ids: string[] }): void;
export function Results(properties: { ids: string[]; extra: string }) {
  const query = useMemo(() => ({ ids: [...properties.ids] }), [properties.ids]);
  query.ids.push(properties.extra);
  useEffect(() => {
    search(query);
  }, [query]);
  return <p>{properties.extra}</p>;
}
`,
		bare:    mutatedResultsSource,
		binding: "query",
		state:   hir.UnwrapDifferent,
	},
	{
		// Upstream: Different; the memo's dependency `properties.item.name` becomes a check on `properties.item`.
		name: "a value built in one arm of a ternary",
		wrapped: `import { useEffect, useMemo } from 'react';
declare function track(label: { text: string } | null): void;
export function Badge(properties: { on: boolean; item: { name: string } }) {
  const label = useMemo(() => (properties.on ? { text: properties.item.name } : null), [properties.on, properties.item.name]);
  useEffect(() => {
    track(label);
  }, [label]);
  return <p>{properties.on}</p>;
}
`,
		bare: `import { useEffect } from 'react';
declare function track(label: { text: string } | null): void;
export function Badge(properties: { on: boolean; item: { name: string } }) {
  const label = (properties.on ? { text: properties.item.name } : null);
  useEffect(() => {
    track(label);
  }, [label]);
  return <p>{properties.on}</p>;
}
`,
		binding: "label",
		state:   hir.UnwrapDifferent,
	},
	{
		// Upstream: Different; the callback reads `properties.item.name` only in a branch, so wrapped, its dependency
		// makes the path a check of its own, and bare, the check is on `properties.item`. The second row whose
		// verdict the wrap's dependencies decide, beside the ternary: a callback, and a branch rather than an arm.
		name: "a callback reading a path only in a branch",
		wrapped: `import { useCallback, useEffect } from 'react';
declare function track(name: string): void;
export function Badge(properties: { on: boolean; item: { name: string } }) {
  const report = useCallback(() => {
    if (properties.on) {
      track(properties.item.name);
    }
  }, [properties.on, properties.item.name]);
  useEffect(() => {
    report();
  }, [report]);
  return <p>{properties.on}</p>;
}
`,
		bare: `import { useEffect } from 'react';
declare function track(name: string): void;
export function Badge(properties: { on: boolean; item: { name: string } }) {
  const report = () => {
    if (properties.on) {
      track(properties.item.name);
    }
  };
  useEffect(() => {
    report();
  }, [report]);
  return <p>{properties.on}</p>;
}
`,
		binding: "report",
		state:   hir.UnwrapDifferent,
	},
	{
		// Upstream: Identical. The value begins with a ternary's test, so the memo's start sits before the terminal
		// entering it.
		name: "a provider's value chosen by a ternary",
		wrapped: `import { createContext, useMemo, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { dark: boolean; theme: string; children: ReactNode }) {
  const value = useMemo(() => (properties.dark ? { theme: 'dark' } : { theme: properties.theme }), [properties.dark, properties.theme]);
  return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`,
		bare: `import { createContext, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { dark: boolean; theme: string; children: ReactNode }) {
  const value = (properties.dark ? { theme: 'dark' } : { theme: properties.theme });
  return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`,
		binding: "value",
		state:   hir.UnwrapIdentical,
	},
	{
		// Upstream: Identical. The value begins with a logical operand's block.
		name: "a provider's value with a fallback",
		wrapped: `import { createContext, useMemo, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { override?: { theme: string }; theme: string; children: ReactNode }) {
  const value = useMemo(() => properties.override ?? { theme: properties.theme }, [properties.override, properties.theme]);
  return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`,
		bare: `import { createContext, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { override?: { theme: string }; theme: string; children: ReactNode }) {
  const value = (properties.override ?? { theme: properties.theme });
  return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`,
		binding: "value",
		state:   hir.UnwrapIdentical,
	},
	{
		// Upstream: the wrapped function bails, its memo's dependency written after the memo (Immutability). The port
		// compiles it, as the design's validator-recall risk says it may, and reads the scopes changed both ways.
		name: "a dependency written after the value",
		wrapped: `import { useEffect, useMemo } from 'react';
declare function use(value: { items: string[] }): void;
export function Bag(properties: { a: string; b: string }) {
  const items: string[] = [];
  items.push(properties.a);
  const value = useMemo(() => ({ items }), [items]);
  items.push(properties.b);
  useEffect(() => {
    use(value);
  }, [value]);
  return <p>{properties.a}</p>;
}
`,
		bare: `import { useEffect } from 'react';
declare function use(value: { items: string[] }): void;
export function Bag(properties: { a: string; b: string }) {
  const items: string[] = [];
  items.push(properties.a);
  const value = { items };
  items.push(properties.b);
  useEffect(() => {
    use(value);
  }, [value]);
  return <p>{properties.a}</p>;
}
`,
		binding: "value",
		state:   hir.UnwrapDifferent,
	},
	{
		// Upstream: Identical. The port reads Undecided both ways: the value is the receiver of `.map`.
		name: "an array the JSX maps",
		wrapped: `import { useEffect, useMemo } from 'react';
declare function track(rows: string[]): void;
export function List(properties: { items: string[] }) {
  const rows = useMemo(() => [...properties.items], [properties.items]);
  useEffect(() => {
    track(rows);
  }, [rows]);
  return <ul>{rows.map((row) => <li key={row}>{row}</li>)}</ul>;
}
`,
		bare:    listSource,
		binding: "rows",
		state:   hir.UnwrapUndecided,
	},
}

func TestWrapVerdictsAgreeWithTheUnwrapOfTheSameMemo(test *testing.T) {
	test.Parallel()
	for _, pair := range wrapPairs {
		test.Run(pair.name, func(test *testing.T) {
			test.Parallel()
			unwrap := unwrapOfFile(test, pair.wrapped, pair.binding)
			if unwrap.State != pair.state {
				test.Errorf("unwrapping the memo reads %s (%s), want %s", unwrap.State, unwrap.Reason, pair.state)
			}
			wrap := wrapOfFile(test, pair.bare, pair.binding)
			if wrap.State != pair.state {
				test.Errorf("wrapping the bare value reads %s (%s), want %s", wrap.State, wrap.Reason, pair.state)
			}
		})
	}
}

// TestWrapVerdictsMatchEveryUnwrapRow asks the wrap verdict of every unwrap row whose memo initializes a `const` and
// has a plain unwrap, on the row unwrapped as the redundant-memo fixer writes it: the verdict must be the row's own.
func TestWrapVerdictsMatchEveryUnwrapRow(test *testing.T) {
	test.Parallel()
	asked := 0
	for _, row := range unwrapRows {
		var bare string
		var binding string
		harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
			bare, binding = unwrappedAsTheFixerWrites(sourceFile, memoCallIn(functionNamed(sourceFile, row.function)))
		})
		rule_testing.RunTypedFiles(test, harness, map[string]string{
			"react.d.ts":       preserveManualMemoizationReactDeclarations,
			"next.config.ts":   compilerOn,
			compilationRowFile: unwrapRowPrelude + "\n" + row.source,
		}, compilationRowFile)
		if binding == "" {
			continue
		}
		asked++
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			var verdict hir.UnwrapVerdict
			harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
				declaration := declarationNamed(functionNamed(sourceFile, row.function), binding)
				verdict = wrapOfDeclaration(ruleContext, declaration)
			})
			rule_testing.RunTypedFiles(test, harness, map[string]string{
				"react.d.ts":       preserveManualMemoizationReactDeclarations,
				"next.config.ts":   compilerOn,
				compilationRowFile: bare,
			}, compilationRowFile)
			if verdict.State != row.state {
				test.Errorf("wrapping the unwrapped value reads %s (%s), want the unwrap's %s", verdict.State,
					verdict.Reason, row.state)
			}
		})
	}
	// 23 of the 27 rows unwrap into a `const`: one returns its memo, and three have a block-bodied factory with no
	// plain unwrap.
	if asked != 23 {
		test.Errorf("asked %d rows, want the 23 whose memo unwraps into a const", asked)
	}
}

// unwrapOfFile is the unwrap verdict on the memo initializing binding in source, under a next.config turning the
// compiler on.
func unwrapOfFile(test *testing.T, source string, binding string) hir.UnwrapVerdict {
	test.Helper()
	var verdict hir.UnwrapVerdict
	asked := false
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		call := memoCallIn(declarationNamed(sourceFile, binding))
		if call == nil {
			test.Fatalf("no memo initializes %s", binding)
		}
		verdict = hir.UnwrapPreservesMemoization(ruleContext, hir.Compilation(ruleContext, ruleContext.Program, call),
			call)
		asked = true
	})
	rule_testing.RunTypedFiles(test, harness, map[string]string{
		"react.d.ts":       constructionReactDeclarations,
		"next.config.ts":   compilerOn,
		compilationRowFile: source,
	}, compilationRowFile)
	if !asked {
		test.Fatal("the harness never asked for a verdict, so this row would prove nothing")
	}
	return verdict
}

// wrapOfFile is the wrap verdict on the `const` binding in source, under a next.config turning the compiler on.
func wrapOfFile(test *testing.T, source string, binding string) hir.UnwrapVerdict {
	test.Helper()
	var verdict hir.UnwrapVerdict
	asked := false
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		declaration := declarationNamed(sourceFile, binding)
		if declaration == nil {
			test.Fatalf("nothing declares %s", binding)
		}
		verdict = wrapOfDeclaration(ruleContext, declaration)
		asked = true
	})
	rule_testing.RunTypedFiles(test, harness, map[string]string{
		"react.d.ts":       constructionReactDeclarations,
		"next.config.ts":   compilerOn,
		compilationRowFile: source,
	}, compilationRowFile)
	if !asked {
		test.Fatal("the harness never asked for a verdict, so this row would prove nothing")
	}
	return verdict
}

// wrapOfDeclaration is the wrap verdict the construction findings read, with the dependencies they name.
func wrapOfDeclaration(ruleContext rule.Context, declaration *ast.Node) hir.UnwrapVerdict {
	compilation := hir.Compilation(ruleContext, ruleContext.Program, declaration)
	var dependencies []hir.WrapDependency
	if compilation.State == hir.CompilationCompiled {
		variable := declaration.AsVariableDeclaration()
		dependencies = memoDependenciesOf(ruleContext, variable.Initializer, compilation.Root, variable.Name().Text())
	}
	return hir.WrapPreservesMemoization(ruleContext, compilation, declaration, dependencies)
}

// declarationNamed is the first variable declaration under node binding name.
func declarationNamed(node *ast.Node, name string) *ast.Node {
	var found *ast.Node
	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if found != nil {
			return
		}
		if node.Kind == ast.KindVariableDeclaration && node.Name().Kind == ast.KindIdentifier &&
			node.Name().Text() == name {
			found = node
			return
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return found != nil
		})
	}
	visit(node)
	return found
}

// unwrappedAsTheFixerWrites is sourceFile with call unwrapped as the design's fixer writes it (`useCallback(fn,
// deps)` as `fn`, `useMemo(() => value, deps)` or a factory holding one `return value` as `(value)`), and the
// binding call initializes, or an empty binding when call initializes no plain `const` binding or has no such unwrap.
func unwrappedAsTheFixerWrites(sourceFile *ast.Node, call *ast.Node) (string, string) {
	if call == nil {
		return "", ""
	}
	file := sourceFile.AsSourceFile()
	declaration := call.Parent
	for declaration != nil && declaration.Kind == ast.KindParenthesizedExpression {
		declaration = declaration.Parent
	}
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration ||
		declaration.Name().Kind != ast.KindIdentifier {
		return "", ""
	}
	text := func(node *ast.Node) string {
		textRange := rule.TokenRange(file, node)
		return file.Text()[textRange.Pos():textRange.End()]
	}
	first := call.AsCallExpression().Arguments.Nodes[0]
	replacement := text(first)
	if unwrapShapeIsMemo(call) {
		body := ast.SkipParentheses(first).Body()
		value := body
		if body.Kind == ast.KindBlock {
			statements := body.AsBlock().Statements.Nodes
			if len(statements) != 1 || statements[0].Kind != ast.KindReturnStatement ||
				statements[0].AsReturnStatement().Expression == nil {
				return "", ""
			}
			value = statements[0].AsReturnStatement().Expression
		}
		replacement = "(" + text(value) + ")"
	}
	callRange := rule.TokenRange(file, call)
	return file.Text()[:callRange.Pos()] + replacement + file.Text()[callRange.End():], declaration.Name().Text()
}

// unwrapShapeIsMemo reports whether call is a useMemo rather than a useCallback.
func unwrapShapeIsMemo(call *ast.Node) bool {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if callee.Kind == ast.KindPropertyAccessExpression {
		return callee.AsPropertyAccessExpression().Name().Text() == "useMemo"
	}
	return callee.Text() == "useMemo"
}
