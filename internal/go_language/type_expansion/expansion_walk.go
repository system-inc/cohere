// Package type_expansion expands every type go/types completes lazily that a package's declarations reach, so the
// package can be handed to importers checked on several goroutines at once (#v42qbm3, #bd31yd3).
package type_expansion

import (
	"fmt"
	"go/ast"
	"go/types"
)

// Stop is which declared Named types end a walk: none, another package's, or every one.
type Stop int

const (
	// StopNever walks through every declared Named.
	StopNever Stop = iota
	// StopAtForeign stops at a Named another package declares.
	StopAtForeign
	// StopAtDeclared stops at every declared Named, whatever package declares it.
	StopAtDeclared
)

// ExpandInstances expands every instance a package's checker made, recorded in its types.Info's Instances, and every
// instance those are born holding, so the package can be handed to importers checked beside each other (#v42qbm3,
// #36wzn2t). go/types expands an instantiated Named the first time it is asked, writing its right-hand side under the
// Named's lock, while a checker's isComplete reads that right-hand side unlocked (go1.27.4, named.go:244 against
// cycles.go:122). An instance is born lazily too, when a method of another instance is first asked for: dep's
// G[int].Clone returning H[int] makes H[int] then. Two importers sharing such a type race, one expanding it as the
// other reads it, so the load expands all of them first, while only its own goroutine holds the package.
//
// Only instances race, and a checker records every instance it makes at the identifier that names it, inferred
// calls' included, so the walk starts there and nowhere else. It descends through each instance's underlying type,
// methods and type arguments, and through whatever type they hold, until a declared Named stops it: a declared type
// holds only instances its own package's checker made and recorded, walked from that package's Instances, or from its
// export data (see ExpandReachable). An instance never stops it, since one is born lazily by expanding another.
//
// Every instance of a package go/types accepts is reached in the end, since it refuses one that holds an ever larger
// instance of itself, `type Ref[Element any] *Ref[[]Element]`, as an instantiation cycle. It types a package it refuses
// all the same, and says nothing of a cycle beside another error. So with refused, set where it refused the package or
// one its types may come from, the walk from each instance enters each generic that grows without end once
// (growingGenerics), and still reaches every instance of every other (#2xn3qbq).
func ExpandInstances(instances map[*ast.Ident]types.Instance, refused bool) {
	walk := expansionWalk{seen: map[types.Type]bool{}, stop: StopAtDeclared, methods: map[*types.TypeParam]bool{}}
	if refused {
		walk.growing = growingGenerics(instances)
	}
	for _, instance := range instances {
		if len(walk.growing) > 0 {
			walk.entered = map[*types.Named]bool{}
		}
		walk.walkType(instance.Type)
	}
}

// ExpandReachable expands every type go/types completes lazily that a package read from export data declares and
// reaches, as ExpandInstances does for a package checked from source. The gc importer reads its declared types whole,
// but an instance it holds, as strings.SplitSeq's iter.Seq[string], is expanded lazily like any other, and an export
// read records no Instances to start from. So the walk descends through every type a declaration names, each Named's
// methods and their signatures, and each instance's type arguments. A Named declared in another package, not an
// instance, stops it, since that package was expanded before this one could import it; an instance never does, since
// this package may hold it.
func ExpandReachable(readPackage *types.Package) {
	ExpandFrom(readPackage, map[types.Type]bool{}, StopAtForeign)
}

// ExpandFrom walks declared's declarations as ExpandReachable does, recording each type it walks in seen, and stops
// at the declared Named types stop names. A package read from export data was walked by no check, nor was any package
// its types reach that the importer read beside it, so a test's export importer walks through every one, with
// StopNever, sharing one seen across every package it is handed.
//
// Mutates: seen gains every type walked
func ExpandFrom(declared *types.Package, seen map[types.Type]bool, stop Stop) {
	walk := expansionWalk{home: declared, seen: seen, stop: stop, methods: map[*types.TypeParam]bool{}}
	scope := declared.Scope()
	for _, name := range scope.Names() {
		walk.object(scope.Lookup(name))
	}
}

// expansionWalk is one walk: the package whose declarations it walks (nil for a walk from instances), the types
// already walked, which declared Named types stop it, the type parameters of the methods walked that have their own
// (methodsOf), the generics whose instances never end, and those of them it has entered an instance of.
type expansionWalk struct {
	home    *types.Package
	seen    map[types.Type]bool
	stop    Stop
	methods map[*types.TypeParam]bool
	growing map[*types.Named]bool
	entered map[*types.Named]bool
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
		if walk.stops(typed) {
			return
		}
		if walk.growing[typed.Origin()] {
			if walk.entered[typed.Origin()] {
				// Left for the walk that starts from it, if its checker recorded it.
				delete(walk.seen, typed)
				return
			}
			walk.entered[typed.Origin()] = true
		}
		walk.walkType(typed.Underlying())
		walk.methodsOf(typed)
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

// methodsOf walks the signature of each method of named. A method may have type parameters of its own, as Map of
// `func (List[Element]) Map[Result any](func(Element) Result) List[Result]` does, and go/types gives each instance's
// method fresh ones: List[int] has a Map to a List[Result], whose own Map is to a List of another Result, and so on
// without end, in code go/types takes. So of an instance made of a method's own type parameter, a method with its own
// is left: the instance is a shape a signature writes, never the type of a value, so no checker asks that method of it.
func (walk expansionWalk) methodsOf(named *types.Named) {
	isShape := false
	for index := range named.TypeArgs().Len() {
		isShape = isShape || mentionsAny(named.TypeArgs().At(index), walk.methods)
	}
	for index := range named.NumMethods() {
		signature := named.Method(index).Signature()
		if signature.TypeParams().Len() > 0 && isShape {
			continue
		}
		for own := range signature.TypeParams().TypeParams() {
			walk.methods[own] = true
		}
		walk.walkType(signature)
	}
}

// stops reports whether named ends the walk: a declared Named, never an instance, that walk.stop names.
func (walk expansionWalk) stops(named *types.Named) bool {
	if named.Origin() != named {
		return false
	}
	switch walk.stop {
	case StopAtDeclared:
		return true
	case StopAtForeign:
		return named.Obj().Pkg() != walk.home
	case StopNever:
		return false
	default:
		// Invariant: a walk's stop is one of the three Stop constants.
		panic(fmt.Sprintf("type_expansion: no such stop %d", walk.stop))
	}
}

// tuple walks each variable's type in a parameter or result list.
func (walk expansionWalk) tuple(tuple *types.Tuple) {
	for index := range tuple.Len() {
		walk.walkType(tuple.At(index).Type())
	}
}
