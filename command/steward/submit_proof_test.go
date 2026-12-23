//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// submit's proof line (submit_proof.go, #pgee1sk): once the pull request is open, the proof Loom keeps for it at its
// head is said on one line, and only a Red naming a failing package refuses.

// submitProofHead is the head each recorded answer is read at, and submitProofMergeRecorded the merge a proof tested.
const (
	submitProofHead           = "0123456789abcdef0123456789abcdef01234567"
	submitProofMergeRecorded  = "fedcba9876543210fedcba9876543210fedcba98"
	submitProofRefusalOfAlpha = "this pull request's proof is red at its head 01234567, failing " +
		"example.com/fixture/alpha.TestAlpha, so it must not be queued until that test passes"
)

// submitProofRecorded is an answer as Loom sends it, the fields after state each given, in the order Loom writes them.
func submitProofRecorded(state string, rest string) []byte {
	return []byte(`{"state":"` + state + `",` + rest + "}\n")
}

// Each state's line as submit says it, read from answers recorded in Loom's shape, the reader handed the pull
// request's number from gh's address and the head; a Red naming a failing package refuses, and nothing else does: no
// proof yet, one queued or running, a green, an ended one, a Red naming no package, which is Loom's road and not the
// pull request's, and every answer that reads as unread.
func TestSubmitSaysTheProofAtItsHead(test *testing.T) {
	test.Parallel()
	for _, recorded := range []struct {
		name    string
		reading submitProofReading
		// unset is a reader never handed, submitProofReaderVariable unset; failed a reader that never answered.
		unset   bool
		failed  error
		line    string
		refusal string
	}{
		{name: "None", reading: submitProofReading{output: submitProofRecorded("None",
			`"job":null,"testMerge":null,"endedAt":null,"failing":[],"failingMore":0,"step":null`)},
			line: "proof: none yet for 01234567"},
		{name: "Queued", reading: submitProofReading{output: submitProofRecorded("Queued",
			`"job":"J-4kq8z2m","testMerge":null,"endedAt":null,"failing":[],"failingMore":0,"step":null`)},
			line: "proof: Queued J-4kq8z2m"},
		{name: "Running", reading: submitProofReading{output: submitProofRecorded("Running",
			`"job":"J-4kq8z2m","testMerge":"`+submitProofMergeRecorded+`","endedAt":null,"failing":[],`+
				`"failingMore":0,"step":null`)},
			line: "proof: Running J-4kq8z2m"},
		{name: "Green", reading: submitProofReading{output: submitProofRecorded("Green",
			`"job":"J-4kq8z2m","testMerge":"`+submitProofMergeRecorded+`","endedAt":"2026-12-06T10:15:00.000Z",`+
				`"failing":[],"failingMore":0,"step":null`)},
			line: "proof: Green J-4kq8z2m"},
		{name: "Ended", reading: submitProofReading{output: submitProofRecorded("Ended",
			`"job":"J-4kq8z2m","testMerge":null,"endedAt":"2026-12-06T10:15:00Z","failing":[],"failingMore":0,`+
				`"step":null`)},
			line: "proof: Ended J-4kq8z2m, neither green nor red"},
		{name: "Red with a test", reading: submitProofReading{output: submitProofRecorded("Red",
			`"job":"J-4kq8z2m","testMerge":"`+submitProofMergeRecorded+`","endedAt":"2026-12-06T10:15:00Z",`+
				`"failing":[{"package":"example.com/fixture/alpha","test":"TestAlpha"},`+
				`{"package":"example.com/fixture/beta","test":null}],"failingMore":3,"step":"tests"`)},
			line:    "proof: Red J-4kq8z2m at tests: example.com/fixture/alpha.TestAlpha and 4 more",
			refusal: submitProofRefusalOfAlpha},
		{name: "Red with a package and no test", reading: submitProofReading{output: submitProofRecorded("Red",
			`"job":"J-4kq8z2m","testMerge":"`+submitProofMergeRecorded+`","endedAt":"2026-12-06T10:15:00Z",`+
				`"failing":[{"package":"example.com/fixture/beta","test":null}],"failingMore":0,"step":"build"`)},
			line: "proof: Red J-4kq8z2m at build: example.com/fixture/beta",
			refusal: "this pull request's proof is red at its head 01234567, naming the package " +
				"example.com/fixture/beta, so it must not be queued until its tests pass"},
		{name: "Red naming nothing", reading: submitProofReading{output: submitProofRecorded("Red",
			`"job":"J-4kq8z2m","testMerge":"`+submitProofMergeRecorded+`","endedAt":"2026-12-06T10:15:00Z",`+
				`"failing":[],"failingMore":0,"step":"copy"`)},
			line: "proof: Red J-4kq8z2m at copy, naming no failing package: Loom's road, not this pull request's, " +
				"so it holds nothing back"},
		{name: "an unknown field", reading: submitProofReading{output: submitProofRecorded("Red",
			`"job":"J-4kq8z2m","testMerge":null,"endedAt":null,"failing":[{"package":"example.com/fixture/alpha",`+
				`"test":"TestAlpha"}],"failingMore":0,"step":"tests","verdict":"Red"`)},
			line: `proof: unread, since Loom's answer doesn't read as a proof: it holds the field "verdict", which ` +
				`isn't one of state, job, testMerge, endedAt, failing, failingMore, step`},
		{name: "an unknown field in a failing package", reading: submitProofReading{output: submitProofRecorded("Red",
			`"job":"J-4kq8z2m","testMerge":null,"endedAt":null,"failing":[{"package":"example.com/fixture/alpha",`+
				`"test":"TestAlpha","seconds":3}],"failingMore":0,"step":"tests"`)},
			line: `proof: unread, since Loom's answer doesn't read as a proof: a failing package: it holds the field ` +
				`"seconds", which isn't one of package, test`},
		{name: "a field named in another case", reading: submitProofReading{output: []byte(`{"State":"Red",` +
			`"job":"J-4kq8z2m","testMerge":null,"endedAt":null,"failing":[{"package":"example.com/fixture/alpha",` +
			`"test":"TestAlpha"}],"failingMore":0,"step":"tests"}`)},
			line: `proof: unread, since Loom's answer doesn't read as a proof: it holds the field "State", which ` +
				`isn't one of state, job, testMerge, endedAt, failing, failingMore, step`},
		{name: "a state outside the set", reading: submitProofReading{output: submitProofRecorded("Amber",
			`"job":"J-4kq8z2m","testMerge":null,"endedAt":null,"failing":[],"failingMore":0,"step":null`)},
			line: `proof: unread, since Loom's answer doesn't read as a proof: its state "Amber" is none of None, ` +
				`Queued, Running, Green, Red, Ended`},
		{name: "a Red naming no job", reading: submitProofReading{output: submitProofRecorded("Red",
			`"job":null,"testMerge":null,"endedAt":null,"failing":[{"package":"example.com/fixture/alpha",`+
				`"test":"TestAlpha"}],"failingMore":0,"step":"tests"`)},
			line: "proof: unread, since Loom's answer doesn't read as a proof: a Red proof names no job"},
		{name: "a second answer after the first", reading: submitProofReading{output: append(
			submitProofRecorded("None", `"job":null,"testMerge":null,"endedAt":null,"failing":[],"failingMore":0,`+
				`"step":null`), []byte("{}\n")...)},
			line: "proof: unread, since Loom's answer doesn't read as a proof: more follows its answer"},
		{name: "Loom serving no proofs", reading: submitProofReading{exit: 208,
			words: "Loom serves no proofs on this road"},
			line: "proof: Loom serves no proofs, so none was read"},
		{name: "a refused read", reading: submitProofReading{exit: 210, words: "the client token was refused"},
			line: "proof: unread, since the reader refused the read: the client token was refused"},
		{name: "a refused command line", reading: submitProofReading{exit: 211, words: "--head takes 40 hex"},
			line: "proof: unread, since the reader refused its command line: --head takes 40 hex"},
		{name: "a reader that never answered", failed: errors.New("the reader gave no answer"),
			line: "proof: unread: the reader gave no answer"},
		{name: "the reader unset", unset: true,
			line: "proof: unread, since COHERE_PROOF_READER names no ahra checkout to read Loom's proof with"},
	} {
		test.Run(recorded.name, func(test *testing.T) {
			test.Parallel()
			var reader submitProofReader = func(pullRequest int, head string) (submitProofReading, error) {
				if pullRequest != 7 || head != submitProofHead {
					test.Errorf("the reader was handed pull request %d at %s, want 7 at %s", pullRequest, head,
						submitProofHead)
				}
				return recorded.reading, recorded.failed
			}
			if recorded.unset {
				reader = submitProofReaderAt("")
			}
			line, refusal := submitProof(reader, submitAddress, submitProofHead)
			if line != recorded.line {
				test.Errorf("the line reads\n%s\nwant\n%s", line, recorded.line)
			}
			if refusal != recorded.refusal {
				test.Errorf("the refusal reads %q, want %q", refusal, recorded.refusal)
			}
		})
	}
}

