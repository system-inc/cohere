package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * # A marked record only read where it is passed (#3b0v08n, form 3)
 *
 * A marked readonly record passed to a function is the caller's own object, and a property holding one is reached by
 * every holder of its type, so a write anywhere it goes reaches every later read of it as exact. `Readonly` keeps no
 * write through a call out, since tsc passes a readonly object wherever an object is wanted. So a parameter declaring
 * one is trusted only while every use of it reads it (onlyRead), and a pass on keeps that trust only into a callee
 * sealed the same way (sealed, passedOn), through every pass on of its own.
 *
 * Adamic's ruling names the record's acquisitions, not the uses of it; this is system_cohere_lint's rule for those
 * uses, form 1's shape, held until Adamic rules otherwise.
 */

// exactRecordSeal is one reading of whether marked records stay only read: the checker, and the parameters whose seal
// is being read further out (open), so a pass that comes back around ends.
type exactRecordSeal struct {
	typeChecker *checker.Checker
	open        map[*ast.Node]bool
}

// newExactRecordSeal is a reading with no parameter's seal open yet.
func newExactRecordSeal(typeChecker *checker.Checker) *exactRecordSeal {
	return &exactRecordSeal{typeChecker: typeChecker, open: map[*ast.Node]bool{}}
}

/*
 * onlyRead is whether every reference to a marked record parameter, symbol, in its function's body only reads it: the
 * object of an element read, neither written nor deleted (exactElementReadOf), an argument passed straight to another
 * marked record parameter that is sealed (passedOn), whose own acquisition judges its value type's fit
 * (exactMarkedRecordAcquired), a value put under a readonly property declaring one (exactPutUnderMarkedRecord), whose
 * every later use the property's only-read rule reads, one only inspected, compared or tested (exactInspectedOnly),
 * or the argument of lib's `Object.keys`, `Object.values` or `Object.entries` (exactReadByObjectReader). Any other
 * use, a pass to another call, `Object.assign` or `defineProperty`, an alias, a spread into it, refuses the trust for
 * the whole function, whatever its position. A closure that only reads keeps it; one that does anything else refuses
 * it, since it runs whenever it is called.
 */
func (seal *exactRecordSeal) onlyRead(body *ast.Node, symbol *ast.Symbol) bool {
	onlyRead := true
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if !onlyRead {
			return true
		}
		if node.Kind == ast.KindIdentifier && exactReferenceTo(seal.typeChecker, node, symbol) &&
			!exactElementReadOf(node) && !seal.passedOn(node) && !exactPutUnderMarkedRecord(seal.typeChecker, node) &&
			!exactInspectedOnly(node) && !exactReadByObjectReader(seal.typeChecker, node) {
			onlyRead = false
			return true
		}
		return node.ForEachChild(visit)
	}
	visit(body)
	return onlyRead
}

/*
 * sealed is whether a marked record parameter writes nothing into the record it is passed, through any road: the
 * parameter declares a marked record (exactMarkedRecordParameter), its function has a body, which a call naming a
 * function declaration runs (passedOn), and every use of it only reads (onlyRead), its every pass on going to a
 * parameter sealed in turn. A write of the parameter itself is a reference no read admits, so onlyRead refuses it too.
 * A parameter whose seal is already open is being read further out, and a pass back to it writes nothing the rest
 * doesn't.
 */
func (seal *exactRecordSeal) sealed(parameter *ast.Node) bool {
	if seal.open[parameter] {
		return true
	}
	function := parameter.Parent
	symbol := parameter.Symbol()
	if function == nil || function.Body() == nil || symbol == nil ||
		exactMarkedRecordParameter(seal.typeChecker, parameter) == nil {
		return false
	}
	seal.open[parameter] = true
	defer delete(seal.open, parameter)
	return seal.onlyRead(function.Body(), symbol)
}

// passedOn is whether a reference is an argument of a call, not spread, that names a function declaration by its own
// name, as exactResultCalled reads one, and passes it as a parameter declaring a marked record that is sealed
// (sealed). A method's body may be an override's, which can declare no marker and write, so a pass to one is no read.
func (seal *exactRecordSeal) passedOn(reference *ast.Node) bool {
	typeChecker := seal.typeChecker
	call := reference.Parent
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	position := slices.Index(call.Arguments(), reference)
	signature := typeChecker.GetResolvedSignature(call)
	if position < 0 || signature == nil || signature.Declaration() == nil {
		return false
	}
	// Only a function declaration's symbol is the one its bare name resolves to; a method is named through its
	// receiver, and a binding typed like a function is a symbol of its own.
	declaration := signature.Declaration()
	name := ast.SkipParentheses(call.Expression())
	if name.Kind == ast.KindPropertyAccessExpression &&
		isNamespaceImport(typeChecker, name.AsPropertyAccessExpression().Expression) {
		name = name.AsPropertyAccessExpression().Name()
	}
	symbol := typeChecker.GetSymbolAtLocation(name)
	if name.Kind != ast.KindIdentifier || symbol == nil || declaration.Symbol() == nil ||
		checker.SkipAlias(symbol, typeChecker) != declaration.Symbol() {
		return false
	}
	parameter, rest := exactParameterAt(declaration, position)
	return parameter != nil && !rest && seal.sealed(parameter)
}
