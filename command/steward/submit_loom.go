package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// submitLoom asks Loom for a job and reads one, through the ahra checkout submitProofReaderVariable names, which holds
// Loom's client token.
type submitLoom struct {
	checkout string
}

// submitLoomAskMost and submitLoomReadMost bound an ask, which pushes the merge to Loom first, and a read.
const (
	submitLoomAskMost  = 3 * time.Minute
	submitLoomReadMost = time.Minute
)

// submitLoomJobSaid finds the job's id in what an ask printed, the start of the line that says its place.
var submitLoomJobSaid = regexp.MustCompile(`(?m)^J-[0-9a-z]{7}\b`)

// submitLoomJob is what Loom says of a job: whether it ended, how, and with which exit.
type submitLoomJob struct {
	State   string `json:"state"`
	Outcome string `json:"outcome"`
	// OutcomeWhy is why a job Loom stopped was, such as its ceiling.
	OutcomeWhy string `json:"outcomeWhy"`
	Exit       *int   `json:"exit"`
}

// submitLoomPlace is where a job runs: its kind, and what else is asked of its machine.
type submitLoomPlace struct {
	kind string
	more []string
}

// run runs `ahra loom job` with arguments within most and returns what it printed on its output, or an error holding
// the last thing it said.
func (loom submitLoom) run(most time.Duration, arguments ...string) (string, error) {
	bounded, cancel := context.WithTimeout(context.Background(), most)
	defer cancel()
	asking := exec.CommandContext(bounded, filepath.Join(loom.checkout, "node_modules", ".bin", "ahra"),
		append([]string{"loom", "job"}, arguments...)...)
	asking.Dir, asking.WaitDelay = loom.checkout, submitProofOutputWait
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	asking.Stdout, asking.Stderr = &output, &errorOutput
	runError := asking.Run()
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("ahra loom job gave no answer in %s", most)
	}
	if runError != nil {
		words := submitProofLastWords(errorOutput.String())
		if words == "" {
			words = submitProofLastWords(output.String())
		}
		return "", fmt.Errorf("ahra loom job: %w: %s", runError, words)
	}
	return output.String(), nil
}

// ask asks for command at merge, for task, in place, and returns the job's id.
func (loom submitLoom) ask(place submitLoomPlace, command string, task string, merge string, title string) (string,
	error,
) {
	said, askError := loom.run(submitLoomAskMost, append([]string{command, "--kind", place.kind, "--task", task,
		"--title", title, "--at", "cohere@" + merge}, place.more...)...)
	if askError != nil {
		return "", askError
	}
	found := submitLoomJobSaid.FindString(said)
	if found == "" {
		return "", fmt.Errorf("ahra loom job named no job: %s", submitProofLastWords(said))
	}
	return found, nil
}

// read returns how job stands.
func (loom submitLoom) read(job string) (submitLoomJob, error) {
	said, readError := loom.run(submitLoomReadMost, job, "--json")
	if readError != nil {
		return submitLoomJob{}, readError
	}
	var read submitLoomJob
	if decodeError := json.Unmarshal([]byte(said), &read); decodeError != nil {
		return submitLoomJob{}, fmt.Errorf("reading what Loom says of %s: %w", job, decodeError)
	}
	return read, nil
}
