package adamic

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// ambientProject is files as a project of plain TypeScript and JavaScript, options added to its compiler options.
func ambientProject(files map[string]string, options string) map[string]string {
	project := maps.Clone(files)
	project["Jsx.d.ts"] = "declare namespace JSX { interface Element {} }"
	project["tsconfig.json"] = `{ "compilerOptions": { "strict": true, "noEmit": true, "module": "esnext", ` +
		`"moduleResolution": "bundler", "target": "es2024", "lib": ["es2024"], "types": [], "allowJs": true, ` +
		`"checkJs": true, "allowImportingTsExtensions": true, "jsx": "preserve"` + options +
		` }, "include": ["**/*"] }`
	return project
}

// ambientEveryNameResolved is the rule with every name of the program resolved afresh for each file it judges: the
// plain way to ask, whose cost is the square of the files and whose answer the rule's own has to match.
func ambientEveryNameResolved() rule.Rule[rule.NoOptions] {
	plain := NoAmbientDeclarations
	plain.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		canonical := func(symbol *ast.Symbol) *ast.Symbol {
			if symbol == nil {
				return nil
			}
			resolved := symbol
			if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
				resolved = ruleContext.TypeChecker.GetAliasedSymbol(symbol)
			}
			if resolved != nil && resolved.ExportSymbol() != nil {
				return resolved.ExportSymbol()
			}
			return resolved
		}
		uses := map[*ast.Symbol]bool{}
		var walk func(*ast.Node) bool
		walk = func(node *ast.Node) bool {
			if (ast.IsTypeNode(node) &&
				(node.Kind != ast.KindExpressionWithTypeArguments || ast.IsPartOfTypeNode(node))) ||
				node.Kind == ast.KindInterfaceDeclaration ||
				node.Kind == ast.KindTypeAliasDeclaration ||
				node.Kind == ast.KindTypeParameter ||
				ast.GetCombinedModifierFlags(node)&ast.ModifierFlagsAmbient != 0 {
				return false
			}
			typeChecker := ruleContext.TypeChecker
			if node.Kind == ast.KindIdentifier &&
				!ast.IsDeclarationNameOrImportPropertyName(node) &&
				ast.IsInExpressionContext(node) {
				uses[canonical(typeChecker.GetSymbolAtLocation(node))] = true
			}
			if node.Kind == ast.KindImportSpecifier && !node.AsImportSpecifier().IsTypeOnly &&
				!node.Parent.Parent.AsImportClause().IsTypeOnly() {
				uses[canonical(typeChecker.GetSymbolAtLocation(node.Name()))] = true
			}
			if node.Kind == ast.KindImportClause && !node.AsImportClause().IsTypeOnly() && node.Name() != nil {
				uses[canonical(typeChecker.GetSymbolAtLocation(node.Name()))] = true
			}
			if node.Kind == ast.KindExportSpecifier && !node.AsExportSpecifier().IsTypeOnly &&
				!node.Parent.Parent.AsExportDeclaration().IsTypeOnly {
				uses[canonical(typeChecker.GetExportSpecifierLocalTargetSymbol(node))] = true
			}
			if node.Kind == ast.KindShorthandPropertyAssignment {
				uses[canonical(typeChecker.GetShorthandAssignmentValueSymbol(node))] = true
			}
			node.ForEachChild(walk)
			return false
		}
		isWalked := false
		listeners := NoAmbientDeclarations.Run(ruleContext, options)
		for _, kind := range []ast.Kind{
			ast.KindVariableDeclaration, ast.KindFunctionDeclaration, ast.KindClassDeclaration,
		} {
			if listeners[kind] == nil {
				continue
			}
			listeners[kind] = func(node *ast.Node) {
				if ast.GetCombinedModifierFlags(node)&ast.ModifierFlagsAmbient == 0 || node.Name() == nil {
					return
				}
				if !isWalked {
					isWalked = true
					for _, file := range ruleContext.Program.SourceFiles() {
						if !file.IsDeclarationFile {
							walk(file.AsNode())
						}
					}
				}
				symbol := canonical(ruleContext.TypeChecker.GetSymbolAtLocation(node.Name()))
				if symbol != nil && uses[symbol] {
					ruleContext.ReportNode(node.Name(), rule.Message{
						Id: "ambientDeclaration",
						Description: ambientDeclarationText.Render(
							map[string]string{"declaration": node.Name().Text()},
						),
					})
				}
			}
		}
		return listeners
	}
	return plain
}

