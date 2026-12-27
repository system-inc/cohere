package react

import (
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/modules/static_single_assignment"
)

// setStateReferenceValues is the values holding what a ref holds, keyed by value.
//
// Upstream types `ref.current` as a ref value, and any property of a ref value as one too, and the
// type travels where every type does: through loads, stores and casts, and into a closure that
// captures the binding. So `const value = ref.current;` during render makes `setState(value)` in an
// effect exempt there, measured on React 7.1.1 on that input, on the same value cast or aliased
// first, and on a branch on it (#n6p74sr). Arithmetic is where it stops: `ref.current + 1` is a
// primitive, and `setState` of it in the effect reports, measured.
//
// Gathered in the function that declares the effect and handed across the capture edge to seed
// `findSetStateCall`'s ref-derived set, because the effect body reads a captured value through
// `LoadContext` and the checker types it by its value, a number, rather than as a ref.
type setStateReferenceValues map[static_single_assignment.IdentifierId]bool

// step records a ref's `current`, and carries a ref value across one instruction.
func (referenceValues setStateReferenceValues) step(
	ruleContext rule.Context,
	function *high_level_intermediate_representation.Function,
	instruction *high_level_intermediate_representation.Instruction,
) {
	target := instruction.LValue.Identifier
	switch instructionValue := instruction.Value.(type) {
	case *high_level_intermediate_representation.PropertyLoad:
		if referenceValues[instructionValue.Object.Identifier] ||
			instructionValue.Property == "current" && isReferenceTyped(ruleContext, function, instructionValue.Object) {
			referenceValues[target] = true
		}
	case *high_level_intermediate_representation.ComputedLoad:
		if referenceValues[instructionValue.Object.Identifier] {
			referenceValues[target] = true
		}
	case *high_level_intermediate_representation.TypeCastExpression:
		if referenceValues[instructionValue.Value.Identifier] {
			referenceValues[target] = true
		}
	case *high_level_intermediate_representation.LoadLocal:
		if referenceValues[instructionValue.Place.Identifier] {
			referenceValues[target] = true
		}
	case *high_level_intermediate_representation.LoadContext:
		if referenceValues[instructionValue.Place.Identifier] {
			referenceValues[target] = true
		}
	case *high_level_intermediate_representation.StoreLocal:
		if referenceValues[instructionValue.Value.Identifier] {
			referenceValues[instructionValue.LValue.Identifier] = true
			referenceValues[target] = true
		}
	default:
		// Only `current`, member loads, loads, stores and casts carry a ref value; arithmetic and every
		// other kind produce a value of their own, which upstream's type stops at too.
	}
}
