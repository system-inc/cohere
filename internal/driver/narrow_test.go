package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// buildNarrowFixtureGraph writes a small program to disk and builds a real type graph over it.
//
// A real graph rather than a stub, because what is under test is whether the scope, the closure and
// the file slice agree with each other. A hand-built graph would let all three be wrong together.
func buildNarrowFixtureGraph(test *testing.T, files map[string]string) (*program.Graph, string) {
	test.Helper()
	directory := test.TempDir()

	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	configuration := `{"compilerOptions":{"strict":true,"module":"esnext","target":"esnext","moduleResolution":"bundler"},"include":["**/*.ts"]}`
	if writeError := os.WriteFile(
		filepath.Join(directory, "tsconfig.json"),
		[]byte(configuration),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}

	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
	)
	if buildError != nil {
		test.Fatalf("building the fixture graph: %v", buildError)
	}
	return graph, directory
}

func narrowedNames(files []*ast.SourceFile) string {
	names := make([]string, 0, len(files))
	for _, sourceFile := range files {
		names = append(names, filepath.Base(sourceFile.FileName().AsString()))
	}
	return strings.Join(names, " ")
}

// TestNarrowToClosureAddsConsumersAndCountsThem holds the judgment both scoped paths share.
//
// `--changed` and a named path are different questions with the same answer, and the answer is the
// part worth getting wrong only once: the files a caller pointed at are not sufficient, because a
// change to an exported type breaks its consumers and those findings vanish rather than appear.
//
// Demonstrated on the real tree before this function existed: giving one function an `any` return
// produced several new findings, most of them in a consumer two directories from the edit, and a
// run scoped to the edited file alone saw only the rest.
func TestNarrowToClosureAddsConsumersAndCountsThem(test *testing.T) {
	test.Parallel()
	ownInvocation := isolatedInvocation()
	graph, directory := buildNarrowFixtureGraph(test, map[string]string{
		"Producer.ts":  "export function value(): number {\n  return 1;\n}\n",
		"Consumer.ts":  "import { value } from './Producer';\nexport const doubled = value() * 2;\n",
		"Unrelated.ts": "export const alone = 1;\n",
	})

	producer := filepath.Join(directory, "Producer.ts")
	scope := formatScope{
		FileNames:          []string{producer},
		index:              map[string]struct{}{producer: {}},
		RequestDescription: "Producer.ts",
	}

	narrowed, files := narrowToClosure(ownInvocation, graph, scope, graph.ProjectFiles())

	names := narrowedNames(files)
	if !strings.Contains(names, "Consumer.ts") {
		test.Errorf("the consumer was not added to the scope: %s", names)
	}
	// The control. A closure that returned every project file would satisfy the assertion above, and
	// that is the shape the defect actually took when the reverse map had no edges.
	if strings.Contains(names, "Unrelated.ts") {
		test.Errorf("a file unrelated to the seed was in the scope: %s", names)
	}
	// One seed, one consumer, so exactly one file was added and the coverage line should say so.
	if narrowed.DependentCount != 1 {
		test.Errorf("the dependent count should be 1, got %d", narrowed.DependentCount)
	}
	if narrowed.Everything {
		test.Error("a scope well inside the limit reported itself as the whole tree")
	}
}

// TestNarrowToClosureFallsBackRatherThanTruncating holds the failure direction.
//
// Above the limit the honest answer is the whole tree. A truncated closure would be fast, silent,
// and wrong in the direction that hides findings, which is the one failure a fast path must not
// introduce, and it would look identical to a working scope from the coverage line.
func TestNarrowToClosureFallsBackRatherThanTruncating(test *testing.T) {
	test.Parallel()
	ownInvocation := isolatedInvocation()
	files := map[string]string{"Producer.ts": "export function value(): number {\n  return 1;\n}\n"}
	for index := 0; index <= program.DependentClosureLimit; index++ {
		name := filepath.Join("consumers", "Consumer"+itoaForTest(index)+".ts")
		files[name] = "import { value } from '../Producer';\nexport const used" +
			itoaForTest(index) + " = value();\n"
	}

	graph, directory := buildNarrowFixtureGraph(test, files)

	producer := filepath.Join(directory, "Producer.ts")
	scope := formatScope{
		FileNames:          []string{producer},
		index:              map[string]struct{}{producer: {}},
		RequestDescription: "Producer.ts",
	}

	narrowed, narrowedFiles := narrowToClosure(ownInvocation, graph, scope, graph.ProjectFiles())

	if !narrowed.Everything {
		test.Fatalf("a closure past the limit did not fall back to the whole tree: %d files", len(narrowedFiles))
	}
	if len(narrowedFiles) != len(graph.ProjectFiles()) {
		test.Errorf("the fallback returned %d files rather than the whole program's %d",
			len(narrowedFiles), len(graph.ProjectFiles()))
	}

	// The control: a leaf in the same program narrows normally, so the fallback is a response to the
	// closure's size rather than a function that always gives up.
	leaf := filepath.Join(directory, "consumers", "Consumer0.ts")
	leafScope := formatScope{
		FileNames:          []string{leaf},
		index:              map[string]struct{}{leaf: {}},
		RequestDescription: "Consumer0.ts",
	}
	if narrowedLeaf, _ := narrowToClosure(
		ownInvocation,
		graph,
		leafScope,
		graph.ProjectFiles(),
	); narrowedLeaf.Everything {
		test.Error("a leaf file's closure fell back to the whole tree")
	}
}

// TestNarrowToClosureLeavesAWholeTreeScopeAlone is the case a bare run takes, and it must cost
// nothing: no closure, no filtering, the same slice back.
func TestNarrowToClosureLeavesAWholeTreeScopeAlone(test *testing.T) {
	test.Parallel()
	ownInvocation := isolatedInvocation()
	graph, _ := buildNarrowFixtureGraph(test, map[string]string{
		"Producer.ts": "export function value(): number {\n  return 1;\n}\n",
	})

	projectFiles := graph.ProjectFiles()
	narrowed, files := narrowToClosure(ownInvocation, graph, formatScope{Everything: true}, projectFiles)

	if !narrowed.Everything || len(files) != len(projectFiles) {
		test.Errorf("a whole-tree scope was narrowed: everything=%v, %d files of %d",
			narrowed.Everything, len(files), len(projectFiles))
	}
	if narrowed.DependentCount != 0 {
		test.Errorf("a whole-tree scope reported %d dependents", narrowed.DependentCount)
	}
}

func itoaForTest(value int) string {
	if value == 0 {
		return "0"
	}
	digits := []byte{}
	remaining := value
	for remaining > 0 {
		digits = append([]byte{byte('0' + remaining%10)}, digits...)
		remaining /= 10
	}
	return string(digits)
}
