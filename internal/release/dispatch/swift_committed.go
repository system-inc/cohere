package dispatch

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/release/provenance"
)

// cohere-swift a gate runs is built from the same commit as the cohere binary running it.
//
// Until this existed it was built from the shared working tree's `swift_language/`, so any member's uncommitted
// Swift rule was live in every Swift project's gate, the defect #yd6yprj removed for the cohere binary.
//
// The tree it builds is a detached git worktree at the commit, not a `git archive` extraction, for two
// reasons that were measured rather than assumed (2026-10-02):
//
//   - cohere-swift's manifest reads `Context.gitInformation?.hasUncommittedChanges ?? true`. An extraction
//     has no git context, so every committed binary would report itself modified. A worktree at the
//     commit reports false, and that reading also rules out SwiftPM having found the enclosing checkout,
//     which was dirty at the time.
//   - Moving one worktree between commits rewrites only the files that differ, so SwiftPM's build stays
//     warm: a cold build took 225s, a move three Swift files away rebuilt in 20s, an unchanged tree in 2s.
//
// The worktree belongs to this cache and nobody edits it. If it is ever found dirty the build is refused
// rather than forced, because forcing would discard something without knowing what it was. If it is found not to be
// a worktree of this repository at all, there is nothing in it git could show, and it is made again (checkOutWorktree).

// resolveCommittedSwiftBinary returns cohere-swift for commit, building it when the cache has none.
func resolveCommittedSwiftBinary(
	run Run,
	paths Paths,
	commit string,
	toolchain string,
	contract int,
) (string, bool, error) {
	hash, committedSwiftPackageHashError := committedSwiftPackageHash(paths, commit, toolchain)
	if committedSwiftPackageHashError != nil {
		return "", false, committedSwiftPackageHashError
	}
	binaryPath := paths.SwiftBinaryPath(hash)
	if _, statError := os.Stat(binaryPath); statError == nil {
		markSwiftEngineUsed(binaryPath)
		return binaryPath, false, nil
	}

	if createDirectoryError := os.MkdirAll(paths.CacheDirectory, 0o755); createDirectoryError != nil {
		return "", false, fmt.Errorf("creating %s: %w", paths.CacheDirectory, createDirectoryError)
	}
	unlock, lockExclusiveError := lockExclusive(paths.swiftSourceLock())
	if lockExclusiveError != nil {
		return "", false, lockExclusiveError
	}
	defer unlock()

	// Asked again under the lock: a run waiting here behind another that built this same binary finds
	// it, and does not move the worktree or build again.
	if _, statError := os.Stat(binaryPath); statError == nil {
		markSwiftEngineUsed(binaryPath)
		return binaryPath, false, nil
	}

	// Built to a temporary name and renamed only once proven, so a concurrent run never execs a binary
	// that failed its proof.
	temporary := binaryPath + fmt.Sprintf(".partial-%d", os.Getpid())
	// Ignored: after the rename the name is gone and this fails by design, and a partial file left behind on a
	// failure path is removed by the prune once its writer has been gone for the hour.
	defer os.Remove(temporary)

	// A shared binary is taken to the temporary name a build would write, so it is proven the same way: its sum
	// says its bytes are the ones a fill put there, and the proof that they report the clean tree a committed
	// build must have. Taken, it needs no worktree.
	taken, takeSharedSwiftEngineError := takeSharedSwiftEngine(run.Progress, binaryPath, temporary)
	if takeSharedSwiftEngineError != nil {
		return "", false, takeSharedSwiftEngineError
	}
	if !taken {
		worktree := paths.SwiftSourceWorktree()
		if checkOutWorktreeError := checkOutWorktree(
			run.Progress,
			paths,
			worktree,
			commit,
		); checkOutWorktreeError != nil {
			return "", false, checkOutWorktreeError
		}

		// Nothing stated about the tree: the manifest reads git in a worktree nobody edits, and the proof below
		// checks what it read.
		if buildSwiftProductError := buildSwiftProduct(
			run,
			filepath.Join(worktree, "swift_language"),
			paths.SwiftCommittedBuildDirectory(),
			temporary,
			nil,
		); buildSwiftProductError != nil {
			return "", false, buildSwiftProductError
		}
	}
	if proveCommittedSwiftBinaryError := proveCommittedSwiftBinary(
		run.Environment,
		temporary,
		commit,
		contract,
	); proveCommittedSwiftBinaryError != nil {
		return "", false, proveCommittedSwiftBinaryError
	}
	if renameError := os.Rename(temporary, binaryPath); renameError != nil {
		return "", false, fmt.Errorf("moving the built cohere-swift into the cache: %w", renameError)
	}
	if taken {
		return binaryPath, false, nil
	}
	if fillSwiftEngineFolderError := fillSwiftEngineFolder(binaryPath); fillSwiftEngineFolderError != nil {
		return "", false, fillSwiftEngineFolderError
	}
	return binaryPath, true, nil
}

