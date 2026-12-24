package dispatch

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/program_path"
	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// The launcher builds the cohere every project's gate runs from the checkout's committed tree, never
// from its working tree.
//
// The checkout is shared. Several members edit it at once, and until this existed the binary was
// named for a hash of whatever `go list` found on disk, so any member's half-written rule went live in
// every project's gate on the next run. On 2026-10-02 one member's uncommitted reading of nested
// literals turned new Tailwind findings on in a project before anyone had classified the work. The work
// was right; the gate was still running code nobody had committed, which is the honesty doctrine
// failing inside the toolchain that enforces it.
//
// So a gate run builds from a snapshot of `HEAD`: this repository extracted with `git archive`, and the
// vendored compiler extracted at the commit `HEAD` pins it to. Nothing in either comes from a working
// tree, the compiler submodule's included. Testing uncommitted work is still possible, and it is
// explicit: `--dev` builds the working tree and says so on every run.

// snapshotTag is mixed into the binary hash so a committed-tree build can never share a name with a
// binary built any other way. Both kinds land in the same directory.
const snapshotTag = "committed-tree"

// compilerSubdirectory is the part of the vendored compiler the build reads. `go.work` uses only the
// compiler's `tsc`, `./libraries/typescript_go/tsc` in this tree, so the rest of the submodule (another few hundred
// files of tooling) is left out of the snapshot.
const compilerSubdirectory = "tsc"

// ResolveCommitted returns a cohere binary built from the checkout's `HEAD`, building it when the
// cache has none.
//
// The returned string is the commit the binary was built from, so the caller can say which one ran,
// and the boolean reports whether a build happened.
func ResolveCommitted(
	paths Paths,
	packagePath string,
) (binaryPath string, commit string, built bool, resolveCommittedError error) {
	build, resolveCommittedError := readCommittedBuild(paths.environment, paths.ModuleDirectory)
	if resolveCommittedError != nil {
		return "", "", false, resolveCommittedError
	}

	binaryPath = paths.BinaryPath(build.hash())
	if _, statError := os.Stat(binaryPath); statError == nil {
		return binaryPath, build.Commit, false, nil
	}

	// Asked only for a build. The commit already decides the binary's name, the pin included, so a run
	// that finds its binary has no use for it, and reading a tree is the one question that needs git.
	build.CompilerCommit, resolveCommittedError = paths.pinReader()(paths.ModuleDirectory, build.Commit)
	if resolveCommittedError != nil {
		return "", "", false, resolveCommittedError
	}
	if buildCommittedError := buildCommitted(paths, packagePath, build, binaryPath); buildCommittedError != nil {
		return "", "", false, buildCommittedError
	}
	return binaryPath, build.Commit, true, nil
}

// readCommittedBuild reads `HEAD` and the toolchain, which is everything a binary's name depends on. The
// compiler commit `HEAD` pins is read only when a build needs it; see ResolveCommitted.
func readCommittedBuild(runEnvironment []string, moduleDirectory string) (committedBuild, error) {
	commit, readHeadError := readHead(moduleDirectory)
	if readHeadError != nil {
		return committedBuild{}, fmt.Errorf("reading the commit to build cohere from: %w", readHeadError)
	}

	goVersion, goEnvironmentError := goEnvironment(runEnvironment, moduleDirectory)
	if goEnvironmentError != nil {
		return committedBuild{}, goEnvironmentError
	}

	return committedBuild{Commit: commit, GoVersion: goVersion}, nil
}

