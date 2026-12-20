package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// shortCommitLength is how many characters of a commit the command prints.
const shortCommitLength = 12

// gitOutput runs git in directory and returns what it printed, trimmed, carrying git's stderr into the error.
func gitOutput(directory string, arguments ...string) (string, error) {
	output, gitError := gitBytes(directory, arguments...)
	return strings.TrimSpace(string(output)), gitError
}

// gitBytes runs git in directory and returns what it printed byte for byte, as a file's contents or a -z listing
// need it, carrying git's stderr into the error.
func gitBytes(directory string, arguments ...string) ([]byte, error) {
	return gitBytesIn(directory, nil, arguments...)
}

// gitBytesIn is gitBytes with environment added to the process's own, later entries winning, for a git that must read
// a setting no flag can give it.
func gitBytesIn(directory string, environment []string, arguments ...string) ([]byte, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	if len(environment) > 0 {
		command.Env = append(os.Environ(), environment...)
	}
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, runError := command.Output()
	if runError != nil {
		return nil, fmt.Errorf("git %s in %s: %w: %s", strings.Join(arguments, " "), directory, runError,
			strings.TrimSpace(standardError.String()))
	}
	return output, nil
}

// commitExists reports whether repository holds commit, as `git cat-file -e` answers. A shallow repository holds only
// part of its history, and a copy of one is shallow the same way, so when it lacks the commit the refusal says so:
// the source named on the command line is the one to deepen, not the copy.
func commitExists(repository string, commit string) error {
	_, catFileError := gitOutput(repository, "cat-file", "-e", commit+"^{commit}")
	if catFileError == nil {
		return nil
	}
	shallow, shallowError := gitOutput(repository, "rev-parse", "--is-shallow-repository")
	if shallowError != nil {
		// When git cannot say whether the repository is shallow, the plain refusal is still true, so it is said.
		shallow = ""
	}
	return missingCommitRefusal(repository, commit, shallow, catFileError)
}

// referenceCommitOf is the commit the reference's tag names in repository, the private copy of cohere, as `git
// rev-parse` peels the tag, refusing when the copy holds no such tag. The tag is the one steward/Measure.jsonc names
// (measureReference).
func referenceCommitOf(repository string) (string, error) {
	commit, revParseError := gitOutput(repository, "rev-parse", "--verify", "--end-of-options",
		"refs/tags/"+measureReference.Tag+"^{commit}")
	if revParseError != nil {
		return "", missingReferenceRefusal(repository, revParseError)
	}
	return commit, nil
}

// missingReferenceRefusal is the refusal of a copy of cohere that holds no reference tag, as `git rev-parse` refused
// it with revParseError. The copy holds every tag its source does, so the source is the one to fetch it into.
func missingReferenceRefusal(repository string, revParseError error) error {
	return fmt.Errorf("%s holds no tag %s, the reference corpus's commit: fetch it into the cohere source the copy "+
		"came from (`git fetch origin tag %s`): %w", repository, measureReference.Tag, measureReference.Tag,
		revParseError)
}

// missingCommitRefusal is the refusal of a repository that does not hold commit, as `git cat-file -e` refused it with
// catFileError, given what `git rev-parse --is-shallow-repository` printed there, trimmed, or nothing when git could
// not say. A shallow repository's refusal says so and how to deepen its source.
func missingCommitRefusal(repository string, commit string, shallow string, catFileError error) error {
	if shallow == "true" {
		return fmt.Errorf("%s does not hold commit %s, and it is shallow: the source it came from holds only part of "+
			"its history. Give a source with its whole history, or one fetched deep enough to reach %s (`git fetch "+
			"--unshallow` in it): %w", repository, commit, shortCommit(commit), catFileError)
	}
	return fmt.Errorf("%s does not hold commit %s: %w", repository, commit, catFileError)
}

// treeEntry is a line `git ls-tree` prints, "<mode> <type> <object>\t<path>", as far as the command reads it.
type treeEntry struct {
	mode   string
	kind   string
	object string
}

// parsedTreeEntry is the entry an ls-tree line names, and false for a line that names none, as the empty one ls-tree
// prints for a path the tree does not hold.
func parsedTreeEntry(listing string) (treeEntry, bool) {
	fields := strings.Fields(listing)
	if len(fields) < 3 {
		return treeEntry{}, false
	}
	return treeEntry{mode: fields[0], kind: fields[1], object: fields[2]}, true
}

// gitlinkOf is the commit a tree pins the submodule at path to, read with `git ls-tree`. Anything but a submodule is
// refused: a corpus missing a pin it names checks a workspace that does not build.
func gitlinkOf(repository string, commit string, path string) (string, error) {
	listing, listTreeError := gitOutput(repository, "ls-tree", commit, path)
	if listTreeError != nil {
		return "", listTreeError
	}
	pinned, isGitlink := gitlinkPin(listing)
	if !isGitlink {
		return "", fmt.Errorf("%s at %s pins no submodule at %s (ls-tree printed %q)", repository, commit, path,
			listing)
	}
	return pinned, nil
}

// compilerGitlinkOf is where cohere's commit holds its compiler, read from that commit's own `.gitmodules`
// (typescript_submodule.PathAt), and the commit it pins the compiler to there, so a cohere commit that moved the
// compiler is read where it holds it.
func compilerGitlinkOf(repository string, commit string) (string, string, error) {
	path, pathAtError := typescript_submodule.PathAt(repository, commit)
	if pathAtError != nil {
		return "", "", pathAtError
	}
	pinned, gitlinkError := gitlinkOf(repository, commit, path)
	if gitlinkError != nil {
		return "", "", gitlinkError
	}
	return path, pinned, nil
}

// gitlinkPin is the commit an ls-tree line pins a submodule to, from the "160000 commit <sha>\t<path>" it prints for
// one, and false for any other line: a file's, a tree's, or the empty one for a path the tree does not hold.
func gitlinkPin(listing string) (string, bool) {
	entry, isEntry := parsedTreeEntry(listing)
	if !isEntry || entry.mode != "160000" || entry.kind != "commit" {
		return "", false
	}
	return entry.object, true
}

// shortCommit is the first twelve characters of a commit, as the table and the release version name it.
func shortCommit(commit string) string {
	return prefix(commit, shortCommitLength)
}
