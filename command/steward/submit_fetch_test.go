//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Submit's fetch works in a worktree whose TypeScript links to another checkout, as most of the house's do (#xg8w9hk):
// submit's first run, on its own head, was refused by git's recursion into the submodule, "expected submodule path
// 'TypeScript' not to be a symbolic link", once origin's main had moved the submodule's pin. The fixture is that shape:
// a checkout whose submodule is copied, a worktree of it whose TypeScript is a link to the checkout's, and origin's
// main moved on with a new pin.
func TestSubmitsFetchReadsOriginWhereTypeScriptIsALink(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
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

// Submit's fetch takes a merge queue group GitHub wrote again, as it does when a pull request is queued again
// (#t9r3jbr): git refused that rewrite of a group already fetched, and every hand's submit stopped at its fetch. The
// fixture's origin holds main and one group; the group is written again on a commit that isn't its last one's
// descendant, and the second fetch takes it.
func TestSubmitsFetchTakesAQueueGroupGitHubWroteAgain(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	git := func(directory string, arguments ...string) string {
		test.Helper()
		running := exec.Command("git", arguments...)
		running.Dir, running.Env = directory, environment
		output, runError := running.CombinedOutput()
		if runError != nil {
			test.Fatalf("git %v in %s: %v: %s", arguments, directory, runError, output)
		}
		return strings.TrimSpace(string(output))
	}
	upstream := filepath.Join(root, "upstream")
	origin := filepath.Join(root, "origin.git")
	checkout := filepath.Join(root, "checkout")
	group := "refs/heads/gh-readonly-queue/main/pr-1-" + strings.Repeat("a", 40)
	git(root, "init", "-q", "-b", "main", upstream)
	git(upstream, "commit", "-q", "--allow-empty", "-m", "main")
	git(upstream, "commit", "-q", "--allow-empty", "-m", "the group, first written")
	git(root, "init", "-q", "--bare", origin)
	git(upstream, "push", "-q", origin, "HEAD~1:refs/heads/main", "HEAD:"+group)
	git(root, "clone", "-q", "-b", "main", origin, checkout)
	if fetchError := submitFetch(checkout, environment); fetchError != nil {
		test.Fatalf("submit's first fetch failed: %v", fetchError)
	}
	git(upstream, "commit", "-q", "--amend", "--allow-empty", "-m", "the group, written again")
	written := git(upstream, "rev-parse", "HEAD")
	git(upstream, "push", "-q", "--force", origin, "HEAD:"+group)
	if fetchError := submitFetch(checkout, environment); fetchError != nil {
		test.Fatalf("submit's fetch refused the group GitHub wrote again: %v", fetchError)
	}
	if fetched := git(checkout, "rev-parse", "refs/remotes/origin/"+strings.TrimPrefix(group,
		"refs/heads/")); fetched != written {
		test.Errorf("the group fetched is %s, want %s, the one written again", fetched, written)
	}
}
