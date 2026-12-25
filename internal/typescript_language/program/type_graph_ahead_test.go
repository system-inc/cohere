package program_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The type graph begun ahead is the one the first fingerprint asked for would have made, whoever comes first.
func TestATypeGraphBegunAheadIsTheSameOne(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "lib": ["ES2022"], "target": "ES2022", "strict": true, ` +
			`"noEmit": true, "types": [] }, "include": ["./*.ts"] }`,
		"a.ts":       "import { used } from './b';\n\nexport const again = used;\n",
		"b.ts":       "export const used = 1;\n",
		"globals.ts": "export {};\n\ndeclare global {\n    interface Everywhere {}\n}\n",
	})
	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"), CurrentDirectory: root,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		return graph
	}
	want := build().TypeFingerprints()
	if len(want) == 0 {
		test.Fatal("the project has no fingerprints, so this proves nothing")
	}
	for range 20 {
		graph := build()
		graph.StartTypeGraph()
		if !maps.Equal(graph.TypeFingerprints(), want) {
			test.Fatal("a type graph begun ahead gives other fingerprints")
		}
	}
}

// A graph let go of while its type graph is still being made, or before it has started, waits for it or ends it. A run
// that asks for no key and then fixes something does so, and the panic of reading a program that is gone, on a
// goroutine of its own, would end the process.
func TestAGraphLetGoWhileItsTypeGraphIsMadeEndsNothing(test *testing.T) {
	test.Parallel()
	const count = 40
	files := map[string]string{
		"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
			`"include": ["*.ts"]}`,
	}
	for index := range count {
		files[fmt.Sprintf("/project/file%d.ts", index)] = fmt.Sprintf(
			"import { held as other } from './file%d';\nexport const held = 1;\nexport const more = other;\n",
			(index+1)%count)
	}
	for _, wait := range []time.Duration{0, 20 * time.Microsecond, 200 * time.Microsecond, time.Millisecond} {
		for range 15 {
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
				FileSystem: program.NewMemoryFileSystem(files), Checkers: 2,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			graph.StartTypeGraph()
			// Longer each time, so some are let go of before the start and some in the middle.
			time.Sleep(wait)
			graph.LetGo()
			if !graph.IsLetGo() {
				test.Fatal("the graph still holds its program")
			}
		}
	}
}

// A graph let go of before anything asked for its fingerprints has none to give, and says so rather than answer from
// nothing, which would give every file the same key. One that was asked before still answers.
func TestAGraphLetGoGivesNoFingerprintItNeverMade(test *testing.T) {
	test.Parallel()
	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
			FileSystem: program.NewMemoryFileSystem(map[string]string{
				"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
					`"include": ["*.ts"]}`,
				"/project/file.ts": "export const held = 1;\n",
			}),
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		return graph
	}
	asked := build()
	want := asked.TypeFingerprints()
	asked.LetGo()
	if got := asked.TypeFingerprints(); len(want) == 0 || !maps.Equal(got, want) {
		test.Errorf("asked before and after its program went, a graph gives %v and %v", want, got)
	}

	never := build()
	never.LetGo()
	defer func() {
		if said := fmt.Sprint(recover()); !strings.Contains(said, "Graph.LetGo") {
			test.Errorf("a graph with no program and no fingerprints made says %q", said)
		}
	}()
	test.Errorf("a graph with no program and no fingerprints made gives %v", never.TypeFingerprints())
}
