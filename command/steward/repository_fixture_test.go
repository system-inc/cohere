//go:build unix

package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// repositoryFixture is a repository with main checked out and two worktrees, a and b, each one commit ahead on a
// file of its own, and a steward built from this package, whose go on the fixture's path stands in for the real
// one: it logs when each worktree's run starts and ends, and which files the tree it runs in holds.
type repositoryFixture struct {
	test        *testing.T
	wrapper     string
	repository  string
	log         string
	environment []string
	// home is the home its pool hangs from (homeVariable), its own.
	home string
	// deleterWaited is whether the end of the test already waits for a deleter its makes started (waitsForDeleter).
	deleterWaited bool
	// shared is the folder steward worktree keeps its shared submodule checkouts in (sharedSubmodulesVariable).
	shared string
	// archives is the folder steward keeps the archives of worktrees in (worktreeArchivesVariable).
	archives string
}

func newRepositoryFixture(test *testing.T) *repositoryFixture {
	test.Helper()
	fixture := &repositoryFixture{
		test:       test,
		wrapper:    cohereDevBinary(test),
		repository: test.TempDir(),
	}
	bin := test.TempDir()
	fixture.log = filepath.Join(bin, "gates")
	stand := "#!/bin/sh\n[ \"$1\" = vet ] && exit 0\n" +
		"echo \"start $(basename \"$PWD\") $(ls | tr '\\n' ' ')tree=$(git rev-parse HEAD^{tree}) " +
		"flags=$GOFLAGS\" >> '" +
		fixture.log + "'\nsleep 1\n" +
		"echo \"end $(basename \"$PWD\")\" >> '" + fixture.log + "'\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "go"), []byte(stand), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.home = privatePool(test)
	fixture.shared = writableAtCleanup(test, test.TempDir())
	fixture.archives = test.TempDir()
	fixture.environment = append(
		outsideThePool(os.Environ()),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		homeVariable+"="+fixture.home,
		// The shared submodule checkouts steward worktree links (#51bjpvt), the test's own, never the user cache's.
		sharedSubmodulesVariable+"="+fixture.shared,
		// And the archives of worktrees, never the account's own.
		worktreeArchivesVariable+"="+fixture.archives,
		tokensVariable+"=2",
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)

	fixture.git(fixture.repository, "init", "-q", "-b", "main")
	fixture.commit(fixture.repository, "base.txt")
	for _, name := range []string{"a", "b"} {
		fixture.git(fixture.repository, "worktree", "add", "-q", "-b", name, fixture.worktree(name))
		fixture.commit(fixture.worktree(name), name+".txt")
	}
	return fixture
}

func (fixture *repositoryFixture) worktree(name string) string {
	return filepath.Join(filepath.Dir(fixture.repository), filepath.Base(fixture.repository)+"-"+name)
}

func (fixture *repositoryFixture) git(directory string, arguments ...string) string {
	fixture.test.Helper()
	command := exec.Command("git", arguments...)
	command.Dir, command.Env = directory, fixture.environment
	output, outputError := command.CombinedOutput()
	if outputError != nil {
		fixture.test.Fatalf("git %v in %s: %v\n%s", arguments, directory, outputError, output)
	}
	return strings.TrimSpace(string(output))
}

func (fixture *repositoryFixture) commit(directory string, file string) {
	fixture.test.Helper()
	if writeError := os.WriteFile(filepath.Join(directory, file), []byte(file+"\n"), 0o644); writeError != nil {
		fixture.test.Fatal(writeError)
	}
	fixture.git(directory, "add", file)
	fixture.git(directory, "commit", "-q", "-m", fixtureSubject("add "+file))
}

// fixtureTask is the task every fixture commit names, so a landing's subject finds one.
const fixtureTask = "tskfix1"

// fixtureSubject is a subject we write, `area: what changed (#task)`, its area base.txt, the fixture's
// one top-level file.
func fixtureSubject(what string) string {
	return "base: " + what + " (#" + fixtureTask + ")"
}

// commitOn writes files in a directory and commits them with a subject of ours.
func (fixture *repositoryFixture) commitOn(directory string, files map[string]string, subject string) {
	fixture.test.Helper()
	writeFiles(fixture.test, directory, files)
	for name := range files {
		fixture.git(directory, "add", name)
	}
	fixture.git(directory, "commit", "-q", "-m", subject+" (#"+fixtureTask+")")
}

// writableAtCleanup gives every folder and file under folder its owner's write permission back when the test ends,
// before the temporary folder holding it is removed: steward worktree makes its shared submodule checkouts read-only,
// which the removal would otherwise be refused. It returns folder.
func writableAtCleanup(test *testing.T, folder string) string {
	test.Cleanup(func() {
		walkError := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, walkError error) error {
			if walkError != nil || entry.Type()&fs.ModeSymlink != 0 {
				return walkError
			}
			information, informationError := entry.Info()
			if informationError != nil {
				return informationError
			}
			return os.Chmod(path, information.Mode().Perm()|0o200)
		})
		if walkError != nil {
			test.Errorf("giving the shared submodule checkouts their write permission back: %v", walkError)
		}
	})
	return folder
}
