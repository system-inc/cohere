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

// A make of a worktree waits for no other worktree (#fdzey9j). Judging whether one has landed reads its every file and
// main's commits since it left, and deleting one deletes tens of thousands of files: minutes each, where making one
// takes seconds. A caller reads the path by `cd "$(steward worktree <name>)"`, which returns once steward ends, so both
// are another process's: the sweep's.
//
// A make starts one sweep as it ends, when a worktree stands that could be judged (couldBeJudged) or anything is left
// to delete. The sweep retires up to worktreeRetiredAtMost landed idle worktrees (retireLandedWorktrees), then deletes
// every attempt that is decided on and nobody holds, and looks again until none is left. A make at the machine's
// ceiling retires them itself first, since it can't go on until one has left (checkWorktreeCeiling).
//
// A move, `worktree remove` and `worktree archive` retire nothing, and neither does a sweep they start: it only deletes
// what is left. The move leaves what it takes out to the sweep. The other two delete the one they were asked for before
// they return, since whoever asks wants the disk back, and leave what an earlier steward left to the sweep as well.
//
// One sweep works at a time, by a lock in the pool's directory. The steward that starts it takes the lock and hands it
// over with the open file, so at no moment is a sweep started and the lock free. One that finds the lock taken starts
// nothing. The sweep lets the lock go before its last look at what is left to delete, so what a make left after the
// look before that is seen by the sweep, or its make finds the lock free. A make that finds it taken retires nothing by
// that, and the next make starts a sweep that does. A sweep that is stopped loses nothing: what it had out of its place
// is put back or finished by the next steward worktree (worktreeRemoval).

// fileDeletion is who deletes the files of what leaves.
type fileDeletion string

const (
	// deletionBeforeReturning deletes them before the verb returns.
	deletionBeforeReturning fileDeletion = "BeforeReturning"
	// deletionInBackground leaves them for the sweep the verb starts as it ends (startSweep).
	deletionInBackground fileDeletion = "InBackground"
)

// deletionOfAMake is who deletes what a make or a move takes out, and what a sweep retires: the sweep, once it has
// retired what it will, or the verb itself where files can't be locked, since there a sweep couldn't tell what another
// steward is at work on.
func deletionOfAMake() fileDeletion {
	if !filesLock {
		return deletionBeforeReturning
	}
	return deletionInBackground
}

// sweepWorktreesVerb runs steward as the sweep. It is what startSweep starts. Run by hand it waits for the sweep at
// work, then deletes what is left, and retires worktrees first only with retireLandedFlag.
const sweepWorktreesVerb = "sweep-worktrees"

// lockHandedFlag tells the sweep that the steward that started it holds the lock and handed it over as
// handedLockDescriptor.
const lockHandedFlag = "--lock-handed"

// retireLandedFlag tells the sweep to retire landed idle worktrees before it deletes what is left. A make alone says
// it.
const retireLandedFlag = "--retire-landed"

// handedLockDescriptor is the first descriptor after the three standard ones, where exec.Cmd.ExtraFiles puts its first
// file.
const handedLockDescriptor = 3

// sweepLock is the file in the pool's directory a sweep holds the lock of while it works.
const sweepLock = "worktree-sweep.lock"

// sweepLog is the file in the pool's directory that is a started sweep's standard output and standard error. So it
// holds all a sweep says, what the functions it calls say on their way, and a panic's report, each once.
const sweepLog = "worktree-sweep.log"

// sweepPoll is how often a sweep that waits for another tries the lock again.
const sweepPoll = 20 * time.Millisecond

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

// sweepAtWork reports whether a sweep holds its lock now. It only looks (tryShareLockFile).
func sweepAtWork() bool {
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		return false
	}
	lock, openError := os.Open(filepath.Join(directory, sweepLock))
	if openError != nil {
		return false
	}
	// Ignored: the lock file is never written, and the shared lock goes with the descriptor.
	defer lock.Close()
	free, lockError := tryShareLockFile(lock)
	return lockError == nil && !free
}

