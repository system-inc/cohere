package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// A worktree is whole or gone (#qyvh3p9). git deletes a worktree's files where they lie and its registration last, so a
// `git worktree remove` stopped partway leaves a folder that looks alive: its .git and its branch are there, thousands
// of its files aren't, a branch can be started in it, and a commit of everything there would delete those files from
// cohere. So steward never deletes one where it stands. Its one road out, for a retirement, a removal, an archive and a
// submodule's own copy alike, is worktreeRemoval.run:
//
//  1. Make a folder for this attempt in leavingFolderName, beside the worktree and so on its volume, and lock it. The
//     lock goes with the steward that holds it, however it ends.
//  2. Rename the worktree into it, whole: a link to a shared submodule and a copy of its own go in the same rename.
//     Then tell git where each checkout is now. A retirement asks right before the rename whether the worktree is
//     still idle, holding git's registrations as it asks (moveCheckouts).
//  3. Look at it there once more, where nobody reaches it by its path any longer (lastLook): first whether a program
//     stands in it, then, once none does, whether it is still what let it go, and for a retirement whether it is idle
//     still. When a program does, or it isn't, rename it back.
//  4. Rename the attempt to end in goingSuffix. That name is the decision to delete, and a rename is never half done.
//  5. Have git forget it, which touches no file, since the place git was told is gone since step 4.
//  6. Delete it. `worktree remove` and `worktree archive` do so before they return, for the one they were asked for. A
//     make or a move stops after step 5 and leaves the files to one sweep in the background, which each of these verbs
//     starts as it ends when anything is left, and which retires landed worktrees for a make (worktree_sweep.go).
//
// Stopped before step 4 it is whole, in its place or out of it, and the next steward puts it back (finishRemovals),
// where it is judged as any other. Stopped after, the next steward has the sweep finish it. Nothing in
// leavingFolderName sits where a named worktree does, so none is counted, moved, retired or archived there.
//
// Whoever asks for a worktree by its name while it is being retired keeps it. The name's own steward marks it active
// (markAskedFor), then fetches, which takes git's registrations, and only then looks whether it stands. So a retirement
// that asks after the mark leaves it in its place, and one that asked before has it out by the time that steward looks,
// which waits for it (waitUntilDecided) with the mark there for the last look to find.

// leavingFolderName is the folder worktrees leave through, beside the named worktrees.
const leavingFolderName = ".cohere-wt-leaving"

// goingSuffix ends the name of an attempt whose worktree is to be deleted.
const goingSuffix = ".going"

// copySuffix ends the name of an attempt that takes out a submodule's own copy, which is never put back once steward
// stopped: its worktree stands, and has the shared checkout linked in its place.
const copySuffix = ".copy"

// attemptPattern is what an attempt's folder is named (newAttempt).
var attemptPattern = regexp.MustCompile(`^[0-9]+-[0-9]+(\.going|\.copy)?$`)

// folderNotes is Finder's file of a folder's window, which it may write into any folder and which is nobody's work.
const folderNotes = ".DS_Store"

// removalStep is a step of a removal, by what has just been done.
type removalStep string

const (
	removalPlaced       removalStep = "Placed"
	removalMoved        removalStep = "Moved"
	removalRegistered   removalStep = "Registered"
	removalAsked        removalStep = "Asked"
	removalLooked       removalStep = "Looked"
	removalGoing        removalStep = "Going"
	removalUnregistered removalStep = "Unregistered"
	removalDeleted      removalStep = "Deleted"
)

// registeredCheckout is a checkout that leaves in one rename: its place beneath the folder that is renamed, empty for
// that folder itself, and the git directory of the repository that registers it.
type registeredCheckout struct {
	place      string
	repository string
}

// worktreeRemoval takes one checkout out: the folder at path, named name in its attempt in leaving, with every checkout
// in it, itself first. copied is whether it is a submodule's own copy. look is asked once it is out of its place and no
// program stands in it, and is why it isn't to go after all. idle, nil but for a retirement, is asked right before it
// leaves its place and again after look, and is why it isn't idle any more: a removal asked for by name never waits for
// that. needsTold is whether it stands where nobody can tell if a program does (nobodyIn). deletion is who deletes its
// files, this removal unless it is deletionInBackground. standing reads where programs stand, workingFolders when it is
// nil, as it is but in a test. reached, nil but in a test, is told each step and stops the removal there, as a steward
// that ends there does, by returning an error.
type worktreeRemoval struct {
	path      string
	name      string
	leaving   string
	checkouts []registeredCheckout
	copied    bool
	look      func(moved string) error
	idle      func(directory string) error
	needsTold bool
	deletion  fileDeletion
	standing  func() ([]workingFolder, error)
	reached   func(step removalStep) error
}

