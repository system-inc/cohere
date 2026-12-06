package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Once its pull request is open, submit reads the proof Zach keeps for that pull request at its head and says it on one
// line (#pgee1sk). A proof is never a gate but in one state: a Red naming a failing package is this pull request's own
// red, so submit refuses with exit 1, since queueing it would only spend a queue cycle on a test already known to fail.
// No proof yet, one queued or running, a green, one ended neither green nor red, a Red naming no package, and a proof
// that couldn't be read all hold nothing back.

// submitProofReaderVariable names the ahra checkout whose verb reads Zach's proof. The verb holds Zach's client token
// and steward never sees it, so reading through it asks for no new trust. Unset or empty, the proof is unread.
const submitProofReaderVariable = "COHERE_PROOF_READER"

// submitProofReadMost is the longest a read of the proof is waited on, and submitProofOutputWait how long its output is
// waited on once the reader is gone, since a child it started may keep the output open. Either passing reads as unread,
// so a slow Zach never holds a pull request that is already open.
const (
	submitProofReadMost   = time.Minute
	submitProofOutputWait = 5 * time.Second
)

// The verb's exit codes besides 0, which is a proof read whatever its state: Zach serves no proofs, the read was
// refused, and its command line was refused.
const (
	submitProofNotServed    = 208
	submitProofRefused      = 210
	submitProofUsageRefused = 211
)

// submitProofFailingMost is the most failing packages Zach's answer names, and submitProofAddressPrefix what comes
// before a pull request's number in its address, as gh prints it.
const (
	submitProofFailingMost   = 20
	submitProofAddressPrefix = "/pull/"
)

// submitProofStates are the states a proof is in, as Zach names them.
var submitProofStates = []string{"None", "Queued", "Running", "Green", "Red", "Ended"}

// submitProofFields are the fields of Zach's answer, and submitProofFailingFields those of each failing package it
// names. Each must be present and nothing else may be, matched exactly, since Go's own decoding matches a field's name
// in any case and leaves a missing one empty, which would read a changed answer as one it is not.
var (
	submitProofFields        = []string{"state", "job", "testMerge", "endedAt", "failing", "failingMore", "step"}
	submitProofFailingFields = []string{"package", "test"}
)

// submitProofJob is a Loom job's name, submitProofMerge a full commit, and submitProofStep a step's name, which Zach
// chooses, so it is read as a word and never against a list submit would have to keep in step with Loom's.
// submitProofDigits is a pull request's number in its address.
var (
	submitProofJob    = regexp.MustCompile(`^J-[0-9a-z]{7}$`)
	submitProofMerge  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	submitProofStep   = regexp.MustCompile(`^[a-z]+$`)
	submitProofDigits = regexp.MustCompile(`^[0-9]+$`)
)

// submitProofReading is what one read of the proof returned: the reader's exit code, what it printed to its output,
// and its last words, the last line it printed to its errors.
type submitProofReading struct {
	exit   int
	output []byte
	words  string
}

// submitProofReader reads the proof Zach keeps for pullRequest at head. Its error is a reader that never answered:
// one that didn't start, or didn't finish in submitProofReadMost.
type submitProofReader func(pullRequest int, head string) (submitProofReading, error)

// submitProofFailing is a failing package Zach's answer names, and the failing test in it, nil when it names none.
type submitProofFailing struct {
	Package string  `json:"package"`
	Test    *string `json:"test"`
}

// submitProofAnswer is Zach's answer as its verb prints it with `--json`: the proof's state, its job, the merge it
// tested, when it ended, the failing packages it names, at most submitProofFailingMost, how many more failed, and the
// step that failed on a Red.
type submitProofAnswer struct {
	State       string               `json:"state"`
	Job         *string              `json:"job"`
	TestMerge   *string              `json:"testMerge"`
	EndedAt     *string              `json:"endedAt"`
	Failing     []submitProofFailing `json:"failing"`
	FailingMore int                  `json:"failingMore"`
	Step        *string              `json:"step"`
}

