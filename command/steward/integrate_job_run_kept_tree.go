package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// Shackler's runner wipes the integrate job's home at every job's end, all of it but its caches (#w3hhsw3), so each
// job laid the merge's tree afresh: about 13,500 files of cohere's and 67,000 of its TypeScript pin's written, then
// every one stamped (stampTreeTimes), 9.7 s of J-qy8mqym's lay (#qwm3wc2). So the job keeps the working files it laid
// for the next one, renamed under its kept directory beside the replay store and the record its why lines read
// (keepTree), and the next job renames them back and moves them onto its own merge (restoreKeptTree, moveKeptTree):
// git writes only the files whose bytes aren't the merge's, and only what changed is stamped again, so every file the
// merge didn't change keeps the time Go's test cache keyed it on, never written or stamped again.
//
// What is kept is the last job's, and its tests and its checks ran code that could write anywhere in it, so nothing of
// git's is kept or read back: no `.git`, no index, no worktree directory, no ref, hook or config. git trusts its own
// directory whole, `core.fsmonitor`, hooks, `include.path`, `refs/replace`, alternates, grafts and planted objects
// among it, and a check of its shape would list only the attacks thought of (the Go Square's must on #qwm3wc2). So the
// kept files are handed a fresh checkout's `.git`, made from the job's own mirrors as a fresh lay makes it, with no
// checkout of its own; the lay writes its index itself (writeCheckoutIndex), hashing every file against the merge's
// blobs on every core, and gives an entry its file's stat only when it proved the file's bytes are the blob's, so git
// trusts only what was proven and hashes nothing, and every other entry holds no stat, as a fresh index's do; the
// forced checkout then writes every file not proven, a file a test rewrote with its stat put back among them, and the
// clean removes everything untracked, ignored files among them, whatever `.git` the kept files held among them.
// TypeScript is moved the same way onto the merge's pin. Then the stamp: the hash stamped every file it proved, so
// only what it couldn't, the files the checkout wrote, is hashed again against the merge's blobs and stamped on a match
// (stampMovedTrees), and every directory, `.git` and the root are stamped from the same listing. Then the proof: no
// tracked file may differ from the merge's, its TypeScript must be at the pin, no index entry may be one git is told
// not to check, nothing untracked may be left, and the tree must be the merge's. Every tracked file is then on its
// stamp, which the tests step's walk (treeOffTheStamp) says again before its tests, and refuses the landing on after
// them, as on every job. Any doubt has the lay discard the kept files and lay the tree afresh, saying why.

// keptTreeName is the folder under the integrate job's kept directory (replayDirectory) holding the working files kept
// between jobs, TypeScript's among them, and keptTreeAside where the lay puts them while it makes their fresh `.git`
// at the tree's own path, under the job's scratch.
const (
	keptTreeName  = "steward-kept-tree"
	keptTreeAside = "kept-tree"
)

// keptTreeDiscarded is the folder under the job's scratch a discard moves what it can't remove into (discardTree).
const keptTreeDiscarded = "discarded"

// keptTreeDoubtsSaid is how many paths a doubt of a kept tree names before it counts the rest.
const keptTreeDoubtsSaid = 5

// keptTreeDirectory is where the integrate job keeps its laid working files between jobs, empty when it keeps no
// directory across jobs: the tree then stays where it was laid, and a scratch that outlives the job keeps it there.
func (job *integrateJobRun) keptTreeDirectory() string {
	if directory := job.replayDirectory(); directory != "" {
		return filepath.Join(directory, keptTreeName)
	}
	return ""
}

// keptTreeAsidePath is where the lay holds the kept working files while it makes their fresh `.git`.
func (job *integrateJobRun) keptTreeAsidePath() string {
	return filepath.Join(job.scratch, keptTreeAside)
}

// restoreKeptTree puts the working files the last job kept aside under the job's scratch (keptTreeAsidePath), or the
// tree a scratch that outlives its job left where it was laid, and prunes what the job's mirrors hold of the checkout
// they were, so the lay makes a fresh one. It returns true when files are aside to be moved, or false with the doubt
// the lay says as it lays afresh.
func (job *integrateJobRun) restoreKeptTree(times *copyTimes) (bool, string) {
	aside := job.keptTreeAsidePath()
	kept := job.keptTreeDirectory()
	from := ""
	if _, statError := os.Lstat(job.tree); statError == nil {
		from = job.tree
	} else if kept == "" {
		return false, "the job keeps no directory across jobs, so no tree was kept for it"
	} else if _, statError := os.Lstat(kept); statError != nil {
		return false, "no tree was kept at " + kept
	} else {
		from = kept
	}
	restoreError := times.timed("restore", func() error {
		if removeError := removeTree(aside); removeError != nil {
			return removeError
		}
		if renameError := os.Rename(from, aside); renameError != nil {
			return renameError
		}
		job.pruneMirrors()
		return nil
	})
	if restoreError != nil {
		return false, fmt.Sprintf("the tree kept at %s couldn't be put aside: %v", from, restoreError)
	}
	return true, ""
}

