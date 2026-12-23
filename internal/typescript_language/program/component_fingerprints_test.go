package program

import (
	"crypto/sha256"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// componentState is one build's component fingerprints, by file name, with the outside's.
type componentState struct {
	byName  map[string][sha256.Size]byte
	outside [sha256.Size]byte
	graph   *Graph
}

// componentsOf builds the tree and reads its component fingerprints, over shapes where withShapes says so.
func componentsOf(tree *shapeTree, withShapes bool) componentState {
	tree.test.Helper()
	graph := tree.graph()
	if withShapes {
		graph.Shapes, _ = graph.FileShapes(nil)
	}
	fingerprints := graph.ComponentFingerprints()
	state := componentState{byName: map[string][sha256.Size]byte{}, outside: fingerprints.Outside, graph: graph}
	for _, sourceFile := range graph.ProjectFiles() {
		state.byName[filepath.Base(sourceFile.FileName().AsString())] = fingerprints.Of(sourceFile)
	}
	return state
}

// moved is the files whose fingerprint differs between two states, and whether the outside's does.
func (state componentState) moved(after componentState) (names map[string]bool, outside bool) {
	names = map[string]bool{}
	for name, fingerprint := range after.byName {
		if state.byName[name] != fingerprint {
			names[name] = true
		}
	}
	return names, state.outside != after.outside
}

// A file's component fingerprint moves with what its types can depend on and with nothing else: a comment moves none,
// its own file's included, a type moves its file and every importer, and what a global names moves every file.
func TestAComponentFingerprintMovesWithWhatTypesDependOn(test *testing.T) {
	test.Parallel()
	const global = "import type { Kind } from \"./kind\";\ndeclare global {\n  type Everywhere = Kind;\n}\n"
	files := map[string]string{
		"a.ts": shapeTreeFixtureA, "b.ts": shapeTreeFixtureB, "c.ts": shapeTreeFixtureC,
		"global.ts": global, "kind.ts": "export type Kind = 'One';\n", "alone.ts": "export const alone = 1;\n",
	}
	every := []string{"a.ts", "alone.ts", "b.ts", "c.ts", "global.ts", "kind.ts"}
	importers := []string{"a.ts", "b.ts", "c.ts"}
	type outcome struct {
		edited  string
		text    string
		moved   []string
		outside bool
	}
	for name, row := range map[string]outcome{
		"nothing":               {"c.ts", shapeTreeFixtureC, nil, false},
		"a comment":             {"c.ts", "// a note\n" + shapeTreeFixtureC, nil, false},
		"a type":                {"c.ts", shapeTreeFixtureC + "export type More = 1;\n", importers, false},
		"what a global names":   {"kind.ts", "export type Kind = 'Two';\n", every, true},
		"a comment on a global": {"global.ts", "// a note\n" + global, every, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			tree := newShapeTree(test, files)
			before := componentsOf(tree, true)
			tree.write(map[string]string{row.edited: row.text})
			names, outside := before.moved(componentsOf(tree, true))
			if outside != row.outside || len(names) != len(row.moved) {
				test.Errorf("moved %v and the outside: %t, not %v and %t", names, outside, row.moved, row.outside)
			}
			for _, name := range row.moved {
				if !names[name] {
					test.Errorf("%s did not move", name)
				}
			}
		})
	}
}

// The outside's fingerprint holds the order its files were loaded in, which the compiler merges their globals by, with
// no file's text or path moved.
func TestTheOutsideHoldsItsLoadOrder(test *testing.T) {
	test.Parallel()
	configuration := func(order string) map[string]string {
		return map[string]string{"tsconfig.json": `{"compilerOptions":{"strict":true},"files":[` + order + `]}`}
	}
	tree := newShapeTree(test, map[string]string{
		"first.d.ts":  "interface Merged { call(value: string): 1 }\n",
		"second.d.ts": "interface Merged { call(value: string): 2 }\n",
	})
	tree.write(configuration(`"first.d.ts","second.d.ts"`))
	before := componentsOf(tree, true)
	if _, outside := before.moved(componentsOf(tree, true)); outside {
		test.Fatal("the outside's fingerprint moved with nothing changed")
	}
	tree.write(configuration(`"second.d.ts","first.d.ts"`))
	if _, outside := before.moved(componentsOf(tree, true)); !outside {
		test.Error("two files that merge one global changed places and the outside's fingerprint held")
	}
}

// Files that import each other share a fingerprint, a library's is the outside's, and a graph with no shapes stands
// each file's text in for its shape, so a comment moves the fingerprint rather than passing unseen.
func TestWhichFingerprintAFileHas(test *testing.T) {
	test.Parallel()
	const left = "import type { Right } from \"./right\";\nexport type Left = { right?: Right };\n"
	tree := newShapeTree(test, map[string]string{
		"left.ts":  left,
		"right.ts": "import type { Left } from \"./left\";\nexport type Right = { left?: Left };\n",
	})
	state := componentsOf(tree, true)
	if state.byName["left.ts"] != state.byName["right.ts"] {
		test.Error("two files that import each other have fingerprints of their own")
	}
	var library *ast.SourceFile
	for _, sourceFile := range state.graph.Program.GetSourceFiles() {
		if state.graph.Program.IsSourceFileDefaultLibrary(sourceFile.PathKey()) {
			library = sourceFile
		}
	}
	if library == nil {
		test.Fatal("the program holds no library file")
	}
	if state.graph.componentFingerprint(library) != state.outside {
		test.Error("a library file's fingerprint is not the outside's")
	}

	before := componentsOf(tree, false)
	tree.write(map[string]string{"left.ts": "// a note\n" + left})
	if names, _ := before.moved(componentsOf(tree, false)); !names["left.ts"] {
		test.Error("with no shapes, an edit to a file's text left its fingerprint where it was")
	}
}
