package global_rename

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/rename/local_rename"
)

// uncheckedRefusal is why something no compiler holds to a declaration keeps a candidate's name, or takes its new one,
// or "": a tree that names it there builds and proves here, and fails or does another thing elsewhere. It is asked of
// what code outside a function can name; sharedFileRefusal and assemblyRefusal are asked of a local too.
// class is the refusal's.
func (renaming *renaming) uncheckedRefusal(candidate *candidate) (class string, reason string) {
	if renaming.outside.unread != "" {
		return classOutside, renaming.outside.unread + ", so what names it there is not known"
	}
	if class, reason := renaming.linkedRefusal(candidate); reason != "" {
		return class, reason
	}
	if reason := renaming.wantedElsewhereRefusal(candidate); reason != "" {
		return classOutside, reason
	}
	return classOutside, renaming.stampRefusal(candidate)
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
		if file.isUnclosed {
			return file.relative + " holds a comment that never closes, so what it names after that is not known"
		}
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

// linkedRefusal is why a directive, or a symbol the linker reads, in any file, keeps a candidate's name, or takes its
// new one, or "", and the refusal's class.
func (renaming *renaming) linkedRefusal(candidate *candidate) (class string, reason string) {
	packageName := candidate.object.Pkg().Name()
	paths := []string{candidate.Key.PackagePath}
	if packageName == "main" {
		// The linker's own name for the package of the command it links. A test that imports one names it by its path.
		paths = append(paths, "main")
	}
	switch candidate.Kind {
	case KindField, KindEmbeddedField:
		return "", ""
	case KindMethod:
	default:
		own := seerKey(filepath.Dir(candidate.Position.Filename), packageName)
		if clause := renaming.outside.directed[own+"\x00"+candidate.OldName]; clause != "" {
			return classDirective, clause
		}
		clause := renaming.outside.generated[candidate.OldName]
		if clause != "" && token.IsExported(candidate.OldName) {
			return classDirective, clause
		}
	}
	for _, name := range []string{candidate.OldName, candidate.NewName} {
		for _, use := range renaming.outside.symbols[name] {
			for _, path := range paths {
				if symbolNames(use.symbol, path, name) {
					return use.class, use.symbol + " is " + use.clause
				}
			}
		}
	}
	return "", ""
}

// wantedElsewhereRefusal is why a file the host does not build keeps a candidate's name, or takes its new one, or "",
// where neither its text nor its types say so. Each of these compiles whether or not the name is there, and does
// another thing where it is not:
//   - an interface there, asserted of a value that has the method, stops matching, or starts;
//   - a type there that has a method an interface of the workspace names stops being one of those, or starts;
//   - a struct there whose methods come from two types gives the nearer of two of one name (isJoining).
//
// And a file no platform builds may hold the new name with another meaning: in the candidate's own package, in one that
// has the package's names among its own, or of an exported method anywhere. A platform's proof answers that for the
// rest.
func (renaming *renaming) wantedElsewhereRefusal(candidate *candidate) string {
	outside := renaming.outside
	own := seerKey(filepath.Dir(candidate.Position.Filename), candidate.object.Pkg().Name())
	isAbstract := false
	if function, isFunction := candidate.object.(*types.Func); isFunction && function.Signature().Recv() != nil {
		isAbstract = types.IsInterface(function.Signature().Recv().Type())
	}
	for _, relative := range outside.ordered {
		file := outside.files[relative]
		isOwn := seerKey(file.directory, file.packageName) == own
		isMethodSeen := candidate.Kind == KindMethod && (isOwn || token.IsExported(candidate.OldName))
		if isMethodSeen && file.isJoining {
			return fmt.Sprintf(
				"a struct in %s, %s, takes its methods from more than one type, and may give this one in "+
					"place of another named %s",
				relative,
				file.why,
				candidate.NewName,
			)
		}
		for _, name := range []string{candidate.OldName, candidate.NewName} {
			if isMethodSeen && file.wanted[name] {
				return fmt.Sprintf("an interface in %s, %s, names %s", relative, file.why, name)
			}
			if isMethodSeen && isAbstract && file.methods[name] {
				return fmt.Sprintf("a type in %s, %s, has a method %s", relative, file.why, name)
			}
		}
		isSeen := isOwn || file.dotImports[candidate.Key.PackagePath] ||
			candidate.Kind == KindMethod && token.IsExported(candidate.OldName)
		if isSeen && !renaming.platforms.resolves(relative) && file.spellings[candidate.NewName] > 0 {
			return fmt.Sprintf("the new name appears in %s, %s", relative, file.why)
		}
	}
	return ""
}

// siteFiles is the file of each of sites, and editedFiles of each of edits.
func siteFiles(sites []site) []string {
	filenames := make([]string, 0, len(sites))
	for _, each := range sites {
		filenames = append(filenames, each.filename)
	}
	return filenames
}

func editedFiles(edits []local_rename.Edit) []string {
	filenames := make([]string, 0, len(edits))
	for _, edit := range edits {
		filenames = append(filenames, edit.Filename)
	}
	return filenames
}

// sharedFileRefusal is why one of filenames that is under more than one name, its own or a folder's above it, keeps a
// candidate's name, or "". A link to a Go file is a file of its own to every load, in another package perhaps, and one
// to a folder is a package of its own to what imports it by that path, while a write through either name changes both.
// So a rename proved for one is made in the other unproved.
func (renaming *renaming) sharedFileRefusal(filenames []string) string {
	if len(renaming.outside.links) == 0 {
		return ""
	}
	for _, filename := range filenames {
		target, resolveError := renaming.outside.realPath(filename)
		if resolveError != nil {
			return renaming.relative(filename) + " could not be followed: " + resolveError.Error()
		}
		if _, isInside := renaming.workspace.Relative(target); !isInside {
			// Never written, so nothing under its other name changes.
			continue
		}
		what := "file"
		for shared := target; ; shared = filepath.Dir(shared) {
			if links := renaming.outside.links[shared]; len(links) > 0 {
				names := append([]string{renaming.relative(shared)}, links...)
				return strings.Join(names, " and ") + " are one " + what + ", so a write to one changes the other"
			}
			if shared == filepath.Dir(shared) {
				break
			}
			what = "folder"
		}
	}
	return ""
}
