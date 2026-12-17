package dispatch

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// The defect these tests exist for: the global cohere was built from the shared working tree, so a
// rule one member had not committed was live in every project's gate. Each test writes a miniature of
// the real layout (a superproject pinning a compiler submodule and holding a rule), with git's answers
// about it replayed, and asserts something about which tree the binary came from, measured by running it.

// The committed fixture's commits, as git named them. Recorded on 2026-11-25 with git 2.54.0 (Apple Git-157) on this
// Mac, isolated from any configuration and with fixed author and committer dates, by making the fixture once with git
// as newCommittedFixture once did: a compiler repository committing tsc/ as "pinned compiler", and a superproject
// cloning it to TypeScript, pinning it there with a gitlink (`update-index --cacheinfo 160000,<pin>,TypeScript`) and
// committing the rest as "first". Each later commit was made from "first" with the one change its name says, and
// `git ls-tree`, `git archive` and `git status --porcelain=v1` were read at each, which is the shape the recorded git
// answers in (recorded_git_test.go); the archives are built again at run time from the same files. The fixture writes
// the compiler at typescript_submodule.Path, where this tree holds it, and answers git at that path under the same
// commit names: no test reads a commit's content from its name, so the names stand for the commits the replay
// describes.
const (
	committedFixturePin   = "a369fa98bf2190724e27af1122896849158bfff6"
	committedFixtureFirst = "0440a34ba13dd99fb9a7b93c26ed7ef97163b37d"
	// committedFixtureRulesTwo is "first" with rules/rules.go saying "two".
	committedFixtureRulesTwo = "a6a46bf1734f1c0ab6236ba2a32efcca1d2df71a"
	// committedFixtureReadme is "first" with a README.md holding "a commit outside the Go sources".
	committedFixtureReadme = "dd66441d2008e468f7db06f21df300af4ebf6614"
	// committedFixtureCompilerMoved is the compiler committed on from the pin, its checker saying "uncommitted".
	committedFixtureCompilerMoved = "87c2a257835e77b151ff456dc3b531397de3e7c1"
)

// statusArguments are what workingTreeModified asks git with no pathspec.
var statusArguments = []string{
	"--no-optional-locks", "status", "--porcelain=v1", "--untracked-files=normal", "--ignore-submodules=all",
}

