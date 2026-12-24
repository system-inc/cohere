package next_configuration

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A configuration that is a function, or that one makes. Next calls next.config's default export when it is a function
// and awaits what it has either way (normalizeConfig in next/dist/server/config-shared.js, Next 16.5), so what the
// configuration holds is what the function returns. The reader follows one that can return only one thing.

// configurationPlace is what becomes of a value where next.config holds it, which decides what a function or a promise
// is worth there.
type configurationPlace int

const (
	// heldPlace is a value nothing calls or awaits: what a spread spreads, or what a key holds. A promise there holds
	// none of the keys of the object it resolves to.
	heldPlace configurationPlace = iota

	// awaitedPlace is a value that is awaited and not called: what the default export's function returns.
	awaitedPlace

	// defaultExportPlace is next.config's default export, which Next calls when it is a function, and awaits.
	defaultExportPlace
)

// returnedObject is the object literal a function returns, for a function called where place holds its answer, or why
// it isn't one the syntax settles.
func returnedObject(
	program rule.Program,
	reading *reactCompilerReading,
	function *ast.Node,
	place configurationPlace,
	depth int,
) (*ast.Node, string) {
	returned, returnedReason := returnedValue(program, function)
	if returnedReason != "" {
		return nil, returnedReason
	}
	// Where the function was called decides what becomes of its answer. Next calls the default export once and awaits
	// what it returns, so a function in that answer is never called. An async function is read only where its promise
	// is awaited, and what it returns is awaited with it.
	returnedPlace := place
	if place == defaultExportPlace {
		returnedPlace = awaitedPlace
	}
	return objectOf(program, reading, returned, returnedPlace, depth+1)
}

// calledObject is the object literal a call returns, or why it isn't one the syntax settles.
func calledObject(
	program rule.Program,
	reading *reactCompilerReading,
	call *ast.Node,
	place configurationPlace,
	depth int,
) (*ast.Node, string) {
	function := ast.SkipOuterExpressions(call.Expression(), ast.OEKAll)
	followed := depth
	for function.Kind == ast.KindIdentifier {
		if followed > maximumDepth {
			return nil, tooDeep(program, function)
		}
		bound, boundReason := bindingValue(program, reading, function, followed)
		if boundReason != "" {
			return nil, "is made by a call, and " + boundReason
		}
		function = ast.SkipOuterExpressions(bound, ast.OEKAll)
		followed++
	}
	if !isFunction(function) {
		return nil, "is computed at " + location(program, call)
	}
	if place == heldPlace && ast.HasSyntacticModifier(function, ast.ModifierFlagsAsync) {
		return nil, "is the promise of an async function at " + location(program, call) + ", which nothing awaits there"
	}
	return returnedObject(program, reading, function, place, followed)
}

// returnedValue is the expression a function returns, when it can return only one: an arrow's own expression, or what
// the body's last statement returns, with no other return anywhere in it. A statement before that one may throw or
// loop, and still can't choose what is returned.
func returnedValue(program rule.Program, function *ast.Node) (*ast.Node, string) {
	if isGenerator(function) {
		return nil, "comes from a generator at " + location(program, function) + ", which returns no configuration"
	}
	body := function.Body()
	if body == nil {
		return nil, "comes from a function with no body at " + location(program, function)
	}
	if body.Kind != ast.KindBlock {
		return body, ""
	}
	returns := []*ast.Node(nil)
	ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
		returns = append(returns, statement)
		return false
	})
	if len(returns) == 0 {
		return nil, "comes from a function that returns nothing at " + location(program, function)
	}
	if len(returns) > 1 {
		return nil, "comes from a function that returns in more than one place, the second at " +
			location(program, returns[1])
	}
	statements := body.Statements()
	if statements[len(statements)-1] != returns[0] {
		return nil, "comes from a function whose return at " + location(program, returns[0]) +
			" is not its last statement, so it may not be reached"
	}
	if returns[0].Expression() == nil {
		return nil, "comes from a function that returns nothing at " + location(program, returns[0])
	}
	return returns[0].Expression(), ""
}

// isFunction says whether a node is a function the reader can read the answer of.
func isFunction(node *ast.Node) bool {
	return node.Kind == ast.KindFunctionDeclaration || ast.IsFunctionExpressionOrArrowFunction(node)
}

// isGenerator says whether a function is a generator, whose call returns an iterator and not what its body returns.
func isGenerator(function *ast.Node) bool {
	switch function.Kind {
	case ast.KindFunctionDeclaration:
		return function.AsFunctionDeclaration().AsteriskToken != nil
	case ast.KindFunctionExpression:
		return function.AsFunctionExpression().AsteriskToken != nil
	}
	return false
}

// tooDeep is the reason a read gives up at node, having followed as many names, calls and spreads as it follows.
func tooDeep(program rule.Program, node *ast.Node) string {
	return "follows too many names and calls to read, as one that leads back to itself does, at " +
		location(program, node)
}

