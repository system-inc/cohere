package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// A make or a move of a worktree doesn't wait for the files of what left to be deleted (#fdzey9j). A worktree is tens
// of thousands of files, and deleting one takes minutes where making one takes seconds. A caller reads the path by
// `cd "$(steward worktree <name>)"`, which returns once steward ends, so the deletion is another process's.
//
// The verb takes what leaves up to the decision to delete it and has git forget it (worktreeRemoval). As it ends it
// starts one deleter, which deletes every attempt that is decided on and nobody holds, and looks again until none is
// left. `worktree remove` and `worktree archive` delete the one they were asked for before they return, since whoever
// asks wants the disk back, and leave what an earlier steward left to the deleter as well.
//
// One deleter works at a time, by a lock in the pool's directory. The steward that starts it takes the lock and hands
// it over with the open file, so at no moment is a deleter started and the lock free. One that finds the lock taken
// starts nothing. The deleter lets the lock go before its last look, so what a make left after the look before that is
// seen by the deleter, or its make finds the lock free. A deleter that is stopped loses nothing: what it was at still
// ends in goingSuffix, and the next make starts another.

// fileDeletion is who deletes the files of what leaves.
type fileDeletion string

const (
	// deletionBeforeReturning deletes them before the verb returns.
	deletionBeforeReturning fileDeletion = "BeforeReturning"
	// deletionInBackground leaves them for the deleter the verb starts as it ends (startDeleter).
	deletionInBackground fileDeletion = "InBackground"
)

// deletionOfAMake is who deletes what a make or a move takes out: the deleter, or the verb itself where files can't be
// locked, since there a deleter couldn't tell what another steward is at work on.
func deletionOfAMake() fileDeletion {
	if !filesLock {
		return deletionBeforeReturning
	}
	return deletionInBackground
}

// deleteLeavingVerb runs steward as the deleter. It is what startDeleter starts. Run by hand it waits for the deleter
// at work, then deletes what is left.
const deleteLeavingVerb = "delete-leaving"

// lockHandedFlag tells the deleter that the steward that started it holds the lock and handed it over as
// handedLockDescriptor.
const lockHandedFlag = "--lock-handed"

// handedLockDescriptor is the first descriptor after the three standard ones, where exec.Cmd.ExtraFiles puts its first
// file.
const handedLockDescriptor = 3

// deleterLock is the file in the pool's directory a deleter holds the lock of while it deletes.
const deleterLock = "worktree-deletion.lock"

// deleterLog is the file in the pool's directory a deleter writes what it deleted in, and what it couldn't.
const deleterLog = "worktree-deletion.log"

// deleterPoll is how often a deleter that waits for another tries the lock again.
const deleterPoll = 20 * time.Millisecond

// goingAttempts is each attempt in leaving that is decided on and that no steward holds, but those in passedBy.
func goingAttempts(leaving string, passedBy map[string]bool) ([]string, error) {
	entries, readError := os.ReadDir(leaving)
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading what is to be deleted: %w", readError)
	}
	attempts := []string{}
	for _, entry := range entries {
		attempt := filepath.Join(leaving, entry.Name())
		if !entry.IsDir() || !attemptPattern.MatchString(entry.Name()) ||
			!strings.HasSuffix(entry.Name(), goingSuffix) || passedBy[attempt] {
			continue
		}
		release, held, holdError := holdAttempt(attempt)
		if errors.Is(holdError, fs.ErrNotExist) || holdError == nil && !held {
			continue
		}
		if holdError == nil {
			release()
		}
		// One that can't be locked is listed too, so the deletion that tries it says why.
		attempts = append(attempts, attempt)
	}
	return attempts, nil
}

// deleterAtWork reports whether a deleter holds its lock now. It only looks (tryShareLockFile).
func deleterAtWork() bool {
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		return false
	}
	lock, openError := os.Open(filepath.Join(directory, deleterLock))
	if openError != nil {
		return false
	}
	// Ignored: the lock file is never written, and the shared lock goes with the descriptor.
	defer lock.Close()
	free, lockError := tryShareLockFile(lock)
	return lockError == nil && !free
}

// startDeleter starts the deleter when anything beside the checkout of main is left to delete and none is at work, and
// doesn't wait for it. It says where the deletion's log is. A deleter that can't be started fails nothing: what is left
// stays for the next make.
func startDeleter(mainCheckout string) {
	if !filesLock {
		return
	}
	attempts, attemptsError := goingAttempts(filepath.Join(filepath.Dir(mainCheckout), leavingFolderName), nil)
	if attemptsError == nil && len(attempts) == 0 {
		return
	}
	log := ""
	if attemptsError == nil {
		log, attemptsError = startedDeleter(mainCheckout)
	}
	if attemptsError != nil {
		fmt.Fprintf(streams.Errors, "steward: the files of what left aren't being deleted, and the next steward "+
			"worktree starts that again: %v\n", attemptsError)
		return
	}
	fmt.Fprintf(streams.Errors, "steward: the files of what left are deleted in the background; %s says how that "+
		"went\n", log)
}

