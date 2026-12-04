package rule

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// IsSourceFileDefaultLibrary checks declaration-file kind and the program's exact default-library
// identity, including configured-library path fallback. It reads no source text or declaration syntax.
func IsSourceFileDefaultLibrary(program Program, file *ast.SourceFile) bool {
	if !file.IsDeclarationFile {
		return false
	}

	if program.IsSourceFileDefaultLibrary(file.PathKey()) {
		return true
	}

	options := program.Options()

	if options.NoLib.IsTrue() {
		return false
	}

	// copied from program.go
	var libs []string
	if options.Lib == nil {
		name := tsoptions.GetDefaultLibFileName(options)
		libs = append(libs, tspath.CombinePaths(program.DefaultLibraryPath(), name))
	} else {
		for _, lib := range options.Lib {
			name, ok := tsoptions.GetLibFileName(lib)
			if ok {
				libs = append(libs, tspath.CombinePaths(program.DefaultLibraryPath(), name))
			}
			// !!! error on unknown name
		}
	}

	sensitivity := tspath.CaseInsensitive
	if program.UseCaseSensitiveFileNames() {
		sensitivity = tspath.CaseSensitive
	}
	for _, lib := range libs {
		if tspath.ComparePaths(file.FileName().AsString(), lib, sensitivity) == 0 {
			return true
		}
	}
	return false
}

// IsSymbolFromDefaultLibrary reports whether any declaration belongs to a default library.
// It exposes only provenance, never syntax.
func IsSymbolFromDefaultLibrary(
	program Program,
	symbol *ast.Symbol,
) bool {
	if symbol == nil {
		return false
	}

	for _, declaration := range symbol.Declarations() {
		sourceFile := ast.GetSourceFileOfNode(declaration)
		if IsSourceFileDefaultLibrary(program, sourceFile) {
			return true
		}
	}

	return false
}

// MergesWithLibrary reports whether a named declaration merges with one a library declares rather
// than this program: a default library file, or a file the compiler found by searching node_modules,
// an installed package such as @types/node. That is an interface at a script's top level or inside
// `declare global` under a name a lib file also gives an interface, like `ArrayConstructor` or
// `JSON`, or under a name a package declares globally, like `NodeJS.Process`. The checker's symbol
// for the name is the merged one, so its declarations hold the library's beside this file's, while a
// module's own interface of the same name is a separate symbol and answers false.
//
// A rule rewriting such a declaration into a spelling that cannot merge turns a program that compiles
// into one that does not: a function property beside the library's method of the same name is TS2717
// or TS2300, by the order the compiler merges in, and a type alias beside its interface is TS2300. A
// rename stops the merge, so the members it adds go missing. The library is not ours to rewrite to
// match, so the finding could never be fixed honestly.
//
// Both answers are the program's own, never a path test: IsSourceFileDefaultLibrary for lib, and for
// a package the compiler's record of the files it reached through a resolution into node_modules
// (Program.IsSourceFileFromExternalLibrary). A declaration file the tsconfig names is the program's,
// so two of its own interfaces merging still answer false: both are ours, and can be renamed together.
//
// The rule declares NeedsTypeChecker and ReadsCompilerOptions | ReadsDefaultLibrary |
// ReadsModuleResolution. With no checker or program, which happens only when the program could not be
// built and is reported as such, it answers false and the rule judges the declaration as its syntax
// alone would.
func MergesWithLibrary(ruleContext Context, declaration *ast.Node) bool {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil || declaration.Name() == nil {
		return false
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name())
	if symbol == nil {
		return false
	}
	for _, merged := range symbol.Declarations() {
		if isLibraryFile(ruleContext.Program, ast.GetSourceFileOfNode(merged)) {
			return true
		}
	}
	return false
}

// IsExportOfModuleImplementedElsewhere reports whether a declaration is exported from an ambient module
// declaration, `declare module 'shop/http' { export interface HttpRequest {} }`, whose module no source
// file of this program implements: a runtime, a host or a package provides it. Programs import its
// exports by that module's name, so their spelling is the module's API, and a house convention for the
// repository's own types does not reach it.
//
// It is the third case of one question, whether a name is someone else's surface. A lib file declares
// it, or an installed package does (MergesWithLibrary), or a module the program declares but does not
// implement exports it (this). The first two ask where the name's declarations live; this asks where the
// module's do.
//
// Both halves are the compiler's answers, never a name pattern. Exported is the binder's: the declaration's
// symbol has the module for its parent, which also holds a declaration with no `export` in a module
// body with no export list, since TypeScript exports every declaration there. Implemented is the
// checker's: its symbol for the module name is the one every import of that name binds to, and when the
// declaration augments a module the program resolves (`declare module './Store'` inside a module, or a
// package's name), that symbol is merged with the module's file. A file of the program among its
// declarations means the program implements the module, so its exports are judged like any other; a lib
// or node_modules file there is the package's, which leaves the exports someone else's.
//
// A name the program would also reach through a path alias still answers true: the checker binds every
// import of a name a global `declare module` declares to that declaration, ahead of resolution, and the
// program never resolves the declaration's own name, so no answer here reaches the aliased file. That
// errs toward silence. Only a direct member of the module's body is asked about.
//
// The rule declares NeedsTypeChecker and ReadsCompilerOptions | ReadsDefaultLibrary |
// ReadsModuleResolution, as for MergesWithLibrary, and with no checker or program it answers false.
func IsExportOfModuleImplementedElsewhere(ruleContext Context, declaration *ast.Node) bool {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
		return false
	}
	body := declaration.Parent
	if body == nil || body.Kind != ast.KindModuleBlock {
		return false
	}
	moduleDeclaration := body.Parent
	if !ast.IsModuleDeclaration(moduleDeclaration) ||
		moduleDeclaration.AsModuleDeclaration().Name().Kind != ast.KindStringLiteral {
		return false
	}
	if declaration.Symbol() == nil || declaration.Symbol().Parent() == nil {
		return false
	}
	module := ruleContext.TypeChecker.GetSymbolAtLocation(moduleDeclaration.Name())
	if module == nil {
		return false
	}
	for _, implementation := range module.Declarations() {
		if ast.IsSourceFile(implementation) &&
			!isLibraryFile(ruleContext.Program, implementation.AsSourceFile()) {
			return false
		}
	}
	return true
}

// isLibraryFile reports whether a library declares file rather than this program: a default library
// file, or a file the compiler found by searching node_modules.
func isLibraryFile(program Program, file *ast.SourceFile) bool {
	return file != nil && (IsSourceFileDefaultLibrary(program, file) || program.IsSourceFileFromExternalLibrary(file))
}

// IsDeclaredOnlyInDefaultLibraries reports whether every declaration with a source file is in a
// default library. Missing files, an empty symbol, and nil are accepted, preserving the built-in-array
// exemption's vacuous-all query rather than the any query above. It hands back no syntax.
func IsDeclaredOnlyInDefaultLibraries(program Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return true
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file != nil && !IsSourceFileDefaultLibrary(program, file) {
			return false
		}
	}
	return true
}
