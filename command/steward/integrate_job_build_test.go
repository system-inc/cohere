//go:build unix

package main

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The integrate job's build step, beside its other steps (integrate_job_test.go): it compiles what the tests will run
// before they run, in their own script and environment, so the tests compile nothing it compiled (#kyrtfvq).

// integrateJobFixtureBuilt is what the stand-in's build says it compiled, after boxBuiltMarker.
const integrateJobFixtureBuilt = "2 compiled, 0 up to date, 1 test mains; -race none"

// The build is the tests' own script, handed the tests' own arguments, but for its build mode, so it runs in their
// environment and their compiles are its (#kyrtfvq), and the account says what it built. The tests' script alone says
// the forecast's way for their parts (macBoxBesideLine), how many run at a time (macBoxPartsLine), the box's cores
// (macBoxCoresLine) and the gates its Tests run opens (macBoxTestsGatesLine), which the build ends before reading.
func TestAnIntegrateJobsBuildRunsTheTestsOwnScript(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	script := string(readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script")))
	building := string(readMaybeMissing(test, filepath.Join(fixture.replies, "build.script")))
	for _, setting := range []testsForecast{{beside: true}, {beside: false}} {
		script = strings.Replace(script, "\n"+setting.setting()+"\n", "\n"+macBoxBesideLine+"\n", 1)
	}
	// How many of the tests' parts run at a time (#nen0by5), and the build runs none.
	if !strings.Contains(script, "\n"+macBoxPartsSetting()+"\n") {
		test.Errorf("the tests' script isn't handed how many parts run at a time, %q", macBoxPartsSetting())
	}
	script = strings.Replace(script, "\n"+macBoxPartsSetting()+"\n", "\n"+macBoxPartsLine+"\n", 1)
	// The tagged jobs' rows, which the tests read from the tree and the build never reads.
	if start := strings.Index(script, "\ntaggedJobs='"); start >= 0 {
		end := strings.Index(script[start+1:], "'\n") + start + 2
		script = script[:start+1] + macBoxTaggedLine + script[end:]
	}
	// The box's cores, which the tests' shards share in series (#8p2wqhg), and the build never reads.
	if !strings.Contains(script, "\n"+macBoxCoresSetting()+"\n") {
		test.Errorf("the tests' script isn't handed the box's cores, %q", macBoxCoresSetting())
	}
	script = strings.Replace(script, "\n"+macBoxCoresSetting()+"\n", "\n"+macBoxCoresLine+"\n", 1)
	// The gates the tests open for the gated readers the job didn't key, which the build ends before reading too: the
	// fixture's module holds none of the list's readers, so each gated one fails closed into its Tests run.
	if opened := testsGatesOpened(whole_tree_readers.Readers, nil); len(opened) > 0 {
		script = strings.Replace(script, "\ntestsGates="+shellQuoted(strings.Join(opened, " "))+"\n",
			"\n"+macBoxTestsGatesLine+"\n", 1)
	}
	if strings.Replace(building, "\n"+macBoxBuildOnlySetting+"\n", "\n"+macBoxBuildOnlyLine+"\n", 1) != script ||
		building == script {
		test.Errorf("the build's script isn't the tests' own in its build mode:\n%.600s", building)
	}
	if built, tested := fixture.arguments("build"), fixture.arguments("tests"); len(built) < 4 ||
		!slices.Equal(built, tested) {
		test.Errorf("the build was handed %q, want the tests' own %q", built, tested)
	}
	if want := integrateJobAccount + "build " + integrateJobFixtureBuilt + "\n"; !strings.Contains(ran.errors, want) {
		test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
	}
}

// A package that doesn't compile refuses the build step in go's own words (#kyrtfvq), before anything is measured or
// tested, its seconds still the report's, and the job says no landing.
func TestAnIntegrateJobRefusesABuildThatFailsInGosWords(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	refusal := "the build's go list -export -deps -test failed, in go's words before this"
	fixture.reply("build.run", "# example.com/fixture/alpha\nalpha/alpha.go:3:2: undefined: missing\n"+
		sharedBoxRefusedMarker+refusal+"\n")
	fixture.reply("build.exit", "1")
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 1 || ran.integrated != "" || strings.Contains(ran.output, integrateJobMarker) {
		test.Fatalf("the integrate job exited %d and said %q, want 1 and no landing:\n%s", ran.exit, ran.output,
			ran.errors)
	}
	for _, want := range []string{"steward: the build of " + shortCommit(merge) + " refused, so no test ran: " +
		refusal + "\n# example.com/fixture/alpha\nalpha/alpha.go:3:2: undefined: missing\n",
		"verify step build refused in "} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
		}
	}
	if !fixture.stepFailed(ran, "Build") {
		test.Errorf("the integrate job's report doesn't end its Build step Failed")
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); calls != "build\n" {
		test.Errorf("the scripts ran %q, want the build alone", calls)
	}
	report, _ := readReportLine(test, ran.errors)
	if steps := slices.Sorted(maps.Keys(report.Steps)); !slices.Equal(steps, []string{"build", "copy", "preflight"}) {
		test.Errorf("the refused build's report says the steps %q, want the preflight, the copy and the build", steps)
	}
}

