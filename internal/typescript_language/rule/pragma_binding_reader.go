package rule

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// IsReactPragmaBinding recognizes the existing React pragma import/initializer forms, without following aliases. It
// may read a declaration in another file: a shape holds every node of its file (program.SignatureEntry), so a rule
// keyed on shapes runs again when one changes, and nothing here reads a file's comments or raw text.
//
// The identifier must belong to home. Only a bool leaves here, and each symbol's answer is kept for the file.
func IsReactPragmaBinding(
	home *ast.SourceFile,
	typeChecker *checker.Checker,
	cache *FileCache,
	identifier *ast.Node,
) bool {
	if home == nil || identifier == nil || ast.GetSourceFileOfNode(identifier) != home {
		// Invariant: every caller hands an identifier from the file its rule is walking, which is the only
		// file the findings cache keys this answer on.
		panic("rule.IsReactPragmaBinding requires an identifier in the rule's own file")
	}
	if typeChecker == nil {
		return false
	}
	symbol := typeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil {
		return false
	}
	answers := Cached(
		cache,
		"rule.IsReactPragmaBinding.answers",
		func() map[*ast.Symbol]bool { return map[*ast.Symbol]bool{} },
	)
	if answer, found := answers[symbol]; found {
		return answer
	}
	for _, declaration := range symbol.Declarations() {
		if declaresReactPragma(declaration) {
			answers[symbol] = true
			return true
		}
	}
	answers[symbol] = false
	return false
}

// declaresReactPragma reports whether a declaration takes its binding from React: imported from it by name, or
// initialized from it.
func declaresReactPragma(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindImportSpecifier:
		named := node.Parent
		if named == nil || named.Kind != ast.KindNamedImports {
			return false
		}
		clause := named.Parent
		if clause == nil || clause.Kind != ast.KindImportClause {
			return false
		}
		declaration := clause.Parent
		if declaration == nil || declaration.Kind != ast.KindImportDeclaration {
			return false
		}
		module := declaration.AsImportDeclaration().ModuleSpecifier
		return module != nil && module.Kind == ast.KindStringLiteral && module.Text() == "react"
	case ast.KindBindingElement:
		pattern := node.Parent
		if pattern == nil || pattern.Kind != ast.KindObjectBindingPattern {
			return false
		}
		variable := pattern.Parent
		if variable == nil || variable.Kind != ast.KindVariableDeclaration {
			return false
		}
		return isReactInitializer(variable.AsVariableDeclaration().Initializer)
	case ast.KindVariableDeclaration:
		return isReactInitializer(node.AsVariableDeclaration().Initializer)
	}
	return false
}

// isReactInitializer reports whether an initializer is `React`, a property of it, or a `require("react")`.
func isReactInitializer(node *ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind {
	case ast.KindIdentifier:
		return node.Text() == "React"
	case ast.KindPropertyAccessExpression:
		object := node.AsPropertyAccessExpression().Expression
		if object == nil {
			return false
		}
		if object.Kind == ast.KindIdentifier && object.Text() == "React" {
			return true
		}
		return isReactRequire(object)
	case ast.KindCallExpression:
		return isReactRequire(node)
	}
	return false
}

// isReactRequire reports whether a node is `require("react")`.
func isReactRequire(node *ast.Node) bool {
	if node.Kind != ast.KindCallExpression {
		return false
	}
	call := node.AsCallExpression()
	callee := call.Expression
	if callee == nil || callee.Kind != ast.KindIdentifier || callee.Text() != "require" {
		return false
	}
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
		return false
	}
	first := call.Arguments.Nodes[0]
	return first.Kind == ast.KindStringLiteral && first.Text() == "react"
}
