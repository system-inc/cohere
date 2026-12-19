package driver

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// A path split over two writes is respelled as one, and a root that only starts a longer name is left alone
// (#r7zqw26): the buffer in front of the writer flushes where it fills, so a write can end inside a path.
func TestARespelledWriterRespellsAPathSplitOverWrites(test *testing.T) {
	test.Parallel()
	const resolved = "/real/project"
	const given = "/link"
	for _, split := range []struct {
		name   string
		writes []string
		want   string
	}{
		{"whole", []string{"/real/project/a.ts:1\n"}, "/link/a.ts:1\n"},
		{"split inside the root", []string{"at /real/pro", "ject/a.ts:1\n"}, "at /link/a.ts:1\n"},
		{"split after the root", []string{"at /real/project", "/a.ts:1\n"}, "at /link/a.ts:1\n"},
		{"the root then a name", []string{"at /real/project", "-two/a.ts\n"}, "at /real/project-two/a.ts\n"},
		{"inside a longer path", []string{"x/real/project/a.ts\n"}, "x/real/project/a.ts\n"},
		{"a longer name split before the root's last byte", []string{"x/real/pro", "ject/a.ts\n"},
			"x/real/project/a.ts\n"},
		{"a sibling named with a tilde", []string{"/real/project~old/a.ts\n"}, "/real/project~old/a.ts\n"},
		{"a sibling named with a plus", []string{"/real/project+old/a.ts\n"}, "/real/project+old/a.ts\n"},
		{"a sibling named with an at sign", []string{"/real/project@old/a.ts\n"}, "/real/project@old/a.ts\n"},
		{"a sibling split before its tilde", []string{"/real/project", "~old/a.ts\n"}, "/real/project~old/a.ts\n"},
		{"quoted", []string{"say \"/real/project/a.ts\" and '/real/project'\n"},
			"say \"/link/a.ts\" and '/link'\n"},
		{"after a color sequence in an earlier write", []string{"\x1b[3", "1m/real/project/a.ts\n"},
			"\x1b[31m/link/a.ts\n"},
		{"held at the end", []string{"at /real/project"}, "at /link"},
	} {
		test.Run(split.name, func(test *testing.T) {
			test.Parallel()
			var out bytes.Buffer
			writer := &respelledWriter{inner: &out}
			writer.set(resolved, given)
			for _, text := range split.writes {
				if written, writeError := writer.Write([]byte(text)); writeError != nil || written != len(text) {
					test.Fatalf("writing %q: %d, %v", text, written, writeError)
				}
			}
			if drainError := writer.drain(); drainError != nil {
				test.Fatal(drainError)
			}
			if out.String() != split.want {
				test.Errorf("wrote %q, want %q", out.String(), split.want)
			}
		})
	}
}

// failingWriter refuses every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("the reader is gone") }

// What the writer held at the end of the run is a write like any other: when it fails, the run says so (#r7zqw26).
func TestARespelledWriterReturnsTheFailureOfItsLastWrite(test *testing.T) {
	test.Parallel()
	var inner bytes.Buffer
	writer := &respelledWriter{inner: &inner}
	writer.set("/real/project", "/link")
	if _, writeError := writer.Write([]byte("at /real/project")); writeError != nil {
		test.Fatal(writeError)
	}
	// The reader goes away between the held write and the run's end.
	writer.inner = failingWriter{}
	if drainError := writer.drain(); drainError == nil {
		test.Error("drain wrote to a failing writer and reported nothing")
	}
}

// A run whose last held bytes cannot be delivered does not exit 0.
func TestARunWhoseHeldOutputCannotBeDeliveredDoesNotExitZero(test *testing.T) {
	test.Parallel()
	file, createError := os.CreateTemp(test.TempDir(), "output")
	if createError != nil {
		test.Fatal(createError)
	}
	theRun := newRunStreams(nil, file, file)
	theRun.respell(projectLocation{Root: "/real/project", GivenRoot: "/link"})
	theRun.output.WriteString("at /real/project")
	// A plain flush, not Show, which would release the held root while the file is still open.
	if flushError := theRun.output.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	if closeError := file.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	if exitCode := theRun.finish(0); exitCode == 0 {
		test.Error("the run exited 0 though its last write failed")
	}
}

// Show puts out what the writer held back, since a stream shown is a stream a person reads, and a swap of its file
// follows (#r7zqw26).
func TestShowReleasesWhatARespelledWriterHeld(test *testing.T) {
	test.Parallel()
	file, createError := os.CreateTemp(test.TempDir(), "output")
	if createError != nil {
		test.Fatal(createError)
	}
	theRun := newRunStreams(nil, file, file)
	theRun.respell(projectLocation{Root: "/real/project", GivenRoot: "/link"})
	theRun.output.WriteString("at /real/project")
	streams.Show(theRun.output)
	written, readError := os.ReadFile(file.Name())
	if readError != nil {
		test.Fatal(readError)
	}
	if string(written) != "at /link" {
		test.Errorf("after Show the file holds %q, want %q", written, "at /link")
	}
}

// A run's streams are registered for Show's release while it runs and forgotten when it finishes, so a process that
// runs many, a batch or an embedder, keeps nothing of the runs that ended (#r7zqw26).
func TestAFinishedRunLeavesNothingInTheReleaseRegistry(test *testing.T) {
	test.Parallel()
	file, createError := os.CreateTemp(test.TempDir(), "output")
	if createError != nil {
		test.Fatal(createError)
	}
	theRun := newRunStreams(nil, file, file)
	if !streams.Registered(theRun.output) || !streams.Registered(theRun.errors) {
		test.Fatal("a run's streams are not registered while it runs, so the check below proves nothing")
	}
	theRun.finish(0)
	if streams.Registered(theRun.output) || streams.Registered(theRun.errors) {
		test.Error("a finished run's streams are still registered")
	}
}