// startSweep starts the sweep when it has anything to do beside the checkout of main and none is at work, and doesn't
// wait for it. It has when anything is left to delete, and with making, for a make, when a worktree stands that could
// be judged. It says where the sweep's log is. A sweep that can't be started fails nothing: what is left stays for the
// next make.
func startSweep(mainCheckout string, making bool) {
	if !filesLock {
		return
	}
	attempts, lookError := goingAttempts(filepath.Join(filepath.Dir(mainCheckout), leavingFolderName), nil)
	retiring := false
	if making && lookError == nil {
		var standing []standingWorktree
		standing, lookError = standingWorktrees(mainCheckout)
		retiring = slices.ContainsFunc(standing, couldBeJudged)
	}
	if lookError == nil && len(attempts) == 0 && !retiring {
		return
	}
	log, started := "", false
	if lookError == nil {
		log, started, lookError = startedSweep(mainCheckout, retiring)
	}
	switch {
	case lookError != nil:
		fmt.Fprintf(streams.Errors, "steward: no worktree is retired in the background, nor the files of what left "+
			"deleted, and the next steward worktree starts that again: %v\n", lookError)
	case started && retiring:
		fmt.Fprintf(streams.Errors, "steward: up to %d landed idle worktrees are retired, and the files of what left "+
			"deleted, in the background; %s says how that went\n", worktreeRetiredAtMost, log)
	case len(attempts) > 0:
		fmt.Fprintf(streams.Errors, "steward: the files of what left are deleted in the background; %s says how that "+
			"went\n", log)
	}
}

// startedSweep starts a sweep, holding the lock from before it starts, unless one is at work. It returns the path of
// the log and whether it started one.
func startedSweep(mainCheckout string, retiring bool) (string, bool, error) {
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		return "", false, poolDirectoryError
	}
	place := filepath.Join(directory, sweepLog)
	lock, openError := os.OpenFile(filepath.Join(directory, sweepLock), os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		return "", false, openError
	}
	// Only closed, never unlocked: the sweep holds the same open file, and an unlock here would let go of its lock.
	// Ignored: the lock file is never written.
	defer lock.Close()
	taken, lockError := tryLockFile(lock)
	if lockError != nil {
		return "", false, fmt.Errorf("taking the sweep's lock: %w", lockError)
	}
	if !taken {
		return place, false, nil
	}
	log, logError := os.OpenFile(place, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if logError != nil {
		return "", false, logError
	}
	// Ignored: nothing is written to it here, and the sweep holds it open for itself.
	defer log.Close()
	executable, executableError := os.Executable()
	if executableError != nil {
		return "", false, executableError
	}
	sweep := exec.Command(executable, sweepWorktreesVerb, lockHandedFlag)
	if retiring {
		sweep.Args = append(sweep.Args, retireLandedFlag)
	}
	sweep.Dir = mainCheckout
	sweep.Env = outsideAToken(os.Environ())
	sweep.Stdout, sweep.Stderr = log, log
	sweep.ExtraFiles = []*os.File{lock}
	if startError := sweep.Start(); startError != nil {
		return "", false, startError
	}
	// Ignored: the sweep runs on its own whether or not this process lets go of its handle, as the cache's trim does.
	_ = sweep.Process.Release()
	return place, true, nil
}

