package adamic

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// memberNameSets holds the names for one program.
var memberNameSets struct {
	sync.Mutex
	program rule.ProgramIdentity
	names   map[string]bool
}

/*
 * memberNamesOf is every name a function or a const of the program can be read out of a value by. Such a member is a
 * module's or a namespace's export, or a global script's own name on `globalThis`, and it keeps that name through
 * whatever type carries it: a const, a parameter, a spread or a mapped type. So a key that isn't here,
 * `const { title } = properties` where nothing exports a `title`, names no function, and its value's type needn't be
 * asked for (declarationsRead). It says nothing of the names that are here.
 *
 * The names come from the binder's tables alone, with no type asked for, and are made once a program. `default` is
 * always among them, since the checker gives a module written with `export =` one no table holds.
 */
func memberNamesOf(program rule.Program) map[string]bool {
	cache := &memberNameSets
	cache.Lock()
	defer cache.Unlock()
	if cache.names != nil && cache.program == program.Identity() {
		return cache.names
	}
	names := map[string]bool{ast.InternalSymbolNameDefault: true}
	const readable = ast.SymbolFlagsFunction | ast.SymbolFlagsVariable | ast.SymbolFlagsAlias
	var hold func(table ast.SymbolTable, areMembers bool)
	hold = func(table ast.SymbolTable, areMembers bool) {
		for name, symbol := range table.All() {
			if areMembers && symbol.Flags()&readable != 0 {
				names[name] = true
			}
			if symbol.Flags()&ast.SymbolFlagsModule != 0 {
				hold(symbol.Exports(), true)
			}
		}
	}
	for _, sourceFile := range program.SourceFiles() {
		if rule.IsSourceFileDefaultLibrary(program, sourceFile) {
			continue
		}
		if symbol := sourceFile.AsNode().Symbol(); symbol != nil {
			hold(symbol.Exports(), true)
		}
		// A module's own names are no members, though a namespace among them has some.
		hold(sourceFile.AsNode().Locals(), !ast.IsExternalOrCommonJSModule(sourceFile))
	}
	cache.program, cache.names = program.Identity(), names
	return names
}
