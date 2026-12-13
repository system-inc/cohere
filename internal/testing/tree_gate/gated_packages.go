package tree_gate

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/go_syntax"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// GatedPackage is a package whose tests skip unless a gate is open: its directory, slash separated from the module's
// root, and the variable that opens it. Opened reads one from a call of SkipUnlessOpen, and Registered from steward's
// list of the whole tree readers, whose gated entries run those tests apart (command/steward's
// whole_tree_readers.Readers), so Unheld can hold the two to each other (#yr0b52d).
type GatedPackage struct {
	Directory string
	Gate      string
}

// importPath is this package's import path, read from its own code, so a call of SkipUnlessOpen is matched by the path
// its file imports, whatever name the file gives it, and the match moves with the package.
var importPath = reflect.TypeFor[GatedPackage]().PkgPath()

// errorNoConstantString is a gate that reads as no constant string.
var errorNoConstantString = errors.New("reads as no constant string")

// registryVariable, registryDirectory and registryGate are the list of whole tree readers and the two fields of an
// entry Registered reads; command/steward's own test holds what it reads equal to the list the integrate job runs.
const (
	registryVariable  = "Readers"
	registryDirectory = "Directory"
	registryGate      = "Gate"
)

// Opened is every package of files, test files of the module whose root is module, each a path below it, that calls
// SkipUnlessOpen, with the gate the call names, sorted and each once. A file calls it only through the name it imports
// this package by, so this package's own test files, which call nothing of it that way, are none, and a file below
// testdata is no test's, which the walk listing files leaves out. The gate is resolved to its string, a string literal
// or a constant its package's source declares as one (gateValue); unresolved says each call whose gate reads as
// neither, by its file and line, since a gate that can't be read is a package Unheld can't hold to the list.
func Opened(module string, files []string) ([]GatedPackage, []string, error) {
	opened := []GatedPackage{}
	unresolved := []string{}
	for _, file := range files {
		fileSet := token.NewFileSet()
		parsed, parseError := parser.ParseFile(fileSet, file, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, nil, parseError
		}
		local, imports, localError := importedAs(module, parsed, importPath)
		if localError != nil {
			return nil, nil, fmt.Errorf("%s: %w", file, localError)
		}
		if !imports {
			continue
		}
		relative, relativeError := filepath.Rel(module, filepath.Dir(file))
		if relativeError != nil {
			return nil, nil, relativeError
		}
		var gateError error
		ast.Inspect(parsed, func(node ast.Node) bool {
			if gateError != nil {
				return false
			}
			call, isCall := node.(*ast.CallExpr)
			if !isCall || !callsSkipUnlessOpen(call, local) {
				return true
			}
			// A file that compiles calls it with its two arguments; one that doesn't is read as a gate unread.
			if len(call.Args) != 2 {
				unresolved = append(unresolved, fmt.Sprintf("%s calls SkipUnlessOpen with %d arguments, so its "+
					"gate reads as nothing", fileSet.Position(call.Pos()), len(call.Args)))
				return true
			}
			gate, readError := gateValue(module, filepath.Dir(file), parsed, call.Args[1])
			if errors.Is(readError, errorNoConstantString) {
				unresolved = append(unresolved, fmt.Sprintf("%s calls SkipUnlessOpen with the gate %s, which %v",
					fileSet.Position(call.Pos()), types.ExprString(call.Args[1]), readError))
				return true
			}
			if readError != nil {
				gateError = readError
				return false
			}
			opened = append(opened, GatedPackage{Directory: filepath.ToSlash(relative), Gate: gate})
			return true
		})
		if gateError != nil {
			return nil, nil, gateError
		}
	}
	slices.SortFunc(opened, compareGatedPackages)
	return slices.Compact(opened), unresolved, nil
}

