package settings

import (
	"path/filepath"
	"strings"
)

// NestedRepository is a repository below the run's own whose settings govern its files (#r1wsj43): its own
// Cohere.ts, or cohere's defaults when it keeps none, never the run's file, which a nested repository inherits
// nothing of unless its own file extends it.
type NestedRepository struct {
	// Directory is the repository's root, absolute and clean.
	Directory string

	// SettingsFile is the settings file at Directory, absolute, there or not.
	SettingsFile string

	// Configuration is what SettingsFile, or cohere's defaults, load to, with Directory as its root.
	Configuration *Configuration

	// GovernsNoFile is whether no program file the run checks is the repository's own: it holds none, or the
	// repositories enclosing it ignore every one, and a repository nested in it holds some, or the project imports a
	// file of its own that the tsconfig doesn't name. It is loaded for its ignores alone, which reach the repositories
	// nested in it and the files imported, so it has no selectors to check against its files and no sets line to
	// print.
	GovernsNoFile bool
}

// repositoryDispatch is a run's configuration's per-file dispatch to its nested repositories, twin to the dispatch to
// the detected sets' variants: a file below a nested repository's root resolves through that repository's
// configuration, the innermost when one is nested in another. Matched by path prefix alone, so resolving stats nothing.
type repositoryDispatch struct {
	// repositories are outermost first: a repository inside another has the longer root, so sorting by length
	// puts every enclosing one before it.
	repositories []NestedRepository
}

// resolve is Resolve for a configuration with nested repositories. The ignores of every configuration enclosing the
// path are asked first, outermost first, so a parent's ignore wins: the parent decided not to check what it names,
// and a `check: 'Types'` there keeps the type check as it does for the parent's own files. Only then does the
// governing configuration resolve the path, its own ignores and detected sets included.
func (dispatch *repositoryDispatch) resolve(root *Configuration, path string) Resolved {
	absolute := root.absolutePath(path)
	if ignored := root.ignoredBy(absolute); ignored.Ignored {
		return ignored
	}
	var governing *NestedRepository
	for index := range dispatch.repositories {
		repository := &dispatch.repositories[index]
		if !isWithinDirectory(absolute, repository.Directory) {
			continue
		}
		if governing != nil {
			if ignored := governing.Configuration.ignoredBy(absolute); ignored.Ignored {
				return ignored
			}
		}
		governing = repository
	}
	if governing == nil {
		return root.resolveOwn(path)
	}
	resolved := governing.Configuration.resolveOwn(absolute)
	resolved.SettingsFile = governing.SettingsFile
	return resolved
}

// governing is the nested repository whose configuration governs path, the innermost holding it, or nil when the run's
// own configuration does, which is always so for a dispatch that is nil.
func (dispatch *repositoryDispatch) governing(root *Configuration, path string) *NestedRepository {
	if dispatch == nil {
		return nil
	}
	absolute := root.absolutePath(path)
	var governing *NestedRepository
	for index := range dispatch.repositories {
		if isWithinDirectory(absolute, dispatch.repositories[index].Directory) {
			governing = &dispatch.repositories[index]
		}
	}
	return governing
}

// isWithinDirectory reports whether path is directory or below it, both absolute and clean.
func isWithinDirectory(path string, directory string) bool {
	return path == directory || strings.HasPrefix(path, directory+string(filepath.Separator))
}
