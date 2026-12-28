package base

import (
	"cmp"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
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
// addresses of the caller's account itself.
type comparedPair struct {
	caller *ast.Node
	column *ast.Node
}

// comparedColumn is a column an access table goes by, as a comparison reads it.
type comparedColumn struct {
	// read is the expression that reads it, `loan.holderProfileId`, or the binding a destructuring takes it by.
	read *ast.Node
	// row is what the first relationship is asked of, as the file writes it, and nil for one it gives no name.
	row *ast.Node
	// relationships are those the row can be asked, the one that goes by this column alone first.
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
		if comparisons.isCallersAccount(arguments[0]) {
			return []comparedPair{{column: arguments[1]}}
		}
	}
	return nil
}

// calls is whether a call is of a function one of our libraries declares by one of names, whatever an import or a
// re-export calls it.
func (comparisons *callerComparisons) calls(call *ast.Node, aliasPrefix string, names ...string) bool {
	return slices.Contains(names, comparisons.functionCalled(call, aliasPrefix))
}

// functionCalled is the name one of our libraries declares the function a call is of by, and empty for any other call.
func (comparisons *callerComparisons) functionCalled(call *ast.Node, aliasPrefix string) string {
	callee := unwrapped(call.Expression())
	if callee.Kind == ast.KindPropertyAccessExpression {
		callee = callee.Name()
	}
	if callee.Kind != ast.KindIdentifier {
		return ""
	}
	symbol := comparisons.ruleContext.TypeChecker.GetSymbolAtLocation(callee)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = comparisons.ruleContext.TypeChecker.GetAliasedSymbol(symbol)
	}
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return ""
	}
	declaration := symbol.Declarations()[0]
	if declaration.Kind != ast.KindFunctionDeclaration ||
		!isDeclaredUnder(comparisons.program, aliasPrefix, ast.GetSourceFileOfNode(declaration)) {
		return ""
	}
	return symbol.Name()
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

// nameRead is the name of the property a value reads, and empty for any other value. It asks no type.
func nameRead(value *ast.Node) string {
	var name string
	switch value.Kind {
	case ast.KindPropertyAccessExpression:
		return value.Name().Text()
	case ast.KindElementAccessExpression:
		if key := value.AsElementAccessExpression().ArgumentExpression; ast.IsStringLiteralLike(key) {
			return key.Text()
		}
	case ast.KindBindingElement:
		binding := value.AsBindingElement()
		// A default can be what the name holds, and a rest holds what is left.
		if binding.Initializer != nil || binding.DotDotDotToken != nil ||
			value.Parent.Kind != ast.KindObjectBindingPattern {
			return ""
		}
		if binding.PropertyName != nil {
			name, _ = writtenName(binding.PropertyName)
		} else {
			name, _ = writtenName(value.Name())
		}
	}
	return name
}

// propertyRead is the property a value reads, for a value nameRead names.
func (comparisons *callerComparisons) propertyRead(value *ast.Node) *ast.Symbol {
	typeChecker := comparisons.ruleContext.TypeChecker
	switch value.Kind {
	case ast.KindPropertyAccessExpression:
		return typeChecker.GetSymbolAtLocation(value.Name())
	case ast.KindElementAccessExpression:
		return typeChecker.GetSymbolAtLocation(value.AsElementAccessExpression().ArgumentExpression)
	}
	return typeChecker.GetPropertyOfType(typeChecker.GetTypeAtLocation(value.Parent), nameRead(value))
}

// objectRead is the value a property is read of, followed as any other is, and nil for what a parameter's pattern or a
// loop's takes apart.
func (comparisons *callerComparisons) objectRead(value *ast.Node) *ast.Node {
	if value.Kind != ast.KindBindingElement {
		return comparisons.valueOf(value.Expression())
	}
	switch holder := value.Parent.Parent; holder.Kind {
	case ast.KindBindingElement:
		return holder
	case ast.KindVariableDeclaration:
		if initializer := holder.AsVariableDeclaration().Initializer; initializer != nil {
			return comparisons.valueOf(initializer)
		}
	}
	return nil
}

// typeRead is the type of the object a property is read of, without null and undefined.
func (comparisons *callerComparisons) typeRead(value *ast.Node) *checker.Type {
	object := value.Parent
	if value.Kind != ast.KindBindingElement {
		object = value.Expression()
	}
	typeChecker := comparisons.ruleContext.TypeChecker
	return typeChecker.GetNonNullableType(typeChecker.GetTypeAtLocation(object))
}

