package imports

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
)

// Which imports esbuild keeps in a bundle: what wrangler bundles a Cloudflare Worker with. A rule that asks what a
// worker loads follows only the imports kept, since a dropped one loads nothing however its file is written.
//
// esbuild decides from its own parse and scopes, one file at a time, and runs no type checker, so this decides it the
// same way: from the importer's syntax tree and the binder's scopes, a value-position reference to a binding that no
// inner value declaration shadows. That is closer to what bundles than the checker's referenced-alias answer, and it
// needs no checker and no program, so a rule calling it reads nothing beyond its file but the one compiler option
// handed in.

// SpecifierLoads says whether a specifier among a file's imports loads its module when the file runs: a static import
// or re-export not written `type`, an `import x = require(...)` not written `type`, or a dynamic `import(...)` or
// `require(...)`. An import type and a JSDoc import name types alone.
func SpecifierLoads(specifier *ast.Node) bool {
	parent := specifier.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindImportDeclaration:
		clause := parent.AsImportDeclaration().ImportClause
		return clause == nil || !clause.IsTypeOnly()
	case ast.KindExportDeclaration:
		return !parent.AsExportDeclaration().IsTypeOnly
	case ast.KindExternalModuleReference:
		return parent.Parent != nil && parent.Parent.Kind == ast.KindImportEqualsDeclaration &&
			!parent.Parent.AsImportEqualsDeclaration().IsTypeOnly
	case ast.KindCallExpression:
		return true
	}
	return false
}

// EsbuildKeeps says whether esbuild keeps an import of file in a bundle, by its rule for a TypeScript file
// (js_parser.go's scan of imports and exports, and config.TSConfig.UnusedImportFlags). A specifier that loads nothing
// by its form (SpecifierLoads) is never kept. Past that, a static import declaration that has bindings is kept only
// when one of them is used as a value (ValueUsedImports), so `import {} from` and `import { type A } from` are
// dropped; one with none, `import './setup'`, is always kept; and under the tsconfig's verbatimModuleSyntax every
// import not written `import type` is kept. Every other specifier, a re-export, an `import x = require(...)`, a
// dynamic `import()` or `require()`, is kept as its form says: esbuild keeps an `export { x } from` whatever x is,
// since one file alone can't say whether x is a type, and never drops an import-equals that calls `require`.
//
// esbuild keeps an unused import too under `preserveValueImports`, or under `importsNotUsedAsValues` set to
// `preserve` or `error`. tsgo's compiler options carry neither, and the tsconfig's raw text is not read for them, so
// in a project that sets one such an import reads as dropped: a gap that can leave a finding unsaid, never one that
// reports wrongly. A file the binder has not bound has no scopes to read, so every import of it that loads by its
// form is kept.
//
// verbatimModuleSyntax is the tsconfig's option of that name, which the caller reads off its program.
// valueUsesOfFile answers the names file uses as values, so a caller asking of each import walks the file once.
func EsbuildKeeps(
	file *ast.SourceFile,
	specifier *ast.Node,
	verbatimModuleSyntax bool,
	valueUsesOfFile func() map[string]bool,
) bool {
	if !SpecifierLoads(specifier) {
		return false
	}
	declaration := specifier.Parent
	if declaration == nil || declaration.Kind != ast.KindImportDeclaration {
		return true
	}
	if declaration.AsImportDeclaration().ImportClause == nil || verbatimModuleSyntax || !file.IsBound() {
		return true
	}
	valueUses := valueUsesOfFile()
	bindings := BindingsOf(declaration)
	names := []*ast.Node{bindings.Default}
	if bindings.Namespace != nil {
		names = append(names, bindings.Namespace.Name())
	}
	// A named import written `type` binds nothing esbuild keeps: it drops the specifier as it parses.
	for _, named := range bindings.Named {
		if !named.AsImportSpecifier().IsTypeOnly {
			names = append(names, named.Name())
		}
	}
	for _, name := range names {
		if name != nil && valueUses[name.Text()] {
			return true
		}
	}
	return false
}

// ValueUsedImports are the names file imports that some reference uses as a value: an identifier naming an import of
// the file's scope, in a value position (readsAsValue), that no value declaration of an enclosing scope shadows. Like
// esbuild's count, a use inside code that never runs counts.
func ValueUsedImports(file *ast.SourceFile) map[string]bool {
	fileScope := file.AsNode().Locals()
	used := map[string]bool{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier {
			symbol := fileScope.Get(node.Text())
			if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 && !used[node.Text()] &&
				readsAsValue(node) && !shadowed(node) {
				used[node.Text()] = true
			}
			return false
		}
		node.ForEachChild(visit)
		return false
	}
	file.AsNode().ForEachChild(visit)
	return used
}

// readsAsValue says whether an identifier is a use esbuild counts, which is every one its parse keeps as an
// expression, since it skips type syntax whole. A value reference (reference.IsValueReference) outside every position
// that names types alone (ast.IsValidTypeOnlyAliasUseSite: an annotation, a generic argument, a `typeof x` type query,
// `x.Member` in a type, `implements`, a `declare`) counts, and so do a shorthand property `{ x }`, a decorator, a JSX
// tag that names a component and `ns.member` read in an expression. So do three names TypeScript lets a type-only
// binding stand in: a local `export { x }`, whose name esbuild resolves and counts a use (its SExportClause visit),
// since one file alone can't say x is a type; `export default x` and `export = x`, whose value esbuild visits as an
// expression; and the root of `import y = x.z`, whose use esbuild keeps counted even when it drops the declaration.
func readsAsValue(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindExportSpecifier:
		specifier := parent.AsExportSpecifier()
		declaration := ast.FindAncestorKind(parent, ast.KindExportDeclaration)
		return declaration != nil && declaration.AsExportDeclaration().ModuleSpecifier == nil &&
			!declaration.AsExportDeclaration().IsTypeOnly && !specifier.IsTypeOnly &&
			(specifier.PropertyName == nil || specifier.PropertyName == node)
	case ast.KindExportAssignment:
		return parent.Expression() == node
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement, ast.KindJsxClosingElement:
		return reference.IsValueReference(node)
	}
	entity := node
	for entity.Parent != nil && ast.IsQualifiedName(entity.Parent) && entity.Parent.AsQualifiedName().Left == entity {
		entity = entity.Parent
	}
	if importEquals := entity.Parent; importEquals != nil && ast.IsImportEqualsDeclaration(importEquals) &&
		importEquals.AsImportEqualsDeclaration().ModuleReference == entity {
		return !importEquals.AsImportEqualsDeclaration().IsTypeOnly
	}
	return reference.IsValueReference(node) && !ast.IsValidTypeOnlyAliasUseSite(node)
}

// shadowed says whether a value declaration of a scope between an identifier and its file binds its name, by the
// binder's tables: a local, a parameter, a function or a class of that name is what the identifier reads, not the
// file's import. A declaration that names a type alone, an interface or a type parameter, shadows no value.
func shadowed(node *ast.Node) bool {
	for scope := node.Parent; scope != nil && scope.Kind != ast.KindSourceFile; scope = scope.Parent {
		if symbol := scope.Locals().Get(node.Text()); symbol != nil && symbol.Flags()&ast.SymbolFlagsValue != 0 {
			return true
		}
	}
	return false
}
