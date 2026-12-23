package main

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// placeProcess reads where process runs from and stands, the links exe and cwd of its /proc entry, and returns false
// once it has exited, reaped or not. The kernel refuses both for a program that isn't dumpable, which is then unread.
func placeProcess(process accountProcess) (goWorkProcess, bool) {
	placed := goWorkProcess{accountProcess: process}
	entry := filepath.Join("/proc", strconv.Itoa(process.id))
	executable, executableError := os.Readlink(filepath.Join(entry, "exe"))
	workingFolder, workingFolderError := os.Readlink(filepath.Join(entry, "cwd"))
	if processEnded(executableError) || processEnded(workingFolderError) {
		return goWorkProcess{}, false
	}
	placed.executable, placed.workingFolder = executable, workingFolder
	if executableError != nil {
		placed.placeUnread = executableError.Error()
	} else if workingFolderError != nil {
		placed.placeUnread = workingFolderError.Error()
	}
	return placed, true
}

// goWorkLookOf is what information, a look at a file, says of it, and false when it holds no file status. Linux's stat
// holds no birth time, so a folder goes there only once it is idle.
func goWorkLookOf(information os.FileInfo) (goWorkLook, bool) {
	status, held := information.Sys().(*syscall.Stat_t)
	if !held {
		return goWorkLook{}, false
	}
	look := goWorkLook{directory: information.IsDir(), device: status.Dev, inode: status.Ino,
		account: int(status.Uid), touched: information.ModTime()}
	if changed := time.Unix(status.Ctim.Unix()); changed.After(look.touched) {
		look.touched = changed
	}
	return look, true
}
