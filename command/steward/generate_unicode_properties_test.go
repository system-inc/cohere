package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// unicodePropertiesProgram is the generator's program, from this package's directory.
var unicodePropertiesProgram = filepath.Join("..", "..", "modules", "unicode_properties", "internal", "generate")

// TestTheUnicodePropertiesGeneratorOwnsWhatItsProgramWrites holds the generator's Owns to the one file its program
// writes. The program is a main package of another module, with no API to ask, so the test reads what its source
// declares: the file it writes is the -output flag's default, in the directory the generator runs it in, and that
// write is the only file it creates. A program that starts writing a second file fails here, rather than writing it
// unseen.
func TestTheUnicodePropertiesGeneratorOwnsWhatItsProgramWrites(test *testing.T) {
	test.Parallel()
	entries, readError := os.ReadDir(unicodePropertiesProgram)
	if readError != nil {
		test.Fatal(readError)
	}
	var outputDefaults []string
	var writes []string
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file := filepath.Join(unicodePropertiesProgram, entry.Name())
		parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			selector, isSelector := call.Fun.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			receiver, isIdentifier := selector.X.(*ast.Ident)
			if !isIdentifier {
				return true
			}
			switch receiver.Name + "." + selector.Sel.Name {
			case "flag.String":
				if len(call.Args) == 3 && unicodePropertiesStringLiteral(test, call.Args[0]) == "output" {
					outputDefaults = append(outputDefaults, unicodePropertiesStringLiteral(test, call.Args[1]))
				}
			case "os.WriteFile", "os.Create", "os.OpenFile", "os.Rename", "os.Mkdir", "os.MkdirAll":
				written := receiver.Name + "." + selector.Sel.Name
				if star, isStar := call.Args[0].(*ast.StarExpr); isStar {
					if name, isName := star.X.(*ast.Ident); isName {
						written += "(*" + name.Name + ")"
					}
				}
				writes = append(writes, written)
			}
			return true
		})
	}
	if !slices.Equal(writes, []string{"os.WriteFile(*output)"}) {
		test.Fatalf("the program writes with %q, want one os.WriteFile of the -output flag", writes)
	}
	if len(outputDefaults) != 1 {
		test.Fatalf("the program declares -output defaults %q, want one", outputDefaults)
	}
	generator := unicodePropertiesGenerator
	if generator.InPlace == nil || generator.Check == nil || generator.Check.Directory != generator.InPlace.Directory {
		test.Fatalf("unicode_properties runs its program in place and checks it in the same directory, got %+v and %+v",
			generator.InPlace, generator.Check)
	}
	written := path.Join(generator.InPlace.Directory, outputDefaults[0])
	if !slices.Equal(generator.Owns, []string{written}) {
		test.Errorf("unicode_properties owns %q, and its program writes %q", generator.Owns, written)
	}
}

// unicodePropertiesStringLiteral is the string a Go string literal spells, failing the test when expression is
// anything else, since a flag whose name or default is computed is one the test can't read.
func unicodePropertiesStringLiteral(test *testing.T, expression ast.Expr) string {
	test.Helper()
	literal, isLiteral := expression.(*ast.BasicLit)
	if !isLiteral || literal.Kind != token.STRING {
		test.Fatalf("a flag argument is %T, want a string literal", expression)
		return ""
	}
	value, unquoteError := strconv.Unquote(literal.Value)
	if unquoteError != nil {
		test.Fatal(unquoteError)
	}
	return value
}
