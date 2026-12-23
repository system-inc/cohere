package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// steward removes the work folders killed go commands leave behind (#7gxem33).
//
// A go command builds in a folder of its own, go-build and digits, in the temporary folder, and removes it as it ends.
// One that is killed or passes a deadline removes nothing: on 2026-12-22 Kirk's Mac held 80 of them, about 13.6 GB,
// and about 23 more appear in a busy hour. A `GOTMPDIR` of its own for each run would make them easy to find, but Go's
// testing.TempDir reads that variable and Go keys a test's cached result on every variable the test reads, so a new
// path each run would rerun nearly every test. So the sweep looks in the temporary folder itself.
//
// It runs in the background process that trims the Go cache (trimCache), before the trim, and takes no token. It
// deletes files, so every doubt leaves the folder standing. A folder goes only when it is this account's own, on the
// temporary folder's volume, and no running process of the account has its executable or its working folder inside it,
// since a killed go leaves its test binary running from there. And its maker must be gone, every running go having
// started after it was made, or, when a long-running go might be its maker or no birth time is kept, nothing in its
// top two levels may have been touched for goWorkIdle.
//
// The processes are read after each folder is looked at, never before: a go that starts between a read and a look
// would be missing from the read, and the folder it had just made would look like a dead one's.

// goWorkFolderVariable names the one folder whose go-build folders are swept, in place of the temporary folders, so a
// test's steward never sweeps the machine's (TestMain).
const goWorkFolderVariable = "COHERE_DEV_GO_WORK_FOLDER"

// goWorkName is a go command's work folder's name, as os.MkdirTemp writes it.
var goWorkName = regexp.MustCompile(`^go-build[0-9]+$`)

// goWorkIdle is how long nothing in a folder's top two levels was touched before it goes while a running go might be
// its maker, longer than any run of ours.
const goWorkIdle = 6 * time.Hour

// goWorkMakerSlack is how much later than a folder's birth a go may have started and still count as its maker, for a
// clock stepped between the two.
const goWorkMakerSlack = 2 * time.Second

// goWorkSweepLock and goWorkSweepLog are the sweep's lock and its log in the pool's directory.
const (
	goWorkSweepLock = "go-work-sweep.lock"
	goWorkSweepLog  = "go-work-sweep.log"
)

// Why a folder was left, as the sweep's line says it after a count.
const (
	goWorkNotOurs     = "not a folder of this account's on the temporary folder's volume"
	goWorkInUse       = "with a process running from it or standing in it"
	goWorkPlaceUnread = "that a process whose place couldn't be read may be in"
	goWorkMakerRuns   = "that a running go may have made"
	goWorkUnread      = "that couldn't be read"
	goWorkSwapped     = "that changed between the look and the removal"
	goWorkUnremoved   = "that couldn't be removed whole"
)

// goWorkLook is what one look at a file says of it: whether it is a directory and no link, the device and inode that
// tell it from another put in its place, its owner, when it was made, zero where no birth time is kept, and when it or
// its contents last changed.
type goWorkLook struct {
	directory bool
	device    uint64
	inode     uint64
	account   int
	born      time.Time
	touched   time.Time
}

// goWorkProcess is a running process of this account as the sweep reads it: its executable, empty when that file is
// gone from the disk, its working folder, and why either couldn't be read, empty when both were.
type goWorkProcess struct {
	accountProcess
	executable    string
	workingFolder string
	placeUnread   string
}

// goWorkLeft is a folder the sweep left: why, one of the reasons above, and the folder with what it met there.
type goWorkLeft struct {
	reason string
	detail string
}

// goWorkSweep is one sweep: the temporary folders it looks in, the account whose folders it may remove, whether it
// runs inside a Loom job, its clock and its reader of the running processes, then what it removed and left.
type goWorkSweep struct {
	temporary    []string
	account      int
	insideJob    bool
	now          func() time.Time
	processes    func() ([]goWorkProcess, error)
	removed      int
	removedBytes int64
	left         []goWorkLeft
}

// sweepGoWork is the background process's sweep, logged in the pool's directory.
func sweepGoWork(directory string) {
	temporary, temporaryError := goWorkTemporaryFolders()
	if temporaryError != nil {
		recordGoWorkSweep(directory, "not swept: "+temporaryError.Error())
		return
	}
	sweep := &goWorkSweep{temporary: temporary, account: os.Getuid(), insideJob: insideLoomJob(), now: time.Now,
		processes: readGoWorkProcesses}
	sweep.run(directory)
}

