package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// laidTree is a repository's tree in a folder of the command's own, moved from commit to commit. The source repository
// is read and never written: the copy borrows its objects, and checks out into its own folder.
type laidTree struct {
	// source is the repository the commits are read from.
	source string
	// root is the folder the tree is laid in.
	root string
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
		if makeError := os.MkdirAll(filepath.Dir(destination), 0o755); makeError != nil {
			return laidTree{}, makeError
		}
		if copyError := copyPath(filepath.Join(source, path), destination); copyError != nil {
			return laidTree{}, fmt.Errorf("--bring %s: %w", each, copyError)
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

// copyPath copies source, a file or a folder, to destination, times and all, since cohere's caches read them. It shares
// its blocks where the file system can, so a folder of installed packages takes no space of its own.
//
// A sandbox can refuse the clone that shares them, as an integrate job's does ("clonefile failed: Operation not
// permitted", J-q6bzrj7), and gets a plain copy, whatever the clone left taken out first. So a destination that is
// there already is refused: nothing but this copy's own is ever taken out, and cp would write inside a folder there,
// where a name can be a link.
func copyPath(source string, destination string) error {
	if _, statError := os.Lstat(destination); !errors.Is(statError, fs.ErrNotExist) {
		return fmt.Errorf("%s is there already, or can't be read: %w", destination,
			errors.Join(statError, fs.ErrExist))
	}
	attempts := [][]string{{"-Rp", "--reflink=auto"}}
	if runtime.GOOS == "darwin" {
		attempts = [][]string{{"-cR"}, {"-Rp"}}
	}
	failures := []error{}
	for _, flags := range attempts {
		output, copyError := exec.Command("cp", append(flags, source, destination)...).CombinedOutput()
		if copyError == nil {
			return nil
		}
		failures = append(failures, fmt.Errorf("cp %s: %w: %s", strings.Join(flags, " "), copyError,
			strings.TrimSpace(string(output))))
		if removeError := os.RemoveAll(destination); removeError != nil {
			return errors.Join(append(failures, removeError)...)
		}
	}
	return fmt.Errorf("copying %s to %s: %w", source, destination, errors.Join(failures...))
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

// prepare runs command, a shell command, over the tree, which holds a commit, and returns every file the commit
// doesn't: what the command made, for a run that needs generated files such as a framework's route types, and what was
// brought. Installed packages are passed over, and so is what it makes inside a submodule, which git lists apart.
func (tree laidTree) prepare(command string) ([]string, error) {
	preparing := exec.Command("sh", "-c", command)
	preparing.Dir, preparing.Env = tree.root, runEnvironment(tree.root)
	if output, runError := preparing.CombinedOutput(); runError != nil {
		return nil, fmt.Errorf("%w: %s: %w: %s", errorNotPrepared, command, runError,
			strings.TrimSpace(string(output)))
	}
	listed, listError := gitOutput(tree.root, "ls-files", "--others", "--exclude=node_modules", "-z")
	if listError != nil {
		return nil, listError
	}
	return strings.FieldsFunc(listed, func(letter rune) bool { return letter == 0 }), nil
}

// take lays each file of made over the tree from the one it was made in, and takes out each of gone. A file that holds
// the same already is left alone: cohere knows a file by when it changed as well as by its bytes, so one made again at
// every commit would look like an edit, and hide a whole replay that should have noticed the commit's.
func (tree laidTree) take(from laidTree, made []string, gone []string) error {
	for _, path := range slices.Concat(made, gone) {
		if linkError := refuseLink(tree.root, filepath.Dir(path), true); linkError != nil {
			return linkError
		}
	}
	for _, path := range gone {
		if removeError := os.Remove(filepath.Join(tree.root, path)); removeError != nil &&
			!errors.Is(removeError, fs.ErrNotExist) {
			return removeError
		}
	}
	for _, path := range made {
		target, linkError := os.Readlink(filepath.Join(from.root, path))
		if linkError == nil {
			if writeError := writePlanted(tree.root, path+" -> "+target, nil); writeError != nil {
				return writeError
			}
			continue
		}
		contents, readError := os.ReadFile(filepath.Join(from.root, path))
		if readError != nil {
			return readError
		}
		if writeError := writePlanted(tree.root, path, contents); writeError != nil {
			return writeError
		}
	}
	return nil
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
