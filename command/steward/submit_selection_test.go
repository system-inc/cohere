//go:build unix

package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// submit tests every package of the module but the fast tier's integrate-only packages and the heavy whole-tree
// readers, which it leaves to the job, saying them, and runs the light whole-tree readers among the rest: a package no
// import of the change reaches, as one whose test reads a changed file by path, is still tested, and Go's cache replays
// it when nothing it reads moved (the Go Square's cure on #3ckdkby).
func TestSubmitTestsEveryPackageButTheJobsOwn(test *testing.T) {
	test.Parallel()
	tested, left := submitTested([]string{".", "./internal/edit", "./internal/front_door",
		"./internal/go_language/load", "./internal/release/changelog", "./internal/testing/guard",
		"./internal/testing/guard/file_size"})
	want := []string{".", "./internal/edit", "./internal/release/changelog", "./internal/testing/guard",
		"./internal/testing/guard/file_size"}
	if !slices.Equal(tested, want) {
		test.Errorf("submit tests %q, want %q", tested, want)
	}
	if want := []string{"./internal/front_door", "./internal/go_language/load"}; !slices.Equal(left, want) {
		test.Errorf("submit left %q to the job, want %q", left, want)
	}
}

// submit's cohere checks the package of each Go file the change touches, a deleted one's included, so a sibling the
// change never touched is judged too, and each TypeScript file still in the tree, Adamic's `.a` as TypeScript; never a
// testdata folder or the compiler's submodule; and it leaves the Swift files to the job, named.
func TestSubmitsCohereChecksThePackagesTheChangeTouches(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for _, path := range []string{"alpha/alpha.go", "alpha/sibling.go", "beta/beta.go", "web/page.tsx", "web/dog.a",
		"alpha/testdata/input.go", "swift/Rule.swift", "notes.md", "root.go"} {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(path)), "x\n")
	}
	targets, swift := submitCohereTargets(root, []string{"alpha/alpha.go", "beta/gone.go", "web/page.tsx",
		"web/dog.a", "alpha/testdata/input.go", "swift/Rule.swift", "notes.md", "root.go", "web/gone.ts",
		"vanished/vanished.go", typescript_submodule.Path + "/tsc/x.go"})
	if want := []string{".", "alpha", "beta", "web/dog.a", "web/page.tsx"}; !slices.Equal(targets, want) {
		test.Errorf("cohere checks %q, want %q", targets, want)
	}
	if want := []string{"swift/Rule.swift"}; !slices.Equal(swift, want) {
		test.Errorf("cohere leaves %q to the job, want %q", swift, want)
	}
}
