package typescript_submodule

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// movedPath is where the move under libraries/typescript holds the compiler, the layout a tree read from now on may
// hold beside Path.
const movedPath = "libraries/typescript"

// TestMain gives every git this package's tests start, PathAt's among them, a configuration of its own: none of the
// machine's, so the tests read only the repositories they make.
func TestMain(suite *testing.M) {
	for _, setting := range [][2]string{{"GIT_CONFIG_GLOBAL", os.DevNull}, {"GIT_CONFIG_NOSYSTEM", "1"}} {
		if setError := os.Setenv(setting[0], setting[1]); setError != nil {
			panic(setError)
		}
	}
	os.Exit(suite.Run())
}

// gitmodules is a `.gitmodules` naming the compiler at path, cloned from url.
func gitmodules(path string, url string) string {
	return "[submodule \"TypeScript\"]\n\tpath = " + path + "\n\turl = " + url + "\n\tbranch = adamic\n"
}

// In finds the compiler by its url in either layout, over https or ssh, with or without `.git`, whatever its entry is
// named and wherever it sits in the file, its values quoted or not, and refuses a file that names it nowhere, twice,
// or with no path.
func TestInFindsTheCompilerByItsUrl(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		gitmodules string
		want       Submodule
		refusal    string
	}{
		{
			"this tree's layout, over https with .git",
			gitmodules("TypeScript", "https://github.com/system-inc/TypeScript.git"),
			Submodule{Path: "TypeScript", Url: "https://github.com/system-inc/TypeScript.git"},
			"",
		},
		{
			"the moved layout, over https without .git",
			gitmodules(movedPath, "https://github.com/system-inc/TypeScript"),
			Submodule{Path: movedPath, Url: "https://github.com/system-inc/TypeScript"},
			"",
		},
		{
			"the moved layout, over ssh with .git",
			gitmodules(movedPath+"/", "git@github.com:system-inc/TypeScript.git"),
			Submodule{Path: movedPath, Url: "git@github.com:system-inc/TypeScript.git"},
			"",
		},
		{
			"this tree's layout, over ssh without .git, after another submodule and named otherwise",
			"[submodule \"libraries/other\"]\n\tpath = libraries/other\n" +
				"\turl = https://github.com/someone/other.git\n" +
				"[submodule \"compiler\"]\n\tpath = TypeScript\n\turl = git@github.com:system-inc/TypeScript\n",
			Submodule{Path: "TypeScript", Url: "git@github.com:system-inc/TypeScript"},
			"",
		},
		{
			"quoted, with a comment and keys in capitals",
			"[Submodule \"TypeScript\"]\n\tPath = \"" + movedPath + "\" # the compiler\n" +
				"\tURL = \"https://github.com/microsoft/TypeScript.git\" ; upstream\n",
			Submodule{Path: movedPath, Url: "https://github.com/microsoft/TypeScript.git"},
			"",
		},
		{
			"a repository whose name only ends in TypeScript",
			"[submodule \"other\"]\n\tpath = other\n\turl = https://github.com/someone/NotTypeScript.git\n",
			Submodule{},
			"names no submodule",
		},
		{
			"a url that names no repository",
			"[submodule \"TypeScript\"]\n\tpath = TypeScript\n\turl = https://github.com/\n",
			Submodule{},
			"names no submodule",
		},
		{"empty", "", Submodule{}, "names no submodule"},
		{
			"two",
			"[submodule \"a\"]\n\tpath = a\n\turl = ../TypeScript.git\n[submodule \"b\"]\n\tpath = b\n" +
				"\turl = ../TypeScript\n",
			Submodule{},
			"names 2 submodules",
		},
		{
			"no path",
			"[submodule \"TypeScript\"]\n\turl = https://github.com/system-inc/TypeScript.git\n",
			Submodule{},
			"with no path",
		},
		{
			"a path climbing out of the tree",
			gitmodules("../../outside", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no path inside the tree",
		},
		{
			"a path climbing out midway",
			gitmodules("libraries/../../outside", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no path inside the tree",
		},
		{
			"an absolute path",
			gitmodules("/var/lib/loom", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no path inside the tree",
		},
		{
			"a path with a dot element",
			gitmodules("libraries/./typescript", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no path inside the tree",
		},
		{
			"a path with a backslash, escaped as .gitmodules writes one",
			gitmodules(`libraries\\typescript`, "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no path inside the tree",
		},
		{
			"a path read as a flag",
			gitmodules("-typescript", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no path inside the tree",
		},
	} {
		got, inError := In(testCase.gitmodules)
		switch {
		case testCase.refusal == "" && inError != nil:
			test.Errorf("%s: refused: %v", testCase.name, inError)
		case testCase.refusal != "" && (inError == nil || !strings.Contains(inError.Error(), testCase.refusal)):
			test.Errorf("%s: read %+v, %v; want a refusal saying %q", testCase.name, got, inError, testCase.refusal)
		case got != testCase.want:
			test.Errorf("%s: read %+v, want %+v", testCase.name, got, testCase.want)
		}
	}
}

// InDirectory reads a checkout's own `.gitmodules` file, in either layout, reads one with none at Path, and refuses
// one that names the compiler nowhere.
func TestInDirectoryReadsTheCheckoutsOwnFile(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		gitmodules *string
		want       string
		refusal    string
	}{
		{"this tree's layout", new(gitmodules("TypeScript", "https://github.com/system-inc/TypeScript.git")),
			"TypeScript", ""},
		{"the moved layout", new(gitmodules(movedPath, "https://github.com/system-inc/TypeScript.git")), movedPath,
			""},
		{"no .gitmodules", nil, Path, ""},
		{"another submodule alone", new(gitmodules("other", "https://github.com/someone/other.git")), "",
			"names no submodule"},
	} {
		directory := test.TempDir()
		if testCase.gitmodules != nil {
			if writeError := os.WriteFile(filepath.Join(directory, ".gitmodules"), []byte(*testCase.gitmodules),
				0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		got, readError := InDirectory(directory)
		switch {
		case testCase.refusal == "" && (readError != nil || got != testCase.want):
			test.Errorf("%s: read %q, %v; want %q", testCase.name, got, readError, testCase.want)
		case testCase.refusal != "" && (readError == nil || !strings.Contains(readError.Error(), testCase.refusal)):
			test.Errorf("%s: read %q, %v; want a refusal saying %q", testCase.name, got, readError, testCase.refusal)
		}
	}
}

// PathAt reads each commit's own .gitmodules, so a repository whose history moves the compiler answers TypeScript at
// the commit before the move and libraries/typescript at the commit of it; a commit with no .gitmodules reads Path,
// and one whose .gitmodules names no compiler, or a commit the repository lacks, is refused.
func TestPathAtReadsEachCommitsOwnLayout(test *testing.T) {
	test.Parallel()

	repository := test.TempDir()
	git := func(arguments ...string) string {
		test.Helper()
		command := exec.Command("git", append([]string{"-C", repository}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		var standardError bytes.Buffer
		command.Stderr = &standardError
		output, runError := command.Output()
		if runError != nil {
			test.Fatalf("git %s: %v: %s", strings.Join(arguments, " "), runError, standardError.String())
		}
		return strings.TrimSpace(string(output))
	}
	write := func(contents string) {
		test.Helper()
		if writeError := os.WriteFile(filepath.Join(repository, ".gitmodules"), []byte(contents),
			0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	git("init", "-q")
	git("config", "maintenance.auto", "false")
	git("config", "gc.auto", "0")
	git("commit", "-q", "--allow-empty", "-m", "nothing pinned")
	unpinned := git("rev-parse", "HEAD")
	write(gitmodules("TypeScript", "https://github.com/system-inc/TypeScript.git"))
	git("add", ".gitmodules")
	git("commit", "-q", "-m", "the compiler at TypeScript")
	before := git("rev-parse", "HEAD")
	write(gitmodules(movedPath, "git@github.com:system-inc/TypeScript.git"))
	git("commit", "-q", "-am", "the move")
	moved := git("rev-parse", "HEAD")
	write(gitmodules("other", "https://github.com/someone/other.git"))
	git("commit", "-q", "-am", "no compiler")
	none := git("rev-parse", "HEAD")

	for _, testCase := range []struct {
		commit string
		want   string
	}{{before, "TypeScript"}, {moved, movedPath}, {unpinned, Path}} {
		if got, pathAtError := PathAt(repository, testCase.commit); pathAtError != nil || got != testCase.want {
			test.Errorf("at %s: read %q, %v; want %q", testCase.commit, got, pathAtError, testCase.want)
		}
	}
	for _, refused := range []string{none, strings.Repeat("0", 40)} {
		if got, pathAtError := PathAt(repository, refused); pathAtError == nil {
			test.Errorf("at %s: read %q, want a refusal", refused, got)
		}
	}
}