// startedDeleter starts a deleter, holding the lock from before it starts, unless one is at work, and returns the path
// of the log it writes.
func startedDeleter(mainCheckout string) (string, error) {
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		return "", poolDirectoryError
	}
	log := filepath.Join(directory, deleterLog)
	lock, openError := os.OpenFile(filepath.Join(directory, deleterLock), os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		return "", openError
	}
	// Only closed, never unlocked: the deleter holds the same open file, and an unlock here would let go of its lock.
	// Ignored: the lock file is never written.
	defer lock.Close()
	taken, lockError := tryLockFile(lock)
	if lockError != nil {
		return "", fmt.Errorf("taking the deletion's lock: %w", lockError)
	}
	if !taken {
		return log, nil
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		return "", executableError
	}
	deleter := exec.Command(executable, deleteLeavingVerb, lockHandedFlag)
	deleter.Dir = mainCheckout
	deleter.Env = outsideAToken(os.Environ())
	deleter.ExtraFiles = []*os.File{lock}
	if startError := deleter.Start(); startError != nil {
		return "", startError
	}
	// Ignored: the deleter runs on its own whether or not this process lets go of its handle, as the cache's trim does.
	_ = deleter.Process.Release()
	return log, nil
}

// deleteLeaving is the deleter's whole run: it deletes each attempt beside the checkout of main that is decided on,
// waiting first for a deleter at work, and looks again until none is left. One another steward holds is that steward's.
// One that can't be deleted is left, and not tried again in this run, so it always ends. It exits 1 when it left one.
func deleteLeaving(arguments []string) int {
	handed := slices.Equal(arguments, []string{lockHandedFlag})
	if len(arguments) > 0 && !handed {
		fmt.Fprintf(streams.Errors, "steward: %s takes no arguments\n", deleteLeavingVerb)
		return 2
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", poolDirectoryError)
		return 1
	}
	// Before anything is started, so no program this one starts is handed the lock and holds it on.
	lock, lockError := openDeleterLock(directory, handed)
	if lockError != nil {
		recordDeletion(directory, "nothing deleted: "+lockError.Error())
		return 2
	}
	// Ignored: the lock file is never written, and its lock goes with the descriptor.
	defer lock.Close()
	// It runs beside a full pool and takes no token of it, so it takes one core at most and gives way to every run.
	runtime.GOMAXPROCS(1)
	level, nicenessError := niceness()
	if nicenessError == nil {
		nicenessError = lowerPriority(level)
	}
	if nicenessError != nil {
		recordDeletion(directory, "nothing deleted: lowering the deletion's priority: "+nicenessError.Error())
		return 2
	}
	mainCheckout, mainError := checkoutOfMain("")
	if mainError != nil {
		recordDeletion(directory, "nothing deleted: "+mainError.Error())
		return 1
	}
	leaving := filepath.Join(filepath.Dir(mainCheckout), leavingFolderName)
	left := map[string]bool{}
	for {
		if waitError := waitForLock(lock); waitError != nil {
			recordDeletion(directory, "nothing more deleted: taking the deletion's lock: "+waitError.Error())
			return 1
		}
		attempts, attemptsError := goingAttempts(leaving, left)
		for _, attempt := range attempts {
			started := time.Now()
			said, deleteError := finishRemoval(mainCheckout, attempt, deletionBeforeReturning)
			if deleteError != nil {
				left[attempt] = true
				recordDeletion(directory, fmt.Sprintf("left %s, to be tried again once a worktree is next "+
					"made or moved: %v", attempt, deleteError))
			} else if said != "" {
				recordDeletion(directory, fmt.Sprintf("%s, in %s", said, time.Since(started).Round(time.Millisecond)))
			}
		}
		unlockFile(lock)
		// Looked at with the lock let go: a make that found it taken left its attempts before this look.
		if attemptsError == nil {
			attempts, attemptsError = goingAttempts(leaving, left)
		}
		if attemptsError != nil {
			recordDeletion(directory, "nothing more deleted: "+attemptsError.Error())
			return 1
		}
		if len(attempts) == 0 {
			break
		}
	}
	if len(left) > 0 {
		return 1
	}
	return 0
}

// openDeleterLock opens the deletion's lock file in the pool's directory, or, when handed, takes the one the steward
// that started this process holds, refusing a descriptor that is any other file.
func openDeleterLock(directory string, handed bool) (*os.File, error) {
	place := filepath.Join(directory, deleterLock)
	if !handed {
		return os.OpenFile(place, os.O_CREATE|os.O_RDWR, 0o644)
	}
	lock := handedFile(handedLockDescriptor, place)
	if lock == nil {
		return nil, fmt.Errorf("%s was said, and no file was handed over", lockHandedFlag)
	}
	given, givenError := lock.Stat()
	standing, standingError := os.Stat(place)
	if statError := errors.Join(givenError, standingError); statError != nil {
		return nil, fmt.Errorf("%s was said, and the file handed over can't be told: %w", lockHandedFlag, statError)
	}
	if !os.SameFile(given, standing) {
		return nil, fmt.Errorf("%s was said, and the file handed over isn't %s", lockHandedFlag, place)
	}
	return lock, nil
}

// waitForLock takes the lock on file, waiting for as long as another holds it. A lock handed over is this process's
// already, and taking it again succeeds at once.
func waitForLock(file *os.File) error {
	for {
		taken, lockError := tryLockFile(file)
		if lockError != nil || taken {
			return lockError
		}
		time.Sleep(deleterPoll)
	}
}

// recordDeletion appends what a deleter did to its log, and says it, which only somebody who ran the verb by hand
// reads: the deleter a make starts has its output nowhere.
func recordDeletion(directory string, what string) {
	fmt.Fprintf(streams.Errors, "steward: %s\n", what)
	log, openError := os.OpenFile(filepath.Join(directory, deleterLog), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		// No one to tell but whoever reads the line above.
		return
	}
	// Ignored: as above.
	_, _ = fmt.Fprintf(log, "%s %s\n", time.Now().Format(time.DateTime), what)
	// Ignored: as above.
	_ = log.Close()
}
