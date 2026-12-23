package type_expansion

import (
	"go/ast"
	"go/types"
)

// parameter is one type parameter of a generic type, by its place in the generic's list, since a method names its
// receiver's parameters anew.
type parameter struct {
	generic *types.Named
	index   int
}

// flows are how the type arguments of generic types flow into one another, read from their declarations: from a
// parameter to each one an instance written there gives it to, and whether any gives it inside a larger type, `[]Left`
// rather than `Left`.
type flows struct {
	// parameters is the parameter each go/types type parameter is, a declaration's own and each method's receiver's.
	parameters map[*types.TypeParam]parameter
	into       map[parameter]map[parameter]bool
	declared   map[*types.Named]bool
}

// growingGenerics are the generics whose instances may never end, among those instances are made of and those their
// declarations hold: a parameter of each flows back to itself inside a larger type, as Element of
// `type Ref[Element any] *Ref[[]Element]` does, which is go/types' own test of an instantiation cycle. Every other
// generic's instances end, however they hold one another: a Pair[Left, Right] whose method returns a
// Pair[Right, Left] swaps its arguments and never enlarges them. A chain of instances is endless only by entering some
// of these again and again, so a walk that enters each once ends.
func growingGenerics(instances map[*ast.Ident]types.Instance) map[*types.Named]bool {
	read := flows{parameters: map[*types.TypeParam]parameter{}, into: map[parameter]map[parameter]bool{},
		declared: map[*types.Named]bool{}}
	for _, instance := range instances {
		read.written(instance.Type)
	}
	growing := map[*types.Named]bool{}
	for from, targets := range read.into {
		for to, enlarges := range targets {
			if enlarges && read.reaches(to, from) {
				growing[from.generic], growing[to.generic] = true, true
			}
		}
	}
	return growing
}

// written reads each instance written in typed, and the declaration of each one's generic, once.
func (read flows) written(typed types.Type) {
	eachNamed(typed, func(named *types.Named) {
		if named.TypeArgs().Len() == 0 {
			// A type that is no instance holds only instances its own package's checker recorded.
			return
		}
		generic := named.Origin()
		read.declaration(generic)
		for index := range named.TypeArgs().Len() {
			read.argument(named.TypeArgs().At(index), parameter{generic: generic, index: index})
		}
	})
}

// declaration reads what generic's declaration writes, its underlying type and its methods' signatures.
func (read flows) declaration(generic *types.Named) {
	if read.declared[generic] {
		return
	}
	read.declared[generic] = true
	read.name(generic, generic.TypeParams())
	for index := range generic.NumMethods() {
		read.name(generic, generic.Method(index).Signature().RecvTypeParams())
	}
	read.written(generic.Underlying())
	for index := range generic.NumMethods() {
		read.written(generic.Method(index).Type())
	}
}

// name gives each of declared, generic's parameters as one place writes them, the parameter it is.
func (read flows) name(generic *types.Named, declared *types.TypeParamList) {
	for index := range declared.Len() {
		read.parameters[declared.At(index)] = parameter{generic: generic, index: index}
	}
}

// argument reads the flow of every parameter argument names into to.
func (read flows) argument(argument types.Type, to parameter) {
	_, isWhole := types.Unalias(argument).(*types.TypeParam)
	eachParameter(argument, func(named *types.TypeParam) {
		from, isGenerics := read.parameters[named]
		if !isGenerics {
			// A function's or a method's own, which nothing flows into, so no cycle comes back through it.
			return
		}
		if read.into[from] == nil {
			read.into[from] = map[parameter]bool{}
		}
		read.into[from][to] = read.into[from][to] || !isWhole
	})
}

// reaches reports whether from flows to to, through any number of parameters.
func (read flows) reaches(from parameter, to parameter) bool {
	seen := map[parameter]bool{from: true}
	for pending := []parameter{from}; len(pending) > 0; {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if current == to {
			return true
		}
		for next := range read.into[current] {
			if !seen[next] {
				seen[next] = true
				pending = append(pending, next)
			}
		}
	}
	return false
}

// eachNamed hands visit each named type typed writes, its type arguments' too, and enters no declaration.
func eachNamed(typed types.Type, visit func(named *types.Named)) {
	eachWritten(typed, func(written types.Type) {
		if named, isNamed := written.(*types.Named); isNamed {
			visit(named)
		}
	})
}

// eachParameter hands visit each type parameter typed writes, and enters no declaration.
func eachParameter(typed types.Type, visit func(named *types.TypeParam)) {
	eachWritten(typed, func(written types.Type) {
		if named, isParameter := written.(*types.TypeParam); isParameter {
			visit(named)
		}
	})
}
