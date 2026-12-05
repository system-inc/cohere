package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// A warm integration's lay spent 1.1 s of its 4.7 s stamping the moved tree (J-abd1q1e, #qwm3wc2): git's refresh, its
// diff against `HEAD`, its listing again, and an lstat of every tracked file. But the hash before the checkout already
// stamped every file it proved (verifyKeptFile), and the forced checkout writes only the entries it couldn't prove,
// since a proven entry holds its file's stat. So the stamp after the checkout reads only those (stampSettledFiles):
// each is hashed again against the merge's own blob and stamped only on a match, and any miss is a doubt the tree is
// laid afresh for. The set is the hash's own, never what git says the checkout changed: no record of the commit the
// files were last on is kept, since a test could rewrite it.

// jobStartedVariable names when the job started, RFC 3339 with nanoseconds, which Loom's runner sets: the stamp's
// second pass waives its recency refusal only when no process of the job's account started before it
// (keptStampWaiverFor).
const jobStartedVariable = "LOOM_JOB_STARTED"

// keptRecentWaitMargin is how far past keptRecentChange the stamp's pass waits beyond the newest change time in its
// set, since the refusal holds a change exactly keptRecentChange old.
const keptRecentWaitMargin = 10 * time.Millisecond

// keptSettled is what a kept checkout's settle carries to the stamp after every checkout (stampMovedTrees): the
// checkout, every entry of its commit as the hash left it, proven or not, and the commit's listing, `git ls-tree -r -t
// -z --full-tree`, which its directories' stamps are drawn from.
type keptSettled struct {
	checkout keptCheckout
	entries  []keptIndexEntry
	listing  string
}

// keptStampSeams are the clock and the sleep the stamp's pass reads, time.Now and time.Sleep in a run, and between,
// verifyKeptFile's, nil in a run, so a test can count the files it hashes.
type keptStampSeams struct {
	between func(path string)
	now     func() time.Time
	sleep   func(time.Duration)
}

// keptStampWaiver is whether the stamp's pass waives its recency refusal, and what the lay says of which way it went.
type keptStampWaiver struct {
	waived bool
	said   string
}

// keptStampWaiverFor is the waiver for a job started at started, jobStartedVariable's value, reading the account
// through quietSince, accountQuietSince in a run. The recency refusal (keptRecentChange) holds against a writer landing
// in the hash's own tick of a coarse clock. The job is serial and owns its laid tree, and between its checkout and its
// stamp only steward's lay runs, so no writer can land between the hash and the stamp; Loom vouches for this only when
// no process of the job's account started before the job did. Without that, the refusal stands, and the pass waits the
// second out instead.
func keptStampWaiverFor(started string, quietSince func(start time.Time) (bool, string)) keptStampWaiver {
	if started == "" {
		return keptStampWaiver{said: "waited the second: " + jobStartedVariable + " is unset, so the job's start is " +
			"unknown"}
	}
	start, parseError := time.Parse(time.RFC3339Nano, started)
	if parseError != nil {
		return keptStampWaiver{said: fmt.Sprintf("waited the second: %s is %q, no RFC 3339 time", jobStartedVariable,
			started)}
	}
	if quiet, reason := quietSince(start); !quiet {
		return keptStampWaiver{said: "waited the second: " + reason}
	}
	return keptStampWaiver{waived: true, said: "waived, the account quiet since " + start.Format(time.RFC3339Nano)}
}

