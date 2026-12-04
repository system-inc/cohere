package windows_tests_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/release/cross_compile"
	"github.com/system-inc/cohere/internal/release/cross_compile/windows_tests"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// TestEveryPackagesTestsTypeCheckForWindows type-checks every package of the module for Windows, its tests
// included, so a test that cannot build there fails here and not on a Windows machine someone finally runs
// it on.
//
// Release targets prove only what ships: command/cohere's tests used a Unix-only stand-in binary for weeks
// without anything noticing, since only three named Windows tests run in release.yml (#tejf9bc). Windows
// alone, because it is the one shipped platform that is not Unix: a file a Unix build constraint keeps
// out of linux builds would also be kept out of darwin's, which every test run here already compiles.
//
// It judges per package through the verdict store, keyed by windows_tests.PackageKeys, and type-checks only the
// packages whose key moved, their imports from source; the reader's line says how many it judged and replayed of
// those covered (#hrk1t4h).
func TestEveryPackagesTestsTypeCheckForWindows(test *testing.T) {
	test.Parallel()

	if testing.Short() {
		test.Skip(
			"NOT MEASURED: -short skips type-checking the module's tests for Windows, so a test that no longer builds there would pass here",
		)
	}
	var windows release.Target
	for _, target := range release.Targets {
		if target.GoOperatingSystem == "windows" {
			windows = target
			break
		}
	}
	if windows.GoOperatingSystem == "" {
		test.Fatal("no release target is Windows, so there is nothing for this test to check against")
	}
	// The module root, four directories up from internal/release/cross_compile/windows_tests.
	root, rootError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if rootError != nil {
		test.Fatal(rootError)
	}
	directories, directoriesError := windows_tests.PackageDirectories(root)
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	if len(directories) == 0 {
		test.Fatalf("go's walk of %s found no package directory, so nothing would be checked", root)
	}
	covered, keysError := windows_tests.PackageKeys(root, directories)
	if keysError != nil {
		test.Fatal(keysError)
	}
	verdict_store.Judge(test, "windows_tests", windowsContext(test, root, windows), covered,
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			verdicts, problems := judgeForWindows(root, windows, fresh)
			if len(problems) > 0 {
				test.Errorf("the module's tests do not type-check for %s:\n%s", windows, strings.Join(problems, "\n"))
			}
			return verdicts
		})
}

// windowsContext is what a verdict of TestEveryPackagesTestsTypeCheckForWindows turns on outside the workspace
// directories its key holds (windows_tests.PackageKeys): the target, the toolchain the check is compared against
// (`GOVERSION`, `GOROOT`), the release this test binary was built with, and each go.work, go.mod, go.sum and
// go.work.sum file of the workspace, through which every module from outside it comes in
// (package_walk.MembershipLines).
func windowsContext(test *testing.T, root string, windows release.Target) []string {
	test.Helper()
	command := exec.Command("go", "env", "GOVERSION", "GOROOT")
	command.Dir = root
	output, goError := command.Output()
	if goError != nil {
		test.Fatalf("go env GOVERSION GOROOT: %v", goError)
	}
	values := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(values) != 2 {
		test.Fatalf("go env GOVERSION GOROOT answered %q, not two lines", output)
	}
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	membership, membershipError := package_walk.MembershipLines(workspace.Root, workspace.ModuleDirectories())
	if membershipError != nil {
		test.Fatal(membershipError)
	}
	return slices.Concat([]string{
		"target " + windows.String() + " CGO_ENABLED=0 with tests",
		"GOVERSION=" + values[0],
		"GOROOT=" + values[1],
		"runtime " + runtime.Version(),
	}, membership)
}

// judgeForWindows type-checks each of fresh's packages with its tests for windows, its imports from source, and
// returns those that passed and every problem. A directory go list names no package in for windows, since every Go
// file in it is left out by a build constraint, passes read by no reader: `./...` leaves it out the same way, and
// only a directory named alone is refused for it. Any other problem passes nothing, since an error in one package
// reaches every package that imports it.
func judgeForWindows(
	root string,
	windows release.Target,
	fresh []verdict_store.Covered,
) (verdict_store.Verdicts, []string) {
	patterns := make([]string, 0, len(fresh))
	excludedBy := map[string]string{}
	for _, file := range fresh {
		patterns = append(patterns, "./"+file.Path)
		excludedBy["build constraints exclude all Go files in "+filepath.Join(root, filepath.FromSlash(file.Path))] =
			file.Path
	}
	unread := []string{}
	problems := []string{}
	for _, problem := range cross_compile.TypeCheck(root, windows, true, patterns...) {
		if excluded, isExcluded := excludedDirectory(problem, excludedBy); isExcluded {
			unread = append(unread, excluded)
			continue
		}
		problems = append(problems, problem)
	}
	if len(problems) > 0 {
		return verdict_store.Verdicts{}, problems
	}
	passed := make([]string, 0, len(fresh))
	for _, file := range fresh {
		passed = append(passed, file.Path)
	}
	return verdict_store.Verdicts{Passed: passed, Unread: unread}, nil
}

// excludedDirectory is the directory a problem says build constraints leave every Go file out of, when it is one of
// excludedBy's, and whether it is: go list words it as that sentence after the package's own path and a colon.
func excludedDirectory(problem string, excludedBy map[string]string) (string, bool) {
	for sentence, directory := range excludedBy {
		if strings.HasSuffix(problem, sentence) {
			return directory, true
		}
	}
	return "", false
}