// factOf is which of the caller's own a value certainly is: a member Base declares to hold it, the id of the profile a
// context returns, or what a function of Base's returns. Both sides of a `??` have to be the same.
func (comparisons *callerComparisons) factOf(expression *ast.Node) callersFact {
	value := comparisons.valueOf(expression)
	switch value.Kind {
	case ast.KindBinaryExpression:
		binary := value.AsBinaryExpression()
		if binary.OperatorToken.Kind != ast.KindQuestionQuestionToken {
			return noFact
		}
		if left := comparisons.factOf(binary.Left); left == comparisons.factOf(binary.Right) {
			return left
		}
		return noFact
	case ast.KindCallExpression:
		function, isKnown := callersFunctions[comparisons.functionCalled(value, baseAliasPrefix)]
		if isKnown && function.account >= 0 && (function.account >= len(value.Arguments()) ||
			!comparisons.isCallersAccount(value.Arguments()[function.account])) {
			return noFact
		}
		return function.fact
	}
	name := nameRead(value)
	if name == "id" {
		if profile := comparisons.objectRead(value); profile != nil && comparisons.isOfContext(profile, "getProfile") {
			return profileFact
		}
		return noFact
	}
	fact := memberFacts[name]
	if fact == noFact || !comparisons.isDeclaredByBase(value, func(holder string) bool {
		return callersMembers[holder][name] == fact
	}) {
		return noFact
	}
	return fact
}

// isDeclaredByBase is whether the property a value reads is one Base declares on an interface or a class holds names,
// read of what Base gives and not of a copy. A copy is an object literal, `{ ...account }`, which can say another
// profile's id by the same name.
func (comparisons *callerComparisons) isDeclaredByBase(value *ast.Node, holds func(name string) bool) bool {
	return comparisons.everyDeclaration(comparisons.propertyRead(value), func(declaration *ast.Node) bool {
		holder := declaration.Parent
		return (holder.Kind == ast.KindInterfaceDeclaration || holder.Kind == ast.KindClassDeclaration) &&
			holder.Name() != nil && holds(holder.Name().Text()) &&
			isDeclaredUnder(comparisons.program, baseAliasPrefix, ast.GetSourceFileOfNode(declaration))
	}) && !isObjectLiteral(comparisons.typeRead(value))
}

// isObjectLiteral is whether a type is what an object literal makes, or has one among its parts. It goes by the type's
// symbol, which a const's type keeps, where the compiler drops the flag that says the same as it widens one.
func isObjectLiteral(valueType *checker.Type) bool {
	if valueType.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		return slices.ContainsFunc(valueType.Types(), isObjectLiteral)
	}
	return valueType.Symbol() != nil && valueType.Symbol().Flags()&ast.SymbolFlagsObjectLiteral != 0
}

// isOfContext is whether a value is what a method of the caller's context returns, `account.getProfile()`.
func (comparisons *callerComparisons) isOfContext(value *ast.Node, method string) bool {
	if value.Kind != ast.KindCallExpression {
		return false
	}
	callee := unwrapped(value.Expression())
	return callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == method &&
		comparisons.isDeclaredByBase(callee, func(name string) bool { return slices.Contains(callersContexts, name) })
}

