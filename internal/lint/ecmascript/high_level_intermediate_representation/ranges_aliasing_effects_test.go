package high_level_intermediate_representation

import (
	"testing"

	"github.com/system-inc/cohere/modules/mutation_aliasing"
	"github.com/system-inc/cohere/modules/static_single_assignment"
)

// TestPhiNonMutabilityControlsUnknownCallScopes pins the reduced counterpart of upstream's
// `InferenceState.inferPhi`.
//
// A phi does not create a fresh mutable value. It names the union of its operand values, so an
// unknown call's conditional mutation is discarded when every arm is already frozen or primitive.
// One mutable arm is the control: it must keep the mutation and pull the phi into the call scope.
func TestPhiNonMutabilityControlsUnknownCallScopes(test *testing.T) {
	test.Parallel()

	tests := []struct {
		name           string
		source         string
		wantPhiInScope bool
	}{
		{
			name: "optional frozen and primitive arms",
			source: `
				function Component(input: {x?: {y: object}}) {
					return opaque(input?.x.y);
				}
			`,
		},
		{
			name: "optional destructured frozen and primitive arms",
			source: `
				function Component({input}: {input: {x?: {y: object}}}) {
					return opaque(input?.x.y);
				}
			`,
		},
		{
			name: "ternary frozen and primitive arms",
			source: `
				function Component(input: {flag: boolean, value: object}) {
					return opaque(input.flag ? input.value : undefined);
				}
			`,
		},
		{
			name: "ternary mutable arm",
			source: `
				function helper(input: {flag: boolean, value: object}) {
					return opaque(input.flag ? input.value : undefined);
				}
			`,
			wantPhiInScope: true,
		},
	}

	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			function, ranges := rangesFor(test, testCase.source)
			call, phi := unknownCallAndArgumentPhi(test, function, "opaque")
			set := FindDisjointMutableValuesWithRanges(function, ranges)
			scopes := AssignReactiveScopesWithSets(function, ranges, set)
			callScope := scopes.ScopeOf(call.LValue.Identifier)
			if callScope == 0 {
				test.Fatal("unknown call result received no allocation scope")
			}

			phiScope := scopes.ScopeOf(phi.Place.Identifier)
			if got := phiScope == callScope; got != testCase.wantPhiInScope {
				test.Errorf("phi and call share scope = %v, want %v; phi range=%v call scope=%v",
					got, testCase.wantPhiInScope, ranges.Get(phi.Place.Identifier),
					scopes.RangeOf(callScope))
			}
			if got := ranges.Contains(phi.Place.Identifier, call.Order); got != testCase.wantPhiInScope {
				test.Errorf("phi is mutable at call = %v, want %v", got, testCase.wantPhiInScope)
			}

			if !testCase.wantPhiInScope {
				callMembers := map[static_single_assignment.IdentifierId]bool{}
				for _, member := range scopes.MembersOf(callScope) {
					callMembers[member] = true
				}
				for _, block := range function.Blocks {
					if block == nil || block.Kind != BlockKindValue {
						continue
					}
					for _, instructionId := range block.Instructions {
						instruction := function.Instructions[instructionId]
						if instruction != nil && callMembers[instruction.LValue.Identifier] {
							test.Errorf("call scope contains value-block instruction %d (%T); upstream starts "+
								"the scope after the join", instructionId, instruction.Value)
						}
					}
				}
				if got := scopes.RangeOf(callScope); got.Start != call.Order || got.End != call.Order+1 {
					test.Errorf("call scope range=%v, want [%d,%d)", got, call.Order, call.Order+1)
				}
			}
		})
	}
}

