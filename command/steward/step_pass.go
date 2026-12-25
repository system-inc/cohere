package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A step's pass travels between the merging Macs through the runner's verdict-cache program (#fm9c50d), as a whole tree
// reader's does (whole_tree_stage_travel.go): Shackler and Sun1 compute one key for the same Swift inputs, and each ran
// the Swift tests anyway, 34 times in a week at a key the other had passed. One Mac's word stands for the other's run
// only so far, since a key can't name everything that decides a run: one key was green on Shackler's 16 cores and hung
// on Sun1's 14 (#e0nbrqs). So:
//
//   - A pass is used for a day from its run's own end (stepPassLife), and never filed as this Mac's own, so each Mac
//     tries a key itself within a day of being spared it. Its own pass keeps no such limit, as before.
//   - Only a run puts one, once its job has passed (putStepPasses). A landing that used one, or replayed its own, puts
//     nothing, so no pass outlives its run's day.
//   - A Mac that has seen a key red runs the step there itself, and puts no pass of it (stepPassRoad.noteRed), so a
//     pass never hides a red.
//
// Nothing about a pass that doesn't travel fails the job or holds it past the program's own bounds
// (verdictCacheWaits): with no program, no answer or an answer that doesn't read, the step runs, and the account says
// why.

// stepPassNamespace opens a step's pass's first line, and its action ID. Loom's two lists of what may travel hold it
// with the one step swiftTestsStep names, so another step is a new ask of Loom's.
const stepPassNamespace = "cohere-step-pass"

// swiftTestsStep is the name of the step that runs the Swift package's tests, in the replay store and in its passes.
const swiftTestsStep = "swift-tests"

// stepPassLife is how long after its run ended a pass another Mac made is used here.
const stepPassLife = 24 * time.Hour

// stepPassSaidMost is the most bytes what a pass says of its run may be: a landing's line, its first skipped tests
// named.
const stepPassSaidMost = 4096

// The parts of a pass's body a fetched one is held to: its key, sha256 in hex; and its line of where and when it ran.
var (
	stepPassKey = regexp.MustCompile(`^[0-9a-f]{64}$`)
	stepPassRan = regexp.MustCompile(`^ran on ([A-Za-z0-9][A-Za-z0-9._-]{0,63}), ended (\S+)$`)
)

// stepPass is one passed run of a step as it travels.
type stepPass struct {
	// step and key are what passed, and inputs what the key was made of.
	step   string
	key    string
	inputs []string
	// said is what the landing said of the run, by the short commit of the merge it ran for, box the Mac it ran on, and
	// ended when it ended.
	said  string
	by    string
	box   string
	ended time.Time
}

// stepPassHeader is the first line of the body of step's pass at key, its newline included.
func stepPassHeader(step string, key string) string {
	return stepPassNamespace + " 1 " + step + " " + key + "\n"
}

// stepPassAction is the action ID step's pass at key is put and got under: the sha256 of stepPassNamespace, the step
// and the key, each ended by a zero byte but the last, so no action Go computes is ever one, and the runner recomputes
// it from the body's first line.
func stepPassAction(step string, key string) [sha256.Size]byte {
	return sha256.Sum256([]byte(stepPassNamespace + "\x00" + step + "\x00" + key))
}

// body is pass as it travels: its first line, what the landing said, who it ran for, where and when it ran, and a line
// for each input. A pass whose body wouldn't read back is an error, so none is put that no Mac could use.
func (pass stepPass) body() ([]byte, error) {
	written := []byte(stepPassHeader(pass.step, pass.key) + pass.said + "\nrecorded by " + pass.by + "\nran on " +
		pass.box + ", ended " + pass.ended.UTC().Format(time.RFC3339) + "\n" + strings.Join(pass.inputs, "\n") + "\n")
	if _, readError := readStepPass(written, pass.step, pass.key); readError != nil {
		return nil, readError
	}
	return written, nil
}

// readStepPass is the pass body holds, for the step and key it was asked under. A first line naming another, or a line
// that isn't body's own form of it, refuses the whole body, and so do inputs whose digest isn't the key, so a run of
// other inputs is never taken for this one's.
func readStepPass(body []byte, step string, key string) (stepPass, error) {
	if !stepPassKey.MatchString(key) {
		return stepPass{}, fmt.Errorf("%q is no key a pass can travel under", key)
	}
	header := stepPassHeader(step, key)
	rest, isAsked := strings.CutPrefix(string(body), header)
	if !isAsked {
		line, _, _ := strings.Cut(string(body), "\n")
		return stepPass{}, fmt.Errorf("its first line is %q, not %q", line, strings.TrimSuffix(header, "\n"))
	}
	lines := strings.Split(strings.TrimSuffix(rest, "\n"), "\n")
	if !strings.HasSuffix(rest, "\n") || len(lines) < 4 {
		return stepPass{}, errors.New("it holds no inputs")
	}
	// What it says goes into a landing's public message, so it is one printed line and nothing a terminal would obey.
	said := lines[0]
	if said == "" || len(said) > stepPassSaidMost || !utf8.ValidString(said) ||
		strings.ContainsFunc(said, func(letter rune) bool { return !unicode.IsPrint(letter) }) {
		return stepPass{}, fmt.Errorf("what it says of its run is no printed line of %d bytes at most",
			stepPassSaidMost)
	}
	if !wholeTreePassRecorder.MatchString(lines[1]) {
		return stepPass{}, fmt.Errorf("its third line is %q, naming no commit as its recorder", lines[1])
	}
	ran := stepPassRan.FindStringSubmatch(lines[2])
	if ran == nil {
		return stepPass{}, fmt.Errorf("its fourth line is %q, not where and when it ran", lines[2])
	}
	ended, endedError := time.Parse(time.RFC3339, ran[2])
	if endedError != nil {
		return stepPass{}, fmt.Errorf("when it says it ended doesn't read: %w", endedError)
	}
	inputs := lines[3:]
	if digest := sha256.Sum256([]byte(strings.Join(inputs, "\n"))); hex.EncodeToString(digest[:]) != key {
		return stepPass{}, fmt.Errorf("its inputs digest to %x, not its key", digest)
	}
	return stepPass{step: step, key: key, inputs: inputs, said: said,
		by: strings.TrimPrefix(lines[1], "recorded by "), box: ran[1], ended: ended}, nil
}

// unusable is why pass can't stand for a run here at now, nil when it can: one that ended more than stepPassLife ago,
// or ahead of now, whose day would run on.
func (pass stepPass) unusable(now time.Time) error {
	age := now.Sub(pass.ended)
	if age < 0 {
		return fmt.Errorf("it says it ended at %s, ahead of this Mac's clock", pass.ended.UTC().Format(time.RFC3339))
	}
	if age > stepPassLife {
		return fmt.Errorf("it ended %s ago, and a pass another Mac made stands for %s", age.Round(time.Minute),
			stepPassLife)
	}
	return nil
}

// madeBy names the run pass is of: the Mac it ran on, the commit it ran for, whose landing names its job, and when it
// ended.
func (pass stepPass) madeBy() string {
	return fmt.Sprintf("%s's run for %s, ended %s", pass.box, pass.by, pass.ended.UTC().Format(time.RFC3339))
}
