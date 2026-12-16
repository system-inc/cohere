package load

import (
	"io/fs"
	"time"
)

// entryInformation is a directory entry as the fs.FileInfo a build.Context's ReadDir returns: its name, whether it is a
// directory, and its type bits as its mode, which is all go/build reads of it (fs.FileInfoToDirEntry gives the type
// back from the mode). Its size and time are not read, and are zero.
type entryInformation struct {
	entry fs.DirEntry
}

func (entryInformation entryInformation) Name() string       { return entryInformation.entry.Name() }
func (entryInformation entryInformation) Size() int64        { return 0 }
func (entryInformation entryInformation) Mode() fs.FileMode  { return entryInformation.entry.Type() }
func (entryInformation entryInformation) ModTime() time.Time { return time.Time{} }
func (entryInformation entryInformation) IsDir() bool        { return entryInformation.entry.IsDir() }
func (entryInformation entryInformation) Sys() any           { return nil }
