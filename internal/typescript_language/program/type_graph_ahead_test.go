package program_test

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The type graph begun ahead is the one the first fingerprint asked for would have made, whoever comes first.
func TestATypeGraphBegunAheadIsTheSameOne(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "target": "ES2022", "strict": true, "noEmit": true, ` +
			`"types": [] }, "include": ["./*.ts"] }`,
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
