package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
)

// headerSpanSource is where the copied tree declares HeaderSpan and its version, slash separated from the root: the
// copy of go/build that build.HeaderSpan is compiled from in the steward that keys it.
const headerSpanSource = "internal/go_language/load/build/read.go"

// copiedHeaderSpanVersion is the HeaderSpanVersion the tree copied at root declares, read from its source, since the
// steward keying a merge is main's and may cut spans by a rule the merge moved (#11p0bcc). A tree that declares none
// is an error, so a rule moved or renamed gives no key rather than one cut by a rule nothing names.
func copiedHeaderSpanVersion(root string) (int, error) {
	file, parseError := parser.ParseFile(token.NewFileSet(), filepath.Join(root, filepath.FromSlash(headerSpanSource)),
		nil, parser.SkipObjectResolution)
	if parseError != nil {
		return 0, fmt.Errorf("reading the copied tree's HeaderSpanVersion: %w", parseError)
	}
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, specification := range general.Specs {
			value, isValue := specification.(*ast.ValueSpec)
			if !isValue || len(value.Names) != 1 || value.Names[0].Name != "HeaderSpanVersion" ||
				len(value.Values) != 1 {
				continue
			}
			literal, isLiteral := value.Values[0].(*ast.BasicLit)
			if !isLiteral || literal.Kind != token.INT {
				return 0, fmt.Errorf(
					"the copied tree's HeaderSpanVersion in %s is no integer literal",
					headerSpanSource,
				)
			}
			return strconv.Atoi(literal.Value)
		}
	}
	return 0, fmt.Errorf("the copied tree declares no HeaderSpanVersion in %s", headerSpanSource)
}