// committedSwiftPackageHash names cohere-swift for commit without reading a single file from disk.
//
// Git object ids are content addresses, so `commit:swift_language/Sources` names exactly the sources at that
// commit. A cache hit therefore never touches the worktree, and after the first run at a commit it
// starts no git either: see swiftPackageInputObjects.
func committedSwiftPackageHash(paths Paths, commit string, toolchain string) (string, error) {
	objects, swiftPackageInputObjectsError := swiftPackageInputObjects(paths, commit)
	if swiftPackageInputObjectsError != nil {
		return "", swiftPackageInputObjectsError
	}

	digest := sha256.New()
	fmt.Fprintf(digest, "kind\x00%s\x00", snapshotTag)
	fmt.Fprintf(digest, "toolchain\x00%s\x00", toolchain)
	fmt.Fprintf(digest, "platform\x00%s/%s\x00", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(digest, "configuration\x00%s\x00", swiftBuildIdentity())
	for index, input := range release.SwiftPackageInputs {
		fmt.Fprintf(digest, "input\x00%s\x00%s\x00", input, objects[index])
	}
	return hex.EncodeToString(digest.Sum(nil))[:hashLength], nil
}

// swiftPackageInputObjects are the object ids of cohere-swift's inputs at commit, one per
// release.SwiftPackageInputs entry.
//
// A commit's tree never changes, so the answer is asked of git once and kept, named for the commit and
// for the list of inputs asked about: a cohere whose list differs reads its own file. A kept answer that
// is not the right number of object names is asked again rather than trusted.
func swiftPackageInputObjects(paths Paths, commit string) ([]string, error) {
	list := sha256.Sum256([]byte(strings.Join(release.SwiftPackageInputs, "\x00")))
	kept := filepath.Join(paths.CacheDirectory, "swift-inputs", commit+"-"+hex.EncodeToString(list[:])[:hashLength])
	if contents, readError := os.ReadFile(kept); readError == nil {
		objects := strings.Fields(string(contents))
		valid := len(objects) == len(release.SwiftPackageInputs)
		for _, object := range objects {
			valid = valid && isObjectName(object)
		}
		if valid {
			return objects, nil
		}
	}

	specifications := make([]string, 0, len(release.SwiftPackageInputs))
	for _, input := range release.SwiftPackageInputs {
		specifications = append(specifications, commit+":"+input)
	}
	// No --verify: it accepts exactly one argument. Each specification here is `<hex commit>:<path>`.
	output, gitOutputError := askGit(paths, paths.ModuleDirectory, append([]string{"rev-parse"}, specifications...)...)
	if gitOutputError != nil {
		// rev-parse with several arguments stops at the first it cannot resolve, so the message names
		// what was asked rather than guessing which one was missing.
		return nil, fmt.Errorf(
			"reading cohere-swift's inputs at %s (%s): %w",
			provenance.ShortCommit(commit),
			strings.Join(release.SwiftPackageInputs, ", "),
			gitOutputError,
		)
	}
	objects := strings.Fields(output)
	if len(objects) != len(release.SwiftPackageInputs) {
		return nil, fmt.Errorf(
			"asked git for %d cohere-swift inputs at %s and got %d answers",
			len(release.SwiftPackageInputs),
			provenance.ShortCommit(commit),
			len(objects),
		)
	}

	// Kept through a temporary and a rename, so a concurrent run reads a whole answer or none. Failing to
	// keep it costs the next run one git call, so it is not an error.
	if createDirectoryError := os.MkdirAll(filepath.Dir(kept), 0o755); createDirectoryError == nil {
		if temporary, temporaryFileError := os.CreateTemp(filepath.Dir(kept), ".inputs-*"); temporaryFileError == nil {
			_, writeError := temporary.WriteString(strings.Join(objects, "\n") + "\n")
			closeError := temporary.Close()
			if writeError != nil || closeError != nil || os.Rename(temporary.Name(), kept) != nil {
				// Ignored: keeping the answer only saves a git call, and a temporary that outlives this is a few
				// bytes under a name nothing reads.
				os.Remove(temporary.Name())
			}
		}
	}
	return objects, nil
}

// checkOutWorktree puts the worktree at commit, creating it the first time, and again whenever what stands at its path
// is not a working worktree of this repository, saying a recovery on progress, the run's (#5e6zvke).
//
// A worktree whose link to this repository broke is a cache entry that no longer proves itself, so it is thrown away
// and made again, as deleting `.cache/cohere` would. On 2026-11-25 a cleanup pruned `.git/worktrees/swift-source1`
// while `.cache/cohere/swift-source` still named it, and every run in cohere refused until a person removed the
// directory, which no agent can (#n0t211t). The recovery says so on one line, because the build after it is a cold one.
func checkOutWorktree(progress *Progress, paths Paths, worktree string, commit string) error {
	if _, statError := os.Lstat(worktree); statError == nil {
		problem, worktreeProblemError := worktreeProblem(paths, worktree)
		if worktreeProblemError != nil {
			return worktreeProblemError
		}
		if problem == "" {
			return moveWorktree(paths, worktree, commit)
		}
		if removeError := removeSwiftSourceWorktree(paths, worktree); removeError != nil {
			return fmt.Errorf(
				"%s is not a working worktree of this repository (%s), so cohere-swift was not built: %w",
				worktree,
				problem,
				removeError,
			)
		}
		// A failure's line, the one kind that prints on every run: the cache was wrong, and the cold build that follows
		// should not look unexplained.
		progress.Fail(
			"cohere: removed %s, which was not a working worktree of this repository (%s); making it again",
			worktree,
			strings.ReplaceAll(problem, "\n", " "),
		)
	} else if !errors.Is(statError, os.ErrNotExist) {
		return fmt.Errorf("reading cohere-swift's worktree at %s: %w", worktree, statError)
	}

	// Pruned first, so a worktree whose directory is gone but which git still lists, as deleting `.cache/cohere` leaves
	// one, is cleared: git refuses to add at a path it lists as "a missing but already registered worktree" (git 2.54.0
	// on this Mac, 2026-11-25). Prune clears only entries whose directory is gone.
	if _, gitOutputError := askGit(paths, paths.ModuleDirectory, "worktree", "prune"); gitOutputError != nil {
		return fmt.Errorf("pruning this repository's worktrees before creating cohere-swift's: %w", gitOutputError)
	}
	if _, gitOutputError := askGit(
		paths,
		paths.ModuleDirectory,
		"worktree",
		"add",
		"--detach",
		worktree,
		commit,
	); gitOutputError != nil {
		return fmt.Errorf("creating cohere-swift's worktree at %s: %w", worktree, gitOutputError)
	}
	return requireWorktreeAt(paths, worktree, commit)
}

// moveWorktree moves a worktree this repository owns to commit.
func moveWorktree(paths Paths, worktree string, commit string) error {
	// The worktree is ours, so it must be clean before it moves. A plain checkout refuses to overwrite local changes
	// on its own; this says why before git does, and names the path.
	if requireCleanWorktreeError := requireCleanWorktree(paths, worktree); requireCleanWorktreeError != nil {
		return requireCleanWorktreeError
	}
	if _, gitOutputError := askGit(paths, worktree, "checkout", "--quiet", "--detach", commit); gitOutputError != nil {
		return fmt.Errorf("moving cohere-swift's worktree to %s: %w", provenance.ShortCommit(commit), gitOutputError)
	}
	return requireWorktreeAt(paths, worktree, commit)
}

// worktreeProblem says why worktree is not a working worktree of this repository, and says nothing when it is one.
//
// It is one when git, asked in it, names it as its own top level and this repository's git directory as its common
// one. Each other answer git gave on 2026-11-25 (git 2.54.0, this Mac) is a problem: a worktree whose entry was pruned
// fails with "fatal: not a git repository: (null)", a directory with no `.git` of its own answers with the enclosing
// checkout's top level, since the cache sits inside it, and another repository's worktree answers with that
// repository's git directory.
//
// The repository is asked first, and a git that cannot answer it leaves the worktree as it is: a failure that is not
// the worktree's own never costs it.
func worktreeProblem(paths Paths, worktree string) (string, error) {
	repository, gitOutputError := askGit(
		paths,
		paths.ModuleDirectory,
		"rev-parse",
		"--path-format=absolute",
		"--git-common-dir",
	)
	if gitOutputError != nil {
		return "", fmt.Errorf(
			"reading this repository's git directory, so cohere-swift's worktree %s was left as it is: %w",
			worktree,
			gitOutputError,
		)
	}
	answer, gitOutputError := askGit(
		paths,
		worktree,
		"rev-parse",
		"--path-format=absolute",
		"--show-toplevel",
		"--git-common-dir",
	)
	if gitOutputError != nil {
		return gitOutputError.Error(), nil
	}
	lines := strings.Split(strings.TrimSpace(answer), "\n")
	if len(lines) != 2 {
		return fmt.Sprintf("git named %q as its top level and git directory", answer), nil
	}
	if resolvedPath(lines[0]) != resolvedPath(worktree) {
		return fmt.Sprintf("git finds the checkout at %s there, not a worktree of its own", lines[0]), nil
	}
	if resolvedPath(lines[1]) != resolvedPath(strings.TrimSpace(repository)) {
		return fmt.Sprintf(
			"its git directory is %s, not this repository's %s",
			lines[1],
			strings.TrimSpace(repository),
		), nil
	}
	return "", nil
}

// resolvedPath is path with its links resolved, or as written when it cannot be resolved, so two names for one
// directory compare equal (macOS's /tmp and /var are links to /private, and git answers with the resolved name).
func resolvedPath(path string) string {
	if resolved, resolveError := filepath.EvalSymlinks(path); resolveError == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// removeSwiftSourceWorktree removes worktree, which is not a working worktree of this repository, and refuses any path
// that, its links resolved, is not exactly `.cache/cohere/swift-source` inside this repository.
//
// A recursive delete in production code, so it holds to the one path it exists for. A link at that path, or one in
// the cache's own path, that leads anywhere else resolves to somewhere else and is refused, naming both. What is
// removed is the resolved path that was checked, and os.RemoveAll removes a link inside it without following it, so
// nothing outside the cache is touched.
func removeSwiftSourceWorktree(paths Paths, worktree string) error {
	module, resolveModuleError := filepath.EvalSymlinks(paths.ModuleDirectory)
	if resolveModuleError != nil {
		return fmt.Errorf("refusing to remove %s: this repository's own path could not be resolved: %w",
			worktree, resolveModuleError)
	}
	owned := filepath.Join(module, ".cache", "cohere", "swift-source")
	resolved, resolveError := filepath.EvalSymlinks(worktree)
	if resolveError != nil {
		return fmt.Errorf("refusing to remove %s: it could not be resolved, so it is not shown to be %s: %w",
			worktree, owned, resolveError)
	}
	if resolved != owned {
		return fmt.Errorf("refusing to remove %s: it resolves to %s, and only %s is ever removed",
			worktree, resolved, owned)
	}
	if removeError := os.RemoveAll(resolved); removeError != nil {
		return fmt.Errorf("removing %s: %w", resolved, removeError)
	}
	return nil
}

// requireCleanWorktree refuses a worktree with anything uncommitted in it, untracked files included.
func requireCleanWorktree(paths Paths, worktree string) error {
	status, gitOutputError := askGit(paths, worktree, "status", "--porcelain")
	if gitOutputError != nil {
		return fmt.Errorf(
			"%s is not a usable git worktree, so cohere-swift was not built (remove it by name and it will be recreated): %w",
			worktree,
			gitOutputError,
		)
	}
	if strings.TrimSpace(status) != "" {
		return fmt.Errorf(
			"cohere-swift's worktree %s has changes nobody should have made there, so it was not moved or built:\n%s",
			worktree,
			strings.TrimRight(status, "\n"),
		)
	}
	return nil
}

// requireWorktreeAt confirms the worktree is clean and at commit, which is what the build is about to
// claim.
func requireWorktreeAt(paths Paths, worktree string, commit string) error {
	head, gitOutputError := askGit(paths, worktree, "rev-parse", "HEAD")
	if gitOutputError != nil {
		return fmt.Errorf("reading cohere-swift's worktree: %w", gitOutputError)
	}
	if strings.TrimSpace(head) != commit {
		return fmt.Errorf(
			"cohere-swift's worktree is at %s after checking out %s",
			provenance.ShortCommit(strings.TrimSpace(head)),
			provenance.ShortCommit(commit),
		)
	}
	return requireCleanWorktree(paths, worktree)
}

// proveCommittedSwiftBinary asks the built binary what it is and refuses it unless it reports a clean
// source tree.
//
// cohere-swift's commit field reads "dev" until the release build stamps it (ProgramVersion.swift), so it
// cannot be checked here yet. What can be checked is the bit its manifest computed from the tree it was
// built in, which is exactly the property this build exists to have.
func proveCommittedSwiftBinary(environment []string, binaryPath string, commit string, contract int) error {
	command := exec.Command(binaryPath, "--contract", fmt.Sprint(contract), "--version")
	command.Env = environment
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, outputError := command.Output()
	if outputError != nil {
		return fmt.Errorf("cohere-swift built from %s failed its own --version (%w), so it was not cached: %s",
			provenance.ShortCommit(commit), outputError, strings.TrimSpace(standardError.String()))
	}

	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		var record struct {
			Kind               string `json:"kind"`
			SourceTreeModified *bool  `json:"sourceTreeModified"`
		}
		if json.Unmarshal(scanner.Bytes(), &record) != nil || record.Kind != "provenance" {
			continue
		}
		if record.SourceTreeModified == nil {
			return fmt.Errorf(
				"cohere-swift built from %s reported provenance without sourceTreeModified, so it was not cached",
				provenance.ShortCommit(commit),
			)
		}
		if *record.SourceTreeModified {
			return fmt.Errorf(
				"cohere-swift built from %s reports a modified source tree, which a build from a clean worktree at that commit cannot have, so it was not cached",
				provenance.ShortCommit(commit),
			)
		}
		return nil
	}
	return fmt.Errorf(
		"cohere-swift built from %s printed no provenance record for --version, so it was not cached:\n%s",
		provenance.ShortCommit(commit),
		output,
	)
}
