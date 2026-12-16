package react

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// What a component takes as its properties, as structure/react-component-require-properties-type-suffix reads it, on
// the shelf so a rule that defers to that rule asks the very same question. nexus/consistency-require-schema-name
// leaves a schema's value type alone where it is a component's properties type, since the React rule owns that name
// (#4b337jk), and the two would disagree on a name the moment either kept a copy of the reading.

// IsComponentFileName says whether a file can hold a component: a `.tsx` or `.jsx` extension, read after folding
// backslashes to forward slashes, since JSX is what makes a component file.
func IsComponentFileName(fileName string) bool {
	normalizedPath := strings.ReplaceAll(fileName, `\`, "/")
	return strings.HasSuffix(normalizedPath, ".tsx") || strings.HasSuffix(normalizedPath, ".jsx")
}

// ForEachComponentPropertiesType calls visit with the name and the annotation of each type a component in the rule's
// file takes as its properties, wherever the component is declared, inside a function among them. A component is a
// function declaration, or a variable initialized with an arrow function or a function expression, named as one
// (IsLikelyComponentName), with exactly one parameter. Its properties type is that parameter's annotation where it is
// a reference to a type named by a plain identifier, which the program declares itself (IsUnownedPropertiesType).
// The file's extension is not read: a caller asks IsComponentFileName first, as the React rule does.
func ForEachComponentPropertiesType(ruleContext rule.Context, visit func(typeName string, typeNode *ast.Node)) {
	var walk func(*ast.Node)
	walk = func(node *ast.Node) {
		if node == nil {
			return
		}
		var name *ast.Node
		var parameters *ast.NodeList
		switch node.Kind {
		case ast.KindFunctionDeclaration:
			declaration := node.AsFunctionDeclaration()
			name = declaration.Name()
			parameters = declaration.Parameters
		case ast.KindVariableDeclaration:
			declaration := node.AsVariableDeclaration()
			name = declaration.Name()
			if declaration.Initializer == nil {
				break
			}
			initializer := ast.SkipParentheses(declaration.Initializer)
			switch initializer.Kind {
			case ast.KindArrowFunction:
				parameters = initializer.AsArrowFunction().Parameters
			case ast.KindFunctionExpression:
				parameters = initializer.AsFunctionExpression().Parameters
			}
		}
		if name != nil && name.Kind == ast.KindIdentifier && IsLikelyComponentName(name.Text()) &&
			parameters != nil && len(parameters.Nodes) == 1 {
			typeNode := parameters.Nodes[0].AsParameterDeclaration().Type
			if typeName := plainTypeReferenceName(typeNode); typeName != "" &&
				!IsUnownedPropertiesType(ruleContext, typeNode) {
				visit(typeName, typeNode)
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child)
			return false
		})
	}
	walk(ruleContext.SourceFile.AsNode())
}

// plainTypeReferenceName is the name of a type reference written as a plain identifier, and empty for anything else:
// a qualified name, a shape spelled out, or no annotation.
func plainTypeReferenceName(typeNode *ast.Node) string {
	if typeNode == nil || typeNode.Kind != ast.KindTypeReference {
		return ""
	}
	name := typeNode.AsTypeReferenceNode().TypeName
	if name == nil || name.Kind != ast.KindIdentifier {
		return ""
	}
	return name.Text()
}

// IsUnownedPropertiesType says whether a properties type is no type the program owns: a dependency's, or a name with
// no resolved declaration, since missing Next typegen output is a compiler error rather than a type of ours. With
// no checker, ownership can't be read, so every type is unowned.
func IsUnownedPropertiesType(ruleContext rule.Context, typeNode *ast.Node) bool {
	if ruleContext.TypeChecker == nil || typeNode == nil || typeNode.Kind != ast.KindTypeReference {
		return true
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(typeNode.AsTypeReferenceNode().TypeName)
	if !rule.IsResolvedSymbol(ruleContext.TypeChecker, symbol) {
		return true
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, ruleContext.TypeChecker)
	}
	return rule.IsDeclaredByADependency(symbol)
}
