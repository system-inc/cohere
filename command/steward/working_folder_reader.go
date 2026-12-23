package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// workingFolder is one running process of this account and the folder it works in, its symlinks resolved.
type workingFolder struct {
	pid    int
	name   string
	folder string
}

// workingFoldersWait is how long a process whose working folder the kernel won't tell is asked about again before the
// read fails: a setuid program of this account's, as ps is, can't be read and ends in moments.
const workingFoldersWait = 10 * time.Second

// workingFoldersPause is how long the reader waits before it asks again.
const workingFoldersPause = 50 * time.Millisecond

// workingFolderReader is how processes are placed: place is where one works, false when the kernel says it ended, gone
// is whether the process table says so too, and wait is how long one untold is asked about again.
type workingFolderReader struct {
	place func(process accountProcess) (goWorkProcess, bool)
	gone  func(process accountProcess) bool
	wait  time.Duration
}

// workingFolders is the working folder of every process of this account that ran when it was called and still does,
// each placed by the reader the sweep of build folders uses (placeProcess). Another account's processes aren't read:
// only root may ask where they work, and the machine always runs some.
func workingFolders() ([]workingFolder, error) {
	processes, listError := accountProcesses()
	if listError != nil {
		return nil, fmt.Errorf("reading this account's processes: %w", listError)
	}
	return workingFolderReader{place: placeProcess, gone: tableSaysEnded, wait: workingFoldersWait}.of(processes)
}

// of is the working folder of each of processes that hasn't ended. Each is asked for until it is told or the process
// has ended. One that still runs untold after the reader's wait is an error naming it, so nobody reads a folder as
// empty of processes when one couldn't be placed.
func (reader workingFolderReader) of(processes []accountProcess) ([]workingFolder, error) {
	folders := make([]workingFolder, 0, len(processes))
	deadline := time.Now().Add(reader.wait)
	for unasked := processes; ; {
		untold := []accountProcess{}
		unread := ""
		for _, process := range unasked {
			// One that ended by both words has no case below, and is left out.
			placed, running := reader.place(process)
			switch {
			case running && placed.placeUnread == "":
				folders = append(folders, workingFolder{pid: process.id, name: process.name,
					folder: placed.workingFolder})
			case running:
				untold = append(untold, process)
				unread = placed.placeUnread
			case !reader.gone(process):
				untold = append(untold, process)
				unread = "the kernel says it ended, and the process table that it runs"
			}
		}
		if len(untold) == 0 {
			return folders, nil
		}
		if !time.Now().Before(deadline) {
			last := untold[len(untold)-1]
			return nil, fmt.Errorf("where process %d (%s) works can't be read: %s", last.id, last.name, unread)
		}
		unasked = untold
		time.Sleep(workingFoldersPause)
	}
}

// worksIn names a process whose working folder is directory or beneath it, empty when there is none. The processes are
// read by read, workingFolders outside a test, and a read that fails is an error, never an empty answer. The case of
// letters is passed over, since macOS's file system does and a path may be spelled either way.
func worksIn(directory string, read func() ([]workingFolder, error)) (string, error) {
	resolved, resolveError := filepath.EvalSymlinks(directory)
	if resolveError != nil {
		return "", resolveError
	}
	folders, readError := read()
	if readError != nil {
		return "", readError
	}
	inside := strings.ToLower(resolved + string(filepath.Separator))
	for _, process := range folders {
		if strings.HasPrefix(strings.ToLower(process.folder)+string(filepath.Separator), inside) {
			return fmt.Sprintf("process %d (%s) works in it, at %s", process.pid, process.name, process.folder), nil
		}
	}
	return "", nil
}
