package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * unsafeReturnChain reads a returned promise back through the calls that made it, `get(url).then(read).catch(handle)`,
 * for where its `any` comes from (#yc7pnyb). The last `then` or `catch` gives the promise its value, a `finally` passes
 * on what came before it, and a chain kept in a constant of this file first is the same chain.
 */
type unsafeReturnChain struct {
	ruleContext rule.Context

	// program is ruleContext's, named where the rule starts a chain, so what the rule reads of it is said there.
	program rule.Program

	// readFor is the returned value the chain is read for. A callback around it can't be what speaks for it.
	readFor *ast.Node

	// followed is each constant read through so far, so one that waits for itself is read once.
	followed []*ast.Symbol
}

// lastLink is the last `then` or `catch` of the chain that made promise, or nil where none did.
func (chain *unsafeReturnChain) lastLink(promise *ast.Node) *ast.Node {
	made := ast.SkipParentheses(promise)
	if made.Kind == ast.KindIdentifier {
		initializer, symbol := reference.ConstantInitializer(chain.ruleContext, made)
		if initializer == nil || slices.Contains(chain.followed, symbol) {
			return nil
		}
		chain.followed = append(chain.followed, symbol)
		return chain.lastLink(initializer)
	}
	if !ast.IsCallExpression(made) || !ast.IsPropertyAccessExpression(made.Expression()) {
		return nil
	}
	switch made.Expression().Name().Text() {
	case "then", "catch":
		return made
	case "finally":
		return chain.lastLink(made.Expression().Expression())
	}
	return nil
}

/*
 * isSaidInCallback is whether the `any` promise resolves to is already reported at the callback it comes from, so one
 * loss is one finding:
 *
 *	return fetch(url).then((response) => response.json()).then((data) => data.person);
 *	                                                                     ^ reported here
 *
 * A callback that returns a chain of its own is read into as well. One that returns `response.json()` itself is not
 * reported, since nothing is promised there, and neither is a function given by name, so for those the return speaks.
 */
func (chain *unsafeReturnChain) isSaidInCallback(promise *ast.Node) bool {
	for link := chain.lastLink(promise); link != nil; link = chain.lastLink(link.Expression().Expression()) {
		if slices.ContainsFunc(link.Arguments(), chain.isSaidIn) {
			return true
		}
		if link.Expression().Name().Text() == "then" {
			return false
		}
	}
	return false
}

// isSaidIn is whether the rule reports a return of argument, a function written where it's handed over, or a callback
// of the chain it returns.
func (chain *unsafeReturnChain) isSaidIn(argument *ast.Node) bool {
	callback := ast.SkipParentheses(argument)
	if !unsafeReturnIsWrittenInPlace(callback) || callback.Body() == nil ||
		ast.FindAncestor(chain.readFor, func(around *ast.Node) bool { return around == callback }) != nil {
		return false
	}
	isSaidAt := func(returned *ast.Node) bool {
		_, isReported := judgeUnsafeReturn(chain.ruleContext, returned, chain)
		return isReported || chain.isSaidInCallback(returned)
	}
	if callback.Body().Kind != ast.KindBlock {
		return isSaidAt(callback.Body())
	}
	return ast.ForEachReturnStatement(callback.Body(), func(statement *ast.Node) bool {
		returned := statement.AsReturnStatement().Expression
		return returned != nil && isSaidAt(returned)
	})
}

// unsafeReturnIsWrittenInPlace is whether node is a function written out, and not one given by name.
func unsafeReturnIsWrittenInPlace(node *ast.Node) bool {
	return node.Kind == ast.KindArrowFunction || node.Kind == ast.KindFunctionExpression
}

/*
 * handlerThatLosesTheType is a rejection handler that turns a typed promise into one of `any`, and nil where the `any`
 * comes from anywhere else:
 *
 *	return load().then(toHeroes).catch(this.handleError);     handleError(error: any): Promise<any>
 *
 * It is a `catch`'s argument or a `then`'s second, given by name, and givenTo says which. One written in place is a
 * callback like any other, and where the promise was `any` before it, the data was unchecked already and the handler is
 * not the cause.
 */
func (chain *unsafeReturnChain) handlerThatLosesTheType(promise *ast.Node) (handler *ast.Node, givenTo string) {
	for link := chain.lastLink(promise); link != nil; link = chain.lastLink(link.Expression().Expression()) {
		before, arguments := link.Expression().Expression(), link.Arguments()
		if link.Expression().Name().Text() == "catch" {
			if len(arguments) > 0 && !chain.isAny(before) && chain.isLooseHandler(arguments[0]) {
				return ast.SkipParentheses(arguments[0]), "catch"
			}
			continue
		}
		// What is resolved to where nothing is rejected is what the first argument makes of it, or where that is no
		// function, what came before.
		if len(arguments) < 2 || !chain.isLooseHandler(arguments[1]) || chain.returnsAny(arguments[0]) ||
			len(chain.signaturesOf(arguments[0])) == 0 && chain.isAny(before) {
			return nil, ""
		}
		return ast.SkipParentheses(arguments[1]), "then"
	}
	return nil, ""
}

// isLooseHandler is whether handler is a function given by name that returns `any`, or a promise of it.
func (chain *unsafeReturnChain) isLooseHandler(handler *ast.Node) bool {
	return !unsafeReturnIsWrittenInPlace(ast.SkipParentheses(handler)) && chain.returnsAny(handler)
}

// isAny is whether node is `any`, or a promise of it.
func (chain *unsafeReturnChain) isAny(node *ast.Node) bool {
	return chain.isAnyType(chain.ruleContext.TypeChecker.GetTypeAtLocation(node), node)
}

// returnsAny is whether node is a function that returns `any`, or a promise of it.
func (chain *unsafeReturnChain) returnsAny(node *ast.Node) bool {
	return slices.ContainsFunc(chain.signaturesOf(node), func(signature *checker.Signature) bool {
		return chain.isAnyType(chain.ruleContext.TypeChecker.GetReturnTypeOfSignature(signature), node)
	})
}

func (chain *unsafeReturnChain) signaturesOf(node *ast.Node) []*checker.Signature {
	typeChecker := chain.ruleContext.TypeChecker
	return type_checking.CollectAllCallSignatures(typeChecker, typeChecker.GetTypeAtLocation(node))
}

func (chain *unsafeReturnChain) isAnyType(subject *checker.Type, node *ast.Node) bool {
	switch type_checking.DiscriminateAnyType(subject, chain.ruleContext.TypeChecker, chain.program, node) {
	case type_checking.DiscriminatedAnyTypeAny, type_checking.DiscriminatedAnyTypePromiseAny:
		return true
	}
	return false
}
