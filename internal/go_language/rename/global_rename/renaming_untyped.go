package global_rename

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
)

// isUnpackaged reports whether no `./...` pattern reaches a file, by its name relative to the root.
func isUnpackaged(relative string) bool {
	for _, element := range strings.Split(relative, "/") {
		if element == "testdata" || element == "vendor" || strings.HasPrefix(element, "_") ||
			strings.HasPrefix(element, ".") {
			return true
		}
	}
	return false
}

// usedFolders are the root, every folder holding a package the host loaded, and every folder above one: a go.mod in
// any other is of a module the workspace does not use.
func (renaming *renaming) usedFolders() map[string]bool {
	root := renaming.workspace.Root
	used := map[string]bool{root: true}
	for _, rootsPackage := range renaming.roots {
		for _, filename := range rootsPackage.GoFiles {
			for directory := filepath.Dir(filepath.Clean(filename)); !used[directory] &&
				strings.HasPrefix(directory, root); directory = filepath.Dir(directory) {
				used[directory] = true
			}
		}
	}
	return used
}

// typed reports whether a load answered for a file outside the host's: a platform's, whose types and guards read it.
func (renaming *renaming) typed(file *outsideFile) bool {
	return renaming.guards.typed[file.filename] || renaming.platforms.resolves(file.relative)
}

// untypedBecause is why no load type-checked a file, or, for one a platform's load did, why the plan reads its names as
// text all the same, for a reason to end with.
func (renaming *renaming) untypedBecause(file *outsideFile) string {
	platform, builds := workspace.PlatformFor(file.filename)
	switch {
	case file.module != "":
		return "in " + file.module + ", a module the workspace does not use"
	case file.unpackaged:
		return "in no package a pattern matches"
	case !builds:
		return "which no platform builds without a tag of its own"
	case renaming.guards.typed[file.filename], !renaming.guards.asked[platform]:
		return "which only " + platform.String() + " builds"
	}
	return "whose package does not type-check as " + platform.String()
}

// platformsReadingNames are the platforms a plan loads only to ask what reads a candidate's name there, beside those in
// needed, which are loaded anyway: each that builds a file the host does not where the text says a name could be read
// (mayRead). A load is the whole tree again, so the text, which costs one parse, decides whether to ask, and the types,
// which answer exactly, decide what is refused.
func (renaming *renaming) platformsReadingNames(needed map[workspace.Platform]bool) map[workspace.Platform]bool {
	guarded := map[workspace.Platform]bool{}
	readers := renaming.namesReaching()
	for _, relative := range slices.Sorted(maps.Keys(renaming.outside.files)) {
		file := renaming.outside.files[relative]
		platform, builds := workspace.PlatformFor(file.filename)
		if !builds || file.unpackaged || file.module != "" || needed[platform] || guarded[platform] {
			continue
		}
		guarded[platform] = renaming.mayRead(file, readers)
	}
	return guarded
}

// mayRead reports whether a file, read as text, could read some open candidate by name, or give the workspace's own
// code a value to: it can hold a value of the candidate's type and spells what reads a name (textReaders), or it spells
// the name in a string, or, for a method, the new name, as an interface a value would start to satisfy does. A file
// that spells the old one refuses the rename as text (outsideRefusal), so it need not be loaded to.
func (renaming *renaming) mayRead(file *outsideFile, readers map[string][]reachingName) bool {
	set, _ := renaming.textReaders(file, readers)
	handed := renaming.outside.handed(file)
	for key := range renaming.accepted {
		candidate := renaming.candidates[key]
		if !readByName(candidate) {
			continue
		}
		if file.literals[candidate.OldName] ||
			(set&readingFamilies(candidate) != 0 && renaming.mayHold(file, handed, candidate)) {
			return true
		}
		if candidate.Kind == KindMethod && file.spellings[candidate.NewName] > 0 {
			return true
		}
	}
	return false
}

// textReaders is what a file, read as text, can hand a value to that reads a name: what it imports, and the
// workspace's own names that lead there (namesReaching) and that it can mean by what it spells. A function or variable
// of another package is named only through an import of it, a method only by a selector on a value of a package it
// reaches, a field by that or a literal's key, and an unexported name only in its own package.
//
// Its second result is, for each family a name of the workspace's leads to and no import of the file's own does, that
// name, for a reason to say what in the file reads.
func (renaming *renaming) textReaders(
	file *outsideFile,
	readers map[string][]reachingName,
) (encoder, map[encoder]string) {
	set := file.readers
	through := map[encoder]string{}
	reached := renaming.outside.reaches(file)
	names := map[string]bool{}
	for name := range file.spellings {
		names[name] = true
	}
	maps.Copy(names, file.selected)
	maps.Copy(names, file.keyed)
	for _, name := range slices.Sorted(maps.Keys(names)) {
		for _, reaching := range readers[name] {
			own := reaching.path == file.packagePath
			if !own && !token.IsExported(name) {
				continue
			}
			means := own || file.imports[reaching.path]
			if reaching.member {
				means = reached[reaching.path] && (file.selected[name] || (reaching.field && file.keyed[name]))
			}
			if !means {
				continue
			}
			for _, entry := range encoderNames {
				if reaching.readers&^set&entry.encoder != 0 {
					through[entry.encoder] = path.Base(reaching.path) + "'s " + name
				}
			}
			set |= reaching.readers
		}
	}
	return set, through
}

