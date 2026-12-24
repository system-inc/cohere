package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/policy"
)

// timeValueReader reads from a declaration's own value whether the number of time it holds is a moment or a span,
// which its name may not say. handles tells the platform's clock from one of the program's own.
type timeValueReader struct {
	handles timerHandles
}

// kindOf is the kind of time the value a declaration starts from shows it holds, and "" for a value that shows none.
// `loadTime = performance.now() - startedAt` takes one moment from another, which is a span, and
// `startTime = Date.now()` reads the clock, which is a moment.
//
// `Date.now() - windowTime` shows neither, since what is taken from the moment may be a moment or a span.
// `performance.now()` alone shows neither: it counts from when the page began, so it is no Instant.
func (reader timeValueReader) kindOf(name *ast.Node) policy.TimeKind {
	value := reader.declaredValue(name)
	switch {
	case value == nil:
		return ""
	case value.Kind == ast.KindBinaryExpression:
		difference := value.AsBinaryExpression()
		if difference.OperatorToken.Kind == ast.KindMinusToken && reader.isMoment(difference.Left) &&
			reader.isMoment(difference.Right) {
			return policy.TimeKindDuration
		}
	case reader.isClockReading(value) && readsInstant(value):
		return policy.TimeKindInstant
	}
	return ""
}

// declaredValue is the value a declaration starts from, and nil for one that starts from nothing: what is written
// there, or what the const it names holds, as `loadTime` does in `return { loadTime }`.
func (reader timeValueReader) declaredValue(name *ast.Node) *ast.Node {
	declaration := namedDeclaration(name)
	typeChecker := reader.handles.ruleContext.TypeChecker
	if declaration.Kind == ast.KindShorthandPropertyAssignment {
		return reader.constValue(typeChecker.GetShorthandAssignmentValueSymbol(declaration))
	}
	initializer := declaredInitializer(name)
	if initializer == nil || initializer.Kind != ast.KindIdentifier {
		return initializer
	}
	return reader.constValue(typeChecker.GetSymbolAtLocation(initializer))
}

// constValue is what a const of this file holds, out of its parentheses, and nil for any other binding.
func (reader timeValueReader) constValue(symbol *ast.Symbol) *ast.Node {
	initializer := constInitializerInFile(reader.handles.ruleContext, symbol)
	if initializer == nil {
		return nil
	}
	return ast.SkipParentheses(initializer)
}

// isMoment reports a value that is a moment: a reading of the clock, a const of this file that holds one, or a name
// that says it is one, `startedAt`, with its unit or without.
func (reader timeValueReader) isMoment(operand *ast.Node) bool {
	value := ast.SkipParentheses(operand)
	if reader.isClockReading(value) {
		return true
	}
	name := value
	switch value.Kind {
	case ast.KindIdentifier:
		held := reader.constValue(reader.handles.ruleContext.TypeChecker.GetSymbolAtLocation(value))
		if held != nil && reader.isClockReading(held) {
			return true
		}
	case ast.KindPropertyAccessExpression:
		name = value.Name()
	default:
		return false
	}
	words, _ := timeNameWords(name.Text())
	word, isTime := timeWordOfWords(words)
	return isTime && word.Kind == policy.TimeKindInstant
}

// isClockReading reports a call that reads a moment as a number: `Date.now()`, `performance.now()` or a Date's
// getTime(), each the platform's own (timerHandles.isPlatforms).
func (reader timeValueReader) isClockReading(value *ast.Node) bool {
	if value.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipParentheses(value.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	method := callee.Name().Text()
	return (method == "now" || method == "getTime") && reader.handles.isPlatforms(callee)
}

// readsInstant reports a clock reading that counts from a fixed moment, `Date.now()` or a Date's getTime(), so the
// number it answers says which moment it is.
func readsInstant(reading *ast.Node) bool {
	callee := ast.SkipParentheses(reading.Expression())
	owner := functionNameNode(callee.Expression())
	return callee.Name().Text() == "getTime" || owner != nil && owner.Text() == "Date"
}
