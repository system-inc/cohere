package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/typescript_submodule"
	treestamp "github.com/system-inc/steward-go/source/tree"
)

// A warm integration's copy spent 1.1 s of its 4.7 s stamping the moved tree (J-abd1q1e, #qwm3wc2): git's refresh, its
// diff against `HEAD`, its listing again, and an lstat of every tracked file. But the hash before the checkout already
// stamped every file it proved (verifyKeptFile), and the forced checkout writes only the entries it couldn't prove,
// since a proven entry holds its file's stat. So the stamp after the checkout reads only those (stampSettledFiles):
// each is stamped and then hashed again against the merge's own blob, and any miss is a doubt the tree is copied afresh
// for. The set is the hash's own, never what git says the checkout changed: no record of the commit the
// files were last on is kept, since a test could rewrite it.

// jobStartedVariable names when the job started, which Loom's runner sets in jobStartedLayout: the stamp's second pass
// waives its recency refusal only when no process of the job's account started before it (keptStampWaiverFor).
const jobStartedVariable = "LOOM_JOB_STARTED"

// jobStartedLayout is the one shape jobStartedVariable is read in: UTC, with nine digits of nanoseconds even at a
// round second, as Loom's runner always writes it, so a value in any other shape is never the runner's and is refused.
const jobStartedLayout = "2006-01-02T15:04:05.000000000Z"

// keptRecentWaitMargin is how far past keptRecentChange the stamp's pass waits beyond the newest change time in its
// set, since the refusal holds a change exactly keptRecentChange old.
const keptRecentWaitMargin = 10 * time.Millisecond

// keptSettled is what a kept checkout's settle carries to the stamp after every checkout (stampMovedTrees): the
// checkout, every entry of its commit as the hash left it, proven or not, the commit's listing, `git ls-tree -r -t -z
// --full-tree`, which its directories' stamps are drawn from, when its index was written, which says the entries it
// holds no stat of (keptIndexHoldsStat), and every `.git` the proof removed from a tracked directory, slash-separated
// from the checkout's place (keptRoots.removePlantedGits), which the copy's account names.
type keptSettled struct {
	checkout keptCheckout
	entries  []keptIndexEntry
	listing  string
	written  time.Time
	removed  []string
}

// keptStampSeams are the clock and the sleep the stamp's pass reads, time.Now and time.Sleep in a run, and between
// and hashed, confirmKeptFile's, nil in a run, so a test can count the files it hashes or write one once its hash is
// done.
type keptStampSeams struct {
	between func(path string)
	hashed  func(path string)
	now     func() time.Time
	sleep   func(time.Duration)
}

// keptStampWaiver is whether the stamp's pass waives its recency refusal, and what the copy says of which way it went.
type keptStampWaiver struct {
	waived bool
	said   string
}

// keptStampWaiverFor is the waiver for a job started at started, jobStartedVariable's value, reading the account
// through quietSince, accountQuietSince in a run. The recency refusal (keptRecentChange) holds against a writer landing
// in a stat's own tick of a coarse clock, and the stamp's pass reads it off each file as the checkout left it. The job
// is serial and owns its copied tree, and between its checkout and its stamp only steward's copy runs, so no writer
// can land on what the checkout wrote; Loom vouches for this only when no process of the job's account started before
// the job did. Without that, the refusal stands, and the pass waits the second out instead.
func keptStampWaiverFor(started string, quietSince func(start time.Time) (bool, string)) keptStampWaiver {
	if started == "" {
		return keptStampWaiver{said: "waited the second: " + jobStartedVariable + " is unset, so the job's start is " +
			"unknown"}
	}
	// Formatted back and compared too, so nothing the parse is lenient of passes for the runner's shape.
	start, parseError := time.Parse(jobStartedLayout, started)
	if parseError != nil || start.Format(jobStartedLayout) != started {
		return keptStampWaiver{said: fmt.Sprintf("waited the second: %s is %q, not the runner's UTC time with nine "+
			"digits of nanoseconds, %s", jobStartedVariable, started, jobStartedLayout)}
	}
	if quiet, reason := quietSince(start); !quiet {
		return keptStampWaiver{said: "waited the second: " + reason}
	}
	return keptStampWaiver{waived: true, said: "waived, the account quiet since " + start.Format(jobStartedLayout)}
}

