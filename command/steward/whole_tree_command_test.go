//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// wholeTreeCommandMerge is a merge steward whole-tree is handed in these tests, a whole lowercase sha.
var wholeTreeCommandMerge = strings.Repeat("a", 40)

// wholeTreeCommandCheckout and wholeTreeCommandWork are a checkout and a work folder no disk holds, which resolve to
// themselves, so a place's refusal is judged by its spelling and the git a test hands alone.
const (
	wholeTreeCommandCheckout = "/nowhere-steward/checkout"
	wholeTreeCommandWork     = "/nowhere-steward/work"
)

// checkoutAt is a git that answers for a checkout whose top level is top and whose `HEAD` is head, and refuses
// anything else it is asked.
func checkoutAt(top string, head string) gitReader {
	return func(_ string, arguments ...string) (string, error) {
		switch strings.Join(arguments, " ") {
		case "rev-parse --show-toplevel":
			return top, nil
		case "rev-parse --verify HEAD^{commit}":
			return head, nil
		}
		return "", os.ErrInvalid
	}
}

// noLookup is an environment holding no variable.
func noLookup(string) (string, bool) { return "", false }

// steward whole-tree refuses a command line it can't run as asked before anything runs: a merge that isn't a whole
// lowercase sha, a store or work folder missing or not a whole path, a flag it doesn't take or one given twice, and
// --through-runner with no `LOOM_TEST_EXEC_FD` to hand the runner's test-exec.
func TestStewardWholeTreeRefusesACommandLineItCantRunAsAsked(test *testing.T) {
	test.Parallel()
	whole := []string{"--merge", wholeTreeCommandMerge, "--store", "/store", "--work", wholeTreeCommandWork}
	for _, refused := range [][]string{
		{"--store", "/store", "--work", wholeTreeCommandWork},
		{"--merge", strings.Repeat("A", 40), "--store", "/store", "--work", wholeTreeCommandWork},
		{"--merge", "abc123", "--store", "/store", "--work", wholeTreeCommandWork},
		{"--merge", wholeTreeCommandMerge, "--work", wholeTreeCommandWork},
		{"--merge", wholeTreeCommandMerge, "--store", "store", "--work", wholeTreeCommandWork},
		{"--merge", wholeTreeCommandMerge, "--store", "/store"},
		append(slices.Clone(whole), "--merge", wholeTreeCommandMerge),
		append(slices.Clone(whole), "--history", "/history"),
		append(slices.Clone(whole), "--store"),
		append(slices.Clone(whole), "--through-runner"),
	} {
		if _, parseError := parseWholeTreeCommand(refused, noLookup); parseError == nil {
			test.Errorf("steward whole-tree took %q", refused)
		}
	}
	options, parseError := parseWholeTreeCommand(whole, noLookup)
	if parseError != nil {
		test.Fatal(parseError)
	}
	if options.merge != wholeTreeCommandMerge || options.store != "/store" || options.work != wholeTreeCommandWork {
		test.Errorf("steward whole-tree read %+v from %q", options, whole)
	}
}

// Without --through-runner a due reader's binary runs itself, its wrapper the template's; with it, and
// `LOOM_TEST_EXEC_FD` set, the stage's exec prefix is the runner's test-exec, which every wrapper and so every key
// holds.
func TestStewardWholeTreeSetsTheExecPrefixFromItsFlag(test *testing.T) {
	test.Parallel()
	arguments := []string{"--merge", wholeTreeCommandMerge, "--store", "/store", "--work", wholeTreeCommandWork}
	direct, directError := parseWholeTreeCommand(arguments, noLookup)
	if directError != nil {
		test.Fatal(directError)
	}
	stage := wholeTreeCommandStage(direct, wholeTreeCommandCheckout, func(string) {
		// No line is said: the stage is only made.
	})
	if len(stage.execPrefix) != 0 || stage.wholeTreeWrapper() != strings.ReplaceAll(wholeTreeWrapperTemplate,
		"SUFFIX", wholeTreeBinarySuffix) {
		test.Errorf("without --through-runner the exec prefix is %q", stage.execPrefix)
	}
	if stage.tree != wholeTreeCommandCheckout || stage.merge != wholeTreeCommandMerge || stage.replay != "/store" ||
		stage.scratch != wholeTreeCommandWork {
		test.Errorf("the stage holds tree %s, merge %s, store %s and work %s", stage.tree, stage.merge, stage.replay,
			stage.scratch)
	}
	through, throughError := parseWholeTreeCommand(append(slices.Clone(arguments), "--through-runner"),
		func(name string) (string, bool) { return "3", name == testExecFdVariable })
	if throughError != nil {
		test.Fatal(throughError)
	}
	runnerStage := wholeTreeCommandStage(through, wholeTreeCommandCheckout, func(string) {
		// No line is said: the stage is only made.
	})
	if !slices.Equal(runnerStage.execPrefix, []string{"/usr/local/sbin/loom-job-runner", "test-exec"}) ||
		through.testExecEnd != 3 {
		test.Errorf("with --through-runner the exec prefix is %q and test-exec's end %d", runnerStage.execPrefix,
			through.testExecEnd)
	}
	if _, notEnd := parseWholeTreeCommand(append(slices.Clone(arguments), "--through-runner"),
		func(name string) (string, bool) { return "seven", name == testExecFdVariable }); notEnd == nil {
		test.Errorf("--through-runner was taken with %s naming no descriptor", testExecFdVariable)
	}
	if wrapper := runnerStage.wholeTreeRaceWrapper(); !strings.Contains(wrapper,
		`'/usr/local/sbin/loom-job-runner' 'test-exec' "$keyed"`) {
		test.Errorf("the wrapper doesn't run the binary through the runner's test-exec:\n%s", wrapper)
	}
}

