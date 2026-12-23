package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// macOS says where a process runs from and stands through proc_info, the system call beneath libproc's proc_pidinfo
// and proc_pidpath: no sysctl gives a working folder, and kern.procargs2's executable is the path as it was typed,
// relative or through a link. These are its numbers, from the kernel's sys/syscall.h and sys/proc_info.h.
const (
	// processInformationNumber is `SYS_proc_info`. x/sys marks its own name for it deprecated in favor of libSystem's
	// wrappers, and wraps neither proc_pidinfo nor proc_pidpath.
	processInformationNumber = 336
	// processInformationCall is `PROC_INFO_CALL_PIDINFO`, a question about one process.
	processInformationCall = 2
	// processFoldersFlavor is `PROC_PIDVNODEPATHINFO`, which fills a proc_vnodepathinfo, processFoldersBytes long: the
	// working folder's vnode_info_path, then the root folder's.
	processFoldersFlavor = 9
	processFoldersBytes  = 2352
	// workingFolderPathStart and workingFolderPathEnd bound the working folder's path in it, ended by a zero byte.
	workingFolderPathStart = 152
	workingFolderPathEnd   = processFoldersBytes / 2
	// processExecutableFlavor is `PROC_PIDPATHINFO`, which fills the executable's path, at most
	// `PROC_PIDPATHINFO_MAXSIZE` bytes, ended by a zero byte.
	processExecutableFlavor = 11
	processExecutableBytes  = 4096
)

// processInformation asks the kernel for flavor of process id, filling into, and returns how many bytes it says it
// wrote.
func processInformation(id int, flavor int, into []byte) (int, error) {
	// Unsafe: the conversion sits in Syscall6's own argument list, the form that keeps into alive and in place until
	// the call returns, and the kernel writes at most the length handed beside it.
	written, _, callError := unix.Syscall6(processInformationNumber, processInformationCall, uintptr(id),
		uintptr(flavor), 0, uintptr(unsafe.Pointer(&into[0])), uintptr(len(into)))
	if callError != 0 {
		return 0, callError
	}
	return int(written), nil
}

// placeProcess reads where process runs from and stands, and returns false once it has exited, reaped or not. The
// kernel refuses the working folder of a setuid program, which is then unread.
func placeProcess(process accountProcess) (goWorkProcess, bool) {
	placed := goWorkProcess{accountProcess: process}
	executable := make([]byte, processExecutableBytes)
	_, executableError := processInformation(process.id, processExecutableFlavor, executable)
	folders := make([]byte, processFoldersBytes)
	written, foldersError := processInformation(process.id, processFoldersFlavor, folders)
	if errors.Is(executableError, unix.ESRCH) || errors.Is(foldersError, unix.ESRCH) {
		return goWorkProcess{}, false
	}
	placed.executable = unix.ByteSliceToString(executable)
	placed.workingFolder = unix.ByteSliceToString(folders[workingFolderPathStart:workingFolderPathEnd])
	switch {
	// An executable removed from the disk, as an upgraded program's is, reads as `ENOENT`, and is in no folder.
	case executableError != nil && !errors.Is(executableError, unix.ENOENT):
		placed.placeUnread = "reading its executable: " + executableError.Error()
	case executableError == nil && placed.executable == "":
		placed.placeUnread = "the kernel named no executable"
	case foldersError != nil:
		placed.placeUnread = "reading its working folder: " + foldersError.Error()
	case written != processFoldersBytes || placed.workingFolder == "":
		placed.placeUnread = fmt.Sprintf("the kernel named no working folder in %d bytes", written)
	}
	return placed, true
}

// goWorkLookOf is what information, a look at a file, says of it, and false when it holds no file status. A volume that
// keeps no birth time answers one at or before 1970, which is read as none.
func goWorkLookOf(information os.FileInfo) (goWorkLook, bool) {
	status, held := information.Sys().(*syscall.Stat_t)
	if !held {
		return goWorkLook{}, false
	}
	look := goWorkLook{directory: information.IsDir(), device: uint64(uint32(status.Dev)), inode: status.Ino,
		account: int(status.Uid), touched: information.ModTime()}
	if changed := time.Unix(status.Ctimespec.Unix()); changed.After(look.touched) {
		look.touched = changed
	}
	if status.Birthtimespec.Sec > 0 {
		look.born = time.Unix(status.Birthtimespec.Unix())
	}
	return look, true
}
