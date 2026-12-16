package settings

import "github.com/system-inc/cohere/internal/settings/settings_file"

// Rooted reports whether the file at path is one of the runtime's roots: a glob root matching its path relative to
// the configuration's Root, as an override's files are matched, or a directive root the file's prologue holds, which
// hasDirective answers from the file's parse.
func (configuration *Configuration) Rooted(
	runtime Runtime,
	path string,
	hasDirective func(directive string) bool,
) bool {
	segments := settings_file.SplitPath(configuration.relativePath(path))
	for _, root := range runtime.Roots {
		if root.Glob != "" && settings_file.CompileGlob(root.Glob).Matches(segments) {
			return true
		}
		if root.Directive != "" && hasDirective(root.Directive) {
			return true
		}
	}
	return false
}
