package go_syntax

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// A string literal reads as its value, raw or interpreted; anything else, a number or a name, reads as empty.
func TestAStringLiteralReadsAsItsValue(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]string{
		`"COHERE_NAME"`:     "COHERE_NAME",
		"`raw\\n`":          `raw\n`,
		`"tab\there"`:       "tab\there",
		`42`:                "",
		`name`:              "",
		`"joined" + "name"`: "",
	} {
		expression, parseError := parser.ParseExpr(source)
		if parseError != nil {
			test.Fatal(parseError)
		}
		if got := StringLiteral(expression); got != want {
			test.Errorf("%s reads as %q, want %q", source, got, want)
		}
	}
	if got := StringLiteral(&ast.BasicLit{Kind: token.CHAR, Value: `'x'`}); got != "" {
		test.Errorf("a character literal reads as %q", got)
	}
}
