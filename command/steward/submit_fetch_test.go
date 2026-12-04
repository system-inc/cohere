//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Submit's fetch works in a worktree whose TypeScript links to another checkout, as most of the house's do (#xg8w9hk):
// submit's first run, on its own head, was refused by git's recursion into the submodule, "expected submodule path
// 'TypeScript' not to be a symbolic link", once origin's main had moved the submodule's pin. The fixture is that shape:
// a checkout whose submodule is laid, a worktree of it whose TypeScript is a link to the checkout's, and origin's main
// moved on with a new pin.
func TestSubmitsFetchReadsOriginWhereTypeScriptIsALink(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	git := func(directory string, arguments ...string) {
		test.Helper()
		// The submodule's repository is a local path, which git refuses to clone from unless file transport is let.
		running := exec.Command("git", append([]string{"-c", "protocol.file.allow=always"}, arguments...)...)
		running.Dir, running.Env = directory, environment
		if output, runError := running.CombinedOutput(); runError != nil {
			test.Fatalf("git %v in %s: %v: %s", arguments, directory, runError, output)
		}
	}
	submodule := filepath.Join(root, "typescript")
	upstream := filepath.Join(root, "upstream")
	origin := filepath.Join(root, "origin.git")
	checkout := filepath.Join(root, "checkout")
	worktree := filepath.Join(root, "worktree")
	git(root, "init", "-q", "-b", "main", submodule)
	git(submodule, "commit", "-q", "--allow-empty", "-m", "the first pin")
	git(root, "init", "-q", "-b", "main", upstream)
	git(upstream, "submodule", "add", "-q", submodule, "TypeScript")
	git(upstream, "commit", "-q", "-m", "TypeScript at its first pin")
	git(root, "init", "-q", "--bare", origin)
	git(upstream, "push", "-q", origin, "main")
	git(root, "clone", "-q", "-b", "main", "--recurse-submodules", origin, checkout)
	git(checkout, "worktree", "add", "-q", "--detach", worktree)
	if removeError := os.Remove(filepath.Join(worktree, "TypeScript")); removeError != nil {
		test.Fatal(removeError)
	}
	if linkError := os.Symlink(filepath.Join(checkout, "TypeScript"), filepath.Join(worktree,
		"TypeScript")); linkError != nil {
		test.Fatal(linkError)
	}
	git(submodule, "commit", "-q", "--allow-empty", "-m", "the second pin")
	git(filepath.Join(upstream, "TypeScript"), "fetch", "-q", "origin")
	git(filepath.Join(upstream, "TypeScript"), "checkout", "-q", "origin/main")
	git(upstream, "commit", "-q", "-a", "-m", "TypeScript at its second pin")
	git(upstream, "push", "-q", origin, "main")
	if fetchError := submitFetch(worktree, environment); fetchError != nil {
		test.Fatalf("submit's fetch failed in a worktree whose TypeScript is a link: %v", fetchError)
	}
}
