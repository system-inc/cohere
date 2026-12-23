package react

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	utilsreact "github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// hookValueKinds computes value kinds inside one compilation root, the lattice `hook_value_kind.go`
// describes, answering each binding question through the checker.
type hookValueKinds struct {
	ruleContext rule.Context
	root        *ast.Node
	bySymbol    map[*ast.Symbol]hookValueKind
	resolving   map[*ast.Symbol]bool
}

func newHookValueKinds(ruleContext rule.Context, root *ast.Node) *hookValueKinds {
	return &hookValueKinds{
		ruleContext: ruleContext,
		root:        root,
		bySymbol:    map[*ast.Symbol]hookValueKind{},
		resolving:   map[*ast.Symbol]bool{},
	}
}

// expressionKind is the kind of the value an expression produces.
func (kinds *hookValueKinds) expressionKind(expression *ast.Node) hookValueKind {
	if expression == nil {
		return hookValueLocal
	}
	switch expression.Kind {
	case ast.KindParenthesizedExpression:
		return kinds.expressionKind(expression.AsParenthesizedExpression().Expression)

	case ast.KindNonNullExpression:
		return kinds.expressionKind(expression.AsNonNullExpression().Expression)

	case ast.KindIdentifier:
		return kinds.identifierKind(expression)

	case ast.KindPropertyAccessExpression:
		access := expression.AsPropertyAccessExpression()
		name := access.Name()
		hookNamed := name != nil && name.Kind == ast.KindIdentifier && utilsreact.IsCompilerHookName(name.Text())
		return propertyLoadKind(kinds.expressionKind(access.Expression), hookNamed)

	case ast.KindElementAccessExpression:
		access := expression.AsElementAccessExpression()
		object := kinds.expressionKind(access.Expression)
		argument := ast.SkipParentheses(access.ArgumentExpression)
		// A string or number key lowers to the same property load a dot does, measured:
		// `props["useValue"]()` reports. Any other key is a computed load, which keeps the object's
		// kind, so `Hooks[key]()` on a namespace is Global and quiet.
		if argument != nil && argument.Kind == ast.KindStringLiteral {
			return propertyLoadKind(object, utilsreact.IsCompilerHookName(argument.Text()))
		}
		if argument != nil && argument.Kind == ast.KindNumericLiteral {
			return propertyLoadKind(object, false)
		}
		return joinHookValueKinds(hookValueLocal, object)

	case ast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()
		return joinHookValueKinds(
			kinds.expressionKind(conditional.WhenTrue),
			kinds.expressionKind(conditional.WhenFalse),
		)

	case ast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindAmpersandAmpersandToken, ast.KindBarBarToken, ast.KindQuestionQuestionToken:
			return joinHookValueKinds(kinds.expressionKind(binary.Left), kinds.expressionKind(binary.Right))
		case ast.KindCommaToken:
			return kinds.expressionKind(binary.Right)
		}
	}
	return hookValueLocal
}

// identifierKind is the kind of a read of a name.
func (kinds *hookValueKinds) identifierKind(identifier *ast.Node) hookValueKind {
	hookNamed := utilsreact.IsCompilerHookName(identifier.Text())
	symbol := kinds.ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if !kinds.declaredInsideRoot(symbol) {
		// Upstream's `LoadGlobal`: an import, a module binding, a runtime global or a name declared
		// nowhere. One named like a Hook is typed as a custom Hook, everything else is Global.
		if hookNamed {
			return hookValueKnownHook
		}
		return hookValueGlobal
	}
	stored := kinds.symbolKind(symbol)
	if hookNamed {
		return joinHookValueKinds(stored, hookValuePotentialHook)
	}
	return stored
}

// declaredInsideRoot reports whether a symbol has a declaration inside the compilation root, which
// is what makes it a local rather than something the compiler loads as a global. The root is this file's, so only this
// file's declarations are read.
func (kinds *hookValueKinds) declaredInsideRoot(symbol *ast.Symbol) bool {
	for _, declaration := range rule.DeclarationsIn(kinds.ruleContext.SourceFile, symbol) {
		if declarationIsInsideRoot(declaration, kinds.root) {
			return true
		}
	}
	return false
}

