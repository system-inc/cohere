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

	// held is the end of the last write that might be the start of a root, and previous the byte before it, which
	// replaceRoot reads to tell a whole path from the end of a longer name.
	held     []byte
	previous byte
}

// set makes the writer respell resolved to given from the next write on.
func (writer *respelledWriter) set(resolved string, given string) {
	if writer == nil {
		return
	}
	writer.resolved, writer.given = []byte(resolved), []byte(given)
}

func (writer *respelledWriter) Write(data []byte) (int, error) {
	if len(writer.resolved) == 0 {
		return writer.inner.Write(data)
	}
	pending := append(append([]byte(nil), writer.held...), data...)
	writer.held = nil
	keep := rootStartLength(pending, writer.resolved)
	if _, writeError := writer.inner.Write(writer.respelled(pending[:len(pending)-keep])); writeError != nil {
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

// drain writes what is held, for a root that no later write continued.
func (writer *respelledWriter) drain() {
	if writer == nil || len(writer.held) == 0 {
		return
	}
	held := writer.held
	writer.held = nil
	// Ignored: the stream in front of this one reports its failures, and this is what it had left to say.
	_, _ = writer.inner.Write(writer.respelled(held))
}

// respelled is text with each whole path under the real root moved under the given one, read with the byte written
// before it as the byte before its first.
func (writer *respelledWriter) respelled(text []byte) []byte {
	if len(text) == 0 {
		return text
	}
	replaced := replaceRoot(append([]byte{writer.previous}, text...), writer.resolved, writer.given)[1:]
	writer.previous = text[len(text)-1]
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
