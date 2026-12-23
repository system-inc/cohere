package adamic

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// expectPackageNamesAsked holds packageNames to the checker over a file just read: each bare name that reads a value a
// package declares is one it said may. A name it says no to is never looked up, so this is what keeps the file's part
// the same as one read with every name looked up.
func expectPackageNamesAsked(test *testing.T, reading *flowReading, sourceFile *ast.SourceFile) {
	test.Helper()
	for _, text := range bareNamesReadFromPackages(reading, sourceFile) {
		if !reading.handover.bareNames.mayRead(text) {
			test.Errorf("%s reads a value a package declares by the name %s, and is not asked about",
				sourceFile.FileName(), text)
		}
	}
}

// bareNamesReadFromPackages is each bare name of a file just read that the checker resolves to a value a package
// declares, by its text, as often as it is written.
func bareNamesReadFromPackages(reading *flowReading, sourceFile *ast.SourceFile) []string {
	var texts []string
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && ast.IsExpressionNode(node) && !ast.IsJsxTagName(node) &&
			!ast.IsRightSideOfQualifiedNameOrPropertyAccess(node) &&
			reading.handover.bareNames.isPackageValue(reading.typeChecker.GetSymbolAtLocation(node)) {
			texts = append(texts, node.Text())
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return texts
}

// TestTheNamesReadFromPackagesAreFound: the check every fixture is held to finds the names it is there for, so it can't
// pass by finding none: an import, a global and an import another name hides in one place, and no name of the file's.
func TestTheNamesReadFromPackagesAreFound(test *testing.T) {
	test.Parallel()
	graph := indexGraph(test, map[string]string{
		"node_modules/pack/package.json": `{ "name": "pack", "types": "index.d.ts", "type": "module" }`,
		"node_modules/pack/index.d.ts": "export declare const standard: ErrorOptions;\n" +
			"declare global {\n\tvar usual: ErrorOptions;\n}\n",
		"Case.ts": "import { standard } from 'pack';\nconst own = 'own';\n" +
			"export const read = [standard, usual, own];\n" +
			"export function hidden(standard: string): string[] {\n\treturn [standard];\n}\n",
	}, indexBuild{checkers: 1})
	walkProbe(test, graph, func(ruleContext rule.Context) {
		reading := newFlowReading(ruleContext.TypeChecker, ruleContext.Program)
		for _, sourceFile := range graph.ProjectFiles() {
			if !strings.HasSuffix(sourceFile.FileName().AsString(), "/Case.ts") {
				continue
			}
			reading.partOf(sourceFile)
			found, want := bareNamesReadFromPackages(reading, sourceFile), []string{"standard", "usual"}
			if !slices.Equal(found, want) {
				test.Errorf("the names %q read a package's value, want %q, each once", found, want)
			}
			return
		}
		test.Error("Case.ts is not among the program's files, so nothing was read")
	})
}

// TestAFileTakesAPackagesValueByEachWayItIsNamed: a file's part holds the ErrorOptions it takes from an installed
// package however the value is named: by an import, renamed, by default or through a file of the program's, by a
// global a package declares, in a namespace a package shares, in JavaScript, or as a member. A name of the file's own
// takes none.
func TestAFileTakesAPackagesValueByEachWayItIsNamed(test *testing.T) {
	test.Parallel()
	javaScript := strings.Replace(adamicConfiguration, `"noEmit": true,`, `"noEmit": true, "allowJs": true,`, 1)
	exported := "export declare const standard: ErrorOptions;\nexport default standard;\n" +
		"export interface Settings {\n\treadonly options: ErrorOptions;\n}\n" +
		"export declare const settings: Settings;\n" +
		"export declare function each(callback: (options: ErrorOptions) => void): void;\n"
	for name, row := range map[string]struct {
		// file is the reading file's name, Case.ts where there is none, and configuration adamicConfiguration.
		file          string
		configuration string
		declarations  string
		source        string
		more          map[string]string
		takesNone     bool
	}{
		"by an import": {source: "import { standard } from 'pack';\nexport const read = [standard];\n"},
		"by a renamed import": {
			source: "import { standard as usual } from 'pack';\nexport const read = [usual];\n",
		},
		"by a default import": {source: "import usual from 'pack';\nexport const read = [usual];\n"},
		"by an import equals": {
			declarations: "declare const standard: ErrorOptions;\nexport = standard;\n",
			source:       "import usual = require('pack');\nexport const read = [usual];\n",
		},
		"through a file of the program's that exports it again, renamed": {
			source: "import { usual } from './Again.ts';\nexport const read = [usual];\n",
			more:   map[string]string{"Again.ts": "export { standard as usual } from 'pack';\n"},
		},
		"through a file of the program's that exports all of it": {
			source: "import { standard } from './Again.ts';\nexport const read = [standard];\n",
			more:   map[string]string{"Again.ts": "export * from 'pack';\n"},
		},
		"by a global the package declares": {
			declarations: exported + "declare global {\n\tvar usual: ErrorOptions;\n}\n",
			source:       "import 'pack';\nexport const read = [usual];\n",
		},
		"by a global the package is": {
			declarations: "declare const standard: ErrorOptions;\nexport = standard;\nexport as namespace usual;\n",
			source:       "export const read = [usual];\n",
			more: map[string]string{
				"Loads.ts": "import type standard from 'pack';\nexport type Loaded = typeof standard;\n",
			},
		},
		"by a member of a global the package is, with no import": {
			declarations: exported + "export as namespace Pack;\n",
			source:       "export const read = [Pack.standard];\n",
			more:         map[string]string{"Loads.ts": "import 'pack';\n"},
		},
		"by an import equals of a part of a package": {
			declarations: "declare namespace whole {\n\tconst standard: ErrorOptions;\n}\nexport = whole;\n",
			source: "import whole = require('pack');\nimport usual = whole.standard;\n" +
				"export const read = [usual];\n",
		},
		"by a global the package and a file loaded before it both declare": {
			declarations: exported + "declare global {\n\tvar usual: ErrorOptions;\n}\n",
			source:       "import 'pack';\nexport const read = [usual];\n",
			more: map[string]string{
				"Apple.ts": "declare global {\n\tvar usual: ErrorOptions;\n}\nexport {};\n",
			},
		},
		// What a file of the program's adds to a package is the program's own, and no value of the package's.
		"by an import of what the program adds to the package": {
			source: "import { extra } from 'pack';\nexport const read = [extra];\n",
			more: map[string]string{
				"Adds.ts": "import 'pack';\ndeclare module 'pack' {\n\texport const extra: ErrorOptions;\n}\n",
			},
			takesNone: true,
		},
		// The compiler takes a shorthand's name for the property's own and for no read, so none is taken there.
		"by a shorthand property alone": {
			source:    "import { standard } from 'pack';\nexport const read = { standard };\n",
			takesNone: true,
		},
		"in a namespace of the package's the file declares more of": {
			declarations: exported + "declare global {\n\tnamespace Shared {\n\t\tconst usual: ErrorOptions;\n\t}\n}\n",
			source: "import 'pack';\ndeclare global {\n\tnamespace Shared {\n\t\tconst again: typeof usual;\n\t}\n}\n" +
				"export {};\n",
		},
		"by a require in JavaScript": {
			file: "Case.cjs", configuration: javaScript,
			source: "const { standard } = require('pack');\nmodule.exports = [standard];\n",
		},
		"by a namespace import of a package that is one value": {
			declarations: "declare const standard: ErrorOptions;\nexport = standard;\n",
			source:       "import * as usual from 'pack';\nexport const read = [usual];\n",
		},
		"by a name of a namespace import": {
			source: "import * as pack from 'pack';\nexport const read = [pack.standard];\n",
		},
		"by a member that is an alias of it": {
			source: "import * as again from './Again.ts';\nexport const read = [again.usual];\n",
			more:   map[string]string{"Again.ts": "export { standard as usual } from 'pack';\n"},
		},
		"as a member of a value of the program's own": {
			source: "import { held } from './Held.ts';\nexport const read = held.options;\n",
			more: map[string]string{
				"Held.ts": "import { settings } from 'pack';\nexport const held = settings;\n",
			},
		},
		"by a pattern of a dynamic import": {
			source: "const { standard } = await import('pack');\nexport const read = [standard];\n",
		},
		"as what a callback is passed": {source: "import { each } from 'pack';\neach(function() {});\n"},
		"as the props of an element of the package's": {
			file: "Case.tsx", configuration: jsxConfiguration(test),
			declarations: exported + "declare global {\n\tnamespace JSX {\n\t\tinterface Element {}\n" +
				"\t\tinterface IntrinsicElements {\n\t\t\tpanel: ErrorOptions;\n\t\t}\n\t}\n}\n",
			source: "import 'pack';\nexport const read = <panel />;\n",
		},
		"by an import a function's own name hides, where nothing else reads it": {
			source: "import { standard } from 'pack';\nexport type Read = Parameters<typeof read>;\n" +
				"export function read(standard: string): string[] {\n\treturn [standard];\n}\n",
			takesNone: true,
		},
		"by a name of the file's own": {
			source:    "import 'pack';\nconst standard = 'own';\nexport const read = [standard];\n",
			takesNone: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			file, declarations := row.file, row.declarations
			if file == "" {
				file = "Case.ts"
			}
			if declarations == "" {
				declarations = exported
			}
			// A default import of a CommonJS package is the package, and not what it calls its default.
			format := "module"
			if file == "Case.cjs" || strings.Contains(declarations, "export = ") {
				format = "commonjs"
			}
			files := withFiles(row.more, map[string]string{
				"node_modules/pack/package.json": `{ "name": "pack", "types": "index.d.ts", "type": "` + format + `" }`,
				"node_modules/pack/index.d.ts":   declarations,
				file:                             row.source,
			})
			handed := fixtureParts(test, files, indexBuild{configuration: row.configuration})[file].handed
			takes := len(handed) == 1 && strings.HasSuffix(handed[0].key.declaration, ":ErrorOptions")
			if takes == row.takesNone || row.takesNone && len(handed) != 0 {
				test.Errorf("the file takes %+v from packages, want an ErrorOptions: %v", handed, !row.takesNone)
			}
		})
	}
}