// goWorkTemporaryFolders is the folders go commands of this account make their work folders in, links resolved and
// each once: the temporary folder this process has and /tmp, which a go started with no `TMPDIR` uses. Or it is the
// one goWorkFolderVariable names.
func goWorkTemporaryFolders() ([]string, error) {
	named := []string{os.TempDir(), "/tmp"}
	if folder := os.Getenv(goWorkFolderVariable); folder != "" {
		named = []string{folder}
	}
	folders := []string{}
	for _, name := range named {
		resolved, resolveError := filepath.EvalSymlinks(name)
		if resolveError != nil {
			return nil, fmt.Errorf("resolving the temporary folder %s: %w", name, resolveError)
		}
		if !slices.Contains(folders, resolved) {
			folders = append(folders, resolved)
		}
	}
	return folders, nil
}

// insideLoomJob reports whether Loom's runner started this process's job, by any of the variables it sets in one.
func insideLoomJob() bool {
	for _, variable := range []string{integrateJobCommitVariable, integrateJobBoxVariable, integrateJobHistoryVariable,
		jobStartedVariable} {
		if os.Getenv(variable) != "" {
			return true
		}
	}
	return false
}

// readGoWorkProcesses is every running process of this account with its place, one that ended as it was read left out.
func readGoWorkProcesses() ([]goWorkProcess, error) {
	listed, listError := accountProcesses()
	if listError != nil {
		return nil, listError
	}
	processes := make([]goWorkProcess, 0, len(listed))
	for _, process := range listed {
		if placed, running := placeProcess(process); running {
			processes = append(processes, placed)
		}
	}
	return processes, nil
}

// run sweeps every temporary folder and logs what it did in the pool's directory. It does nothing while another sweep
// holds the lock, and only says why inside a quiet window (quiet.go) or a Loom job, whose runner owns its folders.
func (sweep *goWorkSweep) run(directory string) {
	lock, openError := os.OpenFile(filepath.Join(directory, goWorkSweepLock), os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		recordGoWorkSweep(directory, "not swept: opening the sweep's lock: "+openError.Error())
		return
	}
	// Ignored: the lock file is never written, and its lock goes with the descriptor.
	defer lock.Close()
	if taken, lockError := tryLockFile(lock); lockError != nil || !taken {
		return
	}
	defer unlockFile(lock)

	if sweep.insideJob {
		recordGoWorkSweep(directory, "not swept: this is a Loom job, whose runner owns its folders")
		return
	}
	if holds, quietLine := quietHolds(directory, sweep.now()); holds {
		recordGoWorkSweep(directory, "not swept: "+quietLine)
		return
	}
	stopped := ""
	for _, temporary := range sweep.temporary {
		if sweepError := sweep.sweepTemporary(temporary); sweepError != nil {
			stopped = "; stopped: " + sweepError.Error()
			break
		}
	}
	recordGoWorkSweep(directory, sweep.summary()+stopped)
}

// sweepTemporary looks at every go-build folder directly inside temporary, and returns an error when the sweep can't
// go on.
func (sweep *goWorkSweep) sweepTemporary(temporary string) error {
	// Everything is read and removed through this root, so a link swapped in can't carry a removal out of it.
	root, openError := os.OpenRoot(temporary)
	if openError != nil {
		return fmt.Errorf("opening the temporary folder: %w", openError)
	}
	// Ignored: the root is only read and removed through, so its close loses nothing.
	defer root.Close()
	holding, lookError := lookAtGoWork(root, ".")
	if lookError != nil {
		return fmt.Errorf("looking at the temporary folder: %w", lookError)
	}
	entries, listError := fs.ReadDir(root.FS(), ".")
	if listError != nil {
		return fmt.Errorf("listing the temporary folder %s: %w", temporary, listError)
	}
	for _, entry := range entries {
		if !goWorkName.MatchString(entry.Name()) {
			continue
		}
		if sweepError := sweep.sweepFolder(root, holding.device, entry.Name()); sweepError != nil {
			return sweepError
		}
	}
	return nil
}

