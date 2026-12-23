package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// How nexus/correctness-no-date and nexus/correctness-no-unitless-instant-number tell asking whether something is a
// Date from holding one. Code that must handle any value, to compare it, print it or stop at it, asks
// `value instanceof Date` and reads what the answer lets it, and a type asks `Value extends Date`. Neither makes a Date
// or keeps one.
//
// A value is asked only where its declared type could be anything and names no Date: `unknown`, `any`, `object`, or a
// type parameter whose constraint is no Date. A value declared a Date is one already, whatever it is asked.
//
// What the asking lets code read is told by two facts together. The checker says the value is a Date where it is read,
// and the question, answered yes, stands on every way there (isAskedBefore), about the same binding, which nothing
// writes. The checker alone doesn't say why: a predicate of the project's own, an assertion function or a comparison of
// constructors narrows a value too, and each is somebody's claim. With both, the value read is the value asked.
// Anything this can't follow, a property's value, a binding something writes, a `var`, is no value asked, and is judged
// as any Date is.

// askedDate is one file's state for telling the two apart.
type askedDate struct {
	ruleContext rule.Context
	date        *globalDate
	// written is whether anything in the file writes each binding asked about so far, and aliases whether each type
	// alias asked about so far is used for asking alone.
	written map[*ast.Symbol]bool
	aliases map[*ast.Symbol]bool
}

// newAskedDate is a file's judgment of what is asked of date.
func newAskedDate(ruleContext rule.Context, date *globalDate) *askedDate {
	return &askedDate{
		ruleContext: ruleContext,
		date:        date,
		written:     map[*ast.Symbol]bool{},
		aliases:     map[*ast.Symbol]bool{},
	}
}

// isQuestion says whether the global Date's name, known by its symbol already, is what a value that could be anything
// is asked against, `value instanceof Date`, bare or through `globalThis`.
func (asked *askedDate) isQuestion(name *ast.Node) bool {
	against := name
	if against.Parent.Kind == ast.KindPropertyAccessExpression && against.Parent.Name() == against {
		against = against.Parent
	}
	against = ast.WalkUpParenthesizedExpressions(against.Parent)
	return asked.valueAsked(against) != nil && asked.couldBeAnything(against.AsBinaryExpression().Left)
}

// valueAsked is the value an expression asks whether it is a Date, the left of `instanceof` with the global Date on its
// right, and nil where it asks nothing of the kind.
func (asked *askedDate) valueAsked(expression *ast.Node) *ast.Node {
	if expression.Kind != ast.KindBinaryExpression ||
		expression.AsBinaryExpression().OperatorToken.Kind != ast.KindInstanceOfKeyword {
		return nil
	}
	against := ast.SkipParentheses(expression.AsBinaryExpression().Right)
	if against.Kind == ast.KindPropertyAccessExpression {
		against = against.Name()
	}
	if !asked.date.isName(against) {
		return nil
	}
	return passedOn(expression.AsBinaryExpression().Left)
}

// passedOn is an expression inside any parentheses and non-null assertions, which pass its value on as it is. A cast is
// kept, since the type it writes is no declaration of the value's.
func passedOn(expression *ast.Node) *ast.Node {
	return ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKNonNullAssertions)
}

// couldBeAnything says whether a value's declared type could be anything and names no Date. A name's and a member's is
// what it was declared, never what it is narrowed to where it is written, and a call's is what it returns. An element
// is typed only where it is read, so only `unknown` and `any`, which nothing narrows to, are taken of it. A value
// written any other way, a cast to `unknown` among them, is none.
func (asked *askedDate) couldBeAnything(value *ast.Node) bool {
	typeChecker := asked.ruleContext.TypeChecker
	expression := passedOn(value)
	switch expression.Kind {
	case ast.KindIdentifier:
		symbol := typeChecker.GetSymbolAtLocation(expression)
		return symbol != nil && asked.isAnything(typeChecker.GetTypeOfSymbol(symbol))
	case ast.KindPropertyAccessExpression:
		if symbol := typeChecker.GetSymbolAtLocation(expression.Name()); symbol != nil {
			return asked.isAnything(typeChecker.GetTypeOfSymbol(symbol))
		}
		// A member of a value typed `any` has no declaration, and is `any` too.
		return isAnyOrUnknown(typeChecker.GetTypeAtLocation(expression))
	case ast.KindElementAccessExpression:
		return isAnyOrUnknown(typeChecker.GetTypeAtLocation(expression))
	case ast.KindCallExpression:
		return asked.isAnything(typeChecker.GetTypeAtLocation(expression))
	}
	return false
}

// isAnyOrUnknown says whether a type is `unknown` or `any`, and not the `any` a type that didn't resolve reads as.
func isAnyOrUnknown(declared *checker.Type) bool {
	return declared != nil && declared.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 &&
		!type_checking.IsIntrinsicErrorType(declared)
}

