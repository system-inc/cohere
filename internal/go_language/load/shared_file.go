package load

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// sharedFile is the start of one file, read once: its first sharedFileHead bytes, whether they are the whole file,
// and the file's size and modification time as its head was read. A reader that wants more reads the rest from the
// disk itself, and only while the file is still the one its head came from (headReader).
type sharedFile struct {
	once     sync.Once
	head     []byte
	complete bool
	size     int64
	modified time.Time
	failure  error

	// rest is the file past its head, read once a reader of a test process's reads of the Go installation read on
	// (keptRest), which every reader after takes rather than open the file again, and kept set once it is: the
	// installation does not change while the tests run (ToolchainReads). Every other file's readers each read on from
	// the disk.
	restMutex sync.Mutex
	rest      []byte
	kept      bool
}

// headBuffers are the buffers readHead reads a head into. A file shorter than its head keeps a copy of what it read
// and hands the buffer back, so the next file's read takes it rather than making another; a file at least a head long
// keeps the buffer itself as its head, held by its sharedFile for the run, and never hands it back.
var headBuffers = sync.Pool{New: func() any { return new([sharedFileHead]byte) }}

// readHead reads the file's first sharedFileHead bytes, whether they are all of it, and its size and modification time
// from the file it read them from.
func (file *sharedFile) readHead(path string) error {
	opened, openError := os.Open(path)
	if openError != nil {
		return openError
	}
	defer opened.Close() // Ignored: the file was only read, so a failed close loses nothing.
	fileInformation, statError := opened.Stat()
	if statError != nil {
		return statError
	}
	file.size, file.modified = fileInformation.Size(), fileInformation.ModTime()
	buffer, pooled := headBuffers.Get().(*[sharedFileHead]byte)
	if !pooled {
		// Only readHead puts into headBuffers, and only what its New makes, so this is never met.
		buffer = new([sharedFileHead]byte)
	}
	read, readError := io.ReadFull(opened, buffer[:])
	switch {
	case errors.Is(readError, io.EOF) || errors.Is(readError, io.ErrUnexpectedEOF):
		// A copy of what was read, so a short file holds its own bytes and not a whole head's. The copy is the buffer's
		// last reader, so it goes back for the next file.
		file.head, file.complete = bytes.Clone(buffer[:read]), true
		headBuffers.Put(buffer)
	case readError != nil:
		// Nothing read is kept, so nothing holds the buffer.
		headBuffers.Put(buffer)
		return readError
	default:
		// The head is the buffer itself, which the sharedFile holds for every listing's reader (headReader) for the
		// rest of the run, so it is never handed back.
		file.head = buffer[:]
	}
	return nil
}

// openRest is the file at path opened on disk at the end of its head, only while it is the size and modification time
// its head was read at: a file saved between the two reads would otherwise splice two versions (headReader).
func (file *sharedFile) openRest(path string) (*os.File, error) {
	rest, openError := os.Open(path)
	if openError != nil {
		return nil, openError
	}
	offset := int64(len(file.head))
	fileInformation, statError := rest.Stat()
	if statError == nil && (fileInformation.Size() != file.size || !fileInformation.ModTime().Equal(file.modified)) {
		statError = fmt.Errorf("%s changed while the run read it: its first %d bytes were read when it was %d "+
			"bytes, modified %s, and it is now %d bytes, modified %s, so its rest is not the same file's",
			path, offset, file.size, file.modified.Format(time.RFC3339Nano), fileInformation.Size(),
			fileInformation.ModTime().Format(time.RFC3339Nano))
	}
	if statError != nil {
		// Ignored: the stat's failure, or the change it found, is the error the read reports.
		_ = rest.Close()
		return nil, statError
	}
	if _, seekError := rest.Seek(offset, io.SeekStart); seekError != nil {
		// Ignored: the seek's failure is the error the read reports.
		_ = rest.Close()
		return nil, seekError
	}
	return rest, nil
}

// keptRest is the file at path past its head, a file of a test process's reads of the Go installation, read from the
// disk by the first reader to read on and kept for every reader after, toolchain counting the read. Only a read that
// succeeded is kept, as the installation's reads keep only what succeeded (ToolchainReads), so the next reader reads
// on from the disk again.
func (file *sharedFile) keptRest(path string, toolchain *ToolchainReads) ([]byte, error) {
	file.restMutex.Lock()
	defer file.restMutex.Unlock()
	if file.kept {
		return file.rest, nil
	}
	toolchain.counted(RestRead, path)
	opened, openError := file.openRest(path)
	if openError != nil {
		return nil, openError
	}
	defer opened.Close() // Ignored: the file was only read, so a failed close loses nothing.
	rest, readError := io.ReadAll(opened)
	if readError != nil {
		return nil, readError
	}
	file.rest, file.kept = rest, true
	return rest, nil
}