// symbolKind is the join of every value a local binding is given inside the root.
//
// The answer is kept for the root. While it is being computed the symbol is marked, so a binding
// that reaches itself through another (`let a = b; b = a`) ends at Local instead of looping.
func (kinds *hookValueKinds) symbolKind(symbol *ast.Symbol) hookValueKind {
	if kind, known := kinds.bySymbol[symbol]; known {
		return kind
	}
	if kinds.resolving[symbol] {
		return hookValueLocal
	}
	kinds.resolving[symbol] = true

	kind := hookValueLocal
	reassignable := false
	for _, declaration := range rule.DeclarationsIn(kinds.ruleContext.SourceFile, symbol) {
		if !declarationIsInsideRoot(declaration, kinds.root) {
			continue
		}
		switch declaration.Kind {
		case ast.KindVariableDeclaration:
			kind = joinHookValueKinds(kind, kinds.expressionKind(declaration.AsVariableDeclaration().Initializer))
			reassignable = reassignable || !isConstBinding(declaration)
		case ast.KindBindingElement:
			kind = joinHookValueKinds(kind, kinds.bindingElementKind(declaration))
			reassignable = reassignable || !isConstBinding(declaration)
		case ast.KindParameter:
			reassignable = true
		}
	}
	// A `const` is never assigned, so the walk for assignments is skipped for one. That is a saving,
	// not a verdict: the walk would find nothing.
	if reassignable {
		kind = joinHookValueKinds(kind, kinds.assignedKind(symbol))
	}

	delete(kinds.resolving, symbol)
	kinds.bySymbol[symbol] = kind
	return kind
}

// isConstBinding reports whether a variable declaration or a binding element inside one is `const`.
func isConstBinding(declaration *ast.Node) bool {
	return ast.GetCombinedNodeFlags(declaration)&ast.NodeFlagsBlockScoped == ast.NodeFlagsConst
}

// bindingElementKind is the kind of one name a destructuring pattern binds.
func (kinds *hookValueKinds) bindingElementKind(element *ast.Node) hookValueKind {
	name := element.AsBindingElement().Name()
	hookNamed := name != nil && name.Kind == ast.KindIdentifier && utilsreact.IsCompilerHookName(name.Text())
	return destructureKind(kinds.patternSourceKind(element.Parent), hookNamed)
}

// patternSourceKind is the kind of the object a destructuring pattern takes apart.
//
// A nested pattern takes apart an unnamed temporary upstream, so the step into it is a destructure
// with no Hook name. A parameter, a `for...of` head and a catch binding hold a Local.
func (kinds *hookValueKinds) patternSourceKind(pattern *ast.Node) hookValueKind {
	if pattern == nil || pattern.Parent == nil {
		return hookValueLocal
	}
	container := pattern.Parent
	switch container.Kind {
	case ast.KindVariableDeclaration:
		return kinds.expressionKind(container.AsVariableDeclaration().Initializer)
	case ast.KindBindingElement:
		return destructureKind(kinds.patternSourceKind(container.Parent), false)
	}
	return hookValueLocal
}

// assignedKind is the join of every value assigned to a binding in the root's own body.
//
// A nested function's assignment is left out, as upstream leaves it out: the root's validation never
// visits a nested function's stores. The name is compared before the checker is asked, since most
// assignments in a component are to something else.
func (kinds *hookValueKinds) assignedKind(symbol *ast.Symbol) hookValueKind {
	body := utilsreact.FunctionBody(kinds.root)
	if body == nil {
		return hookValueLocal
	}
	name := symbol.Name()
	kind := hookValueLocal
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		if ast.IsFunctionLike(node) {
			return false
		}
		if node.Kind == ast.KindBinaryExpression {
			binary := node.AsBinaryExpression()
			target := ast.SkipParentheses(binary.Left)
			if isValueAssignment(binary.OperatorToken.Kind) && target.Kind == ast.KindIdentifier &&
				target.Text() == name && kinds.ruleContext.TypeChecker.GetSymbolAtLocation(target) == symbol {
				kind = joinHookValueKinds(kind, kinds.expressionKind(binary.Right))
			}
		}
		node.ForEachChild(walk)
		return false
	}
	body.ForEachChild(walk)
	return kind
}

// isValueAssignment reports the assignment operators that can leave the right side's value in the
// binding. Arithmetic and bitwise compound assignments produce a number or a string, which is Local.
func isValueAssignment(operator ast.Kind) bool {
	switch operator {
	case ast.KindEqualsToken, ast.KindBarBarEqualsToken, ast.KindAmpersandAmpersandEqualsToken,
		ast.KindQuestionQuestionEqualsToken:
		return true
	}
	return false
}
