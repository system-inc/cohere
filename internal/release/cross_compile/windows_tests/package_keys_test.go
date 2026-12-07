package windows_tests_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/cross_compile/windows_tests"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// fixtureWindows is the target the fixtures judge for, as the real test does.
var fixtureWindows = release.Target{GoOperatingSystem: "windows", GoArchitecture: "amd64"}

// writeFixture writes each path of pairs, a slash path below root then its contents, making its directories.
func writeFixture(test *testing.T, root string, pairs ...string) {
	test.Helper()
	for index := 0; index+1 < len(pairs); index += 2 {
		file := filepath.Join(root, filepath.FromSlash(pairs[index]))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(file, []byte(pairs[index+1]), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// fixtureModule writes a module at a new directory whose p imports q and whose r imports nothing, q holding a dot
// file and an underscore file go/build ignores, and r embedding all of data, a dot file included, and returns the
// directory.
func fixtureModule(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeFixture(test, root,
		"go.mod", "module example.com/fixture\n\ngo 1.21\n",
		"q/q.go", "package q\n\nfunc Q() int { return 1 }\n",
		"q/notes.txt", "notes\n",
		"q/.settings", "settings\n",
		"q/_draft.go", "package q\n",
		"p/p.go", "package p\n\nimport \"example.com/fixture/q\"\n\nvar P = q.Q()\n",
		"r/r.go", "package r\n\nimport \"embed\"\n\n//go:embed all:data\nvar R embed.FS\n",
		"r/data/x.txt", "data\n",
		"r/data/.hidden", "hidden\n",
	)
	return root
}

// keysOf are root's package directories keyed (windows_tests.PackageKeys), by directory.
func keysOf(test *testing.T, root string) map[string]string {
	test.Helper()
	directories, directoriesError := windows_tests.PackageDirectories(root)
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	covered, keysError := windows_tests.PackageKeys(root, directories)
	if keysError != nil {
		test.Fatal(keysError)
	}
	keys := map[string]string{}
	for _, file := range covered {
		keys[file.Path] = file.Digest
	}
	return keys
}

// moved are the directories whose keys differ between before and after, or that only one holds, sorted.
func moved(before map[string]string, after map[string]string) []string {
	differ := []string{}
	for directory, key := range after {
		if before[directory] != key {
			differ = append(differ, directory)
		}
	}
	for directory := range before {
		if _, kept := after[directory]; !kept {
			differ = append(differ, directory)
		}
	}
	slices.Sort(differ)
	return differ
}

// A package's key moves with anything its type-check could read in the workspace, and only with that: a Go file of
// its own or of a package it imports, a file of another kind in its directory, a file its `//go:embed` reaches below
// it, a dot file an `all:` pattern embeds included. The bytes of a file in its directory whose name starts with a dot
// or an underscore, which go/build ignores, move nothing, so a worktree's `.git` file is never read. A directory that
// goes away drops out of what is covered, so its verdict goes with it (#hrk1t4h).
func TestPackageKeysMoveWithWhatTheCheckReads(test *testing.T) {
	test.Parallel()
	for _, step := range []struct {
		name  string
		edit  []string
		gone  string
		moved []string
	}{
		{"an imported package's Go file moves its importers",
			[]string{"q/q.go", "package q\n\nfunc Q() int { return 2 }\n"}, "", []string{"p", "q"}},
		{"a file of another kind added to a directory moves it", []string{"q/q.s", "// assembly\n"}, "",
			[]string{"p", "q"}},
		{"a file of another kind edited in a directory moves it", []string{"q/notes.txt", "other notes\n"}, "",
			[]string{"p", "q"}},
		{"a file its embed reaches below it moves it", []string{"r/data/x.txt", "other\n"}, "", []string{"r"}},
		{"a dot file its all: embed reaches moves it", []string{"r/data/.hidden", "other\n"}, "", []string{"r"}},
		{"a dot file's bytes edited in a directory move nothing", []string{"q/.settings", "other settings\n"}, "",
			[]string{}},
		{"an underscore file's bytes edited in a directory move nothing",
			[]string{"q/_draft.go", "package q\n\nimport \"example.com/fixture/p\"\n"}, "", []string{}},
		{"a deleted directory drops out", nil, "r", []string{"r"}},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()
			root := fixtureModule(test)
			before := keysOf(test, root)
			if len(before) != 3 {
				test.Fatalf("the fixture keys %v, not its three packages", before)
			}
			writeFixture(test, root, step.edit...)
			if step.gone != "" {
				for _, file := range []string{"r/r.go", "r/data/x.txt"} {
					if removeError := os.Remove(filepath.Join(root, filepath.FromSlash(file))); removeError != nil {
						test.Fatal(removeError)
					}
				}
			}
			if got := moved(before, keysOf(test, root)); !slices.Equal(got, step.moved) {
				test.Errorf("moved %v, want %v", got, step.moved)
			}
		})
	}
}

// A module the workspace reaches only through a directory replace in a go.mod is keyed like one go.work uses: an edit
// inside it moves every package that imports it, though no walk covers its directory, which holds a module of its
// own (#hrk1t4h).
func TestAModuleReachedOnlyThroughAReplaceMovesItsImporters(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root,
		"go.mod", "module example.com/fixture\n\ngo 1.21\n\nrequire example.com/dependency v0.0.0\n\n"+
			"replace example.com/dependency => ./dependency\n",
		"p/p.go", "package p\n\nimport \"example.com/dependency/inner\"\n\nvar P = inner.Value\n",
		"r/r.go", "package r\n",
		"dependency/go.mod", "module example.com/dependency\n\ngo 1.21\n",
		"dependency/inner/inner.go", "package inner\n\nvar Value = 1\n",
	)
	before := keysOf(test, root)
	writeFixture(test, root, "dependency/inner/inner.go", "package inner\n\nvar Value = 2\n")
	if got := moved(before, keysOf(test, root)); !slices.Equal(got, []string{"p"}) {
		test.Errorf("an edit inside the replaced module moved %v, want p", got)
	}
}