func TestAnUncommittedEditDoesNotReachTheBuiltBinaryAndCommittingItDoes(test *testing.T) {
	test.Parallel()

	fixture := newCommittedFixture(test)

	first, firstCommit, built, resolveCommittedError := ResolveCommitted(fixture.paths, "./command/cohere")
	if resolveCommittedError != nil {
		test.Fatalf("building from the first commit: %v", resolveCommittedError)
	}
	if !built {
		test.Fatal("an empty cache reported no build, so the binary came from somewhere other than this resolve")
	}
	if firstCommit != fixture.head(test) {
		test.Fatalf("built from %s, HEAD is %s", firstCommit, fixture.head(test))
	}
	if output := run(test, first); output != "rule=one compiler=pinned\n" {
		test.Fatalf("the first build printed %q; the rule or the pinned compiler did not land", output)
	}

	// Two uncommitted edits, one to a rule and one inside the compiler submodule's checkout. Neither
	// may reach the binary, and the second is the subtle one: the pin is read from the commit, not
	// from what the submodule has checked out.
	writeFile(
		test,
		filepath.Join(fixture.superproject, "rules", "rules.go"),
		"package rules\n\nconst Value = \"uncommitted\"\n",
	)
	writeFile(test, filepath.Join(fixture.superproject, filepath.FromSlash(typescript_submodule.Path), "tsc", "checker",
		"checker.go"),
		"package checker\n\nfunc Value() string { return \"uncommitted\" }\n")

	again, _, built, resolveCommittedError := ResolveCommitted(fixture.paths, "./command/cohere")
	if resolveCommittedError != nil {
		test.Fatalf("resolving with uncommitted edits on disk: %v", resolveCommittedError)
	}
	if built || again != first {
		test.Fatalf(
			"uncommitted edits changed the binary (built=%v, %s then %s), which is the defect",
			built,
			first,
			again,
		)
	}
	if output := run(test, again); output != "rule=one compiler=pinned\n" {
		test.Fatalf("with uncommitted edits on disk the binary printed %q", output)
	}

	// Committing a rule edit is what moves the binary. The check above passed on a cache hit, which
	// says nothing about what a fresh build reads, so this build runs with uncommitted edits on disk
	// to both the rule and the compiler, each different from what is committed. It has to print the
	// committed rule and the pinned compiler.
	writeFile(
		test,
		filepath.Join(fixture.superproject, "rules", "rules.go"),
		"package rules\n\nconst Value = \"two\"\n",
	)
	fixture.commit(test, committedFixtureRulesTwo, "rules/rules.go")
	writeFile(
		test,
		filepath.Join(fixture.superproject, "rules", "rules.go"),
		"package rules\n\nconst Value = \"uncommitted\"\n",
	)

	second, secondCommit, built, resolveCommittedError := ResolveCommitted(fixture.paths, "./command/cohere")
	if resolveCommittedError != nil {
		test.Fatalf("building from the second commit: %v", resolveCommittedError)
	}
	if !built || second == first {
		test.Fatalf("a new commit did not produce a new binary (built=%v, %s)", built, second)
	}
	if output := run(test, second); output != "rule=two compiler=pinned\n" {
		test.Fatalf("after committing, the binary printed %q", output)
	}

	// The binary names the commit that reproduces it.
	version := run(test, second, "--version")
	if !strings.Contains(version, "commit:         "+provenance.ShortCommit(secondCommit)) {
		test.Fatalf("--version does not name commit %s:\n%s", provenance.ShortCommit(secondCommit), version)
	}

	// Nothing is left behind but the binaries and the shared compiler.
	snapshots, readSnapshotsError := os.ReadDir(fixture.paths.SnapshotDirectory())
	if readSnapshotsError != nil {
		test.Fatalf("reading the snapshot directory: %v", readSnapshotsError)
	}
	if len(snapshots) != 0 {
		test.Fatalf("%d snapshot(s) left in %s after building", len(snapshots), fixture.paths.SnapshotDirectory())
	}
	compilers, readCompilersError := os.ReadDir(fixture.paths.CompilerDirectory())
	if readCompilersError != nil {
		test.Fatalf("reading the compiler directory: %v", readCompilersError)
	}
	if len(compilers) != 1 {
		test.Fatalf("two commits pinning one compiler left %d compiler extractions, expected 1", len(compilers))
	}
}

func TestCheckCommittedVersionReadsWhatARealBinaryPrints(test *testing.T) {
	test.Parallel()

	// The text comes from packaging itself rather than being typed here, so a change to how the
	// commit line is printed breaks this test instead of every committed build.
	commit := "508863131ed19b76776da9cd08862e4ef39d00b0"
	stamped := provenance.Provenance{
		Version:        "dev",
		SelfCommit:     commit,
		CompilerCommit: "1f70213d4922",
		GoToolchain:    "go1.27.0",
		Platform:       "darwin/arm64",
	}
	clean := stamped.String() + "\n"

	if checkCommittedVersionError := checkCommittedVersion(clean, commit); checkCommittedVersionError != nil {
		test.Fatalf("a correct version was refused: %v", checkCommittedVersionError)
	}

	cases := map[string]string{
		"another commit": strings.Replace(clean, provenance.ShortCommit(commit), "000000000000", 1),
		"a dirty tree": func() string {
			dirty := stamped
			dirty.SourceTreeModified = true
			return dirty.String() + "\n"
		}(),
		"no commit at all": provenance.Provenance{Version: "dev"}.String() + "\n",
	}
	for name, version := range cases {
		if checkCommittedVersionError := checkCommittedVersion(version, commit); checkCommittedVersionError == nil {
			test.Errorf("%s was accepted:\n%s", name, version)
		}
	}
}

