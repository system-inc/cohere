package tagged_tests

import (
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// planted writes a package of test files into a temp directory and returns the directory's parent and its name.
func planted(test *testing.T, files map[string]string) (string, string) {
	test.Helper()
	root := test.TempDir()
	directory := filepath.Join(root, "probe")
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for name, source := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(source), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root, "probe"
}

// testFile is a _test.go source with a constraint line (none when empty) and one Test function.
func testFile(constraint string, name string) string {
	header := ""
	if constraint != "" {
		header = "//go:build " + constraint + "\n\n"
	}
	return header + "package probe\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {}\n"
}

// A tagged job runs exactly the tests of the files built only with its tag, judged as a real build of this machine
// judges them: the plain run holds `mytag && !race` and the -race run does not, `mytag || !race` is in the -race run
// alone, `mytag && !windows` is in both here, `mytag && windows` is in neither, and a file with no tag or only another
// one is never in a run.
func TestATaggedJobRunsExactlyTheTestsOfTheTaggedFiles(test *testing.T) {
	test.Parallel()
	if build.Default.GOOS == "windows" {
		test.Skip("the files below name windows as the one operating system a tagged file does not build on")
	}
	root, directory := planted(test, map[string]string{
		"tagged_test.go":          testFile("mytag", "TestTagged"),
		"both_test.go":            testFile("mytag && unix", "TestBoth"),
		"plain_test.go":           testFile("", "TestPlain"),
		"other_test.go":           testFile("unix", "TestOther"),
		"untagged_only_test.go":   testFile("!mytag", "TestUntaggedOnly"),
		"not_race_test.go":        testFile("mytag && !race", "TestNotRace"),
		"nowindows_test.go":       testFile("mytag && !windows", "TestNotWindows"),
		"windows_test.go":         testFile("mytag && windows", "TestWindows"),
		"not_race_or_tag_test.go": testFile("mytag || !race", "TestEitherWay"),
		"main_test.go":            "//go:build mytag\n\npackage probe\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {}\n",
	})
	row := Row{Directory: directory, Tag: "mytag"}
	plain, plainError := Run(root, row, false)
	if plainError != nil {
		test.Fatal(plainError)
	}
	if want := "^(TestBoth|TestNotRace|TestNotWindows|TestTagged)$"; plain != want {
		test.Errorf("the plain tagged run is %q, want %q", plain, want)
	}
	raced, racedError := Run(root, row, true)
	if racedError != nil {
		test.Fatal(racedError)
	}
	if want := "^(TestBoth|TestEitherWay|TestNotWindows|TestTagged)$"; raced != want {
		test.Errorf("the -race tagged run is %q, want %q", raced, want)
	}
}

// A row whose tag selects no test is refused, naming the row and the kind of job, in each job it would otherwise run
// having run nothing: a package with no tagged file, one whose only tagged file builds nowhere here, and one whose
// only tagged test is left out of the -race run.
func TestARowWhoseTagSelectsNoTestIsRefused(test *testing.T) {
	test.Parallel()
	if build.Default.GOOS == "windows" {
		test.Skip("the files below name windows as the one operating system a tagged file does not build on")
	}
	nothing, nothingDirectory := planted(test, map[string]string{"plain_test.go": testFile("", "TestPlain")})
	elsewhere, elsewhereDirectory := planted(
		test,
		map[string]string{"windows_test.go": testFile("mytag && windows", "TestWindows")},
	)
	notRace, notRaceDirectory := planted(
		test,
		map[string]string{"not_race_test.go": testFile("mytag && !race", "TestNotRace")},
	)
	for _, row := range []struct {
		name string
		root string
		row  Row
		race bool
		want string
	}{
		{"no tagged file", nothing, Row{Directory: nothingDirectory, Tag: "mytag"}, false, "selects no test"},
		{"a file that builds nowhere here", elsewhere, Row{Directory: elsewhereDirectory, Tag: "mytag"}, false,
			"selects no test"},
		{"only a test left out of -race", notRace, Row{Directory: notRaceDirectory, Tag: "mytag"}, true,
			"the -race job"},
	} {
		_, runError := Run(row.root, row.row, row.race)
		if runError == nil || !strings.Contains(runError.Error(), row.want) ||
			!strings.Contains(runError.Error(), row.row.Directory) || !strings.Contains(runError.Error(), "mytag") {
			test.Errorf("%s: the run was %v, want an error naming the row and %q", row.name, runError, row.want)
		}
	}
	if _, runError := Run(notRace, Row{Directory: notRaceDirectory, Tag: "mytag"}, false); runError != nil {
		test.Errorf("a test built with the tag and not under -race is in the plain run, got %v", runError)
	}
}

// The names of the files' tests are sorted and hold no helper or TestMain.
func TestNamesAreSortedTestFunctionsOnly(test *testing.T) {
	test.Parallel()
	root, directory := planted(test, map[string]string{
		"a_test.go": testFile("mytag", "TestB") + "\nfunc TestA(t *testing.T) {}\n\nfunc helper() {}\n",
	})
	names, namesError := Names(filepath.Join(root, directory), "mytag", false)
	if namesError != nil {
		test.Fatal(namesError)
	}
	if want := []string{"TestA", "TestB"}; !slices.Equal(names, want) {
		test.Errorf("the names are %v, want %v", names, want)
	}
}

// A test file is unbuilt on a machine when neither its package's untagged run nor one under a tag the package has a row
// for compiles it there: another system's, one needing the tag and another system, one under a tag another package has,
// and one for -race alone. A file that is gone is no test left out.
func TestAnUnbuiltTestFileIsOneNoRunCompiles(test *testing.T) {
	test.Parallel()
	root, directory := planted(test, map[string]string{
		"plain_test.go":         testFile("", "TestPlain"),
		"tagged_test.go":        testFile("mytag", "TestTagged"),
		"tagged_darwin_test.go": testFile("mytag", "TestTaggedDarwin"),
		"other_test.go":         testFile("othertag", "TestOther"),
		"race_test.go":          testFile("race", "TestRace"),
		"code_darwin.go":        "package probe\n",
	})
	files := []string{}
	for _, name := range []string{"plain_test.go", "tagged_test.go", "tagged_darwin_test.go", "other_test.go",
		"race_test.go", "code_darwin.go", "gone_darwin_test.go"} {
		files = append(files, directory+"/"+name)
	}
	rows := []Row{{Directory: directory, Tag: "mytag"}, {Directory: "elsewhere", Tag: "othertag"}}
	for system, want := range map[string][]string{
		"linux":  {"probe/tagged_darwin_test.go", "probe/other_test.go", "probe/race_test.go"},
		"darwin": {"probe/other_test.go", "probe/race_test.go"},
	} {
		unbuilt, unbuiltError := Unbuilt(root, files, rows, system, "arm64")
		if unbuiltError != nil || !slices.Equal(unbuilt, want) {
			test.Errorf("on %s, %v (%v) compile in no run, want %v", system, unbuilt, unbuiltError, want)
		}
	}
}
