package base

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerComparisons reads the comparisons of one file: which side is the caller's own, and which is a column an access
// table goes by.
type callerComparisons struct {
	ruleContext rule.Context
	program     rule.Program
	tables      *accessTables
	// helpers is what each function of the file compares each of its parameters with, read when a call first asks.
	helpers map[helperParameter]*comparedColumn
}

// comparedPair is the two sides of one comparison. caller is nil where what is called compares the column with the
// account's own itself.
type comparedPair struct {
	caller *ast.Node
	column *ast.Node
}

// comparedColumn is a column an access table goes by, as a comparison reads it.
type comparedColumn struct {
	// read is the expression that reads it, `loan.holderProfileId`, or the binding a destructuring takes it by.
	read          *ast.Node
	relationships []tableRelationship
}

// comparedPairs are the pairs a node compares, each both ways round where either side can be the caller's own, and none
// for a node that compares nothing.
func (comparisons *callerComparisons) comparedPairs(node *ast.Node) []comparedPair {
	switch node.Kind {
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindEqualsEqualsToken, ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsToken,
			ast.KindExclamationEqualsEqualsToken:
			return eitherWay(binary.Left, binary.Right)
		}
	case ast.KindCallExpression:
		return comparisons.pairsOfCall(node)
	}
	return nil
}

func eitherWay(left *ast.Node, right *ast.Node) []comparedPair {
	return []comparedPair{{caller: left, column: right}, {caller: right, column: left}}
}

// pairsOfCall are the pairs a call compares: a list's `includes`, and the functions of Nexus's and Base's that compare
// addresses.
func (comparisons *callerComparisons) pairsOfCall(call *ast.Node) []comparedPair {
	arguments := call.Arguments()
	if callee := call.Expression(); callee.Kind == ast.KindPropertyAccessExpression &&
		callee.Name().Text() == "includes" && len(arguments) == 1 {
		list := comparisons.valueOf(callee.Expression())
		if list.Kind != ast.KindArrayLiteralExpression {
			return []comparedPair{{caller: list, column: arguments[0]}}
		}
		var pairs []comparedPair
		for _, element := range list.Elements() {
			pairs = append(pairs, eitherWay(element, arguments[0])...)
		}
		return pairs
	}
	if len(arguments) != 2 {
		return nil
	}
	switch {
	case comparisons.calls(call, nexusAliasPrefix, "isSameEmailAddress"):
		return eitherWay(arguments[0], arguments[1])
	case comparisons.calls(call, baseAliasPrefix, "isProvenEmailAddressOfAccount", "isUnderProvenPrimaryEmailAddress"):
		return []comparedPair{{column: arguments[1]}}
	}
	return nil
}

// calls is whether a call is of a function one of our libraries declares by one of names, whatever an import or a
// re-export calls it.
func (comparisons *callerComparisons) calls(call *ast.Node, aliasPrefix string, names ...string) bool {
	callee := unwrapped(call.Expression())
	if callee.Kind == ast.KindPropertyAccessExpression {
		callee = callee.Name()
	}
	if callee.Kind != ast.KindIdentifier {
		return false
	}
	symbol := comparisons.ruleContext.TypeChecker.GetSymbolAtLocation(callee)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = comparisons.ruleContext.TypeChecker.GetAliasedSymbol(symbol)
	}
	if symbol == nil || len(symbol.Declarations()) == 0 || !slices.Contains(names, symbol.Name()) {
		return false
	}
	declaration := symbol.Declarations()[0]
	return declaration.Kind == ast.KindFunctionDeclaration &&
		isDeclaredUnder(comparisons.program, aliasPrefix, ast.GetSourceFileOfNode(declaration))
}

/*
 * valueOf is the expression a value comes from: inside parentheses, `!`, `as`, `await` and a `??` that falls back on
 * something written out, and through any const of the file to what it was initialized with. For one a destructuring
 * takes it is the binding, whose property the pattern names. A parameter never written is followed as a const is.
 */
func (comparisons *callerComparisons) valueOf(expression *ast.Node) *ast.Node {
	followed := map[*ast.Node]bool{}
	value := unwrapped(expression)
	for {
		switch value.Kind {
		case ast.KindAwaitExpression:
			value = unwrapped(value.Expression())
			continue
		case ast.KindBinaryExpression:
			binary := value.AsBinaryExpression()
			if binary.OperatorToken.Kind == ast.KindQuestionQuestionToken && isWrittenOut(binary.Right) {
				value = unwrapped(binary.Left)
				continue
			}
		case ast.KindIdentifier:
			declaration := comparisons.onlyDeclaration(value)
			if declaration == nil || followed[declaration] || !comparisons.isNeverWritten(declaration) {
				return value
			}
			followed[declaration] = true
			switch declaration.Kind {
			case ast.KindBindingElement:
				return declaration
			case ast.KindVariableDeclaration:
				if initializer := declaration.AsVariableDeclaration().Initializer; initializer != nil {
					value = unwrapped(initializer)
					continue
				}
			}
		}
		return value
	}
}