func TestFrozenRunsOnlyCohereBinaries(test *testing.T) {
	test.Parallel()

	// Measured on 2026-10-02: the newest file in the real cache was `cohere-swift-current`, and the
	// launcher itself sat there as `cohere-dispatch`, as an older install's still may. Both matched the old
	// `cohere-` prefix.
	cohere := platformBinaryPrefix() + "aaaaaaaaaaaaaaaa"
	// Each of these is stamped newer than the real binary, so it would win if it were a candidate.
	impostors := []string{
		"cohere-swift-current",
		"cohere-swift-darwin-arm64-bbbbbbbbbbbbbbbb",
		"cohere-dispatch",
		platformBinaryPrefix() + "cccccccccccccccc.partial-123",
	}
	binaries := map[string]string{cohere: "binary"}
	for _, name := range impostors {
		binaries[name] = "not cohere"
	}
	paths := newCacheWithBinaries(test, binaries)
	setModificationTimes(test, paths, append([]string{cohere}, impostors...))

	frozen, resolveFrozenError := ResolveFrozen(paths)
	if resolveFrozenError != nil {
		test.Fatalf("resolving frozen: %v", resolveFrozenError)
	}
	if filepath.Base(frozen.Path) != cohere {
		test.Fatalf("--frozen chose %s, which is not a cohere binary", filepath.Base(frozen.Path))
	}
}

// committedFixture is a superproject pinning a compiler submodule, laid out as the real one is.
type committedFixture struct {
	superproject string
	paths        Paths
	// replay is git's recorded answers about the superproject and its compiler, which paths runs as its git.
	replay *gitReplay
}

