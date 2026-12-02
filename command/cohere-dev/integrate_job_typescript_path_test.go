//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
)

// movedTypeScriptPath is where the compiler's move under libraries/typescript holds it: a layout this tree doesn't
// hold, but a merge main's code judges may, which is why the integrate job and the box scripts read the path from the
// commit's own .gitmodules.
const movedTypeScriptPath = "libraries/typescript"

// typeScriptGitmodules is a .gitmodules holding the compiler at path.
func typeScriptGitmodules(path string) string {
	return "[submodule \"TypeScript\"]\n\tpath = " + path + "\n\turl = https://github.com/system-inc/TypeScript.git\n" +
		"\tbranch = adamic\n"
}

// A merge whose .gitmodules holds the compiler at libraries/typescript has it laid there, never at TypeScript: the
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
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at libraries/typescript"))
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

	index := statusOf(test, filepath.Join(kept, "library", "index.ts"))
	next := fixture.nextMerge()
	ran = fixture.keptJob(next, nil)
	if want := "the last job's files moved onto it, its TypeScript's files moved onto its pin " +
		shortCommit(pin); !strings.Contains(ran.errors, want) {
		test.Fatalf("the second job didn't move the tree with its TypeScript at libraries/typescript, %q unsaid:\n%s",
			want, ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
	checkTreeIsCommit(test, fixture.environment, kept, source, pin)
	if after := statusOf(test, filepath.Join(kept, "library", "index.ts")); after != index {
		test.Errorf("TypeScript's library/index.ts was written or stamped again at the pin it was kept at: %+v, then "+
			"%+v", index, after)
	}
}

// The box's script lays the compiler where the commit's own .gitmodules holds it: a commit holding it at TypeScript,
// then the next landing's, holding it at libraries/typescript, whose lay moves the worktree of the box's
// TypeScript.git there from the older path rather than laying it again, so no compiler is left at TypeScript for a
// walk of the tree to read. Each run reaches sharedBoxGate, which here finds no toolchain. Handed that tree as the
// integrate job hands it the tree it laid, the script checks the compiler's pin at libraries/typescript too.
func TestTheGatesScriptLaysTheCompilerWhereItsCommitHoldsIt(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's script is a bash script")
	directory := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	git := func(where string, arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir, command.Env = where, environment
		output, gitError := command.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %v in %s: %v\n%s", arguments, where, gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	typeScript := filepath.Join(directory, "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	git(directory, "init", "-q", "-b", "main", typeScript)
	git(typeScript, "add", ".")
	git(typeScript, "commit", "-q", "-m", "TypeScript")
	pin := git(typeScript, "rev-parse", "HEAD")
	source := filepath.Join(directory, "cohere")
	writeFixtureFile(test, filepath.Join(source, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(source, ".gitmodules"), typeScriptGitmodules("TypeScript"))
	git(directory, "init", "-q", "-b", "main", source)
	git(source, "add", ".")
	git(source, "update-index", "--add", "--cacheinfo", "160000,"+pin+",TypeScript")
	git(source, "commit", "-q", "-m", "the compiler at TypeScript")
	older := git(source, "rev-parse", "HEAD")
	writeFixtureFile(test, filepath.Join(source, ".gitmodules"), typeScriptGitmodules(movedTypeScriptPath))
	git(source, "add", ".gitmodules")
	git(source, "update-index", "--force-remove", "TypeScript")
	git(source, "update-index", "--add", "--cacheinfo", "160000,"+pin+","+movedTypeScriptPath)
	git(source, "commit", "-q", "-m", "the compiler at libraries/typescript")
	moved := git(source, "rev-parse", "HEAD")
	mirrors := filepath.Join(directory, "mirrors")
	for name, from := range map[string]string{"cohere.git": source, "TypeScript.git": typeScript} {
		git(directory, "init", "-q", "--bare", filepath.Join(mirrors, name))
		git(from, "push", "-q", filepath.Join(mirrors, name), "HEAD:refs/heads/main")
	}
	noGo := filepath.Join(directory, "no-go")
	home := filepath.Join(directory, "home")
	tree := filepath.Join(home, strings.TrimPrefix(macBoxScratch, "~/"), "tree")
	// run runs script with bash at commit and pin, its toolchain one that isn't there, and returns what it said: each
	// run here is one the script refuses, so how it ended says nothing its words don't.
	run := func(script string, commit string, pin string) string {
		test.Helper()
		bash := exec.Command("bash", "-s", "--", commit, pin, "", "./...")
		bash.Dir = test.TempDir()
		bash.Stdin = strings.NewReader(strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1))
		// Clipped, so each run appends into an array of its own rather than the spare capacity environment has.
		bash.Env = append(slices.Clip(environment), "HOME="+home)
		// Ignored: every run here is refused, and the words it said, read by the caller, are what the test holds.
		output, _ := bash.CombinedOutput()
		return string(output)
	}
	gate, scriptError := withIntegrateJobMirrors(macBoxScript, mirrors)
	if scriptError != nil {
		test.Fatal(scriptError)
	}

	for _, landing := range []struct{ commit, typeScript, gone string }{
		{older, "TypeScript", movedTypeScriptPath},
		{moved, movedTypeScriptPath, "TypeScript"},
	} {
		if output := run(gate, landing.commit, pin); !strings.Contains(output,
			sharedBoxRefusedMarker+"there is no go at "+noGo) {
			test.Fatalf("at %s the script didn't reach the toolchain check:\n%s", landing.commit, output)
		}
		compiler := filepath.Join(tree, filepath.FromSlash(landing.typeScript))
		if at := git(compiler, "rev-parse", "HEAD"); at != pin {
			test.Errorf("at %s the compiler at %s is at %s, want the pin %s", landing.commit, landing.typeScript, at,
				pin)
		}
		if _, statError := os.Lstat(filepath.Join(tree, filepath.FromSlash(landing.gone))); !os.IsNotExist(
			statError) {
			test.Errorf("at %s a compiler is left at %s: %v", landing.commit, landing.gone, statError)
		}
		if landing.commit == older {
			writeFixtureFile(test, filepath.Join(compiler, "moved"), "the worktree the older lay made\n")
		}
	}
	if _, statError := os.Stat(filepath.Join(tree, filepath.FromSlash(movedTypeScriptPath), "moved")); statError !=
		nil {
		test.Errorf("the compiler's worktree was laid again rather than moved: %v", statError)
	}

	laid, scriptError := replacedOnce(gate, macBoxLaidTreeLine, "laidTree="+shellQuoted(tree))
	if scriptError == nil {
		laid, scriptError = replacedOnce(laid, integrateJobLine, integrateJobSetting)
	}
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	for _, row := range []struct{ pin, want string }{
		{pin, "there is no go at " + noGo},
		{strings.Repeat("b", 40), "the laid tree's TypeScript holds " + pin + ", not " + strings.Repeat("b", 40)},
	} {
		if output := run(laid, moved, row.pin); !strings.Contains(output, sharedBoxRefusedMarker+row.want) {
			test.Errorf("handed the laid tree, the script didn't say %q:\n%s", row.want, output)
		}
	}
}

// The scripts' reader refuses, as typescript_submodule.In does, a .gitmodules naming the compiler at a path that isn't
// one inside the tree, and reads each path that is: the scripts lay, move and remove the compiler's checkout at that
// path, and the commit naming it may be a pull request's merge, so a path out of the tree would make the lay a write
// or a removal outside it.
func TestTheScriptsReadNoCompilerPathOutsideTheTree(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the scripts' reader is bash")
	directory := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	for index, row := range []struct {
		path string
		read string
	}{
		{"TypeScript", "TypeScript"},
		{movedTypeScriptPath + "/", movedTypeScriptPath},
		{"../../outside", ""},
		{"libraries/../../outside", ""},
		{"/var/lib/loom", ""},
		{"libraries/./typescript", ""},
		{"libraries//typescript", ""},
		// A backslash, escaped as .gitmodules writes one, since git reads `\t` there as a tab.
		{`libraries\\typescript`, ""},
		{"-typescript", ""},
	} {
		repository := filepath.Join(directory, "repository-"+strings.Repeat("x", index+1))
		writeFixtureFile(test, filepath.Join(repository, ".gitmodules"), typeScriptGitmodules(row.path))
		for _, arguments := range [][]string{{"init", "-q", "-b", "main"}, {"add", ".gitmodules"},
			{"commit", "-q", "-m", "gitmodules"}} {
			command := exec.Command("git", arguments...)
			command.Dir, command.Env = repository, environment
			if output, gitError := command.CombinedOutput(); gitError != nil {
				test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
			}
		}
		command := exec.Command("bash", "-c", typeScriptPathReads+`typeScriptPath "$1" HEAD`, "bash", repository)
		command.Env = environment
		output, runError := command.Output()
		read := strings.TrimSpace(string(output))
		if row.read == "" && runError == nil {
			test.Errorf("the reader read %q from a .gitmodules naming the compiler at %q, outside the tree", read,
				row.path)
		}
		if row.read != "" && (runError != nil || read != row.read) {
			test.Errorf("the reader read %q (%v) from a .gitmodules naming the compiler at %q, want %q", read, runError,
				row.path, row.read)
		}
	}
}
