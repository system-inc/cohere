package main

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/git_tree"
	"golang.org/x/mod/modfile"
)

// What main's integrate job hands the candidate's tests, read from main's tree without building or running it, for
// integrate-job --preflight-only's check of a renamed variable (renamedJudgeVariable, #tr0fb8a).

// handedName is a variable's name as an environment carries one, upper case as every variable the judge hands is, so a
// script's own lower-case settings, `laidTree=` among them, aren't counted.
var handedName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// scriptExport is an export line of a script the judge holds as a string, and scriptAssigned each name it sets.
var (
	scriptExport   = regexp.MustCompile(`(?m)\bexport[ \t]+([^\n;&|]*)`)
	scriptAssigned = regexp.MustCompile(`(?:^|[ \t])([A-Za-z_][A-Za-z0-9_]*)=`)
)

// judgeHandedVariables are the variables the integrate job in commit's tree hands what it starts, the candidate's tests
// among them, by name and sorted, read from judgeSource's files but its tests, parsed rather than run: each name an
// os.Setenv sets, each `<name>=` an environment it builds is spelled with (budgetEnvironment's token and cores), and
// each name a script it holds exports. A name spelled by a constant is read through it, in its package or another of
// the module's (release.SwiftResolvedVariable). What Loom's runner sets is the runner's and no tree's, so it isn't
// here.
func judgeHandedVariables(repository string, commit string) ([]string, error) {
	listing, listError := readTreeListing(repository, commit)
	if listError != nil {
		return nil, listError
	}
	reader := &judgeReader{repository: repository, listing: listing, packages: map[string]*judgePackage{}}
	if object := listing.objects["go.mod"]; object != "" {
		contents, readError := listing.readObjects(repository, []string{object})
		if readError != nil {
			return nil, readError
		}
		reader.module = modfile.ModulePath(contents[object])
	}
	judge := reader.packageAt(judgeSource)
	handed := map[string]bool{}
	hand := func(name string) {
		if handedName.MatchString(name) {
			handed[name] = true
		}
	}
	for _, file := range judge.files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.CallExpr:
				function, isSelector := typed.Fun.(*ast.SelectorExpr)
				if !isSelector || function.Sel.Name != "Setenv" || len(typed.Args) != 2 {
					return true
				}
				if qualifier, isIdentifier := function.X.(*ast.Ident); isIdentifier &&
					importedPath(file, qualifier.Name) == "os" {
					if name, known := reader.stringOf(judgeSource, file, typed.Args[0], 0); known {
						hand(name)
					}
				}
			case *ast.BinaryExpr:
				if typed.Op != token.ADD {
					return true
				}
				left, leftKnown := reader.stringOf(judgeSource, file, typed.X, 0)
				right, rightKnown := reader.stringOf(judgeSource, file, typed.Y, 0)
				if leftKnown && strings.HasSuffix(left, "=") {
					hand(strings.TrimSuffix(left, "="))
				} else if leftKnown && rightKnown && strings.HasPrefix(right, "=") {
					hand(left)
				}
			case *ast.BasicLit:
				script, known := reader.stringOf(judgeSource, file, typed, 0)
				if !known {
					return true
				}
				for _, exported := range scriptExport.FindAllStringSubmatch(script, -1) {
					for _, assigned := range scriptAssigned.FindAllStringSubmatch(exported[1], -1) {
						hand(assigned[1])
					}
				}
			}
			return true
		})
	}
	if reader.failure != nil {
		return nil, reader.failure
	}
	names := make([]string, 0, len(handed))
	for name := range handed {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// judgeReader reads the judge's constants from a tree's listing, a package at a time, each once, keeping the first git
// failure it met in failure.
type judgeReader struct {
	repository string
	listing    *treeListing
	module     string
	packages   map[string]*judgePackage
	failure    error
}

// judgePackage is a package of the tree as its files but its tests parse: each file, and each package-level constant's
// value beside the file it is declared in, whose imports its selectors are read by.
type judgePackage struct {
	files     []*ast.File
	constants map[string]judgeConstant
}

// judgeConstant is a constant's value as declared, and the file declaring it.
type judgeConstant struct {
	value ast.Expr
	file  *ast.File
}

// packageAt is the package in directory, read once. A file that doesn't parse adds nothing, as it builds nothing.
func (reader *judgeReader) packageAt(directory string) *judgePackage {
	if read, found := reader.packages[directory]; found {
		return read
	}
	read := &judgePackage{constants: map[string]judgeConstant{}}
	reader.packages[directory] = read
	sources := []string{}
	for entryPath := range reader.listing.objects {
		if path.Dir(entryPath) == directory && strings.HasSuffix(entryPath, ".go") &&
			!strings.HasSuffix(entryPath, "_test.go") && reader.listing.modes[entryPath] != git_tree.ModeTree {
			sources = append(sources, entryPath)
		}
	}
	slices.Sort(sources)
	objects := make([]string, 0, len(sources))
	for _, source := range sources {
		objects = append(objects, reader.listing.objects[source])
	}
	contents, readError := reader.listing.readObjects(reader.repository, objects)
	if readError != nil {
		reader.failure = cmp.Or(reader.failure, readError)
		return read
	}
	files := token.NewFileSet()
	for _, source := range sources {
		file, parseError := parser.ParseFile(files, source, contents[reader.listing.objects[source]],
			parser.SkipObjectResolution)
		if parseError != nil {
			continue
		}
		read.files = append(read.files, file)
		for _, declaration := range file.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.CONST {
				continue
			}
			for _, specification := range general.Specs {
				value, isValue := specification.(*ast.ValueSpec)
				if !isValue {
					continue
				}
				for index, name := range value.Names {
					if index < len(value.Values) {
						read.constants[name.Name] = judgeConstant{value: value.Values[index], file: file}
					}
				}
			}
		}
	}
	return read
}

