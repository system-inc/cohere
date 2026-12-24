package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// The platform's Date's home: the one small file of nexus that names it, for a test that hands a tool of ours a Date on
// purpose and for a file whose library demands one (#2vs583n). nexus/correctness-no-date leaves the file alone, lets
// the Date its function makes go straight to a library, and reports whatever else is imported of it outside a test,
// since its Date is typed too narrowly for the checker to call it one and nothing else would see it used.

// nativeDateModule is the home as every file imports it, and nativeDateForLibrary the function it exports that makes a
// library's Date of an instant.
const (
	nativeDateModule     = "@nexus/source/time/NativeDate"
	nativeDateForLibrary = "libraryDateFromInstant"
)

// testTripwiresModule puts itself in the place of the platform's clock while a test runs, so it takes the home's Date
// though it is no test.
const testTripwiresModule = "@nexus/source/test/TestTripwires"

// nativeDateHome is the home as one file meets it.
type nativeDateHome struct {
	ruleContext rule.Context
	program     rule.Program
	// paths are where the program's `paths` map the home, each without an extension.
	paths []string
	// isThere is whether the program has the home, and makesLibraryDates whether it exports nativeDateForLibrary.
	isThere           bool
	makesLibraryDates bool
}

// newNativeDateHome is the home for one file. A rule making one declares ReadsCompilerOptions, ReadsOtherFiles and
// ReadsModuleResolution, and keeps nativeDateModule's content in its program fingerprint.
func newNativeDateHome(ruleContext rule.Context, program rule.Program) *nativeDateHome {
	paths := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), nativeDateModule)
	home := &nativeDateHome{ruleContext: ruleContext, program: program, paths: paths}
	home.isThere = len(mapped_module.Files(program, paths)) > 0
	home.makesLibraryDates = home.isThere && mapped_module.Export(program, ruleContext.TypeChecker, nativeDateModule,
		nativeDateForLibrary, ast.SymbolFlagsValue) != nil
	return home
}

// isLibraryDateCall says whether a node is a call of the home's function that makes a library's Date, under whatever
// name the file imports it by.
func (home *nativeDateHome) isLibraryDateCall(node *ast.Node) bool {
	if node.Kind != ast.KindCallExpression {
		return false
	}
	name := ast.SkipParentheses(node.Expression())
	if name.Kind == ast.KindPropertyAccessExpression {
		name = name.Name()
	}
	return home.isLibraryDateFunction(name)
}

// isLibraryDateFunction says whether a name is the home's function that makes a library's Date.
func (home *nativeDateHome) isLibraryDateFunction(name *ast.Node) bool {
	if !home.makesLibraryDates || name.Kind != ast.KindIdentifier {
		return false
	}
	symbol := home.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, home.ruleContext.TypeChecker)
	}
	if symbol == nil || symbol.Name() != nativeDateForLibrary {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if mapped_module.IsDeclaredIn(home.program, nativeDateModule, declaration) {
			return true
		}
	}
	return false
}

// importsForTests are what a file that is no test imports of the home that is a test's alone, each by the node to
// report: a name other than nativeDateForLibrary, one re-exported among them, and the module's own name where the
// import takes all of it, `import *`, `export *`, `import()`, `require()` or a type written `import('...')`. An import
// for its effect alone takes nothing.
func (home *nativeDateHome) importsForTests() []*ast.Node {
	sourceFile := home.ruleContext.SourceFile
	if !home.isThere || test_material.IsTestMaterial(sourceFile.FileName().AsString(),
		home.ruleContext.FilePathFromRoot(), home.program.TestsRoutes()) ||
		isModuleFile(home.program, []string{testTripwiresModule}, sourceFile.FileName().AsString()) {
		return nil
	}
	var found []*ast.Node
	for _, specifier := range sourceFile.Imports() {
		if specifier == nil || !ast.IsStringLiteralLike(specifier) {
			continue
		}
		resolved := home.program.ResolveModule(sourceFile, specifier)
		if resolved.IsResolved() && mapped_module.IsFile(home.paths, home.program.UseCaseSensitiveFileNames(),
			resolved.ResolvedFileName) {
			found = append(found, takenForTests(specifier)...)
		}
	}
	return found
}

// takenForTests are the nodes of what one import or re-export of the home takes beside nativeDateForLibrary.
func takenForTests(specifier *ast.Node) []*ast.Node {
	declaration := specifier.Parent
	if declaration == nil {
		return nil
	}
	var names []*ast.Node
	switch declaration.Kind {
	case ast.KindImportDeclaration:
		bindings := imports.BindingsOf(declaration)
		if bindings.Default != nil {
			names = append(names, bindings.Default)
		}
		if bindings.Namespace != nil {
			names = append(names, bindings.Namespace)
		}
		for _, named := range bindings.Named {
			if imports.ImportedNameOf(named) != nativeDateForLibrary {
				names = append(names, named)
			}
		}
		return names
	case ast.KindExportDeclaration:
		clause := declaration.AsExportDeclaration().ExportClause
		if clause == nil || clause.Kind != ast.KindNamedExports {
			return []*ast.Node{specifier}
		}
		for _, named := range clause.AsNamedExports().Elements.Nodes {
			taken := named.PropertyName()
			if taken == nil {
				taken = named.Name()
			}
			if taken.Text() != nativeDateForLibrary {
				names = append(names, named)
			}
		}
		return names
	}
	return []*ast.Node{specifier}
}
