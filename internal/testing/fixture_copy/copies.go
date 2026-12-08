package fixture_copy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// copies holds the copies of one process, or of one test of this package, which hands it a temporary folder of its
// own.
type copies struct {
	// temporary is the folder the copies' root is made in, os.TempDir's when empty.
	temporary string

	mutex sync.Mutex
	// root is the folder every copy is made under, resolved through its links, and empty until the first Of.
	root string
	// bySource is each source folder's copy, keyed by the source's absolute path.
	bySource map[string]*sourceCopy
}

// sourceCopy is one source folder's copy, made once.
type sourceCopy struct {
	once        sync.Once
	source      string
	destination string
	copyError   error
}

// of is Of for these copies.
func (held *copies) of(source string) (string, error) {
	absolute, absoluteError := filepath.Abs(source)
	if absoluteError != nil {
		return "", fmt.Errorf("naming the fixture folder %s absolutely: %w", source, absoluteError)
	}
	made, entryError := held.entry(absolute)
	if entryError != nil {
		return "", entryError
	}
	made.once.Do(func() {
		made.copyError = copyProtected(made.source, made.destination)
	})
	if made.copyError != nil {
		return "", made.copyError
	}
	return made.destination, nil
}

// entry is source's copy, held and placed but not yet made, the copies' root made first if this is the first
// (makeRoot).
func (held *copies) entry(source string) (*sourceCopy, error) {
	held.mutex.Lock()
	defer held.mutex.Unlock()
	if made, found := held.bySource[source]; found {
		return made, nil
	}
	if held.root == "" {
		if rootError := held.makeRoot(); rootError != nil {
			return nil, rootError
		}
	}
	// Each copy sits in a numbered folder of its own, under the source's own name, so two sources named alike, every
	// package's testdata, never meet.
	numbered := filepath.Join(held.root, fmt.Sprint(len(held.bySource)+1))
	made := &sourceCopy{source: source, destination: filepath.Join(numbered, filepath.Base(source))}
	held.bySource[source] = made
	return made, nil
}

// makeRoot makes the folder every copy goes under, for the first Of, and never before: every test package's TestMain
// calls Remove, and most never copy, so a process that copies nothing makes, stats and reads nothing here. The caller
// holds the mutex.
func (held *copies) makeRoot() error {
	created, createError := os.MkdirTemp(held.temporary, "cohere-fixture-copies-")
	if createError != nil {
		return fmt.Errorf("making the folder for fixture copies: %w", createError)
	}
	// macOS's temporary folder sits under /var, a link to /private/var, and the loader names every file by its resolved
	// path, so the copy is named resolved too, as the tests compute paths from it.
	resolved, resolveError := filepath.EvalSymlinks(created)
	if resolveError != nil {
		// Ignored: the folder was just made empty, and the error that matters is the one returned.
		_ = os.Remove(created)
		return fmt.Errorf("resolving the folder for fixture copies %s: %w", created, resolveError)
	}
	held.root = resolved
	held.bySource = map[string]*sourceCopy{}
	return nil
}

// remove is Remove for these copies. With no copy made, it touches nothing on the disk.
func (held *copies) remove() error {
	held.mutex.Lock()
	defer held.mutex.Unlock()
	if held.root == "" {
		return nil
	}
	if writableError := giveWriteBack(held.root); writableError != nil {
		return writableError
	}
	if removeError := os.RemoveAll(held.root); removeError != nil {
		return fmt.Errorf("removing the fixture copies under %s: %w", held.root, removeError)
	}
	held.root = ""
	held.bySource = nil
	return nil
}

// sourceOf is SourceOf for these copies.
func (held *copies) sourceOf(path string) (string, bool) {
	held.mutex.Lock()
	defer held.mutex.Unlock()
	for _, made := range held.bySource {
		relative, relativeError := filepath.Rel(made.destination, path)
		if relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		return filepath.Join(made.source, relative), true
	}
	return "", false
}
