package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/steward"
)

// loomSavedName is the file beside loomCountsName the runner's verdict-cache program appends a line to for each package
// Loom's snapshot saved the job from running: `<import path> <seconds>`, the seconds the run it recorded took, as go's
// own ok line says them. It writes one only for a passing package's output the shared folder missed and the snapshot
// answered, never for a test log (loom-node's verdict_cache.go and owned_verdict_cache.go, #z0dyerq), so a line is one
// package run the tests replayed rather than ran, plain or -race.
const loomSavedName = ".loom-saved"

// countVerdictsSavedSeconds is the Count the Tests step says the saved seconds in, by the name Loom's framed report
// reader takes.
const countVerdictsSavedSeconds = "VerdictsSavedSeconds"

// loomSnapshotName is the file beside loomCountsName the runner writes how many results the snapshot it laid for the
// job holds in: a number alone, or `unread` when the snapshot didn't open (#t2ph9m0). An empty file was still being
// written.
const loomSnapshotName = ".loom-snapshot"

// loomSavedLine is a loomSavedName line: an import path with no space in it, one space, and seconds in decimals.
var loomSavedLine = regexp.MustCompile(`^[^\s\x00]+ ([0-9]+(?:\.[0-9]+)?)$`)

// verdictsSaved is what Loom's snapshot saved the tests: the package runs it answered, and the seconds those took when
// they were recorded, on whichever box that was.
type verdictsSaved struct {
	runs    int
	seconds float64
}

// jobVerdictCounts are the tests' test-result cache gets by where they were answered, and what the snapshot's saved,
// nil when that couldn't be read.
type jobVerdictCounts struct {
	gets  gotest.VerdictCounts
	saved *verdictsSaved
}

// WriteCounts writes the gets as steward-go names them (gotest.VerdictCounts.WriteCounts), and the saved seconds, whole
// ones, when they were read, each once. The saved seconds are written though a get's Count is refused, and every
// refusal is answered.
func (counts jobVerdictCounts) WriteCounts(stepContext *steward.Context) error {
	getsError := counts.gets.WriteCounts(stepContext)
	if counts.saved == nil {
		return getsError
	}
	savedError := stepContext.Count(countVerdictsSavedSeconds, uint64(math.Round(counts.saved.seconds)))
	if savedError != nil {
		savedError = fmt.Errorf("the %s count couldn't be written: %w", countVerdictsSavedSeconds, savedError)
	}
	return errors.Join(getsError, savedError)
}

// readVerdictsSaved is what the lines of the saved file start names, past its size before the tests, add up to, beside
// snapshotGets, the gets the snapshot answered. With no such get nothing was saved. With some and no line, the runner
// named no package for what it answered, so what they saved is unread, never none, and so it is when the file can't be
// read, or when any line isn't one the runner writes.
func readVerdictsSaved(start gotest.VerdictCountsStart, snapshotGets uint64) (verdictsSaved, error) {
	if snapshotGets == 0 {
		return verdictsSaved{}, nil
	}
	contents, readError := os.ReadFile(start.Path)
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		return verdictsSaved{}, readError
	}
	if int64(len(contents)) < start.Offset {
		return verdictsSaved{}, fmt.Errorf("%s is %d bytes, shorter than the %d it was before the tests: %w",
			start.Path, len(contents), start.Offset, io.ErrUnexpectedEOF)
	}
	written := string(contents[start.Offset:])
	if written == "" {
		return verdictsSaved{}, fmt.Errorf("the runner named no package it saved in %s", loomSavedName)
	}
	saved := verdictsSaved{}
	for line := range strings.Lines(written) {
		match := loomSavedLine.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if match == nil || !strings.HasSuffix(line, "\n") {
			return verdictsSaved{}, fmt.Errorf("a line of %s is no package and its seconds: %q", loomSavedName, line)
		}
		seconds, parseError := strconv.ParseFloat(match[1], 64)
		if parseError != nil {
			return verdictsSaved{}, fmt.Errorf("a line of %s holds no seconds: %w", loomSavedName, parseError)
		}
		saved.runs++
		saved.seconds += seconds
	}
	return saved, nil
}

// snapshotHeldSaid says how many results Loom's snapshot held, by the note at path, so a snapshot that held nothing
// never reads like one nothing was needed from. Anything but a number, a missing note among it, is unread, never 0.
func snapshotHeldSaid(path string) string {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return fmt.Sprintf("how many results the snapshot held unread: %v", readError)
	}
	held, parseError := strconv.ParseUint(strings.TrimSpace(string(contents)), 10, 64)
	switch {
	case parseError != nil:
		return fmt.Sprintf("how many results the snapshot held unread: %s holds %q", loomSnapshotName, contents)
	case held == 0:
		return "the snapshot was empty"
	}
	return fmt.Sprintf("the snapshot held %d results", held)
}

// verdictsSavedSaid says what Loom's snapshot saved, or why that is unread, as the verdicts line ends.
func verdictsSavedSaid(saved verdictsSaved, savedError error) string {
	switch {
	case savedError != nil:
		return fmt.Sprintf("the minutes Loom's snapshot saved unread: %v", savedError)
	case saved.runs == 0:
		return "no package run saved by Loom's snapshot"
	}
	return fmt.Sprintf("about %.1f minutes saved by Loom's snapshot, the time its %d package runs took when recorded",
		saved.seconds/60, saved.runs)
}