// pruneMirrors has the job's mirrors forget every checkout of theirs whose directory is gone.
func (job *integrateJobRun) pruneMirrors() {
	for _, repository := range []string{job.repository, filepath.Join(job.mirrors, "TypeScript.git")} {
		// Ignored: a prune with nothing to prune says nothing, and the add after says why it failed if it does.
		_, _ = gitCombined(repository, "worktree", "prune")
	}
}

// moveKeptTree moves the working files aside onto the merge at job.tree, TypeScript's onto pin when the merge pins one,
// and proves the tree the merge's, as this file's opening says. It returns what the lay says of the tree, or the doubt
// it is laid afresh for instead.
func (job *integrateJobRun) moveKeptTree(pin string, times *copyTimes) (string, string) {
	aside := job.keptTreeAsidePath()
	// A job killed while its tests held the tree left it read-only, though such a job keeps nothing, and a tree left
	// where it was laid is the one a scratch that outlives the job holds.
	links := []string{}
	if walkError := times.timed("give back", func() (walkError error) {
		links, walkError = giveBackFindingLinks(aside)
		return walkError
	}); walkError != nil {
		return "", fmt.Sprintf("its walk failed: %v", walkError)
	}
	if doubt := job.linksWhereTracked(links, pin); doubt != "" {
		return "", doubt
	}
	// TypeScript's files are where the merge's `.gitmodules` holds it (job.typeScript). Files a job before kept at
	// another path are cohere's to the move, untracked, and the clean takes them, so TypeScript is laid afresh once.
	checkouts := []keptCheckout{{label: "", repository: job.repository, aside: aside, place: job.tree,
		commit: job.merge, passed: []string{job.typeScript}}}
	keptTypeScript := filepath.Join(aside, filepath.FromSlash(job.typeScript))
	_, typeScriptError := os.Lstat(keptTypeScript)
	if pin != "" && typeScriptError == nil {
		// The kept files are the last job's, whose tests could plant a link anywhere in them, so TypeScript's are
		// moved only from real directories.
		if checkError := typescript_submodule.CheckPlace(aside, job.typeScript); checkError != nil {
			return "", fmt.Sprintf("its TypeScript's files couldn't be moved: %v", checkError)
		}
		checkouts = append(checkouts, keptCheckout{label: "TypeScript ", repository: filepath.Join(job.mirrors,
			"TypeScript.git"), aside: keptTypeScript, place: job.typeScriptPlace(), commit: pin})
	}
	// Placed in turn, since TypeScript's checkout is made inside cohere's, then settled, TypeScript's proof beside
	// cohere's settle (settleCheckouts), each settle's entries and listing carried to the stamp after both.
	for _, checkout := range checkouts {
		if doubt := job.placeWorkingFiles(times, checkout); doubt != "" {
			return "", doubt
		}
	}
	settled, doubt := job.settleCheckouts(times, checkouts, keptSettleSeams{
		settle: func(times *copyTimes, checkout keptCheckout) (keptSettled, string) {
			return settleWorkingFiles(gitCombined, times, checkout, time.Now)
		},
		prove: func(root *os.Root, checkout keptCheckout) (keptSettled, error) {
			return proveCheckoutIndex(gitCombined, checkout, root, time.Now)
		},
		finish: func(times *copyTimes, proven keptSettled) (keptSettled, string) {
			return settleProvenFiles(gitCombined, times, proven, time.Now)
		},
		git: gitOutput,
	})
	if doubt != "" {
		return "", doubt
	}
	typeScriptSaid := ""
	switch {
	case len(checkouts) == 2:
		typeScriptSaid = ", its TypeScript's files moved onto its pin " + shortCommit(pin)
	case pin != "":
		if copyError := times.timed("TypeScript", func() error {
			return copyTypeScript(filepath.Join(job.mirrors, "TypeScript.git"), job.tree, job.typeScript, pin)
		}); copyError != nil {
			return "", fmt.Sprintf("its TypeScript couldn't be copied at %s: %v", shortCommit(pin), copyError)
		}
		typeScriptSaid = ", its TypeScript laid afresh at " + shortCommit(pin) + ", none kept"
	}
	// What is left aside is what no move took: a `.git` the kept files held, and TypeScript's when the merge pins none.
	if removeError := times.timed("discard aside", func() error {
		return removeTree(aside)
	}); removeError != nil {
		return "", fmt.Sprintf("what the move left aside at %s couldn't be removed: %v", aside, removeError)
	}
	if checkSubmodulesError := times.timed("submodules", func() error {
		return checkSubmodules(job.tree)
	}); checkSubmodulesError != nil {
		return "", checkSubmodulesError.Error()
	}
	waiver := keptStampWaiver{}
	if stampError := times.timed("stamp", func() error {
		waiver = keptStampWaiverFor(os.Getenv(jobStartedVariable), accountQuietSince)
		return job.stampMovedTrees(pin, settled, waiver.waived, keptStampSeams{now: time.Now, sleep: time.Sleep})
	}); stampError != nil {
		return "", stampError.Error()
	}
	off := []string{}
	if proofError := times.timed("proof", func() error {
		for _, tree := range job.copiedTrees(pin) {
			// Every entry of the index and every path it doesn't track, ignored ones among them, each tagged: `H` is a
			// tracked file git checks, and every other tag is a doubt. `?` is a path the clean left; any other is an
			// entry marked assume-unchanged or skip-worktree, which the checkout passes over, whatever bytes stand at
			// its path. The hash and the stamp above stamped every tracked file and directory, so what is untracked is
			// all the walk before the tests could still find off the stamp.
			entries, listError := gitOutput(tree, "ls-files", "-v", "--cached", "--others", "--directory", "-z")
			if listError != nil {
				return listError
			}
			for _, entry := range strings.Split(entries, "\x00") {
				tag, path, _ := strings.Cut(entry, " ")
				switch {
				case entry == "" || tag == "H":
				case tag == "?":
					off = append(off, "untracked "+job.copiedPath(tree, path))
				default:
					off = append(off, "unchecked "+job.copiedPath(tree, path)+" tagged "+tag)
				}
			}
		}
		return nil
	}); proofError != nil {
		return "", fmt.Sprintf("its listing failed: %v", proofError)
	}
	if len(off) > 0 {
		return "", fmt.Sprintf("%d path(s) of it are untracked or unchecked after its move: %s", len(off),
			strings.Join(firstOf(off, keptTreeDoubtsSaid), ", "))
	}
	if head, headError := gitOutput(job.tree, "rev-parse", "HEAD^{tree}"); headError != nil || head != job.mergeTree {
		return "", fmt.Sprintf("its HEAD's tree is %q (%v) after its checkout, not the merge's %s", head, headError,
			job.mergeTree)
	}
	return shortCommit(job.merge) + " at " + job.tree + ", the last job's files moved onto it" + typeScriptSaid +
		", every file hashed, only what changed written and stamped by content, its recency " + waiver.said, ""
}

