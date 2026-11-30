// Package go_syntax reads what a test judges of Go source from its syntax alone, for the guards that read the
// repository's files as syntax and need no type information.
package go_syntax

import (
	"go/ast"
	"go/token"
	"strconv"
)

// StringLiteral is the value of a string literal, or empty when expression is no string literal or doesn't unquote.
func StringLiteral(expression ast.Expr) string {
	literal, isLiteral := expression.(*ast.BasicLit)
	if !isLiteral || literal.Kind != token.STRING {
		return ""
	}
	value, unquoteError := strconv.Unquote(literal.Value)
	if unquoteError != nil {
		return ""
	}
	return value
}
