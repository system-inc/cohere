package structure

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// parameterNodes flattens a parameter list, tolerating a nil one.
func parameterNodes(parameters *ast.NodeList) []*ast.Node {
	if parameters == nil {
		return nil
	}
	return parameters.Nodes
}

// parameterTypeNode returns a parameter's type annotation, or nil when it is untyped.
func parameterTypeNode(parameter *ast.Node) *ast.Node {
	if parameter == nil || parameter.Kind != ast.KindParameter {
		return nil
	}
	return parameter.AsParameterDeclaration().Type
}

// typeReferenceName returns the name of a plain type reference, or "" for anything else.
//
// Only an identifier-named reference is answered. A qualified name, `Orders.CardProps`, or a computed shape returns "",
// which a caller reads as a type it has no name to judge: its last segment alone names a type the file may not have.
func typeReferenceName(typeNode *ast.Node) string {
	if typeNode == nil || typeNode.Kind != ast.KindTypeReference {
		return ""
	}
	name := typeNode.AsTypeReferenceNode().TypeName
	if name == nil || name.Kind != ast.KindIdentifier {
		return ""
	}
	return name.Text()
}