// isWrittenOut is whether an expression is null, undefined or a literal, which nobody's id or address is.
func isWrittenOut(expression *ast.Node) bool {
	written := unwrapped(expression)
	return written.Kind == ast.KindNullKeyword || ast.IsLiteralExpression(written) ||
		written.Kind == ast.KindIdentifier && written.Text() == "undefined"
}

// onlyDeclaration is the one declaration of the name in this file, and nil for a name with another, or with none here.
func (comparisons *callerComparisons) onlyDeclaration(name *ast.Node) *ast.Node {
	symbol := reference.ReadSymbol(comparisons.ruleContext.TypeChecker, name)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return nil
	}
	declarations := rule.DeclarationsIn(comparisons.ruleContext.SourceFile, symbol)
	if len(declarations) != 1 {
		return nil
	}
	return declarations[0]
}

// isNeverWritten is whether a binding holds what it was given for as long as it stands: a const, or a parameter, or a
// name a parameter's pattern takes, that nothing in the file writes.
func (comparisons *callerComparisons) isNeverWritten(declaration *ast.Node) bool {
	root := ast.GetRootDeclaration(declaration)
	if root.Kind == ast.KindVariableDeclaration {
		return root.Parent.Kind == ast.KindVariableDeclarationList && root.Parent.Flags&ast.NodeFlagsConst != 0
	}
	if root.Kind != ast.KindParameter || declaration.Name().Kind != ast.KindIdentifier {
		return false
	}
	return !slices.ContainsFunc(reference.IdentifiersInReachOf(comparisons.ruleContext, declaration.Name()),
		func(identifier *ast.Node) bool {
			return reference.WritesToBinding(identifier) && comparisons.onlyDeclaration(identifier) == declaration
		})
}

// propertyRead is the property a value reads, by its symbol and the name it is read under, and nil for any other value.
func (comparisons *callerComparisons) propertyRead(value *ast.Node) (*ast.Symbol, string) {
	typeChecker := comparisons.ruleContext.TypeChecker
	switch value.Kind {
	case ast.KindPropertyAccessExpression:
		return typeChecker.GetSymbolAtLocation(value.Name()), value.Name().Text()
	case ast.KindElementAccessExpression:
		if key := value.AsElementAccessExpression().ArgumentExpression; ast.IsStringLiteralLike(key) {
			return typeChecker.GetSymbolAtLocation(key), key.Text()
		}
	case ast.KindBindingElement:
		binding := value.AsBindingElement()
		// A default can be what the name holds, and a rest holds what is left.
		if binding.Initializer != nil || binding.DotDotDotToken != nil ||
			value.Parent.Kind != ast.KindObjectBindingPattern {
			return nil, ""
		}
		key := binding.PropertyName
		if key == nil {
			key = value.Name()
		}
		if name, isWritten := writtenName(key); isWritten {
			return typeChecker.GetPropertyOfType(typeChecker.GetTypeAtLocation(value.Parent), name), name
		}
	}
	return nil, ""
}

// isCallersOwn is whether a value is certainly the caller's own: a member Base declares to hold it, or what a function
// of Base's returns. Both sides of a `??` have to be.
func (comparisons *callerComparisons) isCallersOwn(expression *ast.Node) bool {
	value := comparisons.valueOf(expression)
	switch value.Kind {
	case ast.KindBinaryExpression:
		binary := value.AsBinaryExpression()
		return binary.OperatorToken.Kind == ast.KindQuestionQuestionToken && comparisons.isCallersOwn(binary.Left) &&
			comparisons.isCallersOwn(binary.Right)
	case ast.KindCallExpression:
		return comparisons.calls(value, baseAliasPrefix, callersFunctions...)
	}
	symbol, name := comparisons.propertyRead(value)
	return comparisons.everyDeclaration(symbol, func(declaration *ast.Node) bool {
		holder := declaration.Parent
		if holder.Kind != ast.KindInterfaceDeclaration && holder.Kind != ast.KindClassDeclaration ||
			holder.Name() == nil || !slices.Contains(callersMembers[holder.Name().Text()], name) {
			return false
		}
		return isDeclaredUnder(comparisons.program, baseAliasPrefix, ast.GetSourceFileOfNode(declaration))
	})
}

// everyDeclaration is whether a property has a declaration and each satisfies holds: every declaration its type leads
// back to through the mapped types, picks and unions between, so a value that may be one of two things is certain only
// where both are.
func (comparisons *callerComparisons) everyDeclaration(
	symbol *ast.Symbol,
	holds func(declaration *ast.Node) bool,
) bool {
	if symbol == nil {
		return false
	}
	for _, root := range comparisons.ruleContext.TypeChecker.GetRootSymbols(symbol) {
		if len(root.Declarations()) == 0 || slices.ContainsFunc(root.Declarations(), func(declaration *ast.Node) bool {
			return !holds(declaration)
		}) {
			return false
		}
	}
	return true
}

