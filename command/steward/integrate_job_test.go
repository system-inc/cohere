//go:build unix

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/steward-go/report"
)

// integrateJobFixture is an integrate job ready to judge a merge in its history: a candidate, worktree a's head,
// bringing a module with one package, a command/cohere and its run, internal/driver, so there is a cohere to
// measure; the history, a directory holding cohere.git, a bare repository whose `HEAD` is refs/heads/merge, the merge
// is put in, as Loom's runner lays it (#tbtmxpd), though whole where the runner's is shallow at main, and holding the
// measurement's reference's tag at reference, main's first commit, standing for the commit no test's repository can
// hold (performanceReferenceVariable); the house's mirrors, an empty directory the job reads in place of the house's;
// the job's own tree, a directory with no history; go stood in for by one that records each call and lists the
// module's packages; cohere on the tree by a clean run, keeping its arguments one a line in cohereArguments and the
// laid Swift set it was named in cohereSwiftResolved; bash, for the integrate job's two scripts, by integrateJobShell,
// answering from replies; and the integrate job's git by gitStandIn, in a directory whose name a shell has to quote,
// which records each call in gitCalls and runs the test's own git; and the machine's reads
// (integrateJobMachineVariable) by one that says integrateJobFixtureChip and fails every other.
type integrateJobFixture struct {
	*repositoryFixture
	replies string
	goCalls string
	// goRuns is each directory go ran the documentation check in, one a line, resolved.
	goRuns     string
	gitStandIn string
	gitCalls   string
	// cohereArguments is what cohere on the tree was handed, one a line, and cohereSwiftResolved the laid Swift set
	// release.SwiftResolvedVariable named for it.
	cohereArguments     string
	cohereSwiftResolved string
	home                string
	history             string
	house               string
	job                 string
	reference           string
}

// integrateJobShell stands in for bash in the integrate job's scripts. It keeps the script it was handed in
// `<kind>.script` and its arguments, one a line, in `<kind>.arguments`, the kind `measure` for performanceScript,
// `build` for macBoxScript in its build mode and `tests` for macBoxScript, writes each kind to `calls`, and keeps the
// laid Swift set release.SwiftResolvedVariable named for it in `<kind>.swift`, and needs.SwiftToolchainVariable's line,
// or nothing, in `<kind>.toolchain`. It prints `<kind>.run`, `COMMIT` the commit it was handed, and exits
// `<kind>.exit`; with no `build.run` the build says it compiled two packages and one test main, and with no `tests.run`
// it prints where its modules came from, as an integrate job's gate says it, then a passing run of every package it was
// handed, but `tests.fails`, which fails, with `tests.cached`'s package replayed `(cached)`, and then, unless one
// failed, a passing -race run of each race token's package. With `tests.grows` it writes an entry at the path it names,
// as a run that compiles grows the cache, and with `build.grows` the build appends one to the path it names, as a build
// whose go wrote module sums the merge lacked moves go.work.sum. With `tests.wait`, the tests write their pid to
// `tests.started`, whole (a file of their own moved onto it, so a test that sees it never reads it empty), and wait
// for `tests.go`, so a test can stop the job while its tests run and wait for them to end. With `tests.work` a
// directory, it copies it into the script's testWork, as go test -work leaves its work directories there
// (testReads); its plain run names go-build1 as its work directory either way, as go test -work does first.
const integrateJobShell = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
staged="$replies/stdin.$$"
cat > "$staged"
if grep -q '` + performanceMarker + `' "$staged"; then kind=measure
elif grep -qxF '` + macBoxBuildOnlySetting + `' "$staged"; then kind=build
else kind=tests; fi
mv "$staged" "$replies/$kind.script"
shift 2
printf '%s\n' "$@" > "$replies/$kind.arguments"
echo "$kind" >> "$replies/calls"
if [ "$kind" = tests ] && [ -e "$replies/tests.wait" ]; then
  echo "$$" > "$replies/tests.started.$$"
  mv "$replies/tests.started.$$" "$replies/tests.started"
  while [ ! -e "$replies/tests.go" ]; do sleep 0.05; done
fi
printf '%s' "${` + release.SwiftResolvedVariable + `:-}" > "$replies/$kind.swift"
env | grep '^` + needs.SwiftToolchainVariable + `=' > "$replies/$kind.toolchain" || true
if [ "$kind" = tests ] && [ -d "$replies/tests.work" ]; then
  work=$(sed -n "s/^testWork='\(.*\)'$/\1/p" "$replies/tests.script")
  cp -R "$replies/tests.work/." "$work/"
fi
commit="$1"
if [ -e "$replies/$kind.run" ]; then
  sed "s/COMMIT/$commit/g" "$replies/$kind.run"
  exit "$(cat "$replies/$kind.exit" 2>/dev/null || echo 0)"
fi
if [ "$kind" = build ]; then
  [ ! -e "$replies/build.grows" ] || echo entry >> "$(cat "$replies/build.grows")"
  echo "` + boxBuiltMarker + integrateJobFixtureBuilt + `"; exit 0
fi
[ "$kind" = tests ] || exit 1
fails=$(cat "$replies/tests.fails" 2>/dev/null || true)
echo "` + boxModulesMarker + `the box's laid set at /opt/loom-tools/gomod-cohere, offline"
cached=$(cat "$replies/tests.cached" 2>/dev/null || true)
[ ! -e "$replies/tests.grows" ] || echo entry > "$(cat "$replies/tests.grows")"
echo "` + boxMarker + `$commit on $INTEGRATE_JOB_PLATFORM"
printf '%s\n' '{"ImportPath":"","Action":"build-output","Output":"` + workDirectoryPrefix + `/stand-in/go-build1\n"}'
races="$3"
shift 4
failed=0
for package in "$@"; do
  if [ "$package" = "$fails" ]; then
    printf '%s\n' '{"Action":"output","Package":"'"$package"'","Test":"TestPlantedFailure",'\
'"Output":"planted: it fails\n"}'
    echo '{"Action":"fail","Package":"'"$package"'","Test":"TestPlantedFailure"}'
    echo '{"Action":"fail","Package":"'"$package"'","Elapsed":1}'; failed=1; continue
  fi
  [ "$package" != "$cached" ] ||
    printf '%s\n' '{"Action":"output","Package":"'"$package"'","Output":"ok  \t'"$package"'\t(cached)\n"}'
  echo '{"Action":"pass","Package":"'"$package"'","Elapsed":1}'
done
[ "$failed" = 0 ] || exit 1
[ -n "$races" ] || exit 0
echo "` + boxRaceMarker + `"
for token in $(printf '%s' "$races" | tr , ' '); do
  directory="${token%%@*}"
  echo '{"Action":"pass","Package":"example.com/fixture/'"${directory#./}"'","Elapsed":1}'
