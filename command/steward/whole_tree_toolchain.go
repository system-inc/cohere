package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What a whole tree reader's go is, never where it lies (#zbaxvhs): its key held the go root's path, so one toolchain
// at two paths keyed two ways and a Mac's proof never matched Shackler's. Its version alone can't stand for it:
// Homebrew's go1.27.4 and the official go1.27.4 differ in bin/go, compile and link, and in the default C compiler baked
// into the go command (src/cmd/go/internal/cfg/zdefaultcc.go). Its bin and pkg/tool alone miss src, which a go child
// that lists or type-checks the standard library reads. So a go is its whole root, read as the gate reads the toolchain
// it pins (sharedBoxToolchainCheck): the integrate job's go is that pinned toolchain, whose digest its build checked
// moments before and says (wholeTreeGoBlock), so the job reads it then and hashes nothing, and any other go is digested
// here by the same rule, so one toolchain names one digest whichever way it was read.

// folderDigest is the digest of the folder at root as sharedBoxToolchainCheck takes a go root's: every regular file
// beneath it, each as sha256sum prints it, its sha256 and its path from the root after `./`, in the byte order of those
// paths, and that listing's sha256, the files hashed across every core (acrossCores). A link anywhere beneath it is
// refused, as the check refuses one, since the digest can't vouch for what it points at. It returns the digest and how
// many files it read, or why it couldn't. A key holds a go root by it, and the Swift tests' key their xcodegen.
func folderDigest(root string) (string, int, error) {
	paths := []string{}
	walkError := filepath.WalkDir(root, func(walked string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link, which a digest of its folder can't vouch for", walked)
		}
		if entry.Type().IsRegular() {
			relative, relativeError := filepath.Rel(root, walked)
			if relativeError != nil {
				return relativeError
			}
			paths = append(paths, "./"+filepath.ToSlash(relative))
		}
		return nil
	})
	if walkError != nil {
		return "", 0, fmt.Errorf("walking %s to digest it: %w", root, walkError)
	}
	// The check sorts the paths as bytes (LC_ALL=C sort -z), which a walk's own order isn't for a name holding a byte
	// below the slash.
	slices.Sort(paths)
	digests := make([]string, len(paths))
	failures := make([]error, len(paths))
	acrossCores(len(paths), func(index int, buffer []byte) {
		digests[index], failures[index] = fileSha256(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(
			paths[index], "./"))), buffer)
	})
	listing := sha256.New()
	for index, path := range paths {
		if failures[index] != nil {
			return "", 0, fmt.Errorf("reading %s in %s to digest it: %w", path, root, failures[index])
		}
		fmt.Fprintf(listing, "%s  %s\n", digests[index], path)
	}
	return hex.EncodeToString(listing.Sum(nil)), len(paths), nil
}

// fileSha256 is the sha256 of the file at path, in hex, read through buffer.
func fileSha256(path string, buffer []byte) (string, error) {
	file, openError := os.Open(path)
	if openError != nil {
		return "", openError
	}
	// Ignored: the file is only read, and its read's error is the one returned.
	defer file.Close()
	hash := sha256.New()
	// Wrapped, so the copy reads through buffer rather than the file's own WriteTo.
	if _, copyError := io.CopyBuffer(hash, struct{ io.Reader }{file}, buffer); copyError != nil {
		return "", copyError
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
