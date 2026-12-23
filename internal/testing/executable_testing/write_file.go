// Package executable_testing is for tests that write an executable, a stand-in on `PATH`, a language a command under
// test starts or a copy of a binary, and then run it. Written with os.WriteFile, such a run can fail on Linux with
// `text file busy` while a parallel test in the same process starts a process of its own (Go issue 22315).
package executable_testing

import (
	"io/fs"

	"github.com/system-inc/cohere/internal/executable_file"
)

// WriteFile writes contents to path with executable_file.Write, creating the file with mode or truncating it, so the
// file can be run as soon as it returns, whatever processes other tests start meanwhile. What code outside a test
// writes and then starts, it writes with executable_file itself.
func WriteFile(path string, contents []byte, mode fs.FileMode) error {
	return executable_file.Write(path, contents, mode)
}
