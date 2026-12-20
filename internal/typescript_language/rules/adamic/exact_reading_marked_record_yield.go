package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * # A marked record read through lib's Object readers (#3b0v08n, Adamic's ruling on 2b)
 *
 * `Object.keys`, `Object.values` and `Object.entries` of a marked readonly record write nothing to it, so passing the
 * record to one is a read (exactReadByObjectReader), for a parameter's only-read rule and a property's alike. The
 * array one returns is fresh and plain, and a write to it is one no record rule sees:
 *
 *     const values = Object.values(marked);
 *     values[0] = wide;
 *     strict(values[0]);     no longer the record's value
 *
 * So a value it yields is exact only when read straight off the call (exactYieldOf): an index on the call, a
 * `for...of` over it, a destructuring of it, and for an entry, its second slot read the same way. A const binding of
 * the array, or of an entry a `for...of` yields, counts too, while nothing writes, passes or captures it before the
 * read (exactYieldBindingUntouched), form 1's origin rule. Any other use of the array reads inexact.
 */

// The kinds of value a marked record's reader yields, as exactYieldOf names them.
const (
	yieldValues  = "values"
	yieldEntries = "entries"
	yieldEntry   = "entry"
	yieldValue   = "value"
)

// exactObjectReader is which of lib's readers a call is, `keys`, `values` or `entries` of the global `Object`, never a
// module's binding of that name, and its one argument, not spread. "" and nil for any other call.
func exactObjectReader(typeChecker *checker.Checker, call *ast.Node) (string, *ast.Node) {
	if call == nil || call.Kind != ast.KindCallExpression || len(call.Arguments()) != 1 ||
		call.Arguments()[0].Kind == ast.KindSpreadElement {
		return "", nil
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return "", nil
	}
	access := callee.AsPropertyAccessExpression()
	name := access.Name().Text()
	if name != "keys" && name != yieldValues && name != yieldEntries {
		return "", nil
	}
	object := ast.SkipParentheses(access.Expression)
	if object.Kind != ast.KindIdentifier {
		return "", nil
	}
	global := checker.GlobalsOfChecker(typeChecker).Get("Object")
	symbol := typeChecker.GetSymbolAtLocation(object)
	if global == nil || symbol == nil || checker.SkipAlias(symbol, typeChecker) != global {
		return "", nil
	}
	return name, call.Arguments()[0]
}

// exactReadByObjectReader is whether a reference, past parentheses, is the argument of lib's `Object.keys`,
// `Object.values` or `Object.entries` (exactObjectReader), which reads the record and writes nothing to it.
func exactReadByObjectReader(typeChecker *checker.Checker, reference *ast.Node) bool {
	outer := reference
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	name, argument := exactObjectReader(typeChecker, outer.Parent)
	return name != "" && argument == outer
}

// exactMarkedRecordYieldCall is which array a call returns from a marked record, a parameter held as one
// (exactMarkedRecordHeld) or a read off a property declaring one (exactMarkedRecordPropertyRead): yieldValues for
// `Object.values`, yieldEntries for `Object.entries`, "keys" for `Object.keys`, whose keys exactYieldOf reads as no
// value, and "" for any other call.
func exactMarkedRecordYieldCall(typeChecker *checker.Checker, call *ast.Node) string {
	name, argument := exactObjectReader(typeChecker, call)
	if name == "" {
		return ""
	}
	record := ast.SkipParentheses(argument)
	if record.Kind == ast.KindIdentifier &&
		exactMarkedRecordHeld(typeChecker, typeChecker.GetSymbolAtLocation(record)) ||
		exactMarkedRecordPropertyRead(typeChecker, record) {
		return name
	}
	return ""
}

// exactYieldOf is what expression, read at read, holds straight off a marked record's reader: yieldValues or
// yieldEntries for the array (exactMarkedRecordYieldCall, or a binding of it), yieldEntry for one entry, yieldValue for
// one of the record's values, and "" for anything else. An element read of the values is a value, of the entries an
// entry, and of an entry's second slot a value.
func exactYieldOf(typeChecker *checker.Checker, expression *ast.Node, read *ast.Node) string {
	node := ast.SkipParentheses(expression)
	switch node.Kind {
	case ast.KindCallExpression:
		return exactMarkedRecordYieldCall(typeChecker, node)
	case ast.KindElementAccessExpression:
		access := node.AsElementAccessExpression()
		switch exactYieldOf(typeChecker, access.Expression, read) {
		case yieldValues:
			return yieldValue
		case yieldEntries:
			return yieldEntry
		case yieldEntry:
			if argument := ast.SkipParentheses(access.ArgumentExpression); argument.Kind == ast.KindNumericLiteral &&
				argument.Text() == "1" {
				return yieldValue
			}
		}
	case ast.KindIdentifier:
		return exactYieldBinding(typeChecker, typeChecker.GetSymbolAtLocation(node), node, read)
	}
	return ""
}

