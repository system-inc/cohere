package adamic

import "github.com/microsoft/TypeScript/tsc/shim/ast"

/*
 * flowKey names a type as the flow index names types (flowTypeNames): by its declaration, and for a generic type by
 * its type arguments beside it, or by its text when it has no declaration.
 *
 * open is a generic type one of whose arguments isn't settled, a free type parameter among them, or lies deeper than
 * flowNameDepth. It joins every instantiation of its declaration (flowAdmissions.reach), since `boxed<V>(box: Box<V>)`
 * really does receive a Box<number>. Every open instantiation of one declaration is one key.
 */
type flowKey struct {
	declaration *ast.Node
	text        string
	open        bool
}

// generic is whether key names one instantiation of a generic type, or an open one.
func (key flowKey) generic() bool {
	return key.declaration != nil && (key.open || key.text != "")
}
