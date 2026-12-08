package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os/exec"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/steward-go/source/tree"
	"golang.org/x/mod/modfile"
)

// What a binary is built from is everything it links, not only its own command's directory (#ehjasc6). #j3bfnyt
// changed internal/go_language/project and left command/steward as it was, so a comparison of that directory alone
// read the two as one binary when they were not. The integrate job reads it so of the measured cohere: a merge that
// changes nothing it is built from builds main's binary, which is never timed again (integrate_job_run.go, #0g9pbgt).
//
// The inputs are read from git, at two revisions, without the go command: the imports of every package reached from
// the binary's command in our own modules, every file of each counted whatever its build tags, and the module and
// workspace files that pin the rest. A binary whose inputs differ in any of them is not the same. One that can't be
// read is not the same either, since only a binary shown the same is.

// buildModuleFiles pin what a binary links from outside our own modules, and how the workspace resolves.
var buildModuleFiles = []string{"go.mod", "go.sum", "go.work", "go.work.sum"}

// buildInputsDiffer names the first input of the binary built from start whose content differs between two
// revisions, from and to, or is empty when every one is the same: the module and workspace files, every directory of
// our own modules start's imports reach at either revision, and each of also, a path compared whole. Each directory
// is compared whole, its tests and subdirectories with it, unless builtOnly, when it is compared by what a build of it
// reads (builtInputs): a change to a test leaves the binary as it was. what names the binary in a reason the trees
// couldn't be read for, which counts as differing, since a binary that can't be shown the same is not.
func buildInputsDiffer(
	worktree string,
	from string,
	to string,
	start string,
	also []string,
	what string,
	builtOnly bool,
) string {
	froms, fromError := readTreeListing(worktree, from)
	tos, toError := readTreeListing(worktree, to)
	if fromError != nil || toError != nil {
		return "the tree " + what + " is built from, which could not be read"
	}
	for _, file := range slices.Concat(buildModuleFiles, also) {
		if froms.object(file) != tos.object(file) {
			return file
		}
	}
	reached := map[string]bool{}
	for _, listing := range []*treeListing{froms, tos} {
		directories, closureError := listing.importClosure(worktree, start)
		if closureError != nil {
			return "the packages " + what + " links, which could not be read: " + closureError.Error()
		}
		for _, directory := range directories {
			reached[directory] = true
		}
	}
	sorted := make([]string, 0, len(reached))
	for directory := range reached {
		sorted = append(sorted, directory)
	}
	sort.Strings(sorted)
	for _, directory := range sorted {
		if !builtOnly {
			if froms.object(directory) != tos.object(directory) {
				return directory
			}
			continue
		}
		fromInputs, fromError := froms.builtInputs(worktree, directory)
		toInputs, toError := tos.builtInputs(worktree, directory)
		if fromError != nil || toError != nil {
			return "what a build of " + directory + " reads, which could not be read"
		}
		if fromInputs != toInputs {
			return directory
		}
	}
	return ""
}

// builtInputs is what a build of directory's package reads at listing's revision, as one string: each file directly
// in it, by name and object, but its tests, and the whole of each path its Go files' `//go:embed` lines name, by the
// object of the path's first element, so an embedded file or directory that changed is a change. Its subdirectories
// are other packages, compared on their own when the build reaches them, or embedded, and named by an embed line.
func (listing *treeListing) builtInputs(worktree string, directory string) (string, error) {
	prefix := directory + "/"
	if directory == "." || directory == "" {
		prefix = ""
	}
	entries, sources := []string{}, map[string]string{}
	for entryPath, object := range listing.objects {
		name, inDirectory := strings.CutPrefix(entryPath, prefix)
		if !inDirectory || name == "" || strings.Contains(name, "/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if listing.holdsBelow(entryPath) {
			continue
		}
		entries = append(entries, name+" "+object)
		if strings.HasSuffix(name, ".go") {
			sources[name] = object
		}
	}
	contents, readError := listing.readObjects(worktree, slices.Collect(maps.Values(sources)))
	if readError != nil {
		return "", readError
	}
	for _, object := range sources {
		for line := range strings.SplitSeq(string(contents[object]), "\n") {
			patterns, isEmbed := strings.CutPrefix(strings.TrimSpace(line), "//go:embed ")
			if !isEmbed {
				continue
			}
			for _, pattern := range strings.Fields(patterns) {
				first, _, _ := strings.Cut(strings.TrimPrefix(strings.Trim(pattern, "\"`"), "all:"), "/")
				entries = append(entries, "embed "+first+" "+listing.object(path.Join(directory, first)))
			}
		}
	}
	sort.Strings(entries)
	return strings.Join(entries, "\n"), nil
}

// holdsBelow reports whether any path of listing lies under entryPath, which makes entryPath a directory. It is safe
// for readers at once: the set is made once, under directoriesOnce, and only read after (#d3d3d8v).
func (listing *treeListing) holdsBelow(entryPath string) bool {
	listing.directoriesOnce.Do(func() {
		directories := map[string]bool{}
		for candidate := range listing.objects {
			for parent := path.Dir(candidate); parent != "." && parent != "/" && !directories[parent]; parent =
				path.Dir(parent) {
				directories[parent] = true
			}
		}
		listing.directories = directories
	})
	return listing.directories[entryPath]
}

