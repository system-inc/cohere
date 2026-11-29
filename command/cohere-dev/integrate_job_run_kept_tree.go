package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Shackler's runner wipes the integrate job's home at every job's end, all of it but its caches (#w3hhsw3), so each
// job laid the merge's tree afresh: about 13,500 files of cohere's and 67,000 of its TypeScript pin's written, then
// every one stamped (stampTreeTimes), 9.7 s of J-qy8mqym's lay (#qwm3wc2). So the job keeps the tree it laid for the
// next one, renamed under its kept directory beside the replay store and the record its why lines read (keepTree), and
// the next job renames it back and moves it onto its own merge (restoreKeptTree, moveKeptTree): git checks out only
// what the merge changed, TypeScript is touched only when its pin moved, and only what changed is stamped again, so
// every file the merge didn't change keeps the time Go's test cache keyed it on, never written or stamped again.
//
// A kept tree is the last job's, with whatever its tests and its checks left in it, so it is moved only to be proven
// the merge's. Its checkout is forced, so a tracked file something rewrote is written again from its blob whatever its
// time says: git reads a file whose stat isn't the one its index holds as changed, every write moves a file's change
// time, which no process can set, and the job that kept the tree had its index hash again every file changed in that
// job (hashChangedSinceLay), so git's stat in whole seconds hides none. Everything untracked, ignored files among them,
// is cleaned away. Then no tracked file may differ from the merge's, its TypeScript must be at the pin, no index entry
// may be one git is told not to check, and nothing untracked may be left. The stamp reads every tracked path's time, so
// the tree is then on its stamp, which the tests step's walk (treeOffTheStamp) says again before its tests, and refuses
// the landing on after them, as on every job. Any doubt has the lay discard the kept tree and lay one afresh, saying
// why: no tree kept, a kept tree that isn't a checkout of the job's mirrors, a checkout or a clean that failed, a file
// differing from the merge, an entry unchecked, a path left untracked.

// keptTreeName is the folder under the integrate job's kept directory (replayDirectory) holding the tree kept between
// jobs: `tree`, the tree itself with its TypeScript checkout inside it, and beside it what the job's mirrors keep of
// each checkout, git's worktree directory holding its index and its `HEAD`, `cohere.git` and `TypeScript.git`.
// keptTreeGathering is where a keep gathers them first, renamed to keptTreeName once whole, so a keep cut short never
// stands as a kept tree.
const (
	keptTreeName      = "cohere-dev-kept-tree"
	keptTreeGathering = keptTreeName + ".gathering"
)

// keptTreeDoubtsSaid is how many paths a doubt of a kept tree names before it counts the rest.
const keptTreeDoubtsSaid = 5

// keptTreeDirectory is where the integrate job keeps its laid tree between jobs, empty when it keeps no directory
// across jobs: the tree then stays where it was laid, and a scratch that outlives the job keeps it there.
func (job *integrateJobRun) keptTreeDirectory() string {
	if directory := job.replayDirectory(); directory != "" {
		return filepath.Join(directory, keptTreeName)
	}
	return ""
}

// keptCheckout is one checkout of the laid tree: where it is, the repository among the job's mirrors whose worktree it
// is, and the name its worktree directory is kept under in keptTreeName.
type keptCheckout struct {
	path       string
	repository string
	kept       string
}

// keptCheckouts are the laid tree's checkouts, cohere's and its TypeScript's.
func (job *integrateJobRun) keptCheckouts() []keptCheckout {
	return []keptCheckout{
		{path: job.tree, repository: job.repository, kept: "cohere.git"},
		{path: filepath.Join(job.tree, "TypeScript"), repository: filepath.Join(job.mirrors, "TypeScript.git"),
			kept: "TypeScript.git"},
	}
}

