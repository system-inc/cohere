package project

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/go_directories"
	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// FlagsOverlay is the overlay a run's go flags name with `-overlay` (#b5shc3f), the general form of a placed package:
// go reads each of its virtual files at a name no disk holds, from its replacement's bytes, as a placed package's load
// reads each placed file.
type FlagsOverlay struct {
	// File is the overlay file `-overlay` names, absolute.
	File string

	// Files are its virtual files that a module of the workspace holds where go's walk of ./... reads them, sorted by
	// their virtual names, each with its replacement's path on the disk: the census's members of the overlay.
	Files []PlacedFile

	// Outside are its entries for a file on the disk outside the workspace's modules, a dependency's, a replace
	// directive's module's or the toolchain's, sorted by Virtual, the file on the disk, each with Real its replacement,
	// or "" where the entry deletes it: go compiles their bytes, or none, where the load parses the disk's (#81c012z).
	Outside []PlacedFile
}

// ReadFlagsOverlay reads the overlay goFlags name, the run's `GOFLAGS`, for census, the workspace's, and returns census
// with each of its virtual files a member (#b5shc3f): counted at its replacement's path, judged from that file's bytes
// and named there by every record, as a placed file is. A virtual file is a member where the census's walk would have
// counted a file at its name: below an owned module, in no directory the walk never enters, named as go reads source.
// One below a repository of its own is excluded as in one, and one the ignore entries match at its virtual name as
// they exclude any; git judges no virtual name, which no index tracks and no ignore file is written for. A relative
// path, the flag's or the overlay's, is go's, from root, where every go command of the run starts.
//
// It refuses an overlay whose file cannot be read, a replacement the census counts where it stands, which would be
// judged twice, an entry that replaces a file on the disk, whose disk bytes the census already counts, and a
// replacement whose name means another thing to go/build than its virtual name does (load/build.NameMeaning): go list
// judges a member at its virtual name, and the run judges it, its constraints and whether it is a test, at its own. It
// refuses a replacement that imports "C" too: the cgo tool's outputs name the file at its virtual name in their //line
// directives, which nothing maps back. An entry outside the workspace's modules that replaces or deletes a file on the
// disk is kept in Outside, for the run to name; one outside them for a name no disk holds is go's alone. An entry that
// deletes a file, with no replacement, adds no member. No overlay is the census as it is, and a FlagsOverlay of no
// File.
func ReadFlagsOverlay(
	root string, goFlags []string, census Census, ignores settings_file.IgnoreScope,
) (Census, FlagsOverlay, error) {
	var overlay FlagsOverlay
	for _, flag := range goFlags {
		if name, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "="); name == "overlay" && value != "" {
			overlay.File = fromRoot(root, value)
		}
	}
	if overlay.File == "" {
		return census, overlay, nil
	}
	contents, readError := os.ReadFile(overlay.File)
	if readError != nil {
		return Census{}, FlagsOverlay{}, fmt.Errorf("reading the overlay the go flags name: %w", readError)
	}
	var decoded struct {
		Replace map[string]string
	}
	if decodeError := json.Unmarshal(contents, &decoded); decodeError != nil {
		return Census{}, FlagsOverlay{}, fmt.Errorf("reading the overlay %s the go flags name: %w", overlay.File,
			decodeError)
	}
	counted := map[string]bool{}
	for _, file := range census.Files {
		counted[file] = true
	}
	// Cloned before a member joins them, so the census handed in, which other readers may hold, never moves.
	census.Files, census.Ours = slices.Clone(census.Files), slices.Clone(census.Ours)
	census.Excluded = slices.Clone(census.Excluded)
	for _, virtual := range slices.Sorted(maps.Keys(decoded.Replace)) {
		replacement := decoded.Replace[virtual]
		// Both read in the root's resolved form (resolvedForm), and a deleting entry has no replacement.
		file := PlacedFile{Virtual: resolvedForm(fromRoot(root, virtual))}
		if replacement != "" {
			file.Real = resolvedForm(fromRoot(root, replacement))
		}
		module, holds := holdingModule(root, census.Modules, file.Virtual)
		if !holds {
			// Outside the workspace's modules, in a dependency, a module a replace directive names or the toolchain's
			// source, an entry for a file on the disk makes go compile other bytes for it, or none, where the load
			// parses the disk's: kept, so the run names it and its inputs hold it. One for a name no disk holds is
			// go's alone.
			if _, statError := os.Lstat(file.Virtual); !errors.Is(statError, fs.ErrNotExist) {
				overlay.Outside = append(overlay.Outside, file)
			}
			continue
		}
		if replacement == "" {
			continue
		}
		directives, directivesError := readIgnoreDirectives(module)
		if directivesError != nil {
			return Census{}, FlagsOverlay{}, directivesError
		}
		role := walkedRole(module, file.Virtual, directives)
		if role == go_directories.NotPartOfModule || !go_directories.ReadsSource(filepath.Base(file.Virtual)) {
			continue
		}
		if _, statError := os.Lstat(file.Virtual); !errors.Is(statError, fs.ErrNotExist) {
			return Census{}, FlagsOverlay{}, fmt.Errorf("the overlay %s the go flags name replaces %s, a file on the "+
				"disk whose own bytes the census counts: cohere-go checks the files an overlay adds, so give it a "+
				"name no file holds", overlay.File, file.Virtual)
		}
		if counted[file.Real] {
			return Census{}, FlagsOverlay{}, fmt.Errorf("the overlay %s the go flags name places %s at %s, and the "+
				"census counts it already, where it stands or at another virtual name, so it would be judged twice: "+
				"replace with a file outside the workspace's packages, each once", overlay.File, file.Real,
				file.Virtual)
		}
		realMeaning := copiedbuild.NameMeaning(filepath.Base(file.Real))
		virtualMeaning := copiedbuild.NameMeaning(filepath.Base(file.Virtual))
		if realMeaning != virtualMeaning {
			return Census{}, FlagsOverlay{}, fmt.Errorf("the overlay %s the go flags name places %s at %s, and the "+
				"two names mean %q and %q to go/build, which reads the virtual one where cohere-go judges the other: "+
				"give them one meaning", overlay.File, file.Real, file.Virtual, realMeaning, virtualMeaning)
		}
		// A replacement that cannot be read is the census's to name as unreadable, which a run reads as a gap.
		if contents, readError := os.ReadFile(file.Real); readError == nil && importsC(file.Real, contents) {
			return Census{}, FlagsOverlay{}, fmt.Errorf("the overlay %s the go flags name places %s at %s, which "+
				"imports \"C\": the cgo tool's //line directives name the virtual file, which cohere-go does not map "+
				"back to the replacement, so a cgo file behind an overlay is not supported", overlay.File, file.Real,
				file.Virtual)
		}
		counted[file.Real] = true
		overlay.Files = append(overlay.Files, file)
		census.Files = append(census.Files, file.Real)
		switch entry, ignored := ignores.Matching(file.Virtual, false); {
		case role == go_directories.RepositoryOfItsOwn:
			census.Excluded = append(census.Excluded, Exclusion{File: file.Real, Reason: InRepositoryOfItsOwn})
		case ignored:
			census.Excluded = append(census.Excluded, Exclusion{File: file.Real, Reason: IgnoredReason(entry.Kind),
				Source: ignoreSource(root, cmp.Or(entry.File, ignores.File), entry.Pattern)})
		default:
			census.Ours = append(census.Ours, file.Real)
		}
	}
	slices.Sort(census.Files)
	slices.Sort(census.Ours)
	slices.SortFunc(census.Excluded, func(left Exclusion, right Exclusion) int {
		return cmp.Compare(left.File, right.File)
	})
	return census, overlay, nil
}

