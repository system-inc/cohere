//go:build unix

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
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

// A merge whose .gitmodules holds the compiler at libraries/typescript_go has it laid there, never at TypeScript: the
// first job lays it afresh from the TypeScript the runner laid in the job's own tree, found where that tree's own
// .gitmodules file holds it, so the house's mirror is never borrowed, and keeps it there; the next job moves the kept
// files onto the next merge with the compiler's nested beneath libraries, left as they were kept.
func TestAnIntegrateJobLaysTheCompilerWhereTheMergeHoldsIt(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	if makeError := os.MkdirAll(filepath.Join(fixture.house, "TypeScript.git", "objects"), 0o755); makeError != nil {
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
	ran := fixture.integrateJob(first, fixture.keptSetting)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	// The job's end kept the tree it laid, its checkouts' .git removed.
	kept := filepath.Join(fixture.keptTree(), filepath.FromSlash(movedTypeScriptPath))
	checkTreeIsCommit(test, fixture.environment, kept, source, pin)
	if _, statError := os.Lstat(filepath.Join(fixture.keptTree(), "TypeScript")); !os.IsNotExist(statError) {
		test.Errorf("the laid tree holds a TypeScript where the merge holds none: %v", statError)
	}
	alternates := string(readMaybeMissing(test, filepath.Join(fixture.home, integrateJobScratch, "mirrors",
		"TypeScript.git", "objects", "info", "alternates")))
	if strings.Contains(alternates, fixture.house) {
		test.Errorf("the job's TypeScript.git borrows the house's with its own laid:\n%s", alternates)
	}
	// As Shackler's runner wipes the job's home but its caches, so only the kept tree outlives the job.
	if removeError := os.RemoveAll(filepath.Join(fixture.home, "scratch")); removeError != nil {
		test.Fatal(removeError)
	}
	// Waits as keptJob does, so the next job's lay can prove the files this one stamped: a file changed within
	// keptRecentChange of the lay's read is unproven and written again, so a next job started inside that second, as a
	// fast box starts it, would write index.ts again.
	time.Sleep(time.Until(keptTreeSettled(test, fixture.keptTree())))

	index := statusOf(test, filepath.Join(kept, "library", "index.ts"))
	next := fixture.nextMerge()
	ran = fixture.keptJob(next, nil)
	if want := "the last job's files moved onto it, its TypeScript's files moved onto its pin " +
		shortCommit(pin); !strings.Contains(ran.errors, want) {
		test.Fatalf(
			"the second job didn't move the tree with its TypeScript at libraries/typescript_go, %q unsaid:\n%s",
			want,
			ran.errors,
		)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
	checkTreeIsCommit(test, fixture.environment, kept, source, pin)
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

// caseInsensitive reports whether the volume holding directory finds `casetest` where `CaseTest` was made, as APFS and
// HFS+ do by default.
func caseInsensitive(test *testing.T, directory string) bool {
	test.Helper()
	if makeError := os.Mkdir(filepath.Join(directory, "CaseTest"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, statError := os.Stat(filepath.Join(directory, "casetest"))
	return statError == nil
}

// outsideSentinels makes a directory outside every tree a test lays, holding X/sentinel and X/.git/sentinel, files a
// lay that followed a link out of its tree would write, move or remove, and returns the directory.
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
// tree is refused in the lay, before anything is laid: git lays the link, so every act at `EVIL/X` would land outside,
// at the X holding a sentinel and a .git with one. The refusal names the collision, read from the merge's tree, and
// both sentinels outlive the job.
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
	ran := fixture.integrateJob(merge, fixture.keptSetting)
	if ran.exit == 0 || !strings.Contains(ran.errors, "verify step lay refused") ||
		!strings.Contains(ran.errors, "one place on a case-insensitive volume") {
		test.Errorf("the job didn't refuse the merge in its lay for the case collision (exit %d):\n%s", ran.exit,
			ran.errors)
	}
	checkSentinels(test, outside)
}

// A .gitmodules whose note continues, by a trailing backslash, onto the line naming the compiler's path names no path
// to git, so neither the preflight's check of the gitlinks nor the lay ever reads `evil/X`, and a link `evil` to a
// directory outside the tree takes nothing out of it: the lay refuses, in git's reading, before anything is laid, and
// the sentinel in the outside X's .git outlives the job.
func TestAnIntegrateJobReadsTheGitmodulesAsGitReadsIt(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	outside := outsideSentinels(test)
	hidden := "[submodule \"TypeScript\"]\n\turl = https://github.com/system-inc/TypeScript.git\n" +
		"\tnote = hidden\\\n\tpath = evil/X\n"
	merge := fixture.mergeWith(fixture.blobEntry("100644", ".gitmodules", hidden),
		fixture.blobEntry("120000", "evil", outside))
	ran := fixture.integrateJob(merge, fixture.keptSetting)
	if ran.exit == 0 || !strings.Contains(ran.errors, "verify step lay refused") ||
		!strings.Contains(ran.errors, "with no path") {
		test.Errorf("the job didn't refuse the merge in its lay for the path git doesn't see (exit %d):\n%s",
			ran.exit, ran.errors)
	}
	checkSentinels(test, outside)
}

// compilerPin, the integrate job's and the measurement's check before anything is laid, reads the pin at a gitlink
// and refuses a .gitmodules naming the compiler where the tree holds a link on the way, or nothing at all: with no
// gitlink nothing would be laid there, and the job's end would still act at the path.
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

// The gate's script tests only a tree the integrate job laid, and reads the merge's compiler at the path the job
// hands it: here libraries/typescript_go, at the pin or refused naming the pin it holds. Handed no laid tree it
// refuses, since the lay it once made of its own acted at a path the commit named.
func TestTheGatesScriptReadsTheCompilerWhereTheJobLaidIt(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's script is a bash script")
	directory := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	laid := filepath.Join(directory, "laid")
	writeFixtureFile(test, filepath.Join(laid, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	fixtureGit(test, environment, directory, "", "init", "-q", "-b", "main", laid)
	fixtureGit(test, environment, laid, "", "add", ".")
	fixtureGit(test, environment, laid, "", "commit", "-q", "-m", "main")
	commit := fixtureGit(test, environment, laid, "", "rev-parse", "HEAD")
	typeScript := filepath.Join(laid, filepath.FromSlash(movedTypeScriptPath))
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	fixtureGit(test, environment, laid, "", "init", "-q", "-b", "main", typeScript)
	fixtureGit(test, environment, typeScript, "", "add", ".")
	fixtureGit(test, environment, typeScript, "", "commit", "-q", "-m", "TypeScript")
	pin := fixtureGit(test, environment, typeScript, "", "rev-parse", "HEAD")
	noGo := filepath.Join(directory, "no-go")
	script, scriptError := replacedOnce(macBoxScript, integrateJobLine, integrateJobSetting)
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1)
	withLaid, scriptError := replacedOnce(script, macBoxLaidTreeLine, "laidTree="+shellQuoted(laid))
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	for _, row := range []struct {
		name, script, pin, want string
	}{
		{"at the pin", withLaid, pin, "there is no go at " + noGo},
		{"at another pin", withLaid, strings.Repeat("b", 40), "the laid tree's TypeScript holds " + pin + ", not " +
			strings.Repeat("b", 40)},
		{"with no laid tree", script, pin, "no laid tree to test"},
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

// The measurement's lay, performanceScript run for real with bash, acts only inside the tree it lays. A root laid with
// its compiler at lib/ts and then at a commit holding it at TypeScript, whose lib is a link to a directory outside, is
// removed whole and cloned afresh, never moved from lib/ts; a commit naming its compiler beneath a link with no
// gitlink there is refused; and on a case-insensitive volume a gitlink at `LIB/ts` beside a link lib is refused at
// the disk, where its place resolves outside the tree. The sentinels outside outlive every run, and each run that lays
// reaches the toolchain check, which here finds no go.
func TestTheMeasurementsLayActsOnlyInsideItsTree(test *testing.T) {
	test.Parallel()
	needs.Platform(test, "darwin", "the measurement's script reads the clock through macOS's /usr/bin/perl")
	directory := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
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
	script := strings.Replace(performanceScript, macBoxMirrorLine, "mirrors="+shellQuoted(mirrors)+"; tries=1; pause=0",
		1)
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1)
	home := filepath.Join(directory, "home")
	root := filepath.Join(home, strings.TrimPrefix(performanceScratch, "~/"), "root")
	// run lays commit with its compiler at typeScript, the reference's place taken by atLib at lib/ts, and returns what
	// the script said: every run here ends refused, at the toolchain or before it, so its words are what the test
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
		test.Fatalf("the root didn't lay with its compiler at lib/ts:\n%s", output)
	}
	if at := git(filepath.Join(root, "lib", "ts"), "", "rev-parse", "HEAD"); at != pin {
		test.Errorf("the root's compiler at lib/ts is at %s, want the pin %s", at, pin)
	}
	writeFixtureFile(test, filepath.Join(root, ".git", "planted"), "the clone the last lay made\n")
	if output := run(atTypeScript, "TypeScript"); !strings.Contains(output, reached) {
		test.Fatalf("the root didn't lay with its compiler at TypeScript:\n%s", output)
	}
	if at := git(filepath.Join(root, "TypeScript"), "", "rev-parse", "HEAD"); at != pin {
		test.Errorf("the root's compiler at TypeScript is at %s, want the pin %s", at, pin)
	}
	if _, statError := os.Stat(filepath.Join(root, ".git", "planted")); !os.IsNotExist(statError) {
		test.Errorf("the root laid last with its compiler at lib/ts wasn't cloned afresh: %v", statError)
	}
	if output := run(beneathLink, "libraries/X"); !strings.Contains(output,
		performanceRefusedMarker+beneathLink+" holds no gitlink at libraries/X") {
		test.Errorf("the lay of a compiler beneath a link with no gitlink wasn't refused:\n%s", output)
	}
	// On a case-insensitive volume git lays the link lib where the gitlink `LIB/ts` would be, so the lay's place
	// resolves to the outside ts, whose .git holds a sentinel, and the lay refuses before it acts there.
	if caseInsensitive(test, test.TempDir()) {
		if output := run(caseForm, "LIB/ts"); !strings.Contains(output,
			performanceRefusedMarker+caseForm+"'s TypeScript at LIB/ts resolves outside") {
			test.Errorf("the lay of a compiler a case collision takes outside wasn't refused:\n%s", output)
		}
	}
	checkSentinels(test, outside)
	if _, statError := os.Stat(filepath.Join(outside, "ts", ".git", "sentinel")); statError != nil {
		test.Errorf("the outside ts/.git/sentinel is gone: %v", statError)
	}
}

// foldsLigatures reports whether the volume holding directory finds `fix` where `ﬁx` (U+FB01) was made, as APFS does.
func foldsLigatures(test *testing.T, directory string) bool {
	test.Helper()
	if makeError := os.Mkdir(filepath.Join(directory, "ﬁx"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, statError := os.Stat(filepath.Join(directory, "fix"))
	return statError == nil
}

// A kept tree laid with its compiler at fix/X, and a next merge that adds a link `ﬁx` (U+FB01) to a directory outside,
// which APFS takes for fix: the merge is refused in the lay, before anything is laid, since the link's name isn't
// plain ASCII, and the TypeScript worktree outside, at the pin with an untracked file the job's clean would take,
// stays as it was.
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
	ran := fixture.integrateJob(next, fixture.keptSetting)
	if ran.exit == 0 || !strings.Contains(ran.errors, "verify step lay refused") ||
		!strings.Contains(ran.errors, "isn't plain ASCII") {
		test.Errorf("the job didn't refuse the merge in its lay for the ligature beside fix (exit %d):\n%s", ran.exit,
			ran.errors)
	}
	if contents, readError := os.ReadFile(sentinel); readError != nil || string(contents) != "outside every tree\n" {
		test.Errorf("the untracked file in the TypeScript worktree outside is gone or changed (%q, %v)", contents,
			readError)
	}
}

// The kept tree's settles run in turn, cohere's first, and TypeScript's place is proven again between them: here
// cohere's settle, as its checkout of a merge holding a link would, swaps the compiler's ancestor for a link to a
// directory outside, and TypeScript's settle is never run, the doubt naming the link.
func TestAKeptTreesTypeScriptSettlesOnlyOnceCoheresCheckoutIsProven(test *testing.T) {
	test.Parallel()
	tree, outside := filepath.Join(test.TempDir(), "tree"), test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "fix", "X", "index.ts"), "export {}\n")
	writeFixtureFile(test, filepath.Join(outside, "X", "sentinel"), "outside every tree\n")
	job := &integrateJobRun{tree: tree, typeScript: "fix/X", account: bufio.NewWriter(io.Discard),
		errorStream: discarded()}
	checkouts := []keptCheckout{{label: "", place: tree}, {label: "TypeScript ", place: job.typeScriptPlace()}}
	settled := []string{}
	doubt := job.settleInTurn(&layTimes{}, checkouts, func(_ *layTimes, checkout keptCheckout) string {
		settled = append(settled, checkout.label)
		if checkout.label == "" {
			if swapError := errors.Join(os.RemoveAll(filepath.Join(tree, "fix")),
				os.Symlink(outside, filepath.Join(tree, "fix"))); swapError != nil {
				test.Fatal(swapError)
			}
		}
		return ""
	})
	if !slices.Equal(settled, []string{""}) || !strings.Contains(doubt, "is a symbolic link") {
		test.Errorf("the settles ran %q with the doubt %q, want cohere's alone and a doubt naming the link", settled,
			doubt)
	}
	if _, statError := os.Stat(filepath.Join(outside, "X", "sentinel")); statError != nil {
		test.Errorf("the sentinel outside is gone: %v", statError)
	}
}