// buildCommitted extracts the snapshot, builds it, and proves the result before it can be found.
func buildCommitted(paths Paths, packagePath string, build committedBuild, binaryPath string) error {
	for _, directory := range []string{paths.BinaryDirectory(), paths.SnapshotDirectory(), paths.CompilerDirectory()} {
		if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
			return fmt.Errorf("creating %s: %w", directory, createDirectoryError)
		}
	}

	Report.Step("cohere: building from commit %s, its committed tree only", provenance.ShortCommit(build.Commit))

	// A directory of its own, so two runs building at once never extract over each other.
	created, temporaryDirectoryError := os.MkdirTemp(
		paths.SnapshotDirectory(),
		provenance.ShortCommit(build.Commit)+"-*",
	)
	if temporaryDirectoryError != nil {
		return fmt.Errorf("creating a snapshot directory: %w", temporaryDirectoryError)
	}
	// Ignored: a snapshot left behind has no writer once this build ends, and the prune removes it after the hour.
	defer os.RemoveAll(created)

	// Every path below is the resolved one. Go resolves the build's working directory through any
	// symlink and compares it with the workspace file's location, so a snapshot named through a link
	// (macOS's `/var` is one, to `/private/var`) is reported as outside its own workspace and fails to
	// build. Found by the test fixture, which lives under `/var`.
	snapshot, resolveSymlinksError := filepath.EvalSymlinks(created)
	if resolveSymlinksError != nil {
		return fmt.Errorf("resolving the snapshot directory: %w", resolveSymlinksError)
	}

	if extractGitArchiveError := extractGitArchive(
		paths,
		paths.ModuleDirectory,
		build.Commit,
		"",
		snapshot,
	); extractGitArchiveError != nil {
		return fmt.Errorf("extracting commit %s: %w", provenance.ShortCommit(build.Commit), extractGitArchiveError)
	}

	compiler, ensureCompilerError := ensureCompiler(paths, build.CompilerCommit)
	if ensureCompilerError != nil {
		return ensureCompilerError
	}

	// `git archive` writes the submodule as an empty directory. The compiler goes in its place
	// as a link, which Go follows for a workspace module, and which keeps the snapshot to this
	// repository's own few thousand files. Its place is the one the snapshot's own `.gitmodules` names,
	// the commit's layout rather than this code's.
	snapshotPath, snapshotPathError := typescript_submodule.InDirectory(snapshot)
	if snapshotPathError != nil {
		return fmt.Errorf("reading where the snapshot holds the compiler: %w", snapshotPathError)
	}
	// The snapshot holds whatever links the commit does, so its place is proven reached through real directories
	// before anything is removed or linked there.
	if checkError := typescript_submodule.CheckPlace(snapshot, snapshotPath); checkError != nil {
		return fmt.Errorf("the snapshot's compiler place: %w", checkError)
	}
	submodulePath := filepath.Join(snapshot, filepath.FromSlash(snapshotPath))
	if removeError := os.Remove(submodulePath); removeError != nil && !errors.Is(removeError, os.ErrNotExist) {
		return fmt.Errorf("clearing the submodule placeholder in the snapshot: %w", removeError)
	}
	if symlinkError := os.Symlink(compiler, submodulePath); symlinkError != nil {
		return fmt.Errorf("linking the compiler into the snapshot: %w", symlinkError)
	}

	// Built to a temporary name and renamed only once proven, so a concurrent run never finds, and
	// execs, a binary that is half-written or that failed its proof.
	// The suffix stays last, so Windows runs the proof against the temporary name as it runs the binary.
	temporary := strings.TrimSuffix(binaryPath, executableSuffix) +
		fmt.Sprintf(".partial-%d", os.Getpid()) +
		executableSuffix
	// Ignored: after the rename the name is gone and this fails by design, and a partial file left behind on a
	// failure path is removed by the prune once its writer has been gone for the hour.
	defer os.Remove(temporary)

	if goBuildSnapshotError := goBuildSnapshot(
		paths,
		snapshot,
		packagePath,
		build,
		temporary,
	); goBuildSnapshotError != nil {
		return goBuildSnapshotError
	}
	if proveCommittedBinaryError := proveCommittedBinary(temporary, snapshot, build); proveCommittedBinaryError != nil {
		return proveCommittedBinaryError
	}
	if renameError := os.Rename(temporary, binaryPath); renameError != nil {
		return fmt.Errorf("moving the built binary into the cache: %w", renameError)
	}

	pruneAfterBuild(paths, binaryPath, compiler)
	return nil
}

// pruneAfterBuild trims the binary cache once a new binary is in it, which is when the cache grows.
//
// It never fails the build: the binary is built and proven, and a prune that could not finish leaves
// the cache as large as it was, which is the state it started in. It says so instead. Every outcome
// goes to the prune log, a prune that removed nothing included, and what was removed is a note for
// --verbose, so an ordinary build stays quiet.
func pruneAfterBuild(paths Paths, keep string, currentCompiler string) {
	now := time.Now()
	plan, planPruneError := PlanPrune(paths, []string{keep}, currentCompiler, now)
	if planPruneError != nil {
		Report.Fail("cohere: the cache was not pruned: %v", planPruneError)
		return
	}
	removed, applyError := ApplyPrune(paths, plan)
	if recordPruneError := RecordPrune(paths, plan, removed, now); recordPruneError != nil {
		Report.Fail("cohere: the prune log was not written: %v", recordPruneError)
	}
	if len(removed) > 0 {
		bytes := int64(0)
		for _, file := range removed {
			bytes += file.Bytes
		}
		Report.Note("cohere: pruned %d cached binaries and extractions (%.1f GB) unused for over an hour; names in %s",
			len(removed), float64(bytes)/1e9, paths.PruneLogPath())
	}
	if applyError != nil {
		Report.Fail("cohere: the prune stopped part way: %v", applyError)
	}
}

