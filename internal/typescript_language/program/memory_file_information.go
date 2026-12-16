package program

import (
	"io/fs"
	"time"
)

// memoryFileInformation is a MemoryFS entry's fs.FileInfo. Every modification time is the zero time: the bytes
// never change while a MemoryFS lives.
type memoryFileInformation struct {
	name      string
	size      int64
	directory bool
}

func (memoryFileInformation memoryFileInformation) Name() string { return memoryFileInformation.name }

func (memoryFileInformation memoryFileInformation) Size() int64 { return memoryFileInformation.size }

func (memoryFileInformation memoryFileInformation) ModTime() time.Time { return time.Time{} }

func (memoryFileInformation memoryFileInformation) IsDir() bool {
	return memoryFileInformation.directory
}

func (memoryFileInformation memoryFileInformation) Sys() any { return nil }

func (memoryFileInformation memoryFileInformation) Mode() fs.FileMode {
	if memoryFileInformation.directory {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