// keysAndModulesError are the errors PackageKeys and ModuleDirectories return for root, which PackageDirectories must
// read whole.
func keysAndModulesError(test *testing.T, root string) (error, error) {
	test.Helper()
	directories, directoriesError := windows_tests.PackageDirectories(root)
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	_, keysError := windows_tests.PackageKeys(root, directories)
	_, modulesError := windows_tests.ModuleDirectories(root)
	return keysError, modulesError
}

// A workspace go builds from a vendor directory is refused by name, by PackageKeys and ModuleDirectories alike: go
// reads the vendor directory beside root's go.work, or beside its go.mod without one, and builds every import from
// outside the workspace from it, from files no key holds, so a change there would replay a stale pass. go vendors
// there with or without a vendor/modules.txt, as cmd/go/internal/modload/init.go's setDefaultBuildMod reads in
// go1.27.4 (#kzqy12n).
func TestAWorkspaceGoBuildsFromAVendorDirectoryIsRefused(test *testing.T) {
	test.Parallel()
	vendored := "package x\n\nvar X = 1\n"
	for _, step := range []struct {
		name    string
		fixture []string
	}{
		{"a module's vendor/modules.txt", []string{
			"vendor/modules.txt", "# example.com/x v1.0.0\n## explicit\nexample.com/x\n",
			"vendor/example.com/x/x.go", vendored,
		}},
		{"a module's vendor directory without modules.txt", []string{"vendor/example.com/x/x.go", vendored}},
		{"a workspace's vendor/modules.txt beside its go.work", []string{
			"go.work", "go 1.21\n\nuse .\n",
			"vendor/modules.txt", "## workspace\n# example.com/x v1.0.0\n## explicit\nexample.com/x\n",
			"vendor/example.com/x/x.go", vendored,
		}},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()
			root := fixtureModule(test)
			writeFixture(test, root, step.fixture...)
			keysError, modulesError := keysAndModulesError(test, root)
			vendor := filepath.Join(root, "vendor")
			for _, refusal := range []struct {
				name  string
				error error
			}{{"PackageKeys", keysError}, {"ModuleDirectories", modulesError}} {
				if refusal.error == nil || !strings.Contains(refusal.error.Error(), vendor) {
					test.Errorf("%s answered %v, want a refusal naming %s", refusal.name, refusal.error, vendor)
				}
			}
		})
	}
}

// A vendor directory go doesn't build from is no refusal: one in a module go.work uses, since in workspace mode go
// reads only the one beside go.work, and one below a package directory, since go reads only the main module's
// (#kzqy12n).
func TestAVendorDirectoryGoDoesNotBuildFromIsNoRefusal(test *testing.T) {
	test.Parallel()
	for _, step := range []struct {
		name    string
		fixture []string
	}{
		{"a used module's vendor/modules.txt", []string{
			"go.work", "go 1.21\n\nuse (\n\t.\n\t./used\n)\n",
			"used/go.mod", "module example.com/used\n\ngo 1.21\n",
			"used/vendor/modules.txt", "# example.com/x v1.0.0\n## explicit\nexample.com/x\n",
		}},
		{"a package directory's vendor/modules.txt", []string{
			"q/vendor/modules.txt", "# example.com/x v1.0.0\n## explicit\nexample.com/x\n",
		}},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()
			root := fixtureModule(test)
			writeFixture(test, root, step.fixture...)
			keysError, modulesError := keysAndModulesError(test, root)
			if keysError != nil || modulesError != nil {
				test.Errorf("PackageKeys answered %v and ModuleDirectories %v, want neither refused", keysError,
					modulesError)
			}
		})
	}
}

// ModuleDirectories are the directories of every module go.work uses and every module a directory replace in one of
// their go.mod files points into, sorted, each once, read from the module files alone (#hrk1t4h).
func TestModuleDirectoriesAreEveryModuleTheWorkspaceHolds(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	replace := "require example.com/shared v0.0.0\n\nreplace example.com/shared => "
	writeFixture(test, root,
		"go.work", "go 1.21\n\nuse (\n\t.\n\t./used\n)\n",
		"go.mod", "module example.com/fixture\n\ngo 1.21\n\n"+replace+"./shared\n",
		"used/go.mod", "module example.com/used\n\ngo 1.21\n\n"+replace+"../shared\n",
		"shared/go.mod", "module example.com/shared\n\ngo 1.21\n",
		"unused/go.mod", "module example.com/unused\n\ngo 1.21\n",
	)
	directories, directoriesError := windows_tests.ModuleDirectories(root)
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	if want := []string{".", "shared", "used"}; !slices.Equal(directories, want) {
		test.Errorf("module directories %v, want %v", directories, want)
	}
}