// ensureCompiler returns an extraction of the compiler at compilerCommit, creating it once.
//
// It is keyed by the full commit, so a moved pin can never reuse an extraction of the previous one.
func ensureCompiler(paths Paths, compilerCommit string) (string, error) {
	key := compilerCommit
	compiler := filepath.Join(paths.CompilerDirectory(), key)

	if _, statError := os.Stat(compiler); statError == nil {
		// Marked as used, because the prune removes an extraction untouched for an hour and an
		// extraction's own time is when it was made. A build against a pin extracted yesterday would
		// otherwise compile against a directory the next prune is free to take.
		if changeTimesError := os.Chtimes(compiler, time.Now(), time.Now()); changeTimesError != nil {
			return "", fmt.Errorf(
				"marking the compiler at %s in use: %w",
				provenance.ShortCommit(compilerCommit),
				changeTimesError,
			)
		}
		return compiler, nil
	}

	Report.Step(
		"cohere: extracting the compiler at %s, once per pin (about seven seconds)",
		provenance.ShortCommit(compilerCommit),
	)

	partial, temporaryDirectoryError := os.MkdirTemp(paths.CompilerDirectory(), key+".partial-*")
	if temporaryDirectoryError != nil {
		return "", fmt.Errorf("creating a compiler directory: %w", temporaryDirectoryError)
	}
	// After a successful rename the name no longer exists and this does nothing.
	// Ignored: a partial extraction left behind on a failure path is removed by the prune once it is an hour old.
	defer os.RemoveAll(partial)

	// The submodule's repository is where the checkout's own `.gitmodules` file holds it.
	checkoutPath, checkoutPathError := typescript_submodule.InDirectory(paths.ModuleDirectory)
	if checkoutPathError != nil {
		return "", fmt.Errorf("reading where the checkout holds the compiler: %w", checkoutPathError)
	}
	submodule := filepath.Join(paths.ModuleDirectory, filepath.FromSlash(checkoutPath))
	if extractGitArchiveError := extractGitArchive(
		paths,
		submodule,
		compilerCommit,
		compilerSubdirectory,
		partial,
	); extractGitArchiveError != nil {
		return "", fmt.Errorf(
			"extracting the compiler at %s (if the commit is missing, the submodule has not fetched it: "+
				"run `git submodule sync && git submodule update --init` in %s): %w",
			provenance.ShortCommit(compilerCommit),
			paths.ModuleDirectory,
			extractGitArchiveError,
		)
	}

	if renameError := os.Rename(partial, compiler); renameError != nil {
		// Another run finished the same extraction first. Its directory is identical by construction,
		// so it is used and this one is discarded.
		if _, statError := os.Stat(compiler); statError == nil {
			return compiler, nil
		}
		return "", fmt.Errorf("moving the compiler into the cache: %w", renameError)
	}
	return compiler, nil
}