// at tells reached that step is done.
func (removal worktreeRemoval) at(step removalStep) error {
	if removal.reached == nil {
		return nil
	}
	return removal.reached(step)
}

// run takes the checkout out, and reports whether it is gone from its place for good. With false it stands where it
// stood, or the error says where it is whole. With true an error is what kept git from forgetting it or its files from
// being deleted, which the next steward goes on with.
func (removal worktreeRemoval) run() (bool, error) {
	if movableError := removal.checkMovable(); movableError != nil {
		return false, movableError
	}
	stood, resolveError := filepath.EvalSymlinks(removal.path)
	if resolveError != nil {
		return false, resolveError
	}
	// Asked first where it stands, so a program that is in it isn't moved from under and back.
	// Where this machine never tells, the last look says so.
	if standingError := removal.nobodyIn(1, stood); standingError != nil &&
		!errors.Is(standingError, errorPlacesHidden) {
		return false, standingError
	}
	attempt, release, attemptError := removal.makeAttempt()
	if attemptError != nil {
		return false, attemptError
	}
	defer release()
	if stopped := removal.at(removalPlaced); stopped != nil {
		return false, stopped
	}

	moved := filepath.Join(attempt, removal.name)
	var stopped error
	moveError := moveCheckouts(removal.path, moved, removal.checkouts, func() error {
		return removal.takenBack(removal.path)
	}, func() error {
		stopped = removal.at(removalMoved)
		return stopped
	})
	if stopped != nil {
		return false, stopped
	}
	if moveError != nil {
		if _, statError := os.Lstat(moved); errors.Is(statError, fs.ErrNotExist) {
			clearAttempt(attempt)
			var refused *removalRefused
			if errors.As(moveError, &refused) {
				return false, refused
			}
			return false, fmt.Errorf("moving it out of its place: %w", moveError)
		}
		return false, removal.putBack(attempt, moveError)
	}
	if stopped := removal.at(removalRegistered); stopped != nil {
		return false, stopped
	}
	lookError, stopped := removal.lastLook(moved, stood)
	if stopped != nil {
		return false, stopped
	}
	if lookError != nil {
		// Said of the place it is put back to, which is where a reader finds it.
		return false, removal.putBack(attempt, &removalRefused{
			reason: strings.ReplaceAll(lookError.Error(), moved, removal.path)})
	}
	if stopped := removal.at(removalLooked); stopped != nil {
		return false, stopped
	}

	going := strings.TrimSuffix(attempt, copySuffix) + goingSuffix
	if renameError := os.Rename(attempt, going); renameError != nil {
		return false, removal.putBack(attempt, renameError)
	}
	if stopped := removal.at(removalGoing); stopped != nil {
		return true, stopped
	}
	return true, removal.finish(going, repositoriesOf(removal.checkouts))
}

// lastLook is why the checkout, moved from stood to moved, isn't to go after all, and an error when it was stopped
// between its two questions.
//
// It asks first whether a program stands in it, and reads its files only once none does. Since the rename nobody gets
// in by its path, so from then on nobody is in it at all, and what a program that has left wrote is there to be read.
// Asked the other way round, a program could write after the files were read and leave before it was looked for.
// Deleting takes seconds on a large tree, and whatever was written in them would go with it.
func (removal worktreeRemoval) lastLook(moved string, stood string) (error, error) {
	resolved, resolveError := filepath.EvalSymlinks(moved)
	if resolveError != nil {
		return resolveError, nil
	}
	// By both its places: a kernel that told a program's folder by the path it had when the program went there would
	// find nobody by the new one, and nothing else is at the old.
	standingError := removal.nobodyIn(2, resolved, stood)
	if errors.Is(standingError, errorPlacesHidden) {
		fmt.Fprintf(streams.Errors, "steward: %s goes without asking whether a program stands in it: %v\n",
			removal.path, standingError)
	} else if standingError != nil {
		return standingError, nil
	}
	if stopped := removal.at(removalAsked); stopped != nil {
		return nil, stopped
	}
	if lookError := removal.look(moved); lookError != nil {
		return lookError, nil
	}
	// Last, since the look above reads every file and takes the longest, and its owner may ask for it meanwhile.
	return removal.takenBack(moved), nil
}

