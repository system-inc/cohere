package build

import (
	"bytes"
	"sync"
	"sync/atomic"
)

// Headers is the reads of Go files' headers every listing of one run shares: readGoInfo's whole result for each file,
// by path, read by the first build to read the file and taken by every build after it finished. A file on disk the
// run does not hold is keyed by its path alone, as the run's shared reads hold its head (load's SharedReads): nothing
// writes such a file in a run. A file the run holds is read again whenever its held bytes are not the ones read, since
// the long-line wrap rewrites held files between the host's load and the extra builds'. The run never writes held
// bytes in place: a write holds new bytes for the file (load's Held), so bytes equal to the ones read are the bytes
// read.
type Headers struct {
	// parsed counts the headers read, which a test reads: one a file however many builds read it, unless its held
	// bytes moved or two builds began reading it at once.
	parsed atomic.Int64

	// reading, when set, is called by a build about to read a file itself, which a test drives two reads of one file
	// at once with, never by timing, and which a test process's reads of the Go installation count its reads of the
	// disk by (NewToolchainHeaders).
	reading func(name string)

	// toolchain, when set, is a test process's reads of the real Go installation's headers, and covers whether a path
	// is in that installation: a file there the run does not hold is read through toolchain, once for every run of the
	// process (load's ToolchainReads), and every other through this run's own. Nil in every real run.
	toolchain *Headers
	covers    func(path string) bool

	// forgetsFailures is set on a test process's reads of the Go installation alone, which keep only the reads that
	// succeeded: a read that failed, as with too many files open at once, is read again when next asked, so a
	// passing error lasts one read rather than the process. A run's own reads keep a failure for the run.
	forgetsFailures bool

	mutex sync.Mutex
	files map[string]*sharedHeader
}

// sharedHeader is one file's header: whether it is read from held bytes and which, and the first read of it to finish,
// nil until one has.
type sharedHeader struct {
	held   bool
	source []byte
	read   atomic.Pointer[sharedRead]
}

// sharedRead is one read of a file's header: readGoInfo's result, compacted, and the errors opening and reading the
// file.
type sharedRead struct {
	fileInformation fileInfo
	openError       error
	readError       error
}

// NewHeaders is headers no listing has read yet.
func NewHeaders() *Headers {
	return &Headers{files: map[string]*sharedHeader{}}
}

// NewToolchainHeaders is a test process's reads of the real Go installation's headers, which no run has read yet,
// keeping only the reads that succeed, and calling reading with each file's path as a build reads it from the disk.
func NewToolchainHeaders(reading func(name string)) *Headers {
	return &Headers{files: map[string]*sharedHeader{}, reading: reading, forgetsFailures: true}
}

// NewHeadersOver is headers no listing of the run has read yet, which read each file covers names and the run does
// not hold through toolchain, the test process's reads of the Go installation's headers.
func NewHeadersOver(toolchain *Headers, covers func(path string) bool) *Headers {
	return &Headers{files: map[string]*sharedHeader{}, toolchain: toolchain, covers: covers}
}

// readerOf is the headers the file at path is read through: the toolchain's for a file in the Go installation the
// run does not hold, so its read is the process's, and these otherwise. A held file is always the run's, so the
// toolchain's never holds bytes of one run.
func (headers *Headers) readerOf(path string, held bool) *Headers {
	if headers.toolchain != nil && !held && headers.covers(path) {
		return headers.toolchain
	}
	return headers
}

// Parsed is how many headers headers read: each file once while its bytes hold, but for a file two builds began
// reading at once, which each read, and none the toolchain's headers read for it (NewHeadersOver).
func (headers *Headers) Parsed() int64 {
	return headers.parsed.Load()
}

// header is the shared read of the file at path, made anew when the one held was read from other bytes than these:
// read from held bytes when these are not, or from other held bytes.
func (headers *Headers) header(path string, held bool, source []byte) *sharedHeader {
	headers.mutex.Lock()
	defer headers.mutex.Unlock()
	read := headers.files[path]
	// bytes.Equal answers at once for the same bytes, by their address, which is every build's after the first, since
	// the run holds one slice for a file until it writes the file.
	if read == nil || read.held != held || held && !bytes.Equal(read.source, source) {
		read = &sharedHeader{held: held, source: source}
		headers.files[path] = read
	}
	return read
}
