package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// submitBoxPlanted is every planted case of the cache proof, on every road, started beside the other checks. A release
// runs them on what npm serves, where one that differs warns everybody who installs it, and one that tests nothing puts
// a note on its page (#2vpxgj4). They always run, since a change can break a case it never touches: a case can land
// from one branch and a rule for cases from another. On 64 cores that adds about half a minute to the tests' time.
type submitBoxPlanted struct {
	command    *exec.Cmd
	output     bytes.Buffer
	startError error
}

// startSubmitBoxPlanted starts them with built's cohere, which each road starts as npm's launcher would and as our own
// tools do (`--cohere` and `--binary`).
func startSubmitBoxPlanted(tree string, built submitBoxBinaries, environment []string) *submitBoxPlanted {
	planted := &submitBoxPlanted{startError: built.buildError}
	if planted.startError != nil {
		return planted
	}
	// Each case's cohere takes several cores of its own, and the tests run beside them.
	jobs := max(1, runtime.NumCPU()/4)
	planted.command = exec.Command(built.proof, "--planted", "--one-checker", "--bare", "--jobs", strconv.Itoa(jobs),
		"--cohere", built.cohere, "--binary", built.cohere, "--work", filepath.Join(built.directory, "planted"))
	planted.command.Dir, planted.command.Env = tree, environment
	planted.command.Stdout, planted.command.Stderr = &planted.output, &planted.output
	planted.startError = planted.command.Start()
	return planted
}

// submitBoxPlantedEnd is the proof's last line, which counts the steps it took.
var submitBoxPlantedEnd = regexp.MustCompile(`^[1-9][0-9]* steps: `)

// submitBoxPlantedQuiet open the lines of a step that is no news: one that agrees, or whose case says itself why not.
var submitBoxPlantedQuiet = []string{"Agrees ", "Explained ", "Open ", "Spared "}

// end waits for the cases and returns their exit code and note, the proof's own count of them. An exit of 0 alone
// proves nothing: the proof has to have counted a step.
//
// Mutates: said each step that failed is written to it with what the proof says of it
func (planted *submitBoxPlanted) end(said *strings.Builder) (int, string) {
	runError := planted.startError
	if runError == nil {
		runError = planted.command.Wait()
	}
	lines := strings.Split(strings.TrimSpace(planted.output.String()), "\n")
	last := lines[len(lines)-1]
	if runError == nil && submitBoxPlantedEnd.MatchString(last) {
		return 0, last
	}
	isQuiet := false
	for _, line := range lines {
		// A step's own lines are indented below it.
		if !strings.HasPrefix(line, " ") {
			isQuiet = slices.ContainsFunc(submitBoxPlantedQuiet, func(opening string) bool {
				return strings.HasPrefix(line, opening)
			})
		}
		if !isQuiet && line != "" {
			fmt.Fprintf(said, "%s\n", line)
		}
	}
	if runError == nil {
		runError = errors.New("it exited 0 and counted no step")
	}
	fmt.Fprintf(said, "FAIL the planted cache cases: %v\n", runError)
	return 1, ""
}