// worktreeDirectory is the directory repository keeps checkout's worktree in, its index and its `HEAD` among it, as
// checkout's `.git` file names it, `gitdir: <path>`, which must be an entry of repository's own worktrees, symlinks
// resolved as git resolves them; or why it isn't, fs.ErrNotExist among the reasons when checkout has no `.git`. A
// checkout whose `.git` names no worktree of repository's isn't the job's, and a git run in one that has none answers
// for whatever repository is around it.
func worktreeDirectory(checkout string, repository string) (string, error) {
	contents, readError := os.ReadFile(filepath.Join(checkout, ".git"))
	if readError != nil {
		return "", readError
	}
	named, found := strings.CutPrefix(strings.TrimSpace(string(contents)), "gitdir: ")
	// git writes the repository's path resolved, /var as /private/var on a Mac, and the worktree directory itself may
	// not be there yet, before a kept one is put back, so the repositories are what is compared.
	resolved := func(path string) string {
		if real, resolveError := filepath.EvalSymlinks(path); resolveError == nil {
			return real
		}
		return filepath.Clean(path)
	}
	if !found || !filepath.IsAbs(named) || filepath.Base(filepath.Dir(named)) != "worktrees" ||
		resolved(filepath.Dir(filepath.Dir(named))) != resolved(repository) {
		return "", fmt.Errorf("%s's .git names %q, no worktree of %s", checkout, strings.TrimSpace(string(contents)),
			repository)
	}
	return named, nil
}

// restoreKeptTree puts the tree the last job kept back at job.tree, and what the job's mirrors keep of each of its
// checkouts back in their worktrees. It returns true when a tree stands at job.tree to be moved, the one put back or
// one a scratch that outlives its job left where it was laid, or false with the doubt the lay says as it lays afresh.
func (job *integrateJobRun) restoreKeptTree(times *layTimes) (bool, string) {
	if _, statError := os.Lstat(job.tree); statError == nil {
		return true, ""
	}
	kept := job.keptTreeDirectory()
	if kept == "" {
		return false, "the job keeps no directory across jobs, so no tree was kept for it"
	}
	if _, statError := os.Lstat(filepath.Join(kept, "tree")); statError != nil {
		return false, "no tree was kept at " + kept
	}
	restoreError := times.timed("restore", func() error {
		// The tree goes back first, so each checkout's own .git then names where its worktree directory goes.
		if renameError := os.Rename(filepath.Join(kept, "tree"), job.tree); renameError != nil {
			return renameError
		}
		for _, checkout := range job.keptCheckouts() {
			from := filepath.Join(kept, checkout.kept)
			if _, statError := os.Lstat(from); errors.Is(statError, fs.ErrNotExist) {
				continue
			}
			directory, directoryError := worktreeDirectory(checkout.path, checkout.repository)
			if directoryError != nil {
				return directoryError
			}
			if makeError := os.MkdirAll(filepath.Dir(directory), 0o755); makeError != nil {
				return makeError
			}
			if renameError := os.Rename(from, directory); renameError != nil {
				return renameError
			}
		}
		return os.RemoveAll(kept)
	})
	if restoreError != nil {
		return false, fmt.Sprintf("the tree kept at %s couldn't be put back: %v", kept, restoreError)
	}
	return true, ""
}