// takenBack is why the worktree, now at directory, isn't idle any more, nil when it is, and for a removal that doesn't
// ask.
func (removal worktreeRemoval) takenBack(directory string) error {
	if removal.idle == nil {
		return nil
	}
	if idleError := removal.idle(directory); idleError != nil {
		return &removalRefused{reason: idleError.Error()}
	}
	return nil
}

// nobodyIn refuses when a program of this account stands in one of places, asking times times: one that ended as it was
// asked may have left a child that wasn't listed yet, which the next asking lists.
//
// It sees a program by its working folder alone. One that holds a file or a folder of the worktree open without
// standing in it isn't seen, nor one of another account, and what it writes through what it holds goes with the
// worktree.
//
// Most who edit a worktree stand elsewhere and write by its whole path, so they are never seen here, and what they save
// is kept otherwise. Saved and not committed, it shows in git's status, and committed and not landed, the commit shows:
// a retirement and `remove` refuse either, and an archive holds both. Committed and landed, origin/main holds it, so
// nothing is lost with the worktree. A make's retirement waits worktreeIdleAfter as well (stillIdle), counted from
// git's own files and steward's marker, which a commit touches and a save alone doesn't. `remove`, asked for by name,
// doesn't wait.
//
// After the rename a write by the old path fails, or makes a new folder there, which no removal touches. A worktree
// that is to go back then finds its place taken, and stays whole where it is, named by every steward until somebody
// makes room.
//
// A file git ignores shows in no status, so it is asked for by itself (checkIgnoredAreCaches): one that isn't a cache
// keeps its worktree on every way out, asked where the worktree stands and again in the last look, so one saved while
// the first checks ran is found.
//
// Where it can't be told who stands where, a worktree that needsTold stands: an archive's, which holds somebody's
// draft. Any other is landed, clean and out of its place by then, and on a machine that never tells (errorPlacesHidden)
// keeping it would keep every one, until the ceiling stopped the makes: there it goes, saying it wasn't asked. On one
// that tells, the failure passes, and it stands for the next make. A machine that never tells is answered with an error
// as well, errorPlacesHidden, so a worktree goes on it only where a caller says so, and stands where one forgets.
func (removal worktreeRemoval) nobodyIn(times int, places ...string) error {
	read := removal.standing
	if read == nil {
		read = workingFolders
	}
	for range times {
		process, standing, readError := standsIn(places, read)
		if readError != nil && !removal.needsTold && errors.Is(readError, errorPlacesHidden) {
			return readError
		}
		if readError != nil {
			return &removalRefused{reason: fmt.Sprintf("whether a program stands in it can't be told: %v",
				readError)}
		}
		if standing {
			return &removalRefused{reason: fmt.Sprintf("process %d (%s) stands in it", process.pid, process.name)}
		}
	}
	return nil
}

// checkMovable refuses a checkout a rename wouldn't take whole, or that git itself would keep: one whose folder is a
// link or no folder, one whose .git names its registration by a path from where it stands, which would name nothing
// after a move, one git locked, and one whose registration holds a repository of its own under modules, which would go
// with it.
func (removal worktreeRemoval) checkMovable() error {
	information, statError := os.Lstat(removal.path)
	if statError != nil {
		return statError
	}
	if !information.IsDir() {
		return &removalRefused{reason: removal.path + " is a link or a file, not a folder holding a worktree"}
	}
	for _, checkout := range removal.checkouts {
		directory := filepath.Join(removal.path, checkout.place)
		contents, readError := os.ReadFile(filepath.Join(directory, ".git"))
		if readError != nil {
			return readError
		}
		registration, named := strings.CutPrefix(strings.TrimSpace(string(contents)), "gitdir: ")
		if !named || !filepath.IsAbs(registration) {
			return &removalRefused{reason: fmt.Sprintf("%s's .git names its git directory as %q, which would name "+
				"nothing once it is moved", directory, strings.TrimSpace(string(contents)))}
		}
		if _, lockedError := os.Lstat(filepath.Join(registration, "locked")); !errors.Is(lockedError, fs.ErrNotExist) {
			return &removalRefused{reason: fmt.Sprintf("%s is locked; git worktree unlock %s ends that", directory,
				shellQuoted(directory))}
		}
		modules, modulesError := os.ReadDir(filepath.Join(registration, "modules"))
		if modulesError != nil && !errors.Is(modulesError, fs.ErrNotExist) {
			return modulesError
		}
		if len(modules) > 0 {
			return &removalRefused{reason: fmt.Sprintf("%s's git directory holds a repository of its own under "+
				"modules, %s, which may hold commits nothing else does; remove that worktree by hand", directory,
				modules[0].Name())}
		}
	}
	return nil
}

