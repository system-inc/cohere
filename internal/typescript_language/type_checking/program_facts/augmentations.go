package program_facts

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// AugmentedModules is, for each file of files, every one a program holds, that adds to modules by
// `declare module "./lib"` and shows nobody else anything, those modules. Whoever reaches none of them sees nothing the
// file declares, so a key can follow an import from each of them to the file and leave everyone else's alone. Without
// that, one such block in a file that also imports a page sent every file of a project back to be checked after an edit
// to anything the page reaches (#whk2bgh).
//
// A file it leaves out may show everyone something, so what it imports is in every key:
//   - one that declares a global, or a module that resolves to no file of the program.
//   - a declaration file, which can be a global namespace too.
//   - one that declares either below its top level, where a wildcard's module is for everyone.
//   - one whose block has the name of a module that a script or a global declaration file makes, as @types/node makes
//     "events". The compiler adds to that one, even where the name also leads to a file of the project. A script with
//     such a block is always among these, since it makes the module itself, and it does so without a `declare` too,
//     which the compiler reports and then allows.
//   - one that adds to a module that hands on an export it doesn't declare itself (handsOn), or that another file's
//     block makes hand one on. The compiler adds to a type where it is declared, for whoever sees it there, and that
//     may be another file, an ambient module or a global namespace.
//
// It says who sees the file, never which of its declarations they can name. A call that never returns and a JSX factory
// change a type and are named by nothing, and a rule that came to a declaration may read on in its file.
func AugmentedModules(
	program *compiler.Program,
	files []*ast.SourceFile,
) map[*ast.SourceFile][]tspath.PathKey {
	augmented := map[*ast.SourceFile][]tspath.PathKey{}
	isHandedOn := map[tspath.PathKey]bool{}
	isAmbient := map[string]bool{}
	for _, file := range files {
		if file.ExternalModuleIndicator != nil {
			continue
		}
		for _, statement := range file.Statements.Nodes {
			if ast.IsAmbientModule(statement) {
				isAmbient[statement.Name().Text()] = true
			}
		}
	}
	for _, file := range files {
		var resolved map[string][]tspath.PathKey
		showsOthers := file.IsDeclarationFile
		var modules []tspath.PathKey
		for _, statement := range file.Statements.Nodes {
			if !ast.IsAmbientModule(statement) {
				continue
			}
			if resolved == nil {
				resolved = resolvedBySpecifier(program, file)
			}
			name := statement.Name().Text()
			named := resolved[name]
			if !ast.IsStringLiteral(statement.Name()) || len(named) == 0 || isAmbient[name] {
				showsOthers = true
				continue
			}
			modules = append(modules, named...)
			if handsOn(statement) {
				for _, path := range named {
					isHandedOn[path] = true
				}
			}
		}
		// Asked last, and so of the few files that add to a module: it can walk a whole file.
		if !showsOthers && len(modules) > 0 && !nestsAnAmbientModule(file) {
			slices.Sort(modules)
			augmented[file] = slices.Compact(modules)
		}
	}
	for file, modules := range augmented {
		if slices.ContainsFunc(modules, func(path tspath.PathKey) bool {
			module := program.GetSourceFileByPath(path)
			return isHandedOn[path] || module == nil || ast.IsSourceFileJS(module) || handsOn(module.AsNode())
		}) {
			delete(augmented, file)
		}
	}
	return augmented
}

// Augmenting is AugmentedModules the other way round: for each module, by its path, the files that add to it.
func Augmenting(program *compiler.Program, files []*ast.SourceFile) map[tspath.PathKey][]*ast.SourceFile {
	augmented := AugmentedModules(program, files)
	augmenting := map[tspath.PathKey][]*ast.SourceFile{}
	for _, file := range files {
		for _, path := range augmented[file] {
			augmenting[path] = append(augmenting[path], file)
		}
	}
	return augmenting
}

// handsOn reports whether anything in node, a module or a block that adds to one, can export what it doesn't declare:
// an `export` with names or a module to it, `export =`, `export default` of an expression, or an `import Box = `, at
// any depth, since a namespace can hold one. An empty `export {}` hands on nothing.
func handsOn(node *ast.Node) bool {
	return eachNodeIn(node, func(node *ast.Node) bool {
		if ast.IsExportDeclaration(node) {
			clause := node.AsExportDeclaration().ExportClause
			return node.ModuleSpecifier() != nil || clause != nil && len(clause.Elements()) > 0
		}
		return ast.IsExportAssignment(node) || ast.IsImportEqualsDeclaration(node)
	})
}

// resolvedBySpecifier is the files the program loaded for each module specifier file writes, one for each way it
// resolves one.
func resolvedBySpecifier(program *compiler.Program, file *ast.SourceFile) map[string][]tspath.PathKey {
	resolved := map[string][]tspath.PathKey{}
	for key, resolution := range program.GetResolvedModules()[file.PathKey()] {
		if resolution == nil || resolution.ResolvedFileName == "" {
			continue
		}
		if target := program.GetSourceFileForResolvedModule(resolution); target != nil {
			resolved[key.Name] = append(resolved[key.Name], target.PathKey())
		}
	}
	return resolved
}

// eachNodeIn hands visit node and everything under it, until visit answers true, which it then answers too.
func eachNodeIn(node *ast.Node, visit func(node *ast.Node) bool) bool {
	return visit(node) || node.ForEachChild(func(child *ast.Node) bool { return eachNodeIn(child, visit) })
}