// isAnything says whether a type could be anything and names no Date: `unknown`, `any`, `object`, or a type parameter
// with no constraint or one that is no Date.
func (asked *askedDate) isAnything(declared *checker.Type) bool {
	if declared == nil {
		return false
	}
	if type_checking.IsTypeParameter(declared) {
		return !asked.date.isType(checker.CheckerGetBaseConstraintOfType(asked.ruleContext.TypeChecker, declared))
	}
	return isAnyOrUnknown(declared) || declared.Flags()&checker.TypeFlagsNonPrimitive != 0
}

// isReadOfAsked says whether a value the checker says is a Date is one only because it was asked, and is no more than
// read there: asked again, or a member of it read or called. Kept, returned, handed on, or with a member written or
// deleted, it is a Date held.
func (asked *askedDate) isReadOfAsked(value *ast.Node) bool {
	if value.Kind != ast.KindIdentifier {
		return false
	}
	outer := outermost(value)
	parent := outer.Parent
	isAskedAgain := asked.valueAsked(parent) != nil && parent.AsBinaryExpression().Left == outer
	isMemberRead := ast.IsAccessExpression(parent) && parent.Expression() == outer &&
		!ast.IsAssignmentTarget(parent) && parent.Parent.Kind != ast.KindDeleteExpression
	if !isAskedAgain && !isMemberRead {
		return false
	}
	symbol := asked.ruleContext.TypeChecker.GetSymbolAtLocation(value)
	// Whether the binding is written walks the whole file, so it is asked last.
	return symbol != nil && asked.couldBeAnything(value) && asked.isAskedBefore(outer, symbol) &&
		!asked.isWritten(symbol)
}

// isAskedBefore says whether every way to a node passes the question of a binding, answered yes: the node is on the
// side of an `&&`, an `||`, a `?:` or an `if` that the answer leads to, or after an `if` in the same list of statements
// that leaves the list on any other answer.
func (asked *askedDate) isAskedBefore(node *ast.Node, binding *ast.Symbol) bool {
	for child := node; child.Parent != nil; child = child.Parent {
		parent := child.Parent
		switch parent.Kind {
		case ast.KindBinaryExpression:
			expression := parent.AsBinaryExpression()
			if expression.Right == child && (expression.OperatorToken.Kind == ast.KindAmpersandAmpersandToken &&
				asked.answers(expression.Left, binding, true, true) ||
				expression.OperatorToken.Kind == ast.KindBarBarToken &&
					asked.answers(expression.Left, binding, false, true)) {
				return true
			}
		case ast.KindConditionalExpression:
			expression := parent.AsConditionalExpression()
			if expression.WhenTrue == child && asked.answers(expression.Condition, binding, true, true) ||
				expression.WhenFalse == child && asked.answers(expression.Condition, binding, false, true) {
				return true
			}
		case ast.KindIfStatement:
			statement := parent.AsIfStatement()
			if statement.ThenStatement == child && asked.answers(statement.Expression, binding, true, true) ||
				statement.ElseStatement == child && asked.answers(statement.Expression, binding, false, true) {
				return true
			}
		case ast.KindBlock, ast.KindSourceFile, ast.KindCaseClause, ast.KindDefaultClause:
			statements := parent.Statements()
			// A case's own expression is no statement of its list, so nothing in the list comes before it.
			for _, before := range statements[:max(slices.Index(statements, child), 0)] {
				if before.Kind == ast.KindIfStatement && alwaysLeaves(before.AsIfStatement().ThenStatement) &&
					asked.answers(before.AsIfStatement().Expression, binding, false, true) {
					return true
				}
			}
		}
	}
	return false
}

// alwaysLeaves says whether a statement never runs on to the one after it, told by how it ends.
func alwaysLeaves(statement *ast.Node) bool {
	last := statement
	if statement.Kind == ast.KindBlock {
		if len(statement.Statements()) == 0 {
			return false
		}
		last = statement.Statements()[len(statement.Statements())-1]
	}
	switch last.Kind {
	case ast.KindReturnStatement, ast.KindThrowStatement, ast.KindBreakStatement, ast.KindContinueStatement:
		return true
	}
	return false
}

// answers says whether a condition that comes out as outcome says a binding was asked and is a Date. A condition kept
// in a const is followed to what it was given, once, where followsConst allows.
func (asked *askedDate) answers(condition *ast.Node, binding *ast.Symbol, outcome bool, followsConst bool) bool {
	expression := ast.SkipParentheses(condition)
	switch expression.Kind {
	case ast.KindPrefixUnaryExpression:
		return expression.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken &&
			asked.answers(expression.AsPrefixUnaryExpression().Operand, binding, !outcome, followsConst)
	case ast.KindBinaryExpression:
		sides := expression.AsBinaryExpression()
		if sides.OperatorToken.Kind == ast.KindAmpersandAmpersandToken && outcome ||
			sides.OperatorToken.Kind == ast.KindBarBarToken && !outcome {
			return asked.answers(sides.Left, binding, outcome, followsConst) ||
				asked.answers(sides.Right, binding, outcome, followsConst)
		}
		value := asked.valueAsked(expression)
		return outcome && value != nil && asked.ruleContext.TypeChecker.GetSymbolAtLocation(value) == binding
	case ast.KindIdentifier:
		symbol := asked.ruleContext.TypeChecker.GetSymbolAtLocation(expression)
		if !followsConst || symbol == nil || symbol.ValueDeclaration() == nil {
			return false
		}
		kept := symbol.ValueDeclaration()
		return kept.Kind == ast.KindVariableDeclaration && ast.IsVarConst(kept) && kept.Initializer() != nil &&
			asked.answers(kept.Initializer(), binding, outcome, false)
	}
	return false
}

