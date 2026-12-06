package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// testingRequireStaticRegistrationJudge judges one file's registrations, with the question that tells Nexus's Test
// from any other receiver.
type testingRequireStaticRegistrationJudge struct {
	ruleContext rule.Context
	isTest      func(receiver *ast.Node) bool
	// registrations holds each call already asked about, by its node, since a group's call is asked again for every
	// statement in its body, and each of its registrations is asked twice, as itself and as a statement of the body.
	registrations map[*ast.Node]string
}

// registration is the member a call registers through, when it is a call to one of Test's registering members;
// "" otherwise.
func (judge testingRequireStaticRegistrationJudge) registration(call *ast.Node) string {
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return ""
	}
	member := callee.Name().Text()
	if _, registers := testingRequireStaticRegistrationMembers[member]; !registers {
		return ""
	}
	answer, asked := judge.registrations[call]
	if !asked {
		if judge.isTest(callee.Expression()) {
			answer = member
		}
		judge.registrations[call] = answer
	}
	return answer
}

// call judges a call to one of Test's registering members: where it stands, its name, a table's rows, and what a
// group's body holds.
func (judge testingRequireStaticRegistrationJudge) call(node *ast.Node) {
	member := judge.registration(node)
	if member == "" {
		return
	}
	arguments := node.Arguments()
	if !judge.standsWhereTheFileLoads(node) {
		judge.ruleContext.ReportNode(node.Expression(), rule.Message{
			Id: testingRequireStaticRegistrationNestedId,
			Description: testingRequireStaticRegistrationNestedText.Render(map[string]string{
				"member": member,
			}),
		})
	}
	if testingRequireStaticRegistrationMembers[member] && len(arguments) > 0 &&
		!ast.IsStringLiteralLike(ast.SkipParentheses(arguments[0])) {
		judge.ruleContext.ReportNode(arguments[0], rule.Message{
			Id: testingRequireStaticRegistrationNameId,
			Description: testingRequireStaticRegistrationNameText.Render(map[string]string{
				"member": member,
			}),
		})
	}
	// A table is (name, rows, body) or (name, options, rows, body), so its rows are always the argument before
	// its body.
	if member == "table" && len(arguments) >= 3 && !judge.rowsAreWrittenOut(arguments[len(arguments)-2]) {
		judge.ruleContext.ReportNode(arguments[len(arguments)-2], rule.Message{
			Id:          testingRequireStaticRegistrationRowsId,
			Description: testingRequireStaticRegistrationRowsText.Render(nil),
		})
	}
	if member == "group" && len(arguments) > 0 {
		judge.groupBody(arguments[len(arguments)-1])
	}
}

// standsWhereTheFileLoads reports whether a registration is an expression statement at the module's top level, or
// directly in a group's body.
func (judge testingRequireStaticRegistrationJudge) standsWhereTheFileLoads(call *ast.Node) bool {
	statement := call.Parent
	if statement == nil || statement.Kind != ast.KindExpressionStatement {
		return false
	}
	container := statement.Parent
	if container == nil {
		return false
	}
	if container.Kind == ast.KindSourceFile {
		return true
	}
	return container.Kind == ast.KindBlock && judge.isGroupBody(container.Parent)
}

// isGroupBody reports whether a function is the body of a call to Test.group: a function expression or an arrow,
// passed as the call's last argument.
func (judge testingRequireStaticRegistrationJudge) isGroupBody(function *ast.Node) bool {
	if function == nil || !ast.IsFunctionExpressionOrArrowFunction(function) {
		return false
	}
	call := function.Parent
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	arguments := call.Arguments()
	return len(arguments) > 0 && arguments[len(arguments)-1] == function && judge.registration(call) == "group"
}

// groupBody reports each statement of a group's body that is neither a registration nor a declaration the body may
// hold: a function, an `interface` or a `type`. A body that is no function's block, an identifier or a concise arrow,
// is left to rule 1, which reports any registration inside it.
func (judge testingRequireStaticRegistrationJudge) groupBody(body *ast.Node) {
	if !ast.IsFunctionExpressionOrArrowFunction(body) {
		return
	}
	block := body.Body()
	if block == nil || block.Kind != ast.KindBlock {
		return
	}
	for _, statement := range block.Statements() {
		switch statement.Kind {
		case ast.KindFunctionDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
			continue
		case ast.KindExpressionStatement:
			if expression := statement.Expression(); expression.Kind == ast.KindCallExpression &&
				judge.registration(expression) != "" {
				continue
			}
		}
		judge.ruleContext.ReportNode(statement, rule.Message{
			Id:          testingRequireStaticRegistrationGroupBodyId,
			Description: testingRequireStaticRegistrationGroupBodyText.Render(nil),
		})
	}
}

// rowsAreWrittenOut reports whether a table's rows can be read from the file: an array literal, or a name that
// resolves to a const at the file's top level whose initializer is one, which nothing in the file assigns to.
//
// The const is looked for among the file's own top-level statements, then the checker is asked whether the name
// resolves to it, so nothing outside the file is read: rows imported from a module, or a global another script
// declares, are never found here.
func (judge testingRequireStaticRegistrationJudge) rowsAreWrittenOut(argument *ast.Node) bool {
	rows := ast.SkipOuterExpressions(argument, ast.OEKAll)
	if rows.Kind == ast.KindArrayLiteralExpression {
		return true
	}
	if rows.Kind != ast.KindIdentifier {
		return false
	}
	declaration := testingRequireStaticRegistrationTopLevelConst(judge.ruleContext.SourceFile, rows.Text())
	if declaration == nil {
		return false
	}
	initializer := declaration.AsVariableDeclaration().Initializer
	if initializer == nil || ast.SkipOuterExpressions(initializer, ast.OEKAll).Kind != ast.KindArrayLiteralExpression {
		return false
	}
	symbol := judge.ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name())
	if symbol == nil || judge.ruleContext.TypeChecker.GetSymbolAtLocation(rows) != symbol {
		return false
	}
	// A const can't be assigned to and still compile, but the rule reads files that don't, so a write is looked for
	// rather than trusted away.
	for _, use := range reference.IdentifiersNamed(judge.ruleContext, rows.Text()) {
		if reference.WritesToBinding(use) && judge.ruleContext.TypeChecker.GetSymbolAtLocation(use) == symbol {
			return false
		}
	}
	return true
}

// testingRequireStaticRegistrationTopLevelConst is the declaration of a const named name among a file's top-level
// statements, or nil when the file declares none there.
func testingRequireStaticRegistrationTopLevelConst(sourceFile *ast.SourceFile, name string) *ast.Node {
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		list := statement.AsVariableStatement().DeclarationList
		if list.Flags&ast.NodeFlagsConst == 0 {
			continue
		}
		for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
			if declarationName := declaration.Name(); declarationName != nil &&
				declarationName.Kind == ast.KindIdentifier && declarationName.Text() == name {
				return declaration
			}
		}
	}
	return nil
}