// steward whole-tree runs only at the top of a checkout whose `HEAD` is the merge, with a work folder that is a whole
// path outside the checkout, reached directly, with no segment opening with a dot or an underscore.
func TestStewardWholeTreeRefusesAPlaceItCantRunIn(test *testing.T) {
	test.Parallel()
	options := wholeTreeCommandOptions{merge: wholeTreeCommandMerge, store: "/store", work: wholeTreeCommandWork}
	if refusal := wholeTreePlaceRefusal(options, wholeTreeCommandCheckout, checkoutAt(wholeTreeCommandCheckout,
		wholeTreeCommandMerge)); refusal != nil {
		test.Fatalf("a checkout at the merge with its work folder outside was refused: %v", refusal)
	}
	for _, refused := range []struct {
		name string
		work string
		git  gitReader
		says string
	}{
		{name: "another HEAD", work: wholeTreeCommandWork, git: checkoutAt(wholeTreeCommandCheckout,
			strings.Repeat("b", 40)), says: "HEAD"},
		{name: "a directory below the top", work: wholeTreeCommandWork, git: checkoutAt("/nowhere-steward",
			wholeTreeCommandMerge), says: "top"},
		{name: "no checkout", work: wholeTreeCommandWork, git: func(string, ...string) (string, error) {
			return "", os.ErrNotExist
		}, says: "checkout"},
		{name: "a relative work folder", work: "work", says: "whole path"},
		{name: "a work folder in the checkout", work: wholeTreeCommandCheckout + "/work", says: "outside"},
		{name: "the checkout as its work folder", work: wholeTreeCommandCheckout, says: "outside"},
		{name: "a dot segment", work: "/nowhere-steward/.work", says: ".work"},
		{name: "an underscore segment", work: "/nowhere-steward/_work/binaries", says: "_work"},
	} {
		git := refused.git
		if git == nil {
			git = checkoutAt(wholeTreeCommandCheckout, wholeTreeCommandMerge)
		}
		place := options
		place.work = refused.work
		refusal := wholeTreePlaceRefusal(place, wholeTreeCommandCheckout, git)
		if refusal == nil || !strings.Contains(refusal.Error(), refused.says) {
			test.Errorf("%s: the refusal is %v, want one saying %q", refused.name, refusal, refused.says)
		}
	}
}

// A work folder reached through a link is refused, since a reader's key holds the shape of its temporary root.
func TestStewardWholeTreeRefusesAWorkFolderReachedThroughALink(test *testing.T) {
	test.Parallel()
	real := resolvedPath(test.TempDir())
	if _, refusal := wholeTreeRootShape(real); refusal != "" {
		test.Skipf("the test's temporary directory can't stand as a work folder: %s", refusal)
	}
	link, target := filepath.Join(real, "link"), filepath.Join(real, "target")
	if linkError := errors.Join(os.Mkdir(target, 0o755), os.Symlink(target, link)); linkError != nil {
		test.Fatal(linkError)
	}
	options := wholeTreeCommandOptions{merge: wholeTreeCommandMerge, store: "/store", work: link}
	refusal := wholeTreePlaceRefusal(options, wholeTreeCommandCheckout, checkoutAt(wholeTreeCommandCheckout,
		wholeTreeCommandMerge))
	if refusal == nil || !strings.Contains(refusal.Error(), "link") {
		test.Errorf("a work folder reached through a link was refused with %v", refusal)
	}
}

