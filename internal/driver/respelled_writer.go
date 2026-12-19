package driver

import (
	"bytes"
	"io"
)

// respelledWriter is a stream's last stop before its file: it moves each whole path under the project's real root to
// the same path under the root as the run was given it (#r7zqw26). A TypeScript run resolves a root reached through a
// symbolic link so its program names each file one way, and prints the path the person typed, as a replay of the run
// does (replaceRoot is the rule the run cache records and the Go engine's respell use).
//
// A write can end inside a path, since the buffer in front of it flushes where it fills. So what ends a write as
// the start of the real root, or the whole of it, is held until the next write shows what follows, and drain puts
// out what is still held when the run ends. Nothing else is held, so a line reaches the file as it was written.
//
// A writer with no roots set passes every write through. Not safe from two goroutines, like the buffer in front of it.
type respelledWriter struct {
	inner io.Writer

	resolved []byte
	given    []byte

	// held is the end of the last write that might be the start of a root, and context the last bytes written before
	// it, which replaceRootAfter reads to tell a whole path from the end of a longer name or a color sequence.
	held    []byte
	context []byte

	// failure is the first failure of a write to inner, kept so every later write and the release of what is held
	// report it too, as a bufio.Writer keeps its own.
	failure error
}

// contextLength is how many written bytes the writer remembers: a color sequence is a few bytes (endsEscape).
const contextLength = 16

// set makes the writer respell resolved to given from the next write on.
func (writer *respelledWriter) set(resolved string, given string) {
	if writer == nil {
		return
	}
	writer.resolved, writer.given = []byte(resolved), []byte(given)
}

func (writer *respelledWriter) Write(data []byte) (int, error) {
	if writer.failure != nil {
		return 0, writer.failure
	}
	if len(writer.resolved) == 0 {
		return writer.inner.Write(data)
	}
	pending := append(append([]byte(nil), writer.held...), data...)
	writer.held = nil
	keep := rootStartLength(pending, writer.resolved)
	if _, writeError := writer.inner.Write(writer.respelled(pending[:len(pending)-keep])); writeError != nil {
		writer.failure = writeError
		return 0, writeError
	}
	writer.held = pending[len(pending)-keep:]
	return len(data), nil
}

// spelled is a path as the run prints it: under the given root where it is under the real one.
func (writer *respelledWriter) spelled(path string) string {
	if writer == nil || len(writer.resolved) == 0 {
		return path
	}
	return string(replaceRoot([]byte(path), writer.resolved, writer.given))
}

// Release writes what is held, for streams.Show: what a person is shown is all of what was written.
func (writer *respelledWriter) Release() error { return writer.drain() }

// drain writes what is held, for a root that no later write continued, and returns the failure of that write or an
// earlier one, which the run counts as output that did not reach its reader.
func (writer *respelledWriter) drain() error {
	if writer == nil {
		return nil
	}
	if len(writer.held) > 0 && writer.failure == nil {
		held := writer.held
		writer.held = nil
		if _, writeError := writer.inner.Write(writer.respelled(held)); writeError != nil {
			writer.failure = writeError
		}
	}
	return writer.failure
}

// respelled is text with each whole path under the real root moved under the given one, read with the bytes written
// before it as the bytes before its first.
func (writer *respelledWriter) respelled(text []byte) []byte {
	if len(text) == 0 {
		return text
	}
	replaced := replaceRootAfter(text, writer.context, writer.resolved, writer.given)
	writer.context = append(writer.context, text...)
	writer.context = writer.context[max(0, len(writer.context)-contextLength):]
	return replaced
}

// rootStartLength is how many bytes at the end of text are a prefix of root, root itself included, the most that could
// be the start of a path the next write continues.
func rootStartLength(text []byte, root []byte) int {
	for length := min(len(root), len(text)); length > 0; length-- {
		if bytes.HasSuffix(text, root[:length]) {
			return length
		}
	}
	return 0
}
