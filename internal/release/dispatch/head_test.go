package dispatch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// readHead answers what `git rev-parse HEAD` answers, without git. Each case is one of the layouts a
// checkout takes, written as the files git laid out for it, and is compared with the commit git named in
// that layout, because a wrong commit here builds and runs the wrong rules while looking like the right ones.
//
// Recorded on 2026-11-25 with git 2.54.0 (Apple Git-157) on macOS, isolated from any configuration and with
// fixed author and committer dates, by making each layout once: a repository with a commit `first` (the
// loose ref), a commit `second` and `git pack-refs --all` (the packed one), a commit `third` (a loose ref
// beside the stale packed line), `git worktree add -b side` and a commit `on the side` there (the worktree),
// `git checkout --detach HEAD~1` (the detached `HEAD`), and a parent repository adding that one as the
// submodule `vendored` (the gitlink). The files are what git wrote and each commit is what `git rev-parse
// HEAD` printed there. `{root}` stands where git wrote the recording's absolute path.
func TestReadHeadAgreesWithGitInEveryLayout(test *testing.T) {
	test.Parallel()

	const (
		first  = "47b0bbc5834b4d828aa7c00f1ddf189cd928d636"
		second = "2c069cfc44b1d07d42b536b56dfd74e3129c844e"
		third  = "ee598a435e88d6fb16e3814f403f4afced91d530"
		side   = "d3fd25e6910dd257c8983c08ffb70ea16bef6fe1"
	)
	configuration := "[core]\n\trepositoryformatversion = 0\n\tfilemode = true\n\tbare = false\n" +
		"\tlogallrefupdates = true\n\tignorecase = true\n\tprecomposeunicode = true\n"
	packedSecond := "# pack-refs with: peeled fully-peeled sorted \n" + second + " refs/heads/main\n"
	besideAWorktree := map[string]string{
		"repository/.git/config":                       configuration,
		"repository/.git/HEAD":                         "ref: refs/heads/main\n",
		"repository/.git/refs/heads/main":              third + "\n",
		"repository/.git/refs/heads/side":              side + "\n",
		"repository/.git/packed-refs":                  packedSecond,
		"repository/.git/worktrees/worktree/HEAD":      "ref: refs/heads/side\n",
		"repository/.git/worktrees/worktree/commondir": "../..\n",
		"repository/.git/worktrees/worktree/gitdir":    "{root}/worktree/.git\n",
		"worktree/.git":                                "gitdir: {root}/repository/.git/worktrees/worktree\n",
	}

	for _, layout := range []struct {
		name  string
		files map[string]string
		// read is the checkout readHead is asked about, under the layout's root.
		read string
		want string
	}{
		{"a branch as a loose ref", map[string]string{
			"repository/.git/config":          configuration,
			"repository/.git/HEAD":            "ref: refs/heads/main\n",
			"repository/.git/refs/heads/main": first + "\n",
		}, "repository", first},
		{"a branch only in packed-refs", map[string]string{
			"repository/.git/config":      configuration,
			"repository/.git/HEAD":        "ref: refs/heads/main\n",
			"repository/.git/packed-refs": packedSecond,
		}, "repository", second},
		// Packed, then moved on: the loose ref is newer than the packed line and has to win.
		{"a loose ref beside a stale packed one", map[string]string{
			"repository/.git/config":          configuration,
			"repository/.git/HEAD":            "ref: refs/heads/main\n",
			"repository/.git/refs/heads/main": third + "\n",
			"repository/.git/packed-refs":     packedSecond,
		}, "repository", third},
		{"a worktree's own branch", besideAWorktree, "worktree", side},
		{"the main checkout beside a worktree", besideAWorktree, "repository", third},
		{"a detached HEAD", map[string]string{
			"repository/.git/config":          configuration,
			"repository/.git/HEAD":            second + "\n",
			"repository/.git/refs/heads/main": third + "\n",
			"repository/.git/packed-refs":     packedSecond,
		}, "repository", second},
		// A submodule's `.git` is a file pointing into the parent's modules directory, by a relative path.
		{"a submodule's gitlink", map[string]string{
			"parent/vendored/.git":                "gitdir: ../.git/modules/vendored\n",
			"parent/.git/modules/vendored/config": configuration + "\tworktree = ../../../vendored\n",
			"parent/.git/modules/vendored/HEAD":   second + "\n",
			"parent/.git/modules/vendored/packed-refs": "# pack-refs with: peeled fully-peeled sorted \n" +
				third + " refs/remotes/origin/main\n" + side + " refs/remotes/origin/side\n",
		}, "parent/vendored", second},
	} {
		root := test.TempDir()
		for path, contents := range layout.files {
			writeFile(test, filepath.Join(root, filepath.FromSlash(path)), strings.ReplaceAll(contents, "{root}", root))
		}
		got, readHeadError := readHead(filepath.Join(root, filepath.FromSlash(layout.read)))
		if readHeadError != nil {
			test.Errorf("%s: %v", layout.name, readHeadError)
			continue
		}
		if got != layout.want {
			test.Errorf("%s: read %s, git said %s", layout.name, got, layout.want)
		}
	}

	if _, readHeadError := readHead(test.TempDir()); readHeadError == nil {
		test.Fatal("a directory that is no checkout produced a commit")
	}
}

