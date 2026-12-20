//go:build unix

package main

import (
	"os/exec"
	"strings"
	"testing"
)

// submoduleUpdateIn runs `git submodule update --init` inside worktree, as a hand does in a worktree the verb made: the
// command that rewrote the checkout of main's core.worktree on Dec 15 (#xbby493).
func (fixture *repositoryFixture) submoduleUpdateIn(worktree string) {
	fixture.test.Helper()
	fixture.git(worktree, "-c", "protocol.file.allow=always", "submodule", "update", "--init")
}

// mainsLibraryReadsItsPin fails the test unless the checkout of main's library is a checkout git reads, at its own
// path and at pin.
func (fixture *repositoryFixture) mainsLibraryReadsItsPin(library string, pin string) {
	fixture.test.Helper()
	command := exec.Command("git", "rev-parse", "--show-toplevel", "HEAD")
	command.Dir, command.Env = library, fixture.environment
	output, runError := command.CombinedOutput()
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if runError != nil || len(lines) != 2 || !sameFile(fixture.test, lines[0], library) || lines[1] != pin {
		fixture.test.Errorf("the checkout of main's library doesn't read at %s and its pin %s: %v\n%s", library, pin,
			runError, output)
	}
}

// warnedCommands are the commands a warning of the verb's says to move core.worktree with, one a line after it.
func warnedCommands(said string) []string {
	commands := []string{}
	for line := range strings.SplitSeq(said, "\n") {
		if command, isCommand := strings.CutPrefix(line, "  git config --file "); isCommand {
			commands = append(commands, "git config --file "+command)
		}
	}
	return commands
}

// A checkout of main whose submodule repository keeps core.worktree where its linked worktrees share it is warned,
// with the commands that move it, and the worktree is made all the same. A git submodule update in that worktree then
// rewrites the checkout of main's core.worktree to the worktree's path, as on Dec 15, so the checkout of main's
// library no longer reads, and the next move and the removal are both refused, saying the command that sets it back
// (#xbby493). Set back by that command, the removal goes through.
func TestAnUnmovedSharedCoreWorktreeIsWarnedAndARewrittenOneRefused(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	pin := fixture.git(library, "rev-parse", "HEAD")

	_, said, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 0 || !strings.Contains(said, "steward: warning: the checkout of main's submodule repository") ||
		len(warnedCommands(said)) != 3 {
		test.Fatalf("making a worktree beside an unmoved core.worktree exited %d without the warning and its three "+
			"commands:\n%s", code, said)
	}
	fixture.submoduleUpdateIn(path)

	for _, arguments := range [][]string{{"tools"}, {"remove", "tools"}} {
		_, refused, refusedCode := fixture.namedWorktree(fixture.repository, arguments...)
		if refusedCode != 2 || !strings.Contains(refused, "reads its files from") ||
			!strings.Contains(refused, "set it back") {
			test.Errorf("steward worktree %s over a rewritten core.worktree exited %d, want 2 saying how to set it "+
				"back:\n%s", strings.Join(arguments, " "), refusedCode, refused)
		}
	}
	_, refused, _ := fixture.namedWorktree(fixture.repository, "remove", "tools")
	commands := warnedCommands(refused)
	if len(commands) != 1 {
		test.Fatalf("the refusal says %d commands, want the one that sets core.worktree back:\n%s", len(commands),
			refused)
	}
	setBack := exec.Command("sh", "-c", commands[0])
	setBack.Dir, setBack.Env = fixture.repository, fixture.environment
	if output, runError := setBack.CombinedOutput(); runError != nil {
		test.Fatalf("the refusal's command failed: %v\n%s", runError, output)
	}
	fixture.mainsLibraryReadsItsPin(library, pin)
	if _, removeSaid, removeCode := fixture.namedWorktree(fixture.repository, "remove", "tools"); removeCode != 0 {
		test.Errorf("removing the worktree once core.worktree was set back exited %d:\n%s", removeCode, removeSaid)
	}
}

// Moved by the commands the warning says, the checkout of main's core.worktree is its own: a worktree is made with no
// warning, a git submodule update in it writes nowhere the checkout of main reads, and once the worktree is removed
// the checkout of main's library still reads its pin (#xbby493).
func TestAMovedCoreWorktreeOutlivesASubmoduleUpdateInAWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	pin := fixture.git(library, "rev-parse", "HEAD")

	_, said, code := fixture.namedWorktree(fixture.repository, "first", withTypeScriptFlag)
	if code != 0 {
		test.Fatalf("making the first worktree exited %d:\n%s", code, said)
	}
	for _, command := range warnedCommands(said) {
		moving := exec.Command("sh", "-c", command)
		moving.Dir, moving.Env = fixture.repository, fixture.environment
		if output, runError := moving.CombinedOutput(); runError != nil {
			test.Fatalf("the warning's command %q failed: %v\n%s", command, runError, output)
		}
	}
	fixture.mainsLibraryReadsItsPin(library, pin)

	path := fixture.namedWorktreePath("tools")
	_, said, code = fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 0 || strings.Contains(said, "warning") {
		test.Fatalf("making a worktree beside a moved core.worktree exited %d or warned:\n%s", code, said)
	}
	fixture.submoduleUpdateIn(path)
	fixture.mainsLibraryReadsItsPin(library, pin)
	if _, removeSaid, removeCode := fixture.namedWorktree(fixture.repository, "remove", "tools"); removeCode != 0 {
		test.Fatalf("removing the worktree exited %d:\n%s", removeCode, removeSaid)
	}
	fixture.mainsLibraryReadsItsPin(library, pin)
}
