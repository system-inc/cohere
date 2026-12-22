package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// laidTree is a repository's tree in a folder of the command's own, moved from commit to commit. The source repository
// is read and never written: the copy borrows its objects, and checks out into its own folder.
type laidTree struct {
	// source is the repository the commits are read from.
	source string
	// root is the folder the tree is laid in.
	root string
	// prepare is a shell command run in root at each new commit, for generated files a run needs and the commits don't
	// hold, such as a framework's route types. Empty for none.
	prepare string
}

// newLaidTree makes the copy, with nothing checked out, then copies in each path of brought from the source's own
// working tree: what a checkout never holds and a run needs, its installed packages and generated declarations. They
// are named one by one, never gathered, since the ignored files beside them hold secrets. A path written <path>=<place>
// is laid at place, for generated files the working tree keeps elsewhere than the commits name them.
func newLaidTree(source string, root string, brought []string) (laidTree, error) {
	tree := laidTree{source: source, root: root}
	if copyError := borrowRepository(source, root); copyError != nil {
		return laidTree{}, copyError
	}
	for _, each := range brought {
		path, place, isMoved := strings.Cut(each, "=")
		if !isMoved {
			place = path
		}
		if !filepath.IsLocal(path) || !filepath.IsLocal(place) {
			return laidTree{}, fmt.Errorf("--bring %s: a path inside the repository is needed", each)
		}
		if linkError := errors.Join(refuseLink(source, path, false), refuseLink(root, place, true)); linkError != nil {
			return laidTree{}, fmt.Errorf("--bring %s: %w", each, linkError)
		}
		destination := filepath.Join(root, place)
		// cp writes inside a folder that is there already, where a name can be a link that nothing here looked at.
		if _, statError := os.Lstat(destination); !errors.Is(statError, fs.ErrNotExist) {
			return laidTree{}, fmt.Errorf("--bring %s: %s is there already, or can't be read: %w", each, destination,
				errors.Join(statError, fs.ErrExist))
		}
		if makeError := os.MkdirAll(filepath.Dir(destination), 0o755); makeError != nil {
			return laidTree{}, makeError
		}
		if copyError := copyPath(filepath.Join(source, path), destination); copyError != nil {
			return laidTree{}, copyError
		}
	}
	return tree, nil
}

// refuseLink refuses path under root when it is a symbolic link, or, with throughout, when any folder on the way to it
// is one: writing there would write wherever the link leads, the source repository included. Whatever isn't there yet
// is no link.
func refuseLink(root string, path string, throughout bool) error {
	for place := filepath.Clean(path); place != "."; place = filepath.Dir(place) {
		information, statError := os.Lstat(filepath.Join(root, place))
		if statError != nil && !errors.Is(statError, fs.ErrNotExist) {
			return statError
		}
		if statError == nil && information.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link, and what is brought is never written through one",
				filepath.Join(root, place))
		}
		if !throughout {
			return nil
		}
	}
	return nil
}

// borrowRepository makes destination a repository of its own that reads source's objects where they are, so a copy of a
// large history costs nothing.
func borrowRepository(source string, destination string) error {
	_, cloneError := gitOutput(".", "clone", "--quiet", "--shared", "--no-checkout", source, destination)
	return cloneError
}

// copyPath copies source, a file or a folder, to destination, sharing its blocks where the file system can, so a
// folder of installed packages takes no space of its own.
func copyPath(source string, destination string) error {
	arguments := []string{"-R", "--reflink=auto", source, destination}
	if runtime.GOOS == "darwin" {
		arguments = []string{"-cR", source, destination}
	}
	output, copyError := exec.Command("cp", arguments...).CombinedOutput()
	if copyError != nil {
		return fmt.Errorf("copying %s to %s: %w: %s", source, destination, copyError, strings.TrimSpace(string(output)))
	}
	return nil
}

// errorSubmoduleMissing marks a commit whose submodule's commit the source checkout doesn't hold, so its tree can't be
// laid whole.
var errorSubmoduleMissing = errors.New("a submodule's commit is not in the source checkout")

// lay checks commit out, its submodules at the commits it pins, each from the source's own checkout of it.
func (tree laidTree) lay(commit string) error {
	return layRepository(tree.source, tree.root, commit)
}

// errorNotPrepared marks a commit at which the prepare command failed, so its tree lacks what a run needs.
var errorNotPrepared = errors.New("the prepare command failed")

// layPrepared lays commit, runs the prepare command over it, and lays it again, so what the command wrote over a file
// the commit holds is put back and only files the commit doesn't hold are left. A later lay of the same commit then
// finds the tree as every run of the step did.
func (tree laidTree) layPrepared(commit string) error {
	if layError := tree.lay(commit); layError != nil || tree.prepare == "" {
		return layError
	}
	command := exec.Command("sh", "-c", tree.prepare)
	command.Dir, command.Env = tree.root, runEnvironment(tree.root)
	if output, runError := command.CombinedOutput(); runError != nil {
		return fmt.Errorf("%w: %s: %w: %s", errorNotPrepared, tree.prepare, runError,
			strings.TrimSpace(string(output)))
	}
	return tree.lay(commit)
}

// layRepository checks commit out of source into root and then each submodule the commit pins, at every depth.
func layRepository(source string, root string, commit string) error {
	if _, checkoutError := gitOutput(root, "checkout", "--quiet", "--force", "--detach", commit); checkoutError != nil {
		return checkoutError
	}
	listing, listError := gitOutput(root, "ls-files", "--stage")
	if listError != nil {
		return listError
	}
	for line := range strings.Lines(listing) {
		entry, path, _ := strings.Cut(strings.TrimRight(line, "\n"), "\t")
		fields := strings.Fields(entry)
		if len(fields) != 3 || fields[0] != "160000" {
			continue
		}
		pinned, submodule, copied := fields[1], filepath.Join(source, path), filepath.Join(root, path)
		if _, heldError := gitOutput(submodule, "cat-file", "-e", pinned+"^{commit}"); heldError != nil {
			return fmt.Errorf("%w: %s at %s: %w", errorSubmoduleMissing, path, shortCommit(pinned), heldError)
		}
		_, statError := os.Lstat(filepath.Join(copied, ".git"))
		if errors.Is(statError, fs.ErrNotExist) {
			if borrowError := borrowRepository(submodule, copied); borrowError != nil {
				return borrowError
			}
		} else if statError != nil {
			return statError
		}
		if layError := layRepository(submodule, copied, pinned); layError != nil {
			return layError
		}
	}
	return nil
}

// cacheFolders are the `.cache` folders in the tree, which hold everything cohere keeps between runs there: the
// root's, each project's and each nested repository's. Installed packages and git's own folders are passed over.
func (tree laidTree) cacheFolders() ([]string, error) {
	found := []string{}
	walkError := filepath.WalkDir(tree.root, func(path string, entry fs.DirEntry, entryError error) error {
		if entryError != nil {
			return entryError
		}
		if !entry.IsDir() {
			return nil
		}
		switch entry.Name() {
		case ".git", "node_modules":
			return fs.SkipDir
		case ".cache":
			found = append(found, path)
			return fs.SkipDir
		}
		return nil
	})
	return found, walkError
}
