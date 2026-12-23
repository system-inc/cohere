//go:build unix

package main

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
)

// A merge whose go.mod lacks a requirement that only go.work supplies is refused in go's own words, as #1689 would
// have been (#01ksfaj): the root module requires `one`, which requires `two`, and go.mod doesn't name `two`. go vet
// passes on it through the workspace. With `two` named, the preflight is clean, and so is one whose root module holds
// a package that doesn't load on its own, as cohere's own that import the compiler don't.
func TestThePreflightRefusesAGoModThatLoadsOnlyThroughTheWorkspace(test *testing.T) {
	test.Parallel()
	goPath := needs.Tool(test, "go", "the check runs go list itself")
	const requiresTwo = "\texample.com/two v1.0.0 // indirect\n"
	for _, row := range []struct {
		name     string
		required string
		more     map[string]string
		refused  bool
	}{
		{name: "a requirement go.mod lacks", refused: true},
		{name: "every requirement", required: requiresTwo},
		{name: "a package only the workspace loads", required: requiresTwo, more: map[string]string{
			"three/go.mod":   "module example.com/three\n\ngo 1.27\n",
			"three/three.go": "// Package three is in no requirement.\npackage three\n",
			"gamma/gamma.go": "// Package gamma is loaded through go.work.\npackage gamma\n\n" +
				"import _ \"example.com/three\"\n",
			"go.work": "go 1.27\n\nuse (\n\t.\n\t./one\n\t./three\n\t./two\n)\n",
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"go.work": "go 1.27\n\nuse (\n\t.\n\t./one\n\t./two\n)\n",
				"go.mod": "module example.com/fixture\n\ngo 1.27\n\nrequire (\n\texample.com/one v1.0.0\n" +
					row.required + ")\n\nreplace (\n\texample.com/one => ./one\n\texample.com/two => ./two\n)\n",
				"one/go.mod":   "module example.com/one\n\ngo 1.27\n\nrequire example.com/two v1.0.0\n",
				"one/one.go":   "// Package one needs two.\npackage one\n\nimport _ \"example.com/two\"\n",
				"two/go.mod":   "module example.com/two\n\ngo 1.27\n",
				"two/two.go":   "// Package two is needed by one.\npackage two\n",
				"beta/beta.go": "// Package beta needs one.\npackage beta\n\nimport _ \"example.com/one\"\n",
			}
			for path, contents := range row.more {
				files[path] = contents
			}
			fixture := newIntegrateJobFixture(test)
			fixture.commitOn(fixture.worktree("a"), files, "base: the fixture requires a module")
			ran := fixture.preflightOnly(preflightOnlyOffline(test, goPath, test.TempDir()),
				fixture.preflightOnlyArguments(fixture.git(fixture.repository, "rev-parse", "a"),
					preflightOnlyTitle)...)
			if !row.refused {
				if ran.exit != 0 || !strings.HasPrefix(ran.output, "preflight clean onto ") {
					test.Errorf("the preflight exited %d and said %q, want 0 and clean:\n%s", ran.exit, ran.output,
						ran.errors)
				}
				return
			}
			if ran.exit != 1 || ran.output != "" {
				test.Fatalf("the preflight exited %d and said %q, want 1 and nothing:\n%s", ran.exit, ran.output,
					ran.errors)
			}
			if want := "steward: the merge's go.mod doesn't load on its own: "; !strings.Contains(ran.errors, want) ||
				!strings.Contains(ran.errors, "\n  go: updates to go.mod needed") {
				test.Errorf("the preflight doesn't say %q and go's own words:\n%s", want, ran.errors)
			}
		})
	}
}
