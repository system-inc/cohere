package dispatch

import (
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// A binary built from the working tree says whether that tree had uncommitted changes: cohere-swift
// through its manifest, the `--dev` cohere through its stamps. Both are cached, and a cache keyed on the
// sources alone serves a binary built in one state to a tree in the other (#50wtb2s). A clean tree got a
// language built while an unrelated file was dirty and was refused at land, and a dirty tree could get one
// built clean and claim a clean build that never happened. So the state is read fresh on every resolve,
// keyed into the binary's name, and handed to the build, and the binary reports what its name holds.

// SwiftPackageTreeModified reports whether cohere-swift's own inputs, release.SwiftPackageInputs, have uncommitted
// changes in the checkout at moduleDirectory: the state a binary built from that working tree is built and stamped
// with, and reports as `sourceTreeModified`. The one call site of that meaning, so the resolver that builds
// cohere-swift and the run cache that keys a replay on it ask the same question (#s5z3n30).
//
// environment is what its git is given (Run.Environment), nil for the process's own.
func SwiftPackageTreeModified(environment []string, moduleDirectory string) bool {
	return workingTreeModified(
		Paths{ModuleDirectory: moduleDirectory, environment: environment},
		moduleDirectory,
		release.SwiftPackageInputs...,
	)
}

// workingTreeModified reports whether repository has uncommitted changes, tracked or untracked, ignored
// files never counting, under pathspecs when any are given and in the whole repository otherwise. It asks the git
// paths runs, in release.WorkingTreeStatusArguments' words, the question a release asks of cohere-swift's inputs too.
//
// Each binary's bit covers its own inputs, the files its hash reads. The `--dev` cohere's are the whole
// module, as Go's `vcs.modified` was, so it asks with no pathspec. cohere-swift's are release.SwiftPackageInputs,
// so a member's edit elsewhere in the repository never marks cohere-swift modified (#50wtb2s).
//
// Submodules are left out, as steward's worktree checks leave them, so a worktree whose TypeScript is a symlink
// still answers. A caller whose binary holds a submodule's code asks about it apart (see developmentTreeState).
//
// A git that cannot answer reads as modified. Nothing then vouches for the tree, and that is the answer
// the manifest gives a package with no git context at all.
//
// Measured on 2026-11-12, median of five on a warm index: the whole repository took 116 ms on cohere's
// checkout and 72 ms on another large project's, and cohere-swift's inputs 14 ms on cohere's.
func workingTreeModified(paths Paths, repository string, pathspecs ...string) bool {
	status, gitOutputError := askGit(paths, repository, release.WorkingTreeStatusArguments(pathspecs...)...)
	return gitOutputError != nil || strings.TrimSpace(status) != ""
}

// developmentTreeState is the state a `--dev` cohere is stamped with: the commit `HEAD` names, empty when it
// cannot be read, and whether anything compiled in could differ from that commit.
//
// The vendored compiler is compiled in, so it counts here where workingTreeModified leaves submodules out: a
// checkout at another commit than the one `HEAD` pins, or with changes of its own. These are the facts Go's
// `vcs.revision` and `vcs.modified` stamped before the build turned VCS stamping off, which it did so the
// binary reports what its name holds (ResolveWorkingTree). The three questions run at once: measured on
// 2026-11-12, cohere's tree took 116 ms and the compiler's 165 ms, so asking in turn would cost their sum.
// The compiler is where the checkout's own `.gitmodules` file holds it, and a file that can't say reads as
// modified, as a git that cannot answer does.
func developmentTreeState(paths Paths, compilerCommit string) (string, bool) {
	commit, readHeadError := readHead(paths.ModuleDirectory)
	if readHeadError != nil {
		commit = ""
	}
	compilerPath, compilerPathError := typescript_submodule.InDirectory(paths.ModuleDirectory)
	if compilerPathError != nil {
		return commit, true
	}

	treeModified := make(chan bool, 1)
	go func() { treeModified <- workingTreeModified(paths, paths.ModuleDirectory) }()
	compilerChanged := make(chan bool, 1)
	go func() {
		compilerChanged <- workingTreeModified(paths, filepath.Join(paths.ModuleDirectory,
			filepath.FromSlash(compilerPath)))
	}()
	pinned, gitOutputError := askGit(paths, paths.ModuleDirectory, "rev-parse", "HEAD:"+compilerPath)
	compilerMoved := gitOutputError != nil || strings.TrimSpace(pinned) != compilerCommit

	treeIsModified, compilerIsModified := <-treeModified, <-compilerChanged
	return commit, readHeadError != nil || compilerMoved || treeIsModified || compilerIsModified
}
