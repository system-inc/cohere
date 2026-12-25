package program

import (
	"errors"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// BatchFiles is what the disk said, read once, for every program one batch builds (Options.Batch).
//
// A batch of stdin records builds a program per record from one project, each reading, statting and listing the same
// thousands of files again: 32% of a record's build in the profile on #g6fdvd4 is those system calls. BatchFiles
// answers each question of its base the first time any program asks and from memory after, so the second record's
// build reads nothing the first read.
//
// It is a snapshot, not a view: the disk is assumed unchanged for the batch's life, and a file changed after its first
// read is still answered as it was. A run that built one program per record from a fresh process would see the change;
// a batch does not, and its callers say so. It is read-only, so a build that tried to write through it fails where a
// stale snapshot would otherwise hide it.
//
// The record's own overlay is not here. It sits above this layer, per build, so one record's buffer is never another's
// file. Safe for concurrent use: one base call per question however many programs ask at once.
type BatchFiles struct {
	base vfs.FS
	// marks is the byte order mark each file was read with, for every program of the batch.
	marks *byteOrderMarks

	reads     batchMemo[tspath.RootedFilePath, *batchRead]
	files     batchMemo[tspath.RootedFilePath, bool]
	directory batchMemo[tspath.RootedDirectoryPath, bool]
	entries   batchMemo[tspath.RootedDirectoryPath, vfs.Entries]
	stats     batchMemo[tspath.RootedPath, vfs.FileInfo]
	real      batchMemo[tspath.RootedPath, tspath.RootedPath]
}

// NewBatchFiles answers from base, which is the real disk for a batch and a MemoryFileSystem for a test.
func NewBatchFiles(base vfs.FS) *BatchFiles {
	marks := &byteOrderMarks{}
	return &BatchFiles{base: &byteOrderMarkFileSystem{FS: base, marks: marks}, marks: marks}
}

var errorBatchFilesReadOnly = errors.New("program: a batch's files are a read-only snapshot and take no write")

// read is the file as the base reads it, asked once.
func (batch *BatchFiles) read(path tspath.RootedFilePath) *batchRead {
	return batch.reads.get(path, func() *batchRead {
		text, ok := batch.base.ReadFile(path)
		return &batchRead{text: text, ok: ok}
	})
}

// Length is how many distinct paths have been asked of the base, by any question.
func (batch *BatchFiles) Length() int {
	return batch.reads.length() + batch.files.length() + batch.directory.length() + batch.entries.length() +
		batch.stats.length() + batch.real.length()
}

func (batch *BatchFiles) CaseSensitivity() tspath.CaseSensitivity {
	return batch.base.CaseSensitivity()
}

func (batch *BatchFiles) FileExists(path tspath.RootedFilePath) bool {
	return batch.files.get(path, func() bool { return batch.base.FileExists(path) })
}

func (batch *BatchFiles) ReadFile(path tspath.RootedFilePath) (string, bool) {
	read := batch.read(path)
	return read.text, read.ok
}

func (batch *BatchFiles) DirectoryExists(path tspath.RootedDirectoryPath) bool {
	return batch.directory.get(path, func() bool { return batch.base.DirectoryExists(path) })
}

// GetAccessibleEntries hands every program the one value the base returned. Its consumers read it, as the build's own
// memoizing layer already hands one value to every caller in a build and discovery's listings do to every build of a
// run.
func (batch *BatchFiles) GetAccessibleEntries(path tspath.RootedDirectoryPath) vfs.Entries {
	return batch.entries.get(path, func() vfs.Entries { return batch.base.GetAccessibleEntries(path) })
}

func (batch *BatchFiles) Stat(path tspath.RootedPath) vfs.FileInfo {
	return batch.stats.get(path, func() vfs.FileInfo { return batch.base.Stat(path) })
}

func (batch *BatchFiles) Realpath(path tspath.RootedPath) tspath.RootedPath {
	return batch.real.get(path, func() tspath.RootedPath { return batch.base.Realpath(path) })
}

func (batch *BatchFiles) WriteFile(tspath.RootedFilePath, string) error {
	return errorBatchFilesReadOnly
}

func (batch *BatchFiles) AppendFile(tspath.RootedFilePath, string) error {
	return errorBatchFilesReadOnly
}

func (batch *BatchFiles) Remove(tspath.RootedPath) error {
	return errorBatchFilesReadOnly
}

func (batch *BatchFiles) Chtimes(tspath.RootedPath, time.Time, time.Time) error {
	return errorBatchFilesReadOnly
}

var _ vfs.FS = (*BatchFiles)(nil)
