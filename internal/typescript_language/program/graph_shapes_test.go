package program

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// shapeTree is a fixture built twice in one directory, before and after an edit, so its paths, which
// every fingerprint hashes, are the same in both graphs.
type shapeTree struct {
	test      *testing.T
	directory string
}

func newShapeTree(test *testing.T, files map[string]string) *shapeTree {
	test.Helper()
	tree := &shapeTree{test: test, directory: test.TempDir()}
	tree.write(files)
	tree.write(map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","target":"esnext","moduleResolution":"bundler"},"include":["**/*.ts"]}`,
	})
	return tree
}

func (tree *shapeTree) write(files map[string]string) {
	tree.test.Helper()
	for name, contents := range files {
		path := filepath.Join(tree.directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			tree.test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			tree.test.Fatal(writeError)
		}
	}
}

func (tree *shapeTree) graph() *Graph {
	tree.test.Helper()
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: tree.directory})
	if buildError != nil {
		tree.test.Fatal(buildError)
	}
	return graph
}

func (tree *shapeTree) state(previous map[string]FileShape) shapeState {
	tree.test.Helper()
	graph := tree.graph()
	shapes, computed := graph.FileShapes(previous)
	state := shapeState{
		shapes:    shapes,
		computed:  computed,
		byShape:   map[string]string{},
		byContent: map[string]string{},
	}
	shapeFingerprints := graph.ShapeFingerprints(shapes)
	contentFingerprints := graph.TypeFingerprints()
	for _, sourceFile := range graph.ProjectFiles() {
		name := filepath.Base(sourceFile.FileName().AsString())
		shapeSum := shapeFingerprints[sourceFile.PathKey()]
		contentSum := contentFingerprints[sourceFile.PathKey()]
		state.byShape[name] = string(shapeSum[:])
		state.byContent[name] = string(contentSum[:])
	}
	return state
}

const shapeTreeFixtureC = "export type Shape = { width: number };\n"
const shapeTreeFixtureB = "import type { Shape } from \"./c\";\n" +
	"export function measure(shape: Shape): number {\n  return shape.width;\n}\n" +
	"export async function load(): Promise<number> {\n  return 1;\n}\n"
const shapeTreeFixtureA = "import { measure } from \"./b\";\nexport const width = measure({ width: 2 });\n"

// A graph's own shape fingerprints are those over its shapes, and every ask is handed the one answer, so an edited run,
// which asks for the type check, the walk and the duplicates report, makes them once.
func TestAGraphMakesItsOwnShapeFingerprintsOnce(test *testing.T) {
	test.Parallel()
	graph := newShapeTree(test, map[string]string{"b.ts": shapeTreeFixtureB, "c.ts": shapeTreeFixtureC}).graph()
	graph.Shapes, _ = graph.FileShapes(nil)
	first := graph.OwnShapeFingerprints()
	if len(first) != 2 || !maps.Equal(first, graph.ShapeFingerprints(graph.Shapes)) {
		test.Fatalf("the graph's own fingerprints, %d of them, are not those over its shapes", len(first))
	}
	if again := graph.OwnShapeFingerprints(); reflect.ValueOf(again).Pointer() != reflect.ValueOf(first).Pointer() {
		test.Error("a second ask made the fingerprints again")
	}
}

func shapeTreeFixture(test *testing.T) *shapeTree {
	return newShapeTree(
		test,
		map[string]string{"a.ts": shapeTreeFixtureA, "b.ts": shapeTreeFixtureB, "c.ts": shapeTreeFixtureC},
	)
}

// A comment edit is the case the whole table exists for: the edited file's own fingerprint moves, and its
// importer's does not, where the content fingerprint moves both.
func TestACommentEditLeavesItsImportersShapeFingerprintAlone(test *testing.T) {
	test.Parallel()
	tree := shapeTreeFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{
		"b.ts": strings.Replace(shapeTreeFixtureB, "return shape.width;", "// a note\n  return shape.width;", 1),
	})
	after := tree.state(before.shapes)

	if after.syntax(test, "b.ts") != before.syntax(test, "b.ts") {
		test.Fatal("a comment changed the file's shape")
	}
	if after.computed != 1 {
		test.Errorf("computed %d shapes, want exactly the edited file: the rest must carry forward", after.computed)
	}
	if after.byShape["a.ts"] != before.byShape["a.ts"] {
		test.Error("the importer's shape fingerprint moved on a comment edit, so nothing was gained")
	}
	if after.byShape["b.ts"] == before.byShape["b.ts"] {
		test.Error("the edited file's own fingerprint did not move, so its own findings would replay stale")
	}
	if after.byContent["a.ts"] == before.byContent["a.ts"] {
		test.Error("the content fingerprint did not move either, so this fixture shows no difference between the two")
	}
}

// An edit to what a file exports must reach every importer.
func TestAnExportEditMovesItsImportersShapeFingerprint(test *testing.T) {
	test.Parallel()
	tree := shapeTreeFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"b.ts": strings.Replace(
		shapeTreeFixtureB,
		"export function measure(shape: Shape): number {",
		"export function measure(shape: Shape): number | string {",
		1,
	)})
	after := tree.state(before.shapes)

	if after.syntax(test, "b.ts") == before.syntax(test, "b.ts") {
		test.Fatal("an exported return type changed and the signature did not")
	}
	if after.byShape["a.ts"] == before.byShape["a.ts"] {
		test.Error("an importer's fingerprint survived a change to what it imports")
	}
}

// Two levels down: c's exported type changes, and b, which only names `Shape`, does not. a reaches c through b, so a's
// fingerprint must still move.
func TestAChangeTwoLevelsDownReachesTheImporter(test *testing.T) {
	test.Parallel()
	tree := shapeTreeFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"c.ts": "export type Shape = { width: string };\n"})
	after := tree.state(before.shapes)

	if after.syntax(test, "b.ts") != before.syntax(test, "b.ts") {
		test.Fatal("b's shape moved, so this fixture does not isolate the transitive case")
	}
	if after.byShape["a.ts"] == before.byShape["a.ts"] {
		test.Error("a change two imports away did not reach a's fingerprint")
	}
}

// An edit an importer can read off a declaration, or that the compiler can read out of a body, moves the file's shape
// and reaches its importer: a doc comment, which no-deprecated reads, an `async`, which leaves the declared type as it
// was, and a body, since what an importer can see of one has no list that holds (#qbqfw0w).
func TestAnEditThatIsNoPlainCommentReachesTheImporter(test *testing.T) {
	test.Parallel()
	for name, edit := range map[string][2]string{
		"a doc comment": {
			"export function measure(", "/** @deprecated use something else */\nexport function measure(",
		},
		"an async": {
			"export async function load(): Promise<number> {\n  return 1;",
			"export function load(): Promise<number> {\n  return Promise.resolve(1);",
		},
		"a body": {"  return 1;", "  return 1 + 0;"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			tree := shapeTreeFixture(test)
			before := tree.state(nil)
			tree.write(map[string]string{"b.ts": strings.Replace(shapeTreeFixtureB, edit[0], edit[1], 1)})
			after := tree.state(before.shapes)
			if after.syntax(test, "b.ts") == before.syntax(test, "b.ts") {
				test.Error("the edit left the file's shape where it was")
			}
			if after.byShape["a.ts"] == before.byShape["a.ts"] {
				test.Error("the edit did not reach the importer")
			}
		})
	}
}