// A planted Windows-only break in one changed file is red: it moves the keys of its package and every package that
// imports it, so they are judged again, and the judging fails them, while a package it doesn't reach passes (#hrk1t4h).
func TestAPlantedWindowsBreakIsJudgedAgainAndFails(test *testing.T) {
	test.Parallel()
	root := fixtureModule(test)
	before := keysOf(test, root)
	writeFixture(test, root, "q/broken_windows.go", "package q\n\nvar broken int = \"text\"\n")
	after := keysOf(test, root)
	fresh := moved(before, after)
	if !slices.Equal(fresh, []string{"p", "q"}) {
		test.Fatalf("the planted break moved %v, want p and q", fresh)
	}
	covered := []verdict_store.Covered{}
	for _, directory := range fresh {
		covered = append(covered, verdict_store.Covered{Path: directory, Digest: after[directory]})
	}
	verdicts, problems := judgeForWindows(root, fixtureWindows, covered)
	if len(verdicts.Passed) > 0 || !strings.Contains(strings.Join(problems, "\n"), "broken_windows.go") {
		test.Errorf("judging the moved packages passed %v with problems %q, want none passed and the break named",
			verdicts.Passed, problems)
	}
	untouched, untouchedProblems := judgeForWindows(root, fixtureWindows,
		[]verdict_store.Covered{{Path: "r", Digest: after["r"]}})
	if len(untouchedProblems) > 0 || !slices.Equal(untouched.Passed, []string{"r"}) {
		test.Errorf("judging r, which the break doesn't reach, passed %v with problems %q", untouched.Passed,
			untouchedProblems)
	}
}

// A directory every Go file of which Windows leaves out passes read by no reader, as `./...` leaves it out, rather
// than failing as go list fails it when it is named alone (#hrk1t4h).
func TestADirectoryWindowsLeavesOutPassesReadByNoReader(test *testing.T) {
	test.Parallel()
	root := fixtureModule(test)
	writeFixture(test, root, "u/u_unix.go", "//go:build unix\n\npackage u\n")
	verdicts, problems := judgeForWindows(root, fixtureWindows, []verdict_store.Covered{
		{Path: "u", Digest: strings.Repeat("a", 64)},
		{Path: "q", Digest: strings.Repeat("b", 64)},
	})
	if len(problems) > 0 {
		test.Fatalf("problems %q", problems)
	}
	if !slices.Equal(verdicts.Passed, []string{"u", "q"}) || !slices.Equal(verdicts.Unread, []string{"u"}) {
		test.Errorf("passed %v and read by no reader %v, want u and q passed and u read by none", verdicts.Passed,
			verdicts.Unread)
	}
}

// A fresh store judges a fixture as the path without a store does: both pass a clean fixture, and both fail one with a
// planted Windows-only break, naming its file. The fresh store judges every package it covers and replays none
// (#hrk1t4h). Both judge what the walk lists, through judgeForWindows, so this pins the two paths to one verdict; that
// the walk holds every package go list names is the superset tests' to prove (#7k9v4mx).
//
// Not parallel: it sets the store's variables, which test.Setenv refuses in a parallel test.
func TestAFreshStoreJudgesAsNoStore(test *testing.T) {
	for _, step := range []struct {
		name   string
		plant  []string
		broken string
	}{
		{"a clean fixture", nil, ""},
		{"a planted Windows-only break", []string{"q/broken_windows.go", "package q\n\nvar broken int = \"text\"\n"},
			"broken_windows.go"},
	} {
		// Not parallel: each step sets the store's variables, which test.Setenv refuses in a parallel test.
		test.Run(step.name, func(test *testing.T) {
			root := fixtureModule(test)
			writeFixture(test, root, step.plant...)
			without := judgeWithoutStore(test, root, fixtureWindows)
			test.Setenv(verdict_store.StoreVariable, test.TempDir())
			test.Setenv(verdict_store.PendingVariable, "")
			count, with := judgeWithStore(test, "windows_tests fixture, "+step.name, root, fixtureWindows)
			for _, path := range []struct {
				name     string
				problems []string
			}{{"without a store", without}, {"with a fresh store", with}} {
				named := strings.Contains(strings.Join(path.problems, "\n"), "broken_windows.go")
				if (step.broken == "" && len(path.problems) > 0) || (step.broken != "" && !named) {
					test.Errorf("%s the fixture's problems are %q, want them to name %q", path.name, path.problems,
						step.broken)
				}
			}
			if count.Judged != count.Covered || count.Covered != 3 || count.Replayed != 0 {
				test.Errorf("a fresh store counted %+v, want all three packages judged and none replayed", count)
			}
		})
	}
}
