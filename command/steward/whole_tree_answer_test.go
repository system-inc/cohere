package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// The integrate job's reading of root's answer to its whole-tree ask (#s1f8sm3): what steward whole-tree writes reads
// back as it meant, whichever steward the base built, and every way the answer can fail reads red.

// wholeTreeAnswerAsked are the runs the answers below are read against: two readers' plain runs and one's -race run.
var wholeTreeAnswerAsked = []wholeTreeAskedRun{
	{directory: "internal/a", importPath: "example.com/m/internal/a"},
	{directory: "internal/b", importPath: "example.com/m/internal/b"},
	{directory: "internal/a", importPath: "example.com/m/internal/a", race: true},
}

// Every way root's answer can fail is red for the verify, naming why, and an answer judging every run asked, with an
// unkept pass and the notes beside them, is taken (#s1f8sm3).
func TestRootsWholeTreeAnswerReadsRedForEveryWayItCanFail(test *testing.T) {
	test.Parallel()
	const binaries = "binaries /work/whole-tree-binaries\n"
	const judged = "passed internal/a\nskipped internal/a -race: unchanged since abc, key k (r)\npassed internal/b\n"
	for _, row := range []struct {
		name       string
		output     string
		errorsSaid string
		exit       int
		// want is what a refusal says, empty when the answer is taken.
		want string
	}{
		{name: "every run judged, a pass unkept and the notes", output: binaries + judged +
			"unkept internal/b: its record couldn't be kept: the disk is full\n" +
			"gated internal/c: only its gated tests ran here\nunkeyed internal/d: it has no key\n" +
			"unlisted internal/e: the gate lists no package of it\n"},
		{name: "an unkept pass whose why an older writer said over lines", output: binaries + judged +
			"unkept internal/b: its verdicts couldn't be kept:\nthe disk is full\n"},
		{name: "a refusal of the runner's", errorsSaid: "loom-job-runner: whole-tree: WholeTreeRanAlready a " +
			"whole-tree verb ran in this job already\n", exit: 1,
			want: "the runner's whole-tree ask didn't run: WholeTreeRanAlready"},
		{name: "a refusal said beside exit 0", output: binaries + judged,
			errorsSaid: "loom-job-runner: whole-tree: WholeTreeRequestRefused it takes no flags\n",
			want:       "the runner's whole-tree ask didn't run: WholeTreeRequestRefused"},
		{name: "a runner without the word", errorsSaid: "loom-job-runner: no such word whole-tree\n", exit: 1,
			want: "root's steward whole-tree ended with exit 1"},
		{name: "an answer cut short", output: binaries + "passed internal/a\npassed inter",
			errorsSaid: "loom-job-runner: whole-tree: the answer ended before the command's exit\n", exit: 1,
			want: `reads as none of its own: "passed inter"`},
		{name: "a last line with no newline, the client saying nothing", output: binaries + strings.TrimSuffix(judged,
			"\n"), want: `reads as none of its own: "passed internal/b"`},
		{name: "no binaries line", output: judged, want: "opened with no binaries line"},
		{name: "the binaries line after a run", output: "passed internal/a\n" + binaries + judged[len("passed "+
			"internal/a\n"):], want: "opened with no binaries line"},
		{name: "a binaries line naming no whole path", output: "binaries work\n" + judged,
			want: "opened with no binaries line"},
		{name: "a line it can't read", output: binaries + judged + "something else\n",
			want: `reads as none of its own: "something else"`},
		{name: "a red gone wrong after a skip", output: binaries + "skipped internal/a -race: unchanged since abc, " +
			"key k (r)\nred internal/b : its test failed\npassed internal/a\npassed internal/b\n",
			want: `reads as none of its own: "red internal/b : its test failed"`},
		{name: "a line it can't read after a skip", output: binaries + "passed internal/a\npassed internal/b\n" +
			"skipped internal/a -race: unchanged since abc, key k (r)\nsomething else\n",
			want: `reads as none of its own: "something else"`},
		{name: "a red gone wrong after an unkept", output: binaries + judged +
			"unkept internal/b: its record couldn't be kept:\nred internal/b : its test failed\n",
			want: `reads as none of its own: "red internal/b : its test failed"`},
		{name: "a second binaries line after an unkept", output: binaries + judged +
			"unkept internal/b: its record couldn't be kept:\n" + binaries,
			want: `reads as none of its own: "binaries /work/whole-tree-binaries"`},
		{name: "the runner's own line after an unkept", output: binaries + judged +
			"unkept internal/b: its record couldn't be kept:\nloom-job-runner: whole-tree: WholeTreeRequestRefused\n",
			want: `reads as none of its own: "loom-job-runner: whole-tree: WholeTreeRequestRefused"`},
		{name: "exit 0 and no lines", want: "opened with no binaries line"},
		{name: "the command's own refusal, exit 2 and no lines", errorsSaid: "steward whole-tree: --merge \"\" is " +
			"no whole lowercase sha\n", exit: 2, want: "root's steward whole-tree ended with exit 2"},
		{name: "a red line under exit 0", output: binaries + "passed internal/a\n" +
			"skipped internal/a -race: unchanged since abc, key k (r)\nred internal/b: its test failed\n" +
			"  example.com/m/internal/b TestB\n", want: "red internal/b: its test failed"},
		{name: "a fallback root holds red", output: binaries + "passed internal/a\n" +
			"skipped internal/a -race: unchanged since abc, key k (r)\nred internal/b: it falls back to a module " +
			"run, and none stands behind this command: its binaries didn't build\n", exit: 1,
			want: "red internal/b: it falls back to a module run"},
		{name: "exit 1 with every run passed", output: binaries + judged, exit: 1,
			want: "root's steward whole-tree ended with exit 1"},
		{name: "a run root judged nothing of", output: binaries + "passed internal/a\n" +
			"skipped internal/a -race: unchanged since abc, key k (r)\n",
			want: "root judged nothing of internal/b, which the job took out of its own tests"},
		{name: "a run root lists no package of", output: binaries + "passed internal/a\n" +
			"skipped internal/a -race: unchanged since abc, key k (r)\n" +
			"unlisted internal/b: the gate lists no package of it\n",
			want: "root judged nothing of internal/b"},
		{name: "a run judged twice", output: binaries + judged + "passed internal/b\n",
			want: "root judged internal/b 2 times, and the job asked for it 1"},
		{name: "a run the job left in its tests", output: binaries + judged + "passed internal/z\n",
			want: "root judged internal/z, which the job left in its own tests"},
	} {
		refusals := wholeTreeAnswerRefusals(readWholeTreeAnswer(row.output), wholeTreeAnswerAsked, row.exit,
			row.errorsSaid)
		switch {
		case row.want == "" && len(refusals) > 0:
			test.Errorf("%s: refused, want it taken:\n%s", row.name, strings.Join(refusals, "\n"))
		case row.want != "" && !slices.ContainsFunc(refusals, func(refusal string) bool {
			return strings.Contains(refusal, row.want)
		}):
			test.Errorf("%s: refused %q, want a refusal saying %q", row.name, refusals, row.want)
		}
	}
	// A red -race run is named in the report's failures under the whole tree readers' -race part, its failing tests
	// read from its failures, and a red the job never asked for is left to its refusal.
	answer := readWholeTreeAnswer(binaries + "red internal/a -race: its test failed\n" +
		"  example.com/m/internal/a TestRaced\n    a_test.go:9: a data race\n  example.com/m/internal/a\n" +
		"red internal/z: its test failed\n")
	failing := wholeTreeAnswerFailing(answer, wholeTreeAnswerAsked)
	if len(failing) != 1 || failing[0].importPath != "example.com/m/internal/a" || !failing[0].race ||
		failing[0].part != "whole-tree-race" || strings.Join(failing[0].tests, " ") != "TestRaced" {
		test.Errorf("the red -race run's failing runs read %+v", failing)
	}
}

