package import_closure_test

import (
	"crypto/sha256"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/import_closure"
)

// closureConfiguration resolves modules as a bundler does, reads JSON modules, and gives a TSX file a JSX runtime the
// program itself holds.
const closureConfiguration = `{
	"compilerOptions": {
		"strict": true, "target": "ES2022", "lib": ["ES2022"], "module": "ESNext", "moduleResolution": "bundler",
		"resolveJsonModule": true, "allowJs": true, "jsx": "react-jsx", "jsxImportSource": "@local", "types": [],
		"noEmit": true, "paths": { "@local/*": ["./local/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx", "**/*.js"],
	"exclude": ["outside/**", "node_modules/**"]
}`

// closureProbe is the names, from the project root, of the files the closure of roots holds, sorted, and its
// fingerprint, read through a rule's view of the program run on the first root.
func closureProbe(test *testing.T, files map[string]string, roots ...string) ([]string, [sha256.Size]byte) {
	test.Helper()
	return closureProbeUnder(test, "", files, roots...)
}

// closureProbeUnder is closureProbe with the project written into folder below the fixture's directory, or into the
// directory itself where it is empty.
func closureProbeUnder(
	test *testing.T,
	folder string,
	files map[string]string,
	roots ...string,
) ([]string, [sha256.Size]byte) {
	test.Helper()
	written := map[string]string{"tsconfig.json": closureConfiguration}
	maps.Copy(written, files)
	var names []string
	var fingerprint [sha256.Size]byte
	probe := rule.Rule[rule.NoOptions]{
		Name:         "probe/import-closure",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			var rootFiles []*ast.SourceFile
			for _, root := range roots {
				file := ruleContext.Program.GetSourceFile(
					tspath.CombinePaths(rule.ProjectRoot(ruleContext.Program), root))
				if file == nil {
					test.Fatalf("the program holds no %s to start from", root)
				}
				rootFiles = append(rootFiles, file)
			}
			for _, file := range ruleContext.Program.SourceFiles() {
				if slices.ContainsFunc(rootFiles, func(root *ast.SourceFile) bool {
					return import_closure.Reaches(ruleContext.Program, root, file)
				}) {
					names = append(names, rule.FingerprintPath(ruleContext.Program, file.FileName().AsString()))
				}
			}
			fingerprint = import_closure.Fingerprint(ruleContext.Program, rootFiles)
			return nil
		},
	}
	if folder == "" {
		rule_testing.RunTypedFiles(test, probe, written, roots[0])
	} else {
		rule_testing.RunTypedFilesUnderFolder(test, probe, folder, written, roots[0], rule.Given[rule.NoOptions]{})
	}
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no closure was read")
	}
	slices.Sort(names)
	return names, fingerprint
}

