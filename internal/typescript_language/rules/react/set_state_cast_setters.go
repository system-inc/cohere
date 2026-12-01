package react

import (
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/modules/static_single_assignment"
)

// setStateCastSetters is the values a cast hid a setter's type from, keyed by value.
//
// The setter test asks the checker for `Dispatch`, and a cast is the one step that changes the
// checker's answer without changing the value: `const set = setState as any` types `set` as `any`.
// Upstream's type inference gives a cast's result the type of what it casts (`TypeCastExpression`
// in `InferTypes` equates the two), so `set(1)` in an effect reports there, and so does
// `(setState as any)(1)`, and `setState as (value: number) => void` (#n6p74sr).
//
// Kept apart from `setStateFunctions` because the two travel differently upstream. That map follows
// `LoadLocal` and `StoreLocal` and nothing else, so a wrapper cast before it is called, or an effect
// callback cast before it is passed, is silent there; only the type crosses the cast. And upstream
// reads the type of a `LoadContext` as unknown, which is why a setter stored into a binding a
// closure reassigns stays silent: that binding lowers here through `StoreContext`, which carries
// nothing.
type setStateCastSetters map[static_single_assignment.IdentifierId]bool

// step carries a cast setter across one instruction: into a cast of a setter, and along the loads
// and stores that carry the checker's own type.
func (castSetters setStateCastSetters) step(
	ruleContext rule.Context,
	function *high_level_intermediate_representation.Function,
	instruction *high_level_intermediate_representation.Instruction,
) {
	target := instruction.LValue.Identifier
	switch instructionValue := instruction.Value.(type) {
	case *high_level_intermediate_representation.TypeCastExpression:
		if castSetters[instructionValue.Value.Identifier] ||
			isSetterTyped(ruleContext, function, instructionValue.Value) {
			castSetters[target] = true
		}
	case *high_level_intermediate_representation.LoadLocal:
		if castSetters[instructionValue.Place.Identifier] {
			castSetters[target] = true
		}
	case *high_level_intermediate_representation.LoadContext:
		if castSetters[instructionValue.Place.Identifier] {
			castSetters[target] = true
		}
	case *high_level_intermediate_representation.StoreLocal:
		if castSetters[instructionValue.Value.Identifier] {
			castSetters[instructionValue.LValue.Identifier] = true
			castSetters[target] = true
		}
	default:
		// A cast, and the loads and local stores that keep the checker's type, are what carry a setter
		// the checker can't see; every other kind ends the chain, as StoreContext does above.
	}
}
