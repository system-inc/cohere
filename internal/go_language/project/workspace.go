// Package project reads which modules a Go root owns and which `.go` files are ours, before anything is
// loaded. steward's landing gate and cohere-go both read it, so the two can never disagree about which
// modules a repository builds.
//
// A root is the directory of a go.work or of a go.mod. A go.work's modules are its use directives, read with
// the parser `go work edit` uses rather than by running go, so the land fixture's stand-in go doesn't answer
// for it. A module inside a submodule (a gitlink in the index, by rule, never by name) is not owned: its
// tests and its findings are its upstream's. Nor is a module copied into the tree whole and wired in by a
// directory replace in a module go.work uses: it is somebody else's code built as a dependency, so its tests
// are its upstream's too.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/go_language/package_walk"
)

// Module is one module a workspace owns: where it is, relative to the root and slash separated, and its
// module path. The root module's path is not read, since its pattern is ./... and needs none.
type Module struct {
	Directory string
	Path      string

	// ignoredByAnother is whether go would read its directory's pattern under another module's `ignore` lines, or
	// without its own (governedByAnother), so it is listed by its path.
	ignoredByAnother bool
}

// Workspace is what a root owns: its modules, the uses it leaves to a submodule's upstream, and the
// submodules themselves.
type Workspace struct {
	// Root is the absolute directory of the go.work or the go.mod.
	Root string

	Modules     []Module
	InSubmodule []string

	// Replaced are the directories inside Root that a module go.work uses replaces a module with, relative
	// to Root and slash separated. Each is a dependency vendored into the tree, built through the module that
	// replaces with it and never gated as one of the repository's own.
	Replaced []string

	// Submodules are the gitlinks of the index, relative to Root. Only a go.work root in a repository reads
	// them.
	Submodules []string

	// FromWorkspace is whether Root holds a go.work. Without one Root is a single module.
	FromWorkspace bool

	// reads is what the workspace was read through and its census is taken through, nil for one whose reads nobody
	// names (ReadWorkspaceThrough).
	reads *disk_reads.Reads
}

// ReadWorkspace reads the modules a root owns. Without a go.work it is the root module alone. A module
// the go.work does not use is not refused here: cohere-go reads it as a project of its own, and a gate
// that refuses one calls RefuseUnlistedModules too.
func ReadWorkspace(root string) (Workspace, error) {
	return ReadWorkspaceThrough(nil, root)
}

// ReadWorkspaceThrough is ReadWorkspace, it and the census taken of the workspace (TakeCensus) asking the disk through
// reads, so a run that may be replayed names every path they looked at. The index git lists the gitlinks from, in a
// process of its own, is named here for it.
func ReadWorkspaceThrough(reads *disk_reads.Reads, root string) (Workspace, error) {
	absoluteRoot, absoluteError := filepath.Abs(root)
	if absoluteError != nil {
		return Workspace{}, fmt.Errorf("resolving %s: %w", root, absoluteError)
	}
	contents, readError := reads.ReadFile(filepath.Join(absoluteRoot, "go.work"))
	if errors.Is(readError, fs.ErrNotExist) {
		return Workspace{Root: absoluteRoot, Modules: []Module{{Directory: "."}}, reads: reads}, nil
	}
	if readError != nil {
		return Workspace{}, readError
	}
	work, parseError := modfile.ParseWork("go.work", contents, nil)
	if parseError != nil {
		return Workspace{}, parseError
	}
	// A root in no repository has no index, so no gitlinks, as it has no ignore files for TakeCensus. Whether
	// there is one is decided by a `.git` at or above the root, never by reading git's error, so a repository
	// git cannot read still fails here.
	var links []string
	if repository := gitignore.RepositoryThrough(reads, absoluteRoot); repository != "" {
		nameIndex(reads, repository, absoluteRoot)
		indexLinks, linksError := gitlinks(absoluteRoot)
		if linksError != nil {
			return Workspace{}, linksError
		}
		links = indexLinks
	}

	covered := Workspace{Root: absoluteRoot, Submodules: links, FromWorkspace: true, reads: reads}
	// goMods are each module's go.mod as its path was read from, by the module's index, so its replaces are read from
	// the same bytes rather than the file again: nil for the root module, whose path is never read. Both reads were in
	// this call, which runs no go command and writes nothing; a go.mod a run's go list rewrites under -mod=mod is
	// rewritten by a load, after the workspace is read.
	var goMods [][]byte
	for _, use := range work.Use {
		directory := filepath.ToSlash(filepath.Clean(use.Path))
		if insideAny(directory, links) {
			covered.InSubmodule = append(covered.InSubmodule, directory)
			continue
		}
		module := Module{Directory: directory}
		var goMod []byte
		if directory != "." {
			read, goModError := reads.ReadFile(filepath.Join(absoluteRoot, directory, "go.mod"))
			if goModError != nil {
				return Workspace{}, fmt.Errorf("go.work uses %s: %w", directory, goModError)
			}
			goMod = read
			module.Path = modfile.ModulePath(goMod)
			if module.Path == "" {
				return Workspace{}, fmt.Errorf("go.work uses %s, whose go.mod names no module", directory)
			}
		}
		covered.Modules = append(covered.Modules, module)
		goMods = append(goMods, goMod)
	}
	for index, module := range covered.Modules {
		replaced, replacedError := replacedDirectories(reads, absoluteRoot, module.Directory, goMods[index])
		if replacedError != nil {
			return Workspace{}, replacedError
		}
		covered.Replaced = append(covered.Replaced, replaced...)
	}
	for index := range covered.Modules {
		governed, governedError := governedByAnother(reads, absoluteRoot, covered.Modules[index].Directory, work.Use)
		if governedError != nil {
			return Workspace{}, governedError
		}
		covered.Modules[index].ignoredByAnother = governed
	}
	return covered, nil
}

