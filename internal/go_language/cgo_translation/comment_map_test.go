package cgo_translation

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// commentsOf is each comment group of mapped by its text, with the place and end of the node it was given to. A node
// inside a name of C's is the whole name.
func commentsOf(fileSet *token.FileSet, file *ast.File, mapped ast.CommentMap) []string {
	whole := map[ast.Node]ast.Node{}
	ast.Inspect(file, func(node ast.Node) bool {
		expression, isExpression := node.(ast.Expr)
		if _, isOfC := nameOfC(expression); isExpression && (isOfC || IsNameOfC(expression)) {
			ast.Inspect(node, func(inner ast.Node) bool {
				whole[inner] = node
				return true
			})
			return false
		}
		return true
	})
	var found []string
	for node, groups := range mapped {
		if name, isInside := whole[node]; isInside {
			node = name
		}
		for _, group := range groups {
			found = append(found, fmt.Sprintf("%s: %s-%s", strings.TrimSpace(group.Text()),
				fileSet.Position(node.Pos()), fileSet.Position(node.End())))
		}
	}
	slices.Sort(found)
	return found
}

// A translation's comments go to the nodes its author's do, each a node of the translation's own: one on the line below
// a name of C's is the next statement's, though the tool's name for it ends past where the comment starts, and one on
// the name's own line is still its line's. go/ast's own map of the translation gives the first to the name.
func TestACommentGoesToTheNodeItsAuthorsGoesTo(test *testing.T) {
	test.Parallel()
	const written = "package native\n\nimport \"C\"\n\ntype holder struct {\n\tfirst C.int\n\t// Second.\n" +
		"\tsecond C.int // Trailing.\n}\n\nfunc Above(value int) bool {\n\tfloor := C.FLOOR\n\t// Commented.\n" +
		"\tif value > floor {\n\t\t; // Empty.\n\t\treturn true\n\t}\n\treturn C.check(value) // Asked.\n}\n"
	fileSet := token.NewFileSet()
	translation := strings.NewReplacer(`"C"`, `_ "unsafe"`, "C.int", "_Ctype_int", "C.FLOOR", "(_Ciconst_FLOOR)",
		"C.check", "(_Cfunc_check)", "; //", "//").Replace(written)
	author, translated := parsedShapes(test, fileSet, written, translation)
	if _, pairError := Reposition(translated, author); pairError != nil {
		test.Fatal(pairError)
	}
	nodes := map[ast.Node]bool{}
	ast.Inspect(translated, func(node ast.Node) bool {
		nodes[node] = true
		return true
	})
	mapped := NewCommentMap(fileSet, translated)
	for node := range mapped {
		if !nodes[node] {
			test.Errorf("a comment is given to a %T that is no node of the translation", node)
		}
	}
	want := commentsOf(fileSet, author, NewCommentMap(fileSet, author))
	if found := commentsOf(fileSet, translated, mapped); len(want) != 5 || !slices.Equal(found, want) {
		test.Errorf("the translation's comments go to %q, want its author's five, %q", found, want)
	}
	direct := ast.NewCommentMap(fileSet, translated, translated.Comments)
	if slices.Equal(commentsOf(fileSet, translated, direct), want) {
		test.Error("go/ast maps the translation's comments as its author's, so nothing here needs a map of our own")
	}
}