done
`

func newIntegrateJobFixture(test *testing.T) *integrateJobFixture {
	test.Helper()
	fixture := &integrateJobFixture{
		repositoryFixture: newRepositoryFixture(test),
		replies:           test.TempDir(),
		// A home whose Go telemetry is off (scratchHome): a go the job runs on a fresh home otherwise starts
		// telemetry's child, which outlives it and writes into the home as the test's cleanup removes it, so the
		// cleanup failed, directory not empty, on Shackler (J-64mrhcf, #dg50n61).
		home:    scratchHome(test),
		history: filepath.Join(test.TempDir(), "history"),
		house:   test.TempDir(),
		job:     test.TempDir(),
	}
	// The runner's cache bindings the test itself runs under, on Shackler inside an integrate job, are never the
	// fixture's: each test names its own. Read, Shackler's `LOOM_CACHE_GO_BYTES_BEFORE` gave a test the real cache's
	// size where it planted none (J-t6q02y9). Nor are the runner's STEWARD_ variables (outsideTheRunner), which the
	// library under verify reads strictly before any step: one the job can't read would refuse every fixture's job.
	fixture.environment = slices.DeleteFunc(outsideTheRunner(fixture.environment), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_CACHE_")
	})
	stand := test.TempDir()
	fixture.goCalls = filepath.Join(stand, "go-calls")
	// go records each call with the proxy and the checksum database it ran under, lists the module's packages, and runs
	// the documentation check, saying where it ran (fixture.goRuns) and failing it when asked or when the tree it runs
	// in holds documentation/stale, so a test can tell which tree was checked. With INTEGRATE_JOB_GO_FAILS set, any
	// call whose arguments hold its value fails, saying so, so a test can make one check red: ` vet `, a -run pattern.
	fixture.goRuns = filepath.Join(stand, "go-runs")
	goStandIn := "#!/bin/sh\necho \"$* | proxy ${GOPROXY:-} | sum database ${GOSUMDB:-}\" >> '" + fixture.goCalls +
		"'\n" +
		"if [ -n \"${INTEGRATE_JOB_GO_FAILS:-}\" ]; then case \" $* \" in *\"$INTEGRATE_JOB_GO_FAILS\"*) " +
		"echo \"planted: go $* fails\" >&2; exit 1 ;; esac; fi\n" +
		"if [ \"$1\" = run ]; then pwd -P >> '" + fixture.goRuns + "'; " +
		"[ -z \"$INTEGRATE_JOB_DOCUMENTATION_FAILS\" ] && [ ! -e documentation/stale ] || exit 1; exit 0; fi\n" +
		// A listing of the test binaries (testBinaries) answers from the replies' `binaries`, as go list -export would.
		"case \" $* \" in *\" -export \"*) cat \"$INTEGRATE_JOB_REPLIES/binaries\" 2>/dev/null; exit 0 ;; esac\n" +
		// The tree's sampled isolation says what it compared under the seed it was handed, as the real test logs it,
		// since the step refuses a pass that does not (treeSamplePassed).
		"case \" $* \" in *\" -run=^" + unitIsolationTreeTest + "$ \"*) echo \"    unit_isolation_test.go:1: unit " +
		"isolation tree: seed $COHERE_UNIT_ISOLATION_SEED isolated 8 packages in 1 batches and compared 3 findings " +
		"in kept units\"; exit 0 ;; esac\n" +
		macBoxGoList
	if writeError := executable_testing.WriteFile(filepath.Join(filepath.Dir(fixture.log), "go"), []byte(goStandIn),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	shell := filepath.Join(stand, "shell")
	if writeError := executable_testing.WriteFile(shell, []byte(integrateJobShell), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	cohere := filepath.Join(stand, "cohere")
	fixture.cohereArguments = filepath.Join(stand, "cohere-arguments")
	fixture.cohereSwiftResolved = filepath.Join(stand, "cohere-swift-resolved")
	// With INTEGRATE_JOB_COHERE_KEEPS set, cohere also adds its value as a line of `.cache/cohere/kept` at the tree's
	// root, as a real run leaves its cache there, so a test can read what a self-check kept for the next; with
	// INTEGRATE_JOB_COHERE_FINDING set, it prints that line, a finding's record, before its clean summary.
	if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+
		shellQuoted(fixture.cohereArguments)+"\nprintf '%s' \"${"+release.SwiftResolvedVariable+":-}\" > "+
		shellQuoted(fixture.cohereSwiftResolved)+"\n"+
		"[ -z \"${INTEGRATE_JOB_COHERE_KEEPS:-}\" ] || { mkdir -p .cache/cohere && "+
		"echo \"$INTEGRATE_JOB_COHERE_KEEPS\" >> .cache/cohere/kept; }\n"+
		"[ -z \"${INTEGRATE_JOB_COHERE_FINDING:-}\" ] || echo \"$INTEGRATE_JOB_COHERE_FINDING\"\n"+
		"echo '"+performanceCleanSummary+"'\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	machine := writeMachineStandIn(test, stand)
	testGit, lookError := exec.LookPath("git")
	if lookError != nil {
		test.Fatal(lookError)
	}
	fixture.gitCalls = filepath.Join(stand, "git-calls")
	fixture.gitStandIn = filepath.Join(stand, "the integrate job's git", "git")
	if makeError := os.MkdirAll(filepath.Dir(fixture.gitStandIn), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(fixture.gitStandIn, []byte("#!/bin/sh\necho \"$*\" >> "+
		shellQuoted(fixture.gitCalls)+"\nexec "+shellQuoted(testGit)+" \"$@\"\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// A laid Swift set or a kept cohere cache the test itself runs under, as in an integrate job, is never the
	// fixture's: each test names its own.
	fixture.environment = append(release.WithoutVariable(release.WithoutVariable(fixture.environment,
		release.SwiftResolvedVariable), runnerCohereCacheVariable),
		"HOME="+fixture.home, integrateJobShellVariable+"="+shell,
		"INTEGRATE_JOB_REPLIES="+fixture.replies, "INTEGRATE_JOB_PLATFORM="+runtime.GOOS+"/"+runtime.GOARCH,
		gateCohereVariable+"="+cohere, integrateJobHistoryVariable+"="+fixture.history,
		integrateJobHouseMirrorsVariable+"="+fixture.house, integrateJobGitVariable+"="+fixture.gitStandIn,
		integrateJobMachineVariable+"="+machine)
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "go.mod"), "module example.com/fixture\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(worktree, "alpha", "alpha_test.go"),
		"package alpha\n\nimport \"testing\"\n\nfunc TestAlpha(test *testing.T) {}\n")
	writeFixtureFile(test, filepath.Join(worktree, "command", "cohere", "main.go"), "package main\n\nfunc main() {}\n")
	// The run's own package, which the -race gate lists (raceGated), so the fixture's parts have one to run.
	writeFixtureFile(test, filepath.Join(worktree, "internal", "driver", "driver.go"), "package driver\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a module with a cohere"))
	fixture.git(fixture.repository, "init", "-q", "--bare", fixture.historyRepository())
	fixture.git(fixture.historyRepository(), "symbolic-ref", "HEAD", "refs/heads/merge")
	fixture.reference = fixture.git(fixture.repository, "rev-parse", "main")
	fixture.tagReference(fixture.historyRepository(), fixture.reference)
	fixture.environment = append(fixture.environment, performanceReferenceVariable+"="+fixture.reference)
	return fixture
}

// tagReference puts performanceReferenceTag in store, an annotated tag of commit, as the real one is, made in the
// fixture's repository and pushed, and leaves the repository without it.
func (fixture *integrateJobFixture) tagReference(store string, commit string) {
	fixture.test.Helper()
	fixture.git(fixture.repository, "tag", "-a", "-m", "the reference", performanceReferenceTag, commit)
	fixture.git(fixture.repository, "push", "-q", "--force", store, "refs/tags/"+performanceReferenceTag)
	fixture.git(fixture.repository, "tag", "-d", performanceReferenceTag)
}

// historyRepository is the history's cohere.git.
func (fixture *integrateJobFixture) historyRepository() string {
	return filepath.Join(fixture.history, "cohere.git")
}

// merged makes the merge Loom makes, of worktree a's head onto main, puts it in the history at refs/heads/merge, as
// Loom's runner lays it before the job runs, and returns it.
func (fixture *integrateJobFixture) merged() string {
	fixture.test.Helper()
	merge := fixture.mergedOntoMain()
	fixture.git(fixture.repository, "push", "-q", fixture.historyRepository(), merge+":refs/heads/merge")
	return merge
}

// mergedOntoMain makes the merge Loom makes, of worktree a's head onto main, and puts it nowhere.
func (fixture *integrateJobFixture) mergedOntoMain() string {
	fixture.test.Helper()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	tree := strings.Fields(fixture.git(fixture.repository, "merge-tree", "--write-tree", "main", candidate))[0]
	return fixture.git(fixture.repository, "commit-tree", tree, "-p", "main", "-p", candidate, "-m",
		"Merge a onto main")
}

// reply writes what the stand-in bash answers from file in the replies directory.
func (fixture *integrateJobFixture) reply(file string, contents string) {
	fixture.test.Helper()
	writeFixtureFile(fixture.test, filepath.Join(fixture.replies, file), contents)
}

// integrateJobRan is what an integrate job did: its exit, what it printed to its output and its errors, and the tree it
// named on its last line, empty when it named none.
type integrateJobRan struct {
	exit       int
	output     string
	errors     string
	integrated string
	lastLine   string
}

// integrateJob runs verify on merge in the job's own tree, which has no history, as Loom runs it, at main unless
// environment names another commit.
func (fixture *integrateJobFixture) integrateJob(merge string, environment ...string) integrateJobRan {
	fixture.test.Helper()
	return fixture.runJob([]string{"--merge", merge, "--task", fixtureTask, "--message", "a module measured and gated"},
		environment...)
}

// keptSettings are the runner's variables that keep what an integrate job keeps across jobs in kept, as Shackler's
// runner hands them: its shared Go cache folder, kept's gocache, in `GOCACHE` and runnerSharedCacheVariable with no
// program, and its steward folder, runnerStewardCacheVariable, kept itself, which holds the replay store, the kept
// tree, the rerun record and the passed skips.
func keptSettings(kept string) []string {
	gocache := filepath.Join(kept, "gocache")
	return append(own_go_cache.Environment(nil, gocache), runnerSharedCacheVariable+"="+gocache,
		runnerStewardCacheVariable+"="+kept)
}

// fill runs verify --fill in the job's own tree, as Loom's cold fill runs it, at main unless environment names
// another commit.
func (fixture *integrateJobFixture) fill(environment ...string) integrateJobRan {
	fixture.test.Helper()
	return fixture.runJob([]string{"--fill", "--task", fixtureTask}, environment...)
}

// landedMain makes the merge Loom makes, of worktree a's head onto main, moves main to it, as a landing does, and puts
// that main in the history, as Loom's runner lays a cold fill's own commit there, so a fill runs at a main whose tip is
// a landing. It returns it.
func (fixture *integrateJobFixture) landedMain() string {
	fixture.test.Helper()
	merge := fixture.mergedOntoMain()
	fixture.git(fixture.repository, "update-ref", "refs/heads/main", merge)
	fixture.historyHolds(merge)
	return merge
}

// historyHolds puts commit in the history at refs/heads/merge, where Loom's runner lays what a job judges.
func (fixture *integrateJobFixture) historyHolds(commit string) {
	fixture.test.Helper()
	fixture.git(fixture.repository, "push", "-q", "--force", fixture.historyRepository(), commit+":refs/heads/merge")
}

// runJob runs verify with arguments in the job's own tree, which has no history, at main unless environment
// names another commit.
func (fixture *integrateJobFixture) runJob(arguments []string, environment ...string) integrateJobRan {
	fixture.test.Helper()
	job := exec.Command(fixture.wrapper, append([]string{"verify"}, arguments...)...)
	job.Dir = fixture.job
	job.Env = append(append(fixture.environment, integrateJobCommitVariable+"="+fixture.git(fixture.repository,
		"rev-parse", "main")), environment...)
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	job.Stdout, job.Stderr = &output, &errorOutput
	ran := integrateJobRan{}
	if runError := job.Run(); runError != nil {
		var exited *exec.ExitError
		if !errors.As(runError, &exited) {
			fixture.test.Fatal(runError)
		}
		ran.exit = exited.ExitCode()
	}
	ran.output, ran.errors = output.String(), errorOutput.String()
	lines := strings.Split(strings.TrimSpace(ran.output), "\n")
	ran.lastLine = lines[len(lines)-1]
	if integrated, found := strings.CutPrefix(ran.lastLine, "integrated "); found {
		ran.integrated = integrated
	}
	return ran
}

// arguments is what the stand-in bash was handed for kind, one a line, nil when that script never ran.
func (fixture *integrateJobFixture) arguments(kind string) []string {
	fixture.test.Helper()
	said := strings.TrimSuffix(string(readMaybeMissing(fixture.test, filepath.Join(fixture.replies,
		kind+".arguments"))), "\n")
	if said == "" {
		return nil
	}
	return strings.Split(said, "\n")
}

// landingSaid is what an integrate job's last lines say, as Loom's finisher reads them: the tree, the message, and the
// measurement's record, decoded, with its JSON as printed in written, nil when the job said `performance unchanged`.
type landingSaid struct {
	tree    string
	message string
	record  *performanceFile
	written string
}

// readLanding reads an integrate job's output as Loom's finisher does, failing the test when its lines aren't in order
// or its performance line is neither `unchanged` nor a record in padded base64 that reads (#6v8r4nn).
func readLanding(test *testing.T, output string) landingSaid {
	test.Helper()
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	// The steward library's lines for a person, each step's and the verb's, come before the landing's, which the
	// finisher reads by their marker.
	if first := slices.IndexFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, integrateJobMarker)
	}); first > 0 {
		lines = lines[first:]
	}
	begin := slices.Index(lines, integrateJobMarker+"message begin")
	end := slices.Index(lines, integrateJobMarker+"message end")
	if begin != 2 || end <= begin || end != len(lines)-2 {
		test.Fatalf("the landing's lines are out of order:\n%s", output)
	}
	tree, treeFound := strings.CutPrefix(lines[1], integrateJobMarker+"tree ")
	performance, performanceFound := strings.CutPrefix(lines[0], integrateJobMarker+"performance ")
	if !performanceFound || !treeFound || lines[len(lines)-1] != "integrated "+tree {
		test.Fatalf("the landing's lines don't read:\n%s", output)
	}
	said := landingSaid{tree: tree, message: strings.Join(lines[begin+1:end], "\n") + "\n"}
	if performance == "unchanged" {
		return said
	}
	contents, decodeError := base64.StdEncoding.DecodeString(performance)
	if decodeError != nil {
		test.Fatalf("the performance line holds no padded base64: %v\n%s", decodeError, output)
	}
	record := performanceFile{}
	if unmarshalError := json.Unmarshal(contents, &record); unmarshalError != nil {
		test.Fatalf("the performance line's record doesn't read: %v\n%s", unmarshalError, contents)
	}
	said.record, said.written = &record, string(contents)
	return said
}

// checkMergesOwnTree checks that the tree the integrate job said is the merge's own, with nothing written into it.
func (fixture *integrateJobFixture) checkMergesOwnTree(merge string, said landingSaid) {
	fixture.test.Helper()
	if tree := fixture.git(fixture.repository, "rev-parse", merge+"^{tree}"); said.tree != tree {
		fixture.test.Errorf("the integrate job said the tree %s, not the merge's %s", said.tree, tree)
	}
}

// A merge whose candidate is clean would integrate (#etpnnw1, #hnbb5vr): measured first, on a script handed no binary
// of main's since no baseline is named, then tested, then checked, all on the merge's tree laid from the history.
// Nothing is committed or pushed: the last lines carry the measurement's record, the tested tree is the merge's own
// (#6v8r4nn), main's old Performance.jsonc carried in it untouched, and the landing's message, `Land #<task>: <what>`
// with the gate's account, the measurement's note and every step's seconds, then `integrated <tree>`. The tests' script
// keeps no cache of the integrate job's own, never naming one, and with the runner's steward folder named it keeps the
// tests' Go cache there; either way it reads the integrate job's own mirrors. Every git the job starts is the one it
// says it found (#5wj23dd): its own reads and its packages', each through the stand-in, and both scripts carry that
// git's directory first on their path.
func TestAnIntegrateJobPassesAMergeAndSaysItsLanding(test *testing.T) {
	test.Parallel()
	for _, kept := range []bool{false, true} {
		named := map[bool]string{false: "no kept folders", true: "the runner's kept folders"}[kept]
		test.Run(named, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			planted := plantRecordFile(fixture.repositoryFixture)
			merge := fixture.merged()
			environment := []string{}
			cache := filepath.Join(test.TempDir(), "integrate cache")
			if kept {
				environment = append(environment, keptSettings(cache)...)
			}
			ran := fixture.integrateJob(merge, environment...)
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); calls !=
				"build\ntests\nmeasure\n" {
				test.Errorf("the scripts ran %q, want the build, the tests, then the measurement, last", calls)
			}
			if measured := fixture.arguments("measure"); len(measured) != 8 || measured[0] != merge ||
				measured[1] != fixture.reference || measured[6] != typescript_submodule.Path ||
				measured[7] != typescript_submodule.Path {
				test.Errorf("the measurement was handed %q, want the merge, the commit the reference's tag peels to, "+
					"the rounds and where each holds TypeScript, and no binary of main's", measured)
			}
			tested := fixture.arguments("tests")
			if len(tested) < 5 || tested[0] != merge || tested[1] != "" || tested[3] != typescript_submodule.Path ||
				!slices.Contains(tested[4:], "example.com/fixture/alpha") {
				test.Errorf("the tests' script was handed %q, want the merge, no pin, where it holds TypeScript, and "+
					"the packages the copied tree lists", tested)
			}
			script := string(readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script")))
			wantCache := macBoxTestsGoCacheHomeLine
			if kept {
				wantCache = "testsGoCacheHome='" + cache + "'"
			}
			// The gate box's run, but for its path, which puts the integrate job's git first (below).
			gate, gateError := withIntegrateJobGit(sharedBoxGate, sharedBoxPathLine, fixture.gitStandIn)
			if gateError != nil {
				test.Fatal(gateError)
			}
			if !strings.Contains(script, "\n"+wantCache+"\n") || strings.Contains(script, "integrateCache") ||
				!strings.HasSuffix(script, gate) {
				test.Errorf(
					"the tests' script doesn't keep %s, names a cache of the job's own, or isn't the gate box's:"+
						"\n%.600s",
					wantCache,
					script,
				)
			}
			// The tests run as the integrate job's, kept folders or none, so the gate reads the module set Loom laid
			// for the job offline.
			if !strings.Contains(script, "\n"+integrateJobSetting+"\n") ||
				strings.Contains(script, "\n"+integrateJobLine+"\n") {
				test.Errorf("the tests' script doesn't say it is the integrate job's:\n%.600s", script)
			}
			// cohere on the tree runs as the gate's does, every language, Swift among them.
			if checked := string(readMaybeMissing(test, fixture.cohereArguments)); checked !=
				strings.Join(gateCohereArguments, "\n")+"\n" {
				test.Errorf("cohere on the tree was handed %q, want the gate's %q", checked, gateCohereArguments)
			}
			// The measurement runs as the integrate job's, so it reads the module set Loom laid for the job.
			measuring := string(readMaybeMissing(test, filepath.Join(fixture.replies, "measure.script")))
			if !strings.Contains(measuring, "\n"+integrateJobSetting+"\n") || strings.Contains(measuring,
				"\n"+integrateJobLine+"\n") {
				test.Errorf("the measurement's script doesn't say it is the integrate job's:\n%.600s", measuring)
			}
			first := "export PATH=" + shellQuoted(filepath.Dir(fixture.gitStandIn)+":")
			for _, row := range []struct{ kind, script, line string }{
				{"tests", script, sharedBoxPathLine},
				{"measure", measuring, performancePathLine},
			} {
				if strings.Contains(row.script, "\n"+row.line+"\n") || !strings.Contains(row.script,
					"\n"+first+strings.TrimPrefix(row.line, "export PATH=")+"\n") {
					test.Errorf(
						"the %s script's path doesn't put the integrate job's git first:\n%s",
						row.kind,
						row.script,
					)
				}
			}
			if want := "steward: verify runs the git at " + fixture.gitStandIn + "\n"; !strings.
				HasPrefix(ran.errors, want) {
				test.Errorf("the integrate job doesn't open with %q:\n%s", want, ran.errors)
			}
			said := readLanding(test, ran.output)
			// The integrate job's own read and its package's listing.
			called := string(readMaybeMissing(test, fixture.gitCalls))
			for _, want := range []string{"rev-list --parents -n 1 " + merge + "\n", "ls-files --stage -z\n"} {
				if !strings.Contains(called, want) {
					test.Errorf(
						"the integrate job's git wasn't asked %q, so another git ran it; it was asked:\n%s",
						want,
						called,
					)
				}
			}
			fixture.checkMergesOwnTree(merge, said)
			if said.record == nil {
				test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
			}
			checkMeasuredRecord(test, *said.record, merge, fixture.git(fixture.repository, "rev-parse", "main"),
				fixture.reference)
			if kept := fixture.git(fixture.repository, "rev-parse", said.tree+":Performance.jsonc"); kept != planted {
				test.Errorf("the tested tree's Performance.jsonc is %s, not the %s main held", kept, planted)
			}
			for _, want := range []string{
				"Land #" + fixtureTask + ": a module measured and gated\n\n",
				"Gated by steward verify on Shackler in ",
				// The checks that read no test run before the tests (#1j7qd09), and the landing says them in that
				// order.
				": go vet, cohere on the tree, 0 findings and no gaps, go test of the module on Shackler (" +
					runtime.GOOS + "/" + runtime.GOARCH + ", 3 packages, shared uid, ",
				"Measured on Shackler: " + noBaselineNote + ".",
				"Steps: preflight ",
			} {
				if !strings.Contains(said.message, want) {
					test.Errorf("the landing's message lacks %q:\n%s", want, said.message)
				}
			}
			for _, step := range []string{"preflight", "lay", "build", "vet", "self-check", "tests", "documentation",
				"swift-tests", "measure"} {
				if !strings.Contains(said.message, ", "+step+" ") &&
					!strings.Contains(said.message, "Steps: "+step+" ") {
					test.Errorf("the landing's message doesn't say the %s step's seconds:\n%s", step, said.message)
				}
			}
		})
	}
}