// ambientFindings is what subject says of each TypeScript source file of files, in order, by file, place and words.
func ambientFindings(test *testing.T, subject rule.Rule[rule.NoOptions], files map[string]string) []string {
	test.Helper()
	findings := []string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasSuffix(name, ".ts") && !strings.HasSuffix(name, ".tsx") || strings.HasSuffix(name, ".d.ts") {
			continue
		}
		for _, finding := range rule_testing.RunTypedFiles(test, subject, files, name).Diagnostics {
			findings = append(findings, fmt.Sprintf("%s:%d:%d %s", name, finding.Range.Pos(), finding.Range.End(),
				finding.Message.Description))
		}
	}
	return findings
}

// expectAmbientFindingsUnchanged compares the rule's findings one by one with those of every name resolved, each in a
// program of its own, so neither reads what the other left in a checker.
func expectAmbientFindingsUnchanged(test *testing.T, files map[string]string) []string {
	test.Helper()
	findings := ambientFindings(test, NoAmbientDeclarations, files)
	apart := maps.Clone(files)
	apart["Apart.ts"] = "export {};"
	if plain := ambientFindings(test, ambientEveryNameResolved(), apart); !slices.Equal(findings, plain) {
		test.Errorf("reports\n%s\nand with every name of the program resolved\n%s\nin\n%s",
			strings.Join(findings, "\n"), strings.Join(plain, "\n"), ambientWritten(files))
	}
	return findings
}

func ambientWritten(files map[string]string) string {
	text := &strings.Builder{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(text, "== %s\n%s\n", name, files[name])
	}
	return text.String()
}

