package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// The exact result's messages, beside the contract's others in `policy/messages/single-spread.json`.
var (
	inexactReturnText          = policy.MessageOf(singleSpreadName, "inexactReturn")
	hiddenKeyReturnText        = policy.MessageOf(singleSpreadName, "hiddenKeyReturn")
	unmarkedResultHereText     = policy.MessageOf(singleSpreadName, "unmarkedResultHere")
	unmarkedResultOverrideText = policy.MessageOf(singleSpreadName, "unmarkedResultOverride")
)

/*
 * # A function's result declared exact (#3b0v08n, Adamic's ruling on form 2)
 *
 * The parameter contract's mirror: a function, method or getter whose declared return type is the ExactType marker,
 * `function mergedShapeOf<Shape, Additional>(...): ExactType<Shape & Additional>`, promises every caller a value that
 * carries exactly the keys its type names, and holds its body to it.
 *
 *  - Where the marker counts: the outermost declared return type, or `ExactType<S> | undefined`, of a function
 *    declaration or a class's method or getter whose implementation has a body, an overload's signature included
 *    (exactResultHolder). Anywhere else it is misplaced and reported: a function type literal, an interface's or a
 *    type literal's method signature, an abstract method, an object literal's method, an arrow or a function
 *    expression, a generator, and `Promise<ExactType<S>>`, a generic argument.
 *  - Every `return` expression is an acquisition: a fresh literal, a spread of exact values, or another exact origin
 *    (exactHeld), whose type names no key the declared result's leaves out. `undefined` holds no key.
 *  - A call to it, and a read of such a getter, is an exact origin (exactResultCalled, exactResultRead).
 *  - Every overload, the implementation and every override agree, as an exact parameter's do
 *    (exact_parameter_reach.go). An override without the marker is reported, since a read through the base type
 *    trusts it, and so is an overload without it.
 *
 * A type parameter argument counts as (c) has it for a parameter: the function's own, named in its signature beyond
 * the marker (exactTypeParameterBound). A declaration file's marker is not read.
 */

// exactResultHolder is whether a declaration is one whose declared return type may carry the marker: a function
// declaration or a class's method or getter, not a generator, outside a declaration file, whose symbol has a
// declaration of that kind with a body.
func exactResultHolder(declaration *ast.Node) bool {
	if declaration == nil {
		return false
	}
	switch declaration.Kind {
	case ast.KindFunctionDeclaration:
	case ast.KindMethodDeclaration, ast.KindGetAccessor:
		// An object literal's member can be replaced, so nothing ties every call to its body. An abstract method has
		// no body anywhere, which the check below refuses.
		if declaration.Parent == nil || !ast.IsClassLike(declaration.Parent) {
			return false
		}
	default:
		return false
	}
	file := ast.GetSourceFileOfNode(declaration)
	if file == nil || file.IsDeclarationFile || ast.GetFunctionFlags(declaration)&ast.FunctionFlagsGenerator != 0 {
		return false
	}
	if declaration.Body() != nil {
		return true
	}
	symbol := declaration.Symbol()
	if symbol == nil {
		return false
	}
	for _, other := range symbol.Declarations() {
		if other.Kind == declaration.Kind && other.Body() != nil {
			return true
		}
	}
	return false
}

// exactResultMarked is whether a declaration declares its result exact: it may hold the marker (exactResultHolder),
// its declared return type is the marker, and the marker's type parameter, if it names one, is one (c) admits.
func exactResultMarked(typeChecker *checker.Checker, declaration *ast.Node) bool {
	if !exactResultHolder(declaration) || declaration.Type() == nil {
		return false
	}
	reference, typeParameter := exactMarkerOf(typeChecker, declaration)
	return reference != nil &&
		(typeParameter == nil || exactTypeParameterBound(typeChecker, typeParameter, reference, declaration))
}

// exactResultCalled is whether a call's result is exact: the declaration its resolved signature comes from declares
// its result exact.
func exactResultCalled(typeChecker *checker.Checker, call *ast.Node) bool {
	signature := typeChecker.GetResolvedSignature(call)
	return signature != nil && exactResultMarked(typeChecker, signature.Declaration())
}

// exactResultRead is whether a read of property is a getter that declares its result exact.
func exactResultRead(typeChecker *checker.Checker, property *ast.Symbol) bool {
	if property == nil || property.Flags()&ast.SymbolFlagsGetAccessor == 0 {
		return false
	}
	for _, declaration := range property.Declarations() {
		if declaration.Kind == ast.KindGetAccessor && exactResultMarked(typeChecker, declaration) {
			return true
		}
	}
	return false
}

// exactResultJudge reports, for a declaration that may declare its result exact, each return its marker holds to
// the contract that isn't exact or names a key the result's type leaves out, and each declaration of its chain that
// disagrees: an overload without the marker where another has it, and an override without it of a member with it.
func exactResultJudge(typeChecker *checker.Checker, report func(*ast.Node, policy.MessageHandle,
	map[string]string)) func(node *ast.Node) {
	return func(declaration *ast.Node) {
		if !exactResultHolder(declaration) {
			return
		}
		name := declaration.Name()
		if name == nil {
			name = declaration
		}
		marked := exactResultMarked(typeChecker, declaration)
		if marked && declaration.Body() != nil {
			resultType := checker.CheckerGetTypeFromTypeNode(typeChecker, declaration.Type())
			values := map[string]string{"callee": exactName(declaration)}
			ast.ForEachReturnStatement(declaration.Body(), func(statement *ast.Node) bool {
				value := statement.Expression()
				if value == nil || exactUndefined(typeChecker, value) {
					return false
				}
				if !exactHeld(typeChecker, value) {
					report(value, inexactReturnText, values)
					return false
				}
				valueType := typeChecker.GetTypeAtLocation(value)
				if !exactKeysFit(typeChecker, valueType, resultType) {
					report(value, hiddenKeyReturnText, map[string]string{"callee": values["callee"],
						"source": typeChecker.TypeToString(valueType), "target": typeChecker.TypeToString(resultType)})
				}
				return false
			})
		}
		if marked {
			return
		}
		if symbol := declaration.Symbol(); symbol != nil {
			for _, other := range symbol.Declarations() {
				if other != declaration && other.Kind == declaration.Kind && exactResultMarked(typeChecker, other) {
					report(name, unmarkedResultHereText, map[string]string{"other": exactName(other)})
					return
				}
			}
		}
		if declaration.Kind == ast.KindFunctionDeclaration {
			return
		}
		for _, base := range type_checking.OverriddenMembers(typeChecker, declaration, everyDeclaration) {
			if exactResultMarked(typeChecker, base) {
				report(name, unmarkedResultOverrideText, map[string]string{"other": exactName(base)})
				return
			}
		}
	}
}
