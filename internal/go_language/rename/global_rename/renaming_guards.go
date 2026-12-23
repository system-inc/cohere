package global_rename

import (
	"go/token"
	"go/types"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"

	"golang.org/x/tools/go/packages"
)

// readByName reports whether something running can read a candidate's name: a field's, a type's or an exported
// method's. A value of its type may reach a reader in any package, one that never names the type included, so a file
// the host does not build is asked about it wherever that file is (platformsReadingNames).
func readByName(candidate *candidate) bool {
	switch candidate.Kind {
	case KindField, KindEmbeddedField, KindType:
		return true
	case KindMethod:
		return token.IsExported(candidate.OldName)
	}
	return false
}

// readingFamilies are the readers that a candidate's name matters to, as the encoding guard judges them: a type's to
// what reads a type's name, a method's to a template and reflect, and a field's to every encoder, or, unexported, to
// reflect alone, since the rest skip it.
func readingFamilies(candidate *candidate) encoder {
	switch {
	case candidate.Kind == KindType:
		return typeNameReaders
	case candidate.Kind == KindMethod:
		return encoderTemplate | encoderReflect
	case !token.IsExported(candidate.OldName):
		return encoderReflect
	}
	return ^typeNameFamilies
}

// viewOf is the plan's open candidates over loaded, the tree as another platform builds it, with the key of the
// plan's candidate each of the view's stands for: itself, in a file both build, or its platform twin, a package-level
// declaration of the same name and kind where the platform does not build the candidate's own file. The view asks
// guards and plans nothing: it holds no sites and no edits.
func (renaming *renaming) viewOf(loaded *workspace.Workspace) (*renaming, map[Key]Key) {
	view := newRenaming(loaded, renaming.options)
	view.usedReviews = renaming.usedReviews
	candidateOf := map[Key]Key{}
	add := func(key Key, object types.Object, goPackage *packages.Package) {
		declared := origin(object)
		viewKey := view.keyer.key(declared)
		if _, known := view.candidates[viewKey]; known {
			return
		}
		viewed := *renaming.candidates[key]
		viewed.Key = viewKey
		viewed.Position = goPackage.Fset.PositionFor(declared.Pos(), false)
		viewed.object = declared
		viewed.goPackage = goPackage
		viewed.impliedBy = nil
		view.candidates[viewKey] = &viewed
		view.accepted[viewKey] = renaming.accepted[key]
		candidateOf[viewKey] = key
	}
	for _, rootsPackage := range view.roots {
		for _, object := range rootsPackage.TypesInfo.Defs {
			if object == nil {
				continue
			}
			key := view.keyer.key(object)
			if _, open := renaming.accepted[key]; open {
				add(key, object, rootsPackage)
			}
		}
		for key := range renaming.accepted {
			candidate := renaming.candidates[key]
			if key.PackagePath != rootsPackage.PkgPath || len(view.variantsOfFile[candidate.Position.Filename]) > 0 ||
				candidate.object.Parent() == nil || candidate.object.Parent() != candidate.object.Pkg().Scope() {
				continue
			}
			twin := rootsPackage.Types.Scope().Lookup(candidate.OldName)
			if twin != nil && kindOf(twin) == candidate.Kind {
				add(key, twin, rootsPackage)
			}
		}
	}
	return view, candidateOf
}

// refuseChangedSatisfaction refuses every rename that would change which interfaces a type satisfies, judged once over
// all of them: an assertion made while the program runs, value.(interface{ ReadURL() string }), names no identifier a
// proof compares.
func (renaming *renaming) refuseChangedSatisfaction() {
	drops := map[Key]drop{}
	newVerification(renaming).checkSatisfaction(func(object types.Object, class string, reason string) {
		key := renaming.keyer.key(object)
		if _, recorded := drops[key]; !recorded {
			drops[key] = drop{class: class, reason: reason}
		}
	})
	for _, key := range sortedDropKeys(drops) {
		renaming.reject(key, drops[key].class, drops[key].reason)
	}
}