// columnOf is the column of an access table a value reads, and nil for any other value.
func (comparisons *callerComparisons) columnOf(expression *ast.Node) *comparedColumn {
	value := comparisons.valueOf(expression)
	symbol, _ := comparisons.propertyRead(value)
	column := &comparedColumn{read: value}
	if !comparisons.everyDeclaration(symbol, func(declaration *ast.Node) bool {
		field, isField := tableColumnOf(declaration)
		relationships := comparisons.tables.byColumn[field]
		if !isField || len(relationships) == 0 {
			return false
		}
		for _, relationship := range relationships {
			if !slices.Contains(column.relationships, relationship) {
				column.relationships = append(column.relationships, relationship)
			}
		}
		return true
	}) {
		return nil
	}
	return column
}

// comparedWithCaller is the column a node compares with what is the caller's own, and nil where it compares no such
// two.
func (comparisons *callerComparisons) comparedWithCaller(node *ast.Node) *comparedColumn {
	for _, pair := range comparisons.comparedPairs(node) {
		if pair.caller == nil || comparisons.isCallersOwn(pair.caller) {
			if column := comparisons.columnOf(pair.column); column != nil {
				return column
			}
		}
	}
	return nil
}

// helperParameter is a parameter of a function of the file.
type helperParameter struct {
	function  *ast.Node
	parameter *ast.Node
}

/*
 * comparedByHelper is the column a function of this file compares with what is the caller's own, handed to it by this
 * call, and nil for any other call. The function is one no other file can call, declared or held by a const, that never
 * writes the parameter. It is followed one step: what it hands on to another function is not.
 */
func (comparisons *callerComparisons) comparedByHelper(call *ast.Node) *comparedColumn {
	callee := unwrapped(call.Expression())
	if callee.Kind != ast.KindIdentifier {
		return nil
	}
	function := comparisons.ownFunction(callee)
	if function == nil {
		return nil
	}
	parameters := function.Parameters()
	for index, argument := range call.Arguments() {
		if index >= len(parameters) || argument.Kind == ast.KindSpreadElement {
			return nil
		}
		parameter := parameters[index]
		if parameter.Name().Kind != ast.KindIdentifier || parameter.AsParameterDeclaration().DotDotDotToken != nil ||
			!comparisons.isCallersOwn(argument) {
			continue
		}
		if column := comparisons.comparedWithParameter(function, parameter); column != nil {
			return column
		}
	}
	return nil
}

// ownFunction is the function a name of this file stands for, where the file keeps it to itself, and nil otherwise.
func (comparisons *callerComparisons) ownFunction(name *ast.Node) *ast.Node {
	declaration := comparisons.onlyDeclaration(name)
	if declaration == nil {
		return nil
	}
	function, statement := declaration, declaration
	if declaration.Kind == ast.KindVariableDeclaration {
		if !comparisons.isNeverWritten(declaration) || declaration.AsVariableDeclaration().Initializer == nil {
			return nil
		}
		function, statement = unwrapped(declaration.AsVariableDeclaration().Initializer), declaration.Parent.Parent
	}
	switch function.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction:
	default:
		return nil
	}
	if function.Body() == nil || comparisons.isPublished(statement, declaration.Name().Text()) {
		return nil
	}
	return function
}

// isPublished is whether a declaration leaves the file: exported where it's written, or by its name in an
// `export { ... }` or an `export default`.
func (comparisons *callerComparisons) isPublished(statement *ast.Node, name string) bool {
	if module.IsExported(statement) {
		return true
	}
	if statement.Parent.Kind != ast.KindSourceFile {
		return false
	}
	return slices.ContainsFunc(comparisons.ruleContext.SourceFile.Statements.Nodes, func(other *ast.Node) bool {
		switch other.Kind {
		case ast.KindExportAssignment:
			exported := unwrapped(other.Expression())
			return exported.Kind == ast.KindIdentifier && exported.Text() == name
		case ast.KindExportDeclaration:
			clause := other.AsExportDeclaration().ExportClause
			return other.AsExportDeclaration().ModuleSpecifier == nil && clause != nil &&
				slices.ContainsFunc(clause.Elements(), func(element *ast.Node) bool {
					return writtenOutside(element) == name
				})
		}
		return false
	})
}

// comparedWithParameter is the first column a function compares with one of its parameters, and nil for none, and where
// it writes the parameter.
func (comparisons *callerComparisons) comparedWithParameter(function *ast.Node, parameter *ast.Node) *comparedColumn {
	key := helperParameter{function: function, parameter: parameter}
	if column, isRead := comparisons.helpers[key]; isRead {
		return column
	}
	var column *comparedColumn
	if comparisons.isNeverWritten(parameter) {
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			for _, pair := range comparisons.comparedPairs(node) {
				if pair.caller == nil {
					continue
				}
				if handed := comparisons.valueOf(pair.caller); handed.Kind == ast.KindIdentifier &&
					comparisons.onlyDeclaration(handed) == parameter {
					if column = comparisons.columnOf(pair.column); column != nil {
						return true
					}
				}
			}
			return node.ForEachChild(visit)
		}
		visit(function.Body())
	}
	if comparisons.helpers == nil {
		comparisons.helpers = map[helperParameter]*comparedColumn{}
	}
	comparisons.helpers[key] = column
	return column
}
