package main

import (
	"errors"
	"strings"
	"testing"
)

// recordedTreeEntries are lines `git ls-tree <commit> -- <path>` printed, trimmed as gitOutput trims them, keyed by
// the path asked. Recorded Nov 29 2026 on a Mac with git 2.54.0 (Apple Git-157), in a scratch repository whose one
// commit held a file, an executable, a link, a directory and a submodule's gitlink, with no global or system
// configuration. A path the commit does not hold printed nothing.
var recordedTreeEntries = map[string]string{
	"go.mod":      "100644 blob d936e325631cdc0e6efa25d01f94dc33ce39b522\tgo.mod",
	"tool.sh":     "100755 blob 4d1cf07cce41c0355266b1419a2b8074078aaa0d\ttool.sh",
	"link":        "120000 blob 1764325aa997b79e6f74da850facef86261812e1\tlink",
	"tsc":         "040000 tree d6f9b49821afea2396db5849c32e7f3078387083\ttsc",
	"TypeScript":  "160000 commit 621f10d458910828e7fab5d283caffdddd0e3c40\tTypeScript",
	"missing.txt": "",
}

// Each line ls-tree prints is read for its mode, type and object, and the empty one it prints for a path the tree does
// not hold names no entry.
func TestATreeEntryIsReadFromWhatLsTreePrints(test *testing.T) {
	test.Parallel()
	for path, want := range map[string]treeEntry{
		"go.mod":     {mode: "100644", kind: "blob", object: "d936e325631cdc0e6efa25d01f94dc33ce39b522"},
		"tool.sh":    {mode: "100755", kind: "blob", object: "4d1cf07cce41c0355266b1419a2b8074078aaa0d"},
		"link":       {mode: "120000", kind: "blob", object: "1764325aa997b79e6f74da850facef86261812e1"},
		"tsc":        {mode: "040000", kind: "tree", object: "d6f9b49821afea2396db5849c32e7f3078387083"},
		"TypeScript": {mode: "160000", kind: "commit", object: "621f10d458910828e7fab5d283caffdddd0e3c40"},
	} {
		if entry, isEntry := parsedTreeEntry(recordedTreeEntries[path]); !isEntry || entry != want {
			test.Errorf("%s's line read as %+v, %v; want %+v", path, entry, isEntry, want)
		}
	}
	if entry, isEntry := parsedTreeEntry(recordedTreeEntries["missing.txt"]); isEntry {
		test.Errorf("the line for a path the tree does not hold read as %+v", entry)
	}
}

// A submodule's line is read for the commit it pins, and every other line, a file's, a link's, a tree's or a missing
// path's, pins nothing, so a corpus is never checked out from a pin it does not have.
func TestAGitlinkPinIsReadOnlyFromASubmodulesLine(test *testing.T) {
	test.Parallel()
	for path, listing := range recordedTreeEntries {
		pinned, isGitlink := gitlinkPin(listing)
		if path == "TypeScript" {
			if !isGitlink || pinned != "621f10d458910828e7fab5d283caffdddd0e3c40" {
				test.Errorf("the submodule's line pins %q, %v; want 621f10d458910828e7fab5d283caffdddd0e3c40", pinned,
					isGitlink)
			}
			continue
		}
		if isGitlink {
			test.Errorf("%s's line pins %q, want no submodule", path, pinned)
		}
	}
}

// A repository that lacks a commit is refused with what git said, and one that is shallow, as `git rev-parse
// --is-shallow-repository` prints "true" for a depth one clone, says so and how to deepen its source. One that is
// whole, printing "false", or one git could not say of, never says shallow.
func TestAMissingCommitsRefusalSaysWhenTheRepositoryIsShallow(test *testing.T) {
	test.Parallel()
	commit := "f71f1bbe29086d99785a6e779ac1932ad4ab1edd"
	catFileError := errors.New("fatal: Not a valid object name " + commit + "^{commit}")
	shallowRefusal := missingCommitRefusal("/copies/source.git", commit, "true", catFileError)
	for _, words := range []string{"/copies/source.git does not hold commit " + commit, "it is shallow",
		"git fetch --unshallow", shortCommit(commit)} {
		if !strings.Contains(shallowRefusal.Error(), words) {
			test.Errorf("the shallow refusal does not say %q: %v", words, shallowRefusal)
		}
	}
	if !errors.Is(shallowRefusal, catFileError) {
		test.Errorf("the shallow refusal does not carry what git said: %v", shallowRefusal)
	}
	for _, shallow := range []string{"false", ""} {
		refusal := missingCommitRefusal("/copies/source.git", commit, shallow, catFileError)
		if strings.Contains(refusal.Error(), "shallow") || !errors.Is(refusal, catFileError) {
			test.Errorf("with %q from git, the refusal is %v, want one that never says shallow and carries git's",
				shallow, refusal)
		}
	}
}

// A copy of cohere with no reference tag is refused naming the tag, how to fetch it into the source, and what git said,
// so a pair never checks out its reference corpus at anything the tag doesn't name.
func TestAMissingReferenceTagIsRefusedByName(test *testing.T) {
	test.Parallel()
	revParseError := errors.New("fatal: Needed a single revision")
	refusal := missingReferenceRefusal("/copies/cohere.git", revParseError)
	tag := measuredReference(test).Tag
	for _, words := range []string{"/copies/cohere.git holds no tag " + tag, "git fetch origin tag " + tag} {
		if !strings.Contains(refusal.Error(), words) {
			test.Errorf("the refusal does not say %q: %v", words, refusal)
		}
	}
	if !errors.Is(refusal, revParseError) {
		test.Errorf("the refusal does not carry what git said: %v", refusal)
	}
}