// submitProofReaderAt is the reader that runs the verb of the ahra checkout at checkout, or nil when checkout is
// empty. The verb runs only with its working directory in its checkout, so it runs there.
func submitProofReaderAt(checkout string) submitProofReader {
	if strings.TrimSpace(checkout) == "" {
		return nil
	}
	return func(pullRequest int, head string) (submitProofReading, error) {
		readingContext, cancel := context.WithTimeout(context.Background(), submitProofReadMost)
		defer cancel()
		reading := exec.CommandContext(readingContext, filepath.Join(checkout, "node_modules", ".bin", "ahra"), "loom",
			"verdicts", "proof", "--repository", "cohere", "--pull-request", strconv.Itoa(pullRequest), "--head", head,
			"--json")
		reading.Dir, reading.WaitDelay = checkout, submitProofOutputWait
		var output bytes.Buffer
		var readingErrors bytes.Buffer
		reading.Stdout, reading.Stderr = &output, &readingErrors
		runError := reading.Run()
		if errors.Is(readingContext.Err(), context.DeadlineExceeded) {
			return submitProofReading{}, fmt.Errorf("the reader at %s gave no answer in %s", checkout,
				submitProofReadMost)
		}
		read := submitProofReading{output: output.Bytes(), words: submitProofLastWords(readingErrors.String())}
		var exited *exec.ExitError
		if errors.As(runError, &exited) {
			read.exit = exited.ExitCode()
			return read, nil
		}
		if runError != nil {
			return submitProofReading{}, fmt.Errorf("running the reader at %s: %w", checkout, runError)
		}
		return read, nil
	}
}