// stringOf is expression's value, read in file of the package in directory, when it is a string the tree spells: a
// literal, a sum of them, or a constant of the package or of another package of the module; false when it is anything
// else. depth stops a chain of constants that never ends, which go would refuse to build anyway.
func (reader *judgeReader) stringOf(directory string, file *ast.File, expression ast.Expr, depth int) (string, bool) {
	if depth > 32 {
		return "", false
	}
	switch typed := expression.(type) {
	case *ast.BasicLit:
		if typed.Kind != token.STRING {
			return "", false
		}
		value, unquoteError := strconv.Unquote(typed.Value)
		return value, unquoteError == nil
	case *ast.ParenExpr:
		return reader.stringOf(directory, file, typed.X, depth+1)
	case *ast.BinaryExpr:
		if typed.Op != token.ADD {
			return "", false
		}
		left, leftKnown := reader.stringOf(directory, file, typed.X, depth+1)
		right, rightKnown := reader.stringOf(directory, file, typed.Y, depth+1)
		return left + right, leftKnown && rightKnown
	case *ast.Ident:
		constant, found := reader.packageAt(directory).constants[typed.Name]
		if !found {
			return "", false
		}
		return reader.stringOf(directory, constant.file, constant.value, depth+1)
	case *ast.SelectorExpr:
		qualifier, isIdentifier := typed.X.(*ast.Ident)
		if !isIdentifier || reader.module == "" {
			return "", false
		}
		target, ours := strings.CutPrefix(importedPath(file, qualifier.Name), reader.module+"/")
		if !ours {
			return "", false
		}
		constant, found := reader.packageAt(target).constants[typed.Sel.Name]
		if !found {
			return "", false
		}
		return reader.stringOf(target, constant.file, constant.value, depth+1)
	}
	return "", false
}

// importedPath is the import path file names name by, its own name for the import or the path's last element, or
// empty when it imports nothing by that name.
func importedPath(file *ast.File, name string) string {
	for _, imported := range file.Imports {
		importPath, unquoteError := strconv.Unquote(imported.Path.Value)
		if unquoteError != nil {
			continue
		}
		local := path.Base(importPath)
		if imported.Name != nil {
			local = imported.Name.Name
		}
		if local == name {
			return importPath
		}
	}
	return ""
}