// A declaration is read under its own name, under each one an alias gives it, and under that of a declaration the
// checker merges it with. Each row is one way there: used reads
// the declaration at runtime at the end of it, and unused goes the same way and reads it in a type alone, or reads
// something beside it. The declaration `a` of Case.ts is reported for the first and not for the second.
func TestNoAmbientDeclarationsFollowsADeclarationUnderEachName(test *testing.T) {
	test.Parallel()
	const commonJavaScript = `, "module": "commonjs"`
	const nodeNext = `, "module": "nodenext", "moduleResolution": "nodenext"`
	const exported = "export declare const a: number;"
	const whole = "declare const a: { y: number }; export = a;"
	for _, row := range []struct {
		name    string
		source  string
		others  map[string]string
		options string
		// reader is Reader.ts unless it says otherwise.
		reader string
		used   string
		unused string
		// quiet is a use the rule doesn't count.
		quiet bool
	}{
		{
			name: "import under another name", source: exported,
			used:   "import { a as b } from './Case'; b.toFixed();",
			unused: "import type { a as b } from './Case'; export type T = typeof b;",
		},
		{
			name:   "import of a name written as a string",
			source: "declare const a: number; export type { a as 'b c' };",
			used:   "import { 'b c' as d } from './Case'; d.toFixed();",
			unused: "import type { 'b c' as d } from './Case'; export type T = typeof d;",
		},
		{
			name: "export under the empty name", source: "declare const a: number; export type { a as '' };",
			used:   "import { '' as d } from './Case'; d.toFixed();",
			unused: "import type { '' as d } from './Case'; export type T = typeof d;",
		},
		{
			name: "export under another name", source: "declare const a: number; export type { a as b };",
			used:   "import { b } from './Case'; b.toFixed();",
			unused: "import type { b } from './Case'; export type T = typeof b;",
		},
		{
			name: "export from under another name", source: exported,
			others: map[string]string{"Middle.ts": "export type { a as b } from './Case';"},
			used:   "import { b } from './Middle'; b.toFixed();",
			unused: "import type { b } from './Middle'; export type T = typeof b;",
		},
		{
			name: "through two files, each renaming it", source: exported,
			others: map[string]string{
				"Middle.ts": "import type { a as b } from './Case'; export type { b as c };",
				"Next.ts":   "export type { c as d } from './Middle';",
			},
			used:   "import { d as e } from './Next'; e.toFixed();",
			unused: "import type { d as e } from './Next'; export type T = typeof e;",
		},
		{
			name: "export default, imported", source: "declare const a: number; export default a;",
			used:   "import b from './Case'; b.toFixed();",
			unused: "import type b from './Case'; export type T = typeof b;",
		},
		{
			name: "export default, imported and read no further", source: "declare const a: number; export default a;",
			used: "import b from './Case';", unused: "import type b from './Case';",
		},
		{
			name: "export default, imported as default", source: "declare const a: number; export default a;",
			used:   "import { default as b } from './Case'; b.toFixed();",
			unused: "import { type default as b } from './Case'; export type T = typeof b;",
		},
		{
			name:   "export default of a namespace's member, by a declaration file",
			source: "export namespace N { export declare const a: number; }",
			others: map[string]string{"Middle.d.ts": "import { N } from './Case'; export default N.a;"},
			used:   "import b from './Middle'; b.toFixed();",
			unused: "import type b from './Middle'; export type T = typeof b;",
		},
		{
			name: "export default, through import()", source: "declare const a: number; export default a;",
			used:   "export const read = import('./Case').then((space) => space.default);",
			unused: "export const read = import('./Case').then((space) => space);",
		},
		{
			name: "export default from under another name", source: "declare const a: number; export default a;",
			others: map[string]string{"Middle.ts": "export type { default as b } from './Case';"},
			used:   "import { b } from './Middle'; b.toFixed();",
			unused: "import type { b } from './Middle'; export type T = typeof b;",
		},
		{
			name: "export star", source: exported,
			others: map[string]string{"Middle.ts": "export * from './Case';"},
			used:   "import { a } from './Middle'; a.toFixed();",
			unused: "import type { a } from './Middle'; export type T = typeof a;",
		},
		{
			name: "export star as a name", source: exported,
			others: map[string]string{"Middle.ts": "export * as space from './Case';"},
			used:   "import { space } from './Middle'; space.a.toFixed();",
			unused: "import { space } from './Middle'; export const held = space;",
		},
		{
			name: "import star", source: exported,
			used:   "import * as space from './Case'; space.a.toFixed();",
			unused: "import * as space from './Case'; export const held = space;",
		},
		{
			name: "import star, by a string", source: exported,
			used:   "import * as space from './Case'; space['a'].toFixed();",
			unused: "import * as space from './Case'; export type T = (typeof space)['a'];", quiet: true,
		},
		{
			name: "import require", source: exported, options: commonJavaScript,
			used:   "import space = require('./Case'); space.a.toFixed();",
			unused: "import space = require('./Case'); export type T = typeof space.a;",
		},
		{
			name: "import() passed on", source: exported,
			others: map[string]string{"Middle.ts": "export const held = { inner: import('./Case') };"},
			used:   "import { held } from './Middle'; export const read = held.inner.then((space) => space.a);",
			unused: "import { held } from './Middle'; export const read = held.inner.then((space) => space);",
		},
		{
			name: "import() taken apart", source: exported,
			used:   "const { a: b } = await import('./Case'); b.toFixed();",
			unused: "const { ...b } = await import('./Case'); export const held = b;", quiet: true,
		},
		{
			name: "a script's, by name alone", source: "declare const a: number;",
			used: "a.toFixed();", unused: "type T = typeof a;",
		},
		{
			name:   "a script's, through globalThis",
			source: "declare var a: number;",
			used:   "globalThis.a.toFixed();", unused: "type T = typeof globalThis.a;",
		},
		{
			name: "a script's, published under another name", source: "declare const a: number;",
			others: map[string]string{"Middle.ts": "export type { a as b };"},
			used:   "import { b } from './Middle'; b.toFixed();",
			unused: "import type { b } from './Middle'; export type T = typeof b;",
		},
		{
			name:   "a namespace's member under another name",
			source: "export namespace N { export declare function a(): number; }",
			used:   "import { N } from './Case'; import b = N.a; b();",
			unused: "import { N } from './Case'; import b = N.a; export type T = typeof b;",
		},
		{
			name:   "a declaration merged with a namespace, under another name",
			source: "export declare function a(): number; export declare namespace a { const y: number; }",
			used:   "import type { a } from './Case'; import b = a; b.y;",
			unused: "import type { a } from './Case'; import b = a; export type T = typeof b.y;",
		},
		{
			name: "a module augmentation merged with it", source: "export declare class a { y: number }",
			others: map[string]string{
				"Middle.ts": "export {}; declare module './Case' { interface a { z: number } }",
			},
			used:   "import * as space from './Case'; new space.a().z;",
			unused: "import type { a } from './Case'; export const read = (value: a) => value.z;",
		},
		{
			name: "an alias a declaration file gives", source: exported,
			others: map[string]string{"Middle.d.ts": "export { a as b } from './Case';"},
			used:   "import { b } from './Middle'; b.toFixed();",
			unused: "import type { b } from './Middle'; export type T = typeof b;",
		},
		{
			name: "export equals, imported by default", source: whole, options: commonJavaScript,
			used:   "import b from './Case'; b.y;",
			unused: "import type b from './Case'; export type T = typeof b;",
		},
		{
			name: "export equals, imported by star", source: whole, options: commonJavaScript,
			used:   "import * as b from './Case'; b;",
			unused: "import * as b from './Case'; export type T = typeof b;",
		},
		{
			// A star import of a function stands for a copy the checker makes, so only the default reads it.
			name: "export equals, imported by star as default", options: commonJavaScript,
			source: "declare function a(): number; export = a;",
			used:   "import * as space from './Case'; space.default;",
			unused: "import * as space from './Case'; space;",
		},
		{
			name: "export equals, imported by require", source: whole, options: commonJavaScript,
			used:   "import b = require('./Case'); b.y;",
			unused: "import b = require('./Case'); export type T = typeof b.y;",
		},
		{
			name: "export equals, exported by star as a name", source: whole, options: commonJavaScript,
			others: map[string]string{"Middle.ts": "export * as b from './Case';"},
			used:   "import { b } from './Middle'; b;",
			unused: "import type { b } from './Middle'; export type T = typeof b;",
		},
		{
			name: "export as namespace", source: exported, options: commonJavaScript,
			others: map[string]string{
				"Middle.d.ts": "import { a } from './Case'; export = a; export as namespace b;",
			},
			used: "b.toFixed();", unused: "type T = typeof b;",
		},
		{
			name: "export as module.exports", source: "declare const a: number; export type { a as 'module.exports' };",
			others:  map[string]string{"package.json": `{ "type": "module" }`},
			options: nodeNext, reader: "Reader.cts",
			used:   "import b = require('./Case.js'); b.toFixed();",
			unused: "import b = require('./Case.js'); export type T = typeof b;",
		},
		{
			name: "require of an export equals", source: whole, options: commonJavaScript, reader: "Reader.js",
			used:   "const b = require('./Case'); b.y;",
			unused: "const b = require('./Case'); /** @type {typeof b} */ let c;",
		},
		{
			name: "require taken apart", source: exported, options: commonJavaScript, reader: "Reader.js",
			used:   "const { a: b } = require('./Case'); b.toFixed();",
			unused: "const { a: b } = require('./Case'); /** @type {typeof b} */ let c;",
		},
		{
			name: "a script's, set on exports", source: "declare const a: number;", options: commonJavaScript,
			others: map[string]string{"Middle.ts": "import type { b } from './Reader'; export type T = typeof b;"},
			reader: "Reader.js", used: "exports.b = a;", unused: "exports.b = 1; /** @type {typeof a} */ let c;",
		},
		// The checker finds no value where JavaScript reads a member exported as a type, and follows the alias to it.
		{
			name: "set on exports, a member exported as a type", options: commonJavaScript,
			source: "declare const a: number; export type { a as b };",
			others: map[string]string{
				"Middle.js": "const space = require('./Case'); exports.c = space.b;",
			},
			used:   "import { c } from './Middle'; c.toFixed();",
			unused: "import type { c } from './Middle'; export type T = typeof c;",
		},
		{
			name: "set as module.exports, a member exported as a type", options: commonJavaScript,
			source: "declare const a: number; export type { a as b };",
			others: map[string]string{
				"Middle.js": "const space = require('./Case'); module.exports = space.b;",
			},
			used:   "import c = require('./Middle'); c.toFixed();",
			unused: "import c = require('./Middle'); export type T = typeof c;",
		},
		{
			name:   "an augmentation of a function exported under its name",
			source: "export {}; declare module './Middle' { export declare function a(value: string): void; }",
			reader: "Middle.ts",
			used:   "function q(): void {} export type { q as a }; q();",
			unused: "function q(): void {} export type { q as a }; export type T = typeof q;",
		},
		{
			name:    "a global declaration over an export as namespace of its name",
			source:  "export {}; declare global { export declare function a(value: string): void; }",
			options: commonJavaScript,
			others: map[string]string{
				"Middle.d.ts": "declare function q(): void; export = q; export as namespace a;",
			},
			used:   "import b = require('./Middle'); b();",
			unused: "import b = require('./Middle'); export type T = typeof b;",
		},
		{
			name: "new.target", source: "export declare class a { y: number } export function a() { TARGET }",
			used: "new.target;", unused: "1;",
		},
		{
			name:   "new.target of a constructor",
			source: "export declare function a(): void; export class a { constructor() { TARGET } }",
			used:   "new.target;", unused: "1;",
		},
		{
			name: "a JSX tag", source: "export declare function a(): JSX.Element;", reader: "Reader.tsx",
			used:   "import * as space from './Case'; export const read = <space.a />;",
			unused: "import * as space from './Case'; export const read = <div {...space} />;",
		},
		{
			name:   "a JSX tag of an index signature",
			source: "interface a extends Record<string, unknown> {} declare const a: number;",
			others: map[string]string{"Tags.d.ts": "declare namespace JSX { type IntrinsicElements = a; }"},
			reader: "Reader.tsx", used: "export const read = <div />;", unused: "export const read = 1;",
		},
		{
			name:   "a default export merged with one of another name",
			source: "declare export default class a {} export default function b() {} TARGET",
			used:   "b;", unused: "1;",
		},
		{
			name:   "merged with an import of its name",
			source: "import type { q as a } from './Middle'; declare const a: number; export type { a as c };",
			others: map[string]string{"Middle.ts": "export const q = 1;"},
			used:   "import { q } from './Middle'; q.toFixed();", unused: "export const read = 1;",
		},
	} {
		for _, way := range []struct {
			name     string
			reads    string
			reported bool
		}{{"used", row.used, !row.quiet}, {"unused", row.unused, false}} {
			test.Run(row.name+"/"+way.name, func(test *testing.T) {
				test.Parallel()
				reader := row.reader
				if reader == "" {
					reader = "Reader.ts"
				}
				files := map[string]string{"Case.ts": strings.Replace(row.source, "TARGET", way.reads, 1)}
				maps.Copy(files, row.others)
				if files["Case.ts"] == row.source {
					files[reader] = way.reads
				}
				findings := expectAmbientFindingsUnchanged(test, ambientProject(files, row.options))
				ofCase := slices.ContainsFunc(findings, func(finding string) bool {
					return strings.HasPrefix(finding, "Case.ts:") && strings.Contains(finding, "The declaration a ")
				})
				if ofCase != way.reported {
					test.Errorf("reports the declaration: %v, want %v, of all\n%s", ofCase, way.reported,
						strings.Join(findings, "\n"))
				}
			})
		}
	}
}

