package core

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// unmodifiedLoopWriterIsCalledBack reports whether a write sits in a function that an object was handed before the loop
// and may call from a method the loop calls on it. This is where cohere is deliberately quieter than upstream.
//
//	deck.onFull(() => { isFull = true; });
//	while(!isFull) { deck.load(nextCard()); }
//
// Nothing here waits, so the write isn't one that runs while the loop is suspended: `load` runs it at once. ESLint sees
// a write outside the loop, in a function with no name the loop mentions, and reports it.
//
// Only the same object counts. `process.on('SIGINT', () => { isRunning = false; })` beside
// `while(isRunning) { work(); }` stays reported, since a loop that never waits never lets the signal in.
func unmodifiedLoopWriterIsCalledBack(
	ruleContext rule.Context,
	loop *ast.Node,
	modifier *ast.Node,
	referencesByDeclaration map[*ast.Node][]*ast.Node,
) bool {
	// Each function around the write that doesn't hold the loop too, since the one handed over may call another inside
	// it.
	for function := unmodifiedLoopNearestFunction(modifier); function != nil &&
		!functionInLoopIsUnder(loop, function); function = unmodifiedLoopNearestFunction(function) {
		for _, given := range unmodifiedLoopPlacesOf(function, referencesByDeclaration) {
			object := unmodifiedLoopObjectHanded(given)
			if object != nil && unmodifiedLoopIsHandedInTime(loop, given) &&
				unmodifiedLoopCallsMethodOf(ruleContext, loop, object) {
				return true
			}
		}
	}
	return false
}

// unmodifiedLoopPlacesOf is where a function is written or named: itself, and each mention of the name it is declared
// by or given to.
func unmodifiedLoopPlacesOf(function *ast.Node, referencesByDeclaration map[*ast.Node][]*ast.Node) []*ast.Node {
	declaration := function
	if named := pastErasedWrappers(function).Parent; ast.IsVariableDeclaration(named) {
		declaration = named
	}
	return append([]*ast.Node{function}, referencesByDeclaration[declaration]...)
}

// unmodifiedLoopObjectHanded is the object whose method is called with given as an argument, `deck` in
// `deck.onFull(given)`, and nil where given stands anywhere else.
func unmodifiedLoopObjectHanded(given *ast.Node) *ast.Node {
	argument := pastErasedWrappers(given)
	call := argument.Parent
	if !ast.IsCallExpression(call) || !slices.Contains(call.Arguments(), argument) {
		return nil
	}
	return unmodifiedLoopMethodObject(call)
}

// unmodifiedLoopMethodObject is the object a call calls a method of, or nil when it calls no method.
func unmodifiedLoopMethodObject(call *ast.Node) *ast.Node {
	if callee := pastErasedWrappersWithin(call.Expression()); ast.IsPropertyAccessExpression(callee) {
		return callee.Expression()
	}
	return nil
}

// unmodifiedLoopIsHandedInTime reports whether a function was handed over before the loop could need it: above the loop
// in the same function, or in a function around it.
func unmodifiedLoopIsHandedInTime(loop *ast.Node, given *ast.Node) bool {
	around := unmodifiedLoopNearestFunction(given)
	if around == unmodifiedLoopNearestFunction(loop) {
		return given.End() <= loop.Pos()
	}
	return around == nil || functionInLoopIsUnder(loop, around)
}

// unmodifiedLoopCallsMethodOf reports whether the part of a loop that runs each iteration calls a method of object.
func unmodifiedLoopCallsMethodOf(ruleContext rule.Context, loop *ast.Node, object *ast.Node) bool {
	found := false
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		if found {
			return true
		}
		if ast.IsCallExpression(node) && unmodifiedLoopIsInLoop(loop, node) {
			called := unmodifiedLoopMethodObject(node)
			found = called != nil && isSameReference(called, object) &&
				unmodifiedLoopSharesRoot(ruleContext, called, object)
		}
		return found || node.ForEachChild(walk)
	}
	return loop.ForEachChild(walk)
}

// unmodifiedLoopSharesRoot reports whether two references written the same way begin at one binding, and not at two
// that share a name.
func unmodifiedLoopSharesRoot(ruleContext rule.Context, first *ast.Node, second *ast.Node) bool {
	rootOf := func(expression *ast.Node) *ast.Node {
		root := pastErasedWrappersWithin(expression)
		for ast.IsAccessExpression(root) {
			root = pastErasedWrappersWithin(accessedObject(root))
		}
		return root
	}
	firstRoot, secondRoot := rootOf(first), rootOf(second)
	if !ast.IsIdentifier(firstRoot) || !ast.IsIdentifier(secondRoot) {
		// `this`, which isSameReference has told apart from a name.
		return true
	}
	return ruleContext.TypeChecker.GetSymbolAtLocation(firstRoot) ==
		ruleContext.TypeChecker.GetSymbolAtLocation(secondRoot)
}
