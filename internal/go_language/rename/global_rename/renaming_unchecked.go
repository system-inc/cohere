package global_rename

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// uncheckedRefusal is why something no compiler holds to a declaration keeps a candidate's name, or takes its new one,
// or "": a tree that names it there builds and proves here, and fails or does another thing elsewhere. It is asked of
// what code outside a function can name; sharedFileRefusal and assemblyRefusal are asked of a local too.
func (renaming *renaming) uncheckedRefusal(candidate *candidate) string {
	if renaming.outside.unread != "" {
		return renaming.outside.unread + ", so what names it there is not known"
	}
	if reason := renaming.linkedRefusal(candidate); reason != "" {
		return reason
	}
	if reason := renaming.wantedElsewhereRefusal(candidate); reason != "" {
		return reason
	}
	return renaming.stampRefusal(candidate)
}

// stampRefusal is why a file that stamps a candidate's name into a build keeps it, or takes its new one, or "". The
// linker stamps a package's variable of type string and nothing else.
func (renaming *renaming) stampRefusal(candidate *candidate) string {
	if candidate.Kind != KindVariable || !types.Identical(candidate.object.Type(), types.Typ[types.String]) {
		return ""
	}
	if renaming.stamps == nil {
		renaming.stamps = readBuildStamps(renaming.workspace.Root)
	}
	shown := func(filename string) string {
		if relative, relativeError := filepath.Rel(renaming.workspace.Root, filename); relativeError == nil {
			return filepath.ToSlash(relative)
		}
		return filename
	}
	for _, name := range []string{candidate.OldName, candidate.NewName} {
		if filename := renaming.stamps.files[name]; filename != "" {
			renaming.result.KeptBy = append(renaming.result.KeptBy, filename)
			return fmt.Sprintf("a build flag in %s stamps %s, and the linker says nothing of a name it can't find",
				shown(filename), name)
		}
	}
	if renaming.stamps.unread != "" {
		return shown(renaming.stamps.unread) + " could not be read, so whether a build stamps it there is not known"
	}
	return ""
}

// assemblyRefusal is why assembly in the folder of a candidate's package keeps its name, or has its new one, or "".
// Another package's names it only by its symbol, which linkedRefusal answers. Of a local, only a parameter or a result
// of a function with no body is read there, by its name beside its offset, which go vet holds to the Go declaration.
func (renaming *renaming) assemblyRefusal(candidate *candidate, bodyless map[Key]bool) string {
	if !renaming.packageVisible(candidate) && !bodyless[candidate.Key] {
		return ""
	}
	for _, file := range renaming.outside.assembly[filepath.Dir(candidate.Position.Filename)] {
		for _, name := range []string{candidate.OldName, candidate.NewName} {
			if file.names[name] {
				return fmt.Sprintf("%s names %s, and nothing type-checks assembly", file.relative, name)
			}
		}
	}
	return ""
}

// bodylessParameters is every parameter and result of a function declared with no body, which assembly may define.
func (renaming *renaming) bodylessParameters() map[Key]bool {
	parameters := map[Key]bool{}
	for _, rootsPackage := range renaming.roots {
		for _, file := range rootsPackage.Syntax {
			for _, declaration := range file.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if !isFunction || function.Body != nil {
					continue
				}
				ast.Inspect(function, func(node ast.Node) bool {
					if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
						if object := rootsPackage.TypesInfo.Defs[identifier]; object != nil {
							parameters[renaming.keyer.key(object)] = true
						}
					}
					return true
				})
			}
		}
	}
	return parameters
}

// linkedRefusal is why a directive or a symbol the linker reads, in any file, keeps a candidate's name, or takes its
// new one, or "".
func (renaming *renaming) linkedRefusal(candidate *candidate) string {
	path, packageName := candidate.Key.PackagePath, candidate.object.Pkg().Name()
	if packageName == "main" {
		// The linker's own name for a command's package, whatever its path.
		path = "main"
	}
	switch candidate.Kind {
	case KindField, KindEmbeddedField:
		return ""
	case KindMethod:
	default:
		own := seerKey(filepath.Dir(candidate.Position.Filename), packageName)
		if clause := renaming.outside.directed[own+"\x00"+candidate.OldName]; clause != "" {
			return clause
		}
	}
	for _, name := range []string{candidate.OldName, candidate.NewName} {
		for _, use := range renaming.outside.symbols[name] {
			if symbolNames(use.symbol, path, name) {
				return use.symbol + " is " + use.clause
			}
		}
	}
	return ""
}

// wantedElsewhereRefusal is why a file the host does not build keeps a candidate's name, or takes its new one, or "",
// where neither its text nor its types say so. An interface there may be asserted of a value that has the method, which
// compiles whether or not it does, so a rename makes one stop matching, or start. And a file no platform builds may
// hold the new name with another meaning, in the candidate's own package; platformRefusal asks that of the rest.
func (renaming *renaming) wantedElsewhereRefusal(candidate *candidate) string {
	outside := renaming.outside
	own := seerKey(filepath.Dir(candidate.Position.Filename), candidate.object.Pkg().Name())
	for _, relative := range slices.Sorted(maps.Keys(outside.files)) {
		file := outside.files[relative]
		isOwn := seerKey(file.directory, file.packageName) == own
		if candidate.Kind == KindMethod && (isOwn || token.IsExported(candidate.OldName)) {
			for _, name := range []string{candidate.OldName, candidate.NewName} {
				if file.wanted[name] {
					return fmt.Sprintf("an interface in %s, %s, names %s", relative, file.why, name)
				}
			}
		}
		if isOwn && !renaming.platforms.resolves(relative) && file.spellings[candidate.NewName] > 0 {
			return fmt.Sprintf("the new name appears in %s, a file of its own package %s", relative, file.why)
		}
	}
	return ""
}

// sharedFileRefusal is why a file under more than one name keeps a candidate's name, or "". A link to a Go file is a
// file of its own to every load, in another package perhaps, while a write through either name changes both, so a
// rename proved for one is made in the other unproved.
func (renaming *renaming) sharedFileRefusal(key Key) string {
	if len(renaming.outside.links) == 0 {
		return ""
	}
	for _, site := range renaming.sites[key] {
		target, resolveError := filepath.EvalSymlinks(site.filename)
		if resolveError != nil {
			return renaming.relative(site.filename) + " could not be followed: " + resolveError.Error()
		}
		if links := renaming.outside.links[target]; len(links) > 0 {
			names := append([]string{renaming.relative(target)}, links...)
			return strings.Join(names, " and ") + " are one file, so a write to one changes the other"
		}
	}
	return ""
}
