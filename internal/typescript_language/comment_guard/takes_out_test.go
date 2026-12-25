package comment_guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These are the rules whose work is to take a comment out, by the file that names the comments (rule.Diagnostic's
// TakesOut). Every other rule's fix is held rather than delete one, so a rule belongs here only when deleting or
// rewriting the comment is what it is for. One that deletes a comment beside its own work does not.
var filesThatTakeACommentOut = []string{
	"nexus/consistency_no_long_line_comment.go",
	"nexus/consistency_no_single_line_jsdoc.go",
	"structure/consistency_require_organized_imports.go",
	"typescript/ban_ts_comment.go",
	"typescript/ban_tslint_comment.go",
}

func TestOnlyTheseRulesTakeACommentOut(test *testing.T) {
	test.Parallel()

	var found []string
	walkError := filepath.WalkDir("../rules", func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return parseError
		}
		isNamed := false
		ast.Inspect(file, func(node ast.Node) bool {
			if name, isIdentifier := node.(*ast.Ident); isIdentifier && name.Name == "TakesOut" {
				isNamed = true
			}
			return !isNamed
		})
		if isNamed {
			relative, relativeError := filepath.Rel("../rules", path)
			if relativeError != nil {
				return relativeError
			}
			found = append(found, filepath.ToSlash(relative))
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	slices.Sort(found)
	if !slices.Equal(found, filesThatTakeACommentOut) {
		test.Errorf("the files that name TakesOut are %q, and the list is %q", found, filesThatTakeACommentOut)
	}
}
