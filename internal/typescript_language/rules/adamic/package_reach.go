package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// packageReach is what the installed packages say of which types their classes reach, for
// adamic/no-prototype-member-copy's step 2: the program, and each installed package's directory, read once for the
// file.
type packageReach struct {
	program     rule.Program
	directories map[string][]string
}

/*
 * declaresType is whether a package's class can reach a type inside its package's own bodies, which a program's sites
 * never show (Adamic's second ruling on #bhn8acw): only if its package declares the type. A package can name the types
 * of each package it depends on too, and nearly every one built on React can name HTMLAttributes, so naming one says
 * nothing of a class of its reaching it. A package's class reaches a type another package or the default library
 * declares only where the program takes such a value from the package, or carries one there (flowAdmissions). A default
 * library's generic type is read through to its type arguments, so `Omit<Failure, 'type'>` is declared where Failure
 * is. A class the default library declares reaches the default library's own types.
 *
 * names is the judged file's, and classFile the file that declares the class.
 */
func (reach *packageReach) declaresType(names *flowTypeNames, classFile *ast.SourceFile, part *checker.Type) bool {
	program := reach.program
	classPackage, _, installed := rule.InstalledPackageOf(program, classFile)
	classIsLibrary := rule.IsSourceFileDefaultLibrary(program, classFile)
	return slices.ContainsFunc(names.declarationsOf(part), func(declaration *ast.Node) bool {
		file := ast.GetSourceFileOfNode(declaration)
		if classIsLibrary || rule.IsSourceFileDefaultLibrary(program, file) {
			return classIsLibrary && rule.IsSourceFileDefaultLibrary(program, file)
		}
		typePackage, _, typeInstalled := rule.InstalledPackageOf(program, file)
		return installed && typeInstalled && isSamePackage(classPackage, typePackage)
	})
}

// isSamePackage is whether two names are one package's, a `@types/` package being the one it types.
func isSamePackage(one string, other string) bool {
	return strings.TrimPrefix(one, "@types/") == strings.TrimPrefix(other, "@types/")
}

// dependencyClosure is the installed package named name in directory, every package it depends on, transitively,
// each under its own name and, for a `@types/` package, the package it types, and false when a package.json on the
// way can't be read. A dependency is looked for where the compiler loaded a file of it from. One installed twice may be
// either copy, so what each depends on counts, which leaves the answer to no order the files loaded in.
func (reach *packageReach) dependencyClosure(name string, directory string) (map[string]bool, bool) {
	program := reach.program
	directories := reach.installedDirectories()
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
				queue = append(queue, directories[named]...)
			}
		}
	}
	return reachable, true
}

// installedDirectories is each installed package's directories, by its name: the list the fingerprint hashes the
// manifests of (prototypeMemberCopyFingerprint), so none is read unhashed.
func (reach *packageReach) installedDirectories() map[string][]string {
	if reach.directories == nil {
		reach.directories = rule.InstalledPackageDirectories(reach.program)
	}
	return reach.directories
}

// directoryOf is where the package the index calls from is installed, and "" for one the program loads no file of,
// whose manifest then can't be read.
func (reach *packageReach) directoryOf(from flowPackage) string {
	for _, directory := range reach.installedDirectories()[from.name] {
		if rule.FingerprintPath(reach.program, directory) == from.directory {
			return directory
		}
	}
	return ""
}
