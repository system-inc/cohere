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
	return isDeclaredByLibrary(ruleContext.Program,
		ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name()))
}

// InsideMemberMergingWithLibrary reports whether node is, or sits in the signature of, a declaration
// that merges under its own name with one a library declares: a member of an interface whose merged
// symbol (`isArray` in `ArrayConstructor`, `cwd` in `NodeJS.Process`) also has a declaration in a
// library file, or a global function that is also a library's (`parseInt` inside `declare global`).
// The library is the one MergesWithLibrary means, a default library file or an installed package.
//
// The question is per member, where MergesWithLibrary's is per interface. A rule judging a member's
// signature (an `any`, a type predicate, a type parameter) judges a shape that, under lib's name, is an
// overload of lib's own or a property TypeScript requires to match lib's exactly (TS2717). That shape
// is set by the library, which is not ours to rewrite. A member the program adds under a name the
// library does not declare (`extra` in a merging `Set<T>`) is ours alone and answers false, as does a
// module's own interface or function, which merges with nothing.
//
// The walk goes up from node to the first interface member or function declaration and asks the
// checker about that one. It answers false at a body, whose contents are the program's, and for a
// member of a type literal it keeps going, since a type literal merges with nothing and its member is
// part of the enclosing member's shape. A call, construct or index signature has no name, so its symbol
// is the interface's `__call`, `__new` or `__index` member, which merges with the library's the same
// way.
//
// The rule declares what MergesWithLibrary's does: NeedsTypeChecker and ReadsCompilerOptions |
// ReadsDefaultLibrary | ReadsModuleResolution. With no checker or program it answers false.
func InsideMemberMergingWithLibrary(ruleContext Context, node *ast.Node) bool {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
		return false
	}
	for current := node; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindPropertySignature, ast.KindMethodSignature, ast.KindCallSignature,
			ast.KindConstructSignature, ast.KindIndexSignature:
			if current.Parent == nil || current.Parent.Kind != ast.KindInterfaceDeclaration {
				continue
			}
			return isDeclaredByLibrary(ruleContext.Program,
				ruleContext.TypeChecker.GetSymbolOfDeclaration(current))
		case ast.KindFunctionDeclaration:
			return isDeclaredByLibrary(ruleContext.Program,
				ruleContext.TypeChecker.GetSymbolOfDeclaration(current))
		case ast.KindBlock:
			return false
		}
	}
	return false
}

// isDeclaredByLibrary reports whether a merged symbol has a declaration in a library's file rather than
// the program's: a default library file, or a file the compiler found by searching node_modules. Both
// answers are the program's own, never a path test (see MergesWithLibrary).
func isDeclaredByLibrary(program Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, merged := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(merged)
		if file != nil && (IsSourceFileDefaultLibrary(program, file) ||
			program.IsSourceFileFromExternalLibrary(file)) {
			return true
		}
	}
	return false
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
