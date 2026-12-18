package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// The pool's record of its runs (#ga69426, system_cohere's ruling 3).
//
// Every run that takes a pool token, exec, test, build, vet, verify's and submit's, appends one line of JSON to
// runRecordFile in the pool's directory when it gives the token back: when it arrived, what it ran, whether it was a
// commit gate, how long it waited, how many tokens it held at its widest, the borrow policy of the hour, how long it
// took and how it ended, and each borrowed token it gave back to someone waiting. The record is what the hourly policy
// is judged by: which rule served the commit gates better, read from the runs themselves rather than from anyone's
// memory of a slow afternoon. A run inside a parent's share takes no token and writes nothing, since its parent's line
// covers it, and neither does work given the whole box, which never joins the pool.
//
// Each line is one write to a file opened append-only, so lines from runs ending at once never interleave. Past
// runRecordBound the file is renamed to runRecordRotatedFile, replacing the one before, so the record holds the last
// ten to twenty mebibytes of runs and never fills the disk. Two runs that both find the file past the bound can both
// rename it, the second moving the first's fresh file over the full one it just kept: the cost is one generation of a
// measurement's record, on a rotation every few weeks, which a lock on every run's way out would not be worth.
//
// A run that can't write its line says so on one line and ends as it would have: the record watches the runs, and never
// decides one.

// runRecordFile is the record's name in the pool directory, beside the tickets' queue.
const runRecordFile = "runs.jsonl"

// runRecordRotatedFile is the record's last generation, which the record becomes once it passes runRecordBound.
const runRecordRotatedFile = "runs.1.jsonl"

// runRecordBound is how large the record grows before it is rotated: 10 MiB, some tens of thousands of runs.
const runRecordBound = 10 << 20

// runRecord is one run's line in the record.
type runRecord struct {
	// Started is when the run arrived for its token, before any wait.
	Started time.Time `json:"started"`
	// Verb is the steward verb the run is: exec, test, build, vet, verify, submit or global-update.
	Verb string `json:"verb"`
	// What is the work as its ticket and its holder line describe it.
	What string `json:"what"`
	// Gate is whether the run was a commit gate (`steward exec --gate`).
	Gate bool `json:"gate"`
	// WaitedMilliseconds is how long the run waited in line for its token.
	WaitedMilliseconds int64 `json:"waitedMilliseconds"`
	// Tokens is the most tokens the run held at once, its own and those it borrowed.
	Tokens int `json:"tokens"`
	// BorrowPolicy is the hour's borrow policy when the run took its token (readBorrowPolicy). It binds only commit
	// gates; a run that is not one is recorded under it too, so the runs a gate's wider borrowing kept waiting are
	// read in the hours it ruled.
	BorrowPolicy borrowPolicy `json:"borrowPolicy"`
	// WallMilliseconds is the run's whole time, from Started to the token given back, its wait included.
	WallMilliseconds int64 `json:"wallMilliseconds"`
	// ExitCode is the run's exit code.
	ExitCode int `json:"exitCode"`
	// HandedBack is every borrowed token the run gave back between two of its batches because someone waited in line
	// (lanes.go), each with when and how many waited, so a commit gate's wait reads beside the handback that ended
	// it. A run that gave none back writes none.
	HandedBack []runHandback `json:"handedBack,omitempty"`
}

// recordRun appends record to the run record in directory, and on a failure says so on errorStream, one line, and
// nothing more: the run ends as it would have.
func recordRun(directory string, record runRecord, errorStream io.Writer) {
	if appendError := appendRunRecord(directory, record); appendError != nil {
		// Ignored: a line about the record that can't be said either has nowhere left to go, and the run ends as it
		// would have.
		_, _ = fmt.Fprintf(errorStream, "steward: this run is not in the pool's record (%s): %v\n",
			filepath.Join(directory, runRecordFile), appendError)
	}
}

// appendRunRecord appends record to the run record in directory as one line, in one write, rotating the record first
// once it has passed runRecordBound.
func appendRunRecord(directory string, record runRecord) error {
	line, marshalError := json.Marshal(record)
	if marshalError != nil {
		return marshalError
	}
	path := filepath.Join(directory, runRecordFile)
	information, statError := os.Stat(path)
	switch {
	case statError == nil && information.Mode().IsRegular() && information.Size() > runRecordBound:
		if renameError := os.Rename(path, filepath.Join(directory, runRecordRotatedFile)); renameError != nil {
			return fmt.Errorf("rotating the record past %d bytes: %w", runRecordBound, renameError)
		}
	case statError != nil && !errors.Is(statError, fs.ErrNotExist):
		return statError
	}
	file, openError := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		return openError
	}
	// One write of the whole line: with O_APPEND the kernel places each write at the end as one piece, so lines from
	// runs ending at once land whole, one after another.
	_, writeError := file.Write(append(line, '\n'))
	return errors.Join(writeError, file.Close())
}