// An integrate job reads its note against the baseline performanceBaselineVariable holds, main's last landed record as
// Loom hands it, and prints its record on its last lines (#6v8r4nn): the stand-in's numbers, the merge
// as its commit, main as its parent, measured, and the baseline's commit as what it was read against. With no baseline
// the note says none was handed and the record names none, and a baseline that doesn't read, not base64, no JSON,
// JSON that names no commit, `{}` and `null`, or another schema, is said in the note, never fatal. Each way, the
// landing's tree is the merge's own and nothing is written into it.
func TestAnIntegrateJobPrintsItsRecordAgainstItsBaseline(test *testing.T) {
	test.Parallel()
	baseline := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	schemaTwo := baseline
	schemaTwo.Schema = 2
	encoded := func(json string) string {
		return performanceBaselineVariable + "=" + base64.StdEncoding.EncodeToString([]byte(json))
	}
	for _, row := range []struct {
		name, setting, against, note string
	}{
		{name: "a baseline", setting: baselineSetting(test, baseline), against: performancePreviousCommit,
			note: "against 11111111: cold root wall level (9800 ms, was 9850), user level (39200 ms, was 39000); " +
				"cold performance/2026-12-04 wall level (4100 ms, was 4100)"},
		{name: "no baseline", note: noBaselineNote},
		{name: "a baseline that isn't base64", setting: performanceBaselineVariable + "=not base64 at all",
			note: "the baseline record didn't read (not base64: illegal base64 data at input byte 3), so nothing is " +
				"compared"},
		{name: "a baseline that is no JSON", setting: encoded(`{"schema":`),
			note: "the baseline record didn't read (unexpected end of JSON input), so nothing is compared"},
		{name: "an empty object", setting: encoded(`{}`),
			note: "the baseline record didn't read (it names no commit), so nothing is compared"},
		{name: "null", setting: encoded(`null`),
			note: "the baseline record didn't read (it names no commit), so nothing is compared"},
		{name: "another schema", setting: baselineSetting(test, schemaTwo),
			note: "the baseline record didn't read (it is schema 2, not 4, which times its reference row at the tag " +
				"performance/2026-12-04), so nothing is compared"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			environment := []string{}
			if row.setting != "" {
				environment = append(environment, row.setting)
			}
			ran := fixture.integrateJob(merge, environment...)
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			said := readLanding(test, ran.output)
			fixture.checkMergesOwnTree(merge, said)
			if said.record == nil {
				test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
			}
			record := *said.record
			checkMeasuredRecord(test, record, merge, fixture.git(fixture.repository, "rev-parse", "main"),
				fixture.reference)
			if record.Against != row.against || strings.Contains(said.written, `"against"`) != (row.against != "") {
				test.Errorf("the record was read against %q, want %q:\n%s", record.Against, row.against, said.written)
			}
			if !strings.HasPrefix(record.Note, row.note) {
				test.Errorf("the note reads\n%s\nwant it to open\n%s", record.Note, row.note)
			}
			if !strings.Contains(said.message, "Measured on Shackler: "+record.Note+".") {
				test.Errorf("the landing's message doesn't say the note:\n%s", said.message)
			}
		})
	}
}

// A merge that builds the baseline's binary times nothing (#6ex523f): the script is handed the baseline's binary's
// sha256, says it built that very binary and stops before any run, and the integrate job writes a skipped record,
// measured false with no checks, saying it is the same binary as the baseline's record, and its landing says so, the
// tested tree the merge's own.
func TestAnIntegrateJobRecordsTheSameBinaryAsSkipped(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	baseline := sameBinaryPerformance(previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000)))
	fixture.reply("measure.run", performanceMarker+"tested COMMIT on darwin/arm64\n"+performanceMarker+"binary "+
		performanceFixtureBinary+"\n"+performanceSameBinaryMarker+"\n")
	merge := fixture.merged()
	ran := fixture.integrateJob(merge, baselineSetting(test, baseline))
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if measured := fixture.arguments("measure"); len(measured) != 9 || measured[8] != performanceFixtureBinary {
		test.Errorf("the measurement was handed %q, want the baseline's binary last", measured)
	}
	said := readLanding(test, ran.output)
	fixture.checkMergesOwnTree(merge, said)
	skipped := "the same binary as 11111111's record (sha256 " + performanceFixtureBinary[:12] + ")"
	if want := skipped + ", so not measured."; !strings.Contains(said.message, want) {
		test.Errorf("the landing's message doesn't say %q:\n%s", want, said.message)
	}
	if said.record == nil {
		test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
	}
	record, written := *said.record, said.written
	if record.Measured || record.Skipped != skipped || strings.Contains(written, `"checks"`) ||
		record.Commit != merge || record.Parent != fixture.git(fixture.repository, "rev-parse", "main") ||
		record.Against != performancePreviousCommit || record.Machine.Name != performanceBox ||
		record.Tools.Binary != performanceFixtureBinary || !strings.Contains(record.Tools.Cohere, ", darwin/arm64, ") {
		test.Errorf("the record isn't a skipped one of the same binary:\n%s", written)
	}
}

// A baseline the same-binary skip can't trust hands the script no binary, so a merge that builds that very binary is
// measured, never skipped (#6v8r4nn, the Go Square's review): a record that measured nothing, whether its box was
// loaded or quiet, since a skipped record keeps its own binary and trusting it would leave that binary with no numbers
// anywhere; a measured record from a box that wasn't quiet, as the seed a7867bf3 was at 12.57 on 16 cores; and a
// measured record from another box than Shackler. Each note says why it isn't compared.
func TestAnIntegrateJobMeasuresABinaryItsBaselineCantVouchFor(test *testing.T) {
	test.Parallel()
	level := sameBinaryPerformance(previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000)))
	busySkipped, quietSkipped, seedLoaded, otherBox := level, level, copiedRecord(level), level
	busySkipped.Measured, busySkipped.Checks, busySkipped.Machine.HeldQuiet = false, nil, false
	busySkipped.Machine.LoadBefore = []float64{8.75, 7.88, 16.96}
	busySkipped.Skipped = performanceBox + " wasn't quiet"
	quietSkipped.Measured, quietSkipped.Checks, quietSkipped.Skipped = false, nil, "nothing measured on a quiet box"
	seedLoaded.Machine = performanceMachine{Name: performanceBox, Cpu: "Apple M3 Max", Cores: 16,
		LoadBefore: []float64{12.57, 5.45, 3.33}, LoadAfter: []float64{11.46, 6.23, 3.74}, HeldQuiet: true}
	otherBox.Machine.Name = "Marin"
	for _, row := range []struct {
		name     string
		baseline performanceFile
		note     string
	}{
		{"a busy box's skipped record", busySkipped, "main's record at 11111111 measured nothing (Shackler wasn't " +
			"quiet), so nothing is compared"},
		{"a quiet box's record that measured nothing", quietSkipped, "main's record at 11111111 measured nothing " +
			"(nothing measured on a quiet box), so nothing is compared"},
		{
			"a record measured on a loaded box",
			seedLoaded,
			"main's record at 11111111 was measured on a box its record " +
				"doesn't show as quiet (her one-minute load 12.57 before and 11.46 after on 16 cores",
		},
		{"another box's record", otherBox, "measured on Shackler (Apple M2 Max, 12 cores), and main's at 11111111 " +
			"on Marin (Apple M2 Max, 12 cores): another machine, so not compared"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			ran := fixture.integrateJob(merge, baselineSetting(test, row.baseline))
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			if measured := fixture.arguments("measure"); len(measured) != 8 {
				test.Errorf("the measurement was handed %q, want no binary of the baseline's", measured)
			}
			said := readLanding(test, ran.output)
			if said.record == nil {
				test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
			}
			record := *said.record
			checkMeasuredRecord(test, record, merge, fixture.git(fixture.repository, "rev-parse", "main"),
				fixture.reference)
			if !strings.HasPrefix(record.Note, row.note) {
				test.Errorf("the note reads\n%s\nwant it to open\n%s", record.Note, row.note)
			}
		})
	}
}

