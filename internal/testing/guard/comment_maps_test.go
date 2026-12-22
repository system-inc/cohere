package guard

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// commentMapHome is the one file of cohere-go's that calls ast.NewCommentMap, from this package's directory.
var commentMapHome = filepath.Join("..", "..", "go_language", "cgo_translation", "comment_map.go")

// Nothing of cohere-go's but cgo_translation.NewCommentMap calls ast.NewCommentMap (#w2xpvh4). go/ast's gives a comment
// to the node that ends on its line, and in a file that imports "C" the cgo tool's name for one of C's ends past what
// its author wrote, so the comment above a statement goes to the line before it and the rule that asked judges code
// its author had explained. The helper gives the same map with those names passed over.
func TestOneHelperMapsComments(test *testing.T) {
	test.Parallel()
	calls := 0
	for _, file := range goSourceFilesUnder(test, filepath.Join("..", "..", "go_language")) {
		if strings.Contains(filepath.ToSlash(file), "/testdata/") {
			continue
		}
		contents, readError := os.ReadFile(file)
		if readError != nil {
			test.Fatal(readError)
		}
		if !bytes.Contains(contents, []byte("NewCommentMap")) {
			continue
		}
		fileSet := token.NewFileSet()
		parsed, parseError := parser.ParseFile(fileSet, file, contents, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector || selector.Sel.Name != "NewCommentMap" {
				return true
			}
			if qualifier, isIdentifier := selector.X.(*ast.Ident); !isIdentifier || qualifier.Name != "ast" {
				return true
			}
			if file == commentMapHome {
				calls++
				return true
			}
			test.Errorf("%s calls ast.NewCommentMap, which misreads a file that imports \"C\": call "+
				"cgo_translation.NewCommentMap", fileSet.Position(node.Pos()))
			return true
		})
	}
	if calls == 0 {
		test.Errorf("%s calls ast.NewCommentMap nowhere, so the guard looked for a call it cannot see", commentMapHome)
	}
}