// keptSettleSeams are what settleCheckouts runs: settle, a checkout's whole settle (settleWorkingFiles); prove,
// TypeScript's proof alone through an os.Root of its place (proveCheckoutIndex); finish, the rest of TypeScript's
// settle once its proof is made (settleProvenFiles); and git, what the pin cohere's settled tree names is read through
// (settledPin). A run hands it those, through gitCombined and gitOutput; a test hands it its own, to act during them.
type keptSettleSeams struct {
	settle func(times *copyTimes, checkout keptCheckout) (keptSettled, string)
	prove  func(root *os.Root, checkout keptCheckout) (keptSettled, error)
	finish func(times *copyTimes, proven keptSettled) (keptSettled, string)
	git    gitReader
}

// settleCheckouts settles checkouts, placed (placeWorkingFiles): cohere's alone when the merge moves no TypeScript of
// the kept files, and otherwise TypeScript's proof, its index's 1.8 s of a warm lay's 4.1 (J-dj90dha, #qwm3wc2), beside
// cohere's whole settle, and the rest of TypeScript's settle only once both have ended and its place is proven again.
//
// Cohere's forced checkout lays the merge's tree around TypeScript's place, any link the merge holds among it, so a
// check of the place made before it proves nothing after it; TypeScript's checkout and clean acting through an
// ancestor swapped for a link would act wherever the link points (#603's Must 4). They run only after cohere's settle
// and a check of the place (typescript_submodule.CheckPlace), as before. The proof can run beside it because what it
// leaves is only ever trusted through the index:
//
//   - The proof writes no file's bytes, and git trusts an index entry's stat only when the path then holds a file of
//     that same inode and change time, so an entry proven of a file the checkout then wrote is never trusted.
//   - Cohere's checkout never writes beneath the gitlink, and its clean spares TypeScript's place (`-e`).
//   - So cohere's settle can move what the proof read only by swapping the place or an ancestor of it, for a link or
//     for another directory. Each directory from the tree down to the place (directoriesToPlace), the place itself
//     among them, is read by lstat before the proof, each a real directory, and again after the check of the place:
//     one no longer the same device and inode, or no longer a real directory, is a doubt, even one put back as a real
//     directory before the check. The merge's tree holds no link on that way anyway (compilerPin), so the two reads
//     are what proves it stood.
//   - The proof is of TypeScript's checkout at its place and on its commit, so both must be the merge's: its place
//     the one the merge's `.gitmodules` names, which the check after cohere's settle confirms (job.typeScriptPlace),
//     checked before the proof starts, and its commit the pin cohere's settled tree names there (settledPin), read
//     after. A merge that moves TypeScript is never a proof of the old place: the move takes TypeScript's files only
//     from the place the merge names, and with none kept there TypeScript is laid afresh (moveKeptTree). The pin is
//     read from the merge before either settle starts (compilerPin), and cohere's checkout is of the merge, so neither
//     check can find another today; each holds the proof to what it was made of should either come apart.
//
// The proof reads and stamps every file through an os.Root of the place (verifyKeptFile), opened before it starts and
// proven the directory the first lstat read (openPlaceRoot), and each directory's root opened from it a name at a time
// (keptRoots). The root's descriptor holds that directory, and no step from it follows a link, so an ancestor swapped
// while the proof runs can't take a read or a stamp outside the tree; the lstat passes still decide the doubt. What
// still goes by path only reads: a link's target (verifyKeptLink) and git's listing of the pin.
//
// Each part's seconds are kept in times: `TypeScript index` the proof's own, and `side by side` the wall of the proof
// and cohere's settle together, so the lay line says whether the two hashes contend for the cores. It returns each
// settle's keptSettled, cohere's first, or the doubt the tree is laid afresh for.
func (job *integrateJobRun) settleCheckouts(
	times *copyTimes,
	checkouts []keptCheckout,
	seams keptSettleSeams,
) ([]keptSettled, string) {
	if len(checkouts) == 1 {
		settled, doubt := seams.settle(times, checkouts[0])
		if doubt != "" {
			return nil, doubt
		}
		return []keptSettled{settled}, ""
	}
	coheres, typeScripts := checkouts[0], checkouts[1]
	if typeScripts.place != job.typeScriptPlace() {
		return nil, fmt.Sprintf("its TypeScript's files were placed at %s, and the merge holds TypeScript at %s",
			typeScripts.place, job.typeScriptPlace())
	}
	places := directoriesToPlace(job.tree, job.typeScript)
	before, readError := readDirectoriesToPlace(places)
	if readError != nil {
		return nil, fmt.Sprintf("its TypeScript's place before its proof: %v", readError)
	}
	root, openError := openPlaceRoot(typeScripts.place, before[len(before)-1])
	if openError != nil {
		return nil, fmt.Sprintf("its TypeScript's place couldn't be opened for its proof: %v", openError)
	}
	started := time.Now()
	settled, doubt := keptSettled{}, ""
	proven, proofSpent := keptSettled{}, time.Duration(0)
	var proofError error
	// On the one worker pool steward's own code runs (acrossCores), cohere's settle on one worker and TypeScript's
	// proof on another, so the -race list's claims of the pool hold here too; it returns once both have. The proof's
	// seconds are kept after, since times is cohere's settle's while both run.
	acrossCores(2, func(index int, _ []byte) {
		if index == 0 {
			settled, doubt = seams.settle(times, coheres)
			return
		}
		proofStarted := time.Now()
		proven, proofError = seams.prove(root, typeScripts)
		proofSpent = time.Since(proofStarted)
	})
	proofError = errors.Join(proofError, root.Close())
	times.took(typeScripts.label+"index", proofSpent)
	times.took("side by side", time.Since(started))
	if doubt != "" {
		return nil, doubt
	}
	if proofError != nil {
		return nil, fmt.Sprintf("its %sindex failed: %v", typeScripts.label, proofError)
	}
	if checkError := typescript_submodule.CheckPlace(job.tree, job.typeScript); checkError != nil {
		return nil, fmt.Sprintf("its TypeScript's place after cohere's checkout: %v", checkError)
	}
	after, readError := readDirectoriesToPlace(places)
	if readError != nil {
		return nil, fmt.Sprintf("its TypeScript's place after cohere's checkout: %v", readError)
	}
	for index, place := range places {
		if !os.SameFile(before[index], after[index]) {
			return nil, fmt.Sprintf("its TypeScript's place after cohere's checkout: %s, on the way to it, is no "+
				"longer the directory TypeScript's proof read through", place)
		}
	}
	pin, pinError := job.settledPin(seams.git)
	if pinError != nil {
		return nil, fmt.Sprintf("its TypeScript's pin after cohere's checkout couldn't be read: %v", pinError)
	}
	if pin != typeScripts.commit {
		return nil, fmt.Sprintf("its TypeScript's proof was made at the pin %s, and cohere's settled tree names %s",
			shortCommit(typeScripts.commit), shortCommit(pin))
	}
	typeScriptSettled, doubt := seams.finish(times, proven)
	if doubt != "" {
		return nil, doubt
	}
	return []keptSettled{settled, typeScriptSettled}, ""
}