// readUntyped asks the files no load type-checks what the guards ask the ones a load does: a file that holds what
// reads a name, and can be handed a value of a candidate's type, may read the candidate's. What each could read joins
// what the platforms' loads show, so the encoding guard judges both alike. A test is asked only of a name its strings
// spell: what it encodes it reads back itself, and ships to no one, so only a name it spells out can disagree.
func (renaming *renaming) readUntyped(outside *outsideFiles) {
	readers := renaming.namesReaching()
	for _, relative := range slices.Sorted(maps.Keys(outside.files)) {
		file := outside.files[relative]
		if renaming.typed(file) {
			continue
		}
		set, through := renaming.textReaders(file, readers)
		if set == 0 {
			continue
		}
		why := ", " + renaming.untypedBecause(file)
		reach := platformReach{set: set, built: why, at: map[encoder]string{}}
		for _, entry := range encoderNames {
			reach.at[entry.encoder] = relative
			if name := through[entry.encoder]; name != "" {
				reach.at[entry.encoder] = relative + " through " + name
			}
		}
		handed := outside.handed(file)
		owners := map[Key]bool{}
		for _, key := range renaming.sortedCandidateKeys() {
			candidate := renaming.candidates[key]
			if !readByName(candidate) || set&readingFamilies(candidate) == 0 ||
				!renaming.mayHold(file, handed, candidate) ||
				(file.isTest() && !file.literals[candidate.OldName]) {
				continue
			}
			switch candidate.Kind {
			case KindType:
				renaming.guards.types[key] = append(renaming.guards.types[key], reach)
			case KindMethod:
				if set&encoderReflect != 0 && file.spellings["MethodByName"] > 0 &&
					renaming.guards.methodLookup == "" {
					renaming.guards.methodLookup = relative + why + ","
				}
				if owner, found := ownerKey(candidate); found && !owners[owner] {
					owners[owner] = true
					renaming.guards.types[owner] = append(renaming.guards.types[owner], reach)
				}
			default:
				renaming.guards.fields[key] = append(renaming.guards.fields[key], reach)
			}
		}
	}
}

// mayHold reports whether a file whose values come from the packages in handed may hold one of a candidate's type.
func (renaming *renaming) mayHold(file *outsideFile, handed map[string]bool, candidate *candidate) bool {
	return handed[candidate.Key.PackagePath] || file.directory == filepath.Dir(candidate.Position.Filename)
}

// namesReaching are the workspace's names through which a value reaches what reads names, by name, each with its
// package and what reads it, as the host's encoding analysis found: a function handing a parameter there, one whose
// result goes there, and a field or package variable of an interface type whose value does. A file that spells one
// of them can put a value of a type of its own choosing in reach of json.Marshal as surely as one that calls it.
func (renaming *renaming) namesReaching() map[string][]reachingName {
	names := map[string][]reachingName{}
	add := func(name string, reaching reachingName) {
		if reaching.readers != 0 {
			names[name] = append(names[name], reaching)
		}
	}
	for _, rootsPackage := range renaming.roots {
		for identifier, object := range rootsPackage.TypesInfo.Defs {
			switch typed := object.(type) {
			case *types.Func:
				set := encoder(0)
				signature := typed.Signature()
				for index := range signature.Params().Len() {
					set |= renaming.encoded.parameters[renaming.keyer.key(signature.Params().At(index))]
				}
				for index := range signature.TypeParams().Len() {
					parameter := signature.TypeParams().At(index).Obj()
					set |= renaming.encoded.typeParameters[renaming.keyer.key(parameter)]
				}
				key := renaming.keyer.key(typed)
				for index := range signature.Results().Len() {
					if holdsUnseenValues(signature.Results().At(index).Type()) {
						set |= renaming.encoded.visitedKeys[valueKey{key: key, result: index}]
					}
				}
				add(identifier.Name, reachingName{
					path: rootsPackage.PkgPath, member: signature.Recv() != nil, readers: set,
				})
			case *types.Var:
				if !typed.IsField() && typed.Parent() != rootsPackage.Types.Scope() {
					continue
				}
				if holdsUnseenValues(typed.Type()) {
					held := valueKey{key: renaming.keyer.key(typed)}
					add(identifier.Name, reachingName{
						path: rootsPackage.PkgPath, member: typed.IsField(), field: typed.IsField(),
						readers: renaming.encoded.visitedKeys[held],
					})
				}
			}
		}
	}
	return names
}