// Registered is each entry of the list of whole tree readers in file, below the root module, that names a gate, in the
// list's order: the one `var Readers = []Reader{...}`, each entry's Directory a string literal and its Gate resolved as
// Opened resolves a call's (gateValue). It refuses, by what it found, a file with no such list, a list that is no
// literal, an entry that is no literal, a Directory that is no string literal and a Gate that reads as no constant
// string, so the check reading it never holds the module to less than the list says.
func Registered(module string, file string) ([]GatedPackage, error) {
	parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if parseError != nil {
		return nil, parseError
	}
	list, listError := registryList(file, parsed)
	if listError != nil {
		return nil, listError
	}
	registered := []GatedPackage{}
	for index, element := range list.Elts {
		entry, isEntry := element.(*ast.CompositeLit)
		if !isEntry {
			return nil, fmt.Errorf("%s's %s holds an entry, its %d, that is no literal", file, registryVariable,
				index+1)
		}
		fields := map[string]ast.Expr{}
		for _, field := range entry.Elts {
			keyed, isKeyed := field.(*ast.KeyValueExpr)
			if !isKeyed {
				continue
			}
			if key, isIdentifier := keyed.Key.(*ast.Ident); isIdentifier {
				fields[key.Name] = keyed.Value
			}
		}
		directory := go_syntax.StringLiteral(fields[registryDirectory])
		if directory == "" {
			return nil, fmt.Errorf("%s's %s holds an entry, its %d, whose %s is no string literal", file,
				registryVariable, index+1, registryDirectory)
		}
		gateExpression, gated := fields[registryGate]
		if !gated {
			continue
		}
		gate, gateError := gateValue(module, filepath.Dir(file), parsed, gateExpression)
		if gateError != nil {
			return nil, fmt.Errorf("%s's %s entry of %s names the gate %s, which %w", file, registryVariable,
				directory, types.ExprString(gateExpression), gateError)
		}
		registered = append(registered, GatedPackage{Directory: directory, Gate: gate})
	}
	return registered, nil
}

// registryList is the literal file declares registryVariable as, or why there is none.
func registryList(file string, parsed *ast.File) (*ast.CompositeLit, error) {
	var list *ast.CompositeLit
	for _, declaration := range parsed.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.VAR {
			continue
		}
		for _, specification := range general.Specs {
			value, isValue := specification.(*ast.ValueSpec)
			if !isValue || !slices.ContainsFunc(value.Names, func(name *ast.Ident) bool {
				return name.Name == registryVariable
			}) {
				continue
			}
			if len(value.Names) != 1 || len(value.Values) != 1 {
				return nil, fmt.Errorf("%s declares %s beside another name or with no single value", file,
					registryVariable)
			}
			if list != nil {
				return nil, fmt.Errorf("%s declares %s twice", file, registryVariable)
			}
			literal, isLiteral := value.Values[0].(*ast.CompositeLit)
			if !isLiteral {
				return nil, fmt.Errorf("%s's %s is no list literal", file, registryVariable)
			}
			list = literal
		}
	}
	if list == nil {
		return nil, fmt.Errorf("%s declares no %s", file, registryVariable)
	}
	return list, nil
}