func TestReadHeadRefusesWhatIsNotACommit(test *testing.T) {
	test.Parallel()

	repository := test.TempDir()
	writeFile(test, filepath.Join(repository, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(test, filepath.Join(repository, ".git", "refs", "heads", "main"), "abc123\n")
	if _, readHeadError := readHead(
		repository,
	); readHeadError == nil || !strings.Contains(readHeadError.Error(), "not a commit") {
		test.Fatalf("an abbreviated object name was accepted: %v", readHeadError)
	}

	writeFile(test, filepath.Join(repository, ".git", "HEAD"), "ref: ../../outside\n")
	if _, readHeadError := readHead(repository); readHeadError == nil {
		test.Fatal("a ref name walking out of the git directory was followed")
	}

	writeFile(test, filepath.Join(repository, ".git", "HEAD"), "ref: refs/heads/.invalid\n")
	writeFile(test, filepath.Join(repository, ".git", "config"), "[extensions]\n\trefStorage = reftable\n")
	if _, readHeadError := readHead(
		repository,
	); readHeadError == nil || !strings.Contains(readHeadError.Error(), "reftable") {
		test.Fatalf("a reftable repository was read as though its files held the refs: %v", readHeadError)
	}
}

// After the first run at a commit, cohere-swift's inputs are read from what that run kept, and git
// is not asked again: the module directory here stops being a repository at all, and the answer holds.
func TestSwiftPackageInputsAreAskedOncePerCommit(test *testing.T) {
	test.Parallel()

	if _, lookPathError := exec.LookPath("git"); lookPathError != nil {
		test.Skip("git is needed for the first answer")
	}
	module := test.TempDir()
	run := func(arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir = module
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.com",
			"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.com")
		output, outputError := command.CombinedOutput()
		if outputError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), outputError, output)
		}
		return strings.TrimSpace(string(output))
	}
	run("init", "--quiet")
	writeFile(test, filepath.Join(module, "swift_language", "Package.swift"), "// package\n")
	writeFile(test, filepath.Join(module, "swift_language", "Package.resolved"), "{}\n")
	writeFile(test, filepath.Join(module, "swift_language", "Sources", "A.swift"), "let a = 1\n")
	run("add", ".")
	run("commit", "--quiet", "-m", "cohere-swift")
	commit := run("rev-parse", "HEAD")

	paths := Paths{ModuleDirectory: module, CacheDirectory: test.TempDir()}
	first, swiftPackageInputObjectsError := swiftPackageInputObjects(paths, commit)
	if swiftPackageInputObjectsError != nil {
		test.Fatal(swiftPackageInputObjectsError)
	}

	if renameError := os.Rename(filepath.Join(module, ".git"), filepath.Join(module, "not-git")); renameError != nil {
		test.Fatal(renameError)
	}
	second, swiftPackageInputObjectsError := swiftPackageInputObjects(paths, commit)
	if swiftPackageInputObjectsError != nil {
		test.Fatalf("the second run asked git again: %v", swiftPackageInputObjectsError)
	}
	if strings.Join(first, " ") != strings.Join(second, " ") {
		test.Fatalf("the kept answer %v differs from git's %v", second, first)
	}

	// A kept answer that is not whole is asked again, which here fails loudly rather than being trusted.
	entries, readDirectoryError := os.ReadDir(filepath.Join(paths.CacheDirectory, "swift-inputs"))
	if readDirectoryError != nil || len(entries) != 1 {
		test.Fatalf("expected one kept answer, found %v (err %v)", entries, readDirectoryError)
	}
	writeFile(test, filepath.Join(paths.CacheDirectory, "swift-inputs", entries[0].Name()), first[0]+"\n")
	if _, swiftPackageInputObjectsError := swiftPackageInputObjects(
		paths,
		commit,
	); swiftPackageInputObjectsError == nil {
		test.Fatal("a kept answer with a missing object was trusted")
	}
}

// The committed build names the compiler's repository from the snapshot's committed `.gitmodules`: the
// entry whose path is the compiler's directory, whatever its name or position, in either url shape. A
// snapshot has no `.git`, so a version that asked the submodule's origin instead would read nothing here
// and fail every case that expects a name.
func TestTheCompilerRepositoryIsReadFromTheCommittedGitmodules(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		gitmodules string
		want       string
	}{
		{"the fork, after another submodule, over ssh",
			"[submodule \"libraries/other\"]\n\tpath = libraries/other\n" +
				"\turl = https://github.com/someone/other.git\n" +
				"[submodule \"compiler\"]\n\tpath = TypeScript\n\turl = git@github.com:system-inc/TypeScript.git\n",
			"system-inc/TypeScript"},
		{
			"over https, quoted",
			"[submodule \"TypeScript\"]\n\tpath = \"TypeScript\"\n" +
				"\turl = \"https://github.com/system-inc/TypeScript.git\"\n\tbranch = adamic\n",
			"system-inc/TypeScript",
		},
		{
			"no entry for the compiler",
			"[submodule \"other\"]\n\tpath = other\n\turl = https://github.com/someone/other.git\n",
			"",
		},
		{
			"a url that names no repository",
			"[submodule \"TypeScript\"]\n\tpath = TypeScript\n\turl = https://github.com/\n",
			"",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			snapshot := test.TempDir()
			writeFile(test, filepath.Join(snapshot, ".gitmodules"), testCase.gitmodules)
			if got := committedCompilerUpstream(snapshot); got != testCase.want {
				test.Fatalf("named %q, want %q", got, testCase.want)
			}
		})
	}
	if got := committedCompilerUpstream(test.TempDir()); got != "" {
		test.Fatalf("a snapshot with no .gitmodules named %q", got)
	}
}