// openPlaceRoot opens an os.Root of place, refused unless the directory it holds is seen, what an lstat of place
// read before (os.SameFile), so a place swapped between that lstat and the open is never the one a proof reads.
func openPlaceRoot(place string, seen fs.FileInfo) (*os.Root, error) {
	root, openError := os.OpenRoot(place)
	if openError != nil {
		return nil, openError
	}
	opened, statError := root.Stat(".")
	if statError == nil && !os.SameFile(opened, seen) {
		statError = fmt.Errorf("%s is no longer the directory its lstat read", place)
	}
	if statError != nil {
		return nil, errors.Join(statError, root.Close())
	}
	return root, nil
}

// settledPin is the pin cohere's settled tree names at TypeScript's place, the gitlink its `HEAD` holds there, read
// through git.
func (job *integrateJobRun) settledPin(git gitReader) (string, error) {
	listing, listError := git(job.tree, "ls-tree", "-z", "--full-tree", "HEAD", "--", job.typeScript)
	if listError != nil {
		return "", listError
	}
	header, path, found := strings.Cut(strings.TrimSuffix(listing, "\x00"), "\t")
	fields := strings.Fields(header)
	if !found || path != job.typeScript || len(fields) != 3 || fields[0] != "160000" {
		return "", fmt.Errorf("its HEAD holds %q at %s, no gitlink", listing, job.typeScript)
	}
	return fields[2], nil
}