// governedByAnother reports whether go walks the pattern of the module in directory under another module's `ignore`
// lines. go reads the lines of one module for the whole walk, the last of uses that holds the directory (go1.27.4's
// cmd/go/internal/search/search.go:329), where a pattern by module path is walked under the module's own. It matters
// only where one of the two has such a line.
func governedByAnother(reads *disk_reads.Reads, root string, directory string, uses []*modfile.Use) (bool, error) {
	absolute := func(used string) string {
		if filepath.IsAbs(filepath.FromSlash(used)) {
			return filepath.Clean(filepath.FromSlash(used))
		}
		return filepath.Join(root, filepath.FromSlash(used))
	}
	module := absolute(directory)
	governing := module
	for _, use := range uses {
		holder := absolute(use.Path)
		relative, relativeError := filepath.Rel(holder, module)
		if relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			governing = holder
		}
	}
	if governing == module {
		return false, nil
	}
	for _, each := range []string{governing, module} {
		directives, directivesError := readIgnoreDirectives(reads, each)
		if directivesError != nil {
			return false, directivesError
		}
		if len(directives) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// replacedDirectories are the directories inside root that the go.mod in directory replaces a module with,
// relative to root and slash separated. Only a replace by a directory counts: one by a module and version
// names no directory of the tree, and one that resolves outside root is no module the walk would meet. The go.mod is
// read from goMod, the bytes the caller already read of it, or from the file when goMod is nil.
func replacedDirectories(
	reads *disk_reads.Reads, root string, directory string, goMod []byte,
) ([]string, error) {
	path := filepath.Join(root, filepath.FromSlash(directory), "go.mod")
	contents := goMod
	if contents == nil {
		read, readError := reads.ReadFile(path)
		if readError != nil {
			return nil, fmt.Errorf("reading the replaces of %s: %w", path, readError)
		}
		contents = read
	}
	parsed, parseError := modfile.Parse(path, contents, nil)
	if parseError != nil {
		return nil, fmt.Errorf("reading the replaces of %s: %w", path, parseError)
	}
	var replaced []string
	for _, replace := range parsed.Replace {
		if replace.New.Version != "" || !modfile.IsDirectoryPath(replace.New.Path) {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(directory), filepath.FromSlash(replace.New.Path))
		if filepath.IsAbs(replace.New.Path) {
			target = filepath.Clean(replace.New.Path)
		}
		relative, relativeError := filepath.Rel(root, target)
		if relativeError != nil || relative == ".." || strings.HasPrefix(relative, "../") {
			continue
		}
		replaced = append(replaced, filepath.ToSlash(relative))
	}
	return replaced, nil
}

// RefuseUnlistedModules walks the tree for go.mod files and refuses any that go.work doesn't use, that isn't
// inside a submodule and that no used module replaces a module with, naming each with the use line that would
// list it. A testdata directory holds
// fixtures, not modules, and a dot directory or .cache holds nothing the repository builds, so neither is
// walked; nor is a submodule, whose modules are its upstream's. A root without a go.work lists nothing, so
// it refuses nothing.
func (workspace Workspace) RefuseUnlistedModules() error {
	if !workspace.FromWorkspace {
		return nil
	}
	used := map[string]bool{}
	for _, module := range workspace.Modules {
		used[module.Directory] = true
	}
	for _, directory := range workspace.InSubmodule {
		used[directory] = true
	}
	// A vendored copy's own go.mod, and only that one: a go.mod elsewhere in the copy is still refused.
	for _, directory := range workspace.Replaced {
		used[directory] = true
	}
	var unlisted []string
	walkError := workspace.reads.WalkDirectory(workspace.Root, func(
		path string, entry fs.DirEntry, pathError error,
	) error {
		if pathError != nil {
			return pathError
		}
		relative, relativeError := filepath.Rel(workspace.Root, path)
		if relativeError != nil {
			return relativeError
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			name := entry.Name()
			if relative != "." &&
				(name == "testdata" || strings.HasPrefix(name, ".") || insideAny(relative, workspace.Submodules)) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() != "go.mod" {
			return nil
		}
		directory := filepath.ToSlash(filepath.Dir(relative))
		if !used[directory] {
			unlisted = append(unlisted, directory)
		}
		return nil
	})
	if walkError != nil {
		return walkError
	}
	if len(unlisted) == 0 {
		return nil
	}
	var message strings.Builder
	message.WriteString("go.work does not use every module in the tree, so a gate would leave these untested:")
	for _, directory := range unlisted {
		fmt.Fprintf(&message, "\n  %s/go.mod: add `./%s` to go.work's use", directory, directory)
	}
	return errors.New(message.String())
}

// Patterns are the package patterns one go invocation from the root takes to cover every owned module and no other:
// each module's directory with /..., the root's ./... among them. Go walks such a pattern from its directory and stops
// at the next go.mod. A module's path with /... reaches further: go matches it against every module of the build, so a
// dependency whose path is below the module's, as a shim replaced into the tree is, would be loaded as the project's
// own, where the census never walked it (#b4a5h7b).
//
// A module go wouldn't walk whole from its directory is named by its path all the same: one in a directory whose name
// go's walk leaves out, which it leaves out at a pattern's top too and never at a module's root, and one another
// module's `ignore` lines would govern (governedByAnother). The root module has no path here, and is always ./...
func (workspace Workspace) Patterns() []string {
	patterns := make([]string, 0, len(workspace.Modules))
	for _, module := range workspace.Modules {
		if module.Path != "" && (module.ignoredByAnother || package_walk.SkipsTop(module.Directory)) {
			patterns = append(patterns, module.Path+"/...")
			continue
		}
		patterns = append(patterns, directoryPattern(module.Directory))
	}
	return patterns
}

// directoryPattern is the pattern of every package in directory's module from it down, directory relative to the root
// go runs in, or absolute, and slash separated. Go reads a pattern as a directory only where it starts with a dot or
// is absolute, so a directory below the root is given its `./`.
func directoryPattern(directory string) string {
	switch {
	case directory == ".":
		return "./..."
	case filepath.IsAbs(directory) || strings.HasPrefix(directory, "../") || directory == "..":
		return directory + "/..."
	}
	return "./" + directory + "/..."
}

// Environment is what a go command run on the root adds to its environment. A module root runs with
// `GOWORK=off`: a go.work above it that does not use it would make go refuse the module, and one that does
// use it is never handed over as a root of its own. A workspace root needs nothing.
func (workspace Workspace) Environment() []string {
	if workspace.FromWorkspace {
		return nil
	}
	return []string{"GOWORK=off"}
}

// ModuleDirectories are the directory of every module the workspace holds, relative to the root and slash separated:
// those it owns, those it uses in a submodule, and those it replaces a module with.
func (workspace Workspace) ModuleDirectories() []string {
	directories := make([]string, 0, len(workspace.Modules)+len(workspace.InSubmodule)+len(workspace.Replaced))
	for _, module := range workspace.Modules {
		directories = append(directories, module.Directory)
	}
	directories = append(directories, workspace.InSubmodule...)
	return append(directories, workspace.Replaced...)
}

// insideAny reports whether directory is one of paths or inside one.
func insideAny(directory string, paths []string) bool {
	for _, path := range paths {
		if directory == path || strings.HasPrefix(directory, path+"/") {
			return true
		}
	}
	return false
}
