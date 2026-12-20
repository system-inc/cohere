//go:build unix

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/needs"
)

// movedTypeScriptPath is where a commit after the compiler's moves holds it, as this tree does, beside the TypeScript
// of commits before them: a merge main's code judges may hold either, which is why the integrate job reads the path
// from the commit's own .gitmodules and hands it to the scripts.
const movedTypeScriptPath = "libraries/typescript_go"

// typeScriptGitmodules is a .gitmodules holding the compiler at path.
func typeScriptGitmodules(path string) string {
	return "[submodule \"TypeScript\"]\n\tpath = " + path + "\n\turl = https://github.com/system-inc/TypeScript.git\n" +
		"\tbranch = adamic\n"
}

// A merge whose .gitmodules holds the compiler at libraries/typescript_go has it copied there, never at TypeScript: the
// first job copies it afresh from the TypeScript the runner copied into the job's own tree, found where that tree's own
// .gitmodules file holds it, so the house's mirror is never borrowed, and keeps it there; the next job moves the kept
// files onto the next merge with the compiler's nested beneath libraries, left as they were kept, but for a .git the
// last job planted in TypeScript's tracked library, which TypeScript's proof removes and the account names (#4ve2x0b),
// while TypeScript's own .git, the gitlink's in cohere's checkout, stays for its settle.
func TestAnIntegrateJobCopiesTheCompilerWhereTheMergeHoldsIt(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	if makeError := os.MkdirAll(
		filepath.Join(fixture.macMirrors, "TypeScript.git", "objects"),
		0o755,
	); makeError != nil {
		test.Fatal(makeError)
	}
	source := filepath.Join(test.TempDir(), "TypeScript")
	writeFixtureFile(test, filepath.Join(source, "README.md"), "main's TypeScript\n")
	writeFixtureFile(test, filepath.Join(source, "library", "index.ts"), "export {}\n")
	fixture.git(filepath.Dir(source), "init", "-q", "-b", "main", source)
	fixture.git(source, "add", ".")
	fixture.git(source, "commit", "-q", "-m", "main's TypeScript")
	pin := fixture.git(source, "rev-parse", "HEAD")
	// The runner's own tree, at main, holds its .gitmodules and its TypeScript where main holds it.
	writeFixtureFile(test, filepath.Join(fixture.job, ".gitmodules"), typeScriptGitmodules(movedTypeScriptPath))
	fixture.git(source, "worktree", "add", "-q", "--detach",
		filepath.Join(fixture.job, filepath.FromSlash(movedTypeScriptPath)), pin)
	writeFixtureFile(test, filepath.Join(fixture.repository, ".gitmodules"),
		typeScriptGitmodules(movedTypeScriptPath))
	fixture.git(fixture.repository, "add", ".gitmodules")
	fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo", "160000,"+pin+","+movedTypeScriptPath)
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at libraries/typescript_go"))
	fixture.git(fixture.worktree("a"), "rebase", "-q", "main")

	first := fixture.merged()
	ran := fixture.integrateJob(first, fixture.keptSettings...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	// The job's end kept the tree it copied, its checkouts' .git removed.
	kept := filepath.Join(fixture.keptTree(), filepath.FromSlash(movedTypeScriptPath))
	checkTreeIsCommit(test, fixture.environment, kept, source, pin)
	if _, statError := os.Lstat(filepath.Join(fixture.keptTree(), "TypeScript")); !os.IsNotExist(statError) {
		test.Errorf("the copied tree holds a TypeScript where the merge holds none: %v", statError)
	}
	alternates := string(readMaybeMissing(test, filepath.Join(fixture.home, integrateJobScratch, "mirrors",
		"TypeScript.git", "objects", "info", "alternates")))
	if strings.Contains(alternates, fixture.macMirrors) {
		test.Errorf("the job's TypeScript.git borrows the house's though its own was copied:\n%s", alternates)
	}
	// As Shackler's runner wipes the job's home but its caches, so only the kept tree outlives the job.
	if removeError := os.RemoveAll(filepath.Join(fixture.home, "scratch")); removeError != nil {
		test.Fatal(removeError)
	}
	// Waits as keptJob does, so the next job's copy can prove the files this one stamped: a file changed within
	// keptRecentChange of the copy's read is unproven and written again, so a next job started inside that second, as a
	// fast box starts it, would write index.ts again.
	time.Sleep(time.Until(keptTreeSettled(test, fixture.keptTree())))

	index := statusOf(test, filepath.Join(kept, "library", "index.ts"))
	planted := filepath.Join(kept, "library", ".git")
	writeFixtureFile(test, planted, "gitdir: "+filepath.Join(test.TempDir(), "planted.git")+"\n")
	next := fixture.nextMerge()
	ran = fixture.keptJob(next, nil)
	if want := "updated from the last job's copy, its TypeScript's files moved onto its pin " + shortCommit(pin) +
		", 1 planted .git removed: " + movedTypeScriptPath + "/library/.git"; !strings.Contains(ran.errors, want) {
		test.Fatalf(
			"the second job didn't move the tree with its TypeScript at libraries/typescript_go, %q unsaid:\n%s",
			want,
			ran.errors,
		)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
	checkTreeIsCommit(test, fixture.environment, kept, source, pin)
	if _, statError := os.Lstat(planted); !os.IsNotExist(statError) {
		test.Errorf("the .git planted in TypeScript's library is still there: %v", statError)
	}
	if after := statusOf(test, filepath.Join(kept, "library", "index.ts")); after != index {
		test.Errorf("TypeScript's library/index.ts was written or stamped again at the pin it was kept at: %+v, then "+
			"%+v", index, after)
	}
}

// fixtureGit runs git in directory with environment, handed input on its standard input, and returns what it printed,
// trimmed, failing the test when git fails.
func fixtureGit(test *testing.T, environment []string, directory string, input string, arguments ...string) string {
	test.Helper()
	command := exec.Command("git", arguments...)
	command.Dir, command.Env, command.Stdin = directory, environment, strings.NewReader(input)
	output, gitError := command.Output()
	if gitError != nil {
		var exited *exec.ExitError
		if errors.As(gitError, &exited) {
			test.Fatalf("git %v in %s: %v\n%s", arguments, directory, gitError, exited.Stderr)
		}
		test.Fatalf("git %v in %s: %v", arguments, directory, gitError)
	}
	return strings.TrimSpace(string(output))
}

// caseInsensitive reports whether the volume holding directory finds `casetest` where `CaseTest` was made, as Apple's
// file system and HFS+ do by default.
func caseInsensitive(test *testing.T, directory string) bool {
	test.Helper()
	if makeError := os.Mkdir(filepath.Join(directory, "CaseTest"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, statError := os.Stat(filepath.Join(directory, "casetest"))
	return statError == nil
}

// outsideSentinels makes a directory outside every tree a test copies, holding X/sentinel and X/.git/sentinel, files a
// copy that followed a link out of its tree would write, move or remove, and returns the directory.
func outsideSentinels(test *testing.T) string {
	test.Helper()
	outside := filepath.Join(test.TempDir(), "outside")
	for _, sentinel := range []string{filepath.Join("X", "sentinel"), filepath.Join("X", ".git", "sentinel")} {
		writeFixtureFile(test, filepath.Join(outside, sentinel), "outside every tree\n")
	}
	return outside
}

// checkSentinels fails the test for each of outside's sentinels that is gone or changed.
func checkSentinels(test *testing.T, outside string) {
	test.Helper()
	for _, sentinel := range []string{filepath.Join("X", "sentinel"), filepath.Join("X", ".git", "sentinel")} {
		if contents, readError := os.ReadFile(filepath.Join(outside, sentinel)); readError != nil ||
			string(contents) != "outside every tree\n" {
			test.Errorf("%s outside the tree is gone or changed (%q, %v)", sentinel, contents, readError)
		}
	}
}

// mergeWith makes the merge Loom makes of worktree a's head onto main with entries, each a line git mktree reads,
// added to its tree's root, puts it in the history, and returns it.
func (fixture *integrateJobFixture) mergeWith(entries ...string) string {
	fixture.test.Helper()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	merged := strings.Fields(fixture.git(fixture.repository, "merge-tree", "--write-tree", "main", candidate))[0]
	listing := fixture.git(fixture.repository, "ls-tree", merged)
	tree := fixtureGit(fixture.test, fixture.environment, fixture.repository,
		strings.Join(append([]string{listing}, entries...), "\n")+"\n", "mktree")
	merge := fixture.git(fixture.repository, "commit-tree", tree, "-p", "main", "-p", candidate, "-m",
		"Merge a onto main")
	fixture.historyHolds(merge)
	return merge
}

// blobEntry is the line git mktree reads for a blob of contents at name, of mode, written into the fixture's
// repository.
func (fixture *integrateJobFixture) blobEntry(mode string, name string, contents string) string {
	fixture.test.Helper()
	blob := fixtureGit(fixture.test, fixture.environment, fixture.repository, contents, "hash-object", "-w", "--stdin")
	return mode + " blob " + blob + "\t" + name
}

// A merge on a case-insensitive volume whose gitlink at `EVIL/X` is beside a link `evil` to a directory outside the
// tree is refused in the copy, before anything is copied: git writes the link, so every act at `EVIL/X` would land
// outside, at the X holding a sentinel and a .git with one. The refusal names the collision, read from the merge's
// tree, and both sentinels outlive the job.
func TestAnIntegrateJobRefusesACompilerPathACaseCollisionTakesOutside(test *testing.T) {
	test.Parallel()
	if !caseInsensitive(test, test.TempDir()) {
		test.Skip("TestAnIntegrateJobRefusesACompilerPathACaseCollisionTakesOutside needs a case-insensitive " +
			"volume, where a link evil stands where EVIL/X would")
	}
	fixture := newKeptTreeFixture(test)
	outside := outsideSentinels(test)
	compiler := fixtureGit(test, fixture.environment, fixture.repository,
		"160000 commit "+strings.Repeat("a", 40)+"\tX\n", "mktree")
	merge := fixture.mergeWith(fixture.blobEntry("100644", ".gitmodules", typeScriptGitmodules("EVIL/X")),
		"040000 tree "+compiler+"\tEVIL", fixture.blobEntry("120000", "evil", outside))
	ran := fixture.integrateJob(merge, fixture.keptSettings...)
	if ran.exit == 0 || !fixture.stepFailed(ran, "Copy") ||
		!strings.Contains(ran.errors, "one place on a case-insensitive volume") {
		test.Errorf("the job didn't refuse the merge in its copy for the case collision (exit %d):\n%s", ran.exit,
			ran.errors)
	}
	checkSentinels(test, outside)
}

// A .gitmodules whose note continues, by a trailing backslash, onto the line naming the compiler's path names no path
// to git, so neither the preflight's check of the gitlinks nor the copy ever reads `evil/X`, and a link `evil` to a
// directory outside the tree takes nothing out of it: the copy refuses, in git's reading, before anything is copied,
// and the sentinel in the outside X's .git outlives the job.
func TestAnIntegrateJobReadsTheGitmodulesAsGitReadsIt(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	outside := outsideSentinels(test)
	hidden := "[submodule \"TypeScript\"]\n\turl = https://github.com/system-inc/TypeScript.git\n" +
		"\tnote = hidden\\\n\tpath = evil/X\n"
	merge := fixture.mergeWith(fixture.blobEntry("100644", ".gitmodules", hidden),
		fixture.blobEntry("120000", "evil", outside))
	ran := fixture.integrateJob(merge, fixture.keptSettings...)
	if ran.exit == 0 || !fixture.stepFailed(ran, "Copy") ||
		!strings.Contains(ran.errors, "with no path") {
		test.Errorf("the job didn't refuse the merge in its copy for the path git doesn't see (exit %d):\n%s",
			ran.exit, ran.errors)
	}
	checkSentinels(test, outside)
}

// compilerPin, the integrate job's and the measurement's check before anything is copied, reads the pin at a gitlink
// and refuses a .gitmodules naming the compiler where the tree holds a link on the way, or nothing at all: with no
// gitlink nothing would be copied there, and the job's end would still act at the path.
func TestCompilerPinRefusesAPathNamingNoGitlink(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	pin := strings.Repeat("a", 40)
	blob := func(contents string) string {
		return fixtureGit(test, fixture.environment, fixture.repository, contents, "hash-object", "-w", "--stdin")
	}
	commit := func(entries ...string) string {
		tree := fixtureGit(test, fixture.environment, fixture.repository, strings.Join(entries, "\n")+"\n", "mktree")
		return fixture.git(fixture.repository, "commit-tree", tree, "-m", "a tree")
	}
	compiler := fixtureGit(test, fixture.environment, fixture.repository, "160000 commit "+pin+"\tX\n", "mktree")
	named := "100644 blob " + blob(typeScriptGitmodules("evil/X")) + "\t.gitmodules"
	for _, row := range []struct {
		name    string
		commit  string
		want    string
		refusal string
	}{
		{"a gitlink beneath a directory", commit(named, "040000 tree "+compiler+"\tevil"), pin, ""},
		{"a link on the way", commit(named, "120000 blob "+blob("/outside")+"\tevil"), "", "is no directory"},
		{"nothing at the path", commit(named), "", "holds no gitlink"},
		{"nothing at the path and no .gitmodules", commit("100644 blob " + blob("text") + "\tREADME"), "", ""},
	} {
		got, pinError := compilerPin(fixture.repository, row.commit, "evil/X")
		switch {
		case row.refusal == "" && (pinError != nil || got != row.want):
			test.Errorf("%s: read %q, %v; want %q", row.name, got, pinError, row.want)
		case row.refusal != "" && (pinError == nil || !strings.Contains(pinError.Error(), row.refusal)):
			test.Errorf("%s: read %q, %v; want a refusal saying %q", row.name, got, pinError, row.refusal)
		}
	}
}

// The gate's script tests only a tree the integrate job copied, and reads the merge's compiler at the path the job
// hands it: here libraries/typescript_go, at the pin or refused naming the pin it holds. Handed no copied tree it
// refuses, since the checkout it once made of its own acted at a path the commit named.
func TestTheGatesScriptReadsTheCompilerWhereTheJobCopiedIt(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's script is a bash script")
	directory := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	copied := filepath.Join(directory, "copied")
	writeFixtureFile(test, filepath.Join(copied, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	fixtureGit(test, environment, directory, "", "init", "-q", "-b", "main", copied)
	fixtureGit(test, environment, copied, "", "add", ".")
	fixtureGit(test, environment, copied, "", "commit", "-q", "-m", "main")
	commit := fixtureGit(test, environment, copied, "", "rev-parse", "HEAD")
	typeScript := filepath.Join(copied, filepath.FromSlash(movedTypeScriptPath))
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	fixtureGit(test, environment, copied, "", "init", "-q", "-b", "main", typeScript)
	fixtureGit(test, environment, typeScript, "", "add", ".")
	fixtureGit(test, environment, typeScript, "", "commit", "-q", "-m", "TypeScript")
	pin := fixtureGit(test, environment, typeScript, "", "rev-parse", "HEAD")
	noGo := filepath.Join(directory, "no-go")
	script, scriptError := replacedOnce(macBoxScript, integrateJobLine, integrateJobSetting)
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1)
	withCopied, scriptError := replacedOnce(script, macBoxCopiedTreeLine, "copiedTree="+shellQuoted(copied))
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	for _, row := range []struct {
		name, script, pin, want string
	}{
		{"at the pin", withCopied, pin, "there is no go at " + noGo},
		{"at another pin", withCopied, strings.Repeat("b", 40), "the copied tree's TypeScript holds " + pin + ", not " +
			strings.Repeat("b", 40)},
		{"with no copied tree", script, pin, "no copied tree to test"},
	} {
		bash := exec.Command("bash", "-s", "--", commit, row.pin, "", movedTypeScriptPath, "./...")
		bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(row.script)
		// Clipped, so each row appends into an array of its own rather than the spare capacity environment has.
		bash.Env = append(slices.Clip(environment), "HOME="+test.TempDir())
		output, bashError := bash.CombinedOutput()
		if bashError == nil || !strings.Contains(string(output), sharedBoxRefusedMarker+row.want) {
			test.Errorf("%s: the script didn't say %q (%v):\n%s", row.name, row.want, bashError, output)
		}
	}
}

// The measurement's copy, performanceScript run for real with bash, acts only inside the tree it copies. A root copied
// with its compiler at lib/ts and then at a commit holding it at TypeScript, whose lib is a link to a directory
// outside, is removed whole and cloned afresh, never moved from lib/ts; a commit naming its compiler beneath a link
// with no gitlink there is refused; and on a case-insensitive volume a gitlink at `LIB/ts` beside a link lib is refused
// at the disk, where its place resolves outside the tree. The sentinels outside outlive every run, and each run that
// copies reaches the toolchain check, which here finds no go.
func TestTheMeasurementsCopyActsOnlyInsideItsTree(test *testing.T) {
	test.Parallel()
	needs.Platform(test, "darwin", "the measurement's script reads the clock through macOS's /usr/bin/perl")
	directory := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	git := func(where string, input string, arguments ...string) string {
		test.Helper()
		return fixtureGit(test, environment, where, input, arguments...)
	}
	outside := outsideSentinels(test)
	writeFixtureFile(test, filepath.Join(outside, "ts", ".git", "sentinel"), "outside every tree\n")
	typeScript := filepath.Join(directory, "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	git(directory, "", "init", "-q", "-b", "main", typeScript)
	git(typeScript, "", "add", ".")
	git(typeScript, "", "commit", "-q", "-m", "TypeScript")
	pin := git(typeScript, "", "rev-parse", "HEAD")
	source := filepath.Join(directory, "cohere")
	git(directory, "", "init", "-q", "--bare", source)
	link := git(source, outside, "hash-object", "-w", "--stdin")
	module := git(source, "module example.com/module\n\ngo 1.27\n", "hash-object", "-w", "--stdin")
	commit := func(entries ...string) string {
		tree := git(source, strings.Join(append([]string{"100644 blob " + module + "\tgo.mod"}, entries...),
			"\n")+"\n", "mktree")
		return git(source, "", "commit-tree", tree, "-m", "a tree")
	}
	nested := git(source, "160000 commit "+pin+"\tts\n", "mktree")
	atLib := commit("040000 tree " + nested + "\tlib")
	atTypeScript := commit("160000 commit "+pin+"\tTypeScript", "120000 blob "+link+"\tlib")
	beneathLink := commit("120000 blob " + link + "\tlibraries")
	caseForm := commit("040000 tree "+nested+"\tLIB", "120000 blob "+link+"\tlib")
	mirrors := filepath.Join(directory, "mirrors")
	git(directory, "", "init", "-q", "--bare", filepath.Join(mirrors, "TypeScript.git"))
	git(typeScript, "", "push", "-q", filepath.Join(mirrors, "TypeScript.git"), "HEAD:refs/heads/main")
	git(directory, "", "clone", "-q", "--bare", source, filepath.Join(mirrors, "cohere.git"))
	for index, held := range []string{atLib, atTypeScript, beneathLink, caseForm} {
		git(source, "", "push", "-q", filepath.Join(mirrors, "cohere.git"), held+":refs/heads/held-"+fmt.Sprint(index))
	}
	noGo := filepath.Join(directory, "no-go")
	script := strings.Replace(performanceScript(measuredReference(test).Tag), macBoxMirrorLine,
		"mirrors="+shellQuoted(mirrors)+"; tries=1; pause=0", 1)
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1)
	home := filepath.Join(directory, "home")
	root := filepath.Join(home, strings.TrimPrefix(performanceScratch, "~/"), "root")
	// run copies commit with its compiler at typeScript, the reference's place taken by atLib at lib/ts, and returns
	// what the script said: every run here ends refused, at the toolchain or before it, so its words are what the test
	// holds.
	run := func(commit string, typeScript string) string {
		test.Helper()
		bash := exec.Command("bash", "-s", "--", commit, atLib, "1", "1", "1", "1", typeScript, "lib/ts")
		bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(script)
		bash.Env = append(slices.Clip(environment), "HOME="+home)
		// Ignored: every run here is refused, and the words it said are what the test holds.
		output, _ := bash.CombinedOutput()
		return string(output)
	}
	reached := performanceRefusedMarker + "there is no go at " + noGo
	if output := run(atLib, "lib/ts"); !strings.Contains(output, reached) {
		test.Fatalf("the root wasn't copied with its compiler at lib/ts:\n%s", output)
	}
	if at := git(filepath.Join(root, "lib", "ts"), "", "rev-parse", "HEAD"); at != pin {
		test.Errorf("the root's compiler at lib/ts is at %s, want the pin %s", at, pin)
	}
	writeFixtureFile(test, filepath.Join(root, ".git", "planted"), "the clone the last copy made\n")
	if output := run(atTypeScript, "TypeScript"); !strings.Contains(output, reached) {
		test.Fatalf("the root wasn't copied with its compiler at TypeScript:\n%s", output)
	}
	if at := git(filepath.Join(root, "TypeScript"), "", "rev-parse", "HEAD"); at != pin {
		test.Errorf("the root's compiler at TypeScript is at %s, want the pin %s", at, pin)
	}
	if _, statError := os.Stat(filepath.Join(root, ".git", "planted")); !os.IsNotExist(statError) {
		test.Errorf("the root copied last with its compiler at lib/ts wasn't cloned afresh: %v", statError)
	}
	if output := run(beneathLink, "libraries/X"); !strings.Contains(output,
		performanceRefusedMarker+beneathLink+" holds no gitlink at libraries/X") {
		test.Errorf("the copy of a compiler beneath a link with no gitlink wasn't refused:\n%s", output)
	}
	// On a case-insensitive volume git writes the link lib where the gitlink `LIB/ts` would be, so the copy's place
	// resolves to the outside ts, whose .git holds a sentinel, and the copy refuses before it acts there.
	if caseInsensitive(test, test.TempDir()) {
		if output := run(caseForm, "LIB/ts"); !strings.Contains(output,
			performanceRefusedMarker+caseForm+"'s TypeScript at LIB/ts resolves outside") {
			test.Errorf("the copy of a compiler a case collision takes outside wasn't refused:\n%s", output)
		}
	}
	checkSentinels(test, outside)
	if _, statError := os.Stat(filepath.Join(outside, "ts", ".git", "sentinel")); statError != nil {
		test.Errorf("the outside ts/.git/sentinel is gone: %v", statError)
	}
}

// foldsLigatures reports whether the volume holding directory finds `fix` where `ﬁx` (U+FB01) was made, as Apple's file
// system does.
func foldsLigatures(test *testing.T, directory string) bool {
	test.Helper()
	if makeError := os.Mkdir(filepath.Join(directory, "ﬁx"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, statError := os.Stat(filepath.Join(directory, "fix"))
	return statError == nil
}

// A kept tree copied with its compiler at fix/X, and a next merge that adds a link `ﬁx` (U+FB01) to a directory
// outside, which Apple's file system takes for fix: the merge is refused in the copy, before anything is copied, since
// the link's name isn't plain ASCII, and the TypeScript worktree outside, at the pin with an untracked file the job's
// clean would take, stays as it was.
func TestAnIntegrateJobRefusesALigatureBesideTheKeptCompilersPath(test *testing.T) {
	test.Parallel()
	if !foldsLigatures(test, test.TempDir()) {
		test.Skip("TestAnIntegrateJobRefusesALigatureBesideTheKeptCompilersPath needs a volume that folds a " +
			"ligature onto its letters, as APFS does")
	}
	fixture := newKeptTreeFixture(test)
	source := filepath.Join(test.TempDir(), "TypeScript")
	writeFixtureFile(test, filepath.Join(source, "README.md"), "main's TypeScript\n")
	fixture.git(filepath.Dir(source), "init", "-q", "-b", "main", source)
	fixture.git(source, "add", ".")
	fixture.git(source, "commit", "-q", "-m", "main's TypeScript")
	pin := fixture.git(source, "rev-parse", "HEAD")
	writeFixtureFile(test, filepath.Join(fixture.job, ".gitmodules"), typeScriptGitmodules("fix/X"))
	fixture.git(source, "worktree", "add", "-q", "--detach", filepath.Join(fixture.job, "fix", "X"), pin)
	writeFixtureFile(test, filepath.Join(fixture.repository, ".gitmodules"), typeScriptGitmodules("fix/X"))
	fixture.git(fixture.repository, "add", ".gitmodules")
	fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo", "160000,"+pin+",fix/X")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at fix/X"))
	fixture.git(fixture.worktree("a"), "rebase", "-q", "main")
	fixture.keptJob(fixture.merged(), nil)
	// Outside the tree, a TypeScript worktree at the pin holding an untracked file: what a settle that followed the
	// link would check out and clean.
	outside := filepath.Join(test.TempDir(), "outside")
	fixture.git(source, "worktree", "add", "-q", "--detach", filepath.Join(outside, "X"), pin)
	sentinel := filepath.Join(outside, "X", "sentinel")
	writeFixtureFile(test, sentinel, "outside every tree\n")

	next := fixture.mergeWith(fixture.blobEntry("120000", "ﬁx", outside))
	ran := fixture.integrateJob(next, fixture.keptSettings...)
	if ran.exit == 0 || !fixture.stepFailed(ran, "Copy") ||
		!strings.Contains(ran.errors, "isn't plain ASCII") {
		test.Errorf("the job didn't refuse the merge in its copy for the ligature beside fix (exit %d):\n%s", ran.exit,
			ran.errors)
	}
	if contents, readError := os.ReadFile(sentinel); readError != nil || string(contents) != "outside every tree\n" {
		test.Errorf("the untracked file in the TypeScript worktree outside is gone or changed (%q, %v)", contents,
			readError)
	}
}

// TypeScript's settle, its proof, its index written, its checkout and its clean, starts only once cohere's whole
// settle has ended and the place and the pin are proven the merge's; each way they can fail to be is a doubt, and
// TypeScript's settle never starts. Cohere's settle, as its checkout of a merge holding a link there would, swaps an
// ancestor of the place, or the place itself, for a link to an outside copy, and the check of the place names it.
// TypeScript's files placed somewhere other than where the merge holds TypeScript, as a merge moving it would leave
// them, are refused before either settle. A pin cohere's settled tree names other than the one TypeScript's files were
// placed for, as a bump would, is refused after cohere's settle. An ancestor swapped and put back as a real directory
// before cohere's settle ends is no doubt: nothing of TypeScript's has read the place yet, and its settle reads the
// directory standing there then, inside the tree.
func TestTypeScriptsSettleStartsOnlyOnceItsPlaceIsProven(test *testing.T) {
	test.Parallel()
	pin, bumped := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, row := range []struct {
		name    string
		placed  string
		swapped string
		putBack bool
		named   string
		doubt   string
	}{
		{"nothing swapped", "fix/X", "", false, "", ""},
		{"an ancestor left a link", "fix/X", "fix", false, "",
			"fix, on the way to the compiler at fix/X, is a symbolic link"},
		{"the place left a link", "fix/X", "fix/X", false, "",
			"fix/X, on the way to the compiler at fix/X, is a symbolic link"},
		{"an ancestor put back as another directory", "fix/X", "fix", true, "", ""},
		{"the place moved", "TypeScript", "", false, "", "TypeScript's files were placed at "},
		{"the pin bumped", "fix/X", "", false, bumped, "its TypeScript's files were placed for the pin aaaaaaaa, " +
			"and cohere's settled tree names bbbbbbbb"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			tree, outside := filepath.Join(test.TempDir(), "tree"), filepath.Join(test.TempDir(), "outside")
			for _, place := range []string{"fix/X", "TypeScript"} {
				writeFixtureFile(test, filepath.Join(tree, filepath.FromSlash(place), "index.ts"), "export {}\n")
			}
			// Every row's settled tree names the pin TypeScript's files were placed for unless the row bumps it, so a
			// row that must stop before the pin is read stops for its own doubt, not for want of an answer.
			named := pin
			if row.named != "" {
				named = row.named
			}
			if row.swapped != "" {
				below := strings.TrimPrefix(strings.TrimPrefix("fix/X", row.swapped), "/")
				writeFixtureFile(test, filepath.Join(outside, filepath.FromSlash(below), "index.ts"), "export {}\n")
			}
			job := &integrateJobRun{tree: tree, typeScript: "fix/X"}
			checkouts := []keptCheckout{{label: "", place: tree}, {label: "TypeScript ",
				place: filepath.Join(tree, filepath.FromSlash(row.placed)), commit: pin}}
			settles := []string{}
			_, doubt := job.settleCheckouts(&copyTimes{}, checkouts, keptSettleSeams{
				settle: func(_ *copyTimes, checkout keptCheckout) (keptSettled, string) {
					if checkout.label != "" {
						settles = append(settles, "TypeScript's")
						return keptSettled{checkout: checkout}, ""
					}
					settles = append(settles, "cohere's started")
					defer func() { settles = append(settles, "cohere's ended") }()
					if row.swapped == "" {
						return keptSettled{checkout: checkout}, ""
					}
					swapped := filepath.Join(tree, filepath.FromSlash(row.swapped))
					if swapError := errors.Join(os.RemoveAll(swapped), os.Symlink(outside, swapped)); swapError != nil {
						test.Error(swapError)
					}
					if row.putBack {
						if swapError := errors.Join(os.Remove(swapped), os.Rename(outside, swapped)); swapError != nil {
							test.Error(swapError)
						}
					}
					return keptSettled{checkout: checkout}, ""
				},
				git: func(directory string, arguments ...string) (string, error) {
					if want := gitCallKey(tree, "ls-tree", "-z", "--full-tree", "HEAD", "--", "fix/X"); gitCallKey(
						directory, arguments...) != want {
						test.Errorf("git was asked %q, not %q", gitCallKey(directory, arguments...), want)
					}
					return "160000 commit " + named + "\tfix/X\x00", nil
				},
			})
			want := []string{"cohere's started", "cohere's ended", "TypeScript's"}
			switch {
			case row.placed != "fix/X":
				want = []string{}
			case row.doubt != "":
				want = want[:2]
			}
			if !slices.Equal(settles, want) {
				test.Errorf("the settles ran %q, want %q", settles, want)
			}
			if (row.doubt == "") != (doubt == "") || !strings.Contains(doubt, row.doubt) {
				test.Errorf("the settles doubted %q, want a doubt saying %q", doubt, row.doubt)
			}
		})
	}
}

// An ancestor of TypeScript's place that cohere's settle swaps for a link to an outside copy of the place is caught by
// the check of the place before TypeScript's settle starts, so nothing outside is read or stamped: the outside copy's
// files keep their inode, modification time and change time, and git is never asked of TypeScript's checkout. Its
// settle is the one a run makes (settleWorkingFiles), its git answering what its proof would ask, under a clock an
// hour on, so a settle that reached the outside copy would prove and stamp its files, whose bytes are the blobs'.
func TestTypeScriptsSettleNeverTouchesWhereASwappedAncestorPoints(test *testing.T) {
	test.Parallel()
	tree, outside, aside := filepath.Join(test.TempDir(), "tree"), filepath.Join(test.TempDir(), "outside"),
		filepath.Join(test.TempDir(), "aside")
	files := map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n"}
	listing := ""
	for _, name := range []string{"a.txt", "b.txt"} {
		writeFixtureFile(test, filepath.Join(tree, "fix", "X", name), files[name])
		writeFixtureFile(test, filepath.Join(outside, "X", name), files[name])
		listing += fmt.Sprintf("100644 blob %x\t%s\x00", gitBlobHash([]byte(files[name])), name)
	}
	if makeError := os.MkdirAll(aside, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	untouched := map[string]fileStatus{}
	for name := range files {
		untouched[name] = statusOf(test, filepath.Join(outside, "X", name))
	}
	pin := strings.Repeat("a", 40)
	job := &integrateJobRun{tree: tree, typeScript: "fix/X"}
	place := job.typeScriptPlace()
	checkouts := []keptCheckout{{label: "", place: tree}, {label: "TypeScript ", place: place, commit: pin}}
	answers := map[string]string{
		gitCallKey(tree, "ls-tree", "-z", "--full-tree", "HEAD", "--", "fix/X"): "160000 commit " + pin +
			"\tfix/X\x00",
		gitCallKey(place, "rev-parse", "--show-object-format"):             "sha1",
		gitCallKey(place, "ls-tree", "-r", "-t", "-z", "--full-tree", pin): listing,
	}
	// Every call fails the test, since none comes before the check, and is answered all the same, so a settle run
	// past the check reaches the outside copy and the test sees what it touched there.
	asked := func(directory string, arguments ...string) (string, error) {
		key := gitCallKey(directory, arguments...)
		test.Errorf("git was asked %q, after the check of TypeScript's place", key)
		answer, answered := answers[key]
		if !answered {
			return "", errors.New("no answer recorded")
		}
		return answer, nil
	}
	_, doubt := job.settleCheckouts(&copyTimes{}, checkouts, keptSettleSeams{
		settle: func(times *copyTimes, checkout keptCheckout) (keptSettled, string) {
			if checkout.label != "" {
				return settleWorkingFiles(asked, times, checkout, keptIndexLater, giveTreeBack)
			}
			fix := filepath.Join(tree, "fix")
			if swapError := errors.Join(os.Rename(fix, filepath.Join(aside, "fix")),
				os.Symlink(outside, fix)); swapError != nil {
				test.Error(swapError)
			}
			return keptSettled{checkout: checkout}, ""
		},
		git: asked,
	})
	if !strings.Contains(doubt, "fix, on the way to the compiler at fix/X, is a symbolic link") {
		test.Errorf("the settles doubted %q, want a doubt naming the link", doubt)
	}
	for name, before := range untouched {
		if after := statusOf(test, filepath.Join(outside, "X", name)); after != before {
			test.Errorf("the outside copy's %s was touched: %+v, then %+v", name, before, after)
		}
	}
}

// openPlaceRoot opens a root of the directory an lstat of the place read, and of nothing else: a place whose lstat
// read another directory, as a place swapped between the lstat and the open would, is refused, and so is a link
// standing at the place, whose lstat reads the link.
func TestOpenPlaceRootOpensOnlyTheDirectoryItsLstatRead(test *testing.T) {
	test.Parallel()
	place, another := filepath.Join(test.TempDir(), "place"), test.TempDir()
	link := filepath.Join(test.TempDir(), "link")
	if makeError := errors.Join(os.Mkdir(place, 0o755), os.Symlink(place, link)); makeError != nil {
		test.Fatal(makeError)
	}
	lstat := func(path string) fs.FileInfo {
		test.Helper()
		information, statError := os.Lstat(path)
		if statError != nil {
			test.Fatal(statError)
		}
		return information
	}
	for _, row := range []struct {
		name    string
		place   string
		seen    fs.FileInfo
		refusal string
	}{
		{"its own directory", place, lstat(place), ""},
		{"another directory", place, lstat(another), "is no longer the directory its lstat read"},
		{"a link", link, lstat(link), "is no directory"},
	} {
		root, openError := openPlaceRoot(row.place, row.seen)
		if root != nil {
			if closeError := root.Close(); closeError != nil {
				test.Error(closeError)
			}
		}
		switch {
		case row.refusal == "" && openError != nil:
			test.Errorf("%s: refused: %v", row.name, openError)
		case row.refusal != "" && (openError == nil || !strings.Contains(openError.Error(), row.refusal)):
			test.Errorf("%s: opened with %v, want a refusal saying %q", row.name, openError, row.refusal)
		}
	}
}