// A measurement on a box that wasn't quiet records no numbers (#6ex523f, system_cohere's ruling): other processes
// using more than a quarter of her cores while the runs ran (#s7esk3t), or, when her sampler said nothing, her
// one-minute load over a quarter of her cores before, as J-ge4cc9w's 8.75 on Shackler's 16, or after, writes a skipped
// record, measured false with no checks, her load in it and never that she was held quiet, read against the baseline
// when there is one, and the landing says why and that a later landing measures. The library's record ends Measure
// Skipped saying so, and what Loom reads, the record on the landing's lines and the report line's NotQuiet, is as it
// was.
func TestAnIntegrateJobRecordsNothingFromABusyBox(test *testing.T) {
	test.Parallel()
	quiet := shacklerSays([]int64{9900, 9700, 9800})
	cpuSaid := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(performanceMarker) + `cpu every .*$`)
	if !cpuSaid.MatchString(quiet) {
		test.Fatal("the stand-in says no cpu line to replace")
	}
	loadBefore := func(said string) string {
		return strings.Replace(cpuSaid.ReplaceAllString(said, performanceMarker+"cpu every 2 "),
			"load before 0.89 0.91 1.28", "load before 8.75 7.88 16.96", 1)
	}
	loadedBefore := regexp.MustCompile(`^nothing was sampled of what ran during it \(iostat gave no report\), so her ` +
		`load before and after judge her: her one-minute load 8\.75 before and 1\.10 after on 12 cores, where a ` +
		`quiet box stays at or under 3\.00$`)
	for _, row := range []struct {
		name     string
		baseline bool
		// edit makes the stand-in's quiet output busy, and reason is what the skip says of her.
		edit   func(string) string
		reason *regexp.Regexp
	}{
		{"a baseline, loaded before, nothing sampled", true, loadBefore, loadedBefore},
		{"no baseline, loaded before, nothing sampled", false, loadBefore, loadedBefore},
		{"others beside the runs", false, func(said string) string {
			return cpuSaid.ReplaceAllString(said, performanceMarker+"cpu every 2"+strings.Repeat(" 10", 51))
		}, regexp.MustCompile(`^other processes used [0-9]+\.[0-9]{2} of her 12 cores on average while it ran, ` +
			`where a quiet box gives them at most 3\.00$`)},
		{"nothing sampled, loaded after", false, func(said string) string {
			return strings.Replace(cpuSaid.ReplaceAllString(said, performanceMarker+"cpu every 2 "),
				"load after 1.10 0.95 1.27", "load after 9.40 6.12 3.30", 1)
		}, regexp.MustCompile(`^nothing was sampled of what ran during it \(iostat gave no report\), so her load ` +
			`before and after judge her: her one-minute load 0\.89 before and 9\.40 after on 12 cores, where a quiet ` +
			`box stays at or under 3\.00$`)},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			environment, against := []string{}, ""
			if row.baseline {
				environment = append(environment, baselineSetting(test, previousPerformance(test,
					performancePreviousCommit, performanceBox, performanceSpreadOf(9850, 9600, 10000),
					performanceSpreadOf(39000, 38000, 40000))))
				against = performancePreviousCommit
			}
			busy := row.edit(quiet)
			if busy == quiet {
				test.Fatal("the row changed nothing of the stand-in's output")
			}
			fixture.reply("measure.run", busy)
			merge := fixture.merged()
			ran := fixture.integrateJob(merge, environment...)
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			said := readLanding(test, ran.output)
			fixture.checkMergesOwnTree(merge, said)
			if said.record == nil {
				test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
			}
			record, written := *said.record, said.written
			reason, found := strings.CutPrefix(record.Skipped, performanceBox+" wasn't quiet, ")
			if !found || !row.reason.MatchString(reason) {
				test.Errorf(
					"the record skipped %q, want %s wasn't quiet, %s",
					record.Skipped,
					performanceBox,
					row.reason,
				)
			}
			if want := "Not measured: " + record.Skipped + ", so "; !strings.Contains(said.message, want) {
				test.Errorf("the landing's message doesn't say %q:\n%s", want, said.message)
			}
			if record.Measured || strings.Contains(written, `"checks"`) || strings.Contains(written, `"heldQuiet"`) ||
				record.Machine.Cores != 12 || record.Against != against || record.Commit != merge {
				test.Errorf("the record isn't a skipped one of a busy box:\n%s", written)
			}
			// The library's record says Measure Skipped with the record's reason, as the contract's busy box is,
			// while the report line Loom reads says NotQuiet, as the landing's lines carry the record (#pxdcbdv).
			_, ends := fixture.stepEnds(ran)
			measured := slices.IndexFunc(ends, func(ended report.StepEnded) bool { return ended.Name == "Measure" })
			if measured < 0 || ends[measured].Outcome != report.StepSkipped || ends[measured].Reason == nil ||
				*ends[measured].Reason != record.Skipped {
				test.Errorf("the library's record doesn't end Measure Skipped saying %q: %+v", record.Skipped, ends)
			}
			if _, keys := readReportLine(test, ran.errors); string(keys["measured"]) != `"NotQuiet"` {
				test.Errorf("the report line says measured %s, want NotQuiet", keys["measured"])
			}
		})
	}
}

// A measurement whose own build and runs load her keeps its numbers (#s7esk3t, #x9a988v): her one-minute load reads
// mostly her own build before, about 16 on 16 cores after J-3sh86rd's, and her own runs after, 8.82 on J-003q17n, so
// loads past a quarter of her cores, her samples saying only half a core of others, are measured and held quiet.
func TestAnIntegrateJobMeasuresABoxItsOwnRunsLoaded(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	loaded := strings.Replace(strings.Replace(shacklerSays([]int64{9900, 9700, 9800}), "load after 1.10 0.95 1.27",
		"load after 9.40 6.12 3.30", 1), "load before 0.89 0.91 1.28", "load before 8.75 7.88 16.96", 1)
	fixture.reply("measure.run", loaded)
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	said := readLanding(test, ran.output)
	if said.record == nil || !said.record.Measured || said.record.Checks == nil || !said.record.Machine.HeldQuiet {
		test.Fatalf("a measurement its own runs loaded kept no numbers:\n%s", said.written)
	}
}

// A red test refuses: the integrate job names the test and its output, exits 1, and says no landing, so the record
// the measurement made, printed only on the landing's lines once the checks pass, is printed nowhere (#6v8r4nn).
func TestAnIntegrateJobRefusesARedTestNamingIt(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 || ran.integrated != "" || strings.Contains(ran.output, integrateJobMarker) {
		test.Fatalf("the integrate job exited %d and said %q, want 1 and no landing:\n%s", ran.exit, ran.output,
			ran.errors)
	}
	for _, want := range []string{"Shackler's tests on", "failed, so nothing landed",
		"example.com/fixture/alpha TestPlantedFailure", "planted: it fails", "verify step tests refused in ",
		"verify refused after "} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
		}
	}
}

// A merge that changes Swift's own paths, the Swift package and the Swift files of command/cohere and release's
// dispatch and packaging, passes the preflight to be laid like any other (#je1r32a): its Swift is judged by the tests
// that build cohere-swift from the laid set, as every change's is.
func TestAnIntegrateJobCopiesAMergeChangingSwiftsOwnPaths(test *testing.T) {
	test.Parallel()
	for _, changed := range []string{"swift_language/Package.swift", "command/cohere/swift_binary.go",
		"internal/release/dispatch/swift.go", "internal/release/packaging/swift_package.go"} {
		test.Run(changed, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			worktree := fixture.worktree("a")
			writeFixtureFile(test, filepath.Join(worktree, filepath.FromSlash(changed)), "// a Swift change\n")
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a Swift change"))
			// The fixture scripts no measurement, so the job stops there: what matters is that it got past the
			// preflight and laid the merge.
			ran := fixture.integrateJob(fixture.merged())
			if fixture.stepEnd(ran, "Preflight").Outcome != report.StepPassed ||
				fixture.stepEnd(ran, "Lay").Outcome != report.StepPassed {
				test.Fatalf("a merge changing %s didn't pass the preflight to be copied:\n%s", changed, ran.errors)
			}
		})
	}
}

// swiftResolvedFixture is the bytes the fixture's candidate commits as its swiftResolvedFile, and
// swiftResolvedFixtureSha their sha256, which names the laid set a job looks for.
const (
	swiftResolvedFixture    = "{\n  \"pins\" : [ ],\n  \"version\" : 3\n}\n"
	swiftResolvedFixtureSha = "9766d84082ec78efaad906c00fe34f499624de4a0e84650a870798aa1b20dcad"
)

// withSwiftPackage commits a swiftResolvedFile, swiftResolvedFixture, on worktree a's head, so what the job judges has
// a Swift package to build, and returns a root of laid sets, holding the one it names when laid, which the job is
// pointed at.
func (fixture *integrateJobFixture) withSwiftPackage(installed bool) string {
	fixture.test.Helper()
	worktree := fixture.worktree("a")
	writeFixtureFile(fixture.test, filepath.Join(worktree, filepath.FromSlash(swiftResolvedFile)), swiftResolvedFixture)
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a Swift package"))
	root := fixture.test.TempDir()
	if installed {
		if makeError := os.MkdirAll(filepath.Join(root, swiftResolvedFixtureSha, "scratch", "checkouts"),
			0o755); makeError != nil {
			fixture.test.Fatal(makeError)
		}
	}
	fixture.environment = append(fixture.environment, integrateJobSwiftResolvedVariable+"="+root)
	return root
}

// An integrate job whose tree holds a Swift package names the set laid for its Package.resolved, by that file's
// sha256, to every child it starts (#je1r32a): the build, the measurement, the tests' script and cohere on the tree
// each run with release.SwiftResolvedVariable naming it, so each SwiftPM build of theirs builds offline from it. A fill
// names it as an integration does, since its tests build cohere-swift too. The fixture's own file is hashed here, so
// the sha it is laid under is the one the bytes hash to.
func TestAnIntegrateJobNamesTheInstalledSwiftSetToItsChildren(test *testing.T) {
	test.Parallel()
	digest := sha256.Sum256([]byte(swiftResolvedFixture))
	if sha := hex.EncodeToString(digest[:]); sha != swiftResolvedFixtureSha {
		test.Fatalf("the fixture's %s hashes to %s, and swiftResolvedFixtureSha says %s", swiftResolvedFile, sha,
			swiftResolvedFixtureSha)
	}
	for _, fill := range []bool{false, true} {
		test.Run(map[bool]string{false: "a merge", true: "a fill"}[fill], func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			set := filepath.Join(fixture.withSwiftPackage(true), swiftResolvedFixtureSha)
			children := map[string]string{"the tests' script": filepath.Join(fixture.replies, "tests.swift"),
				"the build":          filepath.Join(fixture.replies, "build.swift"),
				"cohere on the tree": fixture.cohereSwiftResolved}
			var ran integrateJobRan
			if fill {
				fixture.landedMain()
				ran = fixture.fill()
				// A fill runs no cohere on the tree (goVerdictsOnly), so that child is an integration's alone.
				delete(children, "cohere on the tree")
			} else {
				ran = fixture.integrateJob(fixture.merged())
				children["the measurement"] = filepath.Join(fixture.replies, "measure.swift")
			}
			if ran.exit != 0 {
				test.Fatalf("the job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			for child, recorded := range children {
				if named := string(readMaybeMissing(test, recorded)); named != set {
					test.Errorf("%s ran with %s=%q, want the set %s", child, release.SwiftResolvedVariable, named,
						set)
				}
			}
			if want := "verify builds cohere-swift from the installed set " +
				set +
				"\n"; !strings.Contains(ran.errors,
				want) {
				test.Errorf("the job doesn't say %q:\n%s", want, ran.errors)
			}
		})
	}
}

