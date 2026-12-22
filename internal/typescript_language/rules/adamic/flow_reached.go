package adamic

import "github.com/microsoft/TypeScript/tsc/shim/ast"

/*
 * flowReached is every type a value can be carried to, and the declaration of each generic one among them. A generic
 * type is reached when that instantiation is, when an open one of its declaration is, whose type parameter may stand
 * for its arguments, or, when it is open itself, when any instantiation is.
 */
type flowReached struct {
	keys     map[flowKey]bool
	generics map[*ast.Node]bool
}

// holds is whether key is among the types reached.
func (reached *flowReached) holds(key flowKey) bool {
	if reached.keys[key] {
		return true
	}
	if !key.generic() {
		return false
	}
	if key.open {
		return reached.generics[key.declaration]
	}
	return reached.keys[flowKey{declaration: key.declaration, open: true}]
}
