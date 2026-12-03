// Package package_walk is go's walk for the packages of a pattern's `/...` below a root, with go's own rule for what it
// leaves out, and what decides which directories a workspace holds: each go.mod the walk reaches and each module file
// of the workspace. Every reader that keys by package directory reads this one walk, so the directories it keys are
// the ones go itself would look in.
package package_walk

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// Skips reports whether go's walk for a pattern's packages leaves out a directory named name, and everything below
// it: a name that starts with a dot or an underscore, and testdata. It is go's own rule, read in go1.27.0's
// cmd/go/internal/modload/search.go:105 (walkPkgs) and :234 (walkFromIndex), and cmd/go/internal/search/search.go:151.
func Skips(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata"
}

// Directories is every directory below root that go would look in for a package matching root's `/...`: it leaves
// out what go leaves out, a directory whose name starts with a dot or an underscore, testdata, and one that holds a
// module of its own, and, as go does, it never follows a symbolic link, which its directory's entries name. It reports
// whether it walked all of it.
func Directories(root string) ([]string, bool) {
	var directories []string
	whole := true
	walkError := filepath.WalkDir(root, func(walked string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			whole = false
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		if walked != root {
			if Skips(entry.Name()) {
				return filepath.SkipDir
			}
			if _, moduleError := os.Stat(filepath.Join(walked, "go.mod")); moduleError == nil {
				return filepath.SkipDir
			}
		}
		directories = append(directories, walked)
		return nil
	})
	return directories, whole && walkError == nil
}

// ModulesBelow are the slash paths below root of every go.mod in a directory go's walk enters, sorted: it leaves out
// what that walk leaves out (Skips), a directory whose name starts with a dot or an underscore and testdata, and, as go
// does, never follows a symbolic link. Unlike go's walk it goes on below a nested module, whose own nested modules
// decide which of its files a reader reads once it is no module. Anything below root it cannot read is an error.
func ModulesBelow(root string) ([]string, error) {
	var modules []string
	walkError := filepath.WalkDir(root, func(walked string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() && walked != root && Skips(entry.Name()) {
			return filepath.SkipDir
		}
		if entry.Name() == "go.mod" && entry.Type().IsRegular() {
			modules = append(modules, rootRelative(root, walked))
		}
		return nil
	})
	if walkError != nil {
		return nil, fmt.Errorf("walking %s for its go.mod files: %w", root, walkError)
	}
	slices.Sort(modules)
	return modules, nil
}

// MembershipLines are a line for each file that decides which of workspace's Go files a reader reads, and under which
// module versions: go.work and go.work.sum at its root, the go.mod and go.sum of every module it holds, its own, those
// it uses in a submodule and those it replaces a module with, every other go.mod below its root that go's walk reaches
// (ModulesBelow), since a module of its own is where that walk stops, and Cohere.jsonc at its root, whose targets the
// builds read. Each is `membership `, the file's slash path below the root, and the sha256 of its bytes in lowercase
// hex, or `absent`, so a verdict judged under one membership never replays under another: a go.work that comes to use
// a module, or a nested go.mod deleted, judges the files it brings in afresh, never replaying a pass from when no
// reader read them (#8036dsv). Named below the root, so a tree laid at another path keys alike. A file that is there
// and cannot be read is an error.
func MembershipLines(workspace project.Workspace) ([]string, error) {
	files := []string{"go.work", "go.work.sum", "Cohere.jsonc"}
	moduleDirectories := []string{}
	for _, module := range workspace.Modules {
		moduleDirectories = append(moduleDirectories, module.Directory)
	}
	for _, directory := range slices.Concat(moduleDirectories, workspace.InSubmodule, workspace.Replaced) {
		files = append(files, path.Join(directory, "go.mod"), path.Join(directory, "go.sum"))
	}
	modules, modulesError := ModulesBelow(workspace.Root)
	if modulesError != nil {
		return nil, modulesError
	}
	for _, file := range modules {
		// A module the workspace holds is listed above already, by its go.mod and its go.sum.
		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	lines := make([]string, 0, len(files))
	for _, file := range files {
		digest, absent, digestError := fileDigest(filepath.Join(workspace.Root, filepath.FromSlash(file)))
		switch {
		case digestError != nil:
			return nil, fmt.Errorf("reading %s for its membership line: %w", file, digestError)
		case absent:
			lines = append(lines, "membership "+file+" absent")
		default:
			lines = append(lines, "membership "+file+" "+hex.EncodeToString(digest[:]))
		}
	}
	return lines, nil
}

// fileDigest is the sha256 of one file's bytes, read from disk. It reports whether the file is absent, which is read
// as absent, and an error for a file that is there and cannot be read.
func fileDigest(file string) ([sha256.Size]byte, bool, error) {
	contents, readError := os.ReadFile(file)
	if errors.Is(readError, fs.ErrNotExist) {
		return [sha256.Size]byte{}, true, nil
	}
	if readError != nil {
		return [sha256.Size]byte{}, false, readError
	}
	return sha256.Sum256(contents), false, nil
}

// rootRelative is walked below root as a slash path, `.` for root itself.
func rootRelative(root string, walked string) string {
	if walked == root {
		return "."
	}
	return filepath.ToSlash(strings.TrimPrefix(walked, root+string(filepath.Separator)))
}
