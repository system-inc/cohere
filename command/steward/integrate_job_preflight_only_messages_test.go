//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// verify --preflight-only's messages step (preflightOnlyMessages, #xg8w9hk): each commit's message the head
// brings and the title, held to what Loom's land refuses at the integration since cohere is public, so a message that
// can't go public is refused in seconds rather than after a queue cycle, as #437 was three times in a night.

// preflightOnlyLandScanPasses is a stand-in land scan that passes every text, as Loom's own passes a clean one.
const preflightOnlyLandScanPasses = "#!/bin/sh\ncat > /dev/null\necho 'door-scan 1 text - - passed 1 0 door=stand-in'\n"

// preflightOnlyLandScanBait is the word preflightOnlyLandScanRefuses finds, and preflightOnlyLandScanRule the rule it
// names.
const (
	preflightOnlyLandScanBait = "scanbait"
	preflightOnlyLandScanRule = "loom:planted-rule"
)

// preflightOnlyLandScanRefuses is a stand-in land scan that refuses a text holding preflightOnlyLandScanBait in its
// grammar, naming preflightOnlyLandScanRule twice at two offsets, exiting 1, and passes any other.
const preflightOnlyLandScanRefuses = "#!/bin/sh\ntext=$(cat)\ncase \"$text\" in\n*" + preflightOnlyLandScanBait +
	"*)\n  echo 'door-scan 1 text - - refused 2 python=0123456789ab:3.12.1 git=0123456789ab:2.47.0 " +
	preflightOnlyLandScanRule + "@12 " + preflightOnlyLandScanRule + "@40'\n  exit 1 ;;\nesac\n" +
	"echo 'door-scan 1 text - - passed 1 0 door=stand-in'\n"

// preflightOnlyLandScanGarbles is a stand-in land scan whose answer is no line of its grammar, exiting 0.
const preflightOnlyLandScanGarbles = "#!/bin/sh\ncat > /dev/null\necho 'nothing the scan would say'\n"