// goToolRun is a go tool's command line as go test -x says it, the tool after the toolchain's tool directory.
var goToolRun = regexp.MustCompile(`/pkg/tool/[^/ ]+/(compile|asm|cgo|link) `)

// The tests compile nothing the build compiled (#kyrtfvq): macBoxScript run for real with bash and the test's own go,
// as the integrate job runs it on a module of the test's own and the runner's shared Go cache, first in its build mode
// (buildScript), then in it again, then as the tests (gateScript) with go test's -x. The tests' every compile is a test
// main's, which go compiles anew each run, and they link once a test binary, plain and under -race. The build's counts
// are go's own: the first build compiles, the second compiles nothing, a command found in the cache counted up to date
// though go calls it stale. The toolchain digest, which pins the boxes' Go, is cut out so the test's own go runs; it is
// TestASharedBoxGateTrustsNothingTheBoxKept's.
func TestTheTestsCompileNothingTheBuildCompiled(test *testing.T) {
	test.Parallel()
	needs.NoRace(test, "every build and test it judges runs in bash and go processes of its own, which the detector "+
		"in this one never sees, so under -race it would only spend the same 30s of compiling again (#fk3108s)")
	needs.Tool(test, "bash", "the gate's script is a bash script")
	needs.Tool(test, "sha256sum", "an integrate job's run hashes its environment's values with it")
	needs.Tool(test, "go", "the build and the tests run go itself")
	gitPath, lookError := exec.LookPath("git")
	if lookError != nil {
		test.Fatal(lookError)
	}
	goroot, gorootError := exec.Command("go", "env", "GOROOT").Output()
	if gorootError != nil {
		test.Fatal(gorootError)
	}
	directory := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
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
	// A package with an in-package test, whose test variant only -test lists, and a command, which go list calls stale
	// while it is in the cache, since no binary of it is installed.
	copied := filepath.Join(directory, "copied")
	writeFixtureFile(test, filepath.Join(copied, "go.mod"), "module example.com/fixture\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(copied, "alpha", "alpha.go"),
		"package alpha\n\nimport \"strings\"\n\nfunc Upper(text string) string { return strings.ToUpper(text) }\n")
	writeFixtureFile(test, filepath.Join(copied, "alpha", "alpha_test.go"), "package alpha\n\nimport \"testing\"\n\n"+
		"func TestUpper(test *testing.T) {\n\tif Upper(\"a\") != \"A\" {\n\t\ttest.Fatal(\"not upper\")\n\t}\n}\n")
	writeFixtureFile(test, filepath.Join(copied, "command", "tool", "main.go"),
		"package main\n\nimport \"example.com/fixture/alpha\"\n\nfunc main() { println(alpha.Upper(\"x\")) }\n")
	git(directory, "init", "-q", "-b", "main", copied)
	git(copied, "add", ".")
	git(copied, "commit", "-q", "-m", "a module")
	commit := git(copied, "rev-parse", "HEAD")
	job := &integrateJobRun{mirrors: filepath.Join(directory, "no-mirrors"), tree: copied,
		scratch: filepath.Join(directory, "scratch"), git: gitPath, errorStream: discarded()}
	if makeError := os.MkdirAll(job.testWork(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	// swapped is script with original, which it must hold once, as replacement.
	swapped := func(script string, original string, replacement string) string {
		test.Helper()
		if count := strings.Count(script, original); count != 1 {
			test.Fatalf("the script holds %q %d times, not once", original, count)
		}
		return strings.Replace(script, original, replacement, 1)
	}
	// own is script on the test's own go, with no digest of it, and a stand-in node pinned by its own digest.
	installedNode, installedNodeDigest := standInNode(test)
	own := func(script string) string {
		test.Helper()
		onOwnGo := swapped(script, `goroot="`+macBoxGoroot+`"`,
			`goroot=`+shellQuoted(strings.TrimSpace(string(goroot))))
		onStandInNode := swapped(onOwnGo, `node="`+macBoxNode+`"; nodeDigest="`+macBoxNodeDigest+`"`,
			`node=`+shellQuoted(installedNode)+`; nodeDigest=`+shellQuoted(installedNodeDigest))
		return swapped(onStandInNode, sharedBoxToolchainCheck, "")
	}
	building, buildError := job.buildScript()
	testsScript, testsError := job.gateScript()
	if buildError != nil || testsError != nil {
		test.Fatal(buildError, testsError)
	}
	building = own(building)
	// The tests say every go tool they run, as go test -x does, which names no input of a compile's key.
	testsScript = swapped(own(testsScript), `countFlag="$countFlag -work"`, `countFlag="$countFlag -work -x"`)
	home, temporary, modules, shared := scratchHome(test), test.TempDir(), test.TempDir(), test.TempDir()
	run := func(script string) string {
		test.Helper()
		bash := exec.Command("bash", "-s", "--", commit, "", "./alpha", "TypeScript", "example.com/fixture/alpha",
			"example.com/fixture/command/tool")
		bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(script)
		// Clipped, so each run appends into an array of its own. The cache is the runner's shared one, every run's,
		// and no cache program of the test's own process may reach it.
		bash.Env = withTestsKept(own_go_cache.Environment(append(slices.Clip(environment), "HOME="+home,
			"TMPDIR="+temporary, "GOMODCACHE="+modules, runnerSharedCacheVariable+"="+shared), shared))
		output, bashError := bash.CombinedOutput()
		if bashError != nil {
			test.Fatalf("the script failed: %v\n%s", bashError, output)
		}
		return string(output)
	}
	builtSaid := func(output string) string {
		test.Helper()
		for _, line := range strings.Split(output, "\n") {
			if said, found := strings.CutPrefix(line, boxBuiltMarker); found {
				return said
			}
		}
		test.Fatalf("the build never said what it built:\n%s", output)
		return ""
	}
	counts := regexp.MustCompile(`^([0-9]+) compiled, [0-9]+ up to date, 1 test mains; -race ([0-9]+) compiled, ` +
		`[0-9]+ up to date, 1 test mains$`)
	first := counts.FindStringSubmatch(builtSaid(run(building)))
	if first == nil || first[1] == "0" || first[2] == "0" {
		test.Errorf("the first build says %q, want packages compiled, plain and under -race, and one test main each",
			first)
	}
	again := builtSaid(run(building))
	if found := counts.FindStringSubmatch(again); found == nil || found[1] != "0" || found[2] != "0" {
		test.Errorf("the second build says %q, want nothing compiled but the test mains", again)
	}
	tested := run(testsScript)
	compiled, links := []string{}, 0
	for _, line := range strings.Split(tested, "\n") {
		// A build's output names its package as ImportPath, which a test's event leaves out.
		event := struct{ Action, ImportPath, Output string }{}
		if json.Unmarshal([]byte(line), &event) != nil || event.Action != "build-output" {
			continue
		}
		ran := goToolRun.FindStringSubmatch(event.Output)
		switch {
		case ran == nil:
		case ran[1] == "link":
			links++
		case !strings.HasSuffix(event.ImportPath, ".test") || strings.Contains(event.ImportPath, " "):
			compiled = append(compiled, ran[1]+" "+event.ImportPath)
		}
	}
	if len(compiled) > 0 || links != 2 {
		test.Errorf("after the build the tests ran %q and %d links, want nothing compiled but test mains and a link "+
			"for each test binary, plain and under -race:\n%s", compiled, links, tested)
	}
	if !strings.Contains(tested, `"Action":"pass","Package":"example.com/fixture/alpha"`) {
		test.Errorf("the tests never passed alpha:\n%s", tested)
	}
}