// localBinding finds what a name inside a function is when the function, or a block or function around the name,
// declares it, so the name is never taken for the module's. The first scope outward that declares it as a value
// decides. It returns the value of a `const` of a function's own body, a reason for any other declaration, a parameter
// among them, and false when no scope inside the module declares it.
func localBinding(program rule.Program, identifier *ast.Node) (value *ast.Node, reason string, isLocal bool) {
	name := identifier.Text()
	for scope := identifier.Parent; scope != nil && scope.Kind != ast.KindSourceFile; scope = scope.Parent {
		var declaration *ast.Node
		// Locals, not ast.GetLocals, which creates a missing table: a write to a node another worker's checker may be
		// resolving names through.
		if symbol := scope.Locals().Get(name); symbol != nil &&
			symbol.Flags()&(ast.SymbolFlagsValue|ast.SymbolFlagsAlias) != 0 {
			declaration = symbol.Declarations()[0]
		} else if (scope.Kind == ast.KindFunctionExpression || scope.Kind == ast.KindClassExpression) &&
			scope.Name() != nil && scope.Name().Text() == name {
			// An expression's own name is bound inside it alone, and the binder keeps it in no table.
			declaration = scope
		}
		if declaration == nil {
			continue
		}
		if isBodyConstant(declaration, scope) {
			return declaration.Initializer(), "", true
		}
		return nil, name + " is declared inside a function at " + location(program, declaration) +
			", and is no const of its body that cohere can read", true
	}
	return nil, "", false
}

// isBodyConstant says whether a declaration is a `const` with a value, bound to one name, among the statements of
// function's own body, each of which has run by the time the last one returns.
func isBodyConstant(declaration *ast.Node, function *ast.Node) bool {
	if declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) ||
		declaration.Name().Kind != ast.KindIdentifier || declaration.Initializer() == nil {
		return false
	}
	statement := declaration.Parent.Parent
	return statement.Kind == ast.KindVariableStatement && isFunction(function) && statement.Parent == function.Body()
}

// handedOn is the first place a function might reach the object a name holds by another name, through which it could
// change it unseen. Every read of the name in a function around identifier counts, but identifier itself, whose holder
// the reader is following and checks in its turn, and a read that only places the object in what the function returns
// (isPlacedIn), which nothing changes before Next has it. Nil when there is none, or when identifier is in no function.
// Matched by name, as writeOf is, so a same-named binding in an inner scope counts too, which can only turn an answer
// Undecided.
func handedOn(identifier *ast.Node) *ast.Node {
	name := identifier.Text()
	for function := identifier.Parent; function != nil; function = function.Parent {
		if !isFunction(function) || function.Body() == nil {
			continue
		}
		answer := function.Body()
		if answer.Kind == ast.KindBlock {
			statements := answer.Statements()
			answer = statements[len(statements)-1]
		}
		var handed *ast.Node
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindIdentifier && node.Text() == name && node != identifier && readsBinding(node) &&
				!isPlacedIn(node, answer) {
				handed = node
				return true
			}
			return node.ForEachChild(visit)
		}
		if visit(function.Body()) {
			return handed
		}
	}
	return nil
}

// readsBinding says whether an identifier reads a binding's value, rather than declaring one, naming a type, or naming
// a member of an object, as `reactCompiler` does in `settings.reactCompiler` and in `{ reactCompiler: true }`. Alone
// between braces it does both.
func readsBinding(identifier *ast.Node) bool {
	parent := identifier.Parent
	if parent.Kind == ast.KindShorthandPropertyAssignment {
		return true
	}
	return !ast.IsDeclarationName(identifier) && !ast.IsPartOfTypeNode(identifier) &&
		(parent.Kind != ast.KindPropertyAccessExpression || parent.Name() != identifier)
}

// isPlacedIn says whether a read does no more than place what it reads, or a member of it, in answer, what a function
// returns: through object and array literals, spreads, conditions and member accesses alone. A read under anything
// else, a function or an assignment among them, might keep the object to change it.
func isPlacedIn(read *ast.Node, answer *ast.Node) bool {
	for node := read; node != nil; node = node.Parent {
		switch node.Kind {
		case ast.KindIdentifier, ast.KindObjectLiteralExpression, ast.KindArrayLiteralExpression,
			ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment, ast.KindSpreadAssignment,
			ast.KindSpreadElement, ast.KindConditionalExpression, ast.KindPropertyAccessExpression,
			ast.KindElementAccessExpression, ast.KindParenthesizedExpression, ast.KindAsExpression,
			ast.KindSatisfiesExpression, ast.KindNonNullExpression, ast.KindReturnStatement:
		default:
			return false
		}
		if node == answer {
			return true
		}
	}
	return false
}

// canBeChanged says whether what an expression evaluates to could be changed through another name for it: anything but
// a string, `true`, `false`, or a function, of which the reader reads only what it returns.
func canBeChanged(value *ast.Node) bool {
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return false
	}
	return !isFunction(written)
}