// makeAttempt makes this removal's folder and locks it, and returns it with what lets the lock go.
func (removal worktreeRemoval) makeAttempt() (string, func(), error) {
	attempt := filepath.Join(removal.leaving, newAttempt())
	if removal.copied {
		attempt += copySuffix
	}
	if makeError := os.MkdirAll(attempt, 0o700); makeError != nil {
		return "", nil, fmt.Errorf("making the folder it leaves through: %w", makeError)
	}
	release, held, holdError := holdAttempt(attempt)
	if holdError == nil && !held {
		holdError = errors.New("another steward holds it")
	}
	if holdError != nil {
		clearAttempt(attempt)
		return "", nil, fmt.Errorf("locking %s, the folder it leaves through: %w", attempt, holdError)
	}
	return attempt, release, nil
}

// holdAttempt locks the folder of an attempt, and reports whether it did: a steward still at work on it holds it. The
// lock is on the folder itself, so it follows it through a rename and goes when the steward holding it ends.
func holdAttempt(attempt string) (func(), bool, error) {
	if !filesLock {
		return func() { /* No file locks here, so there is nothing to let go. */ }, true, nil
	}
	folder, openError := os.Open(attempt)
	if openError != nil {
		return nil, false, openError
	}
	taken, lockError := tryLockFile(folder)
	if lockError != nil || !taken {
		return nil, false, errors.Join(lockError, folder.Close())
	}
	return func() {
		unlockFile(folder)
		// Ignored: the folder was only locked, and its lock is let go above.
		_ = folder.Close()
	}, true, nil
}

// moveCheckouts renames the folder at from to to, where nothing may stand, and tells each repository where its checkout
// is now, holding every repository's registrations: between the two git reads a registration that names nothing, and
// would prune it. before, when it isn't nil, is called right before the rename, with the registrations held, and leaves
// the folder in its place with an error. renamed, when it isn't nil, is called between the two and stops it there with
// one.
func moveCheckouts(from string, to string, checkouts []registeredCheckout, before func() error,
	renamed func() error) error {
	return holdingEach(repositoriesOf(checkouts), func() error {
		if _, statError := os.Lstat(to); !errors.Is(statError, fs.ErrNotExist) {
			return errors.Join(fmt.Errorf("something stands at %s", to), statError)
		}
		if before != nil {
			if stays := before(); stays != nil {
				return stays
			}
		}
		if renameError := os.Rename(from, to); renameError != nil {
			return renameError
		}
		if renamed != nil {
			if stopped := renamed(); stopped != nil {
				return stopped
			}
		}
		for _, checkout := range checkouts {
			if repairError := repairShared(checkout.repository, filepath.Join(to, checkout.place)); repairError != nil {
				return repairError
			}
		}
		return nil
	})
}

// repositoriesOf is each repository that registers one of checkouts, once and in one order, so no two stewards each
// hold what the other waits for.
func repositoriesOf(checkouts []registeredCheckout) []string {
	repositories := []string{}
	for _, checkout := range checkouts {
		repositories = append(repositories, checkout.repository)
	}
	slices.Sort(repositories)
	return slices.Compact(repositories)
}

// holdingEach runs run holding the registrations of every one of repositories (holdingRegistrations).
func holdingEach(repositories []string, run func() error) error {
	if len(repositories) == 0 {
		return run()
	}
	return holdingRegistrations(repositories[0], func() error {
		return holdingEach(repositories[1:], run)
	})
}

// putBack renames the checkout in attempt back to its place, whole, and returns reason, with where it is when it can't
// be.
func (removal worktreeRemoval) putBack(attempt string, reason error) error {
	moved := filepath.Join(attempt, removal.name)
	if backError := moveCheckouts(moved, removal.path, removal.checkouts, nil, nil); backError != nil {
		if _, statError := os.Lstat(moved); statError == nil {
			return fmt.Errorf("%w; and it couldn't be put back, so it is whole at %s, and the next steward worktree "+
				"puts it back: %w", reason, moved, backError)
		}
		return fmt.Errorf("%w; it is back in its place, and git couldn't be told: %w", reason, backError)
	}
	clearAttempt(attempt)
	return reason
}

// clearAttempt removes an attempt's folder once nothing is left in it, and leavingFolderName with it when it was the
// last.
func clearAttempt(attempt string) {
	for _, folder := range []string{attempt, filepath.Dir(attempt)} {
		// Ignored: neither goes while it holds anything else, and what stays is looked at by the next steward.
		_ = os.Remove(filepath.Join(folder, folderNotes))
		// Ignored: as above.
		_ = os.Remove(folder)
	}
}

