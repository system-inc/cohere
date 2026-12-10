// Package temporary_links makes a test's symbolic links, and only links that stay inside the test's own temporary
// root. It is the one place a whole-tree reader's tests may call os.Symlink (#tbhxvrw).
//
// A reader keyed in cohere's integrate job is skipped when nothing it judges moved, and proven from each test's
// `-test.testlogfile`. A link a test makes can point anywhere, the tree, `$HOME`, an unpinned module, and it is gone
// before the proof can resolve it, so whatever the test read through it goes unseen. Make resolves the link's target
// and the link's directory when the link is made, through every link already there, and fails the test unless both
// land inside the test's root.
//
// The root is read here, not given: it is the directory testing makes once for a test and numbers each of its
// TempDir calls under, as testing's own source says. A root the caller passed would be the caller's word for it, and
// one call with the tree or `/` would let any link through. Reading it here also lets a link made in one of a test's
// TempDir directories point into another, as a link beside a workspace written by a helper of its own does. A subtest
// has a root of its own, so a link it makes stays inside the subtest's directories.
//
// MakeIntoGoRoot makes the one link allowed to point outside the root: a link in the test's root to the Go
// toolchain's own tree, for a test that proves go/build's reads of `GOROOT` through links.
package temporary_links

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_root"
)

// Make makes link a symbolic link to target, as os.Symlink does, once both target, resolved through every link, and
// link's directory, resolved the same way, are inside the test's temporary root. Otherwise it fails the test with
// test.Fatalf, naming both paths, and makes nothing. target must exist, since a target that does not cannot be
// resolved, and link's directory must too. A relative target is read from link's directory, as the system reads the
// link. Each test.Fatalf is followed by a return, so a stand-in for test that records the failure and goes on, as
// this package's own test has, still sees nothing made.
func Make(test testing.TB, target string, link string) {
	test.Helper()
	root, rootFound := temporaryRoot(test)
	if !rootFound {
		return
	}
	makeChecked(test, target, link, root, "the test's temporary root", root)
}

// MakeIntoGoRoot makes link a symbolic link to target as Make does, except that target must resolve inside the Go
// toolchain's root, as go_root finds it for the go the test runs under, where Make's must resolve inside the test's
// temporary root. link's directory must still resolve inside the temporary root. It is for a test that reads the
// toolchain's own source through a link, as go/build's reads of `GOROOT` are proven: the toolchain is pinned with the
// test binary, so a read through such a link is of files the run already depends on.
func MakeIntoGoRoot(test testing.TB, target string, link string) {
	test.Helper()
	root, rootFound := temporaryRoot(test)
	if !rootFound {
		return
	}
	// go_root.GoRoot fails the test when it finds no root, and a stand-in that records that goes on with an empty one.
	goRoot := go_root.GoRoot(test)
	if goRoot == "" {
		return
	}
	resolvedGoRoot, resolveError := filepath.EvalSymlinks(goRoot)
	if resolveError != nil {
		test.Fatalf("resolving the Go toolchain's root %s: %v", goRoot, resolveError)
		return
	}
	makeChecked(test, target, link, resolvedGoRoot, "the Go toolchain's root", root)
}

// makeChecked makes link a symbolic link to target once target resolves inside targetRoot, which targetRootName names
// for the failure, and link's directory inside testRoot, the test's temporary root. Both roots come resolved through
// every link already.
func makeChecked(
	test testing.TB,
	target string,
	link string,
	targetRoot string,
	targetRootName string,
	testRoot string,
) {
	test.Helper()
	absoluteLink, absoluteError := filepath.Abs(link)
	if absoluteError != nil {
		test.Fatalf("linking %s to %s: naming the link absolutely: %v", link, target, absoluteError)
		return
	}
	// The system reads a relative target from the link's own directory, not from this process's working directory,
	// so the target is checked where the link will land: `sub/file` linked at `sub/deeper/link` is
	// `sub/deeper/sub/file`, and enough `..` from a deep working directory would pass a check read from there.
	landing := target
	if !filepath.IsAbs(target) {
		landing = filepath.Join(filepath.Dir(absoluteLink), target)
	}
	resolvedTarget, targetError := filepath.EvalSymlinks(landing)
	if targetError != nil {
		test.Fatalf("linking %s to %s: resolving the target: %v", link, target, targetError)
		return
	}
	resolvedDirectory, directoryError := filepath.EvalSymlinks(filepath.Dir(absoluteLink))
	if directoryError != nil {
		test.Fatalf("linking %s to %s: resolving the link's directory: %v", link, target, directoryError)
		return
	}
	if !isInside(resolvedTarget, targetRoot) || !isInside(resolvedDirectory, testRoot) {
		test.Fatalf("linking %s to %s: the target resolves to %s, which must be inside %s %s, and the link's "+
			"directory to %s, which must be inside the test's temporary root %s", link, target, resolvedTarget,
			targetRootName, targetRoot, resolvedDirectory, testRoot)
		return
	}
	// The link is made at the path the caller named, not the resolved one, so it reads where the test expects it.
	if symlinkError := os.Symlink(target, link); symlinkError != nil {
		test.Fatalf("linking %s to %s: %v", link, target, symlinkError)
	}
}

// temporaryRoot is the test's temporary root, resolved through every link: the parent of a fresh TempDir directory.
// It is false, the test failed, when the fresh directory is not one of testing's numbered ones, since then its
// parent could be the system's temporary directory and the check would let every test's files through.
func temporaryRoot(test testing.TB) (string, bool) {
	test.Helper()
	fresh, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the test's temporary directory: %v", resolveError)
		return "", false
	}
	if !isNumbered(filepath.Base(fresh)) {
		test.Fatalf("the test's temporary directory %s is not numbered under a root of the test's own, so the "+
			"testing package no longer lays them out as temporary_links reads them", fresh)
		return "", false
	}
	return filepath.Dir(fresh), true
}

// isNumbered says name is digits alone, as testing names each TempDir directory under a test's root.
func isNumbered(name string) bool {
	return name != "" && strings.Trim(name, "0123456789") == ""
}

// isInside says path is directory or below it. Both are clean absolute paths, as filepath.EvalSymlinks returns them.
func isInside(path string, directory string) bool {
	relative, relativeError := filepath.Rel(directory, path)
	return relativeError == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}
