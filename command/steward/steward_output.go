package main

import (
	"bufio"
	"bytes"
	"os"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// reportFrameWord opens every line of the library's report framed on a log, its frames' and its end line's.
const reportFrameWord = "steward-report"

// stewardOutput is the library's standard output: each of its writes, a frame of the report or a line the library says,
// goes to the file *file names at that moment in one write, after what the job's own two streams hold is shown. A
// frame written into the job's buffered output would be cut where the buffer fills, its head written and its tail held,
// and in a log that holds both streams, as Loom's runner keeps it, an account line shown on the errors stream before
// the tail would land inside the frame, losing the report and the line both. Showing both streams first also keeps
// each frame where it was said among the job's lines. Each stream is read at the write, since keepingErrors stands a
// tee in for streams.Errors while a check runs.
type stewardOutput struct {
	output **bufio.Writer
	errors **bufio.Writer
	file   **os.File
}

// Write shows both streams, then writes data whole to the file, reporting a failure so the exit counts it
// (streams.Report). A frame of the report is written after a newline, in the same write: a tool the job runs writes
// to the job's standard output itself, and one that ends without a newline would push the frame off the start of its
// line, where a reader of the joined log looks for it. A reader takes an empty line as the job's own output, so the
// newline costs nothing (system_loom_jobs on #v21wjqv). It answers how much of data was written, the newline aside.
func (standardOutput stewardOutput) Write(data []byte) (int, error) {
	streams.Show(*standardOutput.output)
	streams.Show(*standardOutput.errors)
	whole := data
	if bytes.HasPrefix(data, []byte(reportFrameWord)) {
		whole = append([]byte{'\n'}, data...)
	}
	written, failure := (*standardOutput.file).Write(whole)
	if failure != nil {
		streams.Report(failure)
	}
	return max(written-(len(whole)-len(data)), 0), failure
}
