package main

import (
	"bytes"
	"strings"
)

// testsRun is a run of the Tests step's go tests as the account after it reads them, whichever road ran them, so every
// reader after the run reads one shape: parts, every go test in the order the account reads them (testPart), and
// unread, why they were read only in part; plain and race, the plain half's go tests and the -race half's, each with
// why it was read only in part; raced, whether a -race half ran; steps, where the run's time went; environment, the
// tests' environment as boxEnvironmentMarker's lines say it, a line a variable; and output, the script's whole, nil on
// the library's road. The script's road reads it from the script's output (scriptTestsRun), and the library's from
// what the library ran (libraryTestsRun).
type testsRun struct {
	parts       []testPart
	unread      error
	plain       []testPart
	plainUnread error
	race        []testPart
	raceUnread  error
	raced       bool
	steps       []boxStep
	environment []string
	output      []byte
}

// scriptTestsRun is output, the tests' script's, as a testsRun: its go tests (testParts), its halves cut at
// boxRaceMarker, each read as its own output, the -race half's named as its parts are among the whole's, and its
// steps (readBoxSteps).
func scriptTestsRun(output []byte) testsRun {
	run := testsRun{steps: readBoxSteps(output), environment: testEnvironment(output), output: output}
	run.parts, run.unread = testParts(output)
	plain, race, raced := bytes.Cut(output, []byte("\n"+boxRaceMarker+"\n"))
	run.plain, run.plainUnread = testParts(plain)
	run.raced = raced
	if raced {
		run.race, run.raceUnread = testParts(race)
		for index := range run.race {
			run.race[index].name = strings.TrimSpace("-race " + run.race[index].name)
			run.race[index].Race = true
		}
	}
	return run
}
