package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// On the runner's go-test verb road (#stewverb, #s1f8sm3) the job's tests run as a second account, which has none of
// the job account's replay store, so the whole tree readers can't run here as the job's own stage runs them. The job
// asks root instead: `loom-job-runner whole-tree`, with no arguments, on the verb's end, and root runs this steward's
// own `steward whole-tree --through-runner` as the job account on a checkout of the merge (whole_tree_command.go),
// forwarding its output and its exit. The job takes the readers root judges out of its tests (takenForAsk), reads the
// answer (readWholeTreeAnswer), and holds it red on any red, any refusal and any run root left unjudged
// (wholeTreeAnswerRefusals). It keeps nothing of root's passes: root keeps those in the job account's store.

// wholeTreeAskWord is the runner's word that asks root to run steward whole-tree for the job.
const wholeTreeAskWord = "whole-tree"

// wholeTreeAskRefusedMarker opens the line the runner's client says on its standard error when the ask didn't run:
// refused, unanswered, or answered short of the command's exit (loom-node's whole-tree client).
const wholeTreeAskRefusedMarker = "loom-job-runner: whole-tree:"

// wholeTreeAskEndAt is the descriptor the runner is handed the verb's end at, the first after its standard streams.
const wholeTreeAskEndAt = 3

// wholeTreeAskPart is the name the job's timeline gives the ask, as its `step box` line says it: the part the due
// readers' own job had in the tests' script (shared_box_gate.go).
const wholeTreeAskPart = "whole-tree"

// wholeTreeAnswerUnreadMost is the most characters of a line the job quotes when it can't read it.
const wholeTreeAnswerUnreadMost = 200

// wholeTreeAsked is the whole tree readers' stage of the Tests step on the runner's verb road, in place of plan: the
// keyed readers of readers the tests' listing holds are taken out of packages, its import paths, and races, its race
// tokens (takenForAsk), asked of root (askWholeTree) when there are any, and root's answer read and said. It returns
// the packages left, or 1 when the answer can't be taken, saying why, root's red runs among it, each with its
// failures, which the report names (wholeTreeAskFailing). Root's own account, what its steward said on its standard
// error, is said in the job's log once the ask ends, as the tests' script's output is said once the script ends.
func (job *integrateJobRun) wholeTreeAsked(readers []whole_tree_readers.Reader, packages []string,
	races []string) ([]string, int) {
	left, asked, takenError := job.readers.takenForAsk(readers, packages, races)
	if takenError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test ran\n", takenError)
		return nil, 1
	}
	if len(asked) == 0 {
		job.say("whole tree asked of root for nothing: the tests list no keyed whole tree reader")
		return left, 0
	}
	started := time.Now()
	output, errorsSaid, exit, askError := job.askWholeTree()
	if errorsSaid != "" {
		fmt.Fprint(job.errorStream, strings.TrimSuffix(errorsSaid, "\n")+"\n")
	}
	if askError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test ran\n", askError)
		return nil, 1
	}
	job.sayMarker("step box %s %s", wholeTreeAskPart, integrateJobSeconds(time.Since(started)))
	answer := readWholeTreeAnswer(output)
	for _, outcome := range answer.outcomes {
		job.say("whole tree from root: %s", outcome.line())
	}
	for _, note := range answer.notes {
		job.say("whole tree from root: %s", note)
	}
	refusals := wholeTreeAnswerRefusals(answer, asked, exit, errorsSaid)
	if len(refusals) == 0 {
		return left, 0
	}
	job.wholeTreeAskFailing = wholeTreeAnswerFailing(answer, asked)
	fmt.Fprintf(job.errorStream, "steward: root's run of the whole tree readers at %s can't pass, so no test ran:\n"+
		"  %s\n", shortCommit(job.merge), strings.Join(refusals, "\n  "))
	for _, outcome := range answer.outcomes {
		if outcome.said == wholeTreeRed && outcome.failures != "" {
			fmt.Fprintf(job.errorStream, "steward: root's red %s%s failed:\n%s\n", outcome.directory,
				raceSaid(outcome.race), strings.TrimSuffix(outcome.failures, "\n"))
		}
	}
	return nil, 1
}