// Its own command line refused is exit 2, before anything runs: --through-runner with `LOOM_TEST_EXEC_FD` unset.
//
// Not parallel: it sets LOOM_TEST_EXEC_FD, which the command reads from this process's environment.
func TestStewardWholeTreeExitsTwoOnARefusalOfItsOwnArguments(test *testing.T) {
	test.Setenv(testExecFdVariable, "")
	if code := wholeTreeCommand([]string{"--merge", wholeTreeCommandMerge, "--store", "/store", "--work",
		wholeTreeCommandWork, "--through-runner"}); code != 2 {
		test.Errorf("--through-runner with no %s exited %d, want 2", testExecFdVariable, code)
	}
	if code := wholeTreeCommand([]string{"--merge", "HEAD"}); code != 2 {
		test.Errorf("a merge that is no sha exited %d, want 2", code)
	}
}

// A run plan left to the module's go test is red here, plain or -race, naming why: no module run stands behind the
// command, so it would run nowhere.
func TestStewardWholeTreeReadsAFallbackAsRed(test *testing.T) {
	test.Parallel()
	outcomes := fallbackOutcomes([]wholeTreeFallback{
		{directory: "internal/reader", why: "their binaries didn't build"},
		{directory: "internal/reader", token: "./internal/reader@TestRace", why: "its -race binary was not built"},
	})
	lines := []string{}
	for _, outcome := range outcomes {
		lines = append(lines, outcome.line())
	}
	want := []string{
		"red internal/reader: it falls back to a module run, and none stands behind this command: their binaries " +
			"didn't build",
		"red internal/reader -race: it falls back to a module run, and none stands behind this command: its -race " +
			"binary was not built",
	}
	if !slices.Equal(lines, want) {
		test.Errorf("the fallbacks read\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// The output names the binaries folder, then says a line for each keyed run, skipped, passed or red with why, each
// red's failures after it, and each gated reader's note that the list check stays the integrate job's. Every run
// skipped or passed is exit 0, and any red is exit 1.
func TestStewardWholeTreeSaysALinePerReaderAndExitsByThem(test *testing.T) {
	test.Parallel()
	green := []wholeTreeOutcome{
		{directory: "internal/reader", said: wholeTreePassed},
		{directory: "internal/cached", race: true, said: wholeTreeSkipped, why: "unchanged since abc, key k (r)"},
		{directory: "internal/cached", said: wholeTreeSkipped, why: "unchanged since abc, key j (q)"},
	}
	var output bytes.Buffer
	if code := sayWholeTreeOutcomes(&output, "/work/whole-tree-binaries", green,
		[]string{"internal/gated"}); code != 0 {
		test.Errorf("every run skipped or passed exited %d, want 0", code)
	}
	if want := "binaries /work/whole-tree-binaries\n" +
		"skipped internal/cached: unchanged since abc, key j (q)\n" +
		"skipped internal/cached -race: unchanged since abc, key k (r)\n" +
		"passed internal/reader\n" +
		"gated internal/gated: only its gated tests ran here; the list check, whether a package outside the " +
		"census walks the root, stays the integrate job's, since it needs every package's log\n"; output.String() !=
		want {
		test.Errorf("the output reads\n%s\nwant\n%s", output.String(), want)
	}
	output.Reset()
	red := append(slices.Clone(green), wholeTreeOutcome{directory: "internal/racer", race: true, said: wholeTreeRed,
		why: "its test failed", failures: "  example.com/module/internal/racer TestRace\n    race seen\n"})
	if code := sayWholeTreeOutcomes(&output, "/work/whole-tree-binaries", red, nil); code != 1 {
		test.Errorf("a red run exited %d, want 1", code)
	}
	if want := "red internal/racer -race: its test failed\n  example.com/module/internal/racer TestRace\n" +
		"    race seen\n"; !strings.Contains(output.String(), want) {
		test.Errorf("the output reads\n%s\nwithout\n%s", output.String(), want)
	}
}

// A due run is passed only when its test passed and its proof refused nothing; a failed test, a refusal of its proof
// or a run that proved nothing is red, each named, the failures its own and no other package's.
func TestStewardWholeTreeHoldsADueRunPassedOnlyWhenItPassedAndProved(test *testing.T) {
	test.Parallel()
	each := dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: "internal/reader"},
		importPath: "example.com/module/internal/reader", race: true}
	if outcome := dueOutcome(each, nil, false, nil, ""); outcome.line() != "passed internal/reader -race" {
		test.Errorf("a passed and proven run reads %q", outcome.line())
	}
	outcome := dueOutcome(each, []string{"internal/reader -race read what its key can't vouch for: open /etc"}, true,
		[]string{"internal/reader -race left no test log, so nothing proves what it read"}, "  failures\n")
	if outcome.said != wholeTreeRed || !strings.Contains(outcome.why, "its test failed") ||
		!strings.Contains(outcome.why, "open /etc") || !strings.Contains(outcome.why, "left no test log") ||
		outcome.failures != "  failures\n" {
		test.Errorf("a failed, refused and unproven run reads %+v", outcome)
	}
	verdict := boxVerdict{
		failedTests:    []string{"example.com/module/internal/reader TestOne", "example.com/module/other TestTwo"},
		packagesFailed: []string{"example.com/module/internal/reader", "example.com/module/other"},
		failedOutput: map[string][]string{"example.com/module/internal/reader TestOne": {"one failed\n"},
			"example.com/module/other TestTwo": {"two failed\n"}},
	}
	if failures := failuresOf(verdict, "example.com/module/internal/reader"); failures !=
		"  example.com/module/internal/reader TestOne\n    one failed\n  example.com/module/internal/reader\n" {
		test.Errorf("the reader's failures read %q", failures)
	}
	if outcomes := runRedOutcomes([]dueWholeTreeReader{each}, "no verdict"); len(outcomes) != 1 ||
		outcomes[0].line() != "red internal/reader -race: no verdict" {
		test.Errorf("a run that gave no verdict reads %+v", outcomes)
	}
}

// commitFixture makes tree a repository holding files, committed with a git configuration of its own.
func commitFixture(test *testing.T, tree string, files map[string]string) {
	test.Helper()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	for name, contents := range files {
		writeFixtureFile(test, filepath.Join(tree, filepath.FromSlash(name)), contents)
	}
	for _, arguments := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "a tree"}} {
		git := exec.Command("git", arguments...)
		git.Dir, git.Env = tree, environment
		if output, gitError := git.CombinedOutput(); gitError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
		}
	}
}

