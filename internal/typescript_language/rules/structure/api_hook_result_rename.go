package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// apiHookResultRenameFixes gives a variable the name it should have, an edit at its declaration and at every reference
// in the file, or none when it can't show that the program still means what it did.
//
// The edits land together or not at all (edit.Proposal), and they aren't merged into one, which would claim the source
// between them too. A component often reads several functions and uses them side by side, and of repairs whose spans
// cross only one would land in a pass, each of the rest waiting for a pass of its own.
//
// others are the file's results that don't have their names yet. Each of these holds the fix, and the finding stays:
//
//   - The file doesn't parse, so what refers to what is a guess.
//   - The variable has another declaration, a second `var` or a type of its name, which answers to the old name too.
//   - Another file can name it: it is exported, by itself, in a list or as the default, or it is at the top of a
//     script.
//   - The new name is taken, declared or read anywhere the variable can be named, or already means something there, so
//     one would capture the other or hide it. A member's name, `page.shelfApiRead`, takes nothing.
//   - Another result that can be named in the same place should get the same name.
//   - The variable is declared or named inside a namespace, a `declare module` or an enum, whose other parts may stand
//     in other files and give the new name a meaning there (isInDeclarationOfParts).
//   - The checker can't place an identifier of the old name, which the rename would then leave behind.
//   - The file renders it, `<Shelf />`, since a tag that opens with a small letter is an element of the page.
func apiHookResultRenameFixes(ruleContext rule.Context, result apiHookResult, others []apiHookResult) []rule.Fix {
	if len(ruleContext.SourceFile.Diagnostics()) != 0 || !scanner.IsValidIdentifier(result.expected) {
		return nil
	}
	declaration := result.name.Parent
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(result.name)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return nil
	}
	reach := whereVariableCanBeNamed(ruleContext.SourceFile, declaration)
	if ast.GetCombinedModifierFlags(declaration)&ast.ModifierFlagsExport != 0 ||
		reach.Kind == ast.KindSourceFile && !ast.IsExternalOrCommonJSModule(ruleContext.SourceFile) {
		return nil
	}
	if isNameTaken(ruleContext, declaration, reach, result.expected) {
		return nil
	}
	for _, other := range others {
		if other.name == result.name || other.expected != result.expected {
			continue
		}
		otherReach := whereVariableCanBeNamed(ruleContext.SourceFile, other.name.Parent)
		if holdsNode(reach, otherReach) || holdsNode(otherReach, reach) {
			return nil
		}
	}

	// The declaration's own name is one of these identifiers, so what is asked of each is asked of it.
	edits := []rule.Fix{}
	for _, identifier := range reference.IdentifiersInReachOf(ruleContext, result.name) {
		replacement, isReference, isSafe := renamedReference(ruleContext, identifier, symbol, result.expected)
		if !isSafe || isReference && isInDeclarationOfParts(identifier) {
			return nil
		}
		if isReference {
			edits = append(edits, ruleContext.ReplaceNode(identifier, replacement))
		}
	}
	return edits
}

// renamedReference is what an identifier of the variable's old name becomes, whether it is a reference to the variable
// at all, and whether the rename can go ahead in spite of it.
func renamedReference(
	ruleContext rule.Context,
	identifier *ast.Node,
	symbol *ast.Symbol,
	newName string,
) (replacement string, isReference bool, isSafe bool) {
	typeChecker, parent := ruleContext.TypeChecker, identifier.Parent
	switch {
	case isNameOfMember(identifier):
		return "", false, true
	case parent.Kind == ast.KindShorthandPropertyAssignment && parent.Name() == identifier:
		// The key is what whoever reads the object calls it, so it stays, in a literal and in an assignment pattern.
		if typeChecker.GetShorthandAssignmentValueSymbol(parent) != symbol {
			return "", false, true
		}
		return identifier.Text() + ": " + newName, true, true
	case parent.Kind == ast.KindExportSpecifier:
		return "", false, typeChecker.GetExportSpecifierLocalTargetSymbol(parent) != symbol
	}
	named := typeChecker.GetSymbolAtLocation(identifier)
	if named == nil || len(named.Declarations()) == 0 {
		// The checker places it nowhere, or on the symbol it keeps for what it can't place, which nothing declares.
		return "", false, false
	}
	if named != symbol {
		return "", false, true
	}
	return newName, true, parent.Kind != ast.KindExportAssignment && !isTagName(identifier)
}

// whereVariableCanBeNamed is the block, function, loop or file outside which nothing can name a variable. A `var`
// answers with its whole file.
func whereVariableCanBeNamed(sourceFile *ast.SourceFile, declaration *ast.Node) *ast.Node {
	if declaration.Parent.Flags&ast.NodeFlagsBlockScoped == 0 {
		return sourceFile.AsNode()
	}
	return ast.GetEnclosingBlockScopeContainer(declaration)
}

// isNameTaken says whether a name is declared or read within reach, a scope inside it included, or already means
// something where the declaration is, by an import, an outer scope or a global.
func isNameTaken(ruleContext rule.Context, declaration *ast.Node, reach *ast.Node, name string) bool {
	for _, identifier := range reference.IdentifiersNamed(ruleContext, name) {
		if holdsNode(reach, identifier) && !isNameOfMember(identifier) {
			return true
		}
	}
	return ruleContext.TypeChecker.ResolveName(name, declaration,
		ast.SymbolFlagsValue|ast.SymbolFlagsType|ast.SymbolFlagsNamespace|ast.SymbolFlagsAlias, false) != nil
}

// isInDeclarationOfParts says whether an identifier stands inside a declaration that other files can add to: a
// namespace, a `declare module`, a `declare global` or an enum, at any depth. What one part exports, every other part
// names bare. So the new name may mean something here that no part in this file declares, and the compiler reads it
// without a word.
func isInDeclarationOfParts(identifier *ast.Node) bool {
	return ast.FindAncestor(identifier.Parent, func(ancestor *ast.Node) bool {
		return ancestor.Kind == ast.KindModuleDeclaration || ancestor.Kind == ast.KindEnumDeclaration
	}) != nil
}

// isNameOfMember says whether an identifier only names a member or a label, which no scope holds: `page.shelfApiRead`,
// a key with its value written out, an attribute, the key a pattern renames, and a member of a class or an object type.
func isNameOfMember(identifier *ast.Node) bool {
	parent := identifier.Parent
	switch parent.Kind {
	case ast.KindPropertyAssignment, ast.KindJsxAttribute, ast.KindPropertySignature, ast.KindMethodSignature,
		ast.KindPropertyDeclaration, ast.KindMethodDeclaration:
		return parent.Name() == identifier
	case ast.KindBindingElement:
		return parent.PropertyName() == identifier
	}
	return isLabelOrMemberName(identifier)
}

// isTagName says whether an identifier is the whole name of a JSX tag.
func isTagName(identifier *ast.Node) bool {
	switch identifier.Parent.Kind {
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement, ast.KindJsxClosingElement:
		return identifier.Parent.TagName() == identifier
	}
	return false
}

// holdsNode says whether a node is another or is around it, in one file.
func holdsNode(outer *ast.Node, inner *ast.Node) bool {
	return outer.Pos() <= inner.Pos() && inner.End() <= outer.End()
}