// directoriesToPlace is every directory from tree down to path beneath it, slash-separated, the tree and the place
// among them.
func directoriesToPlace(tree string, path string) []string {
	places := []string{tree}
	for element := range strings.SplitSeq(path, "/") {
		places = append(places, filepath.Join(places[len(places)-1], element))
	}
	return places
}

// readDirectoriesToPlace is what an lstat of each of places reads, in order, whose device and inode os.SameFile
// compares, or the error naming the first that isn't a real directory: a link is refused, never followed.
func readDirectoriesToPlace(places []string) ([]fs.FileInfo, error) {
	read := []fs.FileInfo{}
	for _, place := range places {
		information, statError := os.Lstat(place)
		switch {
		case statError != nil:
			return nil, statError
		case information.Mode()&fs.ModeSymlink != 0:
			return nil, fmt.Errorf("%s, on the way to it, is a symbolic link", place)
		case !information.IsDir():
			return nil, fmt.Errorf("%s, on the way to it, is no directory", place)
		}
		read = append(read, information)
	}
	return read, nil
}

// keptCheckout is one checkout the kept working files move into: label opening its parts' names, the mirror whose
// checkout it is, the files aside, the place of the fresh checkout, the commit it is moved onto, and the paths of
// aside it passes over, another checkout's, slash-separated from aside.
type keptCheckout struct {
	label      string
	repository string
	aside      string
	place      string
	commit     string
	passed     []string
}

