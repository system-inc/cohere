package main

import (
	"bytes"
	"io"
	"os"
	"sync"
	"time"
)

// checkOutput keeps a copy of what a check's go test printed, its output and its errors alike, for the report's
// failures (readCheckFailures), while the check writes to the terminal as before. exec copies a command's output and
// its errors on a goroutine apiece when neither is a file, so its writes are held one at a time.
type checkOutput struct {
	mutex sync.Mutex
	kept  bytes.Buffer
}

// Write keeps data, one write at a time.
func (output *checkOutput) Write(data []byte) (int, error) {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	return output.kept.Write(data)
}

// Bytes is what was kept.
func (output *checkOutput) Bytes() []byte {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	return bytes.Clone(output.kept.Bytes())
}

// checkOutputWait is how long a check's command is waited on, once it has exited, for its output to close. Kept, its
// output is a pipe exec copies from, and Run waits until every process holding the pipe closes it, so a process a
// test left running would hold the integration open with it; past this, exec closes the pipe and Run returns.
const checkOutputWait = time.Minute

// checkStreams are the output and the errors a check's command writes to: the terminal's, and kept as well when kept
// is not nil.
func checkStreams(kept *checkOutput) (io.Writer, io.Writer) {
	if kept == nil {
		return os.Stdout, os.Stderr
	}
	return io.MultiWriter(os.Stdout, kept), io.MultiWriter(os.Stderr, kept)
}

// checkOutputDelay is a check command's WaitDelay: checkOutputWait when its output is kept, which makes it a pipe, and
// none when it writes to the terminal's own files, which nothing waits on.
func checkOutputDelay(kept *checkOutput) time.Duration {
	if kept == nil {
		return 0
	}
	return checkOutputWait
}
