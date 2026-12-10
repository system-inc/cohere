package core

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// A class named inside a function body written above it, in a block that calls nothing before the
// class is defined.
//
// A class binding sits in its temporal dead zone from the top of its block until its declaration has
// been evaluated, so a read inside a function body throws only if that body runs during that window.
// The body runs only when the function is called. So when the block evaluates no call before the
// class is defined, nothing can run the body early, and the read waits for the class. Two shapes in
// nexus and ahra are this: BaseSchema's `optional()` constructing OptionalSchema, which extends
// BaseSchema and so has to be declared below it, and a module's `start()` constructing the
// supervisor class whose methods reach back to `start()`.
//
// What runs before the class is defined is everything the block evaluates above it and the class's
// own definition: its decorators, its `extends` expression, its computed member names, its static
// initializers and static blocks. Each is read from the syntax tree and has to be one of the shapes
// below, which evaluate without calling anything: a literal, a name, a function or class definition,
// an object or array literal built from those, a type assertion, a constant operation, a variable
// declared with one of those. Anything else ends the exemption:
//
//   - A call, a `new`, a tagged template, a decorator, `await` or `yield`. Knowing what a call reaches,
//     including callbacks handed to it and methods on objects built in the file, would take a call
//     graph, so a call to anything is treated as reaching the body.
//   - A property read or write, a spread, a destructuring pattern, a template with substitutions, or an
//     arithmetic or comparison operation on anything but literals. Each can run code without a call
//     written: a getter, an iterator, `toString` or `valueOf`. A getter in the file whose body calls
//     the function is the shape this keeps out.
//   - Any statement that is not a declaration or an expression: a loop, an `if`, a `try`.
//
// The block is a file, a block or a namespace body. A case clause is not, because an earlier clause
// falls through into it and can call a function the clause declares.
//
// An import runs other modules first, and one of them could call back into this module before it has
// evaluated. This rule never follows imports, for this or any other forward reference, so neither
// does this.

// useBeforeDefineReadWaitsForACall reports whether a reference sits in the body of a function or
// method written inside block, or in a parameter's default, so it runs only when that function is
// called. A method's computed name and its decorators are not its body: each runs as the class is
// defined. A static initializer is no function at all.
func useBeforeDefineReadWaitsForACall(identifier *ast.Node, block *ast.Node) bool {
	switch block.Kind {
	case ast.KindSourceFile, ast.KindBlock, ast.KindModuleBlock:
	default:
		return false
	}
	var grandchild *ast.Node
	child := identifier
	for current := identifier.Parent; current != nil && current != block; current = current.Parent {
		if ast.IsFunctionLikeDeclaration(current) &&
			(child == current.Body() || child.Kind == ast.KindParameter && grandchild == child.Initializer()) {
			return true
		}
		grandchild, child = child, current
	}
	return false
}

// useBeforeDefineNothingCallsBeforeClass reports whether class's block evaluates nothing that can
// call before the class is defined: each statement above the class, then the class's own definition.
func useBeforeDefineNothingCallsBeforeClass(class *ast.Node) bool {
	for _, statement := range class.Parent.Statements() {
		if statement == class {
			return useBeforeDefineClassDefinitionCallsNothing(class)
		}
		if !useBeforeDefineStatementCallsNothing(statement) {
			return false
		}
	}
	return false
}

