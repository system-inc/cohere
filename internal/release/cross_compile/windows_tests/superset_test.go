package windows_tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/cross_compile/windows_tests"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// windowsDirectories are the directories `go list ./...` names a package in for windows at root, slash separated and
// relative to root, sorted. What that go list reads is recorded first (build_inputs.Record), so Go's test cache keys
// this test on it.
func windowsDirectories(test *testing.T, root string) []string {
	test.Helper()
	build_inputs.Record(test, root, "./...")
	// go changes into root itself, by -C, rather than being started there, since that start stats root and keys this
	// result on every entry added there (#z15hs2d).
	command := exec.Command("go", "-C", root, "list", "-e", "-pgo=off", "-f", "{{.Dir}}", "./...")
	command.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	output, listError := command.Output()
	if listError != nil {
		test.Fatalf("go list ./... for windows in %s: %v", root, listError)
	}
	// go list names each directory by its path with every symbolic link resolved, as a temporary directory's is.
	resolved, resolveError := filepath.EvalSymlinks(root)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	directories := []string{}
	for line := range strings.Lines(string(output)) {
		relative, relativeError := filepath.Rel(resolved, strings.TrimSpace(line))
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		directories = append(directories, filepath.ToSlash(relative))
	}
	if len(directories) == 0 {
		test.Fatalf("go list named no package for windows in %s, so the superset proves nothing", root)
	}
	slices.Sort(directories)
	return directories
}

// requireSuperset fails the test naming each directory go list names for windows at root that
// windows_tests.PackageDirectories leaves out, and returns both lists.
func requireSuperset(test *testing.T, root string) ([]string, []string) {
	test.Helper()
	walked, walkError := windows_tests.PackageDirectories(root)
	if walkError != nil {
		test.Fatal(walkError)
	}
	listed := windowsDirectories(test, root)
	for _, directory := range listed {
		if !slices.Contains(walked, directory) {
			test.Errorf("go list names a package for windows in %s, which windows_tests' walk leaves out, so it would "+
				"never be judged", directory)
		}
	}
	return walked, listed
}

// Every package go list names for windows in cohere's module is in windows_tests' walk (#hrk1t4h). It walks the
// module's root, so it runs only where TestEveryPackagesTestsTypeCheckForWindows uses the walk, with a verdict store
// (storeNamed).
func TestTheWalkHoldsEveryWindowsPackageOfTheModule(test *testing.T) {
	test.Parallel()
	if !storeNamed() {
		test.Skip(
			"NOT MEASURED: without a verdict store windows_tests type-checks ./... whole and never walks, so whether its walk holds every Windows package of the module goes unproven, and walking the root here would open it for nothing",
		)
	}
	root, rootError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if rootError != nil {
		test.Fatal(rootError)
	}
	walked, listed := requireSuperset(test, root)
	test.Logf("windows_tests' walk keys %d directories, of which go list names %d for windows", len(walked),
		len(listed))
}

// On a fixture of every kind of directory go's walk treats apart, the walk holds every package go list names, and the
// directories it keys beyond them are only those whose every Go file Windows leaves out (#hrk1t4h).
func TestTheWalkHoldsEveryWindowsPackageOfAFixture(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for _, pair := range [][2]string{
		{"go.mod", "module example.com/fixture\n\ngo 1.21\n"},
		{"a/a.go", "package a\n"},
		{"a/deeper/deeper.go", "package deeper\n"},
		{"a/only_test.go", "package a\n"},
		{"tests_only/x_test.go", "package tests_only\n"},
		{"unix_only/u_unix.go", "//go:build unix\n\npackage unix_only\n"},
		{".hidden/h.go", "package hidden\n"},
		{"_under/u.go", "package under\n"},
		{"a/testdata/t.go", "package t\n"},
		{"nested/go.mod", "module example.com/nested\n\ngo 1.21\n"},
		{"nested/n.go", "package nested\n"},
		{"no_go/readme.txt", "words\n"},
	} {
		file := filepath.Join(root, filepath.FromSlash(pair[0]))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(file, []byte(pair[1]), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	walked, listed := requireSuperset(test, root)
	beyond := []string{}
	for _, directory := range walked {
		if !slices.Contains(listed, directory) {
			beyond = append(beyond, directory)
		}
	}
	if !slices.Equal(beyond, []string{"unix_only"}) {
		test.Errorf("the walk keys %v beyond go list's %v, want only unix_only", beyond, listed)
	}
}