// isCallersAccount is whether an account is the caller's own, as their context returns it. Any other is somebody's: a
// parameter, a loop's own, one a query found.
func (comparisons *callerComparisons) isCallersAccount(account *ast.Node) bool {
	return comparisons.isOfContext(comparisons.valueOf(account), "getAccount")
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

/*
 * columnOf is the column of an access table a value reads, with each relationship that holds it to this one of the
 * caller's own and that the row could be asked, and nil where there is none.
 *
 * The property is read by the column's own name. A type that renames its keys, `nextHolderProfileId`, leads back to the
 * same field and says something else.
 */
func (comparisons *callerComparisons) columnOf(expression *ast.Node, fact callersFact) *comparedColumn {
	value := comparisons.valueOf(expression)
	name := nameRead(value)
	if name == "" || fact == noFact {
		return nil
	}
	var relationships []tableRelationship
	isFirst := true
	if !comparisons.everyDeclaration(comparisons.propertyRead(value), func(declaration *ast.Node) bool {
		field, isField := tableColumnOf(declaration)
		if !isField || field.column != name {
			return false
		}
		going := comparisons.tables.byColumn[field]
		if isFirst {
			relationships, isFirst = slices.Clone(going), false
		}
		relationships = slices.DeleteFunc(relationships, func(relationship tableRelationship) bool {
			return relationship.fact != fact || !slices.Contains(going, relationship)
		})
		return len(relationships) > 0
	}) {
		return nil
	}
	relationships = slices.DeleteFunc(relationships, func(relationship tableRelationship) bool {
		return !comparisons.canBeAsked(relationship, value)
	})
	if len(relationships) == 0 {
		return nil
	}
	slices.SortStableFunc(relationships, func(left tableRelationship, right tableRelationship) int {
		return cmp.Compare(min(len(left.needs), 2), min(len(right.needs), 2))
	})
	column := &comparedColumn{read: value, relationships: relationships}
	asked := value
	if relationships[0].link != "" {
		asked = comparisons.objectRead(value)
	}
	if asked.Kind != ast.KindBindingElement {
		column.row = unwrapped(asked.Expression())
	}
	return column
}

// canBeAsked is whether `isCallerTo` could answer a relationship for the row a column is read of: the row has every
// column the relationship goes by. For a linked column that row is what has the link, and it is one of the table's own:
// a visit by itself says nothing of whose loan it was.
func (comparisons *callerComparisons) canBeAsked(relationship tableRelationship, column *ast.Node) bool {
	read := column
	if relationship.link != "" {
		read = comparisons.objectRead(column)
		if read == nil || nameRead(read) != relationship.link ||
			!comparisons.isRowOf(comparisons.typeRead(read), relationship.entity) {
			return false
		}
	}
	row := comparisons.typeRead(read)
	return !slices.ContainsFunc(relationship.needs, func(needed neededColumn) bool {
		holder := row
		if needed.link != "" {
			linked := comparisons.requiredType(row, needed.link)
			if linked == nil {
				return true
			}
			holder = comparisons.ruleContext.TypeChecker.GetNonNullableType(linked)
		}
		return comparisons.requiredType(holder, needed.column) == nil
	})
}

// requiredType is the type of a property every value of holder has, and nil for one it may leave out or hold as
// undefined. The optional flag is asked too, since a project without strict null checks has no undefined in a type.
func (comparisons *callerComparisons) requiredType(holder *checker.Type, name string) *checker.Type {
	typeChecker := comparisons.ruleContext.TypeChecker
	property := typeChecker.GetPropertyOfType(holder, name)
	if property == nil || property.Flags()&ast.SymbolFlagsOptional != 0 {
		return nil
	}
	propertyType := typeChecker.GetTypeOfSymbol(property)
	if propertyType.Flags()&checker.TypeFlagsUndefined != 0 || propertyType.Flags()&checker.TypeFlagsUnion != 0 &&
		slices.ContainsFunc(propertyType.Types(), func(member *checker.Type) bool {
			return member.Flags()&checker.TypeFlagsUndefined != 0
		}) {
		return nil
	}
	return propertyType
}

// isRowOf is whether a type is a row of an entity's: it has a column written in the entity's own fields, by its name.
func (comparisons *callerComparisons) isRowOf(row *checker.Type, entity tableColumn) bool {
	return slices.ContainsFunc(comparisons.ruleContext.TypeChecker.GetPropertiesOfType(row),
		func(property *ast.Symbol) bool {
			return comparisons.everyDeclaration(property, func(declaration *ast.Node) bool {
				field, isField := tableColumnOf(declaration)
				return isField && field.file == entity.file && field.entity == entity.entity &&
					field.column == property.Name()
			})
		})
}

// comparedWithCaller is the column a node compares with what is the caller's own, and nil where it compares no such
// two.
func (comparisons *callerComparisons) comparedWithCaller(node *ast.Node) *comparedColumn {
	for _, pair := range comparisons.comparedPairs(node) {
		fact := addressFact
		if pair.caller != nil {
			fact = comparisons.factOf(pair.caller)
		}
		if column := comparisons.columnOf(pair.column, fact); column != nil {
			return column
		}
	}
	return nil
}

// helperParameter is a parameter of a function of the file, handed one of the caller's own.
type helperParameter struct {
	parameter *ast.Node
	fact      callersFact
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
		if parameter.Name().Kind != ast.KindIdentifier || parameter.AsParameterDeclaration().DotDotDotToken != nil {
			continue
		}
		fact := comparisons.factOf(argument)
		if fact == noFact {
			continue
		}
		if column := comparisons.comparedWithParameter(function, parameter, fact); column != nil {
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

// comparedWithParameter is the first column a function compares with one of its parameters, where that is handed this
// one of the caller's own, and nil for none, and where it writes the parameter.
func (comparisons *callerComparisons) comparedWithParameter(
	function *ast.Node,
	parameter *ast.Node,
	fact callersFact,
) *comparedColumn {
	key := helperParameter{parameter: parameter, fact: fact}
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
					if column = comparisons.columnOf(pair.column, fact); column != nil {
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
