package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// noLoadTimeWorkStylesheetExtensions are the extensions of a stylesheet a bare import may load, which a bundler takes
// as the page's styles rather than code that runs.
var noLoadTimeWorkStylesheetExtensions = []string{".css", ".scss", ".sass", ".less"}

// noLoadTimeWorkJudgment is one file's judgment of its top-level statements: which of them do work while the module
// loads.
type noLoadTimeWorkJudgment struct {
	ruleContext rule.Context
}

// report reports node under a message id, with the values its text names.
func (judgment noLoadTimeWorkJudgment) report(node *ast.Node, id string, values map[string]string) {
	judgment.ruleContext.ReportNode(node, rule.Message{
		Id:          id,
		Description: noLoadTimeWorkTexts[id].Render(values),
	})
}

// judgeStatements judges each statement at a module's top level, or in a namespace's body, which runs when the
// module does.
func (judgment noLoadTimeWorkJudgment) judgeStatements(statements []*ast.Node) {
	for _, statement := range statements {
		judgment.judgeStatement(statement)
	}
}

// judgeStatement judges one top-level statement: a declaration by what it evaluates as the module loads, any other
// statement by its shape.
func (judgment noLoadTimeWorkJudgment) judgeStatement(statement *ast.Node) {
	// An ambient declaration emits nothing, so it runs nothing.
	if ast.HasSyntacticModifier(statement, ast.ModifierFlagsAmbient) {
		return
	}
	switch statement.Kind {
	case ast.KindFunctionDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration,
		ast.KindExportDeclaration, ast.KindImportEqualsDeclaration, ast.KindEmptyStatement,
		ast.KindMissingDeclaration, ast.KindNotEmittedStatement:
		return
	case ast.KindImportDeclaration:
		judgment.judgeImport(statement)
	case ast.KindVariableStatement:
		judgment.judgeVariables(statement.AsVariableStatement().DeclarationList)
	case ast.KindClassDeclaration:
		judgment.judgeClass(statement)
	case ast.KindEnumDeclaration:
		for _, member := range statement.Members() {
			judgment.judgeLoading(member.Initializer())
		}
	case ast.KindModuleDeclaration:
		judgment.judgeNamespace(statement)
	case ast.KindExportAssignment:
		judgment.judgeLoading(statement.AsExportAssignment().Expression)
	case ast.KindExpressionStatement:
		judgment.judgeExpressionStatement(statement)
	case ast.KindForStatement, ast.KindForInStatement, ast.KindForOfStatement, ast.KindWhileStatement,
		ast.KindDoStatement:
		judgment.report(statement, noLoadTimeWorkLoop, nil)
	case ast.KindIfStatement:
		if !noLoadTimeWorkIsMainGuard(statement) {
			judgment.report(statement, noLoadTimeWorkBranch, nil)
		}
	case ast.KindSwitchStatement:
		judgment.report(statement, noLoadTimeWorkBranch, nil)
	case ast.KindTryStatement:
		judgment.report(statement, noLoadTimeWorkTry, nil)
	default:
		// A bare block, a labeled statement, a throw, a debugger, a with: each runs when the module loads.
		judgment.report(statement, noLoadTimeWorkStatement, nil)
	}
}

// noLoadTimeWorkIsMainGuard says whether statement is `if (import.meta.main) { ... }` with no `else`: node runs its
// block only when the module is the process's entry, so a module imported for its declarations does nothing there.
// Its block is not judged. A condition that also reads anything else, or an `else`, runs work on an import too.
func noLoadTimeWorkIsMainGuard(statement *ast.Node) bool {
	ifStatement := statement.AsIfStatement()
	if ifStatement.ElseStatement != nil {
		return false
	}
	condition := ast.SkipParentheses(ifStatement.Expression)
	if condition.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	access := condition.AsPropertyAccessExpression()
	return ast.IsImportMeta(access.Expression) && access.Name().Text() == "main"
}

// judgeImport refuses a bare import of code, which is written only for what the other module runs as it loads. A
// stylesheet's is the page's styles, and an import naming bindings is a declaration.
func (judgment noLoadTimeWorkJudgment) judgeImport(statement *ast.Node) {
	declaration := statement.AsImportDeclaration()
	if !noLoadTimeWorkIsBareImport(statement) || !ast.IsStringLiteralLike(declaration.ModuleSpecifier) {
		return
	}
	specifier := declaration.ModuleSpecifier.Text()
	if noLoadTimeWorkIsStylesheet(specifier) {
		return
	}
	judgment.report(statement, noLoadTimeWorkSideEffectImport, map[string]string{"specifier": specifier})
}

// noLoadTimeWorkIsStylesheet says whether a bare import's specifier names a stylesheet, by its extension.
func noLoadTimeWorkIsStylesheet(specifier string) bool {
	return slices.ContainsFunc(noLoadTimeWorkStylesheetExtensions, func(extension string) bool {
		return strings.HasSuffix(specifier, extension)
	})
}