// newCommittedFixture writes the superproject and its compiler as git left them, the working trees and the `.git`
// files readHead reads, with a replay of what git printed about each (recorded_git_test.go) as the git its paths run,
// and the compiler commit git recorded as the pin its paths read. A test that resolves through it starts no git.
//
// It compiles a real binary in most of its tests, so it is skipped under -short.
func newCommittedFixture(test *testing.T) committedFixture {
	test.Helper()
	if testing.Short() {
		test.Skip("builds a binary from a committed snapshot")
	}

	superproject := filepath.Join(test.TempDir(), "cohere")
	compilerFiles := map[string]string{
		"tsc/go.mod":             "module example.com/tsc\n\ngo 1.27\n",
		"tsc/checker/checker.go": "package checker\n\nfunc Value() string { return \"pinned\" }\n",
	}
	superprojectFiles := map[string]string{
		"go.mod":         "module github.com/system-inc/cohere\n\ngo 1.27\n",
		"go.work":        "go 1.27\n\nuse (\n\t.\n\t./" + typescript_submodule.Path + "/tsc\n)\n",
		"rules/rules.go": "package rules\n\nconst Value = \"one\"\n",
		"internal/release/provenance/stamp.go": "package provenance\n\n" +
			"var (\n\tselfCommit         string\n\tcompilerCommit     string\n\tsourceTreeModified string\n)\n\n" +
			"func SelfCommit() string { return selfCommit }\n\n" +
			"func SourceTreeModified() bool { return sourceTreeModified == \"true\" }\n",
		"command/cohere/main.go": `package main

import (
	"fmt"
	"os"

	"example.com/tsc/checker"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/rules"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("cohere dev")
		if commit := provenance.SelfCommit(); len(commit) >= 12 {
			fmt.Println("  commit:         " + commit[:12])
		}
		if provenance.SourceTreeModified() {
			fmt.Println("  source:         built from a tree with uncommitted changes")
		}
		return
	}
	fmt.Printf("rule=%s compiler=%s\n", rules.Value, checker.Value())
}
`,
	}
	for path, contents := range superprojectFiles {
		writeFile(test, filepath.Join(superproject, filepath.FromSlash(path)), contents)
	}
	for path, contents := range compilerFiles {
		writeFile(test, filepath.Join(superproject, filepath.FromSlash(typescript_submodule.Path),
			filepath.FromSlash(path)), contents)
	}

	writeFile(test, filepath.Join(superproject, ".git", "config"), "[core]\n\trepositoryformatversion = 0\n"+
		"\tfilemode = true\n\tbare = false\n\tlogallrefupdates = true\n\tignorecase = true\n\tprecomposeunicode = true\n")
	writeFile(test, filepath.Join(superproject, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(test, filepath.Join(superproject, ".git", "refs", "heads", "main"), committedFixtureFirst+"\n")
	// The compiler is a clone, so its branch is a loose ref beside the packed one the clone wrote for its origin.
	compiler := filepath.Join(superproject, filepath.FromSlash(typescript_submodule.Path))
	writeFile(test, filepath.Join(compiler, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(test, filepath.Join(compiler, ".git", "refs", "heads", "main"), committedFixturePin+"\n")
	writeFile(test, filepath.Join(compiler, ".git", "packed-refs"),
		"# pack-refs with: peeled fully-peeled sorted \n"+committedFixturePin+" refs/remotes/origin/main\n")

	// Every question the launcher asks of git about the fixture, and what git printed. The pin's reader is asked
	// in process, and `ls-tree` is what it asks git in a launched child: first whether the commit holds a
	// `.gitmodules` naming where its compiler is, which none here does, so it is read at typescript_submodule.Path,
	// then the gitlink.
	replay := newGitReplay(test, map[string]string{superproject: "{superproject}", compiler: "{compiler}"})
	// The archives are built from the files above, as each commit holds them, with the submodule an empty directory.
	rulesTwoFiles := maps.Clone(superprojectFiles)
	rulesTwoFiles["rules/rules.go"] = "package rules\n\nconst Value = \"two\"\n"
	for commit, files := range map[string]map[string]string{
		committedFixtureFirst:    superprojectFiles,
		committedFixtureRulesTwo: rulesTwoFiles,
	} {
		archive := inventedTree{files: files, gitlinks: []string{typescript_submodule.Path}}.archive(test, commit)
		replay.answer("{superproject}", archive, "archive", "--format=tar", commit)
	}
	for _, commit := range []string{committedFixtureFirst, committedFixtureRulesTwo, committedFixtureReadme} {
		replay.answer("{superproject}", nil, "ls-tree", commit, "--", ".gitmodules")
		replay.answer("{superproject}",
			[]byte("160000 commit "+committedFixturePin+"\t"+typescript_submodule.Path+"\n"), "ls-tree", commit,
			typescript_submodule.Path)
	}
	replay.answer("{compiler}", inventedTree{files: compilerFiles}.archive(test, committedFixturePin),
		"archive", "--format=tar", committedFixturePin, "tsc")
	replay.answer("{superproject}", []byte(committedFixturePin+"\n"), "rev-parse", "HEAD:"+typescript_submodule.Path)
	replay.answer("{superproject}", nil, statusArguments...)
	replay.answer("{compiler}", nil, statusArguments...)
	pinned := func(moduleDirectory string, commit string) (string, error) {
		if moduleDirectory != superproject || !slices.Contains(
			[]string{committedFixtureFirst, committedFixtureRulesTwo, committedFixtureReadme}, commit) {
			return "", fmt.Errorf("no pin is recorded for commit %s of %s", commit, moduleDirectory)
		}
		return committedFixturePin, nil
	}

	// The builds use the toolchain's own Go cache, as the launcher's do, so the fixture does not compile
	// the standard library cold for every test.
	cache := filepath.Join(filepath.Dir(superproject), "cache")
	if createDirectoryError := os.MkdirAll(cache, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}

	return committedFixture{
		superproject: superproject,
		paths: Paths{
			ModuleDirectory: superproject,
			CacheDirectory:  cache,
			// Without the caller's `GOFLAGS`, since a machine that sets none runs the launcher as well as one
			// whose `-buildvcs=false` would hide a go command that asks git about this hand-recorded `.git` (#t5k2dhy).
			environment:          release.WithoutVariable(os.Environ(), "GOFLAGS"),
			git:                  replay.run,
			pinnedCompilerCommit: pinned,
		},
		replay: replay,
	}
}

// head is the commit the superproject's branch names.
func (fixture committedFixture) head(test *testing.T) string {
	test.Helper()
	return strings.TrimSpace(readFile(test, filepath.Join(fixture.superproject, ".git", "refs", "heads", "main")))
}

// commit moves the branch to commit, the name git gave path's change, as the working tree holds it, when the fixture
// was recorded; git's answers about that commit are already replayed.
func (fixture committedFixture) commit(test *testing.T, commit string, path string) {
	test.Helper()
	if _, statError := os.Stat(filepath.Join(fixture.superproject, filepath.FromSlash(path))); statError != nil {
		test.Fatalf("committing %s: %v", path, statError)
	}
	writeFile(test, filepath.Join(fixture.superproject, ".git", "refs", "heads", "main"), commit+"\n")
}

// state is what `git status` prints of the repository the placeholder names, "{superproject}" or "{compiler}", from
// now on: git's own words for the tree as the test leaves it.
func (fixture committedFixture) state(placeholder string, status string) {
	fixture.replay.answer(placeholder, []byte(status), statusArguments...)
}

// gitCommand runs git isolated from the machine's configuration, so a signing key or a hook in
// someone's global config cannot change what the fixture commits.
func gitCommand(test *testing.T, directory string, arguments ...string) string {
	test.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=fixture", "-c", "user.email=fixture@example.com",
		"-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, arguments...)...)
	command.Dir = directory
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	output, outputError := command.CombinedOutput()
	if outputError != nil {
		test.Fatalf("git %s in %s: %v\n%s", strings.Join(arguments, " "), directory, outputError, output)
	}
	return string(output)
}

func run(test *testing.T, binary string, arguments ...string) string {
	test.Helper()
	output, outputError := exec.Command(binary, arguments...).CombinedOutput()
	if outputError != nil {
		test.Fatalf("running %s: %v\n%s", binary, outputError, output)
	}
	return string(output)
}

// A launcher build compiles through the Go cache the caller's own `go` commands use, the one cache on the
// machine, and keeps none of its own (#3kr3x59). The caller's cache here is the test's, empty before the
// build, so its filling is the build's.
//
// Not parallel: it points `GOCACHE` at its own directory with test.Setenv, which a parallel test may not call.
func TestALaunchedBuildUsesTheCallersGoCache(test *testing.T) {
	// Set before the fixture, which takes its environment from the process as it is when it's made.
	shared := test.TempDir()
	own_go_cache.Set(test, shared)
	fixture := newCommittedFixture(test)
	if _, _, built, resolveCommittedError := ResolveCommitted(
		fixture.paths,
		"./command/cohere",
	); resolveCommittedError != nil || !built {
		test.Fatalf("building: built=%v, %v", built, resolveCommittedError)
	}
	entries, readDirectoryError := os.ReadDir(shared)
	if readDirectoryError != nil || len(entries) < 2 {
		test.Fatalf(
			"the caller's Go cache holds %d entries after a build, so the build compiled somewhere else: %v",
			len(entries),
			readDirectoryError,
		)
	}
	if _, statError := os.Stat(filepath.Join(fixture.paths.CacheDirectory, "gocache")); !os.IsNotExist(statError) {
		test.Fatalf("the launcher made a Go cache of its own: %v", statError)
	}
}

// An archive's files come out of the extraction with the modes git archived them at, an executable runnable and the
// rest not, its submodule an empty directory, and its global header no file at all. The archive is invented, in the
// shape git prints (inventedTree.archive).
func TestAnArchiveIsExtractedWithEachFilesMode(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("Windows keeps no executable bit")
	}

	files := map[string]string{
		"go.mod":      "module example.com/archived\n\ngo 1.27\n",
		"tools/stamp": "#!/bin/sh\necho stamped\n",
	}
	repository := test.TempDir()
	replay := newGitReplay(test, map[string]string{repository: "{repository}"})
	replay.answer(
		"{repository}",
		inventedTree{files: files, executables: []string{"tools/stamp"}, gitlinks: []string{"TypeScript"}}.archive(
			test,
			committedFixtureFirst,
		),
		"archive", "--format=tar", committedFixtureFirst,
	)
	destination := test.TempDir()
	if extractGitArchiveError := extractGitArchive(
		Paths{ModuleDirectory: repository, git: replay.run},
		repository,
		committedFixtureFirst,
		"",
		destination,
	); extractGitArchiveError != nil {
		test.Fatalf("extracting: %v", extractGitArchiveError)
	}

	for path, executable := range map[string]bool{"go.mod": false, "tools/stamp": true} {
		target := filepath.Join(destination, filepath.FromSlash(path))
		information, statError := os.Stat(target)
		if statError != nil {
			test.Fatal(statError)
		}
		if runnable := information.Mode().Perm()&0o100 != 0; runnable != executable {
			test.Errorf("%s came out at mode %v, which is runnable %v, and git archived it runnable %v",
				path, information.Mode().Perm(), runnable, executable)
		}
		if contents := readFile(test, target); contents != files[path] {
			test.Errorf("%s came out holding %q", path, contents)
		}
	}
	if entries, readDirectoryError := os.ReadDir(filepath.Join(destination, "TypeScript")); readDirectoryError != nil ||
		len(entries) != 0 {
		test.Errorf("the submodule came out as %d entries, not an empty directory: %v",
			len(entries), readDirectoryError)
	}
	if _, statError := os.Lstat(filepath.Join(destination, "pax_global_header")); !os.IsNotExist(statError) {
		test.Errorf("the archive's global header came out as a file: %v", statError)
	}
}
