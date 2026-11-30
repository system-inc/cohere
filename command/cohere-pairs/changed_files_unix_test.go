//go:build unix

// Windows keeps no permission bits but read-only and makes a link only with a privilege the tests are not given, so the
// file builds on Unix.

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// A file is put back as the commit holds it, whatever the run left at its path: over a file the run made executable,
// with the commit's mode, since a write alone keeps the mode it finds; into a directory the run took away; in place of
// a link, which is taken away rather than written through; and as a link in place of a file.
func TestAFileIsPutBackAsTheCommitHoldsIt(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	write := func(path string, contents string, mode fs.FileMode) {
		if writeError := os.WriteFile(path, []byte(contents), mode); writeError != nil {
			test.Fatal(writeError)
		}
		if changeModeError := os.Chmod(path, mode); changeModeError != nil {
			test.Fatal(changeModeError)
		}
	}
	executable := filepath.Join(directory, "keep.txt")
	write(executable, "the run's\n", 0o755)
	outside := filepath.Join(directory, "outside.txt")
	write(outside, "not the commit's\n", 0o644)
	linked := filepath.Join(directory, "go.sum")
	if linkError := os.Symlink(outside, linked); linkError != nil {
		test.Fatal(linkError)
	}
	link := filepath.Join(directory, "link")
	write(link, "the run's\n", 0o644)

	for _, putBack := range []struct {
		target   string
		mode     fs.FileMode
		contents string
	}{
		{executable, 0o644, "kept\n"},
		{filepath.Join(directory, "gone", "tool.sh"), 0o755, "#tool\n"},
		{linked, 0o644, "pinned\n"},
		{link, fs.ModeSymlink, "keep.txt"},
	} {
		if putBackError := putBackFile(putBack.target, putBack.mode, []byte(putBack.contents)); putBackError != nil {
			test.Fatalf("putting %s back: %v", putBack.target, putBackError)
		}
		information, lstatError := os.Lstat(putBack.target)
		if lstatError != nil {
			test.Fatal(lstatError)
		}
		if putBack.mode == fs.ModeSymlink {
			if pointsTo, readLinkError := os.Readlink(putBack.target); readLinkError != nil ||
				pointsTo != putBack.contents {
				test.Errorf("%s points to %q, %v; want a link to %q", putBack.target, pointsTo, readLinkError,
					putBack.contents)
			}
			continue
		}
		if !information.Mode().IsRegular() || information.Mode().Perm() != putBack.mode {
			test.Errorf("%s is put back as %v, want a regular file of %v", putBack.target, information.Mode(),
				putBack.mode)
		}
		if contents, readError := os.ReadFile(putBack.target); readError != nil ||
			string(contents) != putBack.contents {
			test.Errorf("%s reads %q, %v; want %q", putBack.target, contents, readError, putBack.contents)
		}
	}
	if contents, readError := os.ReadFile(outside); readError != nil || string(contents) != "not the commit's\n" {
		test.Errorf("the file a link the run left pointed to was written through: %q, %v", contents, readError)
	}
}