// placeWorkingFiles makes checkout's fresh checkout at its place with no files of its own, its `.git` the one a fresh
// lay makes, from the job's own mirror, and moves into it every entry aside but a `.git` and the paths it passes over
// (moveEntries). Its place is proven reached through real directories first (typescript_submodule.CheckPlace), and
// every rename is made through an os.Root of the job's scratch, which holds both the files aside and the tree. It
// returns the doubt the tree is laid afresh for, or nothing.
func (job *integrateJobRun) placeWorkingFiles(times *copyTimes, checkout keptCheckout) string {
	within, withinError := filepath.Rel(job.tree, checkout.place)
	if withinError == nil && within != "." {
		withinError = typescript_submodule.CheckPlace(job.tree, filepath.ToSlash(within))
	}
	if withinError != nil {
		return fmt.Sprintf("its %splace couldn't be proven inside the tree: %v", checkout.label, withinError)
	}
	if addError := times.timed(checkout.label+"fresh .git", func() error {
		if output, addError := gitCombined(checkout.repository, "worktree", "add", "--quiet", "--force", "--detach",
			"--no-checkout", checkout.place, checkout.commit); addError != nil {
			return fmt.Errorf("%w: %s", addError, output)
		}
		return nil
	}); addError != nil {
		return fmt.Sprintf("its %sfresh checkout couldn't be made: %v", checkout.label, addError)
	}
	if moveError := times.timed(checkout.label+"files", func() error {
		from, fromError := filepath.Rel(job.scratch, checkout.aside)
		to, toError := filepath.Rel(job.scratch, checkout.place)
		if relativeError := errors.Join(fromError, toError); relativeError != nil {
			return relativeError
		}
		return withinTree(job.scratch, func(root *os.Root) error {
			return moveEntries(root, from, to, checkout.passed)
		})
	}); moveError != nil {
		return fmt.Sprintf("its %sfiles couldn't be moved into their fresh checkout: %v", checkout.label, moveError)
	}
	return ""
}

// moveEntries renames every entry of from into to, both beneath root, but a `.git` and the paths passed,
// slash-separated from from. An entry holding a passed path is made in to and its own entries moved in turn, so
// TypeScript's files nested at libraries/typescript_go stay aside for their own checkout while the rest of libraries
// moves.
func moveEntries(root *os.Root, from string, to string, passed []string) error {
	directory, openError := root.Open(from)
	if openError != nil {
		return openError
	}
	entries, readError := directory.ReadDir(-1)
	if listError := errors.Join(readError, directory.Close()); listError != nil {
		return listError
	}
	for _, entry := range entries {
		if entry.Name() == ".git" || slices.Contains(passed, entry.Name()) {
			continue
		}
		within := []string{}
		for _, path := range passed {
			if rest, found := strings.CutPrefix(path, entry.Name()+"/"); found {
				within = append(within, rest)
			}
		}
		source, destination := filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())
		if len(within) > 0 && entry.IsDir() {
			if makeError := root.MkdirAll(destination, 0o755); makeError != nil {
				return makeError
			}
			if moveError := moveEntries(root, source, destination, within); moveError != nil {
				return moveError
			}
			continue
		}
		if renameError := root.Rename(source, destination); renameError != nil {
			return renameError
		}
	}
	return nil
}

// settleWorkingFiles moves the files placed in checkout onto its commit: its index written for the commit, every file
// hashed against it and only the proven ones given their stat (writeCheckoutIndex), then the checkout forced, which
// writes every file not proven, and everything untracked cleaned, what it passes over spared. Each run of git is
// through git: gitCombined in a run, and recorded answers in a test (recordedGit), starting none. now is the clock the
// hash reads, time.Now in a run. Each part's seconds are kept in times, named so a job's lay line reads them. It
// returns what the stamp after every checkout reads (keptSettled), and the doubt the tree is laid afresh for, or
// nothing.
func settleWorkingFiles(
	git gitReader,
	times *copyTimes,
	checkout keptCheckout,
	now func() time.Time,
) (keptSettled, string) {
	settled := keptSettled{}
	if indexError := times.timed(checkout.label+"index", func() (indexError error) {
		settled, indexError = writeCheckoutIndex(git, checkout, now)
		return indexError
	}); indexError != nil {
		return keptSettled{}, fmt.Sprintf("its %sindex failed: %v", checkout.label, indexError)
	}
	if doubt := checkOutAndClean(git, times, checkout); doubt != "" {
		return keptSettled{}, doubt
	}
	return settled, ""
}

// settleProvenFiles settles proven's checkout as settleWorkingFiles settles one, its proof already made
// (proveCheckoutIndex): its index written from the proof (writeProvenIndex), then the checkout forced and everything
// untracked cleaned (checkOutAndClean), each part's seconds kept in times. It returns what the stamp after every
// checkout reads, and the doubt the tree is laid afresh for, or nothing.
func settleProvenFiles(
	git gitReader,
	times *copyTimes,
	proven keptSettled,
	now func() time.Time,
) (keptSettled, string) {
	settled := keptSettled{}
	if writeError := times.timed(proven.checkout.label+"index write", func() (writeError error) {
		settled, writeError = writeProvenIndex(git, proven, now)
		return writeError
	}); writeError != nil {
		return keptSettled{}, fmt.Sprintf("its %sindex write failed: %v", proven.checkout.label, writeError)
	}
	if doubt := checkOutAndClean(git, times, proven.checkout); doubt != "" {
		return keptSettled{}, doubt
	}
	return settled, ""
}