// finish has git forget the worktree in going, an attempt decided on, and then deletes it, unless its files are left
// for the background.
func (removal worktreeRemoval) finish(going string, repositories []string) error {
	if forgetError := forgetGoing(going, repositories); forgetError != nil {
		return forgetError
	}
	if stopped := removal.at(removalUnregistered); stopped != nil {
		return stopped
	}
	if removal.deletion == deletionInBackground {
		return nil
	}
	if deleteError := deleteGoing(going); deleteError != nil {
		return deleteError
	}
	if stopped := removal.at(removalDeleted); stopped != nil {
		return stopped
	}
	clearAttempt(going)
	if _, statError := os.Lstat(going); !errors.Is(statError, fs.ErrNotExist) {
		// Said, since whoever deletes until nothing is left would otherwise find this one again without end.
		return errors.Join(fmt.Errorf("what was in %s is deleted, and its folder can't be removed", going), statError)
	}
	return nil
}

// goingNames is what is left in going, an attempt decided on, refusing one that holds anything no removal puts there.
func goingNames(going string) ([]string, error) {
	names, readError := attemptNames(going)
	if readError != nil {
		return nil, readError
	}
	for _, name := range names {
		if !strings.HasPrefix(name, worktreePrefix) {
			return nil, fmt.Errorf("%s is nothing steward put there, so %s is left as it is",
				filepath.Join(going, name), going)
		}
	}
	return names, nil
}

// forgetGoing has git forget the checkouts in going, an attempt decided on, deleting no file of theirs. git was told
// they are in the attempt by the name it had before that, and nothing is there now, so it only drops its registrations.
// One it dropped before is no longer listed.
func forgetGoing(going string, repositories []string) error {
	if _, namesError := goingNames(going); namesError != nil {
		return namesError
	}
	leaving, resolveError := filepath.EvalSymlinks(filepath.Dir(going))
	if resolveError != nil {
		return resolveError
	}
	was := filepath.Join(leaving, strings.TrimSuffix(filepath.Base(going), goingSuffix))
	for _, repository := range repositories {
		for _, attempt := range []string{was, was + copySuffix} {
			if forgetError := forgetBeneath(repository, attempt); forgetError != nil {
				return forgetError
			}
		}
	}
	return nil
}

// deleteGoing deletes the files in going, an attempt decided on that git has forgotten. What is deleted already is
// passed by.
func deleteGoing(going string) error {
	names, namesError := goingNames(going)
	if namesError != nil {
		return namesError
	}
	// Everything is deleted through this root, so no link in the worktree carries a deletion out of it.
	root, rootError := os.OpenRoot(going)
	if rootError != nil {
		return rootError
	}
	// Ignored: closing the folder loses nothing.
	defer root.Close()
	for _, name := range names {
		if deleteError := root.RemoveAll(name); deleteError != nil {
			return deleteError
		}
	}
	return nil
}

// attemptNames is what an attempt's folder holds, but Finder's notes.
func attemptNames(attempt string) ([]string, error) {
	entries, readError := os.ReadDir(attempt)
	names := []string{}
	for _, entry := range entries {
		if entry.Name() != folderNotes {
			names = append(names, entry.Name())
		}
	}
	return names, readError
}

// forgetBeneath has repository drop its registration of every checkout it was told is beneath folder, which must be
// gone: `git worktree remove` of a checkout that isn't there drops its registration alone.
func forgetBeneath(repository string, folder string) error {
	if _, statError := os.Lstat(folder); !errors.Is(statError, fs.ErrNotExist) {
		return errors.Join(fmt.Errorf("%s still stands, so git isn't asked to forget what is in it", folder), statError)
	}
	listing, listError := registeredGitOutput(repository, "", "--git-dir="+repository, "worktree", "list",
		"--porcelain")
	if listError != nil {
		return fmt.Errorf("listing the worktrees of %s: %w", repository, listError)
	}
	for _, listed := range listedWorktrees(listing) {
		if !strings.HasPrefix(listed, folder+string(filepath.Separator)) {
			continue
		}
		if output, removeError := registeredGitCombined(repository, "", "--git-dir="+repository, "worktree", "remove",
			listed); removeError != nil {
			return fmt.Errorf("having %s forget %s: %w\n%s", repository, listed, removeError, output)
		}
	}
	return nil
}