// ambientReadingsProbe is a Program that counts how often the rule asked for every file, which is once for each time
// it resolves the program's names.
type ambientReadingsProbe struct {
	rule.Program

	readings *int
}

func (probe ambientReadingsProbe) SourceFiles() []*ast.SourceFile {
	*probe.readings++
	return probe.Program.SourceFiles()
}

// A checker resolves the program's names once, however many of its files publish a `declare`, and each of those files
// is judged by its own. Two programs judged by turns in one process are read again at every turn, since one program's
// answer is kept at a time, and their findings hold.
//
// Not parallel: a test judging another program between its asks would take the place of the answer it counts.
func TestNoAmbientDeclarationsResolvesTheProgramOnceForEveryFile(test *testing.T) {
	// Each project reads One's declaration and Three's at runtime, and Two's in a type.
	project := func(mark string) map[string]string {
		return ambientProject(map[string]string{
			"One.ts":   "export declare const one: number;",
			"Two.ts":   "export declare const two: number;",
			"Three.ts": "export declare const three: number;",
			"Reader.ts": "import { one } from './One'; import type { two } from './Two'; " +
				"import { three } from './Three'; export type T = typeof two; " +
				"export const " + mark + " = [one, three];",
		}, "")
	}
	readings := 0
	// judge is the names the rule reports in the file called name, on the checker ruleContext has.
	judge := func(ruleContext rule.Context, name string) []string {
		file := ruleContext.SourceFile
		for _, other := range ruleContext.Program.SourceFiles() {
			if strings.HasSuffix(other.FileName().AsString(), "/"+name) {
				file = other
			}
		}
		ruleContext.SourceFile = file
		ruleContext.Program = ambientReadingsProbe{Program: ruleContext.Program, readings: &readings}
		var reported []string
		ruleContext.Report = func(finding rule.Diagnostic) {
			reported = append(reported, file.Text()[finding.Range.Pos():finding.Range.End()])
		}
		listeners := NoAmbientDeclarations.Run(ruleContext, rule.Given[rule.NoOptions]{})
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if listener := listeners[node.Kind]; listener != nil {
				listener(node)
			}
			return node.ForEachChild(visit)
		}
		file.AsNode().ForEachChild(visit)
		return reported
	}
	expected := map[string][]string{"One.ts": {"one"}, "Two.ts": nil, "Three.ts": {"three"}}
	names := []string{"One.ts", "Two.ts", "Three.ts"}
	// within runs ask while the project's program and checker are held.
	within := func(files map[string]string, ask func(ruleContext rule.Context)) {
		holder := NoAmbientDeclarations
		holder.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			ask(ruleContext)
			return nil
		}
		rule_testing.RunTypedFiles(test, holder, files, "One.ts")
	}
	expect := func(ruleContext rule.Context, name string) {
		test.Helper()
		if reported := judge(ruleContext, name); !slices.Equal(reported, expected[name]) {
			test.Errorf("%s reports %q, want %q", name, reported, expected[name])
		}
	}
	turns := 0
	within(project("first"), func(first rule.Context) {
		for _, name := range names {
			expect(first, name)
		}
		if readings != 1 {
			test.Errorf("three files of one program had its names resolved %d times, want 1", readings)
		}
		within(project("second"), func(second rule.Context) {
			readings = 0
			for _, name := range names {
				expect(second, name)
				expect(first, name)
				turns += 2
			}
		})
	})
	if turns != 6 || readings != turns {
		test.Errorf("two programs by turns had their names resolved %d times over %d turns, want 6 and 6",
			readings, turns)
	}
}
