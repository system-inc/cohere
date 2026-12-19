package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// startingRepositoryRoot is a repository whose program holds Root.ts and the files of its submodule library/, which
// holds no tsconfig of its own, each file with one debugger statement that its own repository's settings report.
func startingRepositoryRoot(test *testing.T) string {
	test.Helper()
	return writeLibraryRepository(test,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		map[string]string{
			"Root.ts":                  debuggedSource,
			"library/Thing.ts":         debuggedSource,
			"library/source/Deeper.ts": debuggedSource,
		})
}

// A run started inside a nested repository whose files the program holds none of checked nothing, and fails saying
// so, naming the program's files it left out as outside the repository, never green over no file (#r1wsj43). The lint
// and the type check each end it so.
func TestARunStartedInsideANestedRepositoryTheProgramHoldsNothingOfFails(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		map[string]string{
			"tsconfig.json":    `{"compilerOptions": {"strict": true, "noEmit": true}, "files": ["Root.ts"]}`,
			"Root.ts":          "export const root = 1;\n",
			"library/Thing.ts": debuggedSource,
		})
	const want = "no files checked: 1 file excluded, outside nested repository library"
	for _, phase := range []string{"--lint", "--types"} {
		output, code := runCohereInProcess(test, filepath.Join(root, "library"), "--no-fix", phase)
		if code == 0 || !strings.Contains(output, want) {
			test.Errorf("%s: exit %d, want a failure saying %q:\n%s", phase, code, want, output)
		}
	}
}

// A root of a TypeScript program and a Go module, run from inside a submodule of it, narrows the TypeScript run to the
// submodule's files and lets the Go module's run judge its whole module, which it does not narrow yet. The footer
// names the Go run as one that judged its whole project, so the run never reads as covering only the submodule; a run
// started at the root names nothing (#r1wsj43).
func TestAGoProjectThatJudgedItsWholeModuleFromInsideASubmoduleIsNamed(test *testing.T) {
	test.Parallel()
	children := buildCohere(test)
	root := startingRepositoryRoot(test)
	writeTree(test, root, map[string]string{
		"service/" + goModuleMarker: "module example.com/service\n\ngo 1.27\n",
		"service/service.go":        "// Package service is one.\npackage service\n\n// Size is one.\nconst Size = 1\n",
	})
	environment := []string{goChildVariable + "="}
	run := func(directory string) string {
		test.Helper()
		output, _ := runInProcessAs(test, inProcessRun{children: children}, directory, environment,
			verboseArguments([]string{"--no-fix", "--no-cache", "--no-format"})...)
		return output
	}
	const segment = "⚠ service (Go) judged its whole project, not only library"
	if inside := run(filepath.Join(root, "library")); !strings.Contains(inside, segment) {
		test.Errorf("the run started in library/ does not say %q:\n%s", segment, inside)
	}
	if atRoot := run(root); strings.Contains(atRoot, "judged its whole project") {
		test.Errorf("the run started at the root named a project as judged whole:\n%s", atRoot)
	}
}