// useBeforeDefineStatementCallsNothing reports whether evaluating a statement calls nothing.
func useBeforeDefineStatementCallsNothing(statement *ast.Node) bool {
	// A `declare` statement, or anything inside a `declare` namespace, is erased before the program runs.
	if statement.Flags&ast.NodeFlagsAmbient != 0 {
		return true
	}
	switch statement.Kind {
	// Imports and re-exports link to other modules, which this rule never follows. Types are erased.
	// A function declaration creates the function and runs none of it.
	case ast.KindImportDeclaration,
		ast.KindImportEqualsDeclaration,
		ast.KindExportDeclaration,
		ast.KindNamespaceExportDeclaration,
		ast.KindInterfaceDeclaration,
		ast.KindTypeAliasDeclaration,
		ast.KindFunctionDeclaration,
		ast.KindEmptyStatement:
		return true

	case ast.KindClassDeclaration:
		return useBeforeDefineClassDefinitionCallsNothing(statement)

	case ast.KindVariableStatement:
		declarationList := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
		for _, declaration := range declarationList.Declarations.Nodes {
			// A destructuring pattern reads properties or iterates, either of which can run a getter.
			if declaration.Name().Kind != ast.KindIdentifier {
				return false
			}
			if initializer := declaration.Initializer(); initializer != nil &&
				!useBeforeDefineExpressionCallsNothing(initializer) {
				return false
			}
		}
		return true

	case ast.KindExpressionStatement:
		return useBeforeDefineExpressionCallsNothing(statement.AsExpressionStatement().Expression)

	case ast.KindExportAssignment:
		return useBeforeDefineExpressionCallsNothing(statement.AsExportAssignment().Expression)

	case ast.KindEnumDeclaration:
		for _, member := range statement.Members() {
			if initializer := member.Initializer(); initializer != nil &&
				!useBeforeDefineExpressionCallsNothing(initializer) {
				return false
			}
		}
		return true

	case ast.KindModuleDeclaration:
		// A namespace body runs where it is written, so its statements are read as this block's are.
		// `namespace A.B {}` nests the inner declaration as the body.
		switch body := statement.Body(); {
		case body == nil:
			return true
		case body.Kind == ast.KindModuleDeclaration:
			return useBeforeDefineStatementCallsNothing(body)
		default:
			for _, inner := range body.Statements() {
				if !useBeforeDefineStatementCallsNothing(inner) {
					return false
				}
			}
			return true
		}
	}
	return false
}

// useBeforeDefineClassDefinitionCallsNothing reports whether defining a class calls nothing: no
// decorator on it, its members or their parameters, and an `extends` expression, computed member
// names, static initializers and static blocks that call nothing. Method bodies, constructors and
// instance initializers run later, when something calls or constructs, which is a call.
func useBeforeDefineClassDefinitionCallsNothing(class *ast.Node) bool {
	if ast.HasDecorators(class) {
		return false
	}
	if heritage := ast.GetClassExtendsHeritageElement(class); heritage != nil &&
		!useBeforeDefineExpressionCallsNothing(heritage.Expression()) {
		return false
	}
	for _, member := range class.Members() {
		if ast.HasDecorators(member) {
			return false
		}
		if ast.IsFunctionLikeDeclaration(member) {
			for _, parameter := range member.Parameters() {
				if ast.HasDecorators(parameter) {
					return false
				}
			}
		}
		if name := member.Name(); name != nil && name.Kind == ast.KindComputedPropertyName &&
			!useBeforeDefineExpressionCallsNothing(name.Expression()) {
			return false
		}
		switch {
		case member.Kind == ast.KindClassStaticBlockDeclaration:
			for _, statement := range member.AsClassStaticBlockDeclaration().Body.Statements() {
				if !useBeforeDefineStatementCallsNothing(statement) {
					return false
				}
			}
		case member.Kind == ast.KindPropertyDeclaration && ast.HasStaticModifier(member):
			if initializer := member.Initializer(); initializer != nil &&
				!useBeforeDefineExpressionCallsNothing(initializer) {
				return false
			}
		}
	}
	return true
}