// sweepFolder removes the folder name of root, whose volume is device, when it is dead, and otherwise keeps why it was
// left. It returns an error only when the running processes can't be read, which ends the sweep.
func (sweep *goWorkSweep) sweepFolder(root *os.Root, device uint64, name string) error {
	look, lookError := lookAtGoWork(root, name)
	if lookError != nil {
		sweep.leave(goWorkUnread, lookError.Error())
		return nil
	}
	if !look.directory || look.account != sweep.account || look.device != device {
		sweep.leave(goWorkNotOurs, name)
		return nil
	}
	processes, processesError := sweep.processes()
	if processesError != nil {
		return fmt.Errorf("the running processes couldn't be read: %w", processesError)
	}
	if user := goWorkUser(name, processes); user != "" {
		sweep.leave(goWorkInUse, name+", "+user)
		return nil
	}
	if unread := goWorkUnplaced(processes); unread != "" {
		sweep.leave(goWorkPlaceUnread, name+", "+unread)
		return nil
	}
	if maker := goWorkMaker(look.born, processes); maker != "" {
		touched, touchedError := goWorkTouched(root, name, look.touched)
		if touchedError != nil {
			sweep.leave(goWorkUnread, touchedError.Error())
			return nil
		}
		if sweep.now().Sub(touched) < goWorkIdle {
			sweep.leave(goWorkMakerRuns, name+", "+maker)
			return nil
		}
	}
	sweep.remove(root, name, look)
	return nil
}

// goWorkUser names a process whose executable or working folder is inside the folder name, empty when none is. Any
// path with an element of that name counts, so one the kernel writes through another name of the temporary folder does.
func goWorkUser(name string, processes []goWorkProcess) string {
	for _, process := range processes {
		for _, place := range []string{process.executable, process.workingFolder} {
			if slices.Contains(strings.Split(place, string(filepath.Separator)), name) {
				return fmt.Sprintf("process %d (%s)", process.id, process.name)
			}
		}
	}
	return ""
}

// goWorkUnplaced names a process whose executable or working folder couldn't be read, which may be inside any folder,
// empty when every one was read. A setuid program, ps or top, is one while it runs.
func goWorkUnplaced(processes []goWorkProcess) string {
	for _, process := range processes {
		if process.placeUnread != "" {
			return fmt.Sprintf("process %d (%s): %s", process.id, process.name, process.placeUnread)
		}
	}
	return ""
}

// goWorkMaker names a running go that may have made a folder born then, empty when every one started later. A start
// that couldn't be read is the zero time, before every birth, so its go counts, and a folder with no birth time may be
// any go's.
func goWorkMaker(born time.Time, processes []goWorkProcess) string {
	if born.IsZero() {
		return "its birth time not kept here"
	}
	for _, process := range processes {
		if process.name == "go" && !process.started.After(born.Add(goWorkMakerSlack)) {
			return fmt.Sprintf("process %d", process.id)
		}
	}
	return ""
}

// goWorkTouched is when anything in the top two levels of the folder name of root last changed, the folder itself,
// last changed at touched, included.
func goWorkTouched(root *os.Root, name string, touched time.Time) (time.Time, error) {
	latest := touched
	folders := []string{name}
	for range 2 {
		inside := []string{}
		for _, folder := range folders {
			entries, listError := fs.ReadDir(root.FS(), folder)
			if listError != nil {
				return time.Time{}, listError
			}
			for _, entry := range entries {
				entryPath := path.Join(folder, entry.Name())
				look, lookError := lookAtGoWork(root, entryPath)
				if lookError != nil {
					return time.Time{}, lookError
				}
				if look.touched.After(latest) {
					latest = look.touched
				}
				if look.directory {
					inside = append(inside, entryPath)
				}
			}
		}
		folders = inside
	}
	return latest, nil
}

