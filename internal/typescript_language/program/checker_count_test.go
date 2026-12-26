package program_test

import (
	"context"
	"runtime"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A project whose type errors rest on which files share a checker has the same ones on a machine of any size. One file
// names a type thirty deep and another the same type sixty deep, which a checker works out only after the first
// (#wk5xs83). On one checker it's clean, which is what a count that followed the cores would say on a small machine.
//
// Not parallel: it changes the process's core count, which every build in the package may read.
func TestTheSameTypeErrorsOnAnyNumberOfCores(test *testing.T) {
	names := func(depth string) string {
		return "import type { Nest } from './grow';\n\n" +
			"export interface Holder {\n    readonly held: Nest<" + depth + ">;\n}\n"
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"grow.ts":       nestedFiles()["grow.ts"],
		"half.ts":       names("30"),
		"whole.ts":      names("60"),
	})
	errorsOn := func(checkers int) []string {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: checkers,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		return renderedFully(graph.AllDiagnosticParts(context.Background()).All())
	}
	if clean := errorsOn(1); len(clean) != 0 {
		test.Fatalf("on one checker the project has %v, so its errors don't rest on the count", clean)
	}
	cores := runtime.GOMAXPROCS(0)
	test.Cleanup(func() { runtime.GOMAXPROCS(cores) })
	var first []string
	for _, cores := range []int{12, 1, 2, 4, 16} {
		runtime.GOMAXPROCS(cores)
		errors := errorsOn(0)
		if first == nil {
			first = errors
		}
		if len(errors) == 0 || !slices.Equal(errors, first) {
			test.Errorf("on %d cores the project has %v, and on 12 %v", cores, errors, first)
		}
	}
}