// wholeTreeCommandWritingShell is wholeTreeOnlyShell with a reader that writes into the tree it reads, `TREE`, before
// the run says its results, keeping in `SEEN` whether the write landed.
var wholeTreeCommandWritingShell = strings.Replace(wholeTreeOnlyShell, "cat > \"$SEEN/script\"\n",
	"cat > \"$SEEN/script\"\n"+
		"if mkdir \"$TREE/internal/reader/written\" 2>/dev/null; then echo written; else echo refused; fi "+
		"> \"$SEEN/write\"\n", 1)

// The tree is held still while the due readers run, and only then, as the integrate job holds it while its tests run:
// a reader writing into the tree during its run is refused, and once the run ends the tree is given back its modes.
//
// Not parallel: it sets integrateJobShellVariable, which runIntegrateJobScript reads from this process's environment.
func TestStewardWholeTreeHoldsTheTreeStillWhileTheReadersRun(test *testing.T) {
	needs.Tool(test, "sh", "the stand-in for bash is a shell script")
	needs.Tool(test, "git", "the proof lists the checkout's HEAD")
	tree := test.TempDir()
	commitFixture(test, tree, map[string]string{
		"go.mod":                         "module example.com/module\n\ngo 1.27\n",
		"internal/reader/reader_test.go": "package reader\n",
	})
	shell := filepath.Join(test.TempDir(), "shell")
	if writeError := executable_testing.WriteFile(shell, []byte(wholeTreeCommandWritingShell),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(integrateJobShellVariable, shell)
	work, seen := test.TempDir(), test.TempDir()
	stage := &wholeTreeStage{tree: tree, merge: wholeTreeCommandMerge, scratch: work, replay: test.TempDir(),
		account: func(string) {
			// The account's lines are the run's to say; the write and the tree's modes are what the test reads.
		}}
	reader := dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: "internal/reader",
		Environment: []string{"PWD"}}, importPath: "example.com/module/internal/reader", key: strings.Repeat("d", 64)}
	stage.runDue(macBoxScript, "", "", []dueWholeTreeReader{reader}, []string{"SEEN=" + seen, "TREE=" + tree,
		"TEST_WORK=" + testWorkIn(work), "COMMIT=" + wholeTreeCommandMerge}, discarded())
	if write := strings.TrimSpace(string(readMaybeMissing(test, filepath.Join(seen, "write")))); write != "refused" {
		test.Errorf("a reader's write into the tree during its run read %q, want refused", write)
	}
	if makeError := os.Mkdir(filepath.Join(tree, "internal", "reader", "after"), 0o755); makeError != nil {
		test.Errorf("the tree wasn't given back its modes after the run: %v", makeError)
	}
}

