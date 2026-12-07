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
	"testing"
)

// TestTheStdVersionGeneratorOwnsTheCommittedTable holds the generator's Owns to the table's committed files: the
// joined file and every part, found as the program finds them, by the names its source declares. The program is a
// command, with no package to import, so its constants are read from its source.
// TestTheCommittedTableIsTheToolchainsTable beside the program holds those files to exactly what it writes, so Owns
// names every file the program writes. A part it starts writing lands in the table's directory, where generate never
// reads it, since Owns doesn't name it, and this test then fails naming it until Owns does.
func TestTheStdVersionGeneratorOwnsTheCommittedTable(test *testing.T) {
	test.Parallel()
	programDirectory := filepath.Join("..", "..", filepath.FromSlash(stdVersionProgram))
	declared := stdVersionProgramConstants(test, filepath.Join(programDirectory, "main.go"))
	tableDirectory, partPattern := declared["tableDirectory"], declared["partPattern"]
	joinedName := declared["joinedName"]
	if tableDirectory == "" || partPattern == "" || joinedName == "" {
		test.Fatalf("the program declares %q, and the test reads tableDirectory, partPattern and joinedName", declared)
	}
	entries, readError := os.ReadDir(filepath.Join("..", "..", filepath.FromSlash(tableDirectory)))
	if readError != nil {
		test.Fatal(readError)
	}
	written := []string{path.Join(tableDirectory, joinedName)}
	for _, entry := range entries {
		isPart, matchError := filepath.Match(partPattern, entry.Name())
		if matchError != nil {
			test.Fatal(matchError)
		}
		if isPart && !entry.IsDir() {
			written = append(written, path.Join(tableDirectory, entry.Name()))
		}
	}
	slices.Sort(written)
	if owned := slices.Sorted(slices.Values(stdVersionGenerator.Owns)); !slices.Equal(owned, written) {
		test.Errorf("std_version owns %q, and its program writes %q", owned, written)
	}
}

// stdVersionProgramConstants is every string constant the program's source at file declares, by name.
func stdVersionProgramConstants(test *testing.T, file string) map[string]string {
	test.Helper()
	parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	constants := map[string]string{}
	for _, declaration := range parsed.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, specification := range general.Specs {
			value, isValue := specification.(*ast.ValueSpec)
			if !isValue || len(value.Names) != len(value.Values) {
				continue
			}
			for index, name := range value.Names {
				literal, isLiteral := value.Values[index].(*ast.BasicLit)
				if !isLiteral || literal.Kind != token.STRING {
					continue
				}
				unquoted, unquoteError := strconv.Unquote(literal.Value)
				if unquoteError != nil {
					test.Fatal(unquoteError)
				}
				constants[name.Name] = unquoted
			}
		}
	}
	return constants
}