// moveKeptTree moves the tree standing at job.tree, the last job's, to the merge in place, and its TypeScript to pin
// when the merge pins one, and proves it the merge's, as this file's opening says. It returns what the lay says of the
// tree, or the doubt it is laid afresh for instead.
func (job *integrateJobRun) moveKeptTree(pin string, times *layTimes) (string, string) {
	if _, directoryError := worktreeDirectory(job.tree, job.repository); directoryError != nil {
		return "", fmt.Sprintf("the tree at %s is no checkout of the job's mirrors: %v", job.tree, directoryError)
	}
	// Ignored: a `HEAD` that can't be read is said as none, and the checkout below moves it whatever it was.
	was, _ := gitOutput(job.tree, "rev-parse", "--verify", "--quiet", "HEAD")
	// A job killed while its tests held the tree left it read-only, which the checkout can't write over, though such a
	// job keeps nothing, and a tree left where it was laid is the one a scratch that outlives the job holds.
	if giveBackError := times.timed("give back", func() error {
		return giveTreeBack(job.tree)
	}); giveBackError != nil {
		return "", giveBackError.Error()
	}
	for _, part := range []struct {
		name      string
		directory string
		arguments []string
	}{
		{"checkout", job.tree, []string{"checkout", "--quiet", "--detach", "--force", job.merge}},
		// Twice forced, so an untracked repository a test made inside the tree goes too.
		{"clean", job.tree, []string{"clean", "-q", "-f", "-f", "-d", "-x", "-e", "TypeScript"}},
	} {
		if partError := times.timed(part.name, func() error {
			if output, gitError := gitCombined(part.directory, part.arguments...); gitError != nil {
				return fmt.Errorf("%w: %s", gitError, output)
			}
			return nil
		}); partError != nil {
			return "", fmt.Sprintf("its %s failed: %v", part.name, partError)
		}
	}
	typeScriptSaid := ""
	if pin != "" {
		said, doubt := job.moveKeptTypeScript(pin, times)
		if doubt != "" {
			return "", doubt
		}
		typeScriptSaid = said
	}
	if checkSubmodulesError := times.timed("submodules", func() error {
		return checkSubmodules(job.tree)
	}); checkSubmodulesError != nil {
		return "", checkSubmodulesError.Error()
	}
	left := []string{}
	if stampError := times.timed("stamp", func() (stampError error) {
		left, stampError = job.stampLaidTrees(pin)
		return stampError
	}); stampError != nil {
		return "", stampError.Error()
	}
	if len(left) > 0 {
		return "", fmt.Sprintf("%d tracked file(s) differ from the merge's after its checkout: %s", len(left),
			strings.Join(firstOf(left, keptTreeDoubtsSaid), ", "))
	}
	off := []string{}
	if proofError := times.timed("proof", func() error {
		for _, tree := range job.laidTrees(pin) {
			// Every entry of the index and every path it doesn't track, ignored ones among them, each tagged: `H` is a
			// tracked file git checks, and every other tag is a doubt. `?` is a path the clean left; any other is an
			// entry marked assume-unchanged or skip-worktree, which the checkout, the refresh and the diff above all
			// pass over, whatever bytes stand at its path. The stamp above read every tracked path's time and set the
			// ones off it, so what is untracked is all the walk before the tests could still find off the stamp.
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
	if was == "" {
		was = "an unread commit"
	} else {
		was = shortCommit(was)
	}
	return shortCommit(job.merge) + " at " + job.tree + ", the last job's tree moved from " + was + typeScriptSaid +
		", only what changed stamped by content", ""
}

// moveKeptTypeScript leaves the kept tree's TypeScript where it is when it is a checkout of the job's TypeScript
// mirror at pin, cleaned of everything untracked, and lays it afresh at pin when it isn't, its pin moved or none kept.
// It returns what the lay says of it, or the doubt the whole tree is laid afresh for.
func (job *integrateJobRun) moveKeptTypeScript(pin string, times *layTimes) (string, string) {
	typeScript := filepath.Join(job.tree, "TypeScript")
	mirror := filepath.Join(job.mirrors, "TypeScript.git")
	at := ""
	if _, directoryError := worktreeDirectory(typeScript, mirror); directoryError == nil {
		// Ignored: a checkout whose `HEAD` can't be read is at no pin, and is laid afresh below.
		at, _ = gitOutput(typeScript, "rev-parse", "--verify", "--quiet", "HEAD")
	}
	if at == pin {
		if cleanError := times.timed("TypeScript clean", func() error {
			if output, cleanError := gitCombined(typeScript, "clean", "-q", "-f", "-f", "-d", "-x"); cleanError != nil {
				return fmt.Errorf("%w: %s", cleanError, output)
			}
			return nil
		}); cleanError != nil {
			return "", fmt.Sprintf("its TypeScript's clean failed: %v", cleanError)
		}
		return ", its TypeScript kept at its pin " + shortCommit(pin), ""
	}
	if layError := times.timed("TypeScript", func() error {
		if removeError := removeTree(typeScript); removeError != nil {
			return removeError
		}
		// Ignored: a prune with nothing to prune says nothing, and the lay below says why it failed if it does.
		_, _ = gitCombined(mirror, "worktree", "prune")
		return layTypeScript(mirror, job.tree, pin)
	}); layError != nil {
		return "", fmt.Sprintf("its TypeScript couldn't be laid afresh at %s: %v", shortCommit(pin), layError)
	}
	if at == "" {
		return ", its TypeScript laid afresh at " + shortCommit(pin) + ", none kept at a pin", ""
	}
	return ", its TypeScript laid afresh at " + shortCommit(pin) + ", its pin moved from " + shortCommit(at), ""
}

// stampLaidTrees stamps each laid tree by content (stampTreeTimes) and returns the tracked paths that differed from
// its `HEAD`, left their own times, named from the laid tree's root.
func (job *integrateJobRun) stampLaidTrees(pin string) ([]string, error) {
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

// discardTree removes the tree at job.tree, any tree kept between jobs and any keep cut short, and prunes what the
// job's mirrors keep of the checkouts removed, so the lay lays the tree afresh where nothing of an earlier one stands.
func (job *integrateJobRun) discardTree() error {
	places := []string{job.tree}
	if kept := job.keptTreeDirectory(); kept != "" {
		places = append(places, kept, filepath.Join(filepath.Dir(kept), keptTreeGathering))
	}
	for _, place := range places {
		if removeError := removeTree(place); removeError != nil {
			return removeError
		}
	}
	for _, repository := range []string{job.repository, filepath.Join(job.mirrors, "TypeScript.git")} {
		// Ignored: a prune with nothing to prune says nothing, and the add after says why it failed if it does.
		_, _ = gitCombined(repository, "worktree", "prune")
	}
	return nil
}

// removeTree removes tree and everything beneath it, given its owner's write back first, since a job killed while its
// tests held a tree left it read-only (giveTreeBack). A tree that isn't there is nothing to remove.
func removeTree(tree string) error {
	if giveBackError := giveTreeBack(tree); giveBackError != nil {
		return giveBackError
	}
	return os.RemoveAll(tree)
}

// keepTree keeps the tree the lay laid for the next job, renamed under the job's kept directory with what the job's
// mirrors keep of its checkouts, since the runner wipes the scratch at the job's end. It keeps it however the job
// ended, since the next lay proves whatever it finds or lays afresh. A job that never laid a tree keeps none, so the
// tree kept before it stays kept for the next. A keep that fails is said, and the next job lays afresh.
func (job *integrateJobRun) keepTree() {
	kept := job.keptTreeDirectory()
	if kept == "" || job.laidAt.IsZero() {
		return
	}
	started := time.Now()
	hashed, hashError := job.hashChangedSinceLay()
	if hashError != nil {
		job.say("kept tree none, so the next job lays afresh: its index couldn't take what changed since the lay: %v",
			hashError)
		return
	}
	if keepError := job.keepTreeAt(kept); keepError != nil {
		job.say("kept tree none, so the next job lays afresh: %v", keepError)
		return
	}
	job.say("kept tree %s at %s for the next job, %d tracked file(s) changed since the lay hashed into its index "+
		"(%s)", shortCommit(job.merge), kept, hashed, integrateJobSeconds(time.Since(started)))
}

// hashChangedSinceLay has each laid tree's index hash again every tracked file whose change time is in the second the
// lay began or after, and returns how many. git trusts an index entry whose stat is the file's, and its stat holds
// whole seconds, so a file changed in the second its stat was taken, then rewritten in that second keeping its size
// and its time, reads to git as the one it hashed, to a refresh and to `update-index` alike. git guards that by a
// file's modification time against the index's own, which the stamp puts years in the past, so the guard is kept here
// by the change time, which every write moves and no process sets. Each such entry is written again with no stat,
// its mode and its blob as they were (`update-index --index-info`), so the refresh after hashes its file as it stands
// now: one whose bytes are its blob's gets the stat it has, and one that differs keeps none, which the next job's
// checkout reads as a file to write again from its merge. What the lay checked out and stamped and whatever the tests
// or the checks wrote, a file rewritten in place with its time put back among them, is hashed, so the first keep after
// a tree laid afresh hashes every file. Only a write after the refresh, in the very second it reads, could pass unseen,
// and the refresh is the job's last touch of the tree before it is kept.
func (job *integrateJobRun) hashChangedSinceLay() (int, error) {
	// Ignored: a tree with no TypeScript gitlink needs no pin.
	pin, _ := gitOutput(job.repository, "rev-parse", "--verify", "--quiet", job.merge+":TypeScript")
	since := job.laidAt.Truncate(time.Second)
	hashed := 0
	for _, tree := range job.laidTrees(pin) {
		entries, listError := gitOutput(tree, "ls-files", "--stage", "-z")
		if listError != nil {
			return hashed, listError
		}
		changed := []string{}
		for _, entry := range strings.Split(entries, "\x00") {
			header, path, found := strings.Cut(entry, "\t")
			fields := strings.Fields(header)
			// A submodule's gitlink is a tree of its own, hashed by its own pass, and an entry of a merge's other
			// stage is no checkout's.
			if !found || len(fields) != 3 || fields[0] == "160000" || fields[2] != "0" {
				continue
			}
			at, changeError := changeTime(filepath.Join(tree, filepath.FromSlash(path)))
			if errors.Is(changeError, fs.ErrNotExist) {
				// A file gone is one the next checkout writes again, its stat being no file's.
				continue
			}
			if changeError != nil {
				return hashed, changeError
			}
			if !at.Before(since) {
				changed = append(changed, fields[0]+" "+fields[1]+"\t"+path)
			}
		}
		if len(changed) == 0 {
			continue
		}
		unstated := exec.Command("git", "update-index", "-z", "--index-info")
		unstated.Dir = tree
		unstated.Stdin = strings.NewReader(strings.Join(changed, "\x00") + "\x00")
		if output, unstateError := unstated.CombinedOutput(); unstateError != nil {
			return hashed, fmt.Errorf("git update-index --index-info in %s: %w: %s", tree, unstateError,
				strings.TrimSpace(string(output)))
		}
		// Ignored: --refresh exits 1 when an entry's file differs from its blob, which is the entry left with no stat
		// for the next checkout to write again.
		_, _ = gitCombined(tree, "update-index", "-q", "--refresh")
		hashed += len(changed)
	}
	return hashed, nil
}

// keepTreeAt gathers the laid tree and its checkouts' worktree directories beside kept, then renames the gathering to
// kept, whatever was kept or gathered there before removed first.
func (job *integrateJobRun) keepTreeAt(kept string) error {
	if _, statError := os.Lstat(job.tree); statError != nil {
		return fmt.Errorf("no tree stands at %s: %w", job.tree, statError)
	}
	gathering := filepath.Join(filepath.Dir(kept), keptTreeGathering)
	for _, place := range []string{gathering, kept} {
		if removeError := removeTree(place); removeError != nil {
			return removeError
		}
	}
	if makeError := os.MkdirAll(gathering, 0o755); makeError != nil {
		return makeError
	}
	for _, checkout := range job.keptCheckouts() {
		directory, directoryError := worktreeDirectory(checkout.path, checkout.repository)
		if errors.Is(directoryError, fs.ErrNotExist) {
			// A merge that pins no TypeScript has no checkout of it.
			continue
		}
		if directoryError != nil {
			return directoryError
		}
		if renameError := os.Rename(directory, filepath.Join(gathering, checkout.kept)); renameError != nil {
			return renameError
		}
	}
	if renameError := os.Rename(job.tree, filepath.Join(gathering, "tree")); renameError != nil {
		return renameError
	}
	return os.Rename(gathering, kept)
}
