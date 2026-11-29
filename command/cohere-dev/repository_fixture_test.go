//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// gitWithoutMaintenance turns off git's automatic maintenance for every git a fixture starts, its own and the ones
// cohere-dev starts in it: git 2.54's commit starts a detached `git maintenance run --auto`, which wrote into `.git`
// while TempDir was removing it and failed the test at its cleanup (#hss44t2).
var gitWithoutMaintenance = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=maintenance.auto",
	"GIT_CONFIG_VALUE_0=false"}

// repositoryFixture is a repository with main checked out and two worktrees, a and b, each one commit ahead on a
// file of its own, and a cohere-dev built from this package, whose go on the fixture's path stands in for the real
// one: it logs when each worktree's run starts and ends, and which files the tree it runs in holds.
type repositoryFixture struct {
	test        *testing.T
	wrapper     string
	repository  string
	log         string
	environment []string
}

func newRepositoryFixture(test *testing.T) *repositoryFixture {
	test.Helper()
	fixture := &repositoryFixture{
		test:       test,
		wrapper:    builtWrapper(test),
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
	home := privatePool(test)
	fixture.environment = append(
		outsideThePool(os.Environ()),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		homeVariable+"="+home,
		tokensVariable+"=2",
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	fixture.environment = append(fixture.environment, gitWithoutMaintenance...)

	fixture.git(fixture.repository, "init", "-q", "-b", "main")
	fixture.commit(fixture.repository, "base.txt")
	for _, name := range []string{"a", "b"} {
		fixture.git(fixture.repository, "worktree", "add", "-q", "-b", name, fixture.worktree(name))
		fixture.commit(fixture.worktree(name), name+".txt")
	}
	return fixture
}

// builtWrapper is a cohere-dev built from this package, for a test that runs it as a child.
func builtWrapper(test *testing.T) string {
	test.Helper()
	wrapper := filepath.Join(test.TempDir(), "cohere-dev")
	build_inputs.Record(test, ".", ".")
	if output, outputError := exec.Command(
		"go",
		"build",
		"-o",
		wrapper,
		".",
	).CombinedOutput(); outputError != nil {
		test.Fatalf("building: %v\n%s", outputError, output)
	}
	return wrapper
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

// fixtureSubject is a subject the house writes, `area: what changed (#task)`, its area base.txt, the fixture's
// one top-level file.
func fixtureSubject(what string) string {
	return "base: " + what + " (#" + fixtureTask + ")"
}

// commitOn writes files in a directory and commits them with a house subject.
func (fixture *repositoryFixture) commitOn(directory string, files map[string]string, subject string) {
	fixture.test.Helper()
	writeFiles(fixture.test, directory, files)
	for name := range files {
		fixture.git(directory, "add", name)
	}
	fixture.git(directory, "commit", "-q", "-m", subject+" (#"+fixtureTask+")")
}