// remove takes out the folder name of root, looked at as look, or keeps why it couldn't. The folder is opened and
// compared with the look, and its contents are removed through what was opened, so another folder put in its place
// after the comparison loses nothing: the last step removes only an empty folder.
func (sweep *goWorkSweep) remove(root *os.Root, name string, look goWorkLook) {
	folder, openError := root.OpenRoot(name)
	if openError != nil {
		sweep.leave(goWorkUnread, openError.Error())
		return
	}
	// Ignored: the folder is only read and removed through, so its close loses nothing.
	defer folder.Close()
	opened, lookError := lookAtGoWork(folder, ".")
	if lookError != nil {
		sweep.leave(goWorkUnread, name+": "+lookError.Error())
		return
	}
	if opened.device != look.device || opened.inode != look.inode {
		sweep.leave(goWorkSwapped, name)
		return
	}
	size, measureError := measureGoWork(folder, look.device)
	if measureError != nil {
		sweep.leave(goWorkUnread, name+": "+measureError.Error())
		return
	}
	entries, listError := fs.ReadDir(folder.FS(), ".")
	if listError != nil {
		sweep.leave(goWorkUnread, name+": "+listError.Error())
		return
	}
	for _, entry := range entries {
		if removeError := folder.RemoveAll(entry.Name()); removeError != nil {
			sweep.leave(goWorkUnremoved, name+": "+removeError.Error())
			return
		}
	}
	if removeError := root.Remove(name); removeError != nil {
		sweep.leave(goWorkUnremoved, removeError.Error())
		return
	}
	sweep.removed++
	sweep.removedBytes += size
}

// measureGoWork is the bytes of the files under folder, or an error when it holds another volume than device or can't
// be read whole.
func measureGoWork(folder *os.Root, device uint64) (int64, error) {
	var total int64
	walkError := fs.WalkDir(folder.FS(), ".", func(place string, entry fs.DirEntry, entryError error) error {
		if entryError != nil {
			return entryError
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		if look, read := goWorkLookOf(information); !read || look.device != device {
			return errors.New(place + " is on another volume")
		}
		if information.Mode().IsRegular() {
			total += information.Size()
		}
		return nil
	})
	return total, walkError
}

// lookAtGoWork looks at name in root, following no link.
func lookAtGoWork(root *os.Root, name string) (goWorkLook, error) {
	information, lookError := root.Lstat(name)
	if lookError != nil {
		return goWorkLook{}, lookError
	}
	look, read := goWorkLookOf(information)
	if !read {
		return goWorkLook{}, fmt.Errorf("the look at %s names no owner or volume", name)
	}
	return look, nil
}

// leave keeps a folder the sweep left, for its line.
func (sweep *goWorkSweep) leave(reason string, detail string) {
	sweep.left = append(sweep.left, goWorkLeft{reason: reason, detail: detail})
}

// summary is what the sweep did, as its line says it: the folders removed and their size, then how many were left, and
// for each reason how many and the first of them.
func (sweep *goWorkSweep) summary() string {
	said := fmt.Sprintf("removed %d, %s; left %d", sweep.removed, gigabytes(sweep.removedBytes), len(sweep.left))
	counts := map[string]int{}
	firsts := []goWorkLeft{}
	for _, left := range sweep.left {
		if counts[left.reason] == 0 {
			firsts = append(firsts, left)
		}
		counts[left.reason]++
	}
	separator := ": "
	for _, first := range firsts {
		said += fmt.Sprintf("%s%d %s (first %s)", separator, counts[first.reason], first.reason, first.detail)
		separator = ", "
	}
	return said
}

// recordGoWorkSweep appends a line to the sweep's log, whose last one steward status prints. Its failures go unsaid
// because there is no one to say them to: the process is started with its output nowhere (startCacheTrim).
func recordGoWorkSweep(directory string, what string) {
	log, openError := os.OpenFile(filepath.Join(directory, goWorkSweepLog), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		return
	}
	_, _ = fmt.Fprintln(log, time.Now().Format("2006-01-02 15:04:05")+" "+what) // Ignored: no one to tell, as above.
	_ = log.Close()                                                             // Ignored: no one to tell, as above.
}

// goWorkStatus is the sweep's line in steward status: the last line of its log.
func goWorkStatus(directory string) string {
	last := "never swept"
	contents, readError := os.ReadFile(filepath.Join(directory, goWorkSweepLog))
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		last = "the last sweep couldn't be read: " + readError.Error()
	}
	if lines := strings.TrimSpace(string(contents)); lines != "" {
		last = "last sweep " + lines[strings.LastIndex(lines, "\n")+1:]
	}
	return fmt.Sprintf("dead go-build folders: swept every %s at most; %s", cacheTrimInterval, last)
}
