package driver

import (
	"bytes"
	"testing"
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
			writer.drain()
			if out.String() != split.want {
				test.Errorf("wrote %q, want %q", out.String(), split.want)
			}
		})
	}
}