// An integrate job whose tree's Package.resolved has no set laid for it refuses in the preflight, naming the file's
// sha256 and the place it looked, as Machines' lay owed and never a red of the merge (#je1r32a), before anything is
// laid, measured or tested: with no set, SwiftPM would reach for a network the job doesn't have.
func TestAnIntegrateJobRefusesATreeWithNoInstalledSwiftSet(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	root := fixture.withSwiftPackage(false)
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit, ran.lastLine,
			ran.errors)
	}
	for _, want := range []string{"no resolved set of cohere-swift's packages is installed at " +
		filepath.Join(root, swiftResolvedFixtureSha) + " for the merge's " + swiftResolvedFile + ", sha256 " +
		swiftResolvedFixtureSha, "Machines' install owes it (#je1r32a)", "never a red of this merge",
		"verify step preflight refused in "} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
		}
	}
	if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
		test.Errorf("a tree with no installed Swift set ran %q", calls)
	}
}

// A merge group's commit names its pull request and carries its title (#hq61wfg, Jobs' road as Loom ruled it), and the
// title becomes what landed: its `(#<task>)` dropped once it names the job's task, held to one line of letters, digits,
// spaces and pullRequestTitleAllowed, and cut at a word to fit the landing's subject. One that breaks a rule is refused
// naming the pull request's number and the rule, never the title's words, and a merge that isn't a group's is no title.
func TestAPullRequestsTitleIsWhatLandedHeldToTheSet(test *testing.T) {
	test.Parallel()
	merged := func(title string) string { return "Merge pull request #12 from system-inc/branch\n\n" + title + "\n" }
	long := strings.Repeat("words ", 20) + "end"
	for _, row := range []struct {
		name, message, want, refusal string
	}{
		{name: "a title naming the task", message: merged("Test audit: cohere's tests read only its own tree (#t1)"),
			want: "Test audit: cohere's tests read only its own tree"},
		{name: "letters beyond English", message: merged("Größe, naïve (1/2) a+b_c-d; e."),
			want: "Größe, naïve (1/2) a+b_c-d; e."},
		{name: "no merge group", message: "Merge a onto main\n"},
		{name: "a long title", message: merged(long + " (#t1)"), want: strings.TrimSpace(strings.Repeat("words ", 10))},
		{name: "another task", message: merged("a title (#t2)"),
			refusal: "pull request #12's title names a task that isn't #t1, the one this job judges"},
		{name: "a hash inside", message: merged("a title #t1 here"), refusal: "pull request #12's title holds a " +
			"character outside letters, digits, spaces and " + pullRequestTitleAllowed + " at byte 8, so it's " +
			"refused and its words aren't repeated"},
		{name: "a shell's expansion", message: merged("a $(title)"), refusal: "pull request #12's title holds a " +
			"character outside letters, digits, spaces and " + pullRequestTitleAllowed + " at byte 2, so it's " +
			"refused and its words aren't repeated"},
		{name: "a zero width space", message: merged("a\u200btitle"), refusal: "pull request #12's title holds a " +
			"character outside letters, digits, spaces and " + pullRequestTitleAllowed + " at byte 1, so it's " +
			"refused and its words aren't repeated"},
		{name: "a second line", message: merged("a title\nrm everything"),
			refusal: "pull request #12's merge carries 4 lines, not its subject, a blank line and its title, so its " +
				"title can't be read"},
		{name: "a task alone", message: merged("(#t1)"),
			refusal: "pull request #12's title says nothing beside its task"},
		{name: "a word too long", message: merged(strings.Repeat("w", 70)), refusal: "pull request #12's title " +
			"opens with a word too long for the landing's subject's 72 characters"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			title, refusal := pullRequestTitle(row.message, "t1")
			if title != row.want || refusal != row.refusal {
				test.Errorf("read %q refusing %q, want %q refusing %q", title, refusal, row.want, row.refusal)
			}
			if subject := "Land #t1: " + title; len([]rune(subject)) > subjectLimit {
				test.Errorf("the subject %q is %d characters, over %d", subject, len([]rune(subject)), subjectLimit)
			}
		})
	}
}

// A merge group's commit judged with no --message, as the PR road asks it, of a branch that brings several commits,
// lands with the pull request's title as what landed, where the branch's commits alone could say nothing.
func TestAnIntegrateJobWithNoMessageTakesThePullRequestsTitle(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "alpha", "second.go"), "package alpha\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a second commit"))
	candidate := fixture.git(worktree, "rev-parse", "HEAD")
	tree := strings.Fields(fixture.git(fixture.repository, "merge-tree", "--write-tree", "main", candidate))[0]
	merge := fixture.git(fixture.repository, "commit-tree", tree, "-p", "main", "-p", candidate, "-m",
		"Merge pull request #7 from system-inc/branch", "-m", "the census train, read whole (#"+fixtureTask+")")
	fixture.git(fixture.repository, "push", "-q", fixture.historyRepository(), merge+":refs/heads/merge")
	job := exec.Command(fixture.wrapper, "verify", "--merge", merge, "--task", fixtureTask)
	job.Dir = fixture.job
	job.Env = append(fixture.environment, integrateJobCommitVariable+"="+fixture.git(fixture.repository, "rev-parse",
		"main"))
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	job.Stdout, job.Stderr = &output, &errorOutput
	if runError := job.Run(); runError != nil {
		test.Fatalf("the integrate job failed: %v\n%s", runError, errorOutput.String())
	}
	subject := strings.SplitN(readLanding(test, output.String()).message, "\n", 2)[0]
	if want := "Land #" + fixtureTask + ": the census train, read whole"; subject != want {
		test.Errorf("the landing's subject is %q, want %q", subject, want)
	}
}

// The account counts the candidate's commits from main in the history Loom's runner laid, and names the pull request
// the merge group's commit names, so one line of the log holds the history to GitHub's count (#tbtmxpd). A pull request
// shaped like #30, a commit, main merged into its branch, then a commit, counts every commit GitHub lists for it, the
// merge of main among them and main's own commit not, here 4: the branch's two, the merge and the one after. A
// history cut at the merge of main counts what it holds, 2, so a runner that lays such a pull request short reads
// short.
func TestAnIntegrateJobCountsThePullRequestsCommitsInItsHistory(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	worktree := fixture.worktree("a")
	fixture.commit(fixture.repository, "main.txt")
	fixture.git(worktree, "merge", "-q", "--no-edit", "-m", "Merge main into a", "main")
	mergeOfMain := fixture.git(worktree, "rev-parse", "HEAD")
	fixture.commit(worktree, "after.txt")
	candidate := fixture.git(worktree, "rev-parse", "HEAD")
	tree := strings.Fields(fixture.git(fixture.repository, "merge-tree", "--write-tree", "main", candidate))[0]
	merge := fixture.git(fixture.repository, "commit-tree", tree, "-p", "main", "-p", candidate, "-m",
		"Merge pull request #30 from system-inc/branch", "-m", "a pull request that merged main (#"+fixtureTask+")")
	fixture.historyHolds(merge)
	main := fixture.git(fixture.repository, "rev-parse", "main")
	count := func(want string) {
		test.Helper()
		ran := fixture.runJob([]string{"--merge", merge, "--task", fixtureTask})
		if ran.exit != 0 {
			test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
		}
		line := integrateJobAccount + "history commits " + want + " from main " + shortCommit(main) + " to " +
			shortCommit(candidate) + ", rev-list --count in " + fixture.historyRepository() +
			", for pull request #30\n"
		if !strings.Contains(ran.errors, line) {
			test.Errorf("the account doesn't say %q:\n%s", line, ran.errors)
		}
	}
	count("4")
	writeFixtureFile(test, filepath.Join(fixture.historyRepository(), "shallow"), mergeOfMain+"\n")
	count("2")
}

// An integrate job with no history to read its merge from refuses before anything is laid, saying so (#tbtmxpd): one
// whose LOOM_JOB_HISTORY is unset, and one whose history holds no cohere.git. No scratch is made, and no script runs.
func TestAnIntegrateJobWithNoHistoryRefusesBeforeAnythingIsCopied(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// empty names a history directory holding nothing, and unset names none.
		empty bool
		want  string
	}{
		{name: "unset", want: integrateJobHistoryVariable + " is unset, so nothing is copied"},
		{name: "a history holding no cohere.git", empty: true, want: "holding cohere.git, so verify has no " +
			"history to read its merge from, and nothing is copied"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			merge := fixture.merged()
			named := fixture.environment
			fixture.environment = make([]string, 0, len(named)+1)
			for _, variable := range named {
				if !strings.HasPrefix(variable, integrateJobHistoryVariable+"=") {
					fixture.environment = append(fixture.environment, variable)
				}
			}
			if row.empty {
				fixture.environment = append(fixture.environment, integrateJobHistoryVariable+"="+test.TempDir())
			}
			ran := fixture.integrateJob(merge)
			if ran.exit != 1 || ran.integrated != "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
					ran.lastLine, ran.errors)
			}
			if !strings.Contains(ran.errors, row.want) || strings.Contains(ran.errors, integrateJobAccount+"start ") {
				test.Errorf("the integrate job doesn't say %q before any step:\n%s", row.want, ran.errors)
			}
			if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); !errors.Is(statError,
				os.ErrNotExist) {
				test.Errorf("the integrate job copied into its scratch with no history (%v)", statError)
			}
			if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
				test.Errorf("an integrate job with no history ran %q", calls)
			}
		})
	}
}

// A merge its history doesn't hold refuses in the preflight, saying the history holds no such merge, though the
// house's mirrors hold it: the merge is read from the history alone, so the house's objects, which the job's own
// cohere.git borrows after the history's for the measurement's reference (integrateJobHouseMirrors), never vouch for a
// merge the runner didn't lay. Nothing is laid, measured or tested.
func TestAnIntegrateJobRefusesAMergeItsHistoryLacks(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	merge := fixture.mergedOntoMain()
	fixture.git(fixture.repository, "push", "-q", fixture.historyRepository(), "main:refs/heads/main")
	house := filepath.Join(fixture.house, "cohere.git")
	fixture.git(fixture.repository, "init", "-q", "--bare", house)
	fixture.git(fixture.repository, "push", "-q", house, merge+":refs/heads/merge")
	ran := fixture.integrateJob(merge)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit, ran.lastLine,
			ran.errors)
	}
	for _, want := range []string{fixture.historyRepository() + " holds no merge " + merge + " of two parents",
		"verify step preflight refused in "} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
		}
	}
	if !fixture.stepFailed(ran, "Preflight") {
		test.Errorf("the integrate job's report doesn't end Preflight Failed:\n%s", ran.errors)
	}
	if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
		test.Errorf("a merge the history never held ran %q", calls)
	}
	alternates := string(readMaybeMissing(test, filepath.Join(fixture.home, integrateJobScratch, "mirrors",
		"cohere.git", "objects", "info", "alternates")))
	if want := filepath.Join(fixture.historyRepository(), "objects") + "\n" + filepath.Join(house, "objects") +
		"\n"; alternates != want {
		test.Errorf("the job's cohere.git borrows %q, want the history's objects, then the house's: %q", alternates,
			want)
	}
}