// fromRoot is path, absolute and clean, read from root when it is relative.
func fromRoot(root string, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, path)
}

// resolvedForm is path with every link in its directory resolved, from the longest part of it on the disk, so a path
// the overlay spells through a link to the workspace, as go spells paths beneath a linked working directory, names the
// files the census, read from the root resolved, names (#81c012z). The file itself is never followed, and "" or a
// path no part of which resolves is kept as given.
func resolvedForm(path string) string {
	if path == "" {
		return path
	}
	directory, rest := filepath.Dir(path), filepath.Base(path)
	for {
		if resolved, resolveError := filepath.EvalSymlinks(directory); resolveError == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return path
		}
		directory, rest = parent, filepath.Join(filepath.Base(directory), rest)
	}
}

// holdingModule is the directory of the deepest of modules, below root, that holds file, as the walk counts a file
// under the module whose directory is nearest it, and whether any does.
func holdingModule(root string, modules []Module, file string) (string, bool) {
	holding := ""
	for _, module := range modules {
		directory := filepath.Join(root, filepath.FromSlash(module.Directory))
		if strings.HasPrefix(file, directory+string(filepath.Separator)) && len(directory) > len(holding) {
			holding = directory
		}
	}
	return holding, holding != ""
}

// walkedRole is what the census's walk of module makes of file's directory: NotPartOfModule when the walk never enters
// it or a directory above it, RepositoryOfItsOwn when one of them is a repository of its own, and PartOfModule
// otherwise, each directory judged by go_directories.RoleOf as the walk judges it, on the disk where it is there.
func walkedRole(module string, file string, directives []string) go_directories.Role {
	role := go_directories.PartOfModule
	relative, relativeError := filepath.Rel(module, filepath.Dir(file))
	if relativeError != nil || relative == "." {
		return role
	}
	segments := strings.Split(filepath.ToSlash(relative), "/")
	for index := range segments {
		moduleRelative := strings.Join(segments[:index+1], "/")
		directory := filepath.Join(module, filepath.FromSlash(moduleRelative))
		switch go_directories.RoleOf(moduleRelative, directives, func(name string) bool {
			_, statError := os.Lstat(filepath.Join(directory, name))
			return statError == nil
		}) {
		case go_directories.NotPartOfModule:
			return go_directories.NotPartOfModule
		case go_directories.RepositoryOfItsOwn:
			role = go_directories.RepositoryOfItsOwn
		}
	}
	return role
}