// sweepWorktrees is the sweep's whole run, waiting first for a sweep at work. Told to retire, it retires landed idle
// worktrees (retireInBackground). Then it deletes each attempt beside the checkout of main that is decided on, and
// looks again until none is left. One another steward holds is that steward's. One that can't be deleted is left, and
// not tried again in this run, so it always ends. It exits 1 when it left one, or couldn't look for what to retire.
func sweepWorktrees(arguments []string) int {
	handed, retiring := slices.Contains(arguments, lockHandedFlag), slices.Contains(arguments, retireLandedFlag)
	for _, argument := range arguments {
		if argument != lockHandedFlag && argument != retireLandedFlag {
			fmt.Fprintf(streams.Errors, "steward: %s takes %s alone, not %q\n", sweepWorktreesVerb, retireLandedFlag,
				argument)
			return 2
		}
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		sweepSays("nothing swept: " + poolDirectoryError.Error())
		return 1
	}
	// Before anything is started, so no program this one starts is handed the lock and holds it on.
	lock, lockError := openSweepLock(directory, handed)
	if lockError != nil {
		sweepSays("nothing swept: " + lockError.Error())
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
		sweepSays("nothing swept: lowering the sweep's priority: " + nicenessError.Error())
		return 2
	}
	mainCheckout, mainError := checkoutOfMain("")
	if mainError != nil {
		sweepSays("nothing swept: " + mainError.Error())
		return 1
	}
	if waitError := waitForLock(lock); waitError != nil {
		sweepSays("nothing swept: taking the sweep's lock: " + waitError.Error())
		return 1
	}
	code := 0
	if retiring {
		if retireError := retireInBackground(mainCheckout); retireError != nil {
			sweepSays("no worktree retired: " + retireError.Error())
			code = 1
		}
	}
	leaving := filepath.Join(filepath.Dir(mainCheckout), leavingFolderName)
	left := map[string]bool{}
	for {
		// Held still from above the first time round, when taking it again succeeds at once.
		if waitError := waitForLock(lock); waitError != nil {
			sweepSays("nothing more deleted: taking the sweep's lock: " + waitError.Error())
			return 1
		}
		attempts, attemptsError := goingAttempts(leaving, left)
		for _, attempt := range attempts {
			started := time.Now()
			said, deleteError := finishRemoval(mainCheckout, attempt, deletionBeforeReturning)
			if deleteError != nil {
				left[attempt] = true
				code = 1
				sweepSays(fmt.Sprintf("left %s, to be tried again once a worktree is next made or moved: %v", attempt,
					deleteError))
			} else if said != "" {
				sweepSays(fmt.Sprintf("%s, in %s", said, time.Since(started).Round(time.Millisecond)))
			}
		}
		unlockFile(lock)
		// Looked at with the lock let go: a make that found it taken left its attempts before this look.
		if attemptsError == nil {
			attempts, attemptsError = goingAttempts(leaving, left)
		}
		if attemptsError != nil {
			sweepSays("nothing more deleted: " + attemptsError.Error())
			return 1
		}
		if len(attempts) == 0 {
			return code
		}
	}
}

// retireInBackground retires landed idle worktrees as a make at the ceiling does, saying of each it judged and left
// why. origin/main is the commit the make that started the sweep fetched, or a later one, and nothing is fetched here.
func retireInBackground(mainCheckout string) error {
	base, baseError := gitOutput(mainCheckout, "rev-parse", "--verify", originMain+"^{commit}")
	if baseError != nil {
		return fmt.Errorf("reading origin/main: %w", baseError)
	}
	standing, standingError := standingWorktrees(mainCheckout)
	if standingError != nil {
		return standingError
	}
	sweepSays(fmt.Sprintf("looking through %s for up to %d to retire, by origin/main at %s", counted(len(standing),
		"worktree", "worktrees"), worktreeRetiredAtMost, shortCommit(base)))
	_, passedBy := retireLandedWorktrees(mainCheckout, base, standing, true)
	sweepSays(fmt.Sprintf("%s passed by without being judged: touched within %s, kept, found to hold commits "+
		"origin/main doesn't, or past the %d a sweep retires", counted(passedBy, "worktree was", "worktrees were"),
		worktreeIdleAfter, worktreeRetiredAtMost))
	return nil
}

// openSweepLock opens the sweep's lock file in the pool's directory, or, when handed, takes the one the steward that
// started this process holds, refusing a descriptor that is any other file.
func openSweepLock(directory string, handed bool) (*os.File, error) {
	place := filepath.Join(directory, sweepLock)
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
		time.Sleep(sweepPoll)
	}
}

// sweepSays says what a sweep did, with when, at once: its standard error is the log for one a make started, and in
// front of whoever ran it by hand.
func sweepSays(what string) {
	fmt.Fprintf(streams.Errors, "steward: %s %s\n", time.Now().Format(time.DateTime), what)
	streams.Show(streams.Errors)
}
