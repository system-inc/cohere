package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A keyed whole tree reader's pass travels through the runner's verdict-cache program (#treeshare), so a pass a landed
// job kept replays on a fresh layer as Go's own test results do, skipping the reader's run whole, rather than living
// only in the one runner's replay store: load's package reran 4m50s on #710 for want of one. A pass is one body
// (wholeTreePassHeader), put once its record is kept (keepWholeTreePasses) and got before the reader's record is looked
// for (plan), under an action ID derived from the body's own first line (wholeTreePassAction), which Loom's
// runner recomputes to tell a pass's body from a Go test's.
//
// Only the runner's own program over the shared folder carries them (verdictCacheProgram): with any other program, or
// none, nothing travels and the replay store is the folder alone, as before. Nothing about a pass that doesn't travel
// fails the job, since a reader with no pass runs: each failure is said on the account.
//
// A body is a claim, not a proof, so a pass is only as safe as who can put one. The job puts only passes it kept, and
// no test can put one: #v0ncj77's seal unsets the machine's cache program in every test process, so test code the job
// runs never reaches `GOCACHEPROG`, and Loom records only puts from a program no `.test` started.

// wholeTreePassMost is the most bytes a pass's body may be, Loom's own bound on a body (verdicts.BodyMost).
const wholeTreePassMost = 32 << 20

// wholeTreePassRecorder is a record's second line as recordContents writes it for a job: `recorded by` and the
// eight hex digits shortCommit names the job's merge by, a full commit. A fetched record's recorder is held to it, so
// a body can't put text of its own, a forged name or a terminal's escapes, into every later skip's line.
var wholeTreePassRecorder = regexp.MustCompile(`^recorded by [0-9a-f]{8}$`)

// wholeTreePassField is each field of a pass's first line: a reader's directory, its kind or its key, of the
// characters Loom's framing allows in a field, so no field holds a space or a newline.
var wholeTreePassField = regexp.MustCompile(`^[A-Za-z0-9._/+-]{1,200}$`)

// wholeTreePassKind is the word a pass's first line names its run by: `race` for a reader's -race run, `plain` for its
// plain one.
func wholeTreePassKind(race bool) string {
	if race {
		return "race"
	}
	return "plain"
}

// wholeTreePassSaid is what the replay store's record of a reader's pass says first, for its -race run when race is
// set, which a pass that travels is held to as well.
func wholeTreePassSaid(directory string, race bool) string {
	return "whole tree " + directory + raceSaid(race) + " passed"
}

// wholeTreePassHeader is a pass's body's first line, its newline included: `cohere-whole-tree-pass 1 <reader
// directory> <plain|race> <whole tree key>`, or an error when a field isn't one Loom's framing allows.
func wholeTreePassHeader(directory string, race bool, key string) (string, error) {
	for _, field := range []string{directory, key} {
		if !wholeTreePassField.MatchString(field) {
			return "", fmt.Errorf("%q is no field a pass's first line can hold", field)
		}
	}
	return "cohere-whole-tree-pass 1 " + directory + " " + wholeTreePassKind(race) + " " + key + "\n", nil
}

// wholeTreePassAction is the action ID a reader's pass is put and got under: the sha256 of `cohere-whole-tree-pass`,
// the reader's directory, its kind and its key, each ended by a zero byte but the last, so no action Go computes is
// ever one, and the runner recomputes it from the body's first line.
func wholeTreePassAction(directory string, race bool, key string) [sha256.Size]byte {
	return sha256.Sum256([]byte("cohere-whole-tree-pass\x00" + directory + "\x00" + wholeTreePassKind(race) + "\x00" +
		key))
}

// readWholeTreePass is the replay record body holds, for the reader, kind and key it was asked under. A first line
// naming another, or a record that isn't record's own form of that reader's pass at that key, refuses the whole
// body: its first line must say the reader's pass, its second who recorded it, and the rest must be the inputs whose
// digest is the key, as wholeTreeKey makes it, so a record of other inputs can never be filed under this key.
func readWholeTreePass(body []byte, directory string, race bool, key string) (string, error) {
	header, headerError := wholeTreePassHeader(directory, race, key)
	if headerError != nil {
		return "", headerError
	}
	record, isAsked := strings.CutPrefix(string(body), header)
	if !isAsked {
		line, _, _ := strings.Cut(string(body), "\n")
		return "", fmt.Errorf("its first line is %q, not %q", line, strings.TrimSuffix(header, "\n"))
	}
	lines := strings.Split(strings.TrimSuffix(record, "\n"), "\n")
	switch {
	case !strings.HasSuffix(record, "\n") || len(lines) < 3:
		return "", errors.New("its record holds no inputs")
	case lines[0] != wholeTreePassSaid(directory, race):
		return "", fmt.Errorf("its record says %q, not %q", lines[0], wholeTreePassSaid(directory, race))
	case !wholeTreePassRecorder.MatchString(lines[1]):
		return "", fmt.Errorf("its record's second line is %q, naming no commit as its recorder", lines[1])
	}
	if digest := sha256.Sum256([]byte(strings.Join(lines[2:], "\n"))); hex.EncodeToString(digest[:]) != key {
		return "", fmt.Errorf("its record's inputs digest to %x, not its key", digest)
	}
	return record, nil
}

// getWholeTreePass asks session's program for the pass of the reader of directory, its -race run when race is set, at
// key, when store holds no record at key, and files the record it answers in store, so the reader replays as if this
// runner had kept the pass. A record store already holds is never replaced, by its own check first and by
// writeNewFile against one written in between. A body that isn't the pass asked for is refused whole and filed
// nowhere, and every failure is said and leaves the store as it was.
func (stage *wholeTreeStage) getWholeTreePass(session *verdictCacheSession, store integrateJobReplay,
	directory string, race bool, key string) {
	if session.program == "" || store.directory == "" {
		return
	}
	if _, _, found := store.recorded(wholeTreeStep, key); found {
		return
	}
	said := directory + raceSaid(race)
	if _, headerError := wholeTreePassHeader(directory, race, key); headerError != nil {
		stage.say("whole tree %s: its pass isn't asked of the runner's verdict-cache program, since %v", said,
			headerError)
		return
	}
	client := session.started(stage.account)
	if client == nil {
		return
	}
	body, found, getError := client.get(wholeTreePassAction(directory, race, key), wholeTreePassMost)
	if getError != nil {
		stage.say("whole tree %s: its pass wasn't got from the runner's verdict-cache program: %v", said, getError)
		return
	}
	if !found {
		stage.say("whole tree %s: the runner's verdict-cache program keeps no pass of it at key %s", said,
			key[:min(12, len(key))])
		return
	}
	record, readError := readWholeTreePass(body, directory, race, key)
	if readError != nil {
		stage.say("whole tree %s: the pass the runner's verdict-cache program answered is refused, since %v", said,
			readError)
		return
	}
	path := store.recordPath(wholeTreeStep, key)
	wrote, writeError := false, os.MkdirAll(filepath.Dir(path), 0o755)
	if writeError == nil {
		wrote, writeError = writeNewFile(path, []byte(record))
	}
	switch {
	case writeError != nil:
		stage.say("whole tree %s: its pass from the runner's verdict-cache program couldn't be filed: %v", said,
			writeError)
	case wrote:
		stage.say("whole tree %s: its pass at key %s came from the runner's verdict-cache program", said,
			key[:min(12, len(key))])
	}
}

// putWholeTreePass hands session's program the pass of the reader of directory, its -race run when race is set, at
// key, record as the replay store kept it, called only once that record is kept (keepWholeTreePasses), so a refused or
// failed run, whose pass is never kept, puts nothing. Every failure is said.
func (stage *wholeTreeStage) putWholeTreePass(session *verdictCacheSession, store integrateJobReplay,
	directory string, race bool, key string, record string) {
	if session.program == "" || store.directory == "" {
		return
	}
	said := directory + raceSaid(race)
	header, headerError := wholeTreePassHeader(directory, race, key)
	if headerError == nil && len(header)+len(record) > wholeTreePassMost {
		headerError = fmt.Errorf("its body is %d bytes, past the %d a body may be", len(header)+len(record),
			wholeTreePassMost)
	}
	if headerError != nil {
		stage.say("whole tree %s: its pass wasn't put to the runner's verdict-cache program, since %v", said,
			headerError)
		return
	}
	client := session.started(stage.account)
	if client == nil {
		return
	}
	if putError := client.put(wholeTreePassAction(directory, race, key), []byte(header+record)); putError != nil {
		stage.say("whole tree %s: its pass wasn't put to the runner's verdict-cache program: %v", said, putError)
		return
	}
	stage.say("whole tree %s: its pass at key %s was put to the runner's verdict-cache program", said,
		key[:min(12, len(key))])
}

// writeNewFile writes contents to path only when path holds nothing, and reports whether it wrote: staged beside it
// under a name of its own, then linked into place, which never replaces a file another job put there between.
func writeNewFile(path string, contents []byte) (bool, error) {
	if _, statError := os.Lstat(path); statError == nil {
		return false, nil
	}
	staged, createError := os.CreateTemp(filepath.Dir(path), ".record-")
	if createError != nil {
		return false, createError
	}
	_, writeError := staged.Write(contents)
	if failure := errors.Join(writeError, staged.Close()); failure != nil {
		return false, errors.Join(failure, os.Remove(staged.Name()))
	}
	linkError := os.Link(staged.Name(), path)
	removeError := os.Remove(staged.Name())
	if errors.Is(linkError, os.ErrExist) {
		return false, removeError
	}
	if linkError != nil {
		return false, errors.Join(linkError, removeError)
	}
	return true, removeError
}