// writeLandScanStandIn writes script, a stand-in for Loom's land scan, where test's files go, and returns its path.
func writeLandScanStandIn(test *testing.T, script string) string {
	test.Helper()
	standIn := filepath.Join(test.TempDir(), "land-scan")
	if writeError := executable_testing.WriteFile(standIn, []byte(script), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return standIn
}

// preflightOnlyQuoted is what a planted text carries after its machine path, which no refusal may say.
const preflightOnlyQuoted = "quotedtail"

// committedMessage commits nothing on worktree a with a subject in our shape and body after it, and returns the
// commit.
func (fixture *integrateJobFixture) committedMessage(body string) string {
	fixture.test.Helper()
	worktree := fixture.worktree("a")
	fixture.git(worktree, "commit", "-q", "--allow-empty", "-m", fixtureSubject("a message")+"\n\n"+body)
	return fixture.git(worktree, "rev-parse", "HEAD")
}

// A pull request whose messages Loom's land would refuse at the integration is refused by the preflight alone, exiting
// 1 before the type-check: a commit's message holding each machine path, a title holding one, and a message past the
// bytes Loom's land scan reads. Each is named by its short commit or as the title with the rule, in Loom's own words,
// never a word of the text past its mark, and every one refused is named in the one refusal while a clean commit beside
// them is not.
func TestThePreflightAloneRefusesAMessageThatCantGoPublic(test *testing.T) {
	test.Parallel()
	machineRule := "by the machine-path rule (no `" +
		strings.Join(reportMachinePaths[:len(reportMachinePaths)-1], "`, `") + "` or `" +
		reportMachinePaths[len(reportMachinePaths)-1] + "` in a message)"
	type refusedRow struct {
		name string
		// make commits on worktree a and returns the title and the commits the refusal must name and must not.
		make func(fixture *integrateJobFixture) (string, []string, []string)
		// want is what the refusal says of each commit named, or of the title when no commit is.
		want string
	}
	rows := []refusedRow{}
	for _, mark := range reportMachinePaths {
		rows = append(rows, refusedRow{"a message naming " + mark,
			func(fixture *integrateJobFixture) (string, []string, []string) {
				return preflightOnlyTitle, []string{fixture.committedMessage("read at " + mark + preflightOnlyQuoted)},
					nil
			}, machineRule})
	}
	rows = append(rows,
		refusedRow{"two messages and a clean one between", func(fixture *integrateJobFixture) (string, []string,
			[]string,
		) {
			first := fixture.committedMessage("read at " + reportMachinePaths[0] + preflightOnlyQuoted)
			clean := fixture.committedMessage("read where it should be")
			last := fixture.committedMessage("read at " + reportMachinePaths[len(reportMachinePaths)-1] +
				preflightOnlyQuoted)
			return preflightOnlyTitle, []string{first, last}, []string{clean}
		}, machineRule},
		refusedRow{"a title naming a machine path", func(fixture *integrateJobFixture) (string, []string, []string) {
			return "read at " + reportMachinePaths[0] + preflightOnlyQuoted, nil, nil
		}, machineRule},
		refusedRow{"a message past the scan's bound", func(fixture *integrateJobFixture) (string, []string, []string) {
			return preflightOnlyTitle, []string{fixture.committedMessage(strings.Repeat("word ", 13200))}, nil
		}, "bytes, past the 65536 Loom's land scan reads, so it can't be checked; shorten it"},
	)
	for _, refused := range rows {
		test.Run(refused.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			title, named, clean := refused.make(fixture)
			ran := fixture.preflightOnly(nil, fixture.preflightOnlyArguments(fixture.git(fixture.repository,
				"rev-parse", "a"), title)...)
			if ran.exit != 1 || ran.output != "" || strings.Count(ran.errors, "steward: cohere is public") != 1 {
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

// Loom's land scan is asked of each message and the title where this machine has it (preflightOnlyLandScanVariable)
// and read in the scan's grammar: with none named, a clean branch passes and its clean line says the scan is unchecked
// here; a text the scan refuses is refused naming its commit and the find's scanner and rule, never its offset or the
// text; a clean text passes saying nothing unchecked; and a scan whose answer is no line of its grammar leaves the
// texts unchecked, the preflight passing on and saying so, neither refusing them nor calling them clean.
func TestThePreflightAloneAsksLoomsLandScanWhereItHasOne(test *testing.T) {
	test.Parallel()
	for _, asked := range []struct {
		name string
		// script is the stand-in's script, empty for no scanner named.
		script string
		bait   bool
		// refused is what a refusal says after the commit it names, empty for a run that passes, and unchecked what
		// the clean line ends with, empty for one that says nothing unchecked.
		refused, unchecked string
	}{
		{name: "none named", unchecked: "; unchecked here: Loom's land scan (" + preflightOnlyLandScanVariable +
			" names no scanner here)\n"},
		{name: "a planted word found", script: preflightOnlyLandScanRefuses, bait: true,
			refused: "'s message: by Loom's land scan, " + preflightOnlyLandScanRule + "\n"},
		{name: "a clean text", script: preflightOnlyLandScanRefuses},
		{name: "a scan answering garbage", script: preflightOnlyLandScanGarbles, bait: true,
			unchecked: ", the title (the land scan's answer isn't a line of its grammar (exit 0))\n"},
	} {
		test.Run(asked.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			body := "read where it should be"
			if asked.bait {
				body = "read beside the " + preflightOnlyLandScanBait
			}
			commit := fixture.committedMessage(body)
			scanner := ""
			if asked.script != "" {
				scanner = writeLandScanStandIn(test, asked.script)
			}
			ran := fixture.preflightOnly([]string{preflightOnlyLandScanVariable + "=" + scanner},
				fixture.preflightOnlyArguments(commit, preflightOnlyTitle)...)
			if strings.Contains(ran.errors, preflightOnlyLandScanBait) {
				test.Errorf("the preflight quotes the text the scan was asked of:\n%s", ran.errors)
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
				strings.Contains(ran.errors, "by Loom's land scan") {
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

// A refusal's finds are read by each scanner Loom's land scan names: gitleaks, loom, its own, and house, the word its
// own wrote before. Each find is said as its scanner and rule, and a scanner the scan never names breaks the line's
// shape, so nothing of it is said.
func TestALandScanRefusalIsReadByEachScannerItNames(test *testing.T) {
	test.Parallel()
	for _, read := range []struct {
		name string
		find string
		want string
	}{
		{"a gitleaks find", "gitleaks:generic-api-key@12", "gitleaks:generic-api-key"},
		{"a house find", "house:planted-rule@12", "house:planted-rule"},
		{"a loom find", "loom:planted-rule@12", "loom:planted-rule"},
		{"a scanner the scan never names", "elsewhere:planted-rule@12", ""},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			if said := preflightOnlyLandScanFinds([]string{"1", "python=0123456789ab:3.12.1",
				"git=0123456789ab:2.47.0", read.find}); said != read.want {
				test.Errorf("the finds %q read as %q, want %q", read.find, said, read.want)
			}
		})
	}
}
