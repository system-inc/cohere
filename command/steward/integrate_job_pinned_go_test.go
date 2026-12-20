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
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The integrate job puts its git's directory first on its scripts' path (withIntegrateJobGit), and on a Linux box that
// directory can hold the system's own go, as /usr/bin does on ubuntu 26.04 (#hpnn1c7). Every go the scripts run is
// still the pinned toolchain's (sharedBoxPinnedGo), shown here with a stand-in go beside the job's git that says when
// it runs and fails.

// systemGoBesideGit is a directory standing for /usr/bin on such a box: a git that runs the real one, and a go that
// writes the file it returns and fails, as the system's older go refused the pinned go.mod.
func systemGoBesideGit(test *testing.T, realGit string) (string, string) {
	test.Helper()
	directory := filepath.Join(test.TempDir(), "the system's bin")
	called := filepath.Join(test.TempDir(), "the system's go ran")
	writeExecutableFixture(test, filepath.Join(directory, "git"), "#!/bin/sh\nexec "+shellQuoted(realGit)+" \"$@\"\n")
	writeExecutableFixture(test, filepath.Join(directory, "go"), "#!/bin/sh\necho \"$*\" >> "+shellQuoted(called)+
		"\necho 'go.mod requires go >= 1.27 (running go 1.26.11)' >&2\nexit 1\n")
	return filepath.Join(directory, "git"), called
}

