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
func (job *integrateJobRun) restoreKeptTree(times *layTimes) (bool, string) {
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
func (job *integrateJobRun) moveKeptTree(pin string, times *layTimes) (string, string) {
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
	// Placed in turn, since TypeScript's checkout is made inside cohere's, and settled in turn (settleInTurn), each
	// settle's entries and listing carried to the stamp after both.
	for _, checkout := range checkouts {
		if doubt := job.placeWorkingFiles(times, checkout); doubt != "" {
			return "", doubt
		}
	}
	settled := []keptSettled{}
	if doubt := job.settleInTurn(times, checkouts, func(times *layTimes, checkout keptCheckout) string {
		result, doubt := settleWorkingFiles(gitCombined, times, checkout, time.Now)
		settled = append(settled, result)
		return doubt
	}); doubt != "" {
		return "", doubt
	}
	typeScriptSaid := ""
	switch {
	case len(checkouts) == 2:
		typeScriptSaid = ", its TypeScript's files moved onto its pin " + shortCommit(pin)
	case pin != "":
		if layError := times.timed("TypeScript", func() error {
			return layTypeScript(filepath.Join(job.mirrors, "TypeScript.git"), job.tree, job.typeScript, pin)
		}); layError != nil {
			return "", fmt.Sprintf("its TypeScript couldn't be laid at %s: %v", shortCommit(pin), layError)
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
		for _, tree := range job.laidTrees(pin) {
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
					off = append(off, "untracked "+job.laidPath(tree, path))
				default:
					off = append(off, "unchecked "+job.laidPath(tree, path)+" tagged "+tag)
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

// settleInTurn settles each of checkouts with settle, one after another, cohere's first, and proves TypeScript's place
// again (typescript_submodule.CheckPlace) before each one after it. Cohere's forced checkout lays the merge's tree
// around TypeScript's place, any link the merge holds among it, so a check made before it proves nothing after it.
// Settled at once, as they once were, cohere's checkout could swap an ancestor for a link while TypeScript's settle
// still ran, and TypeScript's checkout and clean would have acted wherever the link points (#603's Must 4). The cost is
// the overlap of the two hashes. It returns the doubt the tree is laid afresh for, or nothing.
func (job *integrateJobRun) settleInTurn(
	times *layTimes,
	checkouts []keptCheckout,
	settle func(*layTimes, keptCheckout) string,
) string {
	for index, checkout := range checkouts {
		if index > 0 {
			if checkError := typescript_submodule.CheckPlace(job.tree, job.typeScript); checkError != nil {
				return fmt.Sprintf("its TypeScript's place after cohere's checkout: %v", checkError)
			}
		}
		if doubt := settle(times, checkout); doubt != "" {
			return doubt
		}
	}
	return ""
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
func (job *integrateJobRun) placeWorkingFiles(times *layTimes, checkout keptCheckout) string {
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
	times *layTimes,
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
			return keptSettled{}, fmt.Sprintf("its %s%s failed: %v", checkout.label, part.name, partError)
		}
	}
	return settled, ""
}

// stampLaidTrees stamps each laid tree by content (stampTreeTimes) and returns the tracked paths that differed from
// its `HEAD`, left their own times, named from the laid tree's root: the fresh lay's stamp, where nothing was hashed
// before its checkout.
func (job *integrateJobRun) stampLaidTrees(pin string) ([]string, error) {
	if pin != "" {
		if checkError := typescript_submodule.CheckPlace(job.tree, job.typeScript); checkError != nil {
			return nil, checkError
		}
	}
	left := []string{}
	for _, tree := range job.laidTrees(pin) {
		unstamped, stampError := stampTreeTimes(tree)
		if stampError != nil {
			return nil, fmt.Errorf("stamping %s's times by content: %w", tree, stampError)
		}
		for _, path := range unstamped {
			left = append(left, job.laidPath(tree, path))
		}
	}
	return left, nil
}

// laidPath is path, a path of tree, one of the laid trees (laidTrees), as named from the laid tree's root, so its
// TypeScript's paths read beneath it.
func (job *integrateJobRun) laidPath(tree string, path string) string {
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
			return fmt.Errorf("%s couldn't be removed (%w), nor moved out of the lay's way: %w", place, removeError,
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
	if kept == "" || !job.laid {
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