// judgeVariables judges a variable statement's declarations: each name's destructuring defaults and each initializer,
// which run as the module loads, and an `await using`, which awaits at the top level.
func (judgment noLoadTimeWorkJudgment) judgeVariables(declarationList *ast.Node) {
	if declarationList.Flags&ast.NodeFlagsBlockScoped == ast.NodeFlagsAwaitUsing {
		judgment.report(declarationList, noLoadTimeWorkAwait, nil)
	}
	judgment.judgeLoading(declarationList)
}

// judgeNamespace judges a namespace's body as top-level statements, since its body runs when the module loads.
func (judgment noLoadTimeWorkJudgment) judgeNamespace(statement *ast.Node) {
	body := statement.Body()
	for body != nil && body.Kind == ast.KindModuleDeclaration {
		body = body.Body()
	}
	if body == nil || body.Kind != ast.KindModuleBlock {
		return
	}
	judgment.judgeStatements(body.Statements())
}

// judgeExpressionStatement refuses an expression statement, naming a write and an `await` by their own shapes. A
// directive, `'use client'` or `'use strict'`, is the module's declaration of how it is read.
func (judgment noLoadTimeWorkJudgment) judgeExpressionStatement(statement *ast.Node) {
	if ast.IsPrologueDirective(statement) {
		return
	}
	expression := ast.SkipParentheses(statement.Expression())
	switch {
	case noLoadTimeWorkWrites(expression):
		judgment.report(statement, noLoadTimeWorkWrite, nil)
	case expression.Kind == ast.KindAwaitExpression:
		judgment.report(statement, noLoadTimeWorkAwait, nil)
	default:
		judgment.report(statement, noLoadTimeWorkExpression, nil)
	}
}

// noLoadTimeWorkWrites says whether an expression writes: an assignment, a compound assignment such as `+=` or
// `??=`, a destructuring assignment, `++`, `--` or `delete`.
func noLoadTimeWorkWrites(expression *ast.Node) bool {
	switch expression.Kind {
	case ast.KindBinaryExpression:
		return ast.IsAssignmentOperator(expression.AsBinaryExpression().OperatorToken.Kind)
	case ast.KindPrefixUnaryExpression:
		operator := expression.AsPrefixUnaryExpression().Operator
		return operator == ast.KindPlusPlusToken || operator == ast.KindMinusMinusToken
	case ast.KindPostfixUnaryExpression:
		operator := expression.AsPostfixUnaryExpression().Operator
		return operator == ast.KindPlusPlusToken || operator == ast.KindMinusMinusToken
	case ast.KindDeleteExpression:
		return true
	}
	return false
}

// judgeClass judges what a class runs when it is defined: its decorators, the expression it extends, each static
// block, each static field's initializer and each computed member name. A member's body and an instance field's
// initializer run later, when they are called or the class is constructed.
func (judgment noLoadTimeWorkJudgment) judgeClass(class *ast.Node) {
	if ast.HasSyntacticModifier(class, ast.ModifierFlagsAmbient) {
		return
	}
	for _, decorator := range class.Decorators() {
		judgment.judgeLoading(decorator)
	}
	if extended := ast.GetClassExtendsHeritageElement(class); extended != nil {
		judgment.judgeLoading(extended.AsExpressionWithTypeArguments().Expression)
	}
	for _, member := range class.Members() {
		if member.Kind == ast.KindClassStaticBlockDeclaration {
			if !judgment.onlyBindsFunctions(member) {
				judgment.report(member, noLoadTimeWorkStaticBlock, nil)
			}
			continue
		}
		for _, decorator := range member.Decorators() {
			judgment.judgeLoading(decorator)
		}
		judgment.judgeComputedName(member.Name())
		if member.Kind == ast.KindPropertyDeclaration && ast.HasStaticModifier(member) {
			judgment.judgeLoading(member.Initializer())
		}
	}
}

// onlyBindsFunctions says whether a class's static block only binds functions: it holds at least one statement, and
// each is `name = function (...) {...}` or `name = (...) => ...`, parentheses allowed, where name resolves by symbol
// to a module-scope `let` declared with no initializer in this file, a binding the file writes nowhere but here.
// Running such a block calls nothing and makes nothing but the functions, so it is a declaration in all but syntax,
// and a static block is the one place a module can reach a private constructor to hand its maker out (#kxbck69).
func (judgment noLoadTimeWorkJudgment) onlyBindsFunctions(block *ast.Node) bool {
	statements := block.AsClassStaticBlockDeclaration().Body.Statements()
	if len(statements) == 0 || judgment.ruleContext.TypeChecker == nil {
		return false
	}
	var bound []*ast.Symbol
	for _, statement := range statements {
		if statement.Kind != ast.KindExpressionStatement {
			return false
		}
		expression := ast.SkipParentheses(statement.Expression())
		if expression.Kind != ast.KindBinaryExpression ||
			expression.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsToken {
			return false
		}
		value := ast.SkipParentheses(expression.AsBinaryExpression().Right)
		if value.Kind != ast.KindFunctionExpression && value.Kind != ast.KindArrowFunction {
			return false
		}
		// A target that is no plain name, a property or an assertion, resolves to no `let` of this file's top level.
		symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(
			ast.SkipParentheses(expression.AsBinaryExpression().Left))
		if !judgment.isUnsetModuleLet(symbol) {
			return false
		}
		bound = append(bound, symbol)
	}
	writes := judgment.writesTo(bound)
	return !slices.ContainsFunc(bound, func(symbol *ast.Symbol) bool {
		return writes[symbol] != 1
	})
}

