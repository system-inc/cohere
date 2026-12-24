package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// timerStarts are the platform's functions that start a timer, or ask for a frame or an idle moment, and answer
// its handle, each with whether its second argument is the length it waits. The handle is the id a clearing function
// takes. In a browser's types that id is a number, and it is no length of time and no moment.
var timerStarts = map[string]bool{
	"setTimeout": true, "setInterval": true, "requestAnimationFrame": false, "requestIdleCallback": false,
}

// timerClears are the platform's functions that take a handle and stop what it names.
var timerClears = map[string]bool{
	"clearTimeout": true, "clearInterval": true, "cancelAnimationFrame": true, "cancelIdleCallback": true,
}

// timerHandles tells a timer's handle from a time, both of which a browser's types write `number`. Whether a function
// is the platform's is told by its symbol (isPlatforms), so one of the program's own named setTimeout answers no
// handle. program is the rule's own, handed in so the rule declares what is read of it.
type timerHandles struct {
	ruleContext rule.Context
	program     rule.Program
	globals     *globalSymbols
}

// isNameOfOne reports the name of a declaration that holds a timer's handle and never a length, by what its file does
// with the name (timerHandleSearch).
func (handles timerHandles) isNameOfOne(node *ast.Node) bool {
	search := timerHandleSearch{handles: handles, sources: []timerHandleSource{{declaration: namedDeclaration(node)}}}
	return search.findsOnlyAHandle()
}

// isType reports a handle's type as TypeScript writes one, `ReturnType<typeof setTimeout>`, alone or beside undefined
// or null (typeAlone). ReturnType is the default library's, and the function the platform's.
func (handles timerHandles) isType(annotation *ast.Node) bool {
	alone := typeAlone(handles.program, handles.ruleContext.TypeChecker, annotation)
	if alone == nil || alone.Kind != ast.KindTypeReference || len(alone.TypeArguments()) != 1 {
		return false
	}
	name, argument := alone.AsTypeReferenceNode().TypeName, alone.TypeArguments()[0]
	return name.Kind == ast.KindIdentifier && name.Text() == "ReturnType" && handles.isLibraryType(name) &&
		argument.Kind == ast.KindTypeQuery && handles.isStart(argument.AsTypeQueryNode().ExprName)
}

// isLibraryType reports a type's name the default library declares.
func (handles timerHandles) isLibraryType(name *ast.Node) bool {
	return rule.IsSymbolFromDefaultLibrary(
		handles.program,
		handles.ruleContext.TypeChecker.GetSymbolAtLocation(name),
	)
}

// isStart reports a reference to a function of timerStarts.
func (handles timerHandles) isStart(function *ast.Node) bool {
	name := functionNameNode(function)
	if name == nil {
		return false
	}
	_, isStart := timerStarts[name.Text()]
	return isStart && handles.isPlatforms(function)
}

// isWaiting reports a reference to a function of timerStarts whose second argument is the length it waits.
func (handles timerHandles) isWaiting(function *ast.Node) bool {
	name := functionNameNode(function)
	return name != nil && timerStarts[name.Text()] && handles.isPlatforms(function)
}

// isClear reports a reference to a function of timerClears.
func (handles timerHandles) isClear(function *ast.Node) bool {
	name := functionNameNode(function)
	return name != nil && timerClears[name.Text()] && handles.isPlatforms(function)
}

// isPlatforms reports a reference to what the platform a program runs on gives it: a global only declaration files
// declare (globalSymbols), the default library's, an installed package's where there is no DOM, as for a Worker or
// React Native, or the project's own, as the file `wrangler types` writes is.
//
// A member such a file declares is the platform's when the default library declares it, or when it's read off an object
// that is the platform's, as `self.setTimeout` is, since a package may name a function of its own setTimeout.
func (handles timerHandles) isPlatforms(reference *ast.Node) bool {
	name := functionNameNode(reference)
	if name == nil {
		return false
	}
	if handles.globals.isGlobal(handles.ruleContext, name, name.Text()) {
		return true
	}
	owner := ownerOf(ast.SkipParentheses(reference))
	symbol := handles.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	return owner != nil && rule.IsDeclaredOnlyInDeclarationFiles(symbol) &&
		(rule.IsSymbolFromDefaultLibrary(handles.program, symbol) || handles.isPlatforms(owner))
}

// ownerOf is what a member's reference reads it off, and nil for a name that stands alone.
func ownerOf(reference *ast.Node) *ast.Node {
	switch reference.Kind {
	case ast.KindPropertyAccessExpression:
		return reference.Expression()
	case ast.KindQualifiedName:
		return reference.AsQualifiedName().Left
	}
	return nil
}

// functionNameNode is the identifier a function is referred to by, its own or a member's read off `window`,
// `globalThis` or anything else, and nil for a function referred to any other way.
func functionNameNode(function *ast.Node) *ast.Node {
	name := ast.SkipParentheses(function)
	switch name.Kind {
	case ast.KindPropertyAccessExpression:
		name = name.Name()
	case ast.KindQualifiedName:
		name = name.AsQualifiedName().Right
	}
	if name.Kind != ast.KindIdentifier {
		return nil
	}
	return name
}
