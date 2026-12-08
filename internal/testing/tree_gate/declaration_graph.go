package tree_gate

import (
	"go/ast"
	"slices"
	"strings"
)

// declarationGraph is the test files' top-level declarations, each by its package and name, `package.name` for a
// function or variable and `package.(method)` for every method of that name, with the declarations its body or
// initializer names.
type declarationGraph struct {
	callees map[string][]string
}

// methodKey is the key every method of name in packageName shares, since syntax can't tell their receivers apart.
func methodKey(packageName string, name string) string {
	return packageName + ".(" + name + ")"
}

// add reads file's top-level functions, methods and package variables into the graph, with the names each one's body
// or initializer holds, which named resolves to declarations once every file is read.
func (graph *declarationGraph) add(file *ast.File) {
	packageName := file.Name.Name
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			key := packageName + "." + typed.Name.Name
			if typed.Recv != nil {
				key = methodKey(packageName, typed.Name.Name)
			}
			graph.callees[key] = append(graph.callees[key], namesIn(packageName, typed)...)
		case *ast.GenDecl:
			for _, specification := range typed.Specs {
				value, isValue := specification.(*ast.ValueSpec)
				if !isValue {
					continue
				}
				for _, name := range value.Names {
					key := packageName + "." + name.Name
					graph.callees[key] = append(graph.callees[key], namesIn(packageName, value)...)
				}
			}
		}
	}
}

// namesIn is every name node holds as a key the graph may declare: an identifier as its package's declaration of that
// name, a selector's name as every method of that name in its package, and a selector on another package of the
// directory, an external test package's reach into the internal one, as that package's declaration.
func namesIn(packageName string, node ast.Node) []string {
	var names []string
	ast.Inspect(node, func(inner ast.Node) bool {
		switch typed := inner.(type) {
		case *ast.Ident:
			names = append(names, packageName+"."+typed.Name)
		case *ast.SelectorExpr:
			names = append(names, methodKey(packageName, typed.Sel.Name))
			if qualifier, isIdentifier := typed.X.(*ast.Ident); isIdentifier {
				names = append(names, qualifier.Name+"."+typed.Sel.Name)
			}
		}
		return true
	})
	return names
}

// declaring is the keys rootHelper is declared under in any package of the files: as a function, a variable or a
// method.
func (graph *declarationGraph) declaring(rootHelper string) []string {
	var keys []string
	for key := range graph.callees {
		_, name, _ := strings.Cut(key, ".")
		if name == rootHelper || name == "("+rootHelper+")" {
			keys = append(keys, key)
		}
	}
	return keys
}

// reaches reports whether from, a declaration's key, names one of targets, through any chain of the declarations the
// graph holds. A name the graph declares nothing for, a local's, a field's or another package's, ends its chain.
func (graph *declarationGraph) reaches(from string, targets []string) bool {
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, callee := range graph.callees[current] {
			if slices.Contains(targets, callee) {
				return true
			}
			if _, isDeclared := graph.callees[callee]; isDeclared && !seen[callee] {
				seen[callee] = true
				queue = append(queue, callee)
			}
		}
	}
	return false
}
