// Package streams stands in for internal/command_line/streams in the fixture of the guard that no parallel test
// reaches the package-wide streams: two buffered streams only one goroutine may write, and the Finish that flushes
// them.
package streams

import (
	"bufio"
	"io"
)

// Output and Errors are the fixture's package-wide streams.
var Output, Errors = bufio.NewWriter(io.Discard), bufio.NewWriter(io.Discard)

// Finish flushes both streams and returns exitCode.
func Finish(exitCode int) int {
	// Ignored: io.Discard never fails a write.
	_, _ = Output.Flush(), Errors.Flush()
	return exitCode
}