// isUnsetModuleLet says whether symbol is one binding of a `let` statement at this file's top level, by a plain name,
// with no initializer and no `declare`. A `let` can't be declared twice, so its one value declaration is the whole of
// it.
func (judgment noLoadTimeWorkJudgment) isUnsetModuleLet(symbol *ast.Symbol) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration.Kind != ast.KindVariableDeclaration || declaration.Initializer() != nil ||
		declaration.Name().Kind != ast.KindIdentifier {
		return false
	}
	declarationList := declaration.Parent
	if declarationList == nil || declarationList.Kind != ast.KindVariableDeclarationList ||
		declarationList.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsLet {
		return false
	}
	statement := declarationList.Parent
	return statement != nil && statement.Kind == ast.KindVariableStatement &&
		statement.Parent == judgment.ruleContext.SourceFile.AsNode() &&
		!ast.HasSyntacticModifier(statement, ast.ModifierFlagsAmbient)
}

// writesTo counts, for each of symbols, the places this file writes it: an assignment or compound assignment to it,
// a destructuring that assigns it, `++`, `--`, or a `for...in` or `for...of` that assigns it, inside a type
// assertion or a non-null assertion as much as a bare name.
func (judgment noLoadTimeWorkJudgment) writesTo(symbols []*ast.Symbol) map[*ast.Symbol]int {
	names := map[string]bool{}
	for _, symbol := range symbols {
		names[symbol.Name()] = true
	}
	writes := map[*ast.Symbol]int{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && names[node.Text()] && noLoadTimeWorkIsWritten(node) {
			symbol := judgment.symbolWritten(node)
			if slices.Contains(symbols, symbol) {
				writes[symbol]++
			}
		}
		node.ForEachChild(visit)
		return false
	}
	judgment.ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return writes
}

// symbolWritten is the binding a written name writes. A shorthand property, `({ name } = made)`, writes the variable
// its name resolves to, where the checker's symbol at the name is the property's.
func (judgment noLoadTimeWorkJudgment) symbolWritten(name *ast.Node) *ast.Symbol {
	if name.Parent.Kind == ast.KindShorthandPropertyAssignment && name.Parent.Name() == name {
		return judgment.ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(name.Parent)
	}
	return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(name)
}

// noLoadTimeWorkAssertionKinds are the expressions a written name may stand inside and still be the write's target:
// parentheses and the type and non-null assertions, `(name as Maker) = make` and `name! = make`.
var noLoadTimeWorkAssertionKinds = []ast.Kind{
	ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression,
	ast.KindTypeAssertionExpression, ast.KindNonNullExpression,
}

// noLoadTimeWorkIsWritten says whether a name in the file's tree, which always has a parent up to the file, is written
// where it stands: an assignment target once the expressions of noLoadTimeWorkAssertionKinds around it are stepped
// out of.
func noLoadTimeWorkIsWritten(name *ast.Node) bool {
	outermost := name
	for slices.Contains(noLoadTimeWorkAssertionKinds, outermost.Parent.Kind) {
		outermost = outermost.Parent
	}
	return ast.IsAssignmentTarget(outermost)
}

// judgeComputedName judges a computed name's expression, which runs when its object or class is made.
func (judgment noLoadTimeWorkJudgment) judgeComputedName(name *ast.Node) {
	if name == nil || name.Kind != ast.KindComputedPropertyName {
		return
	}
	judgment.judgeLoading(name.Expression())
}

// judgeLoading judges what a declaration evaluates as the module loads: every write and `await` in it, the outermost
// of each reported once, and each class it defines. A function's body and its parameters run only when it is called,
// and a type runs never.
func (judgment noLoadTimeWorkJudgment) judgeLoading(node *ast.Node) {
	if node == nil || ast.IsTypeNode(node) {
		return
	}
	switch node.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return
	case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
		judgment.judgeComputedName(node.Name())
		return
	case ast.KindClassExpression:
		judgment.judgeClass(node)
		return
	case ast.KindAwaitExpression:
		judgment.report(node, noLoadTimeWorkAwait, nil)
		return
	}
	if noLoadTimeWorkWrites(node) {
		judgment.report(node, noLoadTimeWorkWrite, nil)
		return
	}
	node.ForEachChild(func(child *ast.Node) bool {
		judgment.judgeLoading(child)
		return false
	})
}
