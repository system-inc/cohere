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

// fixtureModule writes a module at a new directory whose p imports q and whose r imports nothing, r embedding
// data/x.txt, and returns the directory.
func fixtureModule(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeFixture(test, root,
		"go.mod", "module example.com/fixture\n\ngo 1.21\n",
		"q/q.go", "package q\n\nfunc Q() int { return 1 }\n",
		"q/notes.txt", "notes\n",
		"p/p.go", "package p\n\nimport \"example.com/fixture/q\"\n\nvar P = q.Q()\n",
		"r/r.go", "package r\n\nimport _ \"embed\"\n\n//go:embed data/x.txt\nvar R string\n",
		"r/data/x.txt", "data\n",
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
// it. A directory that goes away drops out of what is covered, so its verdict goes with it (#hrk1t4h).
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

// A fresh store gives the same verdicts as no store: every covered package judged, none replayed (#hrk1t4h).
//
// Not parallel: it sets the store's variables, which test.Setenv refuses in a parallel test.
func TestAFreshStoreJudgesAsNoStore(test *testing.T) {
	root := fixtureModule(test)
	directories, directoriesError := windows_tests.PackageDirectories(root)
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	covered, keysError := windows_tests.PackageKeys(root, directories)
	if keysError != nil {
		test.Fatal(keysError)
	}
	judge := func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
		verdicts, problems := judgeForWindows(root, fixtureWindows, fresh)
		if len(problems) > 0 {
			test.Errorf("problems %q", problems)
		}
		return verdicts
	}
	context := []string{"target " + fixtureWindows.String() + " fixture " + root}
	test.Setenv(verdict_store.StoreVariable, "")
	test.Setenv(verdict_store.PendingVariable, "")
	none := verdict_store.Judge(test, "windows_tests fixture without a store", context, covered, judge)
	test.Setenv(verdict_store.StoreVariable, test.TempDir())
	fresh := verdict_store.Judge(test, "windows_tests fixture with a fresh store", context, covered, judge)
	if none != fresh || fresh.Judged != len(covered) || fresh.Replayed != 0 {
		test.Errorf("without a store %+v, with a fresh one %+v, want both to judge all %d", none, fresh,
			len(covered))
	}
}
