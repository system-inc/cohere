// Package unread_value answers whether a function may give back a value nobody reads (#f3b03hs).
//
// Where the type says nobody reads it, `() => save()` is the statement `save();` in fewer characters. So a function's
// short body is left alone where cohere leaves that statement alone, and `(item) => item.valid` is reported, since the
// statement does nothing. A call is still reported where its value may be missed: a promise, or what may be one, a
// function nobody calls, a generator nobody starts, and the answer to a question.
//
// Three rules ask it, `strict-void-return`, `no-confusing-void-expression` and `no-promise-executor-return`, so they
// agree about one place. It goes by the declared type: `=> void` says that nobody promises to read the value, and a
// function that reads it all the same is not seen.
package unread_value

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// IsStatement is whether body, the short body of a function whose value nobody reads, is left alone as the statement it
// stands for. Of `ready && start()` and `ready ? start() : stop()` the parts that run last are judged.
func IsStatement(ruleContext rule.Context, program rule.Program, body *ast.Node) bool {
	expression := ast.SkipOuterExpressions(body, ast.OEKParentheses|ast.OEKAssertions)
	switch {
	case ast.IsConditionalExpression(expression):
		conditional := expression.AsConditionalExpression()
		return IsStatement(ruleContext, program, conditional.WhenTrue) &&
			IsStatement(ruleContext, program, conditional.WhenFalse)
	case ast.IsBinaryExpression(expression) &&
		ast.IsLogicalOrCoalescingBinaryOperator(expression.AsBinaryExpression().OperatorToken.Kind):
		return IsStatement(ruleContext, program, expression.AsBinaryExpression().Right)
	case ast.IsCallExpression(expression):
		return !IsPureLibraryCall(ruleContext, program, expression) &&
			isCallLeftAlone(ruleContext, expression.Expression(), ruleContext.TypeChecker.GetTypeAtLocation(expression))
	case ast.IsNewExpression(expression):
		// `new Panel()` for its effects alone is `no-new`'s to report.
		return false
	}
	// `kept = load()` keeps the promise it's given, so an assignment loses nothing whatever its value is.
	return !DoesNothing(expression, Tolerance{})
}

// IsStatementByName is IsStatement for a function given by name, `later(save)`, which stands for the call `save()`.
func IsStatementByName(ruleContext rule.Context, named *ast.Node) bool {
	if !ast.IsIdentifier(named) && !ast.IsPropertyAccessExpression(named) {
		return false
	}
	signatures := type_checking.CollectAllCallSignatures(
		ruleContext.TypeChecker, ruleContext.TypeChecker.GetTypeAtLocation(named))
	for _, signature := range signatures {
		given := ruleContext.TypeChecker.GetReturnTypeOfSignature(signature)
		if !isCallLeftAlone(ruleContext, named, given) {
			return false
		}
	}
	return len(signatures) > 0
}

// MayBePromise is whether given is a promise or a list of them, as `names.map(save)` gives where `save` is async, or a
// type that doesn't say whether it is a promise: `any`, `unknown`, a type parameter. One nobody waits for is another
// question than a value nobody reads.
func MayBePromise(typeChecker *checker.Checker, node *ast.Node, given *checker.Type) bool {
	isThenable := func(item *checker.Type) bool { return type_checking.IsThenableType(typeChecker, node, item) }
	if given == nil || type_checking.ListHolds(typeChecker, given, isThenable) {
		return true
	}
	for part := range type_checking.UnionTypePartsSequence(given) {
		if type_checking.IsTypeFlagSet(part,
			checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsInstantiable) || isThenable(part) {
			return true
		}
	}
	return false
}

// isCallLeftAlone is whether a call of callee that gives back given may stand alone.
func isCallLeftAlone(ruleContext rule.Context, callee *ast.Node, given *checker.Type) bool {
	if MayBePromise(ruleContext.TypeChecker, callee, given) {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(given) {
		if isUncalledFunction(ruleContext, callee, part) || isUnstartedGenerator(part) {
			return false
		}
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsBooleanLike) && isQuestion(ruleContext, callee) {
			return false
		}
	}
	return true
}

// isUncalledFunction is whether given is a function the call made, `() => selectPlan(id)` where `selectPlan` gives back
// the handler. One that hands back what it was called on, as `mock.mockClear()` does, made none.
func isUncalledFunction(ruleContext rule.Context, callee *ast.Node, given *checker.Type) bool {
	if len(ruleContext.TypeChecker.GetSignaturesOfType(given, checker.SignatureKindCall)) == 0 {
		return false
	}
	return !ast.IsPropertyAccessExpression(callee) ||
		ruleContext.TypeChecker.GetTypeAtLocation(callee.Expression()) != given
}

// isUnstartedGenerator is whether given is what calling a `function*` gives back, which has run none of its body.
func isUnstartedGenerator(given *checker.Type) bool {
	symbol := checker.SymbolOfType(given)
	return symbol != nil && (symbol.Name() == "Generator" || symbol.Name() == "AsyncGenerator") &&
		rule.IsDeclaredOnlyInDeclarationFiles(symbol)
}

// isQuestion is whether a call of callee that gives back a boolean is made for the answer. The project's own function
// is taken to be: whoever writes one that answers yes or no wants it read. A library's is only where its name asks,
// since `emitter.emit()`, `response.write()` and `seen.delete()` do something and say how it went by the way.
func isQuestion(ruleContext rule.Context, callee *ast.Node) bool {
	name := callee
	if ast.IsPropertyAccessExpression(callee) {
		name = callee.Name()
	}
	if !ast.IsIdentifier(name) {
		return true
	}
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, name)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = ruleContext.TypeChecker.GetAliasedSymbol(symbol)
	}
	return !rule.IsDeclaredOnlyInDeclarationFiles(symbol) || asksByName(name.Text())
}

// askingMethods are the names, beside those that begin with is, has or can, by which libraries ask and change nothing.
// One missing here lets a lost answer pass, where one missing from a list of names that change something would report
// ordinary code. `reportValidity` is left out, since it's called for the message it shows.
var askingMethods = map[string]bool{
	"checkValidity": true, "confirm": true, "contains": true, "endsWith": true, "equals": true, "every": true,
	"existsSync": true, "includes": true, "matches": true, "some": true, "startsWith": true, "test": true,
	"timingSafeEqual": true,
}

func asksByName(name string) bool {
	if askingMethods[name] {
		return true
	}
	for _, opening := range []string{"is", "has", "can"} {
		if rest, opens := strings.CutPrefix(name, opening); opens {
			next, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || unicode.IsUpper(next)
		}
	}
	return false
}