// The merge's TypeScript is laid at the pin it records (#tbtmxpd): a pin the merge moves from the history's
// TypeScript.git, which holds it alone, and a pin it doesn't move from the TypeScript the runner laid in the job's own
// tree at main's pin, whose `.git` is a directory, a file naming one, or a worktree's file whose commondir names its
// repository. The house's TypeScript mirror is borrowed only when the job's own tree laid none, so here it never is.
func TestAnIntegrateJobCopiesTheMergesTypeScriptPin(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		moved bool
		// copiedGit is the shape of the job's own TypeScript's `.git`: a directory, a file, or a worktree's file.
		copiedGit string
	}{
		{name: "a moved pin, held in the history", moved: true, copiedGit: "directory"},
		{name: "main's pin, the job's own .git a directory", copiedGit: "directory"},
		{name: "main's pin, the job's own .git a file", copiedGit: "file"},
		{name: "main's pin, the job's own .git a worktree's", copiedGit: "worktree"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			if makeError := os.MkdirAll(filepath.Join(fixture.house, "TypeScript.git", "objects"),
				0o755); makeError != nil {
				test.Fatal(makeError)
			}
			source := filepath.Join(test.TempDir(), "TypeScript")
			writeFixtureFile(test, filepath.Join(source, "README.md"), "main's TypeScript\n")
			fixture.git(filepath.Dir(source), "init", "-q", "-b", "main", source)
			fixture.git(source, "add", ".")
			fixture.git(source, "commit", "-q", "-m", "main's TypeScript")
			mainPin := fixture.git(source, "rev-parse", "HEAD")
			copied := filepath.Join(fixture.job, filepath.FromSlash(typescript_submodule.Path))
			switch row.copiedGit {
			case "directory":
				fixture.git(fixture.job, "clone", "-q", source, copied)
			case "file":
				if makeError := os.MkdirAll(filepath.Join(fixture.job, "modules"), 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				fixture.git(fixture.job, "clone", "-q", "--separate-git-dir", filepath.Join(fixture.job, "modules",
					"TypeScript"), source, copied)
				// A submodule's file names its git directory relative to the checkout.
				writeFixtureFile(test, filepath.Join(copied, ".git"), "gitdir: ../../modules/TypeScript\n")
			case "worktree":
				fixture.git(source, "worktree", "add", "-q", "--detach", copied, mainPin)
			}
			fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo",
				"160000,"+mainPin+","+typescript_submodule.Path)
			fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at main's pin"))
			worktree := fixture.worktree("a")
			fixture.git(worktree, "rebase", "-q", "main")
			want := mainPin
			if row.moved {
				moved := filepath.Join(test.TempDir(), "moved")
				writeFixtureFile(test, filepath.Join(moved, "README.md"), "the merge's TypeScript\n")
				fixture.git(filepath.Dir(moved), "init", "-q", "-b", "main", moved)
				fixture.git(moved, "add", ".")
				fixture.git(moved, "commit", "-q", "-m", "the merge's TypeScript")
				want = fixture.git(moved, "rev-parse", "HEAD")
				typeScript := filepath.Join(fixture.history, "TypeScript.git")
				fixture.git(fixture.history, "init", "-q", "--bare", typeScript)
				fixture.git(moved, "push", "-q", typeScript, "HEAD:refs/heads/main")
				fixture.git(worktree, "update-index", "--cacheinfo", "160000,"+want+","+typescript_submodule.Path)
				fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("TypeScript moved"))
			}
			// The fixture scripts no measurement, so the job stops there: what matters is that it laid the merge.
			ran := fixture.integrateJob(fixture.merged())
			if fixture.stepEnd(ran, "Lay").Outcome != report.StepPassed {
				test.Fatalf("the integrate job didn't copy the merge:\n%s", ran.errors)
			}
			tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
			if at := fixture.git(filepath.Join(tree, filepath.FromSlash(typescript_submodule.Path)), "rev-parse",
				"HEAD"); at != want {
				test.Errorf("the merge's TypeScript is at %s, want the pin %s", at, want)
			}
			alternates := string(readMaybeMissing(test, filepath.Join(fixture.home, integrateJobScratch, "mirrors",
				"TypeScript.git", "objects", "info", "alternates")))
			if strings.Contains(alternates, fixture.house) {
				test.Errorf("the job's TypeScript.git borrows the house's though its own was copied:\n%s", alternates)
			}
		})
	}
}

// The history's shallow file, where its commits stop (Machines' layout on #tbtmxpd), is carried into the job's own
// cohere.git, which borrows the history's objects, so the tests step's fetch of the merge stops where the history does;
// and a history with none leaves the kept repository with none, whatever an earlier job left there.
func TestAnIntegrateJobCarriesItsHistorysShallowFile(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	main := fixture.git(fixture.repository, "rev-parse", "main")
	shallow := filepath.Join(fixture.historyRepository(), "shallow")
	writeFixtureFile(test, shallow, main+"\n")
	carried := filepath.Join(fixture.home, integrateJobScratch, "mirrors", "cohere.git", "shallow")
	if ran := fixture.integrateJob(merge); ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	if said := string(readMaybeMissing(test, carried)); said != main+"\n" {
		test.Errorf("the job's cohere.git holds the shallow file %q, want the history's %q", said, main+"\n")
	}
	if removeError := os.Remove(shallow); removeError != nil {
		test.Fatal(removeError)
	}
	if ran := fixture.integrateJob(merge); ran.exit != 0 {
		test.Fatalf("the integrate job exited %d the second time:\n%s", ran.exit, ran.errors)
	}
	if _, statError := os.Stat(carried); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("a history with no shallow file left the job's cohere.git with one: %v", statError)
	}
}

// A merge whose first parent isn't the commit the job runs at refuses before anything is laid, measured or tested:
// its code wouldn't be the main it judges.
func TestAnIntegrateJobRefusesAMergeOntoAnotherMain(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	merge := fixture.merged()
	elsewhere := fixture.git(fixture.worktree("b"), "rev-parse", "HEAD")
	ran := fixture.integrateJob(merge, integrateJobCommitVariable+"="+elsewhere)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit, ran.lastLine,
			ran.errors)
	}
	if want := "and this job runs at " + shortCommit(elsewhere); !strings.Contains(ran.errors, want) {
		test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
	}
	if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
		test.Errorf("a merge onto another main ran %q", calls)
	}
}

// The gate's Go cache (#s50bcnr), sharedBoxGate run for real with bash against a planted toolchain: on a gate box, and
// in an integrate job whose runner names no cache, every go test carries -count=1 on a cache made empty for the job
// and gone after it. No go test in the gate's scripts spells -count=1 itself, so the one setting is what every go test
// reads. integrateJob says the run is the integrate job's, so set, go mod download and go mod verify read the module
// set `GOMODCACHE` names with `GOPROXY=off` and `GOSUMDB=off`, and unset, they read Go's default cache, the
// `GOMODCACHE` named never read. The runner's declared Go cache, its layer as `GOCACHE` and its `GOCACHEPROG`
// (#e94a6r4), is what an integrate job tests on when its runner declares one, with no -count=1 and its layer left in
// place, and anywhere else the two are never read: a gate box's job runs on an empty cache of its own with no cache
// program. So is the one folder the runner shares across every integrate job (#ntrewm3), `GOCACHE` with
// runnerSharedCacheVariable naming the same path, read in place and kept; a shared name that isn't `GOCACHE`, or one
// outside an integrate job, is never read. The script holds no cache of the integrate job's own to choose.
func TestTheIntegrateJobsCacheIsKeptAndDropsCountOne(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	if count := strings.Count(sharedBoxGate, "-count=1"); count != 1 || strings.Contains(sharedBoxShards, "-count=1") {
		test.Errorf("the gate's scripts spell -count=1 %d times, want once, in the cache's own setting", count)
	}
	if strings.Contains(sharedBoxGate, "integrateCache") || strings.Contains(macBoxScript, "integrateCache") {
		test.Error("the gate's scripts read integrateCache, a Go cache of the integrate job's own")
	}
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(plantedGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	digest := toolchainDigest(test, goroot)
	for _, row := range []struct {
		name                 string
		integrateJob, runner bool
		// shared is what runnerSharedCacheVariable names: the cache's own path, another or none; and verdict the
		// runner's verdict-cache program over a folder (#dbtrzt6): the cache's own, another, or Linux's form, or none.
		shared, verdict string
	}{
		{name: "a gate box"},
		{name: "an integrate job whose runner names no cache", integrateJob: true},
		{name: "an integrate job on the runner's declared cache", integrateJob: true, runner: true},
		{name: "a gate box whose account names a cache program", runner: true},
		{name: "an integrate job on the runner's shared cache", integrateJob: true, shared: "the cache"},
		{name: "an integrate job whose shared name isn't its cache", integrateJob: true, shared: "elsewhere"},
		{name: "a gate box whose account names a shared cache", shared: "the cache"},
		{name: "an integrate job on the shared cache through the verdict-cache program", integrateJob: true,
			shared: "the cache", verdict: "the cache"},
		{name: "an integrate job whose verdict-cache program owns another folder", integrateJob: true,
			shared: "the cache", verdict: "elsewhere"},
		{name: "an integrate job on Linux's verdict-cache form", integrateJob: true, shared: "the cache",
			verdict: "linux"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			log := filepath.Join(test.TempDir(), "asked")
			temporary := test.TempDir()
			integrateJob := ""
			if row.integrateJob {
				integrateJob = "1"
			}
			script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
				`integrateJob="$6"; shift 6` + "\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, "", integrateJob, "./...")
			installed := filepath.Join(test.TempDir(), "installed modules")
			layer := test.TempDir()
			gate.Dir = tree
			// The test's own process may run under a runner's cache program, so every row starts from none, and the
			// rows that are the runner's name a stand-in.
			gate.Env = append(own_go_cache.Environment(os.Environ(), layer), "GATE_LOG="+log, "TMPDIR="+temporary,
				"GOMODCACHE="+installed, "GOPROXY=https://proxy.example.com")
			program := ""
			switch {
			case row.runner:
				program = "loom-job-runner gocacheprog shared layer"
			case row.verdict == "the cache":
				program = "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + layer + " /notes"
			case row.verdict == "elsewhere":
				program = "/usr/local/sbin/loom-job-runner verdict-cache - --owned /elsewhere /notes"
			case row.verdict == "linux":
				program = "/usr/local/sbin/loom-job-runner verdict-cache - " + layer
			}
			if program != "" {
				gate.Env = append(gate.Env, "GOCACHEPROG="+program)
			}
			// An integrate job's script has named the tests' kept folder before this (macBoxTemporaryBlock).
			if row.integrateJob {
				gate.Env = append(gate.Env, own_go_cache.TestsGoCacheVariable+"=/the/kept/tests/cache")
			}
			switch row.shared {
			case "the cache":
				gate.Env = append(gate.Env, runnerSharedCacheVariable+"="+layer)
			case "elsewhere":
				gate.Env = append(gate.Env, runnerSharedCacheVariable+"="+test.TempDir())
			}
			output, gateError := gate.CombinedOutput()
			if gateError != nil {
				test.Fatalf("the gate failed: %v\n%s", gateError, output)
			}
			asked := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, log))), "\n")
			if len(asked) != 3 || !strings.HasPrefix(asked[2], "test test ") {
				test.Fatalf("the gate asked for %q, want go mod download, go mod verify and the module's tests", asked)
			}
			// The tests build with go test's own flags into go test's own cache wherever no program serves it, and
			// into the folder the job keeps beside it where one does (#m47c5vb).
			_, ranCache, _ := strings.Cut(asked[2], "| cache ")
			ranCache, _, _ = strings.Cut(ranCache, " empty ")
			wantTestsCache := ranCache
			if program != "" && row.integrateJob {
				wantTestsCache = "/the/kept/tests/cache"
			}
			if !strings.Contains(asked[2], "| goflags "+own_go_cache.TestsGoFlags+" | ") ||
				!strings.Contains(asked[2], "| tests cache "+wantTestsCache+" | goenv ") {
				test.Errorf("the tests ran %q, want the flags %q and the tests' cache %s", asked[2],
					own_go_cache.TestsGoFlags, wantTestsCache)
			}
			modules, said := " | modcache  | proxy  | sum database ", boxModulesMarker+
				"Go's default cache, from the proxy\n"
			if row.integrateJob {
				modules, said = " | modcache "+
					installed+
					" | proxy off | sum database off", boxModulesMarker+"the box's laid set at "+installed+
					", offline\n"
			}
			if asked[0] != "download"+modules || asked[1] != "verify"+modules ||
				!strings.Contains(string(output), said) {
				test.Errorf("the gate asked go mod for %q and %q, want each with %q, saying %q:\n%s", asked[0],
					asked[1], modules, said, output)
			}
			// An integrate job's run says the environment its tests start with, a path's value whole and any other's
			// only as a hash, and a gate box's says none of it (#ntrewm3).
			logHash := sha256.Sum256([]byte(log))
			environment := []string{boxEnvironmentMarker + "TMPDIR " + temporary + "\n",
				boxEnvironmentMarker + "GATE_LOG sha256 " + hex.EncodeToString(logHash[:])[:12] + "\n"}
			for _, want := range environment {
				if said := strings.Contains(string(output), want); said != row.integrateJob {
					test.Errorf("the run says %q %v, want %v:\n%s", want, said, row.integrateJob, output)
				}
			}
			if strings.Contains(string(output), boxEnvironmentMarker+"GATE_LOG "+log) {
				test.Errorf("the run says a variable's value that isn't a path:\n%s", output)
			}
			// Every program an integrate job's runner hands stays in force over its folder: the declared road's, and
			// the verdict-cache program, on the shared road when it owns that folder and the declared road when not.
			if program != "" && row.integrateJob {
				if strings.Contains(asked[2], "-count") || !strings.Contains(asked[2], "| cache "+layer+" empty yes "+
					"| cache program "+program+" |") {
					test.Errorf("the tests ran %q, want no -count on the runner's folder %s and its program %q",
						asked[2], layer, program)
				}
				if information, statError := os.Stat(layer); statError != nil || !information.IsDir() {
					test.Errorf("the gate removed the runner's layer %s: %v", layer, statError)
				}
				return
			}
			if row.shared == "the cache" && row.integrateJob {
				if strings.Contains(asked[2], "-count") || !strings.Contains(asked[2], "| cache "+layer+" empty yes ") {
					test.Errorf("the tests ran %q, want no -count on the runner's shared cache %s", asked[2], layer)
				}
				if information, statError := os.Stat(layer); statError != nil || !information.IsDir() {
					test.Errorf("the gate removed the runner's shared cache %s: %v", layer, statError)
				}
				return
			}
			if strings.Contains(asked[2], "| cache program loom-job-runner") {
				test.Errorf("outside an integrate job the tests ran %q, with the account's cache program", asked[2])
			}
			if entries := listMaybeMissing(test, temporary); len(entries) != 0 {
				test.Errorf("the gate left its empty cache behind: %v", entries)
			}
			// An integrate job's is one folder for every run of the job, a gate box's a new one each run
			// (TestAnIntegrateJobsBuildAndTestsNameOneGoCache).
			ownCache := "| cache " + temporary + "/cohere-gate-gocache."
			if row.integrateJob {
				ownCache = "| cache " + temporary + "/cohere-gate-gocache empty "
			}
			if !strings.Contains(asked[2], "test test -count=1 -timeout ") || !strings.Contains(asked[2], ownCache) ||
				!strings.Contains(asked[2], " empty yes ") {
				test.Errorf("the tests ran %q, want -count=1 on an empty cache of the job's own", asked[2])
			}
		})
	}
}

