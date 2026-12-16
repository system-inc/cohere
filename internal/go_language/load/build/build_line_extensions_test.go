package build

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// BuildLineExtensions are every extension fileListForExt's switch names but `.syso`, each once, read from the copy of
// build.go itself, so a release that teaches go/build a kind fails here once the copy is bumped to it, and a kind
// dropped from the list or added to it by hand fails here too. Red with `.S` left out of the list.
func TestEveryKindGoBuildListsIsABuildLineExtensionButSyso(test *testing.T) {
	test.Parallel()
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "build.go", nil, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	var named []string
	found := false
	for _, declaration := range parsed.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Name.Name != "fileListForExt" || function.Recv != nil {
			continue
		}
		found = true
		ast.Inspect(function.Body, func(node ast.Node) bool {
			clause, isClause := node.(*ast.CaseClause)
			if !isClause {
				return true
			}
			for _, expression := range clause.List {
				literal, isLiteral := expression.(*ast.BasicLit)
				if !isLiteral || literal.Kind != token.STRING {
					test.Errorf("fileListForExt's case %T is no string literal, so its kinds can't be read",
						expression)
					continue
				}
				extension, unquoteError := strconv.Unquote(literal.Value)
				if unquoteError != nil {
					test.Fatal(unquoteError)
				}
				named = append(named, extension)
			}
			return true
		})
	}
	if !found {
		test.Fatal("build.go declares no fileListForExt, whose switch names every kind go/build lists")
	}
	// A kind named twice in either list would hide one missing from the other once both are sorted.
	listed := slices.Concat(BuildLineExtensions, []string{".syso"})
	slices.Sort(named)
	slices.Sort(listed)
	if len(slices.Compact(slices.Clone(named))) != len(named) || len(slices.Compact(slices.Clone(listed))) !=
		len(listed) {
		test.Errorf("a kind is named twice: fileListForExt %q, BuildLineExtensions and .syso %q", named, listed)
	}
	if !slices.Equal(named, listed) {
		test.Errorf("fileListForExt names %q, BuildLineExtensions and .syso are %q", named, listed)
	}
}

// matchFile opens a file of each of BuildLineExtensions and reads its `//go:build` line, which here leaves the file
// out of every build, and opens no `.syso` file, which it lists by its name whatever the file holds. So the list is
// the kinds whose bytes move what go/build reads of a directory, read through a Context whose OpenFile records opens.
func TestMatchFileReadsTheBuildLineOfEveryBuildLineExtensionAndOpensNoSyso(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	const ignored = "//go:build ignore\n\n"
	for _, extension := range slices.Concat(BuildLineExtensions, []string{".syso"}) {
		if writeError := os.WriteFile(filepath.Join(directory, "kind"+extension), []byte(ignored),
			0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	// matchFile is called below one file after another, so the record needs no lock.
	opened := map[string]int{}
	context := &Context{Context: build.Default}
	context.OpenFile = func(path string) (io.ReadCloser, error) {
		opened[filepath.Base(path)]++
		return os.Open(path)
	}
	for _, extension := range BuildLineExtensions {
		name := "kind" + extension
		allTags := map[string]bool{}
		binaryOnly := false
		fileInformation, matchError := context.matchFile(directory, name, allTags, &binaryOnly, token.NewFileSet())
		if matchError != nil {
			test.Errorf("%s: %v", name, matchError)
			continue
		}
		if opened[name] != 1 || fileInformation != nil || !allTags["ignore"] {
			test.Errorf("%s was opened %d times, matched %t and its tags read %v, want opened once, left out by its "+
				"build line and the line's tag read", name, opened[name], fileInformation != nil, allTags)
		}
	}
	allTags := map[string]bool{}
	binaryOnly := false
	fileInformation, matchError := context.matchFile(directory, "kind.syso", allTags, &binaryOnly, token.NewFileSet())
	if matchError != nil || fileInformation == nil || opened["kind.syso"] != 0 || len(allTags) != 0 {
		test.Errorf("kind.syso was opened %d times, matched %t with %v and its tags read %v, want listed by its name "+
			"and never opened", opened["kind.syso"], fileInformation != nil, matchError, allTags)
	}
}
