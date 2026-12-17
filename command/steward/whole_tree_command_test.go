//go:build unix

package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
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
		case "rev-parse --git-common-dir":
			return ".git", nil
		}
		return "", os.ErrInvalid
	}
}

// worktreeAt is checkoutAt for a worktree of a repository whose git folder is common, which git names whole.
func worktreeAt(top string, head string, common string) gitReader {
	return func(directory string, arguments ...string) (string, error) {
		if strings.Join(arguments, " ") == "rev-parse --git-common-dir" {
			return common, nil
		}
		return checkoutAt(top, head)(directory, arguments...)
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
// path outside the checkout, reached directly, with no segment opening with a dot or an underscore, and a store outside
// the checkout, outside the repository's git folder and apart from the work folder, neither inside the other.
func TestStewardWholeTreeRefusesAPlaceItCantRunIn(test *testing.T) {
	test.Parallel()
	options := wholeTreeCommandOptions{merge: wholeTreeCommandMerge, store: "/store", work: wholeTreeCommandWork}
	if refusal := wholeTreePlaceRefusal(options, wholeTreeCommandCheckout, checkoutAt(wholeTreeCommandCheckout,
		wholeTreeCommandMerge)); refusal != nil {
		test.Fatalf("a checkout at the merge with its work folder outside was refused: %v", refusal)
	}
	repository := worktreeAt(wholeTreeCommandCheckout, wholeTreeCommandMerge, "/nowhere-steward/repository/.git")
	for _, refused := range []struct {
		name  string
		work  string
		store string
		git   gitReader
		says  string
	}{
		{name: "a store in the checkout", work: wholeTreeCommandWork, store: wholeTreeCommandCheckout + "/store",
			says: "--store " + wholeTreeCommandCheckout + "/store lies in the checkout"},
		{name: "a store in the checkout's .git", work: wholeTreeCommandWork,
			store: wholeTreeCommandCheckout + "/.git/store", says: "lies in the checkout"},
		{name: "a store in a worktree's repository's git folder", work: wholeTreeCommandWork,
			store: "/nowhere-steward/repository/.git/store", git: repository,
			says: "lies in the repository's git folder /nowhere-steward/repository/.git"},
		{name: "a store in the work folder", work: wholeTreeCommandWork, store: wholeTreeCommandWork + "/store",
			says: "lie one inside the other"},
		{name: "a work folder in the store", work: "/nowhere-steward/store/work", store: "/nowhere-steward/store",
			says: "lie one inside the other"},
		{name: "the work folder as the store", work: wholeTreeCommandWork, store: wholeTreeCommandWork,
			says: "lie one inside the other"},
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
		if refused.store != "" {
			place.store = refused.store
		}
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

// An end of a Unix socket pair of type `SOCK_DGRAM`, as root makes test-exec's, is taken as test-exec's end.
func TestADatagramEndIsTakenAsTestExecsEnd(test *testing.T) {
	test.Parallel()
	// Paired with no close-on-exec under the fork lock, and marked under it, so no child of another test inherits one.
	syscall.ForkLock.Lock()
	ends, pairError := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
	if pairError == nil {
		syscall.CloseOnExec(ends[0])
		syscall.CloseOnExec(ends[1])
	}
	syscall.ForkLock.Unlock()
	if pairError != nil {
		test.Fatal(pairError)
	}
	defer syscall.Close(ends[1]) // Ignored: the test's own end, which nothing reads after
	end := os.NewFile(uintptr(ends[0]), "a datagram end")
	defer end.Close() // Ignored: the test's own end, which nothing reads after
	if refusal := datagramEndRefusal(end); refusal != nil {
		test.Errorf("a Unix datagram end was refused: it %v", refusal)
	}
}

// loopbackUdpSocket is a User Datagram Protocol (UDP) socket bound on loopback, a datagram socket but no Unix one,
// which opens without the network.
func loopbackUdpSocket() ([]int, error) {
	socket, socketError := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if socketError != nil {
		return nil, socketError
	}
	if bindError := syscall.Bind(socket, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); bindError != nil {
		return nil, errors.Join(bindError, syscall.Close(socket))
	}
	return []int{socket}, nil
}

// An end `LOOM_TEST_EXEC_FD` names that is open but is no Unix datagram socket, the kind the runner talks to test-exec
// over, is refused with exit 2 before anything runs, the refusal naming the variable, the descriptor and what the end
// is instead: a pipe's end, a Unix stream socket and a User Datagram Protocol (UDP) socket on loopback. The end handed
// is the command's own, closed by its refusal, so the test closes only the others it opened.
//
// Not parallel: it sets LOOM_TEST_EXEC_FD, which the command reads from this process's environment, and reads the
// package-wide streams the command writes its refusal to.
func TestStewardWholeTreeRefusesATestExecEndThatIsNoUnixDatagramSocket(test *testing.T) {
	for _, row := range []struct {
		name       string
		open       func() ([]int, error)
		mayNotOpen bool
		says       string
	}{
		{name: "a pipe's end", open: func() ([]int, error) {
			ends := make([]int, 2)
			return ends, syscall.Pipe(ends)
		}, says: "is no socket"},
		{name: "a Unix stream socket", open: func() ([]int, error) {
			ends, pairError := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
			return ends[:], pairError
		}, says: "is a Unix stream socket"},
		{name: "a UDP socket on loopback", open: loopbackUdpSocket, mayNotOpen: true,
			says: "is a socket, but no Unix socket"},
	} {
		// Not parallel: the case sets LOOM_TEST_EXEC_FD and reads the package-wide streams, as its test does.
		test.Run(row.name, func(test *testing.T) {
			// Opened with no close-on-exec under the fork lock, as the runner hands an end, and marked under it, so no
			// child of another test inherits one in between.
			syscall.ForkLock.Lock()
			ends, openError := row.open()
			if openError == nil {
				for _, end := range ends {
					syscall.CloseOnExec(end)
				}
			}
			syscall.ForkLock.Unlock()
			if openError != nil && row.mayNotOpen {
				test.Skipf("%s couldn't open here, so there is no such end to hand: %v", row.name, openError)
			}
			if openError != nil {
				test.Fatal(openError)
			}
			for _, other := range ends[1:] {
				defer syscall.Close(other) // Ignored: the test's own end, which nothing reads after
			}
			test.Setenv(testExecFdVariable, strconv.Itoa(ends[0]))
			// Kept as it was, so a command that ran past its refusal and put its git first leaves the path as it found
			// it.
			test.Setenv("PATH", os.Getenv("PATH"))
			work := filepath.Join(test.TempDir(), "work")
			code := 0
			said := capturedErrors(func() {
				code = wholeTreeCommand([]string{"--merge", wholeTreeCommandMerge, "--store", "/store", "--work", work,
					"--through-runner"})
			})
			want := "steward whole-tree: " + testExecFdVariable + " names descriptor " + strconv.Itoa(ends[0]) +
				", which " + row.says + ", and test-exec talks to the runner over a Unix datagram socket\n"
			if code != 2 || said != want {
				test.Errorf("%s at %s exited %d, saying\n%s\nwant 2, saying\n%s", row.name, testExecFdVariable, code,
					said, want)
			}
			if _, statError := os.Stat(work); !errors.Is(statError, os.ErrNotExist) {
				test.Errorf("the command made its work folder %s though it refused the end: %v", work, statError)
			}
		})
	}
}

// Without --through-runner an end the runner handed in `LOOM_TEST_EXEC_FD` is marked close-on-exec all the same, so no
// child steward starts, a reader's binary among them, holds the runner's test-exec: the runner hands its ends with
// close-on-exec clear.
func TestTestExecsEndReachesNoChildWithoutTheFlag(test *testing.T) {
	test.Parallel()
	stat := needs.Tool(test, "stat", "the child stats the end's descriptor, which it holds only when inherited")
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test reads nothing of it
	defer writer.Close() // Ignored: the end is a duplicate of it, closed on its own below
	// Duplicated with no close-on-exec under the fork lock, as the runner hands it, and marked under it, so no child of
	// another test inherits it in between.
	syscall.ForkLock.Lock()
	number, duplicateError := syscall.Dup(int(writer.Fd()))
	if duplicateError == nil {
		markUnhandedTestExecEnd(func(name string) (string, bool) {
			return strconv.Itoa(number), name == testExecFdVariable
		})
	}
	syscall.ForkLock.Unlock()
	if duplicateError != nil {
		test.Fatal(duplicateError)
	}
	defer syscall.Close(number) // Ignored: the end is the test's own and nothing reads it after
	child := exec.Command(stat, "/dev/fd/"+strconv.Itoa(number))
	if output, childError := child.CombinedOutput(); childError == nil {
		test.Errorf("a child steward started reached test-exec's end at %d without --through-runner:\n%s", number,
			output)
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

// After the binaries folder the output says a line for each keyed run, skipped, passed or red with why, each red's
// failures after it, what of a pass the store couldn't keep just after that pass, and then each note. Every run
// skipped or passed is exit 0, a pass left unkept among them, and any red is exit 1.
func TestStewardWholeTreeSaysALinePerReaderAndExitsByThem(test *testing.T) {
	test.Parallel()
	green := []wholeTreeOutcome{
		{directory: "internal/reader", said: wholeTreePassed},
		{directory: "internal/cached", race: true, said: wholeTreeSkipped, why: "unchanged since abc, key k (r)"},
		{directory: "internal/cached", said: wholeTreeSkipped, why: "unchanged since abc, key j (q)"},
		{directory: "internal/reader", said: wholeTreeUnkept, why: "its record couldn't be kept: disk full"},
	}
	var output bytes.Buffer
	if code := sayWholeTreeOutcomes(&output, green, []string{"gated internal/gated: a note"}); code != 0 {
		test.Errorf("every run skipped or passed exited %d, want 0", code)
	}
	if want := "skipped internal/cached: unchanged since abc, key j (q)\n" +
		"skipped internal/cached -race: unchanged since abc, key k (r)\n" +
		"passed internal/reader\n" +
		"unkept internal/reader: its record couldn't be kept: disk full\n" +
		"gated internal/gated: a note\n"; output.String() != want {
		test.Errorf("the output reads\n%s\nwant\n%s", output.String(), want)
	}
	output.Reset()
	red := append(slices.Clone(green), wholeTreeOutcome{directory: "internal/racer", race: true, said: wholeTreeRed,
		why: "its test failed", failures: "  example.com/module/internal/racer TestRace\n    race seen\n"})
	if code := sayWholeTreeOutcomes(&output, red, nil); code != 1 {
		test.Errorf("a red run exited %d, want 1", code)
	}
	if want := "red internal/racer -race: its test failed\n  example.com/module/internal/racer TestRace\n" +
		"    race seen\n"; !strings.Contains(output.String(), want) {
		test.Errorf("the output reads\n%s\nwithout\n%s", output.String(), want)
	}
}

// steward whole-tree once plan has run: a reader it can't key, which plan left to a module run, is red on its own line
// and the command exits 1 though every due run passed; with nothing due no run starts and the skips exit 0; and what
// keeping a pass couldn't keep, read once the run has kept its passes, is said beside the pass with the exit as it
// was, then a line for each reader judged nothing of here, gated, unkeyed or unlisted, each once.
func TestStewardWholeTreeHoldsAnUnkeyableReaderRedAndSaysEveryReader(test *testing.T) {
	test.Parallel()
	stage := &wholeTreeStage{scratch: "/work", skips: []wholeTreeSkip{{directory: "internal/cached",
		why: "unchanged since abc, key j (q)"}}}
	due := []dueWholeTreeReader{{reader: whole_tree_readers.Reader{Directory: "internal/reader"}}}
	ran := 0
	passing := func(due []dueWholeTreeReader) []wholeTreeOutcome {
		ran++
		return []wholeTreeOutcome{{directory: due[0].reader.Directory, said: wholeTreePassed}}
	}
	var reached bytes.Buffer
	output := bufio.NewWriter(&reached)
	// said is what reached the runner once the output is flushed, as the command's exit flushes it.
	said := func() string {
		if flushError := output.Flush(); flushError != nil {
			test.Fatal(flushError)
		}
		return reached.String()
	}
	if code := sayWholeTreeCommand(output, io.Discard, stage, due, []wholeTreeFallback{{directory: "internal/unkeyable",
		why: "their binaries didn't build"}}, passing); code != 1 || ran != 1 {
		test.Errorf("an unkeyable reader beside a passing one exited %d, running the due readers %d times, want 1 and "+
			"once", code, ran)
	}
	if want := "\nred internal/unkeyable: it falls back to a module run, and none stands behind this command: " +
		"their binaries didn't build\n"; !strings.Contains(said(), want) ||
		!strings.Contains(said(), "\npassed internal/reader\n") {
		test.Errorf("the output reads\n%s\nwant the unkeyable reader red on its own line beside the pass", said())
	}
	reached.Reset()
	ran = 0
	if code := sayWholeTreeCommand(output, io.Discard, stage, nil, nil, passing); code != 0 || ran != 0 ||
		said() != "binaries /work/whole-tree-binaries\nskipped internal/cached: unchanged since abc, key j (q)\n" {
		test.Errorf("with nothing due the command exited %d, running the due readers %d times, saying\n%s", code, ran,
			said())
	}
	reached.Reset()
	stage.gating.keyed = map[string]whole_tree_readers.Reader{"example.com/module/internal/gated": {
		Directory: "internal/gated"}}
	stage.unkeyed = []string{"internal/size", "internal/entry", "internal/size"}
	stage.unlisted = []string{"internal/moved"}
	unkeeping := func(due []dueWholeTreeReader) []wholeTreeOutcome {
		stage.notKept(due[0], "its record couldn't be kept: disk full")
		return passing(due)
	}
	if code := sayWholeTreeCommand(output, io.Discard, stage, due, nil, unkeeping); code != 0 {
		test.Errorf("a pass the store couldn't keep exited %d, want 0", code)
	}
	if want := "binaries /work/whole-tree-binaries\n" +
		"skipped internal/cached: unchanged since abc, key j (q)\n" +
		"passed internal/reader\n" +
		"unkept internal/reader: its record couldn't be kept: disk full\n" +
		"gated internal/gated: only its gated tests ran here; the list check, whether a package outside the " +
		"census walks the root, stays the integrate job's, since it needs every package's log\n" +
		"unkeyed internal/entry: it has no key, so only the integrate job's module run judges it\n" +
		"unkeyed internal/size: it has no key, so only the integrate job's module run judges it\n" +
		"unlisted internal/moved: the gate lists no package of it, so nothing here ran it\n"; said() != want {
		test.Errorf("the output reads\n%s\nwant\n%s", said(), want)
	}
}

// steward whole-tree says its binaries folder once, on its first line, and flushes it to the runner before any due
// reader runs, since root checks the folder the line names against the one --work implies before it runs a reader
// through test-exec. A line that can't reach the runner runs no reader and exits 1, saying why, since its folder went
// unchecked.
func TestStewardWholeTreeSaysItsBinariesFolderBeforeAnyReaderRuns(test *testing.T) {
	test.Parallel()
	stage := &wholeTreeStage{scratch: "/work"}
	due := []dueWholeTreeReader{{reader: whole_tree_readers.Reader{Directory: "internal/reader"}}}
	var reached bytes.Buffer
	reachedAtRun := ""
	passing := func(due []dueWholeTreeReader) []wholeTreeOutcome {
		reachedAtRun = reached.String()
		return []wholeTreeOutcome{{directory: due[0].reader.Directory, said: wholeTreePassed}}
	}
	output := bufio.NewWriter(&reached)
	code := sayWholeTreeCommand(output, io.Discard, stage, due, nil, passing)
	if flushError := output.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	if code != 0 || reachedAtRun != "binaries /work/whole-tree-binaries\n" {
		test.Errorf("the command exited %d, the runner holding %q when the due readers ran, want 0 and the binaries "+
			"line alone", code, reachedAtRun)
	}
	if want := "binaries /work/whole-tree-binaries\npassed internal/reader\n"; reached.String() != want {
		test.Errorf("the output reads\n%s\nwant\n%s", reached.String(), want)
	}
	closed, createError := os.Create(filepath.Join(test.TempDir(), "output"))
	if createError != nil {
		test.Fatal(createError)
	}
	if closeError := closed.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	ran := false
	var said bytes.Buffer
	code = sayWholeTreeCommand(bufio.NewWriter(closed), &said, stage, due, nil,
		func(due []dueWholeTreeReader) []wholeTreeOutcome {
			ran = true
			return passing(due)
		})
	if reason := "the binaries line couldn't reach the runner, so no reader ran"; code != 1 || ran ||
		!strings.Contains(said.String(), reason) {
		test.Errorf("a binaries line that couldn't reach the runner exited %d, running the due readers: %t, saying\n%s"+
			"want 1, no run, and the reason said", code, ran, said.String())
	}
}

// What keepWholeTreePasses can't keep of a pass, its record or its verdicts, is noted for steward whole-tree to say
// beside the pass (wholeTreeUnkept): a store it can't write, and a verdict store folder it can't make.
func TestAPassTheStoreCantKeepIsNoted(test *testing.T) {
	test.Parallel()
	blocker := filepath.Join(test.TempDir(), "a file")
	writeFixtureFile(test, blocker, "not a folder\n")
	quiet := func(string) {
		// The account's lines are said where they always were; the notes are what the test reads.
	}
	recordless := &wholeTreeStage{scratch: test.TempDir(), merge: wholeTreeCommandMerge,
		replay: filepath.Join(blocker, "store"), account: quiet}
	recordless.passes = []dueWholeTreeReader{{reader: whole_tree_readers.Reader{Directory: "internal/reader"},
		key: strings.Repeat("d", 64)}}
	recordless.keepWholeTreePasses()
	verdictless := &wholeTreeStage{scratch: test.TempDir(), merge: wholeTreeCommandMerge, replay: test.TempDir(),
		account: quiet}
	judging := dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: "internal/judge",
		VerdictStore: "a fixture keeping verdicts"}, key: strings.Repeat("e", 64), binary: strings.Repeat("f", 64),
		race: true, verdicts: filepath.Join(blocker, "verdicts")}
	writeFixtureFile(test, filepath.Join(verdictless.keyedBinaryOf(judging.reader, true)+wholeTreeVerdictsPendingName,
		judging.binary+"-judge"+verdictsSuffix), "a verdict\n")
	verdictless.passes = []dueWholeTreeReader{judging}
	verdictless.keepWholeTreePasses()
	for _, row := range []struct {
		stage *wholeTreeStage
		opens string
	}{
		{recordless, "unkept internal/reader: its record couldn't be kept: "},
		{verdictless, "unkept internal/judge -race: its verdict store couldn't be made: "},
	} {
		if len(row.stage.unkept) != 1 || !strings.HasPrefix(row.stage.unkept[0].line(), row.opens) {
			test.Errorf("the stage noted %+v, want one line opening %q", row.stage.unkept, row.opens)
		}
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
// failure, and nothing kept while one is red, neither the plain reader's record nor the verdict its run left pending,
// so the store holds nothing at all. With only the plain reader due every due run passed, its pass is kept in the
// store and its pending verdict moved into its folder of the verdict store. A run the box refused, or one that gave no
// verdict, is red for every due reader, naming why.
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
		Environment: []string{"PWD"}, VerdictStore: "a fixture keeping verdicts"},
		importPath: "example.com/module/internal/reader", key: key, binary: strings.Repeat("f", 64)}
	racer := dueWholeTreeReader{reader: whole_tree_readers.Reader{Directory: "internal/racer"},
		importPath: "example.com/module/internal/racer", key: strings.Repeat("e", 64), race: true,
		token: "./internal/racer@TestRace"}
	// The verdict the plain reader's run leaves pending, which only a kept pass moves into its store folder.
	verdictName := reader.binary + "-reader" + verdictsSuffix
	run := func(shell string, due []dueWholeTreeReader) ([]string, string) {
		test.Setenv(integrateJobShellVariable, filepath.Join(shells, shell))
		work, store := test.TempDir(), test.TempDir()
		stage := &wholeTreeStage{tree: tree, merge: wholeTreeCommandMerge, scratch: work, replay: store,
			account: func(string) {
				// The account's lines are the run's to say; the outcomes are what the test reads.
			}}
		for index, each := range due {
			if each.reader.VerdictStore == "" {
				continue
			}
			due[index].verdicts = filepath.Join(stage.verdictStoreDirectory(), "reader")
			writeFixtureFile(test, filepath.Join(stage.keyedBinaryOf(each.reader, each.race)+
				wholeTreeVerdictsPendingName, verdictName), "a verdict\n")
		}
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
	if _, _, found := (integrateJobReplay{directory: store}).recorded(wholeTreeStep, key); found {
		test.Error("the plain reader's pass was kept while a due run was red")
	}
	if entries, readError := os.ReadDir(store); readError != nil || len(entries) != 0 {
		test.Errorf("the store holds %v (%v) after a red run, want nothing, its verdicts left pending", entries,
			readError)
	}
	lines, store = run("only", []dueWholeTreeReader{reader})
	if !slices.Equal(lines, []string{"passed internal/reader"}) {
		test.Errorf("the plain reader's run reads %q", lines)
	}
	if _, by, found := (integrateJobReplay{directory: store}).recorded(wholeTreeStep, key); !found ||
		by != "recorded by "+shortCommit(wholeTreeCommandMerge) {
		test.Errorf("the plain reader's pass wasn't kept in the store, its record by %q", by)
	}
	if _, statError := os.Stat(filepath.Join(store, verdictStoreName, "reader", verdictName)); statError != nil {
		test.Errorf("the plain reader's pending verdict wasn't moved into its store folder: %v", statError)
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
