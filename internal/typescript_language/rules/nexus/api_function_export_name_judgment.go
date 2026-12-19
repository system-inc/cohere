package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// apiFunctionExportNameJudgment is one file's state: Nexus's ApiFunction class, read of the program on the first
// construction the rule judges, since most files have none.
type apiFunctionExportNameJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, handed in by name so the rule declares what this reads of it: its `paths`, a compiler
	// option, and the file the module's name maps to.
	program rule.Program
	// programRead is whether the program was read yet.
	programRead bool
	// base is the class the module exports as ApiFunction, nil when the program's Nexus exports none.
	base *ast.Symbol
}

// readProgram reads Nexus's ApiFunction class once for the file.
func (judgment *apiFunctionExportNameJudgment) readProgram() {
	if judgment.programRead {
		return
	}
	judgment.programRead = true
	judgment.base = mapped_module.Export(judgment.program, judgment.ruleContext.TypeChecker, apiFunctionModule,
		apiFunctionClassName, ast.SymbolFlagsClass)
}

// checkVariables judges each const an exported top-level statement declares by a plain name.
func (judgment *apiFunctionExportNameJudgment) checkVariables(node *ast.Node) {
	if node.Parent == nil || node.Parent.Kind != ast.KindSourceFile || !module.IsExported(node) {
		return
	}
	declarationList := node.AsVariableStatement().DeclarationList
	if declarationList == nil || declarationList.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsConst {
		return
	}
	for _, declarationNode := range declarationList.AsVariableDeclarationList().Declarations.Nodes {
		declaration := declarationNode.AsVariableDeclaration()
		name := declaration.Name()
		if name == nil || name.Kind != ast.KindIdentifier || declaration.Initializer == nil ||
			declaration.Initializer.Kind != ast.KindNewExpression {
			continue
		}
		judgment.judgeConstruction(name, declaration.Initializer.AsNewExpression())
	}
}

// judgeConstruction reports a const holding `new C({ identifier: '...' })` whose name isn't the identifier followed
// by C's own name, where C is ApiFunction or extends it.
func (judgment *apiFunctionExportNameJudgment) judgeConstruction(name *ast.Node, construction *ast.NewExpression) {
	identifier, readable := apiFunctionIdentifierOf(construction)
	if !readable {
		return
	}
	judgment.readProgram()
	if judgment.base == nil {
		return
	}
	class := judgment.classOf(construction.Expression)
	if class == nil || class.Name() == nil || !judgment.extendsBase(class) {
		return
	}
	expected := identifier + class.Name().Text()
	if name.Text() == expected {
		return
	}
	judgment.ruleContext.ReportNode(name, rule.Message{
		Id: apiFunctionExportNameId,
		Description: apiFunctionExportNameText.Render(map[string]string{
			"name":       name.Text(),
			"expected":   expected,
			"identifier": identifier,
			"class":      class.Name().Text(),
		}),
	})
}

// apiFunctionIdentifierOf is the string literal a construction's first argument holds under `identifier`, and
// whether there is one to read: the first argument is an object literal whose last `identifier` property holds a
// string literal, with no spread after it that may carry another.
func apiFunctionIdentifierOf(construction *ast.NewExpression) (string, bool) {
	if construction.Arguments == nil || len(construction.Arguments.Nodes) == 0 {
		return "", false
	}
	declaration := construction.Arguments.Nodes[0]
	if declaration.Kind != ast.KindObjectLiteralExpression {
		return "", false
	}
	identifier, readable := "", false
	for _, property := range declaration.AsObjectLiteralExpression().Properties.Nodes {
		switch property.Kind {
		case ast.KindSpreadAssignment:
			identifier, readable = "", false
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			propertyName, named := ast.TryGetTextOfPropertyName(property.Name())
			if !named || propertyName != apiFunctionIdentifierProperty {
				continue
			}
			identifier, readable = "", false
			if property.Kind != ast.KindPropertyAssignment {
				continue
			}
			value := property.AsPropertyAssignment().Initializer
			if value != nil &&
				(value.Kind == ast.KindStringLiteral || value.Kind == ast.KindNoSubstitutionTemplateLiteral) {
				identifier, readable = value.Text(), true
			}
		}
	}
	return identifier, readable
}

// classOf is the class declaration an expression names, resolved by symbol through any alias, or nil.
func (judgment *apiFunctionExportNameJudgment) classOf(expression *ast.Node) *ast.Node {
	symbol := judgment.symbolOf(expression)
	if symbol == nil {
		return nil
	}
	for _, declaration := range symbol.Declarations() {
		if declaration.Kind == ast.KindClassDeclaration {
			return declaration
		}
	}
	return nil
}

// symbolOf is the symbol an expression names, followed through any alias.
func (judgment *apiFunctionExportNameJudgment) symbolOf(expression *ast.Node) *ast.Symbol {
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.GetSymbolAtLocation(expression)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return symbol
}

// extendsBase says whether a class is Nexus's ApiFunction or reaches it through its `extends` chain, each step
// resolved by symbol, within apiFunctionBaseDepth steps.
func (judgment *apiFunctionExportNameJudgment) extendsBase(class *ast.Node) bool {
	current := class
	for depth := 0; current != nil && depth < apiFunctionBaseDepth; depth++ {
		if judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(current) == judgment.base {
			return true
		}
		base := ast.GetClassExtendsHeritageElement(current)
		if base == nil {
			return false
		}
		current = judgment.classOf(base.AsExpressionWithTypeArguments().Expression)
	}
	return false
}