// What steward whole-tree says reads back as it meant (#s1f8sm3): each outcome one line, a why broken over lines said
// as one, a red's failures after it ending with a newline though its output didn't, then the notes. An older writer,
// which said a why over lines and let a failures block run into the next line, still reads: the rest of a why is
// its outcome's, and a line a red's failures swallowed is that red's, so nothing reads as unread and the red stands.
func TestWhatStewardWholeTreeSaysReadsBackAsItMeant(test *testing.T) {
	test.Parallel()
	outcomes := []wholeTreeOutcome{
		{directory: "internal/c", said: wholeTreeUnkept, why: "its verdicts couldn't be kept:\nthe disk is full"},
		{directory: "internal/a", race: true, said: wholeTreeSkipped, why: "unchanged since abc, key k (r)"},
		{directory: "internal/b", said: wholeTreeRed, why: "no verdict from the run: it ended\nexit status 1\n",
			failures: "  example.com/m/internal/b TestB\n    b_test.go:3: said with no newline at its end"},
		{directory: "internal/a", said: wholeTreePassed},
		{directory: "internal/c", said: wholeTreePassed},
	}
	notes := []string{"gated internal/d: only its gated tests ran here", "unkeyed internal/e: it has no key",
		"unlisted internal/f: the gate lists no package of it"}
	said := bytes.NewBufferString("binaries /work/whole-tree-binaries\n")
	if code := sayWholeTreeOutcomes(said, outcomes, notes); code != 1 {
		test.Fatalf("a red outcome said exit %d, want 1", code)
	}
	answer := readWholeTreeAnswer(said.String())
	want := []wholeTreeOutcome{
		{directory: "internal/a", said: wholeTreePassed},
		{directory: "internal/a", race: true, said: wholeTreeSkipped, why: "unchanged since abc, key k (r)"},
		{directory: "internal/b", said: wholeTreeRed, why: "no verdict from the run: it ended; exit status 1",
			failures: "  example.com/m/internal/b TestB\n    b_test.go:3: said with no newline at its end\n"},
		{directory: "internal/c", said: wholeTreeUnkept, why: "its verdicts couldn't be kept:; the disk is full"},
		{directory: "internal/c", said: wholeTreePassed},
	}
	if answer.binaries != "/work/whole-tree-binaries" || !slices.Equal(answer.outcomes, want) ||
		!slices.Equal(answer.notes, notes) || len(answer.unread) != 0 {
		test.Errorf("the answer read back as %+v, want the folder, %+v and the notes:\n%s", answer, want,
			said.String())
	}
	older := "binaries /work/whole-tree-binaries\n" +
		"red internal/b: no verdict from the run: it ended\nexit status 1\n" +
		"  example.com/m/internal/b TestB\n    b_test.go:3: said with no newline at its end" +
		"passed internal/c\n" +
		"unkept internal/c: its verdicts couldn't be kept:\nthe disk is full\n" +
		"unkeyed internal/e: it has no key\n"
	answer = readWholeTreeAnswer(older)
	if len(answer.unread) != 0 || len(answer.outcomes) != 2 || answer.outcomes[0].said != wholeTreeRed ||
		answer.outcomes[1].why != "its verdicts couldn't be kept:\nthe disk is full" ||
		!slices.Equal(answer.notes, notes[1:2]) {
		test.Errorf("an older writer's answer read as %+v", answer)
	}
	asked := []wholeTreeAskedRun{{directory: "internal/b", importPath: "example.com/m/internal/b"}}
	if failing := wholeTreeAnswerFailing(answer, asked); len(failing) != 1 ||
		strings.Join(failing[0].tests, " ") != "TestB" || failing[0].part != "plain" {
		test.Errorf("an older writer's red read as failing %+v", failing)
	}
	if refusals := wholeTreeAnswerRefusals(answer, asked, 1, ""); !slices.Contains(refusals,
		"red internal/b: no verdict from the run: it ended") {
		test.Errorf("an older writer's red refused %q, want its red named", refusals)
	}
}

// Root's answer is read to wholeTreeAnswerMost bytes, and one past it is noted as cut, while the client's every write
// is taken (#s1f8sm3).
func TestAnAnswerPastItsBoundIsNotedAsCut(test *testing.T) {
	test.Parallel()
	output := &wholeTreeAnswerOutput{}
	for _, size := range []int{wholeTreeAnswerMost - 1, 1} {
		if written, writeError := output.Write(make([]byte, size)); written != size || writeError != nil {
			test.Fatalf("a write of %d bytes took %d (%v)", size, written, writeError)
		}
	}
	if output.over || output.kept.Len() != wholeTreeAnswerMost {
		test.Fatalf("an answer of exactly its bound read as cut %t, kept %d", output.over, output.kept.Len())
	}
	if written, writeError := output.Write([]byte("more")); written != 4 || writeError != nil || !output.over ||
		output.kept.Len() != wholeTreeAnswerMost {
		test.Errorf("a write past the bound took %d (%v), cut %t, kept %d", written, writeError, output.over,
			output.kept.Len())
	}
}