// askWholeTree asks root, through the job's runner (goTestRunner) on the verb's end it was handed (goTestEnd), to run
// steward whole-tree for the merge, and returns what root answered on standard output, what it said on standard
// error, its last checkOutputMost bytes, and its exit, or why the ask couldn't be read: a runner that didn't start,
// one that didn't end as a process does, one that left a process holding its output past wholeTreeAskWait, or an
// answer past wholeTreeAnswerMost. The runner is handed the end at
// wholeTreeAskEndAt, named in goTestFileVariable, and no other descriptor. The job keeps its own end, which the tests
// are handed after, since a child is handed a copy of it. The runner runs in a process group of its own, and what it
// leaves running there is stopped once it ends, as the tests' script's is (stopLeftInGroup).
func (job *integrateJobRun) askWholeTree() (string, string, int, error) {
	environment, handed := handedEnd(os.Environ(), job.goTestEnd, goTestFileVariable, wholeTreeAskEndAt)
	command := exec.Command(job.goTestRunner, wholeTreeAskWord)
	command.Dir, command.Env, command.ExtraFiles = job.scratch, environment, handed
	command.SysProcAttr = ownGroup()
	output, errorOutput := &wholeTreeAnswerOutput{}, &checkOutput{wait: job.wholeTreeAskWait}
	command.Stdout, command.Stderr = output, errorOutput
	// Both streams are pipes exec copies from, and Wait returns only once every process holding them closes them, so a
	// process the runner left running would hold the job open forever; past this, exec closes them and Wait answers
	// exec.ErrWaitDelay, which is the ask's failure (#550's idiom, checkOutputDelay).
	command.WaitDelay = checkOutputDelay(errorOutput)
	if startError := command.Start(); startError != nil {
		return "", "", 0, fmt.Errorf("the runner's whole-tree ask didn't start: %w", startError)
	}
	// A group of its own takes its leader's pid as its id, read from the process Start returned.
	group := command.Process.Pid
	waitError := command.Wait()
	stopLeftInGroup(group, job.errorStream)
	errorsSaid := string(errorOutput.Bytes())
	exit := 0
	var exited *exec.ExitError
	switch {
	case errors.As(waitError, &exited):
		// -1 when a signal ended it, which reads as red as any other exit but 0.
		exit = exited.ExitCode()
	case errors.Is(waitError, exec.ErrWaitDelay):
		return "", errorsSaid, 0, fmt.Errorf("a process the runner's whole-tree ask started still held its output "+
			"after %s, so its answer isn't read", command.WaitDelay)
	case waitError != nil:
		return "", errorsSaid, 0, fmt.Errorf("the runner's whole-tree ask didn't end as a process does: %w",
			waitError)
	}
	if output.over {
		return "", errorsSaid, exit, fmt.Errorf("root's whole-tree answer ran past %d bytes, so it isn't read",
			wholeTreeAnswerMost)
	}
	return output.kept.String(), errorsSaid, exit, nil
}

// wholeTreeAnswerRefusals is why the job can't take answer, root's reading of the runs asked of it, which ended with
// exit after saying errorsSaid on its standard error, empty when it can: each line of the runner's client saying the
// ask didn't run (wholeTreeAskRefusedMarker), an exit but 0, no binaries line first, each line that read as none of
// the answer's own, each red run, each asked run root judged nothing of, or judged another number of times than it
// was asked, and each run root judged that wasn't asked, which says the job's listing and root's disagree. An unkept
// pass and a note are said and refuse nothing.
func wholeTreeAnswerRefusals(answer wholeTreeAnswer, asked []wholeTreeAskedRun, exit int, errorsSaid string) []string {
	refusals := []string{}
	for line := range strings.SplitSeq(errorsSaid, "\n") {
		if said, isRefusal := strings.CutPrefix(line, wholeTreeAskRefusedMarker); isRefusal {
			refusals = append(refusals, "the runner's whole-tree ask didn't run: "+strings.TrimSpace(said))
		}
	}
	if exit != 0 {
		refusals = append(refusals, fmt.Sprintf("root's steward whole-tree ended with exit %d", exit))
	}
	if answer.binaries == "" {
		refusals = append(refusals, "root's answer opened with no binaries line")
	}
	for _, line := range answer.unread {
		if runes := []rune(line); len(runes) > wholeTreeAnswerUnreadMost {
			line = string(runes[:wholeTreeAnswerUnreadMost]) + "…"
		}
		refusals = append(refusals, fmt.Sprintf("root's answer holds a line that reads as none of its own: %q", line))
	}
	wanted, judged := map[string]int{}, map[string]int{}
	for _, run := range asked {
		wanted[run.directory+raceSaid(run.race)]++
	}
	for _, outcome := range answer.outcomes {
		if outcome.said == wholeTreeUnkept {
			continue
		}
		run := outcome.directory + raceSaid(outcome.race)
		judged[run]++
		if outcome.said == wholeTreeRed {
			refusals = append(refusals, outcome.line())
		}
		if wanted[run] == 0 && judged[run] == 1 {
			refusals = append(refusals, "root judged "+run+", which the job left in its own tests, so the job's "+
				"listing of the merge and root's disagree")
		}
	}
	for _, run := range slices.Sorted(maps.Keys(wanted)) {
		switch {
		case judged[run] == 0:
			refusals = append(refusals, "root judged nothing of "+run+", which the job took out of its own tests")
		case judged[run] != wanted[run]:
			refusals = append(refusals, fmt.Sprintf("root judged %s %d times, and the job asked for it %d", run,
				judged[run], wanted[run]))
		}
	}
	return refusals
}

// wholeTreeAnswerFailing is each red run of answer that the job asked for, as the report names a failing package run
// (failingRun): its import path, its part, `plain` or `whole-tree-race` as the tests' own whole tree jobs' were
// (testPartWord), and the tests its failures name, each a line of two spaces, its import path and the test, as
// failureReport says them.
func wholeTreeAnswerFailing(answer wholeTreeAnswer, asked []wholeTreeAskedRun) []failingRun {
	failing := []failingRun{}
	for _, outcome := range answer.outcomes {
		if outcome.said != wholeTreeRed {
			continue
		}
		index := slices.IndexFunc(asked, func(run wholeTreeAskedRun) bool {
			return run.directory == outcome.directory && run.race == outcome.race
		})
		if index < 0 {
			continue
		}
		run := failingRun{importPath: asked[index].importPath, part: "plain", race: outcome.race, tests: []string{}}
		if outcome.race {
			run.part = "whole-tree-race"
		}
		for line := range strings.SplitSeq(outcome.failures, "\n") {
			test, named := strings.CutPrefix(line, "  "+run.importPath+" ")
			if named && test != "" && !strings.HasPrefix(test, " ") {
				run.tests = append(run.tests, test)
			}
		}
		failing = append(failing, run)
	}
	return failing
}
