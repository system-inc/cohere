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

// call judges a call to one of Test's registering members: where it stands, its name, the rows of `cases` or
// `groups`, and what a group's body holds.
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
	// Rows are (name, rows, body) or (name, options, rows, body), so they are always the argument before the body.
	if testingRequireStaticRegistrationRowMembers[member] && len(arguments) >= 3 &&
		!judge.rowsAreWrittenOut(arguments[len(arguments)-2]) {
		judge.ruleContext.ReportNode(arguments[len(arguments)-2], rule.Message{
			Id: testingRequireStaticRegistrationRowsId,
			Description: testingRequireStaticRegistrationRowsText.Render(map[string]string{
				"member": member,
			}),
		})
	}
	if testingRequireStaticRegistrationGroupMembers[member] && len(arguments) > 0 {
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

// isGroupBody reports whether a function is the body of a call to Test.group or Test.groups: a function expression or
// an arrow, passed as the call's last argument.
func (judge testingRequireStaticRegistrationJudge) isGroupBody(function *ast.Node) bool {
	if function == nil || !ast.IsFunctionExpressionOrArrowFunction(function) {
		return false
	}
	call := function.Parent
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	arguments := call.Arguments()
	return len(arguments) > 0 && arguments[len(arguments)-1] == function &&
		testingRequireStaticRegistrationGroupMembers[judge.registration(call)]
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

// rowsAreWrittenOut reports whether the rows of `cases` or `groups` can be read from the file: an array literal, or a
// name that resolves to a const at the file's top level whose initializer is one, which the file never writes through
// (testingRequireStaticRegistrationOnlyReads).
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
	for _, use := range reference.IdentifiersNamed(judge.ruleContext, rows.Text()) {
		if use == declaration.Name() {
			continue
		}
		// A shorthand property and an export specifier resolve to their own symbols rather than the const's, so
		// one naming the const is taken as a use of it, whichever binding it reads.
		parent := use.Parent
		if parent.Kind != ast.KindShorthandPropertyAssignment && parent.Kind != ast.KindExportSpecifier &&
			judge.ruleContext.TypeChecker.GetSymbolAtLocation(use) != symbol {
			continue
		}
		if !judge.onlyReads(use) {
			return false
		}
	}
	return true
}

// testingRequireStaticRegistrationReadingMembers are the members of an array a rows const may be read through: each
// reads the array and leaves it as it was, handing back a value or a new array. One that hands its callback the array
// itself (testingRequireStaticRegistrationCallbackArrayIndexes) leaves it as it was only when the callback can't
// reach it, so it reads the const only under testingRequireStaticRegistrationCallbackCannotReach. A member not
// listed, one an array declares later among them, refuses the const until it is read and listed here.
var testingRequireStaticRegistrationReadingMembers = map[string]bool{
	"at":            true,
	"concat":        true,
	"entries":       true,
	"every":         true,
	"filter":        true,
	"find":          true,
	"findIndex":     true,
	"findLast":      true,
	"findLastIndex": true,
	"flat":          true,
	"flatMap":       true,
	"forEach":       true,
	"includes":      true,
	"indexOf":       true,
	"join":          true,
	"keys":          true,
	"lastIndexOf":   true,
	"length":        true,
	"map":           true,
	"reduce":        true,
	"reduceRight":   true,
	"slice":         true,
	"some":          true,
	"toReversed":    true,
	"toSorted":      true,
	"toSpliced":     true,
	"values":        true,
	"with":          true,
}

// testingRequireStaticRegistrationCallbackArrayIndexes are the reading members whose callback is handed the array
// itself, each with the index of the parameter it arrives in: after the element and its index, and after the
// accumulator too for reduce and reduceRight. `rows.forEach(function(row, index, array) { array.push(row); })`
// writes the rows through it.
var testingRequireStaticRegistrationCallbackArrayIndexes = map[string]int{
	"every":         2,
	"filter":        2,
	"find":          2,
	"findIndex":     2,
	"findLast":      2,
	"findLastIndex": 2,
	"flatMap":       2,
	"forEach":       2,
	"map":           2,
	"reduce":        3,
	"reduceRight":   3,
	"some":          2,
}

// testingRequireStaticRegistrationMutatingMethods are an array's methods that change it where it stands, refused
// deeper along a member chain, where the value is a row or what a row holds rather than the rows themselves.
var testingRequireStaticRegistrationMutatingMethods = map[string]bool{
	"copyWithin": true,
	"fill":       true,
	"pop":        true,
	"push":       true,
	"reverse":    true,
	"shift":      true,
	"sort":       true,
	"splice":     true,
	"unshift":    true,
}

// onlyReads reports whether one use of a rows const leaves the array as it was written (#2wb09jk, Test's author's
// ruling). It is an allow-list, so a use it does not know refuses the const. A use may be the rows of `Test.cases`,
// `Test.groups` or `Test.table`, a type query, an element read, `rows[0]`, or a member the array is read through
// (testingRequireStaticRegistrationReadingMembers): `rows.length` read, or `rows.map(...)` whose result goes
// elsewhere, so long as a callback handed the array can't reach it
// (testingRequireStaticRegistrationCallbackCannotReach). Along the chain past it, a mutating method and a write or
// `delete` at its end refuse it too: `rows[0] = row`, `rows.length = 0`, `rows[0].tags.push(tag)`. Every other use is
// refused, since it changes the array or hands it somewhere the rule does not follow: a member not on the list,
// `rows.push(...)` among them, an argument to any other call, a spread, an alias, a property of an object, an export,
// or an assignment to the name itself.
func (judge testingRequireStaticRegistrationJudge) onlyReads(use *ast.Node) bool {
	outer := use
	for outer.Parent != nil && ast.IsOuterExpression(outer.Parent, ast.OEKAll) {
		outer = outer.Parent
	}
	parent := outer.Parent
	switch parent.Kind {
	case ast.KindTypeQuery:
		return true
	case ast.KindCallExpression:
		arguments := parent.Arguments()
		return testingRequireStaticRegistrationRowMembers[judge.registration(parent)] && len(arguments) >= 3 &&
			arguments[len(arguments)-2] == outer
	case ast.KindPropertyAccessExpression:
		if parent.Expression() != outer || !testingRequireStaticRegistrationReadingMembers[parent.Name().Text()] {
			return false
		}
		if index, handsOver := testingRequireStaticRegistrationCallbackArrayIndexes[parent.Name().Text()]; handsOver &&
			!testingRequireStaticRegistrationCallbackCannotReach(parent, index) {
			return false
		}
	case ast.KindElementAccessExpression:
		if parent.Expression() != outer {
			return false
		}
	default:
		return false
	}
	chain := outer
	for chain.Parent != nil {
		switch {
		case chain.Parent.Kind == ast.KindPropertyAccessExpression && chain.Parent.Expression() == chain:
			if testingRequireStaticRegistrationMutatingMethods[chain.Parent.Name().Text()] {
				return false
			}
		case chain.Parent.Kind == ast.KindElementAccessExpression && chain.Parent.Expression() == chain,
			ast.IsOuterExpression(chain.Parent, ast.OEKAll):
		default:
			return !ast.IsWriteAccess(chain) && chain.Parent.Kind != ast.KindDeleteExpression
		}
		chain = chain.Parent
	}
	return true
}

// testingRequireStaticRegistrationCallbackCannotReach reports whether a member that hands its callback the array, at
// the parameter index given (testingRequireStaticRegistrationCallbackArrayIndexes), is called with a callback the
// rule can see never receives it: an arrow or a function expression written as the call's first argument, declaring
// fewer parameters than that index, a `this` parameter aside, none of them a rest parameter. Then no parameter, and
// no destructuring of one, is bound to the array. A function expression that names `arguments` or `eval` anywhere is
// refused too, since `arguments[2]` is the array and a direct eval can read `arguments`; an arrow has no `arguments`
// of its own. A parameter's use is not followed, so a callback declaring the array's parameter is refused even when it
// never reads it. A callback passed by name, a call's result, a spread of arguments, or the member read without being
// called refuses the const, as any use the rule does not know does.
func testingRequireStaticRegistrationCallbackCannotReach(member *ast.Node, index int) bool {
	callee := member
	for callee.Parent != nil && ast.IsOuterExpression(callee.Parent, ast.OEKAll) {
		callee = callee.Parent
	}
	call := callee.Parent
	if call == nil || call.Kind != ast.KindCallExpression || call.Expression() != callee || len(call.Arguments()) == 0 {
		return false
	}
	callback := ast.SkipOuterExpressions(call.Arguments()[0], ast.OEKAll)
	if !ast.IsFunctionExpressionOrArrowFunction(callback) {
		return false
	}
	declared := 0
	for _, parameter := range callback.Parameters() {
		if ast.IsThisParameter(parameter) {
			continue
		}
		if parameter.AsParameterDeclaration().DotDotDotToken != nil {
			return false
		}
		declared++
	}
	if declared > index {
		return false
	}
	return callback.Kind == ast.KindArrowFunction || !testingRequireStaticRegistrationNamesArguments(callback)
}

// testingRequireStaticRegistrationNamesArguments reports whether a function names `arguments` or `eval` anywhere in
// it, its parameters' defaults and the functions nested in it included, which refuses more than the function's own
// `arguments` reaches, never less.
func testingRequireStaticRegistrationNamesArguments(function *ast.Node) bool {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && (node.Text() == "arguments" || node.Text() == "eval") {
			return true
		}
		return node.ForEachChild(visit)
	}
	return function.ForEachChild(visit)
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