// TestMutatingMethodReceiverSurvivesArgumentControlFlow pins receiver-effect continuity across
// argument lowering. A method receiver is evaluated before its arguments and retained on the
// MethodCall after any argument join; Array.push's direct Mutate(receiver) must therefore end the
// receiver range at call.Order+1 for straight-line, ternary, and optional-chain arguments alike.
func TestMutatingMethodReceiverSurvivesArgumentControlFlow(test *testing.T) {
	test.Parallel()

	tests := []struct {
		name            string
		source          string
		wantArgumentPhi bool
	}{
		{
			name: "direct argument",
			source: `
				function helper(arg: {items: object}) {
					const x: object[] = [];
					x.push(arg.items);
					return x;
				}
			`,
		},
		{
			name:            "ternary argument",
			wantArgumentPhi: true,
			source: `
				function helper(arg: {items: object}, cond: boolean) {
					const x: (object | undefined)[] = [];
					x.push(cond ? arg.items : undefined);
					return x;
				}
			`,
		},
		{
			name:            "optional-chain argument",
			wantArgumentPhi: true,
			source: `
				function helper(arg: {items: object} | null) {
					const x: (object | undefined)[] = [];
					x.push(arg?.items);
					return x;
				}
			`,
		},
	}

	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			function, ranges := rangesFor(test, testCase.source)
			var call *Instruction
			var method *MethodCall
			for _, instruction := range function.Instructions {
				if instruction == nil {
					continue
				}
				candidate, ok := instruction.Value.(*MethodCall)
				if !ok || calleeName(function, instruction, candidate.Property) != "push" {
					continue
				}
				call = instruction
				method = candidate
				break
			}
			if call == nil {
				test.Fatal("no Array.push MethodCall was lowered")
			}

			mutations := 0
			for _, effect := range InferAliasingEffects(function).Get(call.Id) {
				if effect.Kind == mutation_aliasing.AliasingEffectMutate &&
					effect.Into.Identifier == method.Receiver.Identifier {
					mutations++
				}
			}
			if mutations != 1 {
				test.Fatalf("push effects contain %d direct Mutate(receiver) entries, want exactly 1",
					mutations)
			}

			if len(method.Arguments) != 1 {
				test.Fatalf("push has %d arguments, want 1", len(method.Arguments))
			}
			argumentIsPhi := false
			argument := method.Arguments[0].Place.Identifier
			for _, block := range function.Blocks {
				if block == nil {
					continue
				}
				for _, phi := range block.Phis {
					if phi.Place.Identifier == argument {
						argumentIsPhi = true
					}
				}
			}
			if argumentIsPhi != testCase.wantArgumentPhi {
				test.Errorf("push argument is phi = %v, want %v; the test stopped distinguishing argument CFG",
					argumentIsPhi, testCase.wantArgumentPhi)
			}

			var initializer Place
			var storedX Place
			foundStore := false
			for _, instruction := range function.Instructions {
				if instruction == nil {
					continue
				}
				store, ok := instruction.Value.(*StoreLocal)
				if !ok || int(store.LValue.Identifier) >= len(function.Identifiers) {
					continue
				}
				identifier := function.Identifiers[store.LValue.Identifier]
				if identifier == nil || identifier.Name != "x" {
					continue
				}
				initializer = store.Value
				storedX = store.LValue
				foundStore = true
				break
			}
			if !foundStore {
				test.Fatal("no StoreLocal connected the array initializer to x")
			}
			receiverProducerFound := false
			for _, instruction := range function.Instructions {
				if instruction == nil || instruction.LValue.Identifier != method.Receiver.Identifier {
					continue
				}
				receiverProducerFound = true
				load, ok := instruction.Value.(*LoadLocal)
				if !ok {
					test.Fatalf("MethodCall receiver %d is produced by %T, want LoadLocal",
						method.Receiver.Identifier, instruction.Value)
				}
				if load.Place.Identifier != storedX.Identifier {
					test.Fatalf("MethodCall receiver loads %d, want stored x %d",
						load.Place.Identifier, storedX.Identifier)
				}
				break
			}
			if !receiverProducerFound {
				test.Fatalf("no instruction produces MethodCall receiver %d", method.Receiver.Identifier)
			}
			initializerIsArray := false
			for _, instruction := range function.Instructions {
				if instruction != nil && instruction.LValue.Identifier == initializer.Identifier {
					_, initializerIsArray = instruction.Value.(*ArrayExpression)
					break
				}
			}
			if !initializerIsArray {
				test.Fatalf("x initializer %d is not produced by an ArrayExpression", initializer.Identifier)
			}

			for _, value := range []struct {
				name  string
				place Place
			}{
				{name: "array initializer", place: initializer},
				{name: "stored x", place: storedX},
				{name: "method receiver", place: method.Receiver},
			} {
				got := ranges.Get(value.place.Identifier)
				if got.Start == 0 || got.Start >= call.Order {
					test.Errorf("%s range=%v does not begin before call order %d", value.name, got, call.Order)
				}
				if got.End != call.Order+1 {
					test.Errorf("%s range=%v, want end at push call + 1 (%d)", value.name, got, call.Order+1)
				}
			}
		})
	}
}