// Every kind of import that can carry a type into the file writing it is followed: the file it names is in the
// closure, and an edit to that file alone moves the fingerprint, while an edit to a file nothing imports holds it. The
// two programs a row compares sit in different directories, so a fingerprint naming where the tree sits fails too.
func TestTheClosureFollowsEveryKindOfImport(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		root   string
		source string
		// others is any file between the root and the one edited.
		others map[string]string
		edited string
		before string
		after  string
	}{
		"a type-only import": {
			root: "Root.ts", source: "import type { A } from './Leaf';\nexport type B = A;\n",
			edited: "Leaf.ts", before: "export type A = 1;\n", after: "export type A = 2;\n",
		},
		"a re-export through a barrel": {
			root: "Root.ts", source: "export * from './Barrel';\n",
			others: map[string]string{"Barrel.ts": "export type { A } from './Leaf';\n"},
			edited: "Leaf.ts", before: "export type A = 1;\n", after: "export type A = 2;\n",
		},
		"a type's import()": {
			root: "Root.ts", source: "export type B = import('./Leaf').A;\n",
			edited: "Leaf.ts", before: "export type A = 1;\n", after: "export type A = 2;\n",
		},
		"a dynamic import": {
			root: "Root.ts", source: "export const load = () => import('./Leaf');\n",
			edited: "Leaf.ts", before: "export const a = 1;\n", after: "export const a = 2;\n",
		},
		"a JSON module": {
			root: "Root.ts", source: "import data from './Data.json';\nexport const a = data;\n",
			edited: "Data.json", before: "{ \"a\": 1 }\n", after: "{ \"b\": 1 }\n",
		},
		"an installed declaration file, and what it imports": {
			root: "Root.ts", source: "import type { A } from 'installed';\nexport type B = A;\n",
			others: map[string]string{
				"node_modules/installed/package.json": `{ "name": "installed", "types": "index.d.ts" }`,
				"node_modules/installed/index.d.ts":   "export { A } from './leaf';\n",
			},
			edited: "node_modules/installed/leaf.d.ts", before: "export type A = 1;\n", after: "export type A = 2;\n",
		},
		"a file the tsconfig doesn't name, and what it imports": {
			root: "Root.ts", source: "export * from './outside/Middle';\n",
			others: map[string]string{"outside/Middle.ts": "export type { A } from '../Leaf';\n"},
			edited: "Leaf.ts", before: "export type A = 1;\n", after: "export type A = 2;\n",
		},
		"a JavaScript file's require": {
			root: "Root.js", source: "const leaf = require('./Leaf');\nmodule.exports = { a: leaf.a };\n",
			edited: "Leaf.js", before: "exports.a = 1;\n", after: "exports.a = 'one';\n",
		},
		"the JSX runtime a TSX file never writes": {
			root: "Root.tsx", source: "export const element = <thing />;\n",
			edited: "local/jsx-runtime.ts",
			before: "export namespace JSX {\n  export interface Element { a: 1 }\n" +
				"  export interface IntrinsicElements { thing: object }\n}\n",
			after: "export namespace JSX {\n  export interface Element { b: 1 }\n" +
				"  export interface IntrinsicElements { thing: object }\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			filesWith := func(edited string, unrelated string) map[string]string {
				files := map[string]string{row.root: row.source, row.edited: edited, "Unrelated.ts": unrelated}
				maps.Copy(files, row.others)
				return files
			}
			names, before := closureProbe(test, filesWith(row.before, "export {};\n"), row.root)
			if !slices.Contains(names, row.edited) || slices.Contains(names, "Unrelated.ts") {
				test.Errorf("the closure is %v, want %s in it and Unrelated.ts not", names, row.edited)
			}
			if _, after := closureProbe(test, filesWith(row.after, "export {};\n"), row.root); after == before {
				test.Errorf("an edit to %s held the fingerprint", row.edited)
			}
			_, elsewhere := closureProbe(test, filesWith(row.before, "export const other = 1;\n"), row.root)
			if elsewhere != before {
				test.Error("an edit to a file nothing imports moved the fingerprint")
			}
		})
	}
}

// An import that starts to resolve to another file the closure already holds moves the fingerprint, though every file
// in the closure holds the text it did and none joins it: here an installed package's `types` moves from one
// declaration file to another, and the root imports both.
func TestTheFingerprintHoldsWhereEachImportResolves(test *testing.T) {
	test.Parallel()
	filesTyped := func(types string) map[string]string {
		return map[string]string{
			"Root.ts": "import type { A } from 'installed';\nimport './node_modules/installed/first';\n" +
				"import './node_modules/installed/second';\nexport type B = A;\n",
			"node_modules/installed/package.json": `{ "name": "installed", "types": "` + types + `" }`,
			"node_modules/installed/first.d.ts":   "export type A = 1;\n",
			"node_modules/installed/second.d.ts":  "export type A = 2;\n",
		}
	}
	firstNames, first := closureProbe(test, filesTyped("first.d.ts"), "Root.ts")
	secondNames, second := closureProbe(test, filesTyped("second.d.ts"), "Root.ts")
	if !slices.Equal(firstNames, secondNames) || len(firstNames) != 3 {
		test.Fatalf("the closures are %v and %v, want the same three files, so the resolution alone moved",
			firstNames, secondNames)
	}
	if first == second {
		test.Error("an import came to resolve to another file, and the fingerprint held")
	}
}

// An import that resolves to nothing until its file comes to exist, or that the compiler starts to call an installed
// package's because the tree sits in a node_modules folder, moves the fingerprint too.
func TestTheFingerprintHoldsWhatAnImportResolvesAs(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Root.ts": "import type { A } from './Leaf';\nexport type B = A;\n",
	}
	_, unresolved := closureProbe(test, files, "Root.ts")
	files["Leaf.ts"] = "export type A = 1;\n"
	_, resolved := closureProbe(test, files, "Root.ts")
	if unresolved == resolved {
		test.Error("an import's file came to exist, and the fingerprint held")
	}
	if _, elsewhere := closureProbeUnder(test, "work/project", files, "Root.ts"); elsewhere != resolved {
		test.Error("the same tree in another folder moved the fingerprint")
	}
	if _, installed := closureProbeUnder(test, "node_modules/project", files, "Root.ts"); installed == resolved {
		test.Error("the compiler came to call an import an installed package's, and the fingerprint held")
	}
}