// checkoutsIn is every checkout that leaves with the worktree at path, itself first, then each copy of its own of a
// submodule. A submodule that is a link or an empty folder leaves with it and is no checkout.
func checkoutsIn(mainCheckout string, path string) ([]registeredCheckout, error) {
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		return nil, commonError
	}
	links, linksError := project.GitlinksOf(path)
	if linksError != nil {
		return nil, linksError
	}
	repositories, repositoriesError := submoduleRepositories(mainCheckout, path)
	if repositoriesError != nil {
		return nil, repositoriesError
	}
	checkouts := []registeredCheckout{{repository: common}}
	for _, link := range links {
		place := filepath.FromSlash(link.Path)
		if holdsFiles(filepath.Join(path, place)) {
			checkouts = append(checkouts, registeredCheckout{place: place, repository: repositories[link.Path]})
		}
	}
	return checkouts, nil
}

// finishRemovals finishes every removal beside the checkout of main whose steward was stopped, and says each: a
// worktree still whole goes back to its place, and one decided on is left for the sweep the verb starts as it ends
// (startSweep), so no caller waits for the files of a worktree it didn't name. An attempt another steward holds is
// that steward's, and passed by without a word. One that can't be read, or holds what no removal puts there, is left
// as it is and named, and nothing here fails the verb that asked.
func finishRemovals(mainCheckout string) {
	leaving := filepath.Join(filepath.Dir(mainCheckout), leavingFolderName)
	entries, readError := os.ReadDir(leaving)
	if errors.Is(readError, fs.ErrNotExist) || !filesLock {
		// Where files can't be locked nobody can tell a stopped removal from one at work.
		return
	}
	if readError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading the removals that were stopped: %v\n", readError)
		return
	}
	for _, entry := range entries {
		attempt := filepath.Join(leaving, entry.Name())
		if entry.Name() == folderNotes {
			continue
		}
		if !entry.IsDir() || !attemptPattern.MatchString(entry.Name()) {
			fmt.Fprintf(streams.Errors, "steward: %s is no removal of steward's, so it is left as it is\n", attempt)
			continue
		}
		said, finishError := finishRemoval(mainCheckout, attempt, deletionInBackground)
		if finishError != nil {
			said = fmt.Sprintf("%s, a removal that was stopped, is left as it is: %v", attempt, finishError)
		}
		if said != "" {
			fmt.Fprintf(streams.Errors, "steward: %s\n", said)
		}
	}
	// It goes once it is empty.
	// Ignored: it stays while anything is in it.
	_ = os.Remove(leaving)
}

// finishRemoval finishes the removal in attempt, and says what it did, nothing when another steward is at work on it or
// was until just now, or it held nothing. One decided on whose files are left for the background it leaves as it is.
func finishRemoval(mainCheckout string, attempt string, deletion fileDeletion) (string, error) {
	release, held, holdError := holdAttempt(attempt)
	if errors.Is(holdError, fs.ErrNotExist) || holdError == nil && !held {
		return "", nil
	}
	if holdError != nil {
		return "", holdError
	}
	defer release()
	names, readError := attemptNames(attempt)
	if errors.Is(readError, fs.ErrNotExist) {
		// The steward that held it was done with it between the opening of its folder and the lock.
		return "", nil
	}
	if readError != nil {
		return "", readError
	}
	if len(names) == 0 && !strings.HasSuffix(attempt, goingSuffix) {
		clearAttempt(attempt)
		return "", nil
	}
	if strings.HasSuffix(attempt, goingSuffix) && deletion == deletionInBackground {
		return leftForBackground(attempt)
	}
	if strings.HasSuffix(attempt, goingSuffix) {
		repositories, repositoriesError := everyRepository(mainCheckout)
		if repositoriesError != nil {
			return "", repositoriesError
		}
		if len(names) > 0 {
			fmt.Fprintf(streams.Errors, "steward: finishing the removal of %s\n", strings.Join(names, " and "))
			streams.Show(streams.Errors)
		}
		if finishError := (worktreeRemoval{}).finish(attempt, repositories); finishError != nil {
			return "", finishError
		}
		if len(names) == 0 {
			return "", nil
		}
		return fmt.Sprintf("finished the removal of %s", strings.Join(names, " and ")), nil
	}
	if len(names) != 1 || !strings.HasPrefix(names[0], worktreePrefix) {
		return "", fmt.Errorf("it holds %s, not one worktree", strings.Join(names, ", "))
	}
	moved := filepath.Join(attempt, names[0])
	if strings.HasSuffix(attempt, copySuffix) {
		return finishCopy(mainCheckout, attempt, moved, workingFolders, deletion)
	}
	checkouts, checkoutsError := checkoutsIn(mainCheckout, moved)
	if checkoutsError != nil {
		return "", checkoutsError
	}
	place := filepath.Join(filepath.Dir(mainCheckout), names[0])
	if backError := moveCheckouts(moved, place, checkouts, nil, nil); backError != nil {
		return "", fmt.Errorf("it holds a whole worktree, which can't be put back at %s: %w", place, backError)
	}
	clearAttempt(attempt)
	return fmt.Sprintf("put %s back, whole: its removal was stopped before anything of it was deleted", place), nil
}