// TestAliasingRefinementMatchesAbstractKinds pins the kind-sensitive edge filtering performed by
// upstream's `InferenceState.applyEffect` before the range graph sees an effect.
//
// Alias is pruned for a frozen/primitive source or destination. MaybeAlias is deliberately
// asymmetric: a frozen source is pruned, but a primitive source is retained. The latter is a
// control against simplifying both variants to the same broad "immutable means no edge" rule.
func TestAliasingRefinementMatchesAbstractKinds(test *testing.T) {
	test.Parallel()

	tests := []struct {
		name        string
		edge        mutation_aliasing.AliasingEffectKind
		fromKind    mutation_aliasing.EffectValueKind
		intoKind    mutation_aliasing.EffectValueKind
		wantWidened bool
	}{
		{
			name:     "alias frozen source",
			edge:     mutation_aliasing.AliasingEffectAlias,
			fromKind: mutation_aliasing.EffectValueFrozen,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:     "alias primitive source",
			edge:     mutation_aliasing.AliasingEffectAlias,
			fromKind: mutation_aliasing.EffectValuePrimitive,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:     "alias frozen destination",
			edge:     mutation_aliasing.AliasingEffectAlias,
			fromKind: mutation_aliasing.EffectValueMutable,
			intoKind: mutation_aliasing.EffectValueFrozen,
		},
		{
			name:        "alias mutable values",
			edge:        mutation_aliasing.AliasingEffectAlias,
			fromKind:    mutation_aliasing.EffectValueMutable,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:     "maybe-alias frozen source",
			edge:     mutation_aliasing.AliasingEffectMaybeAlias,
			fromKind: mutation_aliasing.EffectValueFrozen,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:        "maybe-alias primitive source",
			edge:        mutation_aliasing.AliasingEffectMaybeAlias,
			fromKind:    mutation_aliasing.EffectValuePrimitive,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:        "maybe-alias global source",
			edge:        mutation_aliasing.AliasingEffectMaybeAlias,
			fromKind:    mutation_aliasing.EffectValueGlobal,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:        "maybe-alias mixed source",
			edge:        mutation_aliasing.AliasingEffectMaybeAlias,
			fromKind:    mutation_aliasing.EffectValueMaybeFrozen,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:        "alias mixed source",
			edge:        mutation_aliasing.AliasingEffectAlias,
			fromKind:    mutation_aliasing.EffectValueMaybeFrozen,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:        "capture mixed source",
			edge:        mutation_aliasing.AliasingEffectCapture,
			fromKind:    mutation_aliasing.EffectValueMaybeFrozen,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:     "capture global source",
			edge:     mutation_aliasing.AliasingEffectCapture,
			fromKind: mutation_aliasing.EffectValueGlobal,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:        "create-from mixed source",
			edge:        mutation_aliasing.AliasingEffectCreateFrom,
			fromKind:    mutation_aliasing.EffectValueMaybeFrozen,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:        "assign mixed source",
			edge:        mutation_aliasing.AliasingEffectAssign,
			fromKind:    mutation_aliasing.EffectValueMaybeFrozen,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:     "create-from frozen source",
			edge:     mutation_aliasing.AliasingEffectCreateFrom,
			fromKind: mutation_aliasing.EffectValueFrozen,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:     "create-from primitive source",
			edge:     mutation_aliasing.AliasingEffectCreateFrom,
			fromKind: mutation_aliasing.EffectValuePrimitive,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:        "create-from mutable source",
			edge:        mutation_aliasing.AliasingEffectCreateFrom,
			fromKind:    mutation_aliasing.EffectValueMutable,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
		{
			name:     "assign frozen source",
			edge:     mutation_aliasing.AliasingEffectAssign,
			fromKind: mutation_aliasing.EffectValueFrozen,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:     "assign primitive source",
			edge:     mutation_aliasing.AliasingEffectAssign,
			fromKind: mutation_aliasing.EffectValuePrimitive,
			intoKind: mutation_aliasing.EffectValueMutable,
		},
		{
			name:        "assign mutable source",
			edge:        mutation_aliasing.AliasingEffectAssign,
			fromKind:    mutation_aliasing.EffectValueMutable,
			intoKind:    mutation_aliasing.EffectValueMutable,
			wantWidened: true,
		},
	}

	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			function := NewFunction(nil, "helper", FunctionKindOther)
			block := function.NewBlock(BlockKindBlock)
			function.Entry = block.Id
			place := func() Place {
				return Place{Identifier: function.NewIdentifier("", nil, 0).Id}
			}

			from := place()
			fromInstruction := &Instruction{LValue: from, Value: &Primitive{Value: PrimitiveNumber("1")}}
			function.AddInstruction(block, fromInstruction)
			into := place()
			edgeInstruction := &Instruction{LValue: into, Value: &ObjectExpression{}}
			function.AddInstruction(block, edgeInstruction)
			result := place()
			mutationInstruction := &Instruction{LValue: result, Value: &Primitive{Value: PrimitiveNumber("0")}}
			function.AddInstruction(block, mutationInstruction)
			function.Returns = result
			block.Terminal = &Return{Value: result}
			Finalize(function)

			mutationKind := mutation_aliasing.AliasingEffectMutate
			if testCase.edge == mutation_aliasing.AliasingEffectCapture {
				mutationKind = mutation_aliasing.AliasingEffectMutateTransitive
			}
			effects := &AliasingEffects{byInstruction: map[InstructionId][]AliasingEffect{
				fromInstruction.Id: {mutation_aliasing.CreateEffect(from, testCase.fromKind)},
				edgeInstruction.Id: {
					mutation_aliasing.CreateEffect(into, testCase.intoKind),
					mutation_aliasing.FlowEffect(testCase.edge, from, into),
				},
				mutationInstruction.Id: {
					mutation_aliasing.CreateEffect(result, mutation_aliasing.EffectValuePrimitive),
					mutation_aliasing.MutationEffect(mutationKind, into),
				},
			}}
			ranges := InferMutableRangesWithEffects(function, effects)

			wantEnd := fromInstruction.Order + 1
			if testCase.wantWidened {
				wantEnd = mutationInstruction.Order + 1
			}
			if got := ranges.Get(from.Identifier); got.End != wantEnd {
				test.Errorf("source range=%v, want end %d (edge=%s from=%s into=%s)", got,
					wantEnd, testCase.edge, testCase.fromKind, testCase.intoKind)
			}
		})
	}
}

func unknownCallAndArgumentPhi(test *testing.T, function *Function,
	name string) (*Instruction, *Phi) {
	test.Helper()
	var call *Instruction
	var argument static_single_assignment.IdentifierId
	for _, instruction := range function.Instructions {
		if instruction == nil {
			continue
		}
		value, ok := instruction.Value.(*CallExpression)
		if !ok || calleeName(function, instruction, value.Callee) != name || len(value.Arguments) != 1 {
			continue
		}
		call = instruction
		argument = value.Arguments[0].Place.Identifier
		break
	}
	if call == nil {
		test.Fatalf("no one-argument call to %s", name)
	}
	for _, block := range function.Blocks {
		if block == nil {
			continue
		}
		for _, phi := range block.Phis {
			if phi.Place.Identifier == argument {
				return call, phi
			}
		}
	}
	test.Fatalf("call argument %d is not a phi", argument)
	return nil, nil
}
