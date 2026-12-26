package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// What React holds between renders, `const [cart, setCart] = useState(...)`, is React's to change by its setter. A
// helper handed that value changes it behind React's back, so nothing redraws, and the call that hands it over is
// reported, as one is that hands over what the calling function's own caller has.

// callerDataMutationMayHoldState says whether a file names one of React's hooks that hold state, as an import of one
// does, whatever it calls it. A file that names neither costs nothing more.
func callerDataMutationMayHoldState(ruleContext rule.Context) bool {
	return strings.Contains(ruleContext.SourceFile.Text(), "useState") ||
		strings.Contains(ruleContext.SourceFile.Text(), "useReducer")
}

// callerDataMutationIsStateCall says whether a call gives a component a value of React's to show and never to change:
// a call of React's own `useState` or `useReducer`, by import, whose setter is taken along with the value, where the
// value is a plain object, a list, a Set or a Map. With no setter, `const [client] = useState(() => new Client())`
// keeps one object for the component's life, and an object of a class changes itself by its own methods.
func callerDataMutationIsStateCall(ruleContext rule.Context, program rule.Program, call *ast.Node) bool {
	const erased = ast.OEKParentheses | ast.OEKAssertions
	value := call
	for ast.IsOuterExpression(value.Parent, erased) {
		value = value.Parent
	}
	if value.Parent.Kind != ast.KindVariableDeclaration ||
		value.Parent.Name().Kind != ast.KindArrayBindingPattern {
		return false
	}
	taken := value.Parent.Name().Elements()
	if len(taken) < 2 || taken[1].Name() == nil {
		return false
	}
	switch rule.ExportNameIn(ruleContext.TypeChecker, call.Expression(), "react") {
	case "useState", "useReducer":
		pair := ruleContext.TypeChecker.GetTypeAtLocation(call)
		state := checker.CheckerGetPropertyOfType(ruleContext.TypeChecker, pair, "0")
		return state != nil &&
			callerDataMutationIsPlainData(ruleContext, program, ruleContext.TypeChecker.GetTypeOfSymbol(state))
	}
	return false
}

// callerDataMutationStateUpdated is the `useState` call whose state a function's parameter takes, where the function is
// handed to that state's setter, `setCart((cart) => ...)`. Nil for any other parameter. What a reducer's `dispatch` is
// handed is an action and no state.
func callerDataMutationStateUpdated(ruleContext rule.Context, parameter *ast.Node) *ast.Node {
	function := parameter.Parent
	call := ast.WalkUpParenthesizedExpressions(function.Parent)
	if call == nil || call.Kind != ast.KindCallExpression || len(call.Arguments()) == 0 ||
		ast.SkipParentheses(call.Arguments()[0]) != function || function.Parameters()[0] != parameter {
		return nil
	}
	setter := ast.SkipParentheses(call.Expression())
	if setter.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(setter)
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		if declaration.Kind != ast.KindBindingElement || declaration.Parent.Kind != ast.KindArrayBindingPattern ||
			slices.Index(declaration.Parent.Elements(), declaration) != 1 ||
			declaration.Parent.Parent.Kind != ast.KindVariableDeclaration ||
			declaration.Parent.Parent.Initializer() == nil {
			continue
		}
		hook := ast.SkipOuterExpressions(
			declaration.Parent.Parent.Initializer(),
			ast.OEKParentheses|ast.OEKAssertions,
		)
		if hook.Kind == ast.KindCallExpression &&
			rule.ExportNameIn(ruleContext.TypeChecker, hook.Expression(), "react") == "useState" {
			return hook
		}
	}
	return nil
}

// callerDataMutationIsPlainData says whether a type is of plain objects, lists and the language's own Sets and Maps,
// `null` and other values that can't be changed aside: no object of a class, one that extends a Set among them, no
// function, and nothing else that the language, a host or a package declares, such as a Date.
func callerDataMutationIsPlainData(ruleContext rule.Context, program rule.Program, given *checker.Type) bool {
	isDeclaredElsewhere := func(symbol *ast.Symbol) bool {
		isCollection := (symbol.Name() == "Set" || symbol.Name() == "Map") &&
			rule.IsSymbolFromDefaultLibrary(program, symbol)
		return symbol.Flags()&ast.SymbolFlagsInterface != 0 && !rule.IsDeclaredInASourceFile(symbol) && !isCollection
	}
	isPlain := false
	for part := range type_checking.UnionTypePartsSequence(given) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsPrimitive) {
			continue
		}
		if !checker.CheckerIsArrayOrTupleType(ruleContext.TypeChecker, part) {
			symbol := checker.SymbolOfType(part)
			if !type_checking.IsTypeFlagSet(part, checker.TypeFlagsObject|checker.TypeFlagsIntersection) ||
				len(type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, part)) != 0 ||
				symbol != nil && (symbol.Flags()&ast.SymbolFlagsClass != 0 || isDeclaredElsewhere(symbol)) {
				return false
			}
		}
		isPlain = true
	}
	return isPlain
}
