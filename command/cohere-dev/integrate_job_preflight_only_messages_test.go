//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// integrate-job --preflight-only's messages step (preflightOnlyMessages, #xg8w9hk): each commit's message the head
// brings and the title, held to what Loom's land refuses at the integration since cohere is public, so a message that
// can't go public is refused in seconds rather than after a queue cycle, as #437 was three times in a night.

// preflightOnlyDoorPasses is a door's text scan that passes every text, as the house's passes a clean one.
const preflightOnlyDoorPasses = "#!/bin/sh\ncat > /dev/null\necho 'door-scan 1 text - - passed 1 0 door=stand-in'\n"

// preflightOnlyDoorBait is the word preflightOnlyDoorRefuses finds, and preflightOnlyDoorRule the rule it names.
const (
	preflightOnlyDoorBait = "doorbait"
	preflightOnlyDoorRule = "house:planted-rule"
)

// preflightOnlyDoorRefuses is a door's text scan that refuses a text holding preflightOnlyDoorBait in its grammar,
// naming preflightOnlyDoorRule twice at two offsets, exiting 1, and passes any other.
const preflightOnlyDoorRefuses = "#!/bin/sh\ntext=$(cat)\ncase \"$text\" in\n*" + preflightOnlyDoorBait + "*)\n" +
	"  echo 'door-scan 1 text - - refused 2 python=0123456789ab:3.12.1 git=0123456789ab:2.47.0 " +
	preflightOnlyDoorRule + "@12 " + preflightOnlyDoorRule + "@40'\n  exit 1 ;;\nesac\n" +
	"echo 'door-scan 1 text - - passed 1 0 door=stand-in'\n"

// preflightOnlyDoorGarbles is a door's text scan whose answer is no line of its grammar, exiting 0.
const preflightOnlyDoorGarbles = "#!/bin/sh\ncat > /dev/null\necho 'nothing the door would say'\n"

// writeDoorStandIn writes script, a stand-in for the door's text scan, where test's files go, and returns its path.
func writeDoorStandIn(test *testing.T, script string) string {
	test.Helper()
	door := filepath.Join(test.TempDir(), "door-scan")
	if writeError := executable_testing.WriteFile(door, []byte(script), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return door
}

// preflightOnlyQuoted is what a planted text carries after its house path, which no refusal may say.
const preflightOnlyQuoted = "quotedtail"

// committedMessage commits nothing on worktree a with a house subject and body after it, and returns the commit.
func (fixture *integrateJobFixture) committedMessage(body string) string {
	fixture.test.Helper()
	worktree := fixture.worktree("a")
	fixture.git(worktree, "commit", "-q", "--allow-empty", "-m", fixtureSubject("a message")+"\n\n"+body)
	return fixture.git(worktree, "rev-parse", "HEAD")
}

// A pull request whose messages Loom's land would refuse at the integration is refused by the preflight alone, exiting
// 1 before the type-check: a commit's message holding each house path, a title holding one, and a message past the
// bytes the door scans. Each is named by its short commit or as the title with the rule, never a word of the text past
// its mark, and every one refused is named in the one refusal while a clean commit beside them is not.
func TestThePreflightAloneRefusesAMessageThatCantGoPublic(test *testing.T) {
	test.Parallel()
	houseRule := "by the house-path rule (no `" + strings.Join(reportHousePaths[:len(reportHousePaths)-1], "`, `") +
		"` or `" + reportHousePaths[len(reportHousePaths)-1] + "` in a message)"
	type refusedRow struct {
		name string
		// make commits on worktree a and returns the title and the commits the refusal must name and must not.
		make func(fixture *integrateJobFixture) (string, []string, []string)
		// want is what the refusal says of each commit named, or of the title when no commit is.
		want string
	}
	rows := []refusedRow{}
	for _, mark := range reportHousePaths {
		rows = append(rows, refusedRow{"a message naming " + mark,
			func(fixture *integrateJobFixture) (string, []string, []string) {
				return preflightOnlyTitle, []string{fixture.committedMessage("read at " + mark + preflightOnlyQuoted)},
					nil
			}, houseRule})
	}
	rows = append(rows,
		refusedRow{"two messages and a clean one between", func(fixture *integrateJobFixture) (string, []string,
			[]string,
		) {
			first := fixture.committedMessage("read at " + reportHousePaths[0] + preflightOnlyQuoted)
			clean := fixture.committedMessage("read where it should be")
			last := fixture.committedMessage("read at " + reportHousePaths[len(reportHousePaths)-1] +
				preflightOnlyQuoted)
			return preflightOnlyTitle, []string{first, last}, []string{clean}
		}, houseRule},
		refusedRow{"a title naming a house path", func(fixture *integrateJobFixture) (string, []string, []string) {
			return "read at " + reportHousePaths[0] + preflightOnlyQuoted, nil, nil
		}, houseRule},
		refusedRow{"a message past the door's bound", func(fixture *integrateJobFixture) (string, []string, []string) {
			return preflightOnlyTitle, []string{fixture.committedMessage(strings.Repeat("word ", 13200))}, nil
		}, "bytes, past the 65536 the door scans, so it can't be checked; shorten it"},
	)
	for _, refused := range rows {
		test.Run(refused.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			title, named, clean := refused.make(fixture)
			ran := fixture.preflightOnly(nil, fixture.preflightOnlyArguments(fixture.git(fixture.repository,
				"rev-parse", "a"), title)...)
			if ran.exit != 1 || ran.output != "" || strings.Count(ran.errors, "cohere-dev: cohere is public") != 1 {
				test.Fatalf("the preflight exited %d and said %q, want 1 and one refusal:\n%s", ran.exit, ran.output,
					ran.errors)
			}
			wants := []string{}
			for _, commit := range named {
				wants = append(wants, "commit "+shortCommit(commit)+"'s message: ")
			}
			if len(named) == 0 {
				wants = append(wants, "the title: ")
			}
			for _, want := range wants {
				_, after, found := strings.Cut(ran.errors, want)
				if line, _, _ := strings.Cut(after, "\n"); !found || !strings.Contains(line, refused.want) {
					test.Errorf("the refusal doesn't name %q by %q:\n%s", want, refused.want, ran.errors)
				}
			}
			for _, commit := range clean {
				if strings.Contains(ran.errors, shortCommit(commit)) {
					test.Errorf("the refusal names the clean commit %s:\n%s", shortCommit(commit), ran.errors)
				}
			}
			if strings.Contains(ran.errors, preflightOnlyQuoted) {
				test.Errorf("the refusal quotes the text it refused:\n%s", ran.errors)
			}
			if calls := string(readMaybeMissing(test, fixture.goCalls)); strings.Contains(calls, "vet") {
				test.Errorf("a refused preflight type-checked anyway: %s", calls)
			}
		})
	}
}

