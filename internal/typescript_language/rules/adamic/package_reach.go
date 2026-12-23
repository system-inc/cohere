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
	directories map[string][]string
}

/*
 * namesType is whether a package's class can reach a type inside its package's own bodies, which a program's sites
 * never show (Adamic's second ruling on #bhn8acw): only if the package can name the type. So a class an installed
 * package declares admits a type declared in that package or in one it depends on, transitively, by the package.json
 * of each (rule.InstalledPackageDependencies). One that can't be read fails closed and admits. The default library is
 * no package's dependency, though every package can name its types: a package's class reaches one of those only where
 * the program takes such a value from the package, or carries one there (flowAdmissions). A default library's generic
 * type is read through to its type arguments, so `Omit<Failure, 'type'>` is declared where Failure is. A class the
 * default library declares can name only the default library's types. A type of the program's own can't be named by
 * any package. classFile is the file that declares the class.
 */
func (reach *packageReach) namesType(classFile *ast.SourceFile, part *checker.Type) bool {
	program := reach.copies.program
	classPackage, classDirectory, installed := rule.InstalledPackageOf(program, classFile)
	classIsLibrary := rule.IsSourceFileDefaultLibrary(program, classFile)
	if !installed && !classIsLibrary {
		return false
	}
	var closure packageClosure
	for _, declaration := range reach.copies.names.declarationsOf(part) {
		file := ast.GetSourceFileOfNode(declaration)
		if rule.IsSourceFileDefaultLibrary(program, file) {
			if classIsLibrary {
				return true
			}
			continue
		}
		if classIsLibrary {
			continue
		}
		typePackage, _, typeInstalled := rule.InstalledPackageOf(program, file)
		if !typeInstalled {
			continue
		}
		if closure.reachable == nil {
			closure.reachable, closure.readable = reach.dependencyClosure(classPackage, classDirectory)
		}
		if closure.holds(typePackage) {
			return true
		}
	}
	return false
}

// dependencyClosure is the installed package named name in directory, every package it depends on, transitively,
// each under its own name and, for a `@types/` package, the package it types, and false when a package.json on the
// way can't be read. A dependency is looked for where the compiler loaded a file of it from. One installed twice may be
// either copy, so what each depends on counts, which leaves the answer to no order the files loaded in.
func (reach *packageReach) dependencyClosure(name string, directory string) (map[string]bool, bool) {
	program := reach.copies.program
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
		reach.directories = rule.InstalledPackageDirectories(reach.copies.program)
	}
	return reach.directories
}

// directoryOf is where the package the index calls from is installed, and "" for one the program loads no file of,
// whose manifest then can't be read.
func (reach *packageReach) directoryOf(from flowPackage) string {
	for _, directory := range reach.installedDirectories()[from.name] {
		if rule.FingerprintPath(reach.copies.program, directory) == from.directory {
			return directory
		}
	}
	return ""
}