// undecidedWait is how long a make or a move waits for its worktree to be back in its place or gone for good. The last
// look at one reads its every file and main's commits since it left, minutes on a busy disk.
const undecidedWait = 10 * time.Minute

// undecidedPoll is how often it looks again.
const undecidedPoll = 20 * time.Millisecond

// undecidedAttempts is each attempt the worktree whose place is path lies in, whole, with nothing decided on it yet. A
// submodule's own copy lies in one under its worktree's name while the worktree stands, so it is no such attempt.
func undecidedAttempts(path string) []string {
	leaving := filepath.Join(filepath.Dir(path), leavingFolderName)
	// Ignored: a folder that can't be read is named by finishRemovals.
	entries, _ := os.ReadDir(leaving)
	attempts := []string{}
	for _, entry := range entries {
		attempt := filepath.Join(leaving, entry.Name())
		if !attemptPattern.MatchString(entry.Name()) || strings.HasSuffix(attempt, goingSuffix) ||
			strings.HasSuffix(attempt, copySuffix) {
			continue
		}
		if _, statError := os.Lstat(filepath.Join(attempt, filepath.Base(path))); statError == nil {
			attempts = append(attempts, attempt)
		}
	}
	return attempts
}

// waitUntilDecided returns once the worktree whose place is path is back there or gone for good, when another steward
// has it out of its place for its last look: a make that went on would put a second worktree in the first one's place,
// and that one couldn't go back. It marks the worktree where it lies (markAskedFor), so a retirement puts it back. One
// whose steward ended meanwhile it puts back itself. After bound it stops waiting, with an error.
func waitUntilDecided(mainCheckout string, path string, bound time.Duration) error {
	if !filesLock {
		// Where files can't be locked nobody can tell a stopped removal from one at work.
		return nil
	}
	deadline := time.Now().Add(bound)
	for said := false; ; {
		if _, statError := os.Lstat(path); !errors.Is(statError, fs.ErrNotExist) {
			return nil
		}
		held := false
		for _, attempt := range undecidedAttempts(path) {
			finished, finishError := finishRemoval(mainCheckout, attempt, deletionInBackground)
			if finished != "" {
				fmt.Fprintf(streams.Errors, "steward: %s\n", finished)
			}
			// One that can't be finished is named by finishRemovals, and the make goes on beside it.
			held = held || finished == "" && finishError == nil
		}
		if !held {
			return nil
		}
		markAskedFor(path)
		if !said {
			said = true
			fmt.Fprintf(streams.Errors, "steward: %s is out of its place while another steward looks whether it may "+
				"go; waiting until it is back or gone\n", path)
			streams.Show(streams.Errors)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s has been out of its place for %s while another steward looks whether it may go, so "+
				"this goes no further; ask again once it is back or gone", path, bound)
		}
		time.Sleep(undecidedPoll)
	}
}

// leftForBackground says that what is in going, an attempt decided on that nobody holds, is deleted in the background:
// it waits its turn there while a sweep is at work, and was stopped when none is. It refuses one that holds what no
// removal puts there, which the sweep leaves too.
func leftForBackground(going string) (string, error) {
	names, namesError := goingNames(going)
	if namesError != nil || len(names) == 0 {
		return "", namesError
	}
	if sweepAtWork() {
		return fmt.Sprintf("%s waits to be deleted in the background", strings.Join(names, " and ")), nil
	}
	return fmt.Sprintf("the deletion of %s was stopped, and goes on in the background", strings.Join(names, " and ")),
		nil
}

// everyRepository is the git directory of the checkout of main's repository and of each submodule's its own .gitmodules
// names and that is there: where a worktree's checkouts are registered. One an older main named otherwise is dropped by
// the next prune of its repository (pruneSubmoduleRepositories).
func everyRepository(mainCheckout string) ([]string, error) {
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		return nil, commonError
	}
	named, namedError := submoduleRepositories(mainCheckout, mainCheckout)
	if namedError != nil {
		return nil, namedError
	}
	repositories := []string{common}
	for _, repository := range named {
		if _, statError := os.Stat(repository); statError == nil {
			repositories = append(repositories, repository)
		}
	}
	slices.Sort(repositories)
	return slices.Compact(repositories), nil
}

