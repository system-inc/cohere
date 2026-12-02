package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// verdictStoreName is the folder the job's verdict store is, beside its replay store's records, so a reader's verdicts
// outlive the job as its passes do (#8036dsv).
const verdictStoreName = "cohere-verdicts"

// verdictCountSuffix ends a store file holding the count line of a reader's last judging, which verdict_store writes
// beside its verdicts, named by the test binary's sha256 first.
const verdictCountSuffix = ".count"

// verdictStoreKeptFor is how long the sweep keeps a store file of a binary no reader of this job ran: one another job's
// binary, or this reader's before an edit, which the next run under it may still replay from.
const verdictStoreKeptFor = 7 * 24 * time.Hour

// verdictStoreDirectory is the job's verdict store, a folder of its replay store's directory, empty when the job keeps
// none, so a reader that keeps verdicts judges every file.
func (job *integrateJobRun) verdictStoreDirectory() string {
	replay := job.replayDirectory()
	if replay == "" {
		return ""
	}
	return filepath.Join(replay, verdictStoreName)
}

// sayVerdictCounts says each count line the store holds for each's binary, the run that just ended under it, on the
// reader's own line, or that it kept none, so how much of a run was judged and how much replayed is read where the
// reader's run is.
func (job *integrateJobRun) sayVerdictCounts(each dueWholeTreeReader) {
	store := job.verdictStoreDirectory()
	if each.reader.verdictStore == "" || store == "" {
		return
	}
	counts, globError := filepath.Glob(filepath.Join(store, each.binary+"-*"+verdictCountSuffix))
	if globError != nil || len(counts) == 0 {
		job.say("whole tree %s%s kept no verdict count in %s", each.reader.directory, raceSaid(each.race), store)
		return
	}
	slices.Sort(counts)
	for _, count := range counts {
		line, readError := os.ReadFile(count)
		if readError != nil {
			job.say("whole tree %s%s: its verdict count %s couldn't be read: %v", each.reader.directory,
				raceSaid(each.race), count, readError)
			continue
		}
		job.say("whole tree %s%s: %s", each.reader.directory, raceSaid(each.race), strings.TrimSpace(string(line)))
	}
}

// sweepVerdictStore removes, by name, each file of the job's verdict store that names a binary no reader of this job
// ran and that no run has written for verdictStoreKeptFor, so the store holds the verdicts of the binaries in use. A
// reader never sweeps: it opens only its own binary's files (verdict_store), and the job alone knows which binaries are
// in use. A file it can't remove is said and left.
func (job *integrateJobRun) sweepVerdictStore(running []string, now time.Time) {
	store := job.verdictStoreDirectory()
	if store == "" {
		return
	}
	entries, readError := os.ReadDir(store)
	if readError != nil {
		if !errors.Is(readError, fs.ErrNotExist) {
			job.say("the verdict store %s couldn't be read to sweep: %v", store, readError)
		}
		return
	}
	for _, entry := range entries {
		binary, _, named := strings.Cut(entry.Name(), "-")
		if !named || !entry.Type().IsRegular() || slices.Contains(running, binary) {
			continue
		}
		information, informationError := entry.Info()
		if informationError != nil || now.Sub(information.ModTime()) < verdictStoreKeptFor {
			continue
		}
		if removeError := os.Remove(filepath.Join(store, entry.Name())); removeError != nil {
			job.say("the verdict store's %s couldn't be swept: %v", entry.Name(), removeError)
		}
	}
}
