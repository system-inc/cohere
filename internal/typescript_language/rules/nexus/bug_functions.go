package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// bugFunctions knows nexus's bug functions, the check, the report and the record of a bug, by the declaration a call
// resolves to, through any import alias or a namespace import, never by how a file spells it: a local function of
// the same name is not nexus's. nexus/correctness-require-narrow-catch reads a catch's opener this way, and
// nexus/performance-no-independent-await-in-loop reads a call that writes only for a bug this way.
//
// Where the modules sit is the program's `paths`, a compiler option, so a rule asking declares ReadsCompilerOptions.
type bugFunctions struct {
	typeChecker *checker.Checker
	// modulePaths is where the program's `paths` map the bug functions' modules, each without an extension, and
	// empty when they don't map them.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
}

// newBugFunctions reads where a rule's program maps the bug functions' modules. A nil program, one that could not be
// built, maps none, so no call is known as a bug function.
func newBugFunctions(typeChecker *checker.Checker, program rule.Program) bugFunctions {
	functions := bugFunctions{typeChecker: typeChecker}
	if program == nil {
		return functions
	}
	functions.modulePaths = narrowCatchModulePaths(program)
	functions.caseSensitive = program.UseCaseSensitiveFileNames()
	return functions
}

// declares says whether a symbol, through any import alias, is the function of a name the modules declare: the bug
// check, the report of a bug, or its record.
func (functions bugFunctions) declares(symbol *ast.Symbol, name string) bool {
	if symbol == nil || functions.typeChecker == nil {
		return false
	}
	resolved := symbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		resolved = checker.SkipAlias(symbol, functions.typeChecker)
	}
	if resolved == nil || resolved.Name() != name || len(resolved.Declarations()) == 0 {
		return false
	}
	for _, declaration := range resolved.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !functions.isModuleFile(file.FileName().AsString()) {
			return false
		}
	}
	return true
}

// isModuleFile says whether a file is one the modules' names map to: a mapped path with a source extension, or the
// index file of a mapped directory.
func (functions bugFunctions) isModuleFile(fileName string) bool {
	return mapped_module.IsFile(functions.modulePaths, functions.caseSensitive, fileName)
}