// exactYieldBinding is what a const binding, symbol, named at reference and read at read, holds straight off a marked
// record's reader: a variable a `for...of` or an initializer gives one (exactYieldBound), or an element of an array
// pattern destructuring one (exactYieldElement). A binding of an array or an entry holds it only while nothing touches
// it before the read (exactYieldBindingUntouched).
func exactYieldBinding(typeChecker *checker.Checker, symbol *ast.Symbol, reference *ast.Node, read *ast.Node) string {
	if symbol == nil {
		return ""
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return ""
	}
	var held string
	switch declaration.Kind {
	case ast.KindVariableDeclaration:
		if declaration.Name().Kind != ast.KindIdentifier || declaration.Type() != nil {
			return ""
		}
		held = exactYieldBound(typeChecker, declaration, read)
	case ast.KindBindingElement:
		held = exactYieldElement(typeChecker, declaration, read)
	}
	if held == "" || held == yieldValue {
		return held
	}
	if !exactYieldBindingUntouched(typeChecker, symbol, declaration, reference, read, held) {
		return ""
	}
	return held
}

// exactYieldBound is what a const variable declaration binds from a marked record's reader: for a `for...of` (never
// `for await`) over the values a value and over the entries an entry, and for an initializer whatever it holds
// (exactYieldOf). "" for `let`, `var` and anything else.
func exactYieldBound(typeChecker *checker.Checker, declaration *ast.Node, read *ast.Node) string {
	if !ast.IsVarConst(declaration) {
		return ""
	}
	if initializer := declaration.Initializer(); initializer != nil {
		return exactYieldOf(typeChecker, initializer, read)
	}
	list := declaration.Parent
	if list == nil || list.Parent == nil || list.Parent.Kind != ast.KindForOfStatement {
		return ""
	}
	loop := list.Parent.AsForInOrOfStatement()
	if loop.AwaitModifier != nil {
		return ""
	}
	switch exactYieldOf(typeChecker, loop.Expression, read) {
	case yieldValues:
		return yieldValue
	case yieldEntries:
		return yieldEntry
	}
	return ""
}

// exactYieldElement is what an element of an array pattern binds from a marked record's reader, neither a rest nor one
// with a default, which could be anything: of the values a value, of the entries an entry, and the second of an entry
// a value. The pattern's holder is a const declaration (exactYieldBound) or, nested, another such element.
func exactYieldElement(typeChecker *checker.Checker, element *ast.Node, read *ast.Node) string {
	binding := element.AsBindingElement()
	pattern := element.Parent
	if binding.DotDotDotToken != nil || binding.Initializer != nil || pattern == nil ||
		pattern.Kind != ast.KindArrayBindingPattern || pattern.Parent == nil {
		return ""
	}
	var whole string
	switch holder := pattern.Parent; holder.Kind {
	case ast.KindVariableDeclaration:
		whole = exactYieldBound(typeChecker, holder, read)
	case ast.KindBindingElement:
		whole = exactYieldElement(typeChecker, holder, read)
	}
	switch whole {
	case yieldValues:
		return yieldValue
	case yieldEntries:
		return yieldEntry
	case yieldEntry:
		elements := pattern.AsBindingPattern().Elements.Nodes
		if len(elements) > 1 && elements[1] == element {
			return yieldValue
		}
	}
	return ""
}

/*
 * exactYieldBindingUntouched is whether nothing writes, passes or captures a binding of a marked record's array or
 * entry, held, before the read: no function or class static block captures it anywhere in its region, the read sits
 * where it is declared, and every reference before the read, a loop around it counting as before, is an element read of
 * the values, neither written nor deleted (exactElementReadOf), which hands out a value and never the array. An entry
 * or the entries take no reference before the read at all, since an element read of either hands out a plain array.
 */
func exactYieldBindingUntouched(typeChecker *checker.Checker, symbol *ast.Symbol, declaration *ast.Node,
	reference *ast.Node, read *ast.Node, held string) bool {
	container := exactBindingContainer(declaration)
	if container == nil || exactCapturedBetween(read, container) {
		return false
	}
	loops := exactLoopsAround(read, container, declaration)
	untouched := true
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if !untouched {
			return true
		}
		if node.Kind == ast.KindIdentifier && node != reference && node != declaration.Name() &&
			exactReferenceTo(typeChecker, node, symbol) &&
			(exactCapturedBetween(node, container) ||
				exactBefore(node, read, loops) && (held != yieldValues || !exactElementReadOf(node))) {
			untouched = false
			return true
		}
		return node.ForEachChild(visit)
	}
	container.ForEachChild(visit)
	return untouched
}