// A reader is made only of a checkout that names one, so a variable set empty or to spaces is unset, and an address
// gh printed that names no pull request's number reads as unread, the reader never run.
func TestSubmitsProofReaderNeedsACheckoutAndANumber(test *testing.T) {
	test.Parallel()
	for _, checkout := range []string{"", "  "} {
		if submitProofReaderAt(checkout) != nil {
			test.Errorf("the checkout %q made a reader", checkout)
		}
	}
	read := false
	line, refusal := submitProof(func(int, string) (submitProofReading, error) {
		read = true
		return submitProofReading{}, nil
	}, "https://github.com/system-inc/cohere/pull/7a", submitProofHead)
	if want := `proof: unread, since gh's address "https://github.com/system-inc/cohere/pull/7a" names no pull ` +
		`request's number`; line != want || refusal != "" || read {
		test.Errorf("an address naming no number said %q, refusal %q, read %v, want %q and no read", line, refusal,
			read, want)
	}
}

// With COHERE_PROOF_READER naming a checkout, submit runs the checkout's verb in it, handed the pull request's number
// and the head, once the pull request is open; a Red naming a failing test is said before the address, which is still
// the last line, the refusal follows in steward's words, and submit exits 1. The checkout is a stand-in that refuses a
// box, so the checks run here, and whose verb keeps where it ran and what it was handed and prints a recorded Red.
func TestSubmitRefusesAProofRedAtItsHead(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	worktree := fixture.worktree("a")
	fixture.commitOn(worktree, map[string]string{"alpha/third.go": "package alpha\n"}, fixtureSubject("a third file"))
	head := fixture.git(worktree, "rev-parse", "HEAD")
	checkout := test.TempDir()
	reads := filepath.Join(test.TempDir(), "reads")
	verb := filepath.Join(checkout, "node_modules", ".bin", "ahra")
	if makeError := os.MkdirAll(filepath.Dir(verb), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	answer := submitProofRecorded("Red", `"job":"J-4kq8z2m","testMerge":"`+submitProofMergeRecorded+`",`+
		`"endedAt":"2026-12-06T10:15:00Z","failing":[{"package":"example.com/fixture/alpha","test":"TestAlpha"}],`+
		`"failingMore":0,"step":"tests"`)
	if writeError := executable_testing.WriteFile(verb, []byte("#!/bin/sh\n"+
		"[ \"$2\" != job ] || exit 210\n{ pwd -P; printf '%s\\n' \"$@\"; } > "+
		shellQuoted(reads)+"\nprintf '%s' "+shellQuoted(string(answer))+"\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	ran := fixture.submit([]string{submitProofReaderVariable + "=" + checkout}, "--task", fixtureTask, "--title",
		submitFixtureTitle)
	lines := strings.Split(strings.TrimSuffix(ran.output, "\n"), "\n")
	if ran.exit != 1 || len(lines) < 2 || lines[len(lines)-1] != submitAddress || lines[len(lines)-2] !=
		"submit: proof: Red J-4kq8z2m at tests: example.com/fixture/alpha.TestAlpha" {
		test.Fatalf("submit exited %d and said %q, want 1 with the Red's line and then the address:\n%s", ran.exit,
			ran.output, ran.errors)
	}
	if want := "steward: this pull request's proof is red at its head " + shortCommit(head) + ", failing " +
		"example.com/fixture/alpha.TestAlpha, so it must not be queued until that test passes\n"; !strings.HasSuffix(
		ran.errors, want) {
		test.Errorf("submit's errors don't end %q:\n%s", want, ran.errors)
	}
	resolved, resolveError := filepath.EvalSymlinks(checkout)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if got, want := string(readMaybeMissing(test, reads)), resolved+"\nloom\nverdicts\nproof\n--repository\ncohere\n"+
		"--pull-request\n7\n--head\n"+head+"\n--json\n"; got != want {
		test.Errorf("the verb ran as\n%s\nwant\n%s", got, want)
	}
	if called := fixture.ghCalled(); called == nil {
		test.Error("gh never ran, so no pull request opened before the proof was read")
	}
}