// The build and the tests, macBoxScript as the integrate job writes them (buildScript, gateScript), run for real with
// bash and the test's own go as the pinned toolchain, handed a git whose directory holds another go: the build compiles
// and the tests pass, and that go never runs. The tests' own environment holds no function of the script's, so the
// function moves no test's key.
func TestTheIntegrateJobsBuildAndTestsRunThePinnedGoBesideAnotherInGitsDirectory(test *testing.T) {
	test.Parallel()
	needs.NoRace(test, "every build and test it judges runs in bash and go processes of its own, which the detector "+
		"in this one never sees")
	needs.Tool(test, "bash", "the gate's script is a bash script")
	needs.Tool(test, "sha256sum", "an integrate job's run hashes its environment's values with it")
	needs.Tool(test, "go", "the build and the tests run go itself")
	realGit, lookError := exec.LookPath("git")
	if lookError != nil {
		test.Fatal(lookError)
	}
	goroot, gorootError := exec.Command("go", "env", "GOROOT").Output()
	if gorootError != nil {
		test.Fatal(gorootError)
	}
	git, called := systemGoBesideGit(test, realGit)
	directory := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	runGit := func(where string, arguments ...string) string {
		test.Helper()
		command := exec.Command(realGit, arguments...)
		command.Dir, command.Env = where, environment
		output, gitError := command.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %v in %s: %v\n%s", arguments, where, gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	// A package whose test fails when the environment it starts in holds a function bash exported.
	copied := filepath.Join(directory, "copied")
	writeFixtureFile(test, filepath.Join(copied, "go.mod"), "module example.com/fixture\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(copied, "alpha", "alpha.go"), "package alpha\n")
	writeFixtureFile(test, filepath.Join(copied, "alpha", "alpha_test.go"), "package alpha\n\nimport (\n\t\"os\"\n"+
		"\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestNoFunctionIsExported(test *testing.T) {\n"+
		"\tfor _, variable := range os.Environ() {\n\t\tif strings.HasPrefix(variable, \"BASH_FUNC_\") {\n"+
		"\t\t\ttest.Errorf(\"the tests' environment holds %s\", variable)\n\t\t}\n\t}\n}\n")
	runGit(directory, "init", "-q", "-b", "main", copied)
	runGit(copied, "add", ".")
	runGit(copied, "commit", "-q", "-m", "a module")
	commit := runGit(copied, "rev-parse", "HEAD")
	job := &integrateJobRun{mirrors: filepath.Join(directory, "no-mirrors"), tree: copied,
		scratch: filepath.Join(directory, "scratch"), git: git, errorStream: discarded()}
	if makeError := os.MkdirAll(job.testWork(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	// own is script on the test's own go, with no digest of it, and a stand-in node pinned by its own digest, as
	// TestTheTestsCompileNothingTheBuildCompiled runs it.
	installedNode, installedNodeDigest := standInNode(test)
	own := func(script string) string {
		test.Helper()
		owned := script
		for _, swap := range [][2]string{
			{`goroot="` + macBoxGoroot + `"`, `goroot=` + shellQuoted(strings.TrimSpace(string(goroot)))},
			{`node="` + macBoxNode + `"; nodeDigest="` + macBoxNodeDigest + `"`,
				`node=` + shellQuoted(installedNode) + `; nodeDigest=` + shellQuoted(installedNodeDigest)},
			{sharedBoxToolchainCheck, ""},
		} {
			if count := strings.Count(owned, swap[0]); count != 1 {
				test.Fatalf("the script holds %q %d times, not once", swap[0], count)
			}
			owned = strings.Replace(owned, swap[0], swap[1], 1)
		}
		return owned
	}
	building, buildError := job.buildScript()
	testsScript, testsError := job.gateScript()
	if buildError != nil || testsError != nil {
		test.Fatal(buildError, testsError)
	}
	home, temporary, modules, shared := scratchHome(test), test.TempDir(), test.TempDir(), test.TempDir()
	run := func(script string) string {
		test.Helper()
		bash := exec.Command("bash", "-s", "--", commit, "", "", "TypeScript", "example.com/fixture/alpha")
		bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(own(script))
		// The runner's shared Go cache, so the build compiles rather than leave it to the tests.
		bash.Env = withTestsKept(own_go_cache.Environment(append(slices.Clip(environment), "HOME="+home,
			"TMPDIR="+temporary, "GOMODCACHE="+modules, runnerSharedCacheVariable+"="+shared), shared))
		output, bashError := bash.CombinedOutput()
		if bashError != nil {
			test.Errorf("the script failed: %v\n%s", bashError, output)
		}
		return string(output)
	}
	if built := run(building); !strings.Contains(built, boxBuiltMarker) {
		test.Errorf("the build never said what it built:\n%s", built)
	}
	if tested := run(testsScript); !strings.Contains(tested, `"Action":"pass","Package":"example.com/fixture/alpha"`) {
		test.Errorf("the tests never passed alpha:\n%s", tested)
	}
	if ran := readMaybeMissing(test, called); len(ran) > 0 {
		test.Errorf("the go beside the job's git ran, asked:\n%s", ran)
	}
}

// Each script the integrate job runs, its path line as withIntegrateJobGit writes it and the line after it, run by
// bash, runs the pinned toolchain's go though the job's git lies beside another; and the go-test verb's block, which
// closes its end on every go after it (goTestVerbBlock), runs the pinned one too. Each path keeps its order, git's
// directory first, as a proof's row names the tests' (TestTheIntegrateJobsTestsRunOnThePathAProofsRowNames).
func TestTheIntegrateJobsScriptsRunThePinnedGoBesideAnotherInGitsDirectory(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the integrate job's scripts are bash scripts")
	git, called := systemGoBesideGit(test, "/the/real/git")
	goroot := test.TempDir()
	writeExecutableFixture(test, filepath.Join(goroot, "bin", "go"), "#!/bin/sh\necho \"the pinned go $*\"\n")
	verb := goTestVerbBlock("/the/runner", "example.com/swift", "^(TestSwift)$", nil, ownGoLaneThreadsFor("", 0))
	for _, row := range []struct{ name, script, line, after string }{
		{"the tests'", macBoxScript, sharedBoxPathLine, ""},
		{"the measurement's", performanceScript(measuredReference(test).Tag), performancePathLine, ""},
		{"the tests' under the verb", macBoxScript, sharedBoxPathLine, "exec 9</dev/null\n" + verb},
	} {
		replaced, replacedError := withIntegrateJobGit(row.script, row.line, git)
		if replacedError != nil {
			test.Fatal(replacedError)
		}
		line, lineError := withIntegrateJobGit("\n"+row.line+"\n", row.line, git)
		if lineError != nil {
			test.Fatal(lineError)
		}
		_, after, found := strings.Cut(replaced, line)
		if !found {
			test.Fatalf("%s script lacks its path line %q", row.name, line)
		}
		next, _, _ := strings.Cut(after, "\n")
		bash := exec.Command("bash", "-s", "--", goroot)
		bash.Stdin = strings.NewReader("set -euo pipefail\ngoroot=\"$1\"; node=/node" + line + next + "\n" + row.after +
			"go version\n")
		bash.Env = []string{}
		output, bashError := bash.CombinedOutput()
		if bashError != nil || string(output) != "the pinned go version\n" {
			test.Errorf("%s script's go said (%v):\n%s", row.name, bashError, output)
		}
	}
	if ran := readMaybeMissing(test, called); len(ran) > 0 {
		test.Errorf("the go beside the job's git ran, asked:\n%s", ran)
	}
}

// A build of the whole tree readers finds the go the script runs (wholeTreeGoFound): with the script's function naming
// the pinned toolchain's (sharedBoxPinnedGo) and another go first on the path, the readers are built with the pinned
// one, whose root and digest the build says.
func TestTheBuildOfTheWholeTreeReadersFindsThePinnedGoBesideAnother(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "base64", "grep", "cut", "printenv", "tr", "sha256sum")
	root := resolvedTemporary(test)
	writeExecutableFixture(test, filepath.Join(root, "bin", "go"), "#!/bin/sh\n[ \"$1\" = env ] || exit 2\n"+
		"case \"$2\" in\nGOROOT) echo '"+root+"' ;; GOMODCACHE) echo /the/modules ;; GOCACHE) echo /the/cache ;;\n"+
		"CGO_ENABLED) echo 0 ;;\n-json) echo '{}' ;;\n*) exit 2 ;;\nesac\n")
	git, called := systemGoBesideGit(test, "/the/real/git")
	// The pinned root is the shell's first argument, never text of its script.
	block := exec.Command("sh", "-c", "set -eu\nrefuse() { echo \"refused: $*\"; exit 1; }\ngoroot=\"$1\"; "+
		"digest=pinned-digest\n"+sharedBoxPinnedGo+"\n"+wholeTreeGoFound+"\n"+wholeTreeGoBlock, "block", root)
	block.Env = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "GO") || strings.HasPrefix(variable, "CGO_")
	}), "PATH="+filepath.Dir(git)+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, runError := block.CombinedOutput()
	if runError != nil {
		test.Fatalf("the block failed: %v\n%s", runError, output)
	}
	child, readError := readWholeTreeGo(output)
	if readError != nil {
		test.Fatalf("its lines don't read: %v\n%s", readError, output)
	}
	if child.root != root || child.toolchain != "pinned-digest" {
		test.Errorf("the readers' go read as root %q and toolchain %q, want the pinned %q and its digest", child.root,
			child.toolchain, root)
	}
	if ran := readMaybeMissing(test, called); len(ran) > 0 {
		test.Errorf("the go beside the job's git ran, asked:\n%s", ran)
	}
}
