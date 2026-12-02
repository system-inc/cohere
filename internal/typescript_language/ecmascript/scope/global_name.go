package scope

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// IsGlobalName reports whether name, an identifier in the rule's own file, names a global such as
// `String` or `Function` rather than a declaration this file makes where name is written. It reads the
// name the way ESLint's scope analysis reads one file, which typescript-eslint's rules ask through
// `findVariable` or `isReferenceToGlobalFunction`, treating a variable with no definition, lib's, as the
// global (#tp98te9, #14vdrdn). The Context must hold the checker.
//
// The checker resolves the name, which knows scope: a parameter, a block's `const`, an import, a type
// parameter, `infer` included, all shadow where they reach and nowhere else. Its declarations in other
// files are not this file's, since the analysis upstream runs never sees another file, so another
// file's global merge leaves the name global here.
//
// A `declare global` block's declaration is this file's, and still no shadow outside the block: it adds
// to the global rather than replacing it, so `declare global { var String: ... }` then a `String(value)`
// beside it calls the global, and upstream reports it. Inside the block upstream's scope holds the
// declaration, and so does this.
//
// A script is the one place the checker answers lib where upstream answers the file. Its top level is
// the global scope, so a `function String` or `const String` there duplicates lib's `String` (TS2300,
// TS2451), the checker refuses to merge the two, and the name resolves to lib's, while upstream's global
// scope holds the file's declaration. The binder keeps a script's top-level declarations in the file's
// own locals, which the refused merge leaves alone, so a name there is the file's.
//
// A declaration shadows only in its own meaning, and this is where cohere and upstream part on purpose.
// A type declares no value, so `type String = ...` or `interface String {}` beside `String({})` leaves
// the call the runtime global, and its `[object Object]` a real bug; upstream's `findVariable` counts
// any definition and stays silent, in a module and in a script alike. A name in a value position, a
// call or an expression, counts only a declaration with value meaning, and one in a type position, a
// type reference or a heritage clause, only one with type meaning. An import counts in both, since what
// it binds is another file's to say. Without this the answer turned on the source type: a script's
// `interface String {}` merges with lib's rather than duplicating it, so it sat in the file's locals and
// among the merged symbol's declarations alike, and silenced the call a module's reported.
func IsGlobalName(ruleContext rule.Context, name *ast.Node) bool {
	meaning := ast.SymbolFlagsValue
	if ast.IsPartOfTypeNode(name) {
		meaning = ast.SymbolFlagsType
	}
	meaning |= ast.SymbolFlagsAlias

	// Locals, not ast.GetLocals, which creates a missing table: a write to a node another worker's
	// checker may be resolving names through.
	if !ast.IsExternalModule(ruleContext.SourceFile) {
		local := ruleContext.SourceFile.AsNode().Locals().Get(name.Text())
		if local != nil && local.Flags()&meaning != 0 {
			return false
		}
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		// The declaration's own symbol, which carries its own meaning where a merged one carries all of
		// its declarations'
		if own := declaration.Symbol(); own == nil || own.Flags()&meaning == 0 {
			continue
		}
		augmentation := enclosingGlobalAugmentation(declaration)
		if augmentation == nil || ast.IsNodeDescendantOf(name, augmentation) {
			return false
		}
	}
	return true
}

// enclosingGlobalAugmentation finds the `declare global` block a declaration sits in, or nil for one
// outside every such block.
func enclosingGlobalAugmentation(declaration *ast.Node) *ast.Node {
	for ancestor := declaration.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindModuleDeclaration && ast.IsGlobalScopeAugmentation(ancestor) {
			return ancestor
		}
	}
	return nil
}