// The door's text scan is asked of each message and the title where this machine has it (preflightOnlyDoorScanVariable)
// and read in the door's grammar: with none named, a clean branch passes and its clean line says the scan is unchecked
// here; a text the door refuses is refused naming its commit and the find's scanner and rule, never its offset or the
// text; a clean text passes saying nothing unchecked; and a door whose answer is no line of its grammar leaves the
// texts unchecked, the preflight passing on and saying so, neither refusing them nor calling them clean.
func TestThePreflightAloneAsksTheDoorsScanWhereItHasOne(test *testing.T) {
	test.Parallel()
	for _, asked := range []struct {
		name string
		// door is the stand-in's script, empty for no scanner named.
		door string
		bait bool
		// refused is what a refusal says after the commit it names, empty for a run that passes, and unchecked what
		// the clean line ends with, empty for one that says nothing unchecked.
		refused, unchecked string
	}{
		{name: "none named", unchecked: "; unchecked here: the door's text scan (" + preflightOnlyDoorScanVariable +
			" names no scanner here)\n"},
		{name: "a planted word found", door: preflightOnlyDoorRefuses, bait: true,
			refused: "'s message: by the door's scan, " + preflightOnlyDoorRule + "\n"},
		{name: "a clean text", door: preflightOnlyDoorRefuses},
		{name: "a door answering garbage", door: preflightOnlyDoorGarbles, bait: true,
			unchecked: ", the title (the door's answer isn't a line of its grammar (exit 0))\n"},
	} {
		test.Run(asked.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			body := "read where it should be"
			if asked.bait {
				body = "read beside the " + preflightOnlyDoorBait
			}
			commit := fixture.committedMessage(body)
			door := ""
			if asked.door != "" {
				door = writeDoorStandIn(test, asked.door)
			}
			ran := fixture.preflightOnly([]string{preflightOnlyDoorScanVariable + "=" + door},
				fixture.preflightOnlyArguments(commit, preflightOnlyTitle)...)
			if strings.Contains(ran.errors, preflightOnlyDoorBait) {
				test.Errorf("the preflight quotes the text the door was asked of:\n%s", ran.errors)
			}
			if asked.refused != "" {
				want := "commit " + shortCommit(commit) + asked.refused
				if ran.exit != 1 || !strings.Contains(ran.errors, want) || strings.Contains(ran.errors, "@12") {
					test.Fatalf("the preflight exited %d, want 1 saying %q and no offset:\n%s", ran.exit, want,
						ran.errors)
				}
				return
			}
			if ran.exit != 0 || !strings.HasPrefix(ran.output, "preflight clean onto ") ||
				strings.Contains(ran.errors, "by the door's scan") {
				test.Fatalf("the preflight exited %d and said %q, want 0 and clean:\n%s", ran.exit, ran.output,
					ran.errors)
			}
			if (asked.unchecked == "" && strings.Contains(ran.output, "unchecked")) ||
				(asked.unchecked != "" && !strings.HasSuffix(ran.output, asked.unchecked)) {
				test.Errorf("the clean line %q, want it to end %q, or to say nothing unchecked when that's empty",
					ran.output, asked.unchecked)
			}
		})
	}
}
