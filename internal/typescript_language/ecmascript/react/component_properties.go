package react

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// What a component takes as its properties, as structure/react-component-require-properties-type-suffix reads it, on
// the shelf so any rule that asks what a component's properties type is asks the very same question, and no two
// readings drift apart.

// IsComponentFileName says whether a file can hold a component: a `.tsx` or `.jsx` extension, read after folding
// backslashes to forward slashes, since JSX is what makes a component file.
func IsComponentFileName(fileName string) bool {
	normalizedPath := strings.ReplaceAll(fileName, `\`, "/")
	return strings.HasSuffix(normalizedPath, ".tsx") || strings.HasSuffix(normalizedPath, ".jsx")
}

// ComponentPropertiesParameter is the parameter a component takes its properties in, when declaration declares a
// component, and nil otherwise. A component is a function declaration, or a variable initialized with an arrow function
// or a function expression, named as one (IsLikelyComponentName), with exactly one parameter, and that parameter is
// its properties. The file's extension is not read: a caller asks IsComponentFileName first, as the React rule does.
func ComponentPropertiesParameter(declaration *ast.Node) *ast.Node {
	if declaration == nil {
		return nil
	}
	var name *ast.Node
	var parameters *ast.NodeList
	switch declaration.Kind {
	case ast.KindFunctionDeclaration:
		name = declaration.Name()
		parameters = declaration.AsFunctionDeclaration().Parameters
	case ast.KindVariableDeclaration:
		name = declaration.Name()
		initializer := declaration.AsVariableDeclaration().Initializer
		if initializer == nil {
			return nil
		}
		initializer = ast.SkipParentheses(initializer)
		switch initializer.Kind {
		case ast.KindArrowFunction:
			parameters = initializer.AsArrowFunction().Parameters
		case ast.KindFunctionExpression:
			parameters = initializer.AsFunctionExpression().Parameters
		}
	}
	if name == nil || name.Kind != ast.KindIdentifier || !IsLikelyComponentName(name.Text()) ||
		parameters == nil || len(parameters.Nodes) != 1 {
		return nil
	}
	return parameters.Nodes[0]
}

// IsComponentPropertiesParameter says whether parameter is the one a component takes its properties in
// (ComponentPropertiesParameter): the parameter of a function declaration, or of an arrow function or a function
// expression a variable is initialized with, through any parentheses around it.
func IsComponentPropertiesParameter(parameter *ast.Node) bool {
	if parameter == nil || parameter.Kind != ast.KindParameter || parameter.Parent == nil {
		return false
	}
	function := parameter.Parent
	switch function.Kind {
	case ast.KindFunctionDeclaration:
		return ComponentPropertiesParameter(function) == parameter
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		holder := function.Parent
		for holder != nil && holder.Kind == ast.KindParenthesizedExpression {
			holder = holder.Parent
		}
		return holder != nil && holder.Kind == ast.KindVariableDeclaration &&
			ComponentPropertiesParameter(holder) == parameter
	}
	return false
}

// ForEachComponentPropertiesParameter calls visit with the parameter each component in sourceFile takes its properties
// in (ComponentPropertiesParameter), wherever the component is declared, inside a function among them. The file's
// extension is not read: a caller asks IsComponentFileName first, as the React rule does.
func ForEachComponentPropertiesParameter(sourceFile *ast.SourceFile, visit func(parameter *ast.Node)) {
	var walk func(*ast.Node)
	walk = func(node *ast.Node) {
		if node == nil {
			return
		}
		if parameter := ComponentPropertiesParameter(node); parameter != nil {
			visit(parameter)
		}
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child)
			return false
		})
	}
	walk(sourceFile.AsNode())
}

// ForEachComponentPropertiesType calls visit with the name and the annotation of each type a component in the rule's
// file takes as its properties (ForEachComponentPropertiesParameter). Its properties type is the parameter's
// annotation, where it is a reference to a type named by a plain identifier, which the program declares itself
// (IsUnownedPropertiesType).
func ForEachComponentPropertiesType(ruleContext rule.Context, visit func(typeName string, typeNode *ast.Node)) {
	ForEachComponentPropertiesParameter(ruleContext.SourceFile, func(parameter *ast.Node) {
		typeNode := parameter.AsParameterDeclaration().Type
		if typeName := plainTypeReferenceName(typeNode); typeName != "" &&
			!IsUnownedPropertiesType(ruleContext, typeNode) {
			visit(typeName, typeNode)
		}
	})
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
	return rule.IsDeclaredByADependency(ruleContext.Program, symbol)
}