// useBeforeDefineExpressionCallsNothing reports whether evaluating an expression calls nothing,
// directly or through a getter, an iterator or a conversion.
func useBeforeDefineExpressionCallsNothing(expression *ast.Node) bool {
	switch expression.Kind {
	// A name is read from its binding, and a literal is its own value.
	case ast.KindIdentifier,
		ast.KindNumericLiteral,
		ast.KindBigIntLiteral,
		ast.KindStringLiteral,
		ast.KindNoSubstitutionTemplateLiteral,
		ast.KindRegularExpressionLiteral,
		ast.KindTrueKeyword,
		ast.KindFalseKeyword,
		ast.KindNullKeyword:
		return true

	// A function is created here and runs when called.
	case ast.KindFunctionExpression, ast.KindArrowFunction:
		return true

	case ast.KindClassExpression:
		return useBeforeDefineClassDefinitionCallsNothing(expression)

	// The type half of these is erased, and `typeof` and `void` read their operand without converting it.
	case ast.KindParenthesizedExpression,
		ast.KindAsExpression,
		ast.KindSatisfiesExpression,
		ast.KindNonNullExpression,
		ast.KindTypeAssertionExpression,
		ast.KindTypeOfExpression,
		ast.KindVoidExpression:
		return useBeforeDefineExpressionCallsNothing(expression.Expression())

	case ast.KindObjectLiteralExpression:
		for _, property := range expression.Properties() {
			if name := property.Name(); name != nil && name.Kind == ast.KindComputedPropertyName &&
				!useBeforeDefineExpressionCallsNothing(name.Expression()) {
				return false
			}
			switch property.Kind {
			case ast.KindPropertyAssignment:
				if !useBeforeDefineExpressionCallsNothing(property.Initializer()) {
					return false
				}
			// A shorthand property reads its binding. A method or accessor is created, not run.
			case ast.KindShorthandPropertyAssignment, ast.KindMethodDeclaration, ast.KindGetAccessor,
				ast.KindSetAccessor:
			// A spread reads every property of its operand, which can run a getter.
			default:
				return false
			}
		}
		return true

	case ast.KindArrayLiteralExpression:
		for _, element := range expression.Elements() {
			// A spread element iterates its operand.
			if element.Kind != ast.KindOmittedExpression && !useBeforeDefineExpressionCallsNothing(element) {
				return false
			}
		}
		return true

	case ast.KindPrefixUnaryExpression:
		prefix := expression.AsPrefixUnaryExpression()
		// `!` reads truthiness, which never runs code. `-`, `+` and `~` convert their operand, which
		// can run its `valueOf`, so only a literal is safe. `++` and `--` write.
		switch prefix.Operator {
		case ast.KindExclamationToken:
			return useBeforeDefineExpressionCallsNothing(prefix.Operand)
		case ast.KindMinusToken, ast.KindPlusToken, ast.KindTildeToken:
			return useBeforeDefineIsLiteralConstant(prefix.Operand)
		}
		return false

	case ast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		// These read truthiness or identity, or evaluate both sides in turn, and convert nothing.
		case ast.KindAmpersandAmpersandToken,
			ast.KindBarBarToken,
			ast.KindQuestionQuestionToken,
			ast.KindCommaToken,
			ast.KindEqualsEqualsEqualsToken,
			ast.KindExclamationEqualsEqualsToken:
			return useBeforeDefineExpressionCallsNothing(binary.Left) &&
				useBeforeDefineExpressionCallsNothing(binary.Right)
		// Assigning a name writes its binding. A property write can run a setter.
		case ast.KindEqualsToken:
			return binary.Left.Kind == ast.KindIdentifier && useBeforeDefineExpressionCallsNothing(binary.Right)
		}
		// Arithmetic, comparison, `in`, `instanceof` and compound assignment convert or inspect their
		// operands, which can run code on anything but a literal.
		return !ast.IsAssignmentOperator(binary.OperatorToken.Kind) && useBeforeDefineIsLiteralConstant(expression)

	case ast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()
		return useBeforeDefineExpressionCallsNothing(conditional.Condition) &&
			useBeforeDefineExpressionCallsNothing(conditional.WhenTrue) &&
			useBeforeDefineExpressionCallsNothing(conditional.WhenFalse)
	}
	return false
}

// useBeforeDefineIsLiteralConstant reports whether an expression is built from number, bigint and
// string literals alone, like `5 * 60_000`, so converting it runs no code.
func useBeforeDefineIsLiteralConstant(expression *ast.Node) bool {
	switch expression.Kind {
	case ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindStringLiteral,
		ast.KindNoSubstitutionTemplateLiteral:
		return true
	case ast.KindParenthesizedExpression:
		return useBeforeDefineIsLiteralConstant(expression.Expression())
	case ast.KindPrefixUnaryExpression:
		prefix := expression.AsPrefixUnaryExpression()
		switch prefix.Operator {
		case ast.KindMinusToken, ast.KindPlusToken, ast.KindTildeToken:
			return useBeforeDefineIsLiteralConstant(prefix.Operand)
		}
		return false
	case ast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()
		return !ast.IsAssignmentOperator(binary.OperatorToken.Kind) &&
			useBeforeDefineIsLiteralConstant(binary.Left) &&
			useBeforeDefineIsLiteralConstant(binary.Right)
	}
	return false
}
