package program

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// signatureTree is a fixture built twice in one directory, before and after an edit, so its paths, which
// every fingerprint hashes, are the same in both graphs.
type signatureTree struct {
	test      *testing.T
	directory string
}

func newSignatureTree(test *testing.T, files map[string]string) *signatureTree {
	test.Helper()
	tree := &signatureTree{test: test, directory: test.TempDir()}
	tree.write(files)
	tree.write(map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","target":"esnext","moduleResolution":"bundler"},"include":["**/*.ts"]}`,
	})
	return tree
}

func (tree *signatureTree) write(files map[string]string) {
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

func (tree *signatureTree) graph() *Graph {
	tree.test.Helper()
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: tree.directory})
	if buildError != nil {
		tree.test.Fatal(buildError)
	}
	return graph
}

func (tree *signatureTree) state(previous map[string]SignatureEntry) signatureState {
	tree.test.Helper()
	graph := tree.graph()
	// A first state has its signatures computed, as a project with build info does: these tests are about
	// what a computed signature holds. A first run with nothing recorded is its own test below.
	baseline := previous
	if baseline == nil {
		baseline = RecordedRealSignatures(graph)
	}
	signatures, computed := graph.Signatures(context.Background(), baseline)
	state := signatureState{
		signatures:  signatures,
		computed:    computed,
		emits:       graph.SignatureEmits(),
		bySignature: map[string]string{},
		byContent:   map[string]string{},
	}
	signatureFingerprints := graph.SignatureFingerprints(signatures)
	contentFingerprints := graph.TypeFingerprints()
	for _, sourceFile := range graph.ProjectFiles() {
		name := filepath.Base(sourceFile.FileName().AsString())
		signatureSum := signatureFingerprints[sourceFile.PathKey()]
		contentSum := contentFingerprints[sourceFile.PathKey()]
		state.bySignature[name] = string(signatureSum[:])
		state.byContent[name] = string(contentSum[:])
	}
	return state
}

const signatureFixtureC = "export type Shape = { width: number };\n"
const signatureFixtureB = "import type { Shape } from \"./c\";\n" +
	"export function measure(shape: Shape): number {\n  return shape.width;\n}\n" +
	"export async function load(): Promise<number> {\n  return 1;\n}\n"
const signatureFixtureA = "import { measure } from \"./b\";\nexport const width = measure({ width: 2 });\n"

func signatureFixture(test *testing.T) *signatureTree {
	return newSignatureTree(
		test,
		map[string]string{"a.ts": signatureFixtureA, "b.ts": signatureFixtureB, "c.ts": signatureFixtureC},
	)
}

// A comment edit is the case the whole table exists for: the edited file's own fingerprint moves, and its
// importer's does not, where the content fingerprint moves both.
func TestACommentEditLeavesItsImportersSignatureFingerprintAlone(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{
		"b.ts": strings.Replace(signatureFixtureB, "return shape.width;", "// a note\n  return shape.width;", 1),
	})
	after := tree.state(before.signatures)

	if after.signature(test, "b.ts") != before.signature(test, "b.ts") {
		test.Fatal("a comment changed the file's signature, so the fixture is not testing a comment edit")
	}
	if after.computed != 1 {
		test.Errorf("computed %d signatures, want exactly the edited file: the rest must carry forward", after.computed)
	}
	if after.bySignature["a.ts"] != before.bySignature["a.ts"] {
		test.Error("the importer's signature fingerprint moved on a comment edit, so nothing was gained")
	}
	if after.bySignature["b.ts"] == before.bySignature["b.ts"] {
		test.Error("the edited file's own fingerprint did not move, so its own findings would replay stale")
	}
	if after.byContent["a.ts"] == before.byContent["a.ts"] {
		test.Error("the content fingerprint did not move either, so this fixture shows no difference between the two")
	}
}

// An edit to what a file exports must reach every importer.
func TestAnExportEditMovesItsImportersSignatureFingerprint(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"b.ts": strings.Replace(
		signatureFixtureB,
		"export function measure(shape: Shape): number {",
		"export function measure(shape: Shape): number | string {",
		1,
	)})
	after := tree.state(before.signatures)

	if after.signature(test, "b.ts") == before.signature(test, "b.ts") {
		test.Fatal("an exported return type changed and the signature did not")
	}
	if after.bySignature["a.ts"] == before.bySignature["a.ts"] {
		test.Error("an importer's fingerprint survived a change to what it imports")
	}
}

// Two levels down: c's exported type changes and b's declaration output, which only names `Shape`, does not.
// a reaches c through b, so a's fingerprint must still move.
func TestAChangeTwoLevelsDownReachesTheImporter(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"c.ts": "export type Shape = { width: string };\n"})
	after := tree.state(before.signatures)

	if after.signature(test, "b.ts") != before.signature(test, "b.ts") {
		test.Fatal("b's signature moved, so this fixture does not isolate the transitive case")
	}
	if after.bySignature["a.ts"] == before.bySignature["a.ts"] {
		test.Error("a change two imports away did not reach a's fingerprint")
	}
}

// JSDoc on an export is part of its declaration output, so a rule reading a deprecation through types sees
// the change. Pinned because no-deprecated depends on it.
func TestJsDocEditOnAnExportChangesTheSignature(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"b.ts": strings.Replace(
		signatureFixtureB,
		"export function measure(",
		"/** @deprecated use something else */\nexport function measure(",
		1,
	)})
	after := tree.state(before.signatures)

	if after.signature(test, "b.ts") == before.signature(test, "b.ts") {
		test.Error("a @deprecated tag on an export left the signature unchanged, so a deprecation would replay stale")
	}
}