// stampMovedTrees stamps each copied tree after every checkout of the move: the files each settle's hash left unproven
// (stampSettledFiles), with the recency refusal waived when waived says so, then its directories, its `.git` and its
// root, as treestamp.Stamp stamps them (stampDirectoryTimes), from the listing its settle read. A copied tree no settle
// moved, TypeScript copied afresh, had no hash, so treestamp.Stamp stamps it whole. It returns the doubt the tree is
// copied afresh for, naming every tracked file that differs from the merge's from the copied tree's root, or nil.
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
	missed, doubt := stampSettledFiles(settled, waived, seams)
	if doubt != nil {
		return doubt
	}
	left := []string{}
	for _, place := range missed {
		relative, relativeError := filepath.Rel(job.tree, place)
		if relativeError != nil {
			return relativeError
		}
		left = append(left, filepath.ToSlash(relative))
	}
	for _, tree := range job.copiedTrees(pin) {
		index := slices.IndexFunc(settled, func(checkout keptSettled) bool {
			return checkout.checkout.place == tree
		})
		if index < 0 {
			unstamped, stampError := treestamp.Stamp(tree, gitOutput)
			if stampError != nil {
				return fmt.Errorf("stamping %s's times by content: %w", tree, stampError)
			}
			for _, path := range unstamped {
				left = append(left, job.copiedPath(tree, path))
			}
			continue
		}
		stamps, directoriesError := treestamp.DirectoryTimes(settled[index].listing)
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

// keptUnproven is one entry a settle's hash left unproven, which its checkout wrote: its blob, the path it stands at,
// and its name beneath roots' place, its checkout's, whose directory's root its file is read and stamped through.
type keptUnproven struct {
	blob  keptBlob
	path  string
	roots *keptRoots
	name  string
}

// stampSettledFiles stamps and then hashes every entry of settled whose index holds no stat (keptIndexHoldsStat),
// which its checkout wrote, against the merge's own blob, across every core, and returns the paths of those that miss,
// some perhaps stamped, since each is a doubt the tree is copied afresh for, or that doubt before any is hashed. A file
// goes through confirmKeptFile, through its directory's root, opened from an os.Root of its checkout's place a
// directory at a time (keptRoots), one handle, its stamp first and its hash between two stats after, and a file whose
// directory can't be opened so misses; a link goes through verifyKeptLink and is never stamped, as treestamp.Stamp
// never stamps a link; a gitlink is passed over, a tree of its own. A proven entry's file was stamped by the hash
// before the checkout, and the checkout left it.
//
// The recency refusal is passed over when waived says so (keptStampWaiverFor). When not, the pass first waits, through
// seams.sleep, until the newest change time among the set's files, as the checkout left them, is keptRecentChange
// old, and then proves them with the refusal on, which reads each file as the checkout left it. A newest change time
// ahead of the clock is a doubt instead: the refusal compares change times with that clock, which then disagrees with
// the one that stamped them, and the wait would last as long as the gap. So the wait never exceeds keptRecentChange
// and keptRecentWaitMargin.
func stampSettledFiles(settled []keptSettled, waived bool, seams keptStampSeams) (paths []string, stampError error) {
	set := []keptUnproven{}
	opened := []*keptRoots{}
	defer func() {
		for _, roots := range opened {
			stampError = errors.Join(stampError, roots.close(), roots.place.Close())
		}
	}()
	for _, checkout := range settled {
		root, openError := os.OpenRoot(checkout.checkout.place)
		if openError != nil {
			return nil, openError
		}
		roots := &keptRoots{place: root}
		opened = append(opened, roots)
		for _, entry := range checkout.entries {
			if entry.blob.mode != 0o160000 && !keptIndexHoldsStat(entry, checkout.written) {
				name := filepath.FromSlash(entry.blob.path)
				set = append(set, keptUnproven{blob: entry.blob, path: filepath.Join(checkout.checkout.place, name),
					roots: roots, name: name})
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
		now := seams.now()
		if newest.After(now) {
			return nil, fmt.Errorf("the newest change time among the files its checkout wrote, %s, is %v ahead of the "+
				"clock, %s, so the second its recency refusal waits can't be read off it",
				newest.Format(time.RFC3339Nano), newest.Sub(now), now.Format(time.RFC3339Nano))
		}
		if wait := newest.Add(keptRecentChange + keptRecentWaitMargin).Sub(now); !newest.IsZero() && wait > 0 {
			seams.sleep(wait)
		}
	}
	missed := make([]bool, len(set))
	acrossCores(len(set), func(index int, buffer []byte) {
		entry := set[index]
		proven := false
		if entry.blob.mode == 0o120000 {
			_, proven = verifyKeptLink(entry.path, entry.blob)
		} else if directory, base, rootError := entry.roots.fileRoot(entry.name); rootError == nil {
			proven = confirmKeptFile(directory, base, entry.blob, buffer, seams.between, seams.hashed, seams.now,
				waived)
		}
		missed[index] = !proven
	})
	paths = []string{}
	for index, entry := range set {
		if missed[index] {
			paths = append(paths, entry.path)
		}
	}
	return paths, nil
}
