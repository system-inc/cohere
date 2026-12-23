package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// timerStarts are the default library's functions that start a timer, or ask for a frame or an idle moment, and answer
// its handle: the id its clearing function takes. In a browser's types that id is a number, and it is no length of time
// and no moment.
var timerStarts = map[string]bool{
	"setTimeout": true, "setInterval": true, "requestAnimationFrame": true, "requestIdleCallback": true,
}

// timerHandles tells a timer's handle from a time, both of which a browser's types write `number`. Whether a function
// is the default library's is told by its symbol, so one of the program's own named setTimeout answers no handle.
type timerHandles struct {
	program     rule.Program
	typeChecker *checker.Checker
}

// isNameOfOne reports the name of a declaration that holds a timer's handle and nothing else: one typed as a handle, a
// const whose value is one, or a shorthand key that reads such a const.
func (handles timerHandles) isNameOfOne(node *ast.Node) bool {
	declaration := namedDeclaration(node)
	switch declaration.Kind {
	case ast.KindShorthandPropertyAssignment:
		return handles.isRead(node)
	case ast.KindPropertyAssignment:
		return handles.isValue(declaration.Initializer())
	case ast.KindVariableDeclaration, ast.KindPropertyDeclaration, ast.KindPropertySignature, ast.KindParameter,
		ast.KindGetAccessor:
		return handles.isType(declaration.Type()) || handles.isConstOfOne(declaration)
	}
	return false
}

// isConstOfOne reports a const declared with a timer's handle as its value, whatever number its annotation says.
func (handles timerHandles) isConstOfOne(declaration *ast.Node) bool {
	return declaration.Kind == ast.KindVariableDeclaration && ast.IsVarConst(declaration) &&
		handles.isValue(declaration.Initializer())
}

// isValue reports an expression that is a timer's handle: a call that starts one, or a const that holds one, through
// parentheses and casts. A condition is one when a side is, and the other is one or nothing at all.
func (handles timerHandles) isValue(expression *ast.Node) bool {
	if expression == nil {
		return false
	}
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindCallExpression:
		return handles.isStart(value.Expression())
	case ast.KindIdentifier:
		return handles.isRead(value)
	case ast.KindConditionalExpression:
		sides := value.AsConditionalExpression()
		isWhenTrue, isWhenFalse := handles.isValue(sides.WhenTrue), handles.isValue(sides.WhenFalse)
		return isWhenTrue && (isWhenFalse || isNothing(sides.WhenFalse)) || isWhenFalse && isNothing(sides.WhenTrue)
	}
	return false
}

// isRead reports an identifier that reads a const of its own file holding a timer's handle. The const is declared
// before the identifier, so each const followed is an earlier one and two that name each other end.
func (handles timerHandles) isRead(identifier *ast.Node) bool {
	symbol := reference.ReadSymbol(handles.typeChecker, identifier)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	return ast.GetSourceFileOfNode(declaration) == ast.GetSourceFileOfNode(identifier) &&
		declaration.End() <= identifier.Pos() && handles.isConstOfOne(declaration)
}

// isType reports a handle's type as TypeScript writes one, `ReturnType<typeof setTimeout>`, alone or beside undefined
// or null (typeAlone). Both ReturnType and the function are the default library's.
func (handles timerHandles) isType(annotation *ast.Node) bool {
	alone := typeAlone(handles.program, handles.typeChecker, annotation)
	if alone == nil || alone.Kind != ast.KindTypeReference || len(alone.TypeArguments()) != 1 {
		return false
	}
	name, argument := alone.AsTypeReferenceNode().TypeName, alone.TypeArguments()[0]
	return name.Kind == ast.KindIdentifier && name.Text() == "ReturnType" && handles.isLibrary(name) &&
		argument.Kind == ast.KindTypeQuery && handles.isStart(argument.AsTypeQueryNode().ExprName)
}

// isStart reports a reference to a function of timerStarts, bare or read off `window`, `globalThis` or `self`.
func (handles timerHandles) isStart(function *ast.Node) bool {
	name := ast.SkipParentheses(function)
	switch name.Kind {
	case ast.KindPropertyAccessExpression:
		name = name.Name()
	case ast.KindQualifiedName:
		name = name.AsQualifiedName().Right
	}
	return name.Kind == ast.KindIdentifier && timerStarts[name.Text()] && handles.isLibrary(name)
}

// isLibrary reports a name of the default library's.
func (handles timerHandles) isLibrary(name *ast.Node) bool {
	return rule.IsSymbolFromDefaultLibrary(handles.program, handles.typeChecker.GetSymbolAtLocation(name))
}

// isNothing reports `undefined` or `null`, which a name that may hold a handle holds before and after.
func isNothing(expression *ast.Node) bool {
	value := ast.SkipParentheses(expression)
	return value.Kind == ast.KindNullKeyword || value.Kind == ast.KindIdentifier && value.Text() == "undefined"
}
