//go:build cohere_rules

package driver

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// modulePath is the Go module every rule package lives in, so a rule's package import path names a folder below the
// module's root.
const modulePath = "github.com/system-inc/cohere/"

// packageStateVariables is the names of the package-level variables in the Go package at importPath, a folder of
// this module, that can hold state a walk's workers share. The folder's non-test files are parsed and a `var` at file
// scope counts when any of these holds:
//
//   - its type or value names a `sync` or `sync/atomic` type (a Mutex, a Map, a Once, an atomic counter), or a struct
//     holding one;
//   - it is a rule.CheckerMemo, which holds one;
//   - it is a channel or a pointer, or is built by `make`, `new` or `&`, so a map made at run time counts;
//   - it is declared with no value and is not an error, so something assigns it later.
//
// A function literal's body is not read: a rule's definition holds its Run closure, and what that closure builds is
// its own. A variable that is only read after its initializer runs does not count: `errors.New(...)`, a compiled
// regexp, a rule's own definition, a message handle, a string, and a map or slice written out as a
// literal, a table of constants. The blank identifier does not count either.
func packageStateVariables(importPath string) ([]string, error) {
	// A test runs in its package's folder, which sits two levels below the module's root.
	moduleRoot := filepath.Join("..", "..")
	directory := filepath.Join(moduleRoot, filepath.FromSlash(strings.TrimPrefix(importPath, modulePath)))
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return nil, readError
	}
	fileSet := token.NewFileSet()
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(fileSet, filepath.Join(directory, entry.Name()), nil, 0)
		if parseError != nil {
			return nil, parseError
		}
		for _, declaration := range file.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				variable, isVariable := spec.(*ast.ValueSpec)
				if isVariable && variableKeepsState(variable) {
					for _, name := range variable.Names {
						if name.Name != "_" {
							names = append(names, name.Name)
						}
					}
				}
			}
		}
	}
	slices.Sort(names)
	return names, nil
}

// variableKeepsState is whether one file-scope `var` holds state, by the criterion on packageStateVariables.
func variableKeepsState(variable *ast.ValueSpec) bool {
	if len(variable.Values) == 0 {
		if identifier, isIdentifier := variable.Type.(*ast.Ident); isIdentifier && identifier.Name == "error" {
			return false
		}
		return true
	}
	parts := slices.Clone(variable.Values)
	if variable.Type != nil {
		parts = append(parts, variable.Type)
	}
	found := false
	for _, part := range parts {
		ast.Inspect(part, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.FuncLit:
				// A function's body runs later and makes its own values; only what the variable is holds state.
				return false
			case *ast.SelectorExpr:
				if identifier, isIdentifier := typed.X.(*ast.Ident); isIdentifier &&
					(identifier.Name == "sync" || identifier.Name == "atomic" || typed.Sel.Name == "NewCheckerMemo") {
					found = true
				}
			case *ast.ChanType, *ast.StarExpr:
				found = true
			case *ast.UnaryExpr:
				if typed.Op == token.AND {
					found = true
				}
			case *ast.CallExpr:
				if identifier, isIdentifier := typed.Fun.(*ast.Ident); isIdentifier &&
					(identifier.Name == "make" || identifier.Name == "new") {
					found = true
				}
			}
			return !found
		})
	}
	return found
}

// requireStatefulRulesReported fails when a Go package that keeps state (packageStateVariables) has no rule that
// found anything in the serial walk. Such a package is exactly where a data race between workers could hide, and a
// walk in which all its rules sit idle would pass a race run without ever touching the state. Each line of serial is
// one finding, as walkMixedTree writes it, with the rule's name before the message.
func requireStatefulRulesReported(test *testing.T, serial []string) {
	test.Helper()
	reportedPackages := map[string]bool{}
	statefulPackages := map[string][]string{}
	for _, entry := range registry.All() {
		if _, known := statefulPackages[entry.RunPackage]; !known {
			variables, stateError := packageStateVariables(entry.RunPackage)
			if stateError != nil {
				test.Fatalf("reading the Go package %s of rule %s: %v", entry.RunPackage, entry.Name, stateError)
			}
			statefulPackages[entry.RunPackage] = variables
		}
		for _, line := range serial {
			if strings.Contains(line, " "+entry.Name+": ") {
				reportedPackages[entry.RunPackage] = true
				break
			}
		}
	}
	for importPath, variables := range statefulPackages {
		if len(variables) > 0 && !reportedPackages[importPath] {
			test.Errorf("no rule of the Go package %s found anything in the serial walk, and the package keeps state "+
				"in %s, so a race in it would go unseen; grow the mixed tree until one of its rules reports",
				importPath, strings.Join(variables, ", "))
		}
	}
}

// requireRulesReported fails for each named rule that found nothing in the serial walk. They are the rules that reach
// the shared state a package keeps by name, so the test cannot pass while one sits idle even if another rule of its
// package reports.
func requireRulesReported(test *testing.T, serial []string, names ...string) {
	test.Helper()
	for _, name := range names {
		if !slices.ContainsFunc(serial, func(line string) bool { return strings.Contains(line, " "+name+": ") }) {
			test.Errorf("rule %s found nothing in the serial walk, so the state it shares across files went unused",
				name)
		}
	}
}