// The tests' temporary directory on a gate Mac, macBoxTemporaryBlock run for real with bash: a new one each run under
// the account's `TMPDIR`, while in an integrate job it is one path each run, emptied first, under the script's base, so
// go test's cache, which keys a test on the `TMPDIR` it read, replays across integrate jobs (J-5j0jbp5 replayed 73 of
// 438 with a new one each job). None is ever under /tmp, which an integrate job in Shackler's sandbox may not write
// (J-7dhfcty).
func TestTheIntegrateJobsTemporaryDirectoryIsOnePath(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's script is a bash script")
	if strings.Contains(macBoxTemporaryBlock, "/tmp/") {
		test.Errorf("the block names a fixed path under /tmp:\n%s", macBoxTemporaryBlock)
	}
	temporary := test.TempDir()
	base := filepath.Join(test.TempDir(), "scratch base")
	// testsCaches is the tests' Go cache each run named, by the temporary directory it made.
	testsCaches := map[string]string{}
	run := func(integrateJob string, testsGoCacheHome string) string {
		test.Helper()
		bash := exec.Command("bash", "-s")
		// A tests' cache the box's environment names is never the one an integrate job keeps, nor kept elsewhere.
		bash.Env = append(os.Environ(), "TMPDIR="+temporary, own_go_cache.TestsGoCacheVariable+"=/a/box/setting")
		bash.Stdin = strings.NewReader("set -euo pipefail\nrefuse() { echo \"refused $*\"; exit 1; }\nintegrateJob=" +
			integrateJob +
			"\ntestsGoCacheHome=" +
			shellQuoted(testsGoCacheHome) +
			"\nbase=" +
			shellQuoted(base) +
			"\n" +
			macBoxTemporaryBlock +
			"touch \"$gatetemp/left\"\necho \"$gatetemp\"\necho \"${" + own_go_cache.TestsGoCacheVariable +
			":-unset}\"\n")
		output, bashError := bash.CombinedOutput()
		if bashError != nil {
			test.Fatalf("the block failed: %v\n%s", bashError, output)
		}
		temporaryDirectory, testsCache, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
		testsCaches[temporaryDirectory] = testsCache
		return temporaryDirectory
	}
	if runner, again := run("1", ""), run("1", ""); runner != again ||
		runner != filepath.Join(base, "temporary") {
		test.Errorf("on the runner's cache the integrate jobs' temporary directories are %s and %s, want %s", runner,
			again, filepath.Join(base, "temporary"))
	} else if entries := listMaybeMissing(test, again); len(entries) != 1 {
		test.Errorf("on the runner's cache the second job found %d entries in its temporary directory, want only its"+
			" own", len(entries))
	}
	if cold, again := run("", ""), run("", ""); cold == again ||
		!strings.HasPrefix(cold, temporary+"/cohere-gate.") {
		test.Errorf("on a gate box the runs' temporary directories are %s and %s, want a new one each under %s",
			cold, again, temporary)
	}
	// The tests' Go cache an integrate job names sits beside its temporary directory, never in the one each job
	// empties, so the next job's tests read what this one's compiled; a gate box's run names none.
	for temporaryDirectory, testsCache := range testsCaches {
		want := "unset"
		if !strings.HasPrefix(filepath.Base(temporaryDirectory), "cohere-gate.") {
			want = filepath.Join(filepath.Dir(temporaryDirectory), macBoxTestsGoCache)
		}
		if testsCache != want {
			test.Errorf("the run whose temporary directory is %s named the tests' Go cache %s, want %s",
				temporaryDirectory, testsCache, want)
		}
	}
	// Handed the runner's steward folder, an integrate job keeps the tests' Go cache there, since the runner empties
	// the script's base before every job, and its temporary directory stays the one path under the base.
	steward := filepath.Join(test.TempDir(), "steward folder")
	if runner := run("1", steward); runner != filepath.Join(base, "temporary") {
		test.Errorf("with the steward folder the temporary directory is %s, want %s", runner,
			filepath.Join(base, "temporary"))
	} else if testsCache := testsCaches[runner]; testsCache != filepath.Join(steward, macBoxTestsGoCache) {
		test.Errorf("with the steward folder the tests' Go cache is %s, want %s", testsCache,
			filepath.Join(steward, macBoxTestsGoCache))
	}
}

// An integrate job's tests run in the tree the job laid and stamped by content (#ntrewm3), macBoxScript run for real
// with bash: handed that tree, it checks the tree's commit and its TypeScript's against the commit and the pin it was
// given and goes on in it to the toolchain check, which here finds no go, and never makes a checkout of its own under
// its scratch, whose files would carry the moment it wrote them. A laid tree at another commit, or whose TypeScript
// is at another pin, is refused in words, the scratch tree still never made. J-hy1ttx3 stamped its laid tree and
// tested a checkout of its own, 328 packages run and 110 replayed.
func TestAnIntegrateJobsTestsRunInTheTreeItCopied(test *testing.T) {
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
	tree := filepath.Join(directory, "copied")
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	git(directory, "init", "-q", "-b", "main", tree)
	git(tree, "add", ".")
	git(tree, "commit", "-q", "-m", "main")
	commit := git(tree, "rev-parse", "HEAD")
	typeScript := filepath.Join(tree, "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	git(tree, "init", "-q", "-b", "main", typeScript)
	git(typeScript, "add", ".")
	git(typeScript, "commit", "-q", "-m", "TypeScript")
	pin := git(typeScript, "rev-parse", "HEAD")
	noGo := filepath.Join(directory, "no-go")
	for _, row := range []struct {
		name, commit, pin, want string
	}{
		{"at the commit and the pin", commit, pin, "there is no go at " + noGo},
		{"at another commit", strings.Repeat("a", 40), pin, "the copied tree " + tree + " holds " + commit + ", not " +
			strings.Repeat("a", 40)},
		{"its TypeScript at another pin", commit, strings.Repeat("b", 40), "the copied tree's TypeScript holds " + pin +
			", not " + strings.Repeat("b", 40)},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			script, scriptError := replacedOnce(macBoxScript, macBoxCopiedTreeLine, "copiedTree="+shellQuoted(tree))
			if scriptError == nil {
				script, scriptError = replacedOnce(script, integrateJobLine, integrateJobSetting)
			}
			if scriptError != nil {
				test.Fatal(scriptError)
			}
			script = strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1)
			home := test.TempDir()
			bash := exec.Command("bash", "-s", "--", row.commit, row.pin, "", "TypeScript", "./...")
			bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(script)
			// Clipped, so each parallel row appends into an array of its own rather than the spare capacity they share.
			bash.Env = append(slices.Clip(environment), "HOME="+home)
			output, bashError := bash.CombinedOutput()
			if bashError == nil || !strings.Contains(string(output), sharedBoxRefusedMarker+row.want) {
				test.Errorf("the script didn't say %q (%v):\n%s", row.want, bashError, output)
			}
			scratchTree := filepath.Join(home, strings.TrimPrefix(macBoxScratch, "~/"), "tree")
			if _, statError := os.Stat(scratchTree); !errors.Is(statError, os.ErrNotExist) {
				test.Errorf("the script made a checkout of its own at %s: %v", scratchTree, statError)
			}
		})
	}
}

