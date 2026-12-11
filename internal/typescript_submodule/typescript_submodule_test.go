package typescript_submodule

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// formerPath is where commits before the move under libraries/typescript_go hold the compiler, the layout a tree read
// from one of them holds beside Path.
const formerPath = "TypeScript"

// TestMain gives every git this package's tests start, PathAt's among them, a configuration of its own: none of the
// machine's, so the tests read only the repositories they make. Nor does any go child read the machine's Go
// configuration: it builds into a cache of the process's own with no cache program, no `GOFLAGS` and no go env file
// (own_go_cache).
func TestMain(suite *testing.M) {
	for _, setting := range [][2]string{{"GIT_CONFIG_GLOBAL", os.DevNull}, {"GIT_CONFIG_NOSYSTEM", "1"}} {
		if setError := os.Setenv(setting[0], setting[1]); setError != nil {
			panic(setError)
		}
	}
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		panic(goCacheError)
	}
	code := suite.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	os.Exit(code)
}

// gitmodules is a `.gitmodules` naming the compiler at path, cloned from url.
func gitmodules(path string, url string) string {
	return "[submodule \"TypeScript\"]\n\tpath = " + path + "\n\turl = " + url + "\n\tbranch = adamic\n"
}

// In finds the compiler by its url in either layout, over https or ssh, with or without `.git`, whatever its entry is
// named and wherever it sits in the file, its values quoted or not, reading the file as git reads it, and refuses a
// file that names it nowhere, twice, with no path or a path said twice, or at a path that is no plain path in the
// tree.
func TestInFindsTheCompilerByItsUrl(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		gitmodules string
		want       Submodule
		refusal    string
	}{
		{
			"the former layout, over https with .git",
			gitmodules(formerPath, "https://github.com/system-inc/TypeScript.git"),
			Submodule{Path: formerPath, Url: "https://github.com/system-inc/TypeScript.git"},
			"",
		},
		{
			"this tree's layout, over https without .git",
			gitmodules(Path, "https://github.com/system-inc/TypeScript"),
			Submodule{Path: Path, Url: "https://github.com/system-inc/TypeScript"},
			"",
		},
		{
			"this tree's layout, over ssh with .git",
			gitmodules(Path+"/", "git@github.com:system-inc/TypeScript.git"),
			Submodule{Path: Path, Url: "git@github.com:system-inc/TypeScript.git"},
			"",
		},
		{
			"the former layout, over ssh without .git, after another submodule and named otherwise",
			"[submodule \"libraries/other\"]\n\tpath = libraries/other\n" +
				"\turl = https://github.com/someone/other.git\n" +
				"[submodule \"compiler\"]\n\tpath = TypeScript\n\turl = git@github.com:system-inc/TypeScript\n",
			Submodule{Path: formerPath, Url: "git@github.com:system-inc/TypeScript"},
			"",
		},
		{
			"quoted, with a comment and keys in capitals",
			"[Submodule \"TypeScript\"]\n\tPath = \"" + Path + "\" # the compiler\n" +
				"\tURL = \"https://github.com/microsoft/TypeScript.git\" ; upstream\n",
			Submodule{Path: Path, Url: "https://github.com/microsoft/TypeScript.git"},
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
			"no plain path",
		},
		{
			"a path climbing out midway",
			gitmodules("libraries/../../outside", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"an absolute path",
			gitmodules("/var/lib/loom", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path with a dot element",
			gitmodules("libraries/./typescript", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path with a backslash, escaped as .gitmodules writes one",
			gitmodules(`libraries\\typescript`, "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path read as a flag",
			gitmodules("-typescript", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path with a glob character",
			gitmodules("a*", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path through a repository's own directory, in any case",
			gitmodules("x/.GIT/y", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path holding a tab",
			gitmodules(`"Type\tScript"`, "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path ending in a newline",
			gitmodules(`"TypeScript\n"`, "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			"a path with an empty element",
			gitmodules("a//b", "https://github.com/system-inc/TypeScript.git"),
			Submodule{},
			"no plain path",
		},
		{
			// git reads the backslash as continuing the note onto the next line, so the section names no path, and a
			// reader of its own that split on lines first read `evil/X`, a path no check that asks git ever saw.
			"a path hidden in a continued line",
			"[submodule \"TypeScript\"]\n\turl = https://github.com/system-inc/TypeScript.git\n" +
				"\tnote = hidden\\\n\tpath = evil/X\n",
			Submodule{},
			"with no path",
		},
		{
			// git merges two sections of one name into one, whose path it then lists twice.
			"two sections of one name",
			gitmodules("TypeScript", "https://github.com/system-inc/TypeScript.git") +
				"[submodule \"TypeScript\"]\n\tpath = other\n",
			Submodule{},
			"says its path 2 times",
		},
		{
			"a section in the old form after its quoted twin",
			"[submodule \"a\"]\n\turl = https://github.com/system-inc/TypeScript.git\n\tpath = TypeScript\n" +
				"[submodule.a]\n\tpath = elsewhere\n",
			Submodule{},
			"says its path 2 times",
		},
		{
			"a setting on the section's own line",
			"[submodule \"TypeScript\"] path = TypeScript\n\turl = https://github.com/system-inc/TypeScript.git\n",
			Submodule{Path: "TypeScript", Url: "https://github.com/system-inc/TypeScript.git"},
			"",
		},
		{
			// The escaped newline is part of the url's value, and with git's -z listing it can't forge a line naming
			// another section, so b, cloned from elsewhere, is never read as the compiler's.
			"a url holding an escaped newline",
			"[submodule \"a\"]\n\turl = \"x\\nsubmodule.b.url https://github.com/system-inc/TypeScript\"\n" +
				"\tpath = TypeScript\n[submodule \"b\"]\n\turl = https://github.com/someone/other.git\n" +
				"\tpath = elsewhere\n",
			Submodule{Path: "TypeScript", Url: "x\nsubmodule.b.url https://github.com/system-inc/TypeScript"},
			"",
		},
		{"no .gitmodules git can read", "[submodule \"TypeScript\"\n", Submodule{}, "git can't read"},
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
		{"the former layout", new(gitmodules(formerPath, "https://github.com/system-inc/TypeScript.git")),
			formerPath, ""},
		{"this tree's layout", new(gitmodules(Path, "https://github.com/system-inc/TypeScript.git")), Path,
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
// the commit before the move and libraries/typescript_go at the commit of it; a commit with no .gitmodules reads Path,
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
	write(gitmodules(formerPath, "https://github.com/system-inc/TypeScript.git"))
	git("add", ".gitmodules")
	git("commit", "-q", "-m", "the compiler at TypeScript")
	before := git("rev-parse", "HEAD")
	write(gitmodules(Path, "git@github.com:system-inc/TypeScript.git"))
	git("commit", "-q", "-am", "the move")
	moved := git("rev-parse", "HEAD")
	write(gitmodules("other", "https://github.com/someone/other.git"))
	git("commit", "-q", "-am", "no compiler")
	none := git("rev-parse", "HEAD")

	for _, testCase := range []struct {
		commit string
		want   string
	}{{before, formerPath}, {moved, Path}, {unpinned, Path}} {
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

// tree makes a tree object in repository from entries, each `<mode> <type> <object>\t<name>` as git mktree reads them,
// and returns it.
func tree(test *testing.T, repository string, entries ...string) string {
	test.Helper()
	command := exec.Command("git", "-C", repository, "mktree")
	command.Stdin = strings.NewReader(strings.Join(entries, "\n") + "\n")
	output, mktreeError := command.Output()
	if mktreeError != nil {
		test.Fatalf("git mktree: %v", mktreeError)
	}
	return strings.TrimSpace(string(output))
}

// Gitlink reads the pin at the compiler's path in a tree, made with git mktree so no volume's case decides what it
// holds: a gitlink nested under a directory reads its pin, a path the tree holds nothing at reads none, and a gitlink
// beside a link differing from its ancestor in case only, a link where an ancestor should be, and a file where the
// gitlink should be are each refused.
func TestGitlinkReadsOnlyAGitlinkThroughRealDirectories(test *testing.T) {
	test.Parallel()

	repository := test.TempDir()
	if output, initError := exec.Command("git", "init", "-q", "--bare", repository).CombinedOutput(); initError != nil {
		test.Fatalf("git init: %v\n%s", initError, output)
	}
	pin := strings.Repeat("a", 40)
	hashed := exec.Command("git", "-C", repository, "hash-object", "-w", "--stdin")
	hashed.Stdin = strings.NewReader("outside")
	blobOutput, hashError := hashed.Output()
	if hashError != nil {
		test.Fatal(hashError)
	}
	blob := strings.TrimSpace(string(blobOutput))
	compiler := tree(test, repository, "160000 commit "+pin+"\tX")
	for _, testCase := range []struct {
		name    string
		root    string
		path    string
		want    string
		refusal string
	}{
		{"a gitlink nested under a directory",
			tree(test, repository, "040000 tree "+compiler+"\tlibraries"), "libraries/X", pin, ""},
		{"nothing at the path", tree(test, repository, "100644 blob "+blob+"\tREADME"), "TypeScript", "", ""},
		{"a link differing from the gitlink's ancestor in case",
			tree(test, repository, "040000 tree "+compiler+"\tEVIL", "120000 blob "+blob+"\tevil"), "EVIL/X", "",
			"one place on a case-insensitive volume"},
		{"a link where an ancestor should be", tree(test, repository, "120000 blob "+blob+"\tevil"), "evil/X", "",
			"is no directory in the tree"},
		{"a file where the gitlink should be", tree(test, repository, "100644 blob "+blob+"\tTypeScript"),
			"TypeScript", "", "no gitlink"},
		// Apple's file system folds a ligature and a sharp s as Go's simple folding doesn't: `ﬁx` (U+FB01) is
		// found as fix, and straße as strasse, so a link of either name stands where the gitlink's ancestor is.
		{"a link named with a ligature beside the gitlink's ancestor",
			tree(test, repository, "040000 tree "+compiler+"\tfix", "120000 blob "+blob+"\t\ufb01x"), "fix/X", "",
			"isn't plain ASCII"},
		{"a link named with a sharp s beside the gitlink's ancestor",
			tree(test, repository, "040000 tree "+compiler+"\tstrasse", "120000 blob "+blob+"\tstra\u00dfe"),
			"strasse/X", "", "isn't plain ASCII"},
	} {
		got, gitlinkError := Gitlink(repository, testCase.root, testCase.path)
		switch {
		case testCase.refusal == "" && (gitlinkError != nil || got != testCase.want):
			test.Errorf("%s: read %q, %v; want %q", testCase.name, got, gitlinkError, testCase.want)
		case testCase.refusal != "" && (gitlinkError == nil || !strings.Contains(gitlinkError.Error(),
			testCase.refusal)):
			test.Errorf("%s: read %q, %v; want a refusal saying %q", testCase.name, got, gitlinkError, testCase.refusal)
		}
	}
}

// InDirectory refuses a `.gitmodules` that is a link, which git would follow to a file outside the checkout, though the
// file it points to names the compiler plainly.
func TestInDirectoryRefusesALinkedGitmodules(test *testing.T) {
	test.Parallel()

	directory, elsewhere := test.TempDir(), test.TempDir()
	target := filepath.Join(elsewhere, "gitmodules")
	if writeError := os.WriteFile(target, []byte(gitmodules("TypeScript",
		"https://github.com/system-inc/TypeScript.git")), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if linkError := os.Symlink(target, filepath.Join(directory, ".gitmodules")); linkError != nil {
		test.Fatal(linkError)
	}
	if got, readError := InDirectory(directory); readError == nil || !strings.Contains(readError.Error(),
		"no regular file") {
		test.Errorf("a linked .gitmodules read %q, %v; want a refusal saying it is no regular file", got, readError)
	}
}

// CheckPlace passes a place reached through real directories, or not yet standing, and refuses one reached through a
// link, an ancestor that is a file, and a place that is itself a link.
func TestCheckPlaceRefusesALinkOnTheWay(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	outside := test.TempDir()
	for _, directory := range []string{filepath.Join(root, "libraries", "typescript_go"), filepath.Join(outside, "X")} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	for link, target := range map[string]string{"evil": outside, "place": outside} {
		if linkError := os.Symlink(target, filepath.Join(root, link)); linkError != nil {
			test.Fatal(linkError)
		}
	}
	if writeError := os.WriteFile(filepath.Join(root, "file"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for _, testCase := range []struct {
		path    string
		refusal string
	}{
		{"libraries/typescript_go", ""},
		{"libraries/missing/deeper", ""},
		{"evil/X", "is a symbolic link"},
		{"place", "is a symbolic link"},
		{"file/X", "is no directory"},
	} {
		checkError := CheckPlace(root, testCase.path)
		switch {
		case testCase.refusal == "" && checkError != nil:
			test.Errorf("%s: refused: %v", testCase.path, checkError)
		case testCase.refusal != "" && (checkError == nil || !strings.Contains(checkError.Error(), testCase.refusal)):
			test.Errorf("%s: read %v, want a refusal saying %q", testCase.path, checkError, testCase.refusal)
		}
	}
}