// submitProofLastWords is the last line of said with anything in it, trimmed.
func submitProofLastWords(said string) string {
	lines := strings.Split(strings.TrimSpace(said), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// submitProof reads, with reader, the proof of the pull request at address, its head head, and returns its line,
// without submit's prefix, and a refusal, empty unless the proof is a Red naming a failing package. A nil reader is
// submitProofReaderVariable unset.
func submitProof(reader submitProofReader, address string, head string) (string, string) {
	if reader == nil {
		return "proof: unread, since " + submitProofReaderVariable + " names no ahra checkout to read Zach's proof " +
			"with", ""
	}
	_, number, found := strings.Cut(address, submitProofAddressPrefix)
	pullRequest, numberError := strconv.Atoi(number)
	if !found || !submitProofDigits.MatchString(number) || numberError != nil || pullRequest <= 0 {
		return fmt.Sprintf("proof: unread, since gh's address %q names no pull request's number", address), ""
	}
	read, readError := reader(pullRequest, head)
	if readError != nil {
		return fmt.Sprintf("proof: unread: %v", readError), ""
	}
	switch read.exit {
	case 0:
	case submitProofNotServed:
		return "proof: Zach serves no proofs, so none was read", ""
	case submitProofRefused:
		return submitProofUnread("the reader refused the read", read), ""
	case submitProofUsageRefused:
		return submitProofUnread("the reader refused its command line", read), ""
	default:
		return submitProofUnread(fmt.Sprintf("the reader exited %d", read.exit), read), ""
	}
	answer, answerError := submitProofAnswerOf(read.output)
	if answerError != nil {
		return fmt.Sprintf("proof: unread, since Zach's answer doesn't read as a proof: %v", answerError), ""
	}
	switch answer.State {
	case "None":
		return "proof: none yet for " + shortCommit(head), ""
	case "Queued", "Running", "Green":
		return "proof: " + answer.State + " " + *answer.Job, ""
	case "Ended":
		return "proof: Ended " + *answer.Job + ", neither green nor red", ""
	}
	if len(answer.Failing) == 0 {
		return "proof: Red " + *answer.Job + " at " + *answer.Step + ", naming no failing package: Loom's road, " +
			"not this pull request's, so it holds nothing back", ""
	}
	first := answer.Failing[0]
	named := first.Package
	refusal := fmt.Sprintf("this pull request's proof is red at its head %s, naming the package %s, so it must not "+
		"be queued until its tests pass", shortCommit(head), first.Package)
	if first.Test != nil {
		named = first.Package + "." + *first.Test
		refusal = fmt.Sprintf("this pull request's proof is red at its head %s, failing %s, so it must not be queued "+
			"until that test passes", shortCommit(head), named)
	}
	if more := len(answer.Failing) - 1 + answer.FailingMore; more > 0 {
		named += fmt.Sprintf(" and %d more", more)
	}
	return "proof: Red " + *answer.Job + " at " + *answer.Step + ": " + named, refusal
}

// submitProofUnread is the line of a proof the reader didn't read, saying why and the reader's last words.
func submitProofUnread(why string, read submitProofReading) string {
	if read.words == "" {
		return "proof: unread, since " + why
	}
	return "proof: unread, since " + why + ": " + read.words
}

// submitProofAnswerOf reads output as Zach's answer, strictly: one object with exactly its fields, each failing
// package with exactly its own, a state in submitProofStates, and each value in its shape, the job named in every
// state but None and the step on a Red. Anything else is an error, so an answer whose shape moved reads as unread and
// is never guessed at.
func submitProofAnswerOf(output []byte) (submitProofAnswer, error) {
	var fields map[string]json.RawMessage
	if fieldsError := submitProofDecode(output, &fields); fieldsError != nil {
		return submitProofAnswer{}, fieldsError
	}
	if fieldsError := submitProofExactFields(fields, submitProofFields); fieldsError != nil {
		return submitProofAnswer{}, fieldsError
	}
	var failing []map[string]json.RawMessage
	if failingError := json.Unmarshal(fields["failing"], &failing); failingError != nil {
		return submitProofAnswer{}, fmt.Errorf("its failing packages: %w", failingError)
	}
	for _, failed := range failing {
		if fieldsError := submitProofExactFields(failed, submitProofFailingFields); fieldsError != nil {
			return submitProofAnswer{}, fmt.Errorf("a failing package: %w", fieldsError)
		}
	}
	answer := submitProofAnswer{}
	if answerError := submitProofDecode(output, &answer); answerError != nil {
		return submitProofAnswer{}, answerError
	}
	if !slices.Contains(submitProofStates, answer.State) {
		return submitProofAnswer{}, fmt.Errorf("its state %q is none of %s", answer.State,
			strings.Join(submitProofStates, ", "))
	}
	if answer.Job != nil && !submitProofJob.MatchString(*answer.Job) {
		return submitProofAnswer{}, fmt.Errorf("its job %q is no Loom job's name", *answer.Job)
	}
	if answer.Job == nil && answer.State != "None" {
		return submitProofAnswer{}, fmt.Errorf("a %s proof names no job", answer.State)
	}
	if answer.TestMerge != nil && !submitProofMerge.MatchString(*answer.TestMerge) {
		return submitProofAnswer{}, fmt.Errorf("its test merge %q is no full commit", *answer.TestMerge)
	}
	if answer.EndedAt != nil {
		if _, timeError := time.Parse(time.RFC3339Nano, *answer.EndedAt); timeError != nil {
			return submitProofAnswer{}, fmt.Errorf("its end %q is no time: %w", *answer.EndedAt, timeError)
		}
	}
	if answer.Failing == nil {
		return submitProofAnswer{}, errors.New("its failing packages are null, not a list")
	}
	if len(answer.Failing) > submitProofFailingMost {
		return submitProofAnswer{}, fmt.Errorf("it names %d failing packages, more than the %d it names at most",
			len(answer.Failing), submitProofFailingMost)
	}
	for _, failed := range answer.Failing {
		if strings.TrimSpace(failed.Package) == "" || (failed.Test != nil && strings.TrimSpace(*failed.Test) == "") {
			return submitProofAnswer{}, fmt.Errorf("a failing package reads %q, test %v, with a name empty",
				failed.Package, failed.Test)
		}
	}
	if answer.FailingMore < 0 || (answer.FailingMore > 0 && len(answer.Failing) == 0) {
		return submitProofAnswer{}, fmt.Errorf("it counts %d more failing packages beside the %d it names",
			answer.FailingMore, len(answer.Failing))
	}
	if answer.Step != nil && !submitProofStep.MatchString(*answer.Step) {
		return submitProofAnswer{}, fmt.Errorf("its step %q is no step's name", *answer.Step)
	}
	if answer.Step == nil && answer.State == "Red" {
		return submitProofAnswer{}, errors.New("a Red proof names no step")
	}
	return answer, nil
}

// submitProofDecode decodes output, one JSON value and nothing after it, into value, refusing a field value doesn't
// hold, so a second answer or anything else printed after the first is refused rather than left unread. It takes the
// field map that checks each name and the answer itself.
func submitProofDecode[Decoded map[string]json.RawMessage | submitProofAnswer](output []byte, value *Decoded) error {
	decoder := json.NewDecoder(bytes.NewReader(output))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(value); decodeError != nil {
		return decodeError
	}
	if _, tokenError := decoder.Token(); !errors.Is(tokenError, io.EOF) {
		return errors.New("more follows its answer")
	}
	return nil
}

// submitProofExactFields refuses fields unless its names are exactly want.
func submitProofExactFields(fields map[string]json.RawMessage, want []string) error {
	for name := range fields {
		if !slices.Contains(want, name) {
			return fmt.Errorf("it holds the field %q, which isn't one of %s", name, strings.Join(want, ", "))
		}
	}
	for _, name := range want {
		if _, found := fields[name]; !found {
			return fmt.Errorf("it lacks the field %q", name)
		}
	}
	return nil
}