// stampMovedTrees stamps each laid tree after every checkout of the move: the files each settle's hash left unproven
// (stampSettledFiles), with the recency refusal waived when waived says so, then its directories, its `.git` and its
// root, as stampTreeTimes stamps them (stampDirectoryTimes), from the listing its settle read. A laid tree no settle
// moved, TypeScript laid afresh, had no hash, so stampTreeTimes stamps it whole. It returns the doubt the tree is laid
// afresh for, naming every tracked file that differs from the merge's from the laid tree's root, or nil.
func (job *integrateJobRun) stampMovedTrees(
	pin string,
	settled []keptSettled,
	waived bool,
	seams keptStampSeams,
) error {
	if pin != "" {
		if checkError := typescript_submodule.CheckPlace(job.tree, job.typeScript); checkError != nil {
			return checkError
		}
	}
	missed := stampSettledFiles(settled, waived, seams)
	left := []string{}
	for _, place := range missed {
		relative, relativeError := filepath.Rel(job.tree, place)
		if relativeError != nil {
			return relativeError
		}
		left = append(left, filepath.ToSlash(relative))
	}
	for _, tree := range job.laidTrees(pin) {
		index := slices.IndexFunc(settled, func(checkout keptSettled) bool {
			return checkout.checkout.place == tree
		})
		if index < 0 {
			unstamped, stampError := stampTreeTimes(tree)
			if stampError != nil {
				return fmt.Errorf("stamping %s's times by content: %w", tree, stampError)
			}
			for _, path := range unstamped {
				left = append(left, job.laidPath(tree, path))
			}
			continue
		}
		stamps, directoriesError := directoryTimes(settled[index].listing)
		if stampError := errors.Join(directoriesError, stampDirectoryTimes(tree, stamps)); stampError != nil {
			return fmt.Errorf("stamping %s's directories by their names: %w", tree, stampError)
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("%d tracked file(s) differ from the merge's after its checkout: %s", len(left),
			strings.Join(firstOf(left, keptTreeDoubtsSaid), ", "))
	}
	return nil
}

// keptUnproven is one entry a settle's hash left unproven, which its checkout wrote: its blob, and the path it stands
// at.
type keptUnproven struct {
	blob keptBlob
	path string
}

// stampSettledFiles hashes every entry of settled that its hash left unproven against the merge's own blob, across
// every core, and stamps it only on a match, and returns the paths of those that miss, none of them stamped. A file
// goes through confirmKeptFile, one handle and two stats, its hash first and its stamp only after; a link goes through
// verifyKeptLink and is never stamped, as stampTreeTimes never stamps a link; a gitlink is passed over, a tree of its
// own. A proven entry's file was stamped by the hash before the checkout, and the checkout left it.
//
// The recency refusal is passed over when waived says so (keptStampWaiverFor). When not, the pass first waits, through
// seams.sleep, until the newest change time among the set's files, as the checkout left them, is keptRecentChange
// old, and then hashes them with the refusal on.
func stampSettledFiles(settled []keptSettled, waived bool, seams keptStampSeams) []string {
	set := []keptUnproven{}
	for _, checkout := range settled {
		for _, entry := range checkout.entries {
			if !entry.proven && entry.blob.mode != 0o160000 {
				set = append(set, keptUnproven{blob: entry.blob, path: filepath.Join(checkout.checkout.place,
					filepath.FromSlash(entry.blob.path))})
			}
		}
	}
	if !waived {
		newest := time.Time{}
		for _, entry := range set {
			// A link meets no recency refusal, and a path that can't be read has no change time here, and misses below.
			changed, read := keptChangedAt(entry.path)
			if read && entry.blob.mode != 0o120000 && changed.After(newest) {
				newest = changed
			}
		}
		if wait := newest.Add(keptRecentChange + keptRecentWaitMargin).Sub(seams.now()); !newest.IsZero() && wait > 0 {
			seams.sleep(wait)
		}
	}
	missed := make([]bool, len(set))
	acrossCores(len(set), func(index int, buffer []byte) {
		entry := set[index]
		proven := false
		if entry.blob.mode == 0o120000 {
			_, proven = verifyKeptLink(entry.path, entry.blob)
		} else {
			proven = confirmKeptFile(entry.path, entry.blob, buffer, seams.between, seams.now, waived)
		}
		missed[index] = !proven
	})
	paths := []string{}
	for index, entry := range set {
		if missed[index] {
			paths = append(paths, entry.path)
		}
	}
	return paths
}
