package load

import (
	"bytes"
	"io"
)

// headReader reads a file's shared head, then, if the reader wants more and the head is not the whole file, the rest
// from the disk, opened only then, and only while the file is the size and modification time its head was read at: a
// file saved between the two reads would otherwise splice two versions, and go/build would parse a header that never
// existed, where each build once read its own file whole (#yyvstj6). A file of a test process's reads of the Go
// installation reads its rest from the disk once for the process, and every reader after from what that read kept
// (sharedFile.keptRest).
type headReader struct {
	// shared is the run's reads, which count the readers that read on past a head, and toolchain the test process's
	// reads of the Go installation when the head is theirs, which count the rest's read as a read of the disk and keep
	// it, nil otherwise.
	shared    *SharedReads
	toolchain *ToolchainReads

	// file is the head's read, which opens the rest on disk, or keeps it for the toolchain's.
	file *sharedFile
	path string
	head *bytes.Reader
	rest io.ReadCloser
}

func (reader *headReader) Read(buffer []byte) (int, error) {
	if reader.head.Len() > 0 {
		return reader.head.Read(buffer)
	}
	if reader.file.complete {
		return 0, io.EOF
	}
	if reader.rest == nil {
		reader.shared.pastHead.Add(1)
		if reader.toolchain != nil {
			kept, keptError := reader.file.keptRest(reader.path, reader.toolchain)
			if keptError != nil {
				return 0, keptError
			}
			reader.rest = io.NopCloser(bytes.NewReader(kept))
		} else {
			rest, openError := reader.file.openRest(reader.path)
			if openError != nil {
				return 0, openError
			}
			reader.rest = rest
		}
	}
	return reader.rest.Read(buffer)
}

func (reader *headReader) Close() error {
	if reader.rest == nil {
		return nil
	}
	return reader.rest.Close()
}