// goBuildSnapshot compiles the snapshot.
//
// VCS stamping is off, and the commits are stamped explicitly instead. The snapshot has no `.git` of
// its own and sits inside this checkout, so with stamping on Go walks up to the checkout and records
// the working tree's revision and its dirty state, which is the state this build exists to exclude.
//
// `GOWORK` is set to the snapshot's own workspace file. An inherited `GOWORK` pointing at the checkout
// would build the checkout's modules from inside the snapshot without any error.
func goBuildSnapshot(paths Paths, snapshot string, packagePath string, build committedBuild, outputPath string) error {

	linkerFlags := []string{}
	arguments := []string{"build", "-buildvcs=false"}
	for _, flag := range ReleaseBuildFlags {
		// The release flags carry their own `-ldflags`, and Go keeps only the last one given, so the
		// stamps are joined onto it rather than passed as a second flag that would erase the first.
		if value, isLinkerFlags := strings.CutPrefix(flag, "-ldflags="); isLinkerFlags {
			linkerFlags = append(linkerFlags, value)
			continue
		}
		arguments = append(arguments, flag)
	}
	workspace := "GOWORK=" + filepath.Join(snapshot, "go.work")
	formatter, formatterIdentityError := FormatterIdentity(
		paths.environment, snapshot, build.GoVersion, []string{workspace})
	if formatterIdentityError != nil {
		return formatterIdentityError
	}
	linkerFlags = append(linkerFlags,
		"-X", provenance.StampPackage+".selfCommit="+build.Commit,
		"-X", provenance.StampPackage+".compilerCommit="+build.CompilerCommit,
		"-X", provenance.StampPackage+".formatterIdentity="+formatter,
	)
	// The repository the pin lives in, so `--version` names it beside the commit. Since ffaddb2 the pin is on
	// a fork, and a bare commit sends a reader to microsoft/TypeScript, where it does not exist.
	if upstream := committedCompilerUpstream(snapshot); upstream != "" {
		linkerFlags = append(linkerFlags, "-X", provenance.StampPackage+".compilerUpstream="+upstream)
	}
	arguments = append(arguments, "-ldflags="+strings.Join(linkerFlags, " "), "-o", outputPath, packagePath)

	// The shared Go cache, as build() uses: see ReleaseBuildFlags.
	buildEnvironment := environmentIn(
		snapshot, slices.Concat(baseEnvironment(paths.environment), []string{workspace, "CGO_ENABLED=0"}))
	goPath, lookGoError := program_path.InEnvironment(buildEnvironment, "go")
	if lookGoError != nil {
		return fmt.Errorf("building cohere from commit %s: %w", provenance.ShortCommit(build.Commit), lookGoError)
	}
	command := exec.Command(goPath, arguments...)
	command.Dir = snapshot
	command.Env = buildEnvironment
	command.Stderr = os.Stderr

	if runError := command.Run(); runError != nil {
		return fmt.Errorf("building cohere from commit %s: %w", provenance.ShortCommit(build.Commit), runError)
	}
	if _, statError := os.Stat(outputPath); statError != nil {
		return fmt.Errorf("go build reported success but produced no binary at %s: %w", outputPath, statError)
	}
	return nil
}

// proveCommittedBinary asks the built binary what it is, and refuses it unless the answer matches the
// build.
//
// Go's exit code says the compile succeeded. It does not say the stamps took. The binary's own
// `--version` does, so the proof is read off the artifact rather than off the steps that made it.
func proveCommittedBinary(binaryPath string, workingDirectory string, build committedBuild) error {
	command := exec.Command(binaryPath, "--version")
	command.Dir = workingDirectory
	output, outputError := command.CombinedOutput()
	if outputError != nil {
		return fmt.Errorf("the binary built from %s failed its own --version (%w), so it was not cached:\n%s",
			provenance.ShortCommit(build.Commit), outputError, output)
	}
	return checkCommittedVersion(string(output), build.Commit)
}

// checkCommittedVersion is the judgement proveCommittedBinary makes, separate so it can be tested
// against the text a real binary prints without building one.
func checkCommittedVersion(version string, commit string) error {
	commitNamed := false
	for line := range strings.SplitSeq(version, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "commit:" && fields[1] == provenance.ShortCommit(commit) {
			commitNamed = true
		}
	}

	if !commitNamed {
		return fmt.Errorf(
			"the binary built from %s does not name that commit in --version, so it cannot be traced back to it "+
				"and was not cached:\n%s",
			provenance.ShortCommit(commit),
			version,
		)
	}
	if strings.Contains(version, "uncommitted changes") {
		return fmt.Errorf(
			"the binary built from %s reports uncommitted changes, which a committed-tree build cannot have, "+
				"so it was not cached:\n%s",
			provenance.ShortCommit(commit),
			version,
		)
	}
	return nil
}

// extractGitArchive writes a commit's tree, or one subdirectory of it, into an empty directory.
//
// `git archive` reads objects rather than files, so nothing in the working tree can reach the
// extraction, which is the whole point. The tar is read here rather than handed to `tar`, so every
// entry's path is checked against the destination before anything is written.
//
// The tar streams from git into the extraction, never held whole: the compiler's is 257 MB (measured 2026-11-25).
func extractGitArchive(
	paths Paths,
	repository string,
	commit string,
	subdirectory string,
	destination string,
) error {
	arguments := []string{"archive", "--format=tar", commit}
	if subdirectory != "" {
		arguments = append(arguments, subdirectory)
	}
	stream, sink := io.Pipe()
	ran := make(chan error, 1)
	go func() {
		ran <- paths.runner()(repository, sink, arguments...)
		// The tar ends where git's output does, a failure included, so the extraction reads to an end either way and
		// git's own error is said below.
		// Ignored: closing a pipe's write end always succeeds.
		_ = sink.Close()
	}()

	written, extractError := extractTar(stream, destination)
	// Drained so git is never blocked writing into a pipe nobody reads after an extraction error.
	// Ignored: the drain only frees git to exit, and what went wrong is said by the extraction's error or by git's.
	_, _ = io.Copy(io.Discard, stream)
	runError := <-ran

	if extractError != nil {
		return extractError
	}
	if runError != nil {
		return runError
	}
	if written == 0 {
		// An empty extraction builds into nothing that runs, or worse, into something that runs and
		// checks nothing. A commit always has files, so zero is a failure that has to say so.
		return fmt.Errorf("git archive of %s wrote no files, which cannot be right", provenance.ShortCommit(commit))
	}
	return nil
}