// isWritten says whether a binding may hold another value than the one it was asked about. It holds one value for good
// where this file declares it once, as a parameter, a `const` or a `let`, or a name taken out of one, and nothing in
// the file writes it. A `var` is one binding for every turn of a loop, so it is taken as written.
func (asked *askedDate) isWritten(binding *ast.Symbol) bool {
	written, known := asked.written[binding]
	if !known {
		written = !asked.isDeclaredOnce(binding) || asked.hasWrite(binding)
		asked.written[binding] = written
	}
	return written
}

// isDeclaredOnce says whether a binding has one declaration, in this file, that is a parameter's or a block's.
func (asked *askedDate) isDeclaredOnce(binding *ast.Symbol) bool {
	if len(binding.Declarations()) != 1 {
		return false
	}
	declaration := binding.Declarations()[0]
	return ast.GetSourceFileOfNode(declaration) == asked.ruleContext.SourceFile &&
		(ast.GetRootDeclaration(declaration).Kind == ast.KindParameter ||
			ast.GetCombinedNodeFlags(declaration)&ast.NodeFlagsBlockScoped != 0)
}

// hasWrite says whether anything in the file writes a binding, by its name or through a cast of it,
// `(value as unknown) = other`, which TypeScript allows and its narrowing doesn't see.
func (asked *askedDate) hasWrite(binding *ast.Symbol) bool {
	name := binding.Name()
	hasWrite := false
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node.Text() == name {
			target := node
			for ast.IsOuterExpression(target.Parent, valueKeepers) {
				target = target.Parent
			}
			hasWrite = ast.IsAssignmentTarget(target) &&
				reference.ReadSymbol(asked.ruleContext.TypeChecker, node) == binding
		}
		return hasWrite || node.ForEachChild(visit)
	}
	asked.ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return hasWrite
}

// isTypeQuestion says whether the global Date's name, written as a type, is only what a type is asked against: the
// `extends` of a conditional type, alone or in a union, or a member of an alias used for nothing else (isAskingAlias).
func (asked *askedDate) isTypeQuestion(name *ast.Node) bool {
	written := name
	if written.Parent.Kind == ast.KindQualifiedName && written.Parent.AsQualifiedName().Right == written {
		written = written.Parent
	}
	if written.Parent.Kind != ast.KindTypeReference {
		return false
	}
	member := outermostUnion(written.Parent)
	return isExtendsOfConditional(member) ||
		member.Parent.Kind == ast.KindTypeAliasDeclaration && asked.isAskingAlias(member.Parent)
}

// outermostUnion is the union a written type is a member of, through any parentheses and unions around it, and the type
// itself where it is alone.
func outermostUnion(typeNode *ast.Node) *ast.Node {
	outer := typeNode
	for outer.Parent.Kind == ast.KindUnionType || outer.Parent.Kind == ast.KindParenthesizedType {
		outer = outer.Parent
	}
	return outer
}

// isExtendsOfConditional says whether a written type is what a conditional type asks against.
func isExtendsOfConditional(typeNode *ast.Node) bool {
	return typeNode.Parent.Kind == ast.KindConditionalType &&
		typeNode.Parent.AsConditionalTypeNode().ExtendsType == typeNode
}

// isAskingAlias says whether a type alias is used for asking alone: every reference to it in the file, and there is
// one, is the `extends` of a conditional type, alone or in a union. Only this file may read it, so it is one a module
// declares at its top and doesn't export: a script's and a declaration file's are read from anywhere.
func (asked *askedDate) isAskingAlias(alias *ast.Node) bool {
	sourceFile := asked.ruleContext.SourceFile
	if alias.Parent.Kind != ast.KindSourceFile || !ast.IsExternalModule(sourceFile) || sourceFile.IsDeclarationFile ||
		ast.HasSyntacticModifier(alias, ast.ModifierFlagsExport) {
		return false
	}
	symbol := asked.ruleContext.TypeChecker.GetSymbolAtLocation(alias.Name())
	isAsking, known := asked.aliases[symbol]
	if known {
		return isAsking
	}
	references, others := 0, 0
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node != alias.Name() && node.Text() == alias.Name().Text() &&
			reference.ReadSymbol(asked.ruleContext.TypeChecker, node) == symbol {
			references++
			if node.Parent.Kind != ast.KindTypeReference || !isExtendsOfConditional(outermostUnion(node.Parent)) {
				others++
			}
		}
		return others > 0 || node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	isAsking = references > 0 && others == 0
	asked.aliases[symbol] = isAsking
	return isAsking
}
