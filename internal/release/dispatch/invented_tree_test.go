package dispatch

import (
	"archive/tar"
	"bytes"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// inventedTree is a commit's tree as a test invents it: each file's bytes by its slash-separated path, the files git
// records as executable, and the paths of its submodules.
type inventedTree struct {
	files       map[string]string
	executables []string
	gitlinks    []string
}

// archive is what `git archive --format=tar <commit>` prints of the tree, built here rather than kept, as git 2.54.0
// laid out the archives of the committed fixture on 2026-11-25 (read with `tar -tvf` and Python's tarfile): a pax
// global header whose comment is the commit, then every directory before what it holds, in path order, named with a
// trailing slash at mode 0775, each file at 0664, or 0775 when executable, and each submodule as an empty directory,
// every entry but the global header owned by root (uid and gid 0, both names root) and dated alike: Go's writer sets
// nothing on a global header beyond its name and records. The extraction skips the global header rather than relying
// on it, and it is written because git writes it.
func (tree inventedTree) archive(test *testing.T, commit string) []byte {
	test.Helper()
	// The one time every entry of the recorded archives carried, 2026-11-25 05:00 MST.
	modified := time.Unix(1795608000, 0)
	// Each entry, true for a directory.
	entries := map[string]bool{}
	// enterDirectories enters each directory above path, which holds it.
	enterDirectories := func(path string) {
		for directory := filepath.ToSlash(filepath.Dir(path)); directory != "."; directory = filepath.ToSlash(
			filepath.Dir(directory),
		) {
			entries[directory+"/"] = true
		}
	}
	for path := range tree.files {
		entries[path] = false
		enterDirectories(path)
	}
	for _, gitlink := range tree.gitlinks {
		entries[gitlink+"/"] = true
		enterDirectories(gitlink)
	}

	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	if headerError := archive.WriteHeader(&tar.Header{
		Typeflag:   tar.TypeXGlobalHeader,
		Name:       "pax_global_header",
		PAXRecords: map[string]string{"comment": commit},
	}); headerError != nil {
		test.Fatal(headerError)
	}
	for _, path := range slices.Sorted(maps.Keys(entries)) {
		header := &tar.Header{Name: path, ModTime: modified, Uname: "root", Gname: "root", Format: tar.FormatUSTAR}
		switch {
		case entries[path]:
			header.Typeflag, header.Mode = tar.TypeDir, 0o775
		case slices.Contains(tree.executables, path):
			header.Typeflag, header.Mode, header.Size = tar.TypeReg, 0o775, int64(len(tree.files[path]))
		default:
			header.Typeflag, header.Mode, header.Size = tar.TypeReg, 0o664, int64(len(tree.files[path]))
		}
		if headerError := archive.WriteHeader(header); headerError != nil {
			test.Fatal(headerError)
		}
		if _, writeError := io.WriteString(archive, tree.files[path]); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if closeError := archive.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	return stream.Bytes()
}
