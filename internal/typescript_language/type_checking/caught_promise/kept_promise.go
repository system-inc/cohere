package caught_promise

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
)

// keptPromise is a promise kept in a variable of its own: `const answer = load(); show('loading'); await answer;`.
//
// It's heard of where the next `await` after it takes it in, as nothing can fail in between that the function would
// wait for. Where that one waits for anything else, or the function may leave before it, the promise can fail with
// nobody there to hear.
type keptPromise struct {
	loose    loosePromises
	variable *ast.Symbol
}

// takenNext is what becomes of the promises that declaration, a variable's, starts with. It is letGo for all but a
// plain name in a statement of its own.
func (loose loosePromises) takenNext(declaration *ast.Node) taking {
	list := declaration.Parent
	if !ast.IsIdentifier(declaration.Name()) || !ast.IsVariableStatement(list.Parent) ||
		!ast.IsBlock(list.Parent.Parent) {
		return letGo
	}
	beside := list.AsVariableDeclarationList().Declarations.Nodes
	if slices.ContainsFunc(beside[slices.Index(beside, declaration)+1:], func(later *ast.Node) bool {
		return findsInOwnCode(later, waitsOrLeaves)
	}) {
		return letGo
	}
	statements := list.Parent.Parent.Statements()
	kept := keptPromise{
		loose:    loose,
		variable: loose.judgment.ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name()),
	}
	return kept.nextIn(statements[slices.Index(statements, list.Parent)+1:])
}

// waitsOrLeaves is whether the function may stop at node, to wait for something or for good.
func waitsOrLeaves(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindAwaitExpression, ast.KindYieldExpression, ast.KindReturnStatement, ast.KindThrowStatement,
		ast.KindBreakStatement, ast.KindContinueStatement:
		return true
	case ast.KindForOfStatement:
		return node.AsForInOrOfStatement().AwaitModifier != nil
	case ast.KindVariableDeclarationList:
		return node.Flags&ast.NodeFlagsAwaitUsing == ast.NodeFlagsAwaitUsing
	}
	return false
}

// nextIn is what the first of statements that waits or leaves does with the promise.
func (kept keptPromise) nextIn(statements []*ast.Node) taking {
	at := slices.IndexFunc(statements, func(statement *ast.Node) bool {
		return findsInOwnCode(statement, waitsOrLeaves)
	})
	if at < 0 {
		return letGo
	}
	switch statement := statements[at]; statement.Kind {
	case ast.KindExpressionStatement, ast.KindReturnStatement, ast.KindIfStatement:
		if statement.Expression() != nil {
			return kept.firstIn(statement.Expression())
		}
	case ast.KindVariableStatement:
		return kept.firstIn(statement.AsVariableStatement().DeclarationList)
	case ast.KindTryStatement:
		return kept.nextIn(statement.AsTryStatement().TryBlock.Statements())
	}
	return letGo
}

// firstIn is what the first `await` in code does with the promise, as code runs. An `await` that may be passed by, on
// the right of `&&` say, takes nothing in for certain.
func (kept keptPromise) firstIn(code *ast.Node) taking {
	taken := letGo
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsFunctionLike(node) {
			return false
		}
		always := node
		switch {
		case ast.IsConditionalExpression(node):
			always = node.AsConditionalExpression().Condition
		case isChosenByItsLeft(node):
			always = node.AsBinaryExpression().Left
		case ast.IsOptionalChain(node):
			always = node.Expression()
		}
		if always != node {
			return visit(always) || findsInOwnCode(node, waitsOrLeaves)
		}
		if node.ForEachChild(visit) {
			return true
		}
		if ast.IsAwaitExpression(node) {
			taken = kept.takenBy(node.Expression(), awaited)
			return true
		}
		return waitsOrLeaves(node)
	}
	visit(code)
	return taken
}

// isChosenByItsLeft is whether node is `ready && save()` or its like, whose right side may never run.
func isChosenByItsLeft(node *ast.Node) bool {
	if !ast.IsBinaryExpression(node) {
		return false
	}
	switch node.AsBinaryExpression().OperatorToken.Kind {
	case ast.KindAmpersandAmpersandToken, ast.KindBarBarToken, ast.KindQuestionQuestionToken,
		ast.KindAmpersandAmpersandEqualsToken, ast.KindBarBarEqualsToken, ast.KindQuestionQuestionEqualsToken:
		return true
	}
	return false
}

// takenBy is what becomes of the promise in expression, whose own value is taken as taken.
func (kept keptPromise) takenBy(expression *ast.Node, taken taking) taking {
	read := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	switch {
	case ast.IsIdentifier(read):
		if reference.ReadSymbol(kept.loose.judgment.ruleContext.TypeChecker, read) == kept.variable {
			return taken
		}
	case ast.IsArrayLiteralExpression(read) && taken == allAwaited:
		for _, element := range read.Elements() {
			item, itemTaken := element, awaited
			if ast.IsSpreadElement(element) {
				item, itemTaken = element.Expression(), allAwaited
			}
			if found := kept.takenBy(item, itemTaken); found != letGo {
				return found
			}
		}
	case ast.IsCallExpression(read) && ast.IsPropertyAccessExpression(read.Expression()):
		receiver, handed := kept.loose.takenByCall(read)
		if receiver != letGo {
			return kept.takenBy(read.Expression().Expression(), receiver)
		}
		if handed != letGo && len(read.Arguments()) > 0 {
			return kept.takenBy(read.Arguments()[0], handed)
		}
	}
	return letGo
}
