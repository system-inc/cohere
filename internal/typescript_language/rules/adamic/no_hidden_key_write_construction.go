package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// functionOwnMembers are the keys a callable construction never writes (Adamic.md#shapes.callable-construction): a
// function's own `name`, `length`, `prototype`, `arguments` and `caller`, and `Function.prototype`'s `call`,
// `apply`, `bind` and `toString`. Writing `name` or `length` throws, and the rest change what the function is.
var functionOwnMembers = []string{
	"name", "length", "prototype", "arguments", "caller", "call", "apply", "bind", "toString",
}

// callableConstruction reports whether a call of lib's key-writing functions builds a callable with its members, the
// construction Adamic.md#shapes.callable-construction admits (#z8m7w3r): no reference to the function exists before
// its members are on it, so the first time anything observes it, it already has its whole shape. All of these hold:
//
//  1. The first argument, past parentheses, is a function or arrow expression written in place, a function expression
//     with no name of its own. A named function or any other reference is held elsewhere before the write.
//  2. The second and last argument, past parentheses, is an object literal whose every member has its key written
//     out, an identifier or a string literal, and each key is a property of the declared result type. A spread, a
//     computed key and `__proto__` are refused.
//  3. The call is directly a `return` or a `const` initializer, and the result's declared type (declaredResult) is
//     no union and has a call signature: a function type intersected with an object type, or an interface with one.
//  4. No key is one of functionOwnMembers.
//  5. The call is lib's own `Object.assign`, as libraryFunction resolved it by symbol.
//  6. Every member is a data property, a property assignment, a shorthand or a method, never an accessor, and is
//     readonly in the declared type, where it is no accessor either. So the construction is also the last write.
//
// The ruling's seventh condition, that stage 0 answers such a callable NotYet in .a and native, is the compiler's,
// not this rule's: the rule only admits.
func (writes noHiddenKeyWrite) callableConstruction(written string, call *ast.Node) bool {
	if written != "ObjectConstructor.assign" {
		return false
	}
	arguments := call.AsCallExpression().Arguments.Nodes
	if len(arguments) != 2 {
		return false
	}
	made := ast.SkipParentheses(arguments[0])
	switch made.Kind {
	case ast.KindArrowFunction:
	case ast.KindFunctionExpression:
		if made.Name() != nil {
			return false
		}
	default:
		return false
	}
	declared := writes.declaredResult(call)
	if declared == nil {
		return false
	}
	members := ast.SkipParentheses(arguments[1])
	if members.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	typeChecker := writes.ruleContext.TypeChecker
	for _, member := range members.AsObjectLiteralExpression().Properties.Nodes {
		switch member.Kind {
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment, ast.KindMethodDeclaration:
		default:
			return false
		}
		name := member.Name()
		if name == nil || name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral {
			return false
		}
		key := name.Text()
		if key == "__proto__" || slices.Contains(functionOwnMembers, key) {
			return false
		}
		property := typeChecker.GetPropertyOfType(declared, key)
		if property == nil || !typeChecker.IsReadonlySymbol(property) || declaredAsAccessor(property) {
			return false
		}
	}
	return true
}

// declaredResult is the type a call's result is declared as when the call is directly a `return` or a `const`
// initializer: the containing function's written return type, or the `const`'s written type, an identifier bound
// and not a destructuring. It is nil when the call is anything else, when no type is written, since an inferred type
// is the call's own and declares nothing, and when the declared type is a union or has no call signature.
func (writes noHiddenKeyWrite) declaredResult(call *ast.Node) *checker.Type {
	parent := call.Parent
	var annotation *ast.Node
	switch parent.Kind {
	case ast.KindReturnStatement:
		function := ast.GetContainingFunction(parent)
		if function == nil {
			return nil
		}
		annotation = function.Type()
	case ast.KindVariableDeclaration:
		if parent.Initializer() != call || !ast.IsVarConst(parent) || parent.Name().Kind != ast.KindIdentifier {
			return nil
		}
		annotation = parent.Type()
	default:
		return nil
	}
	if annotation == nil {
		return nil
	}
	typeChecker := writes.ruleContext.TypeChecker
	declared := typeChecker.GetTypeFromTypeNode(annotation)
	if declared == nil || type_checking.IsUnionType(declared) ||
		len(typeChecker.GetSignaturesOfType(declared, checker.SignatureKindCall)) == 0 {
		return nil
	}
	return declared
}

// declaredAsAccessor reports whether any declaration of a property is a get or set accessor, which tsc reads as
// readonly when it has no setter but which is no data property.
func declaredAsAccessor(property *ast.Symbol) bool {
	return slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
		return declaration.Kind == ast.KindGetAccessor || declaration.Kind == ast.KindSetAccessor
	})
}
