package windows_tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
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
// Both paths list what they judge by go's walk of the module (packageDirectories), which opens its root, since this
// reader judges the whole tree either way. Without a verdict store it type-checks every listed package
// (judgeWithoutStore). With one it judges per package through the store (judgeWithStore), and type-checks only the
// packages whose key moved, their imports from source; the reader's line says how many it judged and replayed of
// those covered (#hrk1t4h, #7k9v4mx).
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
	if !storeNamed() {
		if problems := judgeWithoutStore(test, root, windows); len(problems) > 0 {
			test.Fatalf("the module's tests do not type-check for %s:\n%s", windows, strings.Join(problems, "\n"))
		}
		return
	}
	if _, problems := judgeWithStore(test, "windows_tests", root, windows); len(problems) > 0 {
		test.Errorf("the module's tests do not type-check for %s:\n%s", windows, strings.Join(problems, "\n"))
	}
}

// storeNamed reports whether this run was handed a verdict store, through either of its variables, which picks the
// per-package path over the whole one. Both open the module's root, so steward's whole_tree_readers.Readers names
// windows_tests and its walker check finds the root opened whether a run carries a store, as the integrate job's does,
// or none, as a proof's does (#7k9v4mx).
func storeNamed() bool {
	return os.Getenv(verdict_store.StoreVariable) != "" || os.Getenv(verdict_store.PendingVariable) != ""
}

// judgeWithoutStore is every problem of type-checking every package of the module at root with its tests for
// windows, the path TestEveryPackagesTestsTypeCheckForWindows takes without a store: every directory go's walk could
// name a package in (packageDirectories), each named to go list by its path and judged as the store path judges a
// fresh one (judgeForWindows), so a package the check never reached is a problem, never passed over unseen.
func judgeWithoutStore(test *testing.T, root string, windows release.Target) []string {
	test.Helper()
	directories := packageDirectories(test, root)
	everyOne := make([]verdict_store.Covered, 0, len(directories))
	for _, directory := range directories {
		everyOne = append(everyOne, verdict_store.Covered{Path: directory})
	}
	_, problems := judgeForWindows(root, windows, everyOne)
	return problems
}

// packageDirectories are the package directories of the module at root, as windows_tests.PackageDirectories walks
// them, which opens root, and fails the test when the walk fails or finds none, since then nothing would be checked.
func packageDirectories(test *testing.T, root string) []string {
	test.Helper()
	directories, directoriesError := windows_tests.PackageDirectories(root)
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	if len(directories) == 0 {
		test.Fatalf("go's walk of %s found no package directory, so nothing would be checked", root)
	}
	return directories
}

// judgeWithStore is the path TestEveryPackagesTestsTypeCheckForWindows takes with a store: every package directory of
// the module at root (windows_tests.PackageDirectories), keyed by windows_tests.PackageKeys, judged as reader through
// the verdict store, which type-checks for windows only the packages whose pass it can't replay. It returns the
// store's count and every problem of those it judged, which the caller fails on.
func judgeWithStore(
	test *testing.T,
	reader string,
	root string,
	windows release.Target,
) (verdict_store.Count, []string) {
	test.Helper()
	covered, keysError := windows_tests.PackageKeys(root, packageDirectories(test, root))
	if keysError != nil {
		test.Fatal(keysError)
	}
	problems := []string{}
	count := verdict_store.Judge(test, reader, windowsContext(test, root, windows), covered,
		func(_ *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			verdicts, freshProblems := judgeForWindows(root, windows, fresh)
			problems = freshProblems
			return verdicts
		})
	return count, problems
}

// windowsContext is what a verdict of TestEveryPackagesTestsTypeCheckForWindows turns on outside the workspace
// directories its key holds (windows_tests.PackageKeys): the target, the toolchain the check is compared against
// (`GOVERSION`, `GOROOT`), the release this test binary was built with, and each go.work, go.mod, go.sum and
// go.work.sum file of the workspace, through which every module from outside it comes in
// (package_walk.MembershipLines over windows_tests.ModuleDirectories, which runs no git).
func windowsContext(test *testing.T, root string, windows release.Target) []string {
	test.Helper()
	// go changes into root itself, by -C, rather than being started there, since that start stats root and keys this
	// result on every entry added there (#z15hs2d). PWD names root, as a start there would set it.
	command := exec.Command("go", "-C", root, "env", "GOVERSION", "GOROOT")
	command.Env = append(os.Environ(), "PWD="+root)
	output, goError := command.Output()
	if goError != nil {
		test.Fatalf("go env GOVERSION GOROOT: %v", goError)
	}
	values := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(values) != 2 {
		test.Fatalf("go env GOVERSION GOROOT answered %q, not two lines", output)
	}
	moduleDirectories, modulesError := windows_tests.ModuleDirectories(root)
	if modulesError != nil {
		test.Fatal(modulesError)
	}
	membership, membershipError := package_walk.MembershipLines(root, moduleDirectories)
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

// With neither of the store's variables set the gate reads no store, so TestEveryPackagesTestsTypeCheckForWindows
// takes the whole path, and either variable alone takes the per-package path (#hrk1t4h).
//
// Not parallel: it sets the store's variables, which test.Setenv refuses in a parallel test.
func TestTheGateReadsNoStoreWithoutEitherVariable(test *testing.T) {
	for _, step := range []struct {
		store   string
		pending string
		named   bool
	}{
		{"", "", false},
		{filepath.Join(test.TempDir(), "store"), "", true},
		{"", filepath.Join(test.TempDir(), "pending"), true},
	} {
		test.Setenv(verdict_store.StoreVariable, step.store)
		test.Setenv(verdict_store.PendingVariable, step.pending)
		if got := storeNamed(); got != step.named {
			test.Errorf("with %s=%q and %s=%q the gate says a store is named %t, want %t", verdict_store.StoreVariable,
				step.store, verdict_store.PendingVariable, step.pending, got, step.named)
		}
	}
}
