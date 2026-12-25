// Package semicolon_insertion answers whether a repair needs a semicolon to keep two statements apart.
//
// JavaScript ends a statement at a line break only where the next line can't go on with it. So a repair that gives a
// statement a new first character, or takes away the type that ended one, can join two statements: `log⏎Array(1, 2)`
// rewritten to `log⏎[1, 2]` reads an element of `log`. A semicolon where none is needed is as wrong. After the head of
// a loop it is the loop's whole body, and the statement meant to repeat runs once, behind it.
//
// The questions are ESLint's `isStartOfExpressionStatement` and `needsPrecedingSemicolon`, asked of the tree instead of
// the token before. `needsPrecedingSemicolon` is asked of an opening parenthesis, bracket or backtick, and `/` and `<`
// are answered here too: they go on with some code the others don't, `count++` and `value as Type` among it.
package semicolon_insertion

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// lineBreaks are the characters JavaScript ends a line at.
const lineBreaks = "\n\r\u2028\u2029"

// StatementStartedBy is the expression statement that begins with node, nil where node begins none.
func StatementStartedBy(node *ast.Node) *ast.Node {
	for ancestor := node.Parent; ancestor != nil && ancestor.Pos() == node.Pos(); ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindExpressionStatement {
			return ancestor
		}
	}
	return nil
}

// NeededBefore reports whether node needs a semicolon in front once its text begins with first, so that the code
// before it doesn't go on into it. It is false for a node that begins no statement, and for a statement that is the
// whole body of another, since nothing before it is open there and the semicolon would be the body.
func NeededBefore(node *ast.Node, first byte) bool {
	goesOnAfterOperand := false
	switch first {
	case '(', '[', '`':
	case '/', '<':
		goesOnAfterOperand = true
	default:
		return false
	}
	statement := StatementStartedBy(node)
	if statement == nil || statement.Parent == nil || !statement.Parent.CanHaveStatements() {
		return false
	}
	siblings := statement.Parent.Statements()
	place := slices.Index(siblings, statement)
	if place <= 0 {
		return false
	}
	return isStatementOpen(ast.GetSourceFileOfNode(statement).Text(), siblings[place-1], goesOnAfterOperand)
}

// NeededWithoutType reports whether the type that ends at end is all that keeps the code after it a statement of its
// own, so a repair that takes the type away needs a semicolon there: no type goes on with an opening parenthesis,
// bracket or backtick on the next line, and most expressions do.
func NeededWithoutType(sourceText string, end int) bool {
	next := scanner.SkipTrivia(sourceText, end)
	if next >= len(sourceText) {
		return false
	}
	switch sourceText[next] {
	case '(', '[', '`':
		return true
	}
	return false
}

// NeededBehind reports whether a declaration that ended in a brace, and needs an end now, needs a semicolon at end to
// have one: `interface One {} log()` may stand on one line, `type One = object log()` may not. isExpression is whether
// an expression ends there instead of a type, which some lines below go on with too.
func NeededBehind(sourceText string, end int, isExpression bool) bool {
	next := scanner.SkipTrivia(sourceText, end)
	if next >= len(sourceText) || sourceText[next] == ';' || sourceText[next] == '}' {
		return false
	}
	if !strings.ContainsAny(sourceText[end:next], lineBreaks) {
		return true
	}
	switch sourceText[next] {
	case '(', '[', '`', '/', '<':
		return isExpression
	case '+', '-':
		// `++` and `--` begin a statement of their own there: neither may follow its operand over a line break.
		return isExpression && next+1 < len(sourceText) && sourceText[next+1] != sourceText[next]
	}
	return false
}

// isStatementOpen reports whether a statement ends in an expression the next line can go on with. goesOnAfterOperand is
// whether what the line begins with is an operator between two operands, and not a call, an index or a template.
func isStatementOpen(sourceText string, statement *ast.Node, goesOnAfterOperand bool) bool {
	if statement == nil || statement.End() <= statement.Pos() || sourceText[statement.End()-1] == ';' {
		return false
	}
	switch statement.Kind {
	case ast.KindIfStatement:
		branches := statement.AsIfStatement()
		if branches.ElseStatement != nil {
			return isStatementOpen(sourceText, branches.ElseStatement, goesOnAfterOperand)
		}
		return isStatementOpen(sourceText, branches.ThenStatement, goesOnAfterOperand)
	case ast.KindForStatement, ast.KindForInStatement, ast.KindForOfStatement, ast.KindWhileStatement,
		ast.KindWithStatement, ast.KindLabeledStatement:
		return isStatementOpen(sourceText, statement.Statement(), goesOnAfterOperand)
	case ast.KindVariableStatement:
		declarations := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
		return len(declarations) > 0 &&
			isExpressionOpen(declarations[len(declarations)-1].Initializer(), goesOnAfterOperand)
	case ast.KindExpressionStatement:
		return isExpressionOpen(statement.AsExpressionStatement().Expression, goesOnAfterOperand)
	case ast.KindReturnStatement:
		return isExpressionOpen(statement.AsReturnStatement().Expression, goesOnAfterOperand)
	case ast.KindThrowStatement:
		return isExpressionOpen(statement.AsThrowStatement().Expression, goesOnAfterOperand)
	case ast.KindExportAssignment:
		return isExpressionOpen(statement.AsExportAssignment().Expression, goesOnAfterOperand)
	}
	// Every other statement ends in a brace, a type, a name or a module's path, or, as a `do` loop does, wherever the
	// next can't be read as part of it.
	return false
}

// isExpressionOpen is isStatementOpen for an expression, nil for one that isn't written.
func isExpressionOpen(expression *ast.Node, goesOnAfterOperand bool) bool {
	if expression == nil {
		return false
	}
	switch expression.Kind {
	case ast.KindArrowFunction:
		body := expression.Body()
		return body != nil && body.Kind != ast.KindBlock && isExpressionOpen(body, goesOnAfterOperand)
	case ast.KindYieldExpression:
		return isExpressionOpen(expression.AsYieldExpression().Expression, goesOnAfterOperand)
	case ast.KindBinaryExpression:
		return isExpressionOpen(expression.AsBinaryExpression().Right, goesOnAfterOperand)
	case ast.KindConditionalExpression:
		return isExpressionOpen(expression.AsConditionalExpression().WhenFalse, goesOnAfterOperand)
	case ast.KindPostfixUnaryExpression, ast.KindAsExpression, ast.KindSatisfiesExpression:
		return goesOnAfterOperand
	}
	return true
}