// extractTar writes a tar stream under destination, returning how many files it wrote.
func extractTar(stream io.Reader, destination string) (int, error) {
	reader := tar.NewReader(stream)
	written := 0
	for {
		header, nextError := reader.Next()
		if errors.Is(nextError, io.EOF) {
			return written, nil
		}
		if nextError != nil {
			return written, fmt.Errorf("reading the archive: %w", nextError)
		}

		target := filepath.Join(destination, filepath.FromSlash(header.Name))
		if target != destination && !strings.HasPrefix(target, destination+string(filepath.Separator)) {
			return written, fmt.Errorf("archive entry %q would be written outside %s", header.Name, destination)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if createDirectoryError := os.MkdirAll(target, 0o755); createDirectoryError != nil {
				return written, createDirectoryError
			}
		case tar.TypeReg:
			if createDirectoryError := os.MkdirAll(filepath.Dir(target), 0o755); createDirectoryError != nil {
				return written, createDirectoryError
			}
			file, openError := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode)&0o777)
			if openError != nil {
				return written, openError
			}
			if _, copyError := io.Copy(file, reader); copyError != nil {
				// Ignored: the copy failed and its error is the one returned, and the whole extraction is discarded.
				file.Close()
				return written, copyError
			}
			if closeError := file.Close(); closeError != nil {
				return written, closeError
			}
			written++
		case tar.TypeSymlink:
			if createDirectoryError := os.MkdirAll(filepath.Dir(target), 0o755); createDirectoryError != nil {
				return written, createDirectoryError
			}
			if symlinkError := os.Symlink(header.Linkname, target); symlinkError != nil {
				return written, symlinkError
			}
		case tar.TypeXGlobalHeader:
			// git archive opens with a pax header carrying the commit id. It describes the archive and
			// is not a file.
		default:
			return written, fmt.Errorf(
				"archive entry %q has type %q, which the extraction does not handle",
				header.Name,
				header.Typeflag,
			)
		}
	}
}

// askGit runs git in a directory through paths' runner and returns what it printed, for a question whose answer is a
// few lines.
func askGit(paths Paths, directory string, arguments ...string) (string, error) {
	var output bytes.Buffer
	if runError := paths.runner()(directory, &output, arguments...); runError != nil {
		return "", runError
	}
	return output.String(), nil
}

// runGit is the git a Paths runs unless it is given another: git in directory, given environment (Run.Environment,
// nil for the process's own), its standard output written to standardOutput as it prints, and its standard error
// carried into the error when it fails.
func runGit(environment []string, directory string, standardOutput io.Writer, arguments ...string) error {
	var standardError bytes.Buffer
	gitPath, lookGitError := program_path.InEnvironment(environment, "git")
	if lookGitError != nil {
		return fmt.Errorf("git %s: %w", strings.Join(arguments, " "), lookGitError)
	}
	command := exec.Command(gitPath, append([]string{"-C", directory}, arguments...)...)
	command.Env = environment
	command.Stdout = standardOutput
	command.Stderr = &standardError
	if runError := command.Run(); runError != nil {
		return fmt.Errorf(
			"git %s: %w: %s",
			strings.Join(arguments, " "),
			runError,
			strings.TrimSpace(standardError.String()),
		)
	}
	return nil
}

// platformBinaryPrefix is how every hash-named cohere binary for this platform begins.
func platformBinaryPrefix() string {
	return fmt.Sprintf("cohere-%s-%s-", runtime.GOOS, runtime.GOARCH)
}

// committedCompilerUpstream names the vendored compiler's repository, as "owner/name", from the
// snapshot's committed `.gitmodules`, or answers empty when it does not say.
//
// The committed file and not the submodule's `origin`. A remote re-pointed in one checkout is an
// uncommitted change, read from no commit, by the same reasoning that reads the pin from the commit's
// gitlink rather than from the submodule's checkout. A snapshot has no `.git` to ask anyway.
func committedCompilerUpstream(snapshot string) string {
	contents, readError := os.ReadFile(filepath.Join(snapshot, ".gitmodules"))
	if readError != nil {
		return ""
	}
	if upstream := release.CompilerUpstreamFromGitmodules(string(contents)); upstream != "unknown" {
		return upstream
	}
	return ""
}
