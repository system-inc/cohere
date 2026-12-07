package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/steward"
)

// TestTheTypeScriptShimsGeneratorOwnsEveryShimItsProgramWrites holds the generator's Owns to the shim files the
// checkout holds in each directory generate_shims writes: the packages its main lists, each a directory under
// libraries/typescript_shim, and in each the files its singleFileName and partPattern name. The program is a main
// package with no API, so what it writes is read from its source. A package it starts shimming, or a shim committed
// in a new number of parts, is then owned, and so checked, rather than written unseen. Every package's directory must
// hold a shim, since the generator looks for shims it doesn't own only in the directories Owns names.
func TestTheTypeScriptShimsGeneratorOwnsEveryShimItsProgramWrites(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..")
	source := filepath.Join(root, filepath.FromSlash(typeScriptShimsProgram), "main.go")
	parsed, parseError := parser.ParseFile(token.NewFileSet(), source, nil, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	packages, names := shimmedPackagesAndNames(parsed)
	if len(packages) == 0 || names["singleFileName"] == "" || names["partPattern"] == "" {
		test.Fatalf("%s declares packages %q and file names %q, and generate_shims writes into a package's "+
			"directory one shim.go or its parts", source, packages, names)
	}
	written := []string{}
	for _, shimmed := range packages {
		directory := path.Join("libraries/typescript_shim", shimmed)
		entries, readError := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
		if readError != nil {
			test.Fatal(readError)
		}
		before := len(written)
		for _, entry := range entries {
			isPart, matchError := path.Match(names["partPattern"], entry.Name())
			if matchError != nil {
				test.Fatal(matchError)
			}
			if !entry.IsDir() && (isPart || entry.Name() == names["singleFileName"]) {
				written = append(written, path.Join(directory, entry.Name()))
			}
		}
		if len(written) == before {
			test.Errorf("%s holds no shim, so Owns can't name one there and the generator, which lists shim "+
				"files only in the directories Owns names, would never see the one generate_shims writes",
				directory)
		}
	}
	slices.Sort(written)
	if owned := slices.Sorted(slices.Values(typeScriptShimsGenerator.Owns)); !slices.Equal(owned, written) {
		test.Errorf("typescript_shims owns %q, and its program writes %q", owned, written)
	}
}

// shimmedPackagesAndNames reads generate_shims' main.go: the packages its main assigns to packagesToShim, and the
// string constants it declares at package level by name, among them the shim's file names.
func shimmedPackagesAndNames(parsed *ast.File) ([]string, map[string]string) {
	packages := []string{}
	names := map[string]string{}
	stringOf := func(expression ast.Expr) string {
		literal, isLiteral := expression.(*ast.BasicLit)
		if !isLiteral || literal.Kind != token.STRING {
			return ""
		}
		unquoted, unquoteError := strconv.Unquote(literal.Value)
		if unquoteError != nil {
			return ""
		}
		return unquoted
	}
	for _, declaration := range parsed.Decls {
		switch typed := declaration.(type) {
		case *ast.GenDecl:
			if typed.Tok != token.CONST {
				continue
			}
			for _, specification := range typed.Specs {
				value, isValue := specification.(*ast.ValueSpec)
				if !isValue || len(value.Names) != len(value.Values) {
					continue
				}
				for index, name := range value.Names {
					names[name.Name] = stringOf(value.Values[index])
				}
			}
		case *ast.FuncDecl:
			if typed.Name.Name != "main" || typed.Body == nil {
				continue
			}
			ast.Inspect(typed.Body, func(node ast.Node) bool {
				assignment, isAssignment := node.(*ast.AssignStmt)
				if !isAssignment || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
					return true
				}
				if identifier, isIdentifier := assignment.Lhs[0].(*ast.Ident); !isIdentifier ||
					identifier.Name != "packagesToShim" {
					return true
				}
				if list, isList := assignment.Rhs[0].(*ast.CompositeLit); isList {
					for _, element := range list.Elts {
						packages = append(packages, stringOf(element))
					}
				}
				return false
			})
		}
	}
	return packages, names
}

// shimWritingTools is a ToolRunner that starts nothing: go writes made into the directory it runs in, as
// generate_shims writes its shims, and find answers each shim file in the directories it is given, as the real find
// does for the arguments unownedShimFiles hands it.
func shimWritingTools(made map[string]string) steward.ToolRunner {
	writing := writingTools(made)
	return steward.ToolRunner{
		Find: writing.Find,
		Run: func(running context.Context, command steward.ToolCommand) (steward.ToolExit, error) {
			if path.Base(command.Path) != "find" {
				return writing.Run(running, command)
			}
			for _, directory := range command.Arguments {
				if strings.HasPrefix(directory, "-") {
					break
				}
				entries, readError := os.ReadDir(filepath.Join(command.Directory, filepath.FromSlash(directory)))
				if readError != nil {
					return steward.ToolExit{}, readError
				}
				for _, entry := range entries {
					isPart, matchError := path.Match("shim_part_*.go", entry.Name())
					if matchError != nil {
						return steward.ToolExit{}, matchError
					}
					if !isPart && entry.Name() != "shim.go" {
						continue
					}
					listed := path.Join(directory, entry.Name())
					if _, printError := fmt.Fprintln(command.StandardOutput, listed); printError != nil {
						return steward.ToolExit{}, printError
					}
				}
			}
			return steward.ToolExit{}, nil
		},
	}
}

// TestTheTypeScriptShimsGeneratorFailsOnAShimItDoesNotOwn has the program split a shim into a part no name in Owns
// holds: generate fails the generator naming the part, where it would otherwise have left it in the tree unread, and
// passes once Owns names every file the program writes and the tree holds what it makes.
func TestTheTypeScriptShimsGeneratorFailsOnAShimItDoesNotOwn(test *testing.T) {
	test.Parallel()
	tree := map[string]string{"shims/ast/shim_part_1.go": "first\n", "shims/ast/shim_part_2.go": "second\n"}
	made := map[string]string{
		"shims/ast/shim_part_1.go": "first\n",
		"shims/ast/shim_part_2.go": "second\n",
		"shims/ast/shim_part_3.go": "third\n",
	}
	step := func(owns ...string) []generateStep {
		generator := typeScriptShimsGeneratorOwning(owns)
		return []generateStep{{name: "Shims", description: "shims", generator: &generator}}
	}

	_, exit, objects := runGenerate(test, tree, step("shims/ast/shim_part_1.go", "shims/ast/shim_part_2.go"),
		shimWritingTools(made))
	if exit != 1 {
		test.Errorf("generate with an unowned part exited %d, want 1\n%s", exit, strings.Join(objects, "\n"))
	}
	if !slices.ContainsFunc(objects, func(object string) bool {
		return strings.Contains(object, `"type":"Failure"`) && strings.Contains(object, "shims/ast/shim_part_3.go")
	}) {
		test.Errorf("no failure names shims/ast/shim_part_3.go\n%s", strings.Join(objects, "\n"))
	}

	_, exit, objects = runGenerate(test, made, step(slices.Sorted(maps.Keys(made))...), shimWritingTools(made))
	if exit != 0 {
		test.Errorf("generate with every part owned exited %d, want 0\n%s", exit, strings.Join(objects, "\n"))
	}
}