// takeOutCopy takes out the copy of its own at directory that worktree has of link's submodule, registered by
// repository, which is clean and at its pin, before the shared checkout is linked there. Only a make or a move does, so
// its files are deleted as theirs are (deletionOfAMake).
func takeOutCopy(repository string, worktree string, directory string, link project.Gitlink) error {
	removal := worktreeRemoval{path: directory, name: filepath.Base(worktree),
		leaving:   filepath.Join(filepath.Dir(worktree), leavingFolderName),
		checkouts: []registeredCheckout{{repository: repository}}, copied: true, deletion: deletionOfAMake(),
		look: func(moved string) error { return copyHoldsNothing(moved, link) }}
	gone, removalError := removal.run()
	if removalError != nil && gone {
		fmt.Fprintf(streams.Errors, "steward: %s is out of its worktree, and the rest of its removal stopped, which "+
			"the next steward worktree goes on with: %v\n", directory, removalError)
		return nil
	}
	return removalError
}

// copyHoldsNothing is why the copy of link's submodule at directory may hold something of somebody's: a change, a head
// that isn't its pin, a file git was told to pass by, or one it ignores that isn't a cache. It is nil when it holds
// nothing.
func copyHoldsNothing(directory string, link project.Gitlink) error {
	changes, statusError := gitOutput(directory, "--no-optional-locks", "status", "--porcelain")
	if statusError != nil {
		return statusError
	}
	if changes != "" {
		return fmt.Errorf("%s has changes or untracked files:\n%s", directory, changes)
	}
	head, headError := gitOutput(directory, "rev-parse", "HEAD")
	if headError != nil {
		return headError
	}
	if head != link.Pin {
		return fmt.Errorf("%s is at %s, not its pin %s", directory, shortCommit(head), shortCommit(link.Pin))
	}
	if passedByError := checkNothingPassedBy(directory); passedByError != nil {
		return passedByError
	}
	return checkIgnoredAreCaches(directory)
}

// finishCopy finishes taking out a submodule's own copy, whole at moved in attempt, when it holds nothing now either,
// by the pin its worktree names. Its worktree stands without it until its next move links the shared checkout there.
// standing reads where programs stand, and deletion is who deletes its files.
func finishCopy(mainCheckout string, attempt string, moved string, standing func() ([]workingFolder, error),
	deletion fileDeletion) (string, error) {
	registration, registrationError := worktreeGitDirectory(moved)
	if registrationError != nil {
		return "", registrationError
	}
	repository, resolveError := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(registration)))
	if resolveError != nil {
		return "", resolveError
	}
	worktree := filepath.Join(filepath.Dir(mainCheckout), filepath.Base(moved))
	links, linksError := project.GitlinksOf(worktree)
	repositories, repositoriesError := submoduleRepositories(mainCheckout, worktree)
	if readError := errors.Join(linksError, repositoriesError); readError != nil {
		return "", readError
	}
	for _, link := range links {
		if named := repositories[link.Path]; named == "" || !sameResolvedPath(named, repository) {
			continue
		}
		if repairError := holdingRegistrations(repository, func() error {
			return repairShared(repository, moved)
		}); repairError != nil {
			return "", repairError
		}
		resolved, resolveError := filepath.EvalSymlinks(moved)
		if resolveError != nil {
			return "", resolveError
		}
		// Asked before it is read, as lastLook asks.
		unasked := ""
		standingError := worktreeRemoval{path: moved, standing: standing}.nobodyIn(2, resolved)
		if errors.Is(standingError, errorPlacesHidden) {
			unasked = fmt.Sprintf(", without asking whether a program stands in it: %v", standingError)
		} else if standingError != nil {
			return "", fmt.Errorf("it is %s's own copy of %s: %w", worktree, link.Path, standingError)
		}
		if holdsError := copyHoldsNothing(moved, link); holdsError != nil {
			return "", fmt.Errorf("it is %s's own copy of %s, and it holds something: %w", worktree, link.Path,
				holdsError)
		}
		going := strings.TrimSuffix(attempt, copySuffix) + goingSuffix
		if renameError := os.Rename(attempt, going); renameError != nil {
			return "", renameError
		}
		if finishError := (worktreeRemoval{deletion: deletion}).finish(going,
			[]string{repository}); finishError != nil {
			return "", finishError
		}
		return fmt.Sprintf("finished taking out %s's own copy of %s%s", worktree, link.Path, unasked), nil
	}
	return "", fmt.Errorf("%s names no submodule it is a copy of", worktree)
}