// checkOutAndClean forces checkout's commit out over its index, which writes every file the index holds no stat of,
// and cleans everything untracked, what it passes over spared, each run of git through git and each part's seconds
// kept in times. It returns the doubt the tree is laid afresh for, or nothing.
func checkOutAndClean(git gitReader, times *copyTimes, checkout keptCheckout) string {
	cleaned := []string{"clean", "-q", "-f", "-f", "-d", "-x"}
	for _, spared := range checkout.passed {
		cleaned = append(cleaned, "-e", spared)
	}
	for _, part := range []struct {
		name      string
		arguments []string
	}{
		{"checkout", []string{"checkout", "--quiet", "--detach", "--force", checkout.commit}},
		// Twice forced, so an untracked repository a test made inside the tree goes too.
		{"clean", cleaned},
	} {
		if partError := times.timed(checkout.label+part.name, func() error {
			if output, gitError := git(checkout.place, part.arguments...); gitError != nil {
				return fmt.Errorf("%w: %s", gitError, output)
			}
			return nil
		}); partError != nil {
			return fmt.Sprintf("its %s%s failed: %v", checkout.label, part.name, partError)
		}
	}
	return ""
}

// stampCopiedTrees stamps each laid tree by content (stampTreeTimes) and returns the tracked paths that differed from
// its `HEAD`, left their own times, named from the laid tree's root: the fresh lay's stamp, where nothing was hashed
// before its checkout.
func (job *integrateJobRun) stampCopiedTrees(pin string) ([]string, error) {
	if pin != "" {
		if checkError := typescript_submodule.CheckPlace(job.tree, job.typeScript); checkError != nil {
			return nil, checkError
		}
	}
	left := []string{}
	for _, tree := range job.copiedTrees(pin) {
		unstamped, stampError := stampTreeTimes(tree)
		if stampError != nil {
			return nil, fmt.Errorf("stamping %s's times by content: %w", tree, stampError)
		}
		for _, path := range unstamped {
			left = append(left, job.copiedPath(tree, path))
		}
	}
	return left, nil
}

// copiedPath is path, a path of tree, one of the laid trees (copiedTrees), as named from the laid tree's root, so its
// TypeScript's paths read beneath it.
func (job *integrateJobRun) copiedPath(tree string, path string) string {
	within := filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(tree, job.tree), string(filepath.Separator)))
	if within == "" {
		return path
	}
	return within + "/" + path
}

// firstOf is at most count of lines, and a line counting the rest when there are more.
func firstOf(lines []string, count int) []string {
	if len(lines) <= count {
		return lines
	}
	return append(append([]string{}, lines[:count]...), fmt.Sprintf("and %d more", len(lines)-count))
}

// discardTree removes the tree at job.tree, the working files aside and any kept between jobs, and prunes what the
// job's mirrors keep of the checkouts removed, so the lay lays the tree afresh where nothing of an earlier one stands.
// A place holding a path that can't be removed, one a test made immutable among them, is renamed whole under the
// scratch's keptTreeDiscarded instead, said, where the runner's wipe at the job's end takes it, so it never stands in
// the way of the fresh lay and is never kept.
func (job *integrateJobRun) discardTree() error {
	places := []string{job.tree, job.keptTreeAsidePath()}
	if kept := job.keptTreeDirectory(); kept != "" {
		places = append(places, kept)
	}
	for _, place := range places {
		removeError := removeTree(place)
		if removeError == nil {
			continue
		}
		discarded := filepath.Join(job.scratch, keptTreeDiscarded, fmt.Sprintf("%s-%d", filepath.Base(place),
			time.Now().UnixNano()))
		if moveError := errors.Join(os.MkdirAll(filepath.Dir(discarded), 0o755),
			os.Rename(place, discarded)); moveError != nil {
			return fmt.Errorf("%s couldn't be removed (%w), nor moved out of the copy's way: %w", place, removeError,
				moveError)
		}
		job.say("lay afresh: %s couldn't be removed (%v), so it is moved whole to %s, for the runner's wipe", place,
			removeError, discarded)
	}
	job.pruneMirrors()
	return nil
}

