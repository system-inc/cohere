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

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Skips reports whether go's walk for a pattern's packages leaves out a directory named name, and everything below
// it: a name that starts with a dot or an underscore, and testdata. It is go's own rule, read in go1.27.0's
// cmd/go/internal/modload/search.go:105 (walkPkgs) and :234 (walkFromIndex), and cmd/go/internal/search/search.go:151.
func Skips(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata"
}

// SkipsTop reports whether go matches nothing from the pattern `tree/...`, tree a slash-separated directory, for the
// name tree ends in: its walk of a directory pattern leaves out the top as it does any other (Skips), but for `.` and
// `..` (go1.27.4's cmd/go/internal/search/search.go:372). A module's path is walked from the module's root whatever its
// directory is named.
func SkipsTop(tree string) bool {
	name := path.Base(path.Clean(filepath.ToSlash(tree)))
	return name != "." && name != ".." && Skips(name)
}

// Directories is every directory below root that go would look in for a package matching root's `/...`: it leaves
// out what go leaves out, a directory whose name starts with a dot or an underscore, testdata, and one that holds a
// module of its own, and, as go does, it never follows a symbolic link below root, which its directory's entries name,
// and follows root itself when it is one, as a go.work's use can be. Each is named below root as it was given, cleaned.
// It reports whether it walked all of it.
func Directories(root string) ([]string, bool) {
	var directories []string
	whole := true
	cleaned := filepath.Clean(root)
	walkError := filepath.WalkDir(FollowedRoot(root), func(walked string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			whole = false
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		directory := filepath.Clean(walked)
		if directory != cleaned {
			if Skips(entry.Name()) {
				return filepath.SkipDir
			}
			if _, moduleError := os.Stat(filepath.Join(directory, "go.mod")); moduleError == nil {
				return filepath.SkipDir
			}
		}
		directories = append(directories, directory)
		return nil
	})
	return directories, whole && walkError == nil
}

// FollowedRoot is root spelled as go hands a module's root to its own walk, ended by a separator, so a root that is a
// symbolic link is walked where it leads (go1.27.4's cmd/go/internal/modload/search.go:83, go.dev/issue/50807). A walk
// of it names the root itself with the separator and everything below it without.
func FollowedRoot(root string) string {
	cleaned := filepath.Clean(root)
	if strings.HasSuffix(cleaned, string(filepath.Separator)) {
		return cleaned
	}
	return cleaned + string(filepath.Separator)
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

// MembershipLines are a line for each file that decides which of the Go files of the workspace at root a reader reads,
// and under which module versions: go.work and go.work.sum at root, the go.mod and go.sum of each of moduleDirectories,
// every module it holds (project.Workspace.ModuleDirectories), every other go.mod below root that go's walk reaches
// (ModulesBelow), since a module of its own is where that walk stops, and Cohere.ts at root, whose targets the
// builds read. Each is `membership `, the file's slash path below the root, and the sha256 of its bytes in lowercase
// hex, or `absent`, so a verdict judged under one membership never replays under another: a go.work that comes to use a
// module, or a nested go.mod deleted, judges the files it brings in afresh, never replaying a pass from when no reader
// read them (#8036dsv). Named below the root, so a tree copied to another path keys alike. A file that is there and
// cannot be read is an error. It takes the directories rather than a project.Workspace so it links nothing that runs
// git, since load links it and every test binary that links load would then need git sealed.
func MembershipLines(root string, moduleDirectories []string) ([]string, error) {
	files := slices.Concat([]string{"go.work", "go.work.sum"}, settings_file.FileNames)
	for _, directory := range moduleDirectories {
		files = append(files, path.Join(directory, "go.mod"), path.Join(directory, "go.sum"))
	}
	modules, modulesError := ModulesBelow(root)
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
		digest, absent, digestError := fileDigest(filepath.Join(root, filepath.FromSlash(file)))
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
