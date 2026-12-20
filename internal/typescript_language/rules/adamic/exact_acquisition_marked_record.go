package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// The property contract's acquisitions of a marked readonly record on a readonly property (#3b0v08n, form 3, 2b;
// exact_reading_marked_record_property.go): every value under it is judged by its origin, never the record as a whole.

// recordHeld is whether the value expression holds under name is a marked record's acquisition of slot: for an object
// literal, its last write of the property (recordLiteralHeld); both branches of a conditional, whose type tsc reduces
// by subtype; and any other value by its type alone (recordTypeHeld). The flow walker hands over no `null` or
// `undefined` branch, so none needs a case.
func (acquisition *exactAcquisition) recordHeld(expression *ast.Node, name string, slot *checker.Type) bool {
	node := ast.SkipParentheses(expression)
	if literal := objectLiteralPastWrappers(node); literal != nil {
		return acquisition.recordLiteralHeld(literal, name, slot)
	}
	if node.Kind == ast.KindConditionalExpression {
		conditional := node.AsConditionalExpression()
		return acquisition.recordHeld(conditional.WhenTrue, name, slot) &&
			acquisition.recordHeld(conditional.WhenFalse, name, slot)
	}
	return acquisition.recordTypeHeld(acquisition.typeChecker.GetTypeAtLocation(node), name, slot)
}

// recordLiteralHeld is recordHeld for an object literal: its last write of name (exactLastWrite), none at all holding
// nothing, a spread's by what the spread holds there, and a field's or a shorthand's value as an acquisition of the
// record (exactMarkedRecordAcquired), `undefined` holding none. A computed key that may be name but isn't it alone, a
// getter, a method and a setter are none the contract can read.
func (acquisition *exactAcquisition) recordLiteralHeld(literal *ast.Node, name string, slot *checker.Type) bool {
	typeChecker := acquisition.typeChecker
	written := exactLastWrite(typeChecker, literal, name)
	if written == nil {
		return true
	}
	record := typeChecker.GetNonNullableType(slot)
	switch written.Kind {
	case ast.KindSpreadAssignment:
		return acquisition.recordHeld(written.Expression(), name, slot)
	case ast.KindPropertyAssignment:
		if written.Name().Kind == ast.KindComputedPropertyName && !namesOneKey(typeChecker, written.Name()) {
			return false
		}
		value := written.AsPropertyAssignment().Initializer
		return exactUndefined(typeChecker, value) ||
			exactMarkedRecordAcquired(typeChecker, acquisition.nominalClasses, value, record)
	case ast.KindShorthandPropertyAssignment:
		return exactMarkedRecordAcquiredFrom(typeChecker, acquisition.nominalClasses, written.Name(),
			typeChecker.GetShorthandAssignmentValueSymbol(written), record)
	}
	return false
}

// recordTypeHeld is whether a value of source holds a marked record under name that fits slot by its type alone: its
// own type carries one (exactMarkedRecordCarried, which reads every member of a union that supplies it) whose values
// fit (exactMarkedRecordFits).
func (acquisition *exactAcquisition) recordTypeHeld(source *checker.Type, name string, slot *checker.Type) bool {
	typeChecker := acquisition.typeChecker
	return exactMarkedRecordCarried(typeChecker, source, name) &&
		exactMarkedRecordFits(typeChecker, exactPropertyType(typeChecker, source, name), slot)
}

// slotTypeHeld is whether a value of source holds what carried wants by its type alone: typeHeld for an ExactType
// property, recordTypeHeld for a marked record.
func (acquisition *exactAcquisition) slotTypeHeld(source *checker.Type, carried exactSlot) bool {
	if carried.record {
		return acquisition.recordTypeHeld(source, carried.name, carried.slot)
	}
	held, _ := acquisition.typeHeld(source, carried.name, carried.slot)
	return held
}
