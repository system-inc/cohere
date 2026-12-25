package tokens

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

// An import declaration's tokens, with its leading comment and the next statement left out, and the
// three questions asked of a specifier in the middle of its list.
func TestOfAnImportDeclaration(test *testing.T) {
	test.Parallel()

	text := "/* lead */ import { a, /* gap */ b } from 'm';\nconst c = 1;\n"
	sourceFile := parser.ParseSourceFile(
		ast.SourceFileParseOptions{FileName: "/file.ts", PathKey: "/file.ts"},
		text,
		core.ScriptKindTS,
	)
	statement := sourceFile.Statements.Nodes[0]
	list := Of(sourceFile, statement)

	var kinds []ast.Kind
	for _, token := range list {
		kinds = append(kinds, token.Kind)
	}
	want := []ast.Kind{ast.KindImportKeyword, ast.KindOpenBraceToken, ast.KindIdentifier, ast.KindCommaToken,
		ast.KindIdentifier, ast.KindCloseBraceToken, ast.KindFromKeyword, ast.KindStringLiteral, ast.KindSemicolonToken}
	if len(kinds) != len(want) {
		test.Fatalf("got %v, want %v", kinds, want)
	}
	for index := range want {
		if kinds[index] != want[index] {
			test.Fatalf("token %d is %v, want %v", index, kinds[index], want[index])
		}
	}

	bStart := len("/* lead */ import { a, /* gap */ ")
	if comma, found := list.Before(
		bStart,
	); !found || comma.Kind != ast.KindCommaToken || text[comma.Start:comma.End] != "," {
		test.Errorf("before b: %+v, %v, want the comma", comma, found)
	}
	if brace, found := list.After(bStart + 1); !found || brace.Kind != ast.KindCloseBraceToken {
		test.Errorf("after b: %+v, %v, want the closing brace", brace, found)
	}
	if _, found := list.FirstBetween(0, bStart, ast.KindCloseBraceToken); found {
		test.Error("found a closing brace before b, where there is none")
	}
	if brace, found := list.FirstBetween(
		0,
		len(text),
		ast.KindCloseBraceToken,
	); !found || text[brace.Start:brace.End] != "}" {
		test.Errorf("first closing brace: %+v, %v", brace, found)
	}
}

func TestCharacterAfterStepsOverSpacingAndComments(test *testing.T) {
	test.Parallel()
	for text, want := range map[string]int{
		"a,": 1, "a ,": 2, "a /* , */ ,": 10, "a // ,\n,": 7, "a": -1, "a ": -1, "a b,": -1, "a // ,": -1,
	} {
		place, isThere := CharacterAfter(text, 1, ',')
		if isThere != (want >= 0) || isThere && place != want {
			test.Errorf("the comma of %q is at %d, %v, want %d", text, place, isThere, want)
		}
	}
}