// `async` changes a declaration's syntax and not its output, which is the gap the syntax half of the shape
// closes: the signature stays, the shape moves, and the importer's fingerprint moves with it.
func TestAnAsyncOnlyEditReachesImportersThroughTheSyntaxHalf(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"b.ts": strings.Replace(
		signatureFixtureB,
		"export async function load(): Promise<number> {\n  return 1;",
		"export function load(): Promise<number> {\n  return Promise.resolve(1);",
		1,
	)})
	after := tree.state(before.signatures)

	if after.signature(test, "b.ts") != before.signature(test, "b.ts") {
		test.Fatal("the declaration output saw an async-only edit, so this fixture no longer isolates the syntax half")
	}
	if after.bySignature["a.ts"] == before.bySignature["a.ts"] {
		test.Error(
			"an async-only edit did not reach the importer, so a rule reading `async` off an imported declaration would replay stale",
		)
	}
}

// A body is in the syntax half, since what an importer can see of one has no list that holds (#qbqfw0w): the
// signature stays, and the importer's fingerprint moves.
func TestAnEditInsideABodyReachesImportersThroughTheSyntaxHalf(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	tree.write(map[string]string{"b.ts": strings.Replace(signatureFixtureB, "  return 1;", "  return 1 + 0;", 1)})
	after := tree.state(before.signatures)

	if after.signature(test, "b.ts") != before.signature(test, "b.ts") {
		test.Fatal("the declaration output saw a body edit, so this fixture no longer isolates the syntax half")
	}
	if after.bySignature["a.ts"] == before.bySignature["a.ts"] {
		test.Error("an edit inside a body did not reach the importer")
	}
}

// A file that declares something global changes types everywhere without being imported.
func TestAGlobalDeclarationMovesEverySignatureFingerprint(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	tree.write(map[string]string{"globals.d.ts": "declare global { interface Window { first: string } }\nexport {};\n"})
	before := tree.state(nil)
	tree.write(
		map[string]string{"globals.d.ts": "declare global { interface Window { second: string } }\nexport {};\n"},
	)
	after := tree.state(before.signatures)

	for _, name := range []string{"a.ts", "b.ts", "c.ts"} {
		if after.bySignature[name] == before.bySignature[name] {
			test.Errorf("%s's fingerprint survived a change to a global declaration", name)
		}
	}
}

// Nothing changed means nothing computed and nothing moved.
func TestAnUnchangedTreeComputesNoSignatures(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	before := tree.state(nil)
	if before.computed != 3 {
		test.Errorf("a first run computed %d signatures, want all 3", before.computed)
	}
	after := tree.state(before.signatures)
	if after.computed != 0 {
		test.Errorf("an unchanged tree computed %d signatures", after.computed)
	}
	for name, sum := range before.bySignature {
		if after.bySignature[name] != sum {
			test.Errorf("%s's fingerprint moved on an unchanged tree", name)
		}
	}
}