// untypedRefusal is why a file no load type-checks keeps a candidate's name though it spells it in no identifier, or
// takes its new one: a directive or a string literal there names it, or the file, of its own package, holds the new
// name. The reason is empty when none does.
func (renaming *renaming) untypedRefusal(candidate *candidate, outside *outsideFiles) drop {
	directory := filepath.Dir(candidate.Position.Filename)
	for _, relative := range slices.Sorted(maps.Keys(outside.files)) {
		file := outside.files[relative]
		if renaming.typed(file) {
			continue
		}
		samePackage := file.directory == directory && file.packageName == candidate.object.Pkg().Name()
		switch {
		case samePackage && file.spellings[candidate.NewName] > 0:
			return drop{class: "named in a file outside the load", reason: fmt.Sprintf(
				"the new name appears in %s, a file of its own package %s",
				relative,
				renaming.untypedBecause(file),
			)}
		case candidate.Kind == KindMethod && token.IsExported(candidate.NewName) && !file.isTest() &&
			file.spellings[candidate.NewName] > 0 && renaming.mayHold(file, outside.handed(file), candidate):
			return drop{class: "named in a file outside the load", reason: fmt.Sprintf(
				"the new name appears in %s, %s, where an interface may ask for it",
				relative,
				renaming.untypedBecause(file),
			)}
		case samePackage && file.linknames[candidate.OldName],
			file.linknames[candidate.Key.PackagePath+"."+candidate.OldName]:
			return drop{class: "directive", reason: fmt.Sprintf(
				"named by a directive in %s, %s", relative, renaming.untypedBecause(file))}
		case readByName(candidate) && file.literals[candidate.OldName] &&
			file.readers&(encoderReflect|encoderTemplate) != 0 &&
			renaming.mayHold(file, outside.handed(file), candidate):
			return drop{class: "string literal", reason: fmt.Sprintf(
				"appears in a string literal in %s, %s", relative, renaming.untypedBecause(file))}
		}
	}
	return drop{}
}

// assemblyRefusal is why an assembly file keeps a candidate's name, or takes its new one, or "": nothing type-checks
// assembly. In the folder of the candidate's package it may read the name as any of the forms assemblyFile.names knows,
// and elsewhere only as a symbol that spells the package's path. Of a local, only a parameter or result of a function
// with no body is read there, by name beside its offset, which go vet holds to the Go declaration.
func (renaming *renaming) assemblyRefusal(
	candidate *candidate,
	outside *outsideFiles,
	bodyless map[Key]bool,
) string {
	if !renaming.packageVisible(candidate) && !bodyless[candidate.Key] {
		return ""
	}
	for _, file := range outside.assembly[filepath.Dir(candidate.Position.Filename)] {
		if file.names(candidate.OldName) {
			return "named in " + file.relative + ", which no load type-checks, since it is assembly"
		}
		if file.names(candidate.NewName) {
			return "the new name appears in " + file.relative + ", which no load type-checks, since it is assembly"
		}
	}
	if candidate.local {
		return ""
	}
	symbol := candidate.Key.PackagePath + "." + candidate.OldName
	for _, directory := range slices.Sorted(maps.Keys(outside.assembly)) {
		for _, file := range outside.assembly[directory] {
			if file.symbols[symbol] {
				return "named in " + file.relative + ", which no load type-checks, since it is assembly"
			}
		}
	}
	return ""
}

// bodylessParameters are the parameters and results of every function declared without a body, which assembly defines.
func (renaming *renaming) bodylessParameters() map[Key]bool {
	parameters := map[Key]bool{}
	for _, rootsPackage := range renaming.roots {
		for _, file := range rootsPackage.Syntax {
			for _, declaration := range file.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if !isFunction || function.Body != nil {
					continue
				}
				for _, list := range []*ast.FieldList{function.Recv, function.Type.Params, function.Type.Results} {
					if list == nil {
						continue
					}
					for _, field := range list.List {
						for _, name := range field.Names {
							if object := rootsPackage.TypesInfo.Defs[name]; object != nil {
								parameters[renaming.keyer.key(object)] = true
							}
						}
					}
				}
			}
		}
	}
	return parameters
}

// sharedFileRefusal is why a file under two names keeps a candidate's name, or "". A link to a Go file is a file of its
// own to every load, of another package perhaps, while a write through either name changes both, so a rename proved for
// one is made in the other unproved.
func (renaming *renaming) sharedFileRefusal(key Key, outside *outsideFiles) string {
	if len(outside.links) == 0 {
		return ""
	}
	var filenames []string
	for _, site := range renaming.sites[key] {
		filenames = append(filenames, site.filename)
	}
	for _, edit := range renaming.twinEdits[key] {
		filenames = append(filenames, edit.Filename)
	}
	slices.Sort(filenames)
	for _, filename := range slices.Compact(filenames) {
		target, resolveError := filepath.EvalSymlinks(filename)
		if resolveError != nil {
			continue
		}
		if links := outside.links[target]; len(links) > 0 {
			return fmt.Sprintf("it is in one file under two names, %s and %s, so a write to one changes the other",
				renaming.relative(target), strings.Join(links, " and "))
		}
	}
	return ""
}

// unreadRefusal is why a folder or file the plan could not read keeps a candidate's name, or "": what is in it could
// name anything code outside a function can see.
func (renaming *renaming) unreadRefusal(outside *outsideFiles) string {
	if outside.unread != "" {
		return "what names it is not known: " + outside.unread
	}
	return ""
}