// The integrate job hands its tests' script the tree it laid (macBoxCopiedTreeLine), the one its lay stamped.
func TestAnIntegrateJobHandsItsTestsTheTreeItCopied(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	script := string(readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script")))
	want := "\ncopiedTree=" + shellQuoted(filepath.Join(fixture.home, integrateJobScratch, "tree")) + "\n"
	if !strings.Contains(script, want) || strings.Contains(script, "\n"+macBoxCopiedTreeLine+"\n") {
		test.Errorf("the tests' script doesn't name the copied tree %q:\n%s", want, script)
	}
}

// The account the Square rows (#ged8ew1), parsed from a fixture run's log: every step's start, and its seconds and the
// job's total under the marker, which Loom's job page builds its timeline from (JobSteps.ts), the runner's declared Go
// cache's layer before and after with the entries it gained, read from the entry count and said so, the packages that
// ran and replayed `(cached)` for the plain run and the -race run, and the free space and integrate path size before
// and after, each disk line with its own seconds.
func TestAnIntegrateJobsAccountLinesParse(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.cached", "example.com/fixture/alpha")
	layer := test.TempDir()
	writeFixtureFile(test, filepath.Join(layer, "kept-entry"), "entry\n")
	fixture.reply("tests.grows", filepath.Join(layer, "new-entry"))
	ran := fixture.integrateJob(fixture.merged(), append(own_go_cache.Environment(nil, layer),
		"GOCACHEPROG=loom-job-runner gocacheprog shared layer")...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	said := map[string]string{}
	marked := map[string]string{}
	for _, line := range strings.Split(ran.errors, "\n") {
		for opening, lines := range map[string]map[string]string{integrateJobAccount: said,
			integrateJobMarker: marked} {
			if rest, found := strings.CutPrefix(line, opening); found {
				fields := strings.Fields(rest)
				if len(fields) >= 2 {
					lines[fields[0]+" "+fields[1]] = rest
				}
			}
		}
	}
	for _, step := range []string{"preflight", "lay", "build", "measure", "tests", "vet", "rule-cpu", "isolation",
		"documentation", "self-check", "swift-tests"} {
		if said["start "+step] != "start "+step {
			test.Errorf("the account's %s step starts %q", step, said["start "+step])
		}
	}
	seconds := regexp.MustCompile(`^step [a-z-]+ [0-9]+\.[0-9]s$`)
	for _, step := range []string{"preflight", "lay", "build", "measure", "tests", "vet", "rule-cpu", "isolation",
		"documentation", "self-check", "swift-tests", "total"} {
		if !seconds.MatchString(marked["step "+step]) {
			test.Errorf("the marker's %s step reads %q", step, marked["step "+step])
		}
	}
	for _, ended := range fixture.readReport(ran).Objects {
		if step, isStep := ended.Object.(report.StepEnded); isStep && (step.Outcome != report.StepPassed ||
			step.Seconds < 0) {
			test.Errorf("the report's %s step ended %s in %v seconds", step.Name, step.Outcome, step.Seconds)
		}
	}
	for key, want := range map[string]*regexp.Regexp{
		"build cache": regexp.MustCompile(`^build cache gained 1 entries: compiled against cached is read from the ` +
			`entry count`),
		"packages tests":  regexp.MustCompile(`^packages tests 2 ran, 1 replayed \(cached\)$`),
		"packages -race":  regexp.MustCompile(`^packages -race (none run|[0-9]+ ran, 0 replayed \(cached\))$`),
		"disk before":     regexp.MustCompile(`^disk before integrate path [0-9]+ KiB, .* \(du -sk, [0-9.]+s\)$`),
		"disk after":      regexp.MustCompile(`^disk after integrate path [0-9]+ KiB, .* \(du -sk, [0-9.]+s\)$`),
		"measure skipped": nil,
	} {
		if want == nil {
			if said[key] != "" {
				test.Errorf("a measured job says %q", said[key])
			}
			continue
		}
		if !want.MatchString(said[key]) {
			test.Errorf("the account's %q line reads %q, want %s", key, said[key], want)
		}
	}
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^` + integrateJobAccount +
			`build cache before [0-9]+ KiB, 1 entries \(du -sk and a count, `),
		regexp.MustCompile(`(?m)^` + integrateJobAccount +
			`build cache after [0-9]+ KiB, 2 entries \(du -sk and a count, `),
		regexp.MustCompile(`(?m)^` + integrateJobAccount + `disk before free [0-9]+ KiB \(df -k, [0-9.]+s\)$`),
		regexp.MustCompile(`(?m)^` + integrateJobAccount + `disk after free [0-9]+ KiB \(df -k, [0-9.]+s\)$`),
	} {
		if !want.MatchString(ran.errors) {
			test.Errorf("the account doesn't match %s:\n%s", want, ran.errors)
		}
	}
}

// On the runner's declared Go cache (#e94a6r4), with no kept one, the account says it was the runner's, its layer and
// its program, and the layer's size before and after with the entries it gained, never the empty per-job sentence:
// J-k20kexn's fill ran on the runner's cache and its account said the cache was empty and removed. A runner that also
// names the layer as its shared cache, which no runner should, still has its tests run on the program's layer by the
// gate script, so the account says that too, never the shared cache (the Go Square's should on #ntrewm3).
func TestAnIntegrateJobsAccountNamesTheRunnersCache(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	layer := test.TempDir()
	writeFixtureFile(test, filepath.Join(layer, "kept-entry"), "entry\n")
	fixture.reply("tests.grows", filepath.Join(layer, "new-entry"))
	program := "loom-job-runner gocacheprog shared layer"
	ran := fixture.integrateJob(fixture.merged(), append(own_go_cache.Environment(nil, layer),
		"GOCACHEPROG="+program, runnerSharedCacheVariable+"="+layer)...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	for _, want := range []string{
		integrateJobAccount + "build cache the runner's declared Go cache, its layer " + layer + " and its program " +
			program + "\n",
		integrateJobAccount + "build cache gained 1 entries",
	} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
		}
	}
	if strings.Contains(ran.errors, "an empty per-job cache") {
		test.Errorf("the account on the runner's cache says the empty per-job one:\n%s", ran.errors)
	}
	if strings.Contains(ran.errors, "the runner's shared Go cache") {
		test.Errorf("the account on the program's layer says the shared cache:\n%s", ran.errors)
	}
}

// The account's test environment lines are the run's boxEnvironmentMarker lines without the marker, in order, and no
// other line of the run, a test's own output among them (#ntrewm3).
func TestTheTestEnvironmentIsTheRunsEnvironmentLines(test *testing.T) {
	test.Parallel()
	output := []byte(boxMarker + "abc on darwin/arm64\n" +
		boxEnvironmentMarker + "HOME /var/lib/loomjob/integrate/home\n" +
		`{"Action":"output","Output":"` + boxEnvironmentMarker + `PLANTED sha256 000000000000\n"}` + "\n" +
		boxEnvironmentMarker + "LOOM_JOB_ID sha256 4f2a9c81d0e3\n")
	want := []string{"HOME /var/lib/loomjob/integrate/home", "LOOM_JOB_ID sha256 4f2a9c81d0e3"}
	if got := testEnvironment(output); !slices.Equal(got, want) {
		test.Errorf("the test environment reads %q, want %q", got, want)
	}
}

// On the one Go cache the runner shares across every integrate job (#ntrewm3), `GOCACHE` with no program and the same
// path in runnerSharedCacheVariable, the account names it and says its size as the runner's trim at the start read it,
// found, after the trim and the entries removed, and never walks the folder itself, so no before and after line. A
// walk the runner stopped at its bound sets none of the three, and the account says the size wasn't read.
func TestAnIntegrateJobsAccountNamesTheSharedCache(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		figures  []string
		wantSize string
		// verdictCache serves the folder through the runner's verdict-cache program (#dbtrzt6), which the account
		// names on a line of its own.
		verdictCache bool
	}{
		{"its size read", []string{runnerSharedCacheBytesBeforeVariable + "=549755813888",
			runnerSharedCacheBytesVariable + "=412316860416", runnerSharedCacheRemovedVariable + "=81234"},
			"549755813888 bytes found, 412316860416 bytes after the runner's trim, 81234 entries removed", false},
		{"its walk stopped at its bound", nil,
			"not read: the runner's trim set " + runnerSharedCacheBytesBeforeVariable + `=""`, false},
		{"through the verdict-cache program", nil,
			"not read: the runner's trim set " + runnerSharedCacheBytesBeforeVariable + `=""`, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared := test.TempDir()
			writeFixtureFile(test, filepath.Join(shared, "kept-entry"), "entry\n")
			environment := append(own_go_cache.Environment(nil, shared), runnerSharedCacheVariable+"="+shared)
			program := "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + shared + " /notes"
			if row.verdictCache {
				environment = append(environment, "GOCACHEPROG="+program)
			}
			ran := fixture.integrateJob(fixture.merged(), append(environment, row.figures...)...)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			for _, want := range []string{
				integrateJobAccount + "build cache the runner's shared Go cache, " + shared + ", read and written in " +
					"place by every integrate job\n",
				integrateJobAccount + "build cache at start " + row.wantSize,
				"the runner's shared Go cache",
			} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
				}
			}
			for _, refused := range []string{"an empty per-job cache", "build cache before ", "build cache gained "} {
				if strings.Contains(ran.errors, refused) {
					test.Errorf("the account on the shared cache says %q:\n%s", refused, ran.errors)
				}
			}
			programSaid := integrateJobAccount + "build cache program the runner's verdict-cache program, " + program
			if said := strings.Contains(ran.errors, programSaid); said != row.verdictCache {
				test.Errorf("the account says %q %v, want %v:\n%s", programSaid, said, row.verdictCache, ran.errors)
			}
		})
	}
}

// An integrate job named no pool home hangs its pool from the job's own home, never the account's home in the system's
// user database, which in Shackler's sandbox is /var/empty, where the job can make nothing (J-5xseq90). The fixture
// names none here, as Loom's runner names none, so the job's own run takes its token from that pool: a proof's, since a
// Land and a Fill take the whole box and no token (boxIsTheRuns). Its pool's look at
// the Go cache is stamped as taken a minute ago, as privatePool stamps every other test's: a fresh pool is due a look,
// and the run's end would start the trim apart, which outlives the job and was still writing the pool when the test's
// cleanup removed it (J-s7f854a, #nxycmsy). So the job claims no look, leaving the stamp as it was.
func TestAnIntegrateJobsPoolHangsFromItsOwnHome(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	merge := fixture.merged()
	named := fixture.environment
	fixture.environment = make([]string, 0, len(named))
	for _, variable := range named {
		if !strings.HasPrefix(variable, homeVariable+"=") {
			fixture.environment = append(fixture.environment, variable)
		}
	}
	pool := filepath.Join(userCacheDirectoryIn(fixture.home), "cohere", "test-slots")
	if createDirectoryError := os.MkdirAll(pool, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	started := time.Now()
	if !claimCacheLook(pool, started.Add(-time.Minute)) {
		test.Fatalf("the job's pool %s couldn't stamp its look at the Go cache", pool)
	}
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	ran := fixture.runJob([]string{"--proof", merge, "--task", fixtureTask}, integrateJobCommitVariable+"="+candidate)
	if ran.exit != 0 {
		test.Fatalf("the proof exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if _, statError := os.Stat(filepath.Join(pool, "queue")); statError != nil {
		test.Errorf("the integrate job's run took no token from the pool under its home at %s: %v", pool, statError)
	}
	stamp, stampError := os.Stat(filepath.Join(pool, "gocache.checked"))
	if stampError != nil || !stamp.ModTime().Before(started) {
		test.Errorf("the integrate job claimed a look at the Go cache (%v), which starts a trim that outlives it",
			stampError)
	}
}

// An integrate job handed a laid module set in `GOMODCACHE` runs its own go commands offline (#5wj23dd): the test
// listing, go vet and every other go it starts run with `GOPROXY=off` and `GOSUMDB=off`, whatever the account set,
// since the job has no network to reach either. Handed none, they run as the account set them.
func TestAnIntegrateJobsGoReadsItsInstalledModulesOffline(test *testing.T) {
	test.Parallel()
	for _, installed := range []bool{false, true} {
		test.Run(map[bool]string{false: "no set installed", true: "a set installed"}[installed], func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			fixture.environment = append(withoutModuleCache(fixture.environment),
				"GOPROXY=https://proxy.example.com", "GOSUMDB=sum.golang.org")
			want := " | proxy https://proxy.example.com | sum database sum.golang.org"
			if installed {
				fixture.environment = append(fixture.environment, "GOMODCACHE="+test.TempDir())
				want = " | proxy off | sum database off"
			}
			ran := fixture.integrateJob(merge)
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			called := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, fixture.goCalls))), "\n")
			for _, asked := range []string{"list ", "vet "} {
				if !slices.ContainsFunc(called, func(line string) bool { return strings.HasPrefix(line, asked) }) {
					test.Errorf("the integrate job never ran go %s, so nothing here says how it ran:\n%s", asked,
						strings.Join(called, "\n"))
				}
			}
			for _, line := range called {
				if !strings.HasSuffix(line, want) {
					test.Errorf("a go the integrate job ran isn't under%s: %s", want, line)
				}
			}
		})
	}
}

// Each script the integrate job runs puts its git's directory first on its path (withIntegrateJobGit), quoted so bash
// reads a directory of any name back whole, and otherwise the path the script sets itself, which every other run of it
// keeps.
func TestTheIntegrateJobsScriptsPutItsGitFirstOnTheirPath(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the integrate job's scripts are bash scripts")
	git := filepath.Join(test.TempDir(), "the job's $git `dir`", "git")
	pathOf := func(line string) string {
		test.Helper()
		bash := exec.Command("bash", "-s")
		bash.Stdin = strings.NewReader("goroot=/goroot; node=/node\n" + line +
			"\nprintf '%s' \"$PATH\"\n")
		output, bashError := bash.CombinedOutput()
		if bashError != nil {
			test.Fatalf("bash: %v\n%s", bashError, output)
		}
		return string(output)
	}
	for _, row := range []struct{ name, script, line string }{
		{"the tests'", macBoxScript, sharedBoxPathLine},
		{"the measurement's", performanceScript, performancePathLine},
	} {
		replaced, replacedError := withIntegrateJobGit(row.script, row.line, git)
		if replacedError != nil {
			test.Errorf("%s script: %v", row.name, replacedError)
			continue
		}
		line, lineError := withIntegrateJobGit("\n"+row.line+"\n", row.line, git)
		if lineError != nil {
			test.Fatal(lineError)
		}
		line = strings.TrimSpace(line)
		if strings.Contains(replaced, "\n"+row.line+"\n") || !strings.Contains(replaced, "\n"+line+"\n") {
			test.Errorf("%s script keeps its own path line, or lacks the integrate job's:\n%s", row.name, replaced)
		}
		if got, want := pathOf(line), filepath.Dir(git)+":"+pathOf(row.line); got != want {
			test.Errorf("%s script's path is %q, want %q", row.name, got, want)
		}
	}
}