// Seeding is only worth anything if the compiler's recorded signatures are the ones computed here, so a
// seeded entry and a computed one must be equal byte for byte. Measured on ahra as 3,741 of 3,741; pinned
// here so a compiler bump that changes the definition fails a test instead of quietly over-invalidating.
//
// The compiler records a shape only for a file it saw change, so a first build's buildinfo has none. The
// fixture builds, edits b, and builds again, which is how a real tree's buildinfo fills up.
//
// cohere keeps its own build info in its cache directory and never writes the config's, so the fixture stands in
// for tsc: it copies the build info cohere kept to the config's own path, where tsc would have written it. The
// file names inside are relative to that path, so the copy reads there as tsc's own would.
func TestSeededSignaturesEqualComputedOnes(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	tree.write(map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","target":"esnext","moduleResolution":"bundler","incremental":true,"noEmit":true,"tsBuildInfoFile":".cache/tsconfig.tsbuildinfo"},"include":["**/*.ts"]}`,
	})
	cacheDirectory := test.TempDir()
	tree.graph().IncrementalDiagnostics(
		context.Background(),
		BuildInformationStore{Directory: cacheDirectory, Binary: "test"},
	)
	tree.write(map[string]string{
		"b.ts": strings.Replace(signatureFixtureB, "return shape.width;", "return shape.width * 1;", 1),
	})
	tree.graph().IncrementalDiagnostics(
		context.Background(),
		BuildInformationStore{Directory: cacheDirectory, Binary: "test"},
	)
	kept, globError := filepath.Glob(filepath.Join(cacheDirectory, "*.tsbuildinfo"))
	if globError != nil || len(kept) != 1 {
		test.Fatalf("the cache directory holds %d build infos, want the one the runs kept (glob: %v)", len(kept),
			globError)
	}
	keptText, readError := os.ReadFile(kept[0])
	if readError != nil {
		test.Fatal(readError)
	}
	tree.write(map[string]string{".cache/tsconfig.tsbuildinfo": string(keptText)})

	graph := tree.graph()
	seeded := graph.SeedSignatures(nil)
	computed, _ := graph.Signatures(context.Background(), RecordedRealSignatures(graph))
	if len(seeded) == 0 {
		test.Fatal("nothing was seeded from the buildinfo, so this proves nothing")
	}
	for name, entry := range seeded {
		if computed[name].Version != entry.Version || computed[name].Signature != entry.Signature {
			test.Errorf("%s: seeded %+v, computed %+v", filepath.Base(name), entry, computed[name])
		}
	}
	if _, recomputed := graph.Signatures(context.Background(), seeded); recomputed != 3-len(seeded) {
		test.Errorf("after seeding %d entries, %d were computed again", len(seeded), recomputed)
	}
}

// A first run with nothing recorded emits no declarations: every source file's version stands in for its
// signature, and the graph says how many. Declaration emit has no ceiling (an ESLint config whose export type
// is inferred from typescript-eslint ran 9 minutes and 17 GB on www-ahra-ai, #5txm9gg), so up front it runs
// only for a file whose signature is known. Counted by the emits themselves, not timed.
func TestAFirstRunEmitsNoDeclarations(test *testing.T) {
	test.Parallel()
	tree := newSignatureTree(test, map[string]string{
		"a.ts":      signatureFixtureA,
		"b.ts":      signatureFixtureB,
		"c.ts":      signatureFixtureC,
		"config.ts": "import { measure } from \"./b\";\nexport default [{ rules: { width: measure }, files: [\"**/*.ts\"] }];\n",
	})
	graph := tree.graph()
	signatures, _ := graph.Signatures(context.Background(), nil)
	if graph.SignatureEmits() != 0 {
		test.Errorf("a first run emitted declarations for %d files, want none", graph.SignatureEmits())
	}
	for fileName, entry := range signatures {
		if entry.Signature != entry.Version || entry.Syntax != entry.Version {
			test.Errorf("%s: a first run's shape is not its content (%+v)", filepath.Base(fileName), entry)
		}
	}
	if graph.ContentKeyedShapes != 4 {
		test.Errorf("the graph counts %d shapes keyed on content, want 4", graph.ContentKeyedShapes)
	}
}

// An edited file is emitted only when its recorded signature is real. One keyed on content stays keyed on
// content, and its edit still reaches its importer, since its whole text is its shape.
func TestOnlyAnEditedFileWithARealSignatureIsEmitted(test *testing.T) {
	test.Parallel()
	tree := signatureFixture(test)
	known := tree.state(nil)
	if known.emits != 3 {
		test.Fatalf("the fixture's first state emitted %d files, so its signatures are not real ones", known.emits)
	}
	bodyEdit := strings.Replace(signatureFixtureB, "return shape.width;", "return shape.width * 1;", 1)
	tree.write(map[string]string{"b.ts": bodyEdit})
	edited := tree.state(known.signatures)
	if edited.emits != 1 {
		test.Errorf("an edit to a file with a real signature emitted %d files, want the one edited", edited.emits)
	}

	tree.write(map[string]string{"b.ts": signatureFixtureB})
	graph := tree.graph()
	contentKeyed, _ := graph.Signatures(context.Background(), nil)
	before := graph.SignatureFingerprints(contentKeyed)
	tree.write(map[string]string{"b.ts": bodyEdit})
	graph = tree.graph()
	after, _ := graph.Signatures(context.Background(), contentKeyed)
	if graph.SignatureEmits() != 0 {
		test.Errorf("an edit to a file keyed on content emitted %d files, want none", graph.SignatureEmits())
	}
	moved := graph.SignatureFingerprints(after)
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == "a.ts" &&
			moved[sourceFile.PathKey()] == before[sourceFile.PathKey()] {
			test.Error(
				"a body edit to a file keyed on content did not reach its importer, so the importer would replay stale",
			)
		}
	}
}
