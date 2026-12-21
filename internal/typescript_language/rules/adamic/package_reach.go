package adamic

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// packageReach is a file's judgment of which types an installed package's class can reach inside its package's own
// bodies, for adamic/no-prototype-member-copy's step 2: the file's checker and program, through its copies, and each
// installed package's directory, read once for the file.
type packageReach struct {
	copies      *prototypeMemberCopies
	directories map[string]string
}

/*
 * namesType is whether a package's class can reach a type inside its package's own bodies, which a program's sites
 * never show (Adamic's second ruling on #bhn8acw): only if the package can name the type. So a class an installed
 * package declares admits a type declared in that package or in one it depends on, transitively, by the package.json
 * of each (rule.InstalledPackageDependencies). One that can't be read fails closed and admits. A type the default
 * library declares can be named by every package. A class the default library declares can name only the default
 * library's types. A type of the program's own can't be named by any package.
 */
func (reach *packageReach) namesType(class *ast.Node, part *checker.Type) bool {
	program := reach.copies.program
	classFile := ast.GetSourceFileOfNode(class)
	classPackage, classDirectory, installed := rule.InstalledPackageOf(program, classFile)
	classIsLibrary := rule.IsSourceFileDefaultLibrary(program, classFile)
	if !installed && !classIsLibrary {
		return false
	}
	var reachable map[string]bool
	readable := true
	for _, declaration := range flowTypeDeclarations(reach.copies.typeChecker, part) {
		file := ast.GetSourceFileOfNode(declaration)
		if rule.IsSourceFileDefaultLibrary(program, file) {
			return true
		}
		if classIsLibrary {
			continue
		}
		typePackage, _, typeInstalled := rule.InstalledPackageOf(program, file)
		if !typeInstalled {
			continue
		}
		if reachable == nil {
			reachable, readable = reach.dependencyClosure(classPackage, classDirectory)
		}
		if !readable || reachable[typePackage] || reachable[strings.TrimPrefix(typePackage, "@types/")] {
			return true
		}
	}
	return false
}

// flowTypeDeclarations is the declaration of every type part is or holds, as flowTypeKeys reads it.
func flowTypeDeclarations(typeChecker *checker.Checker, part *checker.Type) []*ast.Node {
	var declarations []*ast.Node
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsInstantiable != 0:
			walk(checker.CheckerGetBaseConstraintOfType(typeChecker, current), depth+1)
		case current.Flags()&checker.TypeFlagsObject != 0:
			symbol := current.Symbol()
			if alias := current.Alias(); alias != nil && alias.Symbol() != nil {
				symbol = alias.Symbol()
			}
			if symbol != nil {
				declarations = append(declarations, symbol.Declarations()...)
			}
		}
	}
	walk(part, 0)
	return declarations
}

// dependencyClosure is the installed package named name in directory, every package it depends on, transitively,
// each under its own name and, for a `@types/` package, the package it types, and false when a package.json on the
// way can't be read. A dependency is looked for where the compiler loaded a file of it from.
func (reach *packageReach) dependencyClosure(name string, directory string) (map[string]bool, bool) {
	program := reach.copies.program
	if reach.directories == nil {
		reach.directories = map[string]string{}
		for _, file := range program.SourceFiles() {
			if each, eachDirectory, installed := rule.InstalledPackageOf(program, file); installed {
				if _, seen := reach.directories[each]; !seen {
					reach.directories[each] = eachDirectory
				}
			}
		}
	}
	reachable := map[string]bool{name: true, strings.TrimPrefix(name, "@types/"): true}
	queue := []string{directory}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		dependencies, read := rule.InstalledPackageDependencies(program, current)
		if !read {
			return reachable, false
		}
		for _, dependency := range dependencies {
			for _, named := range []string{dependency, "@types/" + dependency} {
				if reachable[named] {
					continue
				}
				reachable[named] = true
				if dependencyDirectory, loaded := reach.directories[named]; loaded {
					queue = append(queue, dependencyDirectory)
				}
			}
		}
	}
	return reachable, true
}
