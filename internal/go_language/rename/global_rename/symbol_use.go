package global_rename

import (
	"slices"
	"strings"
)

// The classes of a rename refused for what names it where no type says so. A directive has its own, since the load may
// well hold the file it is in, and a person told of a file outside the load looks for one that is not there.
const (
	classDirective = "directive"
	classOutside   = "named in a file outside the load"
)

// symbolUse is a declaration named to the linker by its whole symbol, in assembly or in a //go:linkname directive, the
// class of a refusal for it, and a clause that says where.
type symbolUse struct {
	symbol string
	class  string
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
