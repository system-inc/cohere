// Package type_expansion expands every type go/types completes lazily that a package's declarations reach, so the
// package can be handed to importers checked on several goroutines at once (#v42qbm3, #bd31yd3).
package type_expansion

import (
	"go/types"
)

// ExpandReachable expands every type go/types completes lazily that checkedPackage's declarations reach, so it
// can be handed to importers checked beside each other (#v42qbm3). go/types expands an instantiated Named the first
// time it is asked, writing its right-hand side under the Named's lock, while a checker's isComplete reads that
// right-hand side unlocked (go1.27.4, named.go:244 against cycles.go:122). An instance is born lazily too, when a
// method of another instance is first asked for: dep's G[int].Clone returning H[int] makes H[int] then. Two
// importers sharing such a type race, one expanding it as the other reads it, so the load expands all of them
// first, while only its own goroutine holds the package. A package read from export data is walked too: the gc
// importer reads its declared types whole, but an instance it holds, as strings.SplitSeq's iter.Seq[string], is
// expanded lazily like any other.
//
// The walk descends through every type a declaration names, each Named's methods and their signatures, and each
// instance's type arguments. A Named declared in another package, not an instance, stops it, since that package
// was expanded before this one could import it; an instance never does, since this package may have made it.
func ExpandReachable(checkedPackage *types.Package) {
	ExpandFrom(checkedPackage, map[types.Type]bool{}, true)
}

// ExpandFrom walks declared's declarations as ExpandReachable does, recording each type it walks in seen, and stops
// at another package's declared Named only when stopAtForeign. A package read from export data was walked by no
// check, nor was any package its types reach that the importer read beside it, so the export importer's walk
// descends through every one, sharing one seen across every package it is handed.
//
// Mutates: seen gains every type walked
func ExpandFrom(declared *types.Package, seen map[types.Type]bool, stopAtForeign bool) {
	walk := expansionWalk{home: declared, seen: seen, stopAtForeign: stopAtForeign}
	scope := declared.Scope()
	for _, name := range scope.Names() {
		walk.object(scope.Lookup(name))
	}
}

// expansionWalk is one package's walk: the package, the types already walked, and whether another package's
// declared Named stops it.
type expansionWalk struct {
	home          *types.Package
	seen          map[types.Type]bool
	stopAtForeign bool
}

// object walks what a declaration names: a type name's type, a function's signature, a variable's or a constant's
// type.
func (walk expansionWalk) object(object types.Object) {
	if object != nil {
		walk.walkType(object.Type())
	}
}

// walkType walks one type and every type it holds, recording each in walk.seen so it is walked once.
func (walk expansionWalk) walkType(walked types.Type) {
	if walked == nil || walk.seen[walked] {
		return
	}
	walk.seen[walked] = true
	switch typed := walked.(type) {
	case *types.Named:
		if walk.stopAtForeign && typed.Obj().Pkg() != walk.home && typed.Origin() == typed {
			return
		}
		walk.walkType(typed.Underlying())
		for index := range typed.NumMethods() {
			walk.walkType(typed.Method(index).Type())
		}
		for index := range typed.TypeArgs().Len() {
			walk.walkType(typed.TypeArgs().At(index))
		}
	case *types.Alias:
		walk.walkType(typed.Rhs())
	case *types.Pointer:
		walk.walkType(typed.Elem())
	case *types.Slice:
		walk.walkType(typed.Elem())
	case *types.Array:
		walk.walkType(typed.Elem())
	case *types.Map:
		walk.walkType(typed.Key())
		walk.walkType(typed.Elem())
	case *types.Chan:
		walk.walkType(typed.Elem())
	case *types.Signature:
		walk.tuple(typed.Params())
		walk.tuple(typed.Results())
	case *types.Struct:
		for index := range typed.NumFields() {
			walk.walkType(typed.Field(index).Type())
		}
	case *types.Interface:
		for index := range typed.NumMethods() {
			walk.walkType(typed.Method(index).Type())
		}
		for index := range typed.NumEmbeddeds() {
			walk.walkType(typed.EmbeddedType(index))
		}
	case *types.Union:
		for index := range typed.Len() {
			walk.walkType(typed.Term(index).Type())
		}
	case *types.Tuple:
		walk.tuple(typed)
	case *types.TypeParam:
		walk.walkType(typed.Constraint())
	default:
		// A basic type holds no other type and nothing go/types expands later.
	}
}

// tuple walks each variable's type in a parameter or result list.
func (walk expansionWalk) tuple(tuple *types.Tuple) {
	for index := range tuple.Len() {
		walk.walkType(tuple.At(index).Type())
	}
}
