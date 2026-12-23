//go:build !darwin && !linux

package main

import (
	"os"
	"runtime"
)

// placeProcess reads no place here, so every folder a process might be in is left.
func placeProcess(process accountProcess) (goWorkProcess, bool) {
	return goWorkProcess{accountProcess: process, placeUnread: "no reader is written for " + runtime.GOOS}, true
}

// goWorkLookOf says nothing of a file here, so the sweep stops at the temporary folder itself.
func goWorkLookOf(os.FileInfo) (goWorkLook, bool) {
	return goWorkLook{}, false
}