// Two files the closure holds that trade texts move the fingerprint, since the same texts then sit under other names.
func TestTheFingerprintHoldsWhichFileHoldsWhichText(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(left string, right string) [sha256.Size]byte {
		_, fingerprint := closureProbe(test, map[string]string{
			"Root.ts":  "import type { A } from './Left';\nimport './Right';\nexport type B = A;\n",
			"Left.ts":  left,
			"Right.ts": right,
		}, "Root.ts")
		return fingerprint
	}
	const one = "export type A = 1;\n"
	const two = "export type A = 2;\n"
	if fingerprintOf(one, two) == fingerprintOf(two, one) {
		test.Error("two files traded texts, and the fingerprint held")
	}
}

// The closure starts from its roots whether or not a file imports them, ends in an import cycle, holds each file once,
// and hashes alike whatever order the roots come in.
func TestTheClosureOfACycleAndOfRootsInAnyOrder(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Left.ts":  "import type { R } from './Right';\nexport type L = R | 1;\n",
		"Right.ts": "import type { L } from './Left';\nexport type R = { left: L };\n",
		"Alone.ts": "export type A = 1;\n",
	}
	names, forward := closureProbe(test, files, "Left.ts", "Alone.ts")
	if !slices.Equal(names, []string{"Alone.ts", "Left.ts", "Right.ts"}) {
		test.Errorf("the closure is %v, want each file once", names)
	}
	if _, backward := closureProbe(test, files, "Alone.ts", "Left.ts"); backward != forward {
		test.Error("the roots' order moved the fingerprint")
	}
}

// A file that augments one the closure reached adds to its types, so what it says and what it reaches are in the hash,
// though nothing in the closure imports it. The type fingerprint once held both for every file, and now holds them for
// those who see the augmented module alone, which a rule's judged file may not (#whk2bgh). A file that augments two is
// found from either. Reaches still answers by imports.
func TestTheFingerprintHoldsWhatAugmentsTheClosure(test *testing.T) {
	test.Parallel()
	files := func(kind string) map[string]string {
		return map[string]string{
			"Root.ts":    "import type { Box } from './Library';\nexport type Root = Box;\n",
			"Library.ts": "export interface Box { name: string }\n",
			"Augment.ts": "import type { Kind } from './Keys';\n" +
				"declare module './Another' { interface Other { value: number } }\n" +
				"declare module './Library' { interface Box { value: Kind } }\n",
			"Another.ts": "export interface Other { name: string }\n",
			"Keys.ts":    "export type Kind = " + kind + ";\n",
		}
	}
	names, before := closureProbe(test, files("number"), "Root.ts")
	if want := []string{"Library.ts", "Root.ts"}; !slices.Equal(names, want) {
		test.Errorf("Root.ts reaches %q by its imports, want %q", names, want)
	}
	if _, after := closureProbe(test, files("string"), "Root.ts"); after == before {
		test.Error("the fingerprint held still while a type an augmentation adds to its closure changed")
	}
}

// A file every file sees the types of has a place in the load order the fingerprint holds, whichever depth its
// declaration is at: the compiler takes a wildcard's module from inside a function as it does from the top level.
func TestTheFingerprintHoldsWhereAFileEveryoneSeesIsLoaded(test *testing.T) {
	test.Parallel()
	fingerprintWith := func(added string) [sha256.Size]byte {
		files := map[string]string{"Root.ts": "export type Root = 1;\n"}
		if added != "" {
			files["Added.ts"] = added
		}
		_, fingerprint := closureProbe(test, files, "Root.ts")
		return fingerprint
	}
	const wildcard = "declare module '*.svg' { const picture: string; export default picture; }\n"
	without := fingerprintWith("")
	for name, row := range map[string]struct {
		text   string
		isSeen bool
	}{
		"at the top level":   {"export {};\n" + wildcard, true},
		"in a function":      {"export function held(): void {\n" + wildcard + "}\n", true},
		"in a namespace":     {"export namespace Held {\n" + wildcard + "}\n", true},
		"in a block":         {"export {};\n{\n" + wildcard + "}\n", true},
		"in a comment alone": {"/* " + strings.TrimSpace(wildcard) + " */\nexport {};\n", false},
	} {
		if isMoved := fingerprintWith(row.text) != without; isMoved != row.isSeen {
			test.Errorf("a wildcard's module %s moves the fingerprint: %t, want %t", name, isMoved, row.isSeen)
		}
	}
}
