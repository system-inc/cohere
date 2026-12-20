package format_files

import (
	"path/filepath"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// ignoreLayer is one of the project's ignore lists after git's, and how its patterns are read.
type ignoreLayer struct {
	name string

	// lines, when set, is the format ignore list: lines of an ignore file, read with git's syntax relative to the
	// walk root. Otherwise scope is lint's globs, relative to its settings file: the `ignorePatterns` layer.
	lines *gitignore.Patterns
	scope settings_file.IgnoreScope
}

// covers reports whether the layer excludes a path, given relative to the walk root. A directory is
// covered when the layer prunes it whole. The ignorePatterns layer asks settings_file.IgnoreScope, the
// question cohere-go's census asks of the same entries, so the two can't disagree about a file.
func (layer ignoreLayer) covers(root string, relative string, directory bool) bool {
	if layer.lines != nil {
		ignored, _ := layer.lines.Ignored(relative, directory)
		return ignored
	}
	_, matched := layer.scope.Matching(filepath.Join(root, relative), directory)
	return matched
}