// Unheld is each way opened, the gated packages the test files show, and registered, the list's gated entries, differ,
// each said as a finding naming the package, the gate and the side it is missing from, sorted: a package opened that
// the list holds no entry of with its gate would skip its gated tests in Tests and run them nowhere, one it holds
// twice would run them twice, and an entry no call opens would run tests that never read its gate. Empty when they
// agree.
func Unheld(opened []GatedPackage, registered []GatedPackage) []string {
	found := []string{}
	for _, gated := range opened {
		switch count := countOf(registered, gated); {
		case count == 0:
			found = append(found, fmt.Sprintf("%s's tests skip unless %s is 1, and the list of whole tree readers "+
				"holds no entry of %s with that gate, so they skip in Tests and run nowhere: add one", gated.Directory,
				gated.Gate, gated.Directory))
		case count > 1:
			found = append(found, fmt.Sprintf("the list of whole tree readers holds %d entries of %s with the gate "+
				"%s, want one", count, gated.Directory, gated.Gate))
		}
	}
	for _, entry := range registered {
		if !slices.Contains(opened, entry) {
			found = append(found, fmt.Sprintf("the list of whole tree readers' entry of %s names the gate %s, and no "+
				"test file of %s calls SkipUnlessOpen with it, so its keyed run would run tests that never read "+
				"the gate", entry.Directory, entry.Gate, entry.Directory))
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// countOf is how many of packages are gated.
func countOf(packages []GatedPackage, gated GatedPackage) int {
	count := 0
	for _, each := range packages {
		if each == gated {
			count++
		}
	}
	return count
}

// compareGatedPackages orders gated packages by directory, then gate.
func compareGatedPackages(left GatedPackage, right GatedPackage) int {
	return cmp.Or(strings.Compare(left.Directory, right.Directory), strings.Compare(left.Gate, right.Gate))
}

// callsSkipUnlessOpen is whether call calls SkipUnlessOpen through local, the name its file imports this package by:
// a selector on that name, or the bare name in a file that imports this package with a dot.
func callsSkipUnlessOpen(call *ast.CallExpr, local string) bool {
	if local == "." {
		identifier, isIdentifier := call.Fun.(*ast.Ident)
		return isIdentifier && identifier.Name == "SkipUnlessOpen"
	}
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != "SkipUnlessOpen" {
		return false
	}
	owner, isIdentifier := selector.X.(*ast.Ident)
	return isIdentifier && owner.Name == local
}

// gateValue is the string expression names in file, a file of directory below the root module: a string literal's
// value, a name its own package declares as a string constant, or a selector on a package file imports, of the module,
// whose source declares that name a string constant. Any other is errorNoConstantString, said with why.
func gateValue(module string, directory string, file *ast.File, expression ast.Expr) (string, error) {
	if value := go_syntax.StringLiteral(expression); value != "" {
		return value, nil
	}
	switch typed := expression.(type) {
	case *ast.Ident:
		return constantIn(directory, file.Name.Name, true, typed.Name)
	case *ast.SelectorExpr:
		owner, isIdentifier := typed.X.(*ast.Ident)
		if !isIdentifier {
			break
		}
		for _, imported := range file.Imports {
			local, localError := localName(module, imported)
			if localError != nil {
				return "", localError
			}
			if local != owner.Name {
				continue
			}
			ownerDirectory, inModule := moduleDirectory(module, go_syntax.StringLiteral(imported.Path))
			if !inModule {
				return "", fmt.Errorf("%w: %s is no package of the module", errorNoConstantString, owner.Name)
			}
			// Another package's name is one its non-test files declare: test files are no part of what it exports.
			return constantIn(ownerDirectory, "", false, typed.Sel.Name)
		}
		return "", fmt.Errorf("%w: the file imports no package as %s", errorNoConstantString, owner.Name)
	}
	return "", fmt.Errorf("%w: it is no string literal and no named constant", errorNoConstantString)
}

// constantIn is the string directory's Go files declare name a constant of, the files of packageName alone when it is
// set and test files only when withTests is, or errorNoConstantString when none declares it with a string literal.
func constantIn(directory string, packageName string, withTests bool, name string) (string, error) {
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return "", readError
	}
	for _, entry := range entries {
		fileName := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(fileName, ".go") ||
			(!withTests && strings.HasSuffix(fileName, "_test.go")) {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, fileName), nil,
			parser.SkipObjectResolution)
		if parseError != nil {
			return "", parseError
		}
		if packageName != "" && parsed.Name.Name != packageName {
			continue
		}
		for _, declaration := range parsed.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.CONST {
				continue
			}
			for _, specification := range general.Specs {
				value, isValue := specification.(*ast.ValueSpec)
				if !isValue {
					continue
				}
				for index, declared := range value.Names {
					if declared.Name != name {
						continue
					}
					if index < len(value.Values) {
						if constant := go_syntax.StringLiteral(value.Values[index]); constant != "" {
							return constant, nil
						}
					}
					return "", fmt.Errorf("%w: %s declares %s with no string literal", errorNoConstantString,
						filepath.ToSlash(directory), name)
				}
			}
		}
	}
	return "", fmt.Errorf("%w: %s declares no constant %s", errorNoConstantString, filepath.ToSlash(directory), name)
}

// importedAs is the name file imports the package at wanted by, and whether it imports it at all.
func importedAs(module string, file *ast.File, wanted string) (string, bool, error) {
	for _, imported := range file.Imports {
		if go_syntax.StringLiteral(imported.Path) != wanted {
			continue
		}
		local, localError := localName(module, imported)
		return local, localError == nil, localError
	}
	return "", false, nil
}

// localName is the name a file calls the package imported by: the name the import gives it, or else the name its
// package clause declares, read from its source when it is the module's, and the last element of its path, go's
// convention, when it is another's, none of which declares a gate.
func localName(module string, imported *ast.ImportSpec) (string, error) {
	if imported.Name != nil {
		return imported.Name.Name, nil
	}
	packagePath := go_syntax.StringLiteral(imported.Path)
	directory, inModule := moduleDirectory(module, packagePath)
	if !inModule {
		return path.Base(packagePath), nil
	}
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return "", readError
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, entry.Name()), nil,
			parser.PackageClauseOnly)
		if parseError != nil {
			return "", parseError
		}
		return parsed.Name.Name, nil
	}
	return "", fmt.Errorf("%s holds no Go file to name the package %s by", filepath.ToSlash(directory), packagePath)
}

// moduleDirectory is the directory below module, the root module's own, that importPath names, and whether it is one
// of the module's.
func moduleDirectory(module string, importPath string) (string, bool) {
	if importPath == repository.Module {
		return module, true
	}
	below, inModule := strings.CutPrefix(importPath, repository.Module+"/")
	if !inModule {
		return "", false
	}
	return filepath.Join(module, filepath.FromSlash(below)), true
}