// readObjects is readObjects of objects, each read from git once for this listing and kept. It is safe for readers
// at once: the kept objects are read and written under readMutex, held across the read from git, so two readers
// asking for one object read it once (#d3d3d8v).
func (listing *treeListing) readObjects(worktree string, objects []string) (map[string][]byte, error) {
	listing.readMutex.Lock()
	defer listing.readMutex.Unlock()
	if listing.read == nil {
		listing.read = map[string][]byte{}
	}
	missing := []string{}
	for _, object := range objects {
		if _, kept := listing.read[object]; !kept {
			missing = append(missing, object)
		}
	}
	fresh, readError := readObjects(worktree, missing)
	if readError != nil {
		return nil, readError
	}
	maps.Copy(listing.read, fresh)
	contents := map[string][]byte{}
	for _, object := range objects {
		contents[object] = listing.read[object]
	}
	return contents, nil
}

// treeListing is one commit's tree: every path's object, a directory's tree, a file's blob and a submodule's
// commit, as `git ls-tree -r -t` reads them.
type treeListing struct {
	commit  string
	objects map[string]string
	// modes is every path's mode, a file's, an executable's, a link's, a directory's or a gitlink's, which with the
	// path says what names a tree holds apart from what its files say (wholeTreeKey).
	modes map[string]git_tree.Mode
	// directories is every path that holds another, made once when first asked (holdsBelow) under directoriesOnce,
	// and read every object this listing has read from git, by name, under readMutex, so a directory's files are read
	// once however often they are asked. A listing is read by tests and the job's readers at once, so neither memo is
	// written but under its guard (#d3d3d8v).
	directories     map[string]bool
	directoriesOnce sync.Once
	read            map[string][]byte
	readMutex       sync.Mutex
}

func readTreeListing(worktree string, revision string) (*treeListing, error) {
	commit, gitOutputError := gitOutput(worktree, "rev-parse", "--verify", "--quiet", revision+"^{commit}")
	if gitOutputError != nil {
		return nil, gitOutputError
	}
	listing, listError := gitOutput(worktree, "ls-tree", "-r", "-t", "-z", commit)
	if listError != nil {
		return nil, listError
	}
	entries, parseError := git_tree.ParseTreeListing([]byte(listing))
	if parseError != nil {
		return nil, parseError
	}
	objects, modes := map[string]string{"": commit}, map[string]git_tree.Mode{}
	for _, entry := range entries {
		objects[entry.Path] = entry.Object
		modes[entry.Path] = entry.Mode
	}
	return &treeListing{commit: commit, objects: objects, modes: modes}, nil
}

// treeEntries is every path of listing as steward-go's tree.ParseListing reads `git ls-tree -r -t`, its mode as ls-tree
// prints it and the type of object it names, in no order: what gotest.NamesJudged keys a reader's names part by
// (wholeTreeKey). The commit itself, which listing keeps under the empty path, is no path of the tree.
func (listing *treeListing) treeEntries() []tree.Entry {
	entries := make([]tree.Entry, 0, len(listing.objects))
	for entryPath, object := range listing.objects {
		if entryPath == "" {
			continue
		}
		kind := git_tree.Blob
		switch listing.modes[entryPath] {
		case git_tree.ModeTree:
			kind = git_tree.Tree
		case git_tree.ModeGitlink:
			kind = git_tree.Commit
		}
		entries = append(entries, tree.Entry{Mode: listing.modes[entryPath].String(), Type: string(kind),
			Object: object, Path: entryPath})
	}
	return entries
}

// object is a path's object, or, for a path inside a submodule, the submodule's commit, which is what decides
// its content; empty when the path is not in the tree at all.
func (listing *treeListing) object(entryPath string) string {
	for candidate := entryPath; candidate != "." && candidate != "/" && candidate != ""; candidate = path.Dir(
		candidate,
	) {
		if object, found := listing.objects[candidate]; found {
			if candidate == entryPath {
				return object
			}
			return "inside " + candidate + " at " + object
		}
	}
	return ""
}

// modules maps each of our modules' paths to its directory: the root's, and every one go.work uses.
func (listing *treeListing) modules(worktree string) (map[string]string, error) {
	directories := []string{"."}
	if object := listing.objects["go.work"]; object != "" {
		contents, readError := readObjects(worktree, []string{object})
		if readError != nil {
			return nil, readError
		}
		work, parseError := modfile.ParseWork("go.work", contents[object], nil)
		if parseError != nil {
			return nil, fmt.Errorf("reading go.work: %w", parseError)
		}
		for _, use := range work.Use {
			directories = append(directories, path.Clean(use.Path))
		}
	}
	files := map[string]string{}
	objects := []string{}
	for _, directory := range directories {
		object := listing.objects[path.Join(directory, "go.mod")]
		if object != "" {
			files[directory] = object
			objects = append(objects, object)
		}
	}
	contents, readError := readObjects(worktree, objects)
	if readError != nil {
		return nil, readError
	}
	modules := map[string]string{}
	for directory, object := range files {
		if modulePath := modfile.ModulePath(contents[object]); modulePath != "" {
			modules[modulePath] = directory
		}
	}
	return modules, nil
}