// A recorded shape is carried only while what a syntax covers is the same: one an older definition computed is computed
// again, though the file's bytes have not moved.
func TestAShapeOfAnotherDefinitionIsComputedAgain(test *testing.T) {
	test.Parallel()
	tree := shapeTreeFixture(test)
	before := tree.state(nil)
	older := maps.Clone(before.shapes)
	for name, shape := range older {
		if filepath.Base(name) == "b.ts" {
			older[name] = FileShape{Version: shape.Version, Syntax: "syntax1:" + shape.Version}
		}
	}
	after := tree.state(older)
	if after.computed != 1 || after.syntax(test, "b.ts") != before.syntax(test, "b.ts") {
		test.Errorf("computed %d shapes, want the one of another definition, as it is now", after.computed)
	}
}

// A file that declares something global changes types everywhere without being imported.
func TestAGlobalDeclarationMovesEveryShapeFingerprint(test *testing.T) {
	test.Parallel()
	tree := shapeTreeFixture(test)
	tree.write(map[string]string{"globals.d.ts": "declare global { interface Window { first: string } }\nexport {};\n"})
	before := tree.state(nil)
	tree.write(
		map[string]string{"globals.d.ts": "declare global { interface Window { second: string } }\nexport {};\n"},
	)
	after := tree.state(before.shapes)

	for _, name := range []string{"a.ts", "b.ts", "c.ts"} {
		if after.byShape[name] == before.byShape[name] {
			test.Errorf("%s's fingerprint survived a change to a global declaration", name)
		}
	}
}

// Nothing changed means nothing computed and nothing moved.
func TestAnUnchangedTreeComputesNoShapes(test *testing.T) {
	test.Parallel()
	tree := shapeTreeFixture(test)
	before := tree.state(nil)
	if before.computed != 3 {
		test.Errorf("a first run computed %d shapes, want all 3", before.computed)
	}
	after := tree.state(before.shapes)
	if after.computed != 0 {
		test.Errorf("an unchanged tree computed %d shapes", after.computed)
	}
	for name, sum := range before.byShape {
		if after.byShape[name] != sum {
			test.Errorf("%s's fingerprint moved on an unchanged tree", name)
		}
	}
}