// giveBackFindingLinks gives every directory under aside its owner's write back, as giveTreeBack does, and returns
// every symbolic link beneath it, named from aside, passing over any `.git`, which no move takes. It follows no link.
func giveBackFindingLinks(aside string) ([]string, error) {
	links := []string{}
	walkError := filepath.WalkDir(aside, func(place string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.Name() == ".git" && place != aside {
			return skipped(entry)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			relative, relativeError := filepath.Rel(aside, place)
			if relativeError != nil {
				return relativeError
			}
			links = append(links, filepath.ToSlash(relative))
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		if mode := information.Mode().Perm(); mode&0o200 == 0 {
			return os.Chmod(place, mode|0o200)
		}
		return nil
	})
	return links, walkError
}

// linksWhereTracked is the doubt the tree is laid afresh for when a symbolic link among links stands at a path the
// merge, or TypeScript's pin beneath it, holds as a file, a directory or a submodule, which a test could only have put
// there in its place; or nothing. A link the merge tracks as a link is its own, and one at a path it doesn't track is
// untracked, which the clean removes as a link, never following it.
func (job *integrateJobRun) linksWhereTracked(links []string, pin string) string {
	if len(links) == 0 {
		return ""
	}
	// kinds is what the merge holds at each path it tracks but its links: a file, a directory or a submodule.
	kinds := map[string]string{}
	listings := [][3]string{{job.repository, job.merge, ""}}
	if pin != "" {
		listings = append(listings, [3]string{filepath.Join(job.mirrors, "TypeScript.git"), pin, job.typeScript + "/"})
	}
	for _, listing := range listings {
		entries, listError := gitOutput(listing[0], "ls-tree", "-r", "-t", "-z", "--full-tree", listing[1])
		if listError != nil {
			return fmt.Sprintf("its links couldn't be read against the merge: %v", listError)
		}
		for _, entry := range strings.Split(entries, "\x00") {
			header, path, found := strings.Cut(entry, "\t")
			fields := strings.Fields(header)
			if !found || len(fields) != 3 || fields[0] == "120000" {
				continue
			}
			kind := "file"
			switch fields[0] {
			case "040000":
				kind = "directory"
			case "160000":
				kind = "submodule"
			}
			kinds[listing[2]+path] = kind
		}
	}
	standing := []string{}
	for _, link := range links {
		if kind := kinds[link]; kind != "" {
			standing = append(standing, link+" where the merge has a "+kind)
		}
	}
	if len(standing) == 0 {
		return ""
	}
	return fmt.Sprintf("%d symbolic link(s) stand where the merge tracks no link: %s", len(standing),
		strings.Join(firstOf(standing, keptTreeDoubtsSaid), ", "))
}

// removeTree removes tree and everything beneath it, given its owner's write back first, since a job killed while its
// tests held a tree left it read-only (giveTreeBack). A tree that isn't there is nothing to remove.
func removeTree(tree string) error {
	if giveBackError := giveTreeBack(tree); giveBackError != nil {
		return giveBackError
	}
	return os.RemoveAll(tree)
}

// keepTree keeps the working files the lay laid for the next job, renamed under the job's kept directory, since the
// runner wipes the scratch at the job's end: each checkout's `.git` is removed first, and nothing of git's is kept, as
// this file's opening says. It keeps them however the job ended, since the next lay hashes every file against its
// merge. A job that never laid a tree keeps none, so the files kept before it stay kept for the next. A keep that fails
// is said, and the next job lays afresh.
func (job *integrateJobRun) keepTree() {
	kept := job.keptTreeDirectory()
	if kept == "" || !job.copied {
		return
	}
	started := time.Now()
	if keepError := job.keepTreeAt(kept); keepError != nil {
		job.say("kept tree none, so the next job lays afresh: %v", keepError)
		return
	}
	job.say("kept tree %s's files at %s for the next job, no .git (a rename, %s)", shortCommit(job.merge), kept,
		integrateJobSeconds(time.Since(started)))
}

// keepTreeAt renames the laid tree's working files to kept, its checkouts' `.git` removed and whatever was kept there
// before removed first. TypeScript's `.git` is removed only once its place is proven reached through real directories,
// and through an os.Root of the tree, so the place the merge names can never take a removal outside the tree.
func (job *integrateJobRun) keepTreeAt(kept string) error {
	if _, statError := os.Lstat(job.tree); statError != nil {
		return fmt.Errorf("no tree stands at %s: %w", job.tree, statError)
	}
	if removeError := removeTree(filepath.Join(job.tree, ".git")); removeError != nil {
		return removeError
	}
	if checkError := typescript_submodule.CheckPlace(job.tree, job.typeScript); checkError != nil {
		return checkError
	}
	if removeError := withinTree(job.tree, func(root *os.Root) error {
		return root.RemoveAll(filepath.Join(filepath.FromSlash(job.typeScript), ".git"))
	}); removeError != nil {
		return removeError
	}
	if removeError := removeTree(kept); removeError != nil {
		return removeError
	}
	if makeError := os.MkdirAll(filepath.Dir(kept), 0o755); makeError != nil {
		return makeError
	}
	return os.Rename(job.tree, kept)
}