// wholeTreeCommandRefusedShell stands in for bash in a run the box refused, and wholeTreeCommandSilentShell in one
// that said nothing at all.
const (
	wholeTreeCommandRefusedShell = "#!/bin/sh\necho '" + sharedBoxRefusedMarker + "no node is at /node'\nexit 1\n"
	wholeTreeCommandSilentShell  = "#!/bin/sh\nexit 1\n"
)

// The due runs, run through the stand-in for bash the run of the readers alone is tested with
// (wholeTreeOnlyShell), are each passed or red: the plain reader passed and proved, the -race reader red with its
// failure, and nothing kept while one is red. With only the plain reader due every due run passed, and its pass is
// kept in the store. A run the box refused, or one that gave no verdict, is red for every due reader, naming why.
//
// Not parallel: it sets integrateJobShellVariable, which runIntegrateJobScript reads from this process's environment.
func TestStewardWholeTreeRunsTheDueReadersAndKeepsOnlyWhenEveryOnePassed(test *testing.T) {
	needs.Tool(test, "sh", "the stand-in for bash is a shell script")
	needs.Tool(test, "git", "the proof lists the checkout's HEAD")
	tree := test.TempDir()
	commitFixture(test, tree, map[string]string{
		"go.mod":                         "module example.com/module\n\ngo 1.27\n",
		"internal/reader/reader_test.go": "package reader\n",
		"internal/racer/racer_test.go":   "package racer\n",
	})
	shells := test.TempDir()
	for name, script := range map[string]string{"only": wholeTreeOnlyShell, "refused": wholeTreeCommandRefusedShell,
		"silent": wholeTreeCommandSilentShell} {
		if writeError := executable_testing.WriteFile(filepath.Join(shells, name), []byte(script),
			0o755); writeError != nil {
			test.Fatal(writeError)
		}
	}
	key := strings.Repeat("d", 64)
	reader := dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: "internal/reader",
		Environment: []string{"PWD"}}, importPath: "example.com/module/internal/reader", key: key}
	racer := dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: "internal/racer"},
		importPath: "example.com/module/internal/racer", key: strings.Repeat("e", 64), race: true,
		token: "./internal/racer@TestRace"}
	run := func(shell string, due []dueWholeTreeReader) ([]string, string) {
		test.Setenv(integrateJobShellVariable, filepath.Join(shells, shell))
		work, store := test.TempDir(), test.TempDir()
		stage := &wholeTreeStage{tree: tree, merge: wholeTreeCommandMerge, scratch: work, replay: store,
			account: func(string) {
				// The account's lines are the run's to say; the outcomes are what the test reads.
			}}
		outcomes := stage.runDue(macBoxScript, "", "", due, []string{"SEEN=" + test.TempDir(),
			"TEST_WORK=" + testWorkIn(work), "COMMIT=" + wholeTreeCommandMerge}, discarded())
		lines := []string{}
		for _, outcome := range outcomes {
			lines = append(lines, outcome.line()+outcome.failures)
		}
		return lines, store
	}
	lines, store := run("only", []dueWholeTreeReader{reader, racer})
	if len(lines) != 2 || lines[0] != "passed internal/reader" || !strings.HasPrefix(lines[1],
		"red internal/racer -race: its test failed") || !strings.Contains(lines[1],
		"  example.com/module/internal/racer\n") {
		test.Errorf("the run's outcomes read %q", lines)
	}
	if _, statError := os.Stat(filepath.Join(store, wholeTreeStep)); statError == nil {
		test.Error("a pass was kept while a due run was red")
	}
	lines, store = run("only", []dueWholeTreeReader{reader})
	if !slices.Equal(lines, []string{"passed internal/reader"}) {
		test.Errorf("the plain reader's run reads %q", lines)
	}
	if _, by, found := (integrateJobReplay{directory: store}).recorded(wholeTreeStep, key); !found ||
		by != "recorded by "+shortCommit(wholeTreeCommandMerge) {
		test.Errorf("the plain reader's pass wasn't kept in the store, its record by %q", by)
	}
	for shell, says := range map[string]string{"refused": "no node is at /node",
		"silent": "never said what it tested"} {
		lines, _ = run(shell, []dueWholeTreeReader{reader, racer})
		if len(lines) != 2 || !strings.HasPrefix(lines[0], "red internal/reader: ") ||
			!strings.HasPrefix(lines[1], "red internal/racer -race: ") || !strings.Contains(lines[0], says) {
			test.Errorf("the %s run's outcomes read %q, want each red saying %q", shell, lines, says)
		}
	}
}
