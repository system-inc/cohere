package global_rename

import (
	"slices"
	"strings"
)

// symbolUse is a declaration named to the linker by its whole symbol, in assembly or in a //go:linkname directive, and
// a clause that says where.
type symbolUse struct {
	symbol string
	clause string
}

// symbolNames is whether symbol, as the linker spells one, is name of the package at path, or a method that name is the
// receiver's type or the name of: path.name, path.Type.name or path.(*Type).name. The linker escapes a dot in a path's
// last element.
func symbolNames(symbol string, path string, name string) bool {
	last := strings.LastIndex(path, "/") + 1
	for _, spelled := range []string{path, path[:last] + strings.ReplaceAll(path[last:], ".", "%2e")} {
		rest, isInPackage := strings.CutPrefix(symbol, spelled+".")
		if isInPackage && slices.Contains(identifierWords(rest), name) {
			return true
		}
	}
	return false
}
