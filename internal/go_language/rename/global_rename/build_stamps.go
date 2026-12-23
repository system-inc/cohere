package global_rename

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/gitignore"
)

// largestStampingFile is the most bytes a file is read at for what it stamps. Build files are written by hand.
const largestStampingFile = 1 << 20

// buildStamps is what the files of a repository give the linker to write into a program as it is built, a version most
// often: `-ldflags "-X path.name=value"` in a Makefile, a workflow, a script or a Go file, and a Bazel rule's x_defs.
// The linker says nothing of a name that isn't there, so a rename such a file doesn't follow builds a program without
// it. The path is often a variable of the file's own, so only the name is read.
//
// Not seen: a file larger than largestStampingFile, one git ignores, one of a repository nested in this one, a build
// kept somewhere else, and a name apart from its flag, as in a list a script makes flags of, or one a format fills in:
// "-X main.%s=%s".
type buildStamps struct {
	mutex sync.Mutex
	// files is the first file, by its path, that stamps each name.
	files map[string]string
	// unread is a folder or file that could not be read, or "".
	unread string
}

// stampingRoot is the repository that holds root, or root where none does. A repository at a person's home folder is of
// their settings and not of a program's, so it counts as none.
func stampingRoot(root string, home string) string {
	repository := gitignore.RepositoryOf(root)
	if repository == "" || home != "" && repository == filepath.Clean(home) {
		return root
	}
	return repository
}

// readBuildStamps reads every file git doesn't ignore in root's repository (stampingRoot).
func readBuildStamps(root string) *buildStamps {
	stamps := &buildStamps{files: map[string]string{}}
	home, homeError := os.UserHomeDir()
	if homeError != nil {
		home = ""
	}
	repository := stampingRoot(root, home)
	matcher, matcherError := gitignore.New(repository)
	if matcherError != nil {
		stamps.unread = repository
		return stamps
	}
	filenames := make(chan string)
	var group sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		group.Go(func() {
			for filename := range filenames {
				stamps.read(filename)
			}
		})
	}
	stamps.walk(matcher, filenames)
	close(filenames)
	group.Wait()
	return stamps
}

// walk sends each file at or below matcher's folder to filenames.
func (stamps *buildStamps) walk(matcher *gitignore.Matcher, filenames chan<- string) {
	directory := filepath.Join(matcher.Root(), filepath.FromSlash(matcher.Directory()))
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		stamps.noteUnread(directory, readError)
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		relative := strings.TrimPrefix(matcher.Directory()+"/"+name, "/")
		if name == ".git" || name == "node_modules" {
			continue
		}
		if isIgnored, _ := matcher.Ignored(relative, entry.IsDir()); isIgnored {
			continue
		}
		if !entry.IsDir() {
			filenames <- filepath.Join(directory, name)
			continue
		}
		entered, enterError := matcher.Enter(relative)
		if errors.Is(enterError, gitignore.ErrorNestedRepository) {
			continue
		}
		if enterError != nil {
			stamps.noteUnread(filepath.Join(directory, name), enterError)
			continue
		}
		stamps.walk(entered, filenames)
	}
}

// noteUnread keeps what could not be read, unless nothing is there.
func (stamps *buildStamps) noteUnread(path string, cause error) {
	stamps.mutex.Lock()
	defer stamps.mutex.Unlock()
	if !errors.Is(cause, fs.ErrNotExist) && (stamps.unread == "" || path < stamps.unread) {
		stamps.unread = path
	}
}

// read records the names filename stamps. A pipe or a socket is none, and reading one could wait forever.
func (stamps *buildStamps) read(filename string) {
	information, statError := os.Stat(filename)
	if statError != nil {
		stamps.noteUnread(filename, statError)
		return
	}
	if !information.Mode().IsRegular() || information.Size() > largestStampingFile {
		return
	}
	contents, readError := os.ReadFile(filename)
	if readError != nil {
		stamps.noteUnread(filename, readError)
		return
	}
	names := stampedNames(contents)
	if len(names) == 0 {
		return
	}
	stamps.mutex.Lock()
	defer stamps.mutex.Unlock()
	for _, name := range names {
		if first := stamps.files[name]; first == "" || filename < first {
			stamps.files[name] = filename
		}
	}
}

// identifier is a run of letters, digits and underscores that a name could be.
var identifier = regexp.MustCompile(`[\p{L}_][\p{L}\p{Nd}_]*`)

// stampedNames is each name contents gives the linker a value for: between a dot and an equals sign where it spells -X,
// or, where it spells Bazel's x_defs, before a quote and after one or a dot, since a rule names its own package's
// variable alone. An archive or a program, which hold a zero byte as no build file does, gives none.
func stampedNames(contents []byte) []string {
	isFlagged, isBazel := bytes.Contains(contents, []byte("-X")), bytes.Contains(contents, []byte("x_defs"))
	if bytes.IndexByte(contents, 0) >= 0 || !isFlagged && !isBazel {
		return nil
	}
	isQuote := func(character byte) bool { return character == '"' || character == '\'' }
	var names []string
	for _, place := range identifier.FindAllIndex(contents, -1) {
		if place[0] == 0 || place[1] == len(contents) {
			continue
		}
		before, after := contents[place[0]-1], contents[place[1]]
		if isFlagged && before == '.' && after == '=' ||
			isBazel && (before == '.' || isQuote(before)) && isQuote(after) {
			names = append(names, string(contents[place[0]:place[1]]))
		}
	}
	return names
}