// importClosure is every directory of our own modules a package's imports reach from start, start included,
// reading each package's Go files that are not tests, whatever their build tags, so the set holds every file any
// build of the binary could link. A file that does not parse imports nothing; its directory is still compared whole.
func (listing *treeListing) importClosure(worktree string, start string) ([]string, error) {
	return listing.importClosureOf(worktree, []string{start}, false)
}

// importClosureOf is importClosure from every directory of starts, reading their tests' imports too when tests is
// set, as a `go test` of them builds them: every directory any of them reaches, starts included.
func (listing *treeListing) importClosureOf(worktree string, starts []string, tests bool) ([]string, error) {
	modules, modulesError := listing.modules(worktree)
	if modulesError != nil {
		return nil, modulesError
	}
	// Every Go file the closure reads is read in one batch first: one `git cat-file` a directory, at two revisions,
	// cost about 9 s on cohere's tree, nearly all of it starting processes.
	sources := []string{}
	for entryPath, object := range listing.objects {
		if strings.HasSuffix(entryPath, ".go") && (tests || !strings.HasSuffix(entryPath, "_test.go")) {
			sources = append(sources, object)
		}
	}
	if _, readError := listing.readObjects(worktree, sources); readError != nil {
		return nil, readError
	}
	seen, queue := map[string]bool{}, []string{}
	for _, start := range starts {
		if !seen[start] {
			seen[start] = true
			queue = append(queue, start)
		}
	}
	for len(queue) > 0 {
		directory := queue[0]
		queue = queue[1:]
		objects := []string{}
		prefix := directory + "/"
		for entryPath, object := range listing.objects {
			name, inDirectory := strings.CutPrefix(entryPath, prefix)
			if inDirectory && !strings.Contains(name, "/") && strings.HasSuffix(name, ".go") &&
				(tests || !strings.HasSuffix(name, "_test.go")) {
				objects = append(objects, object)
			}
		}
		contents, readError := listing.readObjects(worktree, objects)
		if readError != nil {
			return nil, readError
		}
		for _, object := range objects {
			file, parseError := parser.ParseFile(token.NewFileSet(), "", contents[object], parser.ImportsOnly)
			if parseError != nil {
				continue
			}
			for _, imported := range file.Imports {
				importPath, unquoteError := strconv.Unquote(imported.Path.Value)
				if unquoteError != nil {
					continue
				}
				reached, ours := ourDirectory(modules, importPath)
				if ours && !seen[reached] {
					seen[reached] = true
					queue = append(queue, reached)
				}
			}
		}
	}
	directories := make([]string, 0, len(seen))
	for directory := range seen {
		directories = append(directories, directory)
	}
	return directories, nil
}

// ourDirectory is the directory of an import path in one of our modules, by the longest module path that holds it.
func ourDirectory(modules map[string]string, importPath string) (string, bool) {
	longest := ""
	for modulePath := range modules {
		if (importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")) &&
			len(modulePath) > len(longest) {
			longest = modulePath
		}
	}
	if longest == "" {
		return "", false
	}
	return path.Join(modules[longest], strings.TrimPrefix(importPath, longest)), true
}

// readObjects reads objects by name, blobs or commits alike, through one `git cat-file --batch`, each as the object
// itself holds it: a commit's every parent line is kept, whatever a shallow history's edge hides from git log.
func readObjects(worktree string, objects []string) (map[string][]byte, error) {
	contents := map[string][]byte{}
	if len(objects) == 0 {
		return contents, nil
	}
	command := exec.Command("git", "cat-file", "--batch")
	command.Dir = worktree
	command.Stdin = strings.NewReader(strings.Join(objects, "\n") + "\n")
	output, outputError := command.Output()
	if outputError != nil {
		return nil, fmt.Errorf("git cat-file --batch: %w", outputError)
	}
	reader := bufio.NewReader(bytes.NewReader(output))
	for range objects {
		header, readError := reader.ReadString('\n')
		if readError != nil {
			return nil, fmt.Errorf("reading git cat-file's output: %w", readError)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			return nil, fmt.Errorf("git cat-file could not read %q", strings.TrimSpace(header))
		}
		size, sizeError := strconv.Atoi(fields[2])
		if sizeError != nil {
			return nil, fmt.Errorf("reading git cat-file's size in %q: %w", strings.TrimSpace(header), sizeError)
		}
		body := make([]byte, size+1)
		if _, readError := io.ReadFull(reader, body); readError != nil {
			return nil, fmt.Errorf("reading %s from git cat-file: %w", fields[0], readError)
		}
		contents[fields[0]] = body[:size]
	}
	return contents, nil
}
