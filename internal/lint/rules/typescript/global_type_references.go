package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// globalTypeReferences answers upstream's `isReferenceToGlobalFunction` for a type reference's name: whether
// the name is the global type, or something this file declares under it. no-unsafe-function-type and
// no-wrapper-object-types ask it, so the two rules that ban a global type cannot drift apart on what a
// shadow is (#14vdrdn).
//
// Upstream reports a name only where its scope resolves it to no declaration, so anything this file
// declares under the name is a shadow: an interface, alias, class or enum, an import, and a type
// parameter, `infer` included. A walk collecting the first four by name across the file misses the last
// two, and adding them by name goes silent on another alias's global name, which upstream reports. So the
// checker resolves the reference, which knows scope. Lib's declarations, and another file's global merges,
// which upstream's single-file scope never sees, are not this file's.
//
// A `declare global` block's declaration is this file's too, and still no shadow outside the block: it adds
// to the global type rather than replacing it, so `declare global { interface Function { tag: string } }`
// then `let handler: Function` names the global, and upstream reports it. Inside the block upstream's scope
// holds the declaration and reports nothing, and so does this.
//
// A script is the one place the checker answers lib where upstream answers the file. Its top level is the
// global scope, so `type Function = () => void` there duplicates lib's `Function` (TS2300) and the checker
// resolves the name to lib's, while upstream's global scope holds the file's declaration;
// typescript-eslint's no-wrapper-object-types row 69f28152ebf6 is that shape. So a script's top-level type
// declarations are counted by name.
//
// Two shapes report here and not upstream, by the checker's reading and by choice: a same-scope value with
// an initializer, `let Function = 1; let handler: Function`, and a conditional's false branch reusing an
// `infer` name. In both the annotation names lib's type, since a value declares no type and an `infer`
// reaches only the true branch, and upstream misses it only because its lookup takes the first reference of
// the name the scope holds, the initializer's write and the true branch's.
type globalTypeReferences struct {
	ruleContext rule.Context

	// scriptDeclares is the type names a script declares at its top level, its global scope; empty for a
	// module
	scriptDeclares map[string]bool
}

// newGlobalTypeReferences reads the file's script globals once, for a rule whose Context holds the checker.
func newGlobalTypeReferences(ruleContext rule.Context) globalTypeReferences {
	references := globalTypeReferences{ruleContext: ruleContext, scriptDeclares: map[string]bool{}}
	if ast.IsExternalModule(ruleContext.SourceFile) {
		return references
	}
	for _, statement := range ruleContext.SourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration, ast.KindClassDeclaration,
			ast.KindEnumDeclaration:
			if declared := statement.Name(); declared != nil && declared.Kind == ast.KindIdentifier {
				references.scriptDeclares[declared.Text()] = true
			}
		}
	}
	return references
}

// isGlobal reports whether name, a type reference's identifier, names the global type rather than a
// declaration of this file's.
func (references globalTypeReferences) isGlobal(name *ast.Node) bool {
	if references.scriptDeclares[name.Text()] {
		return false
	}
	symbol := references.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	for _, declaration := range rule.DeclarationsIn(references.ruleContext.SourceFile, symbol) {
		augmentation := enclosingGlobalAugmentation(declaration)
		if augmentation == nil || ast.IsNodeDescendantOf(name, augmentation) {
			return false
		}
	}
	return true
}

// enclosingGlobalAugmentation finds the `declare global` block a declaration sits in, or nil for one outside
// every such block.
func enclosingGlobalAugmentation(declaration *ast.Node) *ast.Node {
	for ancestor := declaration.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindModuleDeclaration && ast.IsGlobalScopeAugmentation(ancestor) {
			return ancestor
		}
	}
	return nil
}
