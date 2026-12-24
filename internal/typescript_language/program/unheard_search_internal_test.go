package program

import (
	"context"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A search that can't say which files the walk needs told fails the walk. Taken for one that found none, it would leave
// a rule judging by types the checker gave up on, and nothing would say so.
func TestAFailedSearchForUnheardFilesFailsTheWalk(test *testing.T) {
	test.Parallel()
	build := func(name string) *Graph {
		test.Helper()
		graph, buildError := Build(Options{
			ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project", Checkers: 2,
			FileSystem: NewMemoryFileSystem(map[string]string{
				"/project/tsconfig.json": `{"compilerOptions": {"noEmit": true, "types": []}, "include": ["*.ts"]}`,
				"/project/" + name:       "// @ts-nocheck\nexport const held = 1;\n",
				"/project/also" + name:   "export const also = 1;\n",
			}),
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		return graph
	}
	graph, other := build("one.ts"), build("two.ts")
	// Another program's search, which holds none of the files this walk names.
	graph.unheard = unheardFilesOf(other)
	if len(graph.unheard.files) == 0 {
		test.Fatal("the other program has no unheard file, so this proves nothing")
	}
	typed, entryError := rule.EntryOf(rule.Registration[rule.NoOptions]{Rule: rule.Rule[rule.NoOptions]{
		Name: "test-typed", NeedsTypeChecker: true, TypeReach: rule.TypeReachShapes,
		Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
	}})
	if entryError != nil {
		test.Fatal(entryError)
	}
	_, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), []rule.Entry{typed})
	if walkError == nil || !strings.Contains(walkError.Error(), "finding the files the walk reaches") {
		test.Errorf("a walk whose search failed ends with %v", walkError)
	}
}
