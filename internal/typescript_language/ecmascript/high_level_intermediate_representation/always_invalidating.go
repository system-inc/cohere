// Which values invalidate on every render, asked of the resident checker rather than inferred.
//
// This is React's `isAlwaysInvalidatingType` (`ReactiveScopes/MergeReactiveScopesThatInvalidate
// Together.ts:505` at `react_conformance.UpstreamSha`). It answers one question: is this value of a
// type that produces a fresh identity every render, so that memoizing it alone buys nothing.
//
// Upstream's answer is a shape-registry lookup -- `type.kind === 'Object'` with a `shapeId` of
// `BuiltInArray`, `BuiltInObject`, `BuiltInFunction` or `BuiltInJsx`, or `type.kind === 'Function'`.
// That registry exists because Babel has no type checker, so upstream carries ~1,450 lines of local
// inference to reconstruct what a checker already knows.
//
// # We do not owe that port, and this file is the measurement rather than the claim
//
// `Identifier.Node` carries the real TypeScript node -- when measured, 60,819 of 61,738 corpus
// identifiers had one, 98.5% -- and cohere runs the checker in the same process. So the question goes to
// `GetTypeAtLocation` and comes back with the answer the compiler actually computed, through
// imports and generics, which no amount of local inference recovers. `reactivity.go` established this
// pattern; this is its second consumer.
//
// # What the checker reports, measured before this was written
//
//	const arr = [1,2,3]   flags=Object        symbol="Array"          callSignatures=0
//	const obj = {a:1}     flags=Object        symbol="\xfeobject"     callSignatures=0
//	const fn = () => 1    flags=Object        symbol="\xfefunction"   callSignatures=1
//	const num = 42        flags=NumberLiteral                         callSignatures=0
//	const str = "s"       flags=StringLiteral                         callSignatures=0
//
// The four invalidating shapes are separable and the primitives are separable from all of them,
// which is the whole requirement. The two internal symbol names are deliberately not matched on:
// `\xfeobject` and `\xfefunction` are the checker's own anonymous-type placeholders and are not a
// documented surface. Object-ness is read from the type flag and function-ness from the presence of
// a call signature, both of which are stable API.
package high_level_intermediate_representation

import (
	shimchecker "github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/modules/static_single_assignment"
)

// IsAlwaysInvalidatingType reports whether a value of this type gets a fresh identity every render.
//
// True for arrays, plain objects, functions and JSX -- the four upstream names -- because each
// allocates on every evaluation, so `Object.is` on two renders' values is always false and a scope
// producing only such a value invalidates unconditionally.
//
// Where the checker has nothing to say, a value with no node, or one typed `any` or `unknown` as an untyped
// import or a JavaScript file's are, the graph answers instead: a value the function builds as an array, an
// object, a function or JSX is one, which is where upstream's own inference reads it. Anything else stays false,
// so an unknown type declines to merge rather than merging on a guess, since the two upstream call sites both
// use a true answer to permit a merge.
func IsAlwaysInvalidatingType(function *Function, id static_single_assignment.IdentifierId,
	typeChecker *shimchecker.Checker) bool {
	if function == nil || typeChecker == nil {
		return false
	}
	if int(id) >= len(function.Identifiers) {
		return false
	}
	identifier := function.Identifiers[id]
	if identifier == nil || identifier.Node == nil {
		// Not defensive: `GetTypeAtLocation` dereferences the node and segfaults on nil. Measured
		// by deleting this guard, which crashes the corpus test rather than returning a wrong
		// answer. When measured, 645 of 40,241 corpus identifiers had no node -- the values
		// `high_level_intermediate_representation.go` documents as having no direct syntactic source.
		return constructsAlwaysInvalidatingValue(function, id)
	}
	valueType := typeChecker.GetTypeAtLocation(identifier.Node)
	if valueType == nil {
		return constructsAlwaysInvalidatingValue(function, id)
	}
	if shimchecker.FlagsOfType(valueType)&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != 0 {
		return constructsAlwaysInvalidatingValue(function, id)
	}

	// # One flag answers all four shapes, and the function arm upstream needs is redundant here
	//
	// Upstream tests `type.kind === 'Function'` separately from its four object shapes, because its
	// registry models functions as their own kind. In TypeScript's type system a function is an
	// object type: measured across an arrow, a function declaration, a type-alias callback, a
	// callable interface and an overloaded signature, every one reports the Object flag set, with
	// call signature counts of 1, 1, 1, 1 and 2. A separate call-signature arm was written first
	// and removed after a mutation sweep showed deleting it changed no answer.
	//
	// So this is one check rather than two, and the reduction is measured rather than assumed. If a
	// callable form is ever found that lacks the Object flag, the arm comes back with that form as
	// its fixture.
	//
	// Arrays, plain objects and JSX elements carry the same flag. A number, string, boolean and null
	// do not, which is exactly the separation the predicate needs: those are comparable with
	// `Object.is` across renders and the four invalidating shapes are not.
	//
	// `any` and `unknown` were read above, from the graph, because there the checker knows less than
	// upstream does: upstream infers `[]`, `{}`, a lambda or JSX from the instruction that built it
	// whatever the name's declared type, and reading `any` as false kept the corpus's untyped
	// fixtures from merging scopes upstream merges.
	return shimchecker.FlagsOfType(valueType)&shimchecker.TypeFlagsObject != 0
}

// InvalidationIsUnknown reports whether neither the checker nor the graph can say if id is always invalidating:
// the checker has no type for it, or only `any` or `unknown`, and the function doesn't build it as an array, an
// object, a function or JSX. Upstream's own inference knows more, a shape for each built-in it models, so an
// answer that turns on such a value is one the port can't give.
func InvalidationIsUnknown(function *Function, id static_single_assignment.IdentifierId,
	typeChecker *shimchecker.Checker) bool {
	if function == nil || typeChecker == nil || int(id) >= len(function.Identifiers) {
		return true
	}
	if constructsAlwaysInvalidatingValue(function, id) {
		return false
	}
	identifier := function.Identifiers[id]
	if identifier == nil || identifier.Node == nil {
		return true
	}
	valueType := typeChecker.GetTypeAtLocation(identifier.Node)
	return valueType == nil ||
		shimchecker.FlagsOfType(valueType)&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != 0
}

// constructsAlwaysInvalidatingValue reports whether the function builds id as an array, an object, a function or
// JSX, following loads, stores and type casts back to what built it: upstream's own type inference for a value it
// can see constructed, for an identifier the checker can't type.
func constructsAlwaysInvalidatingValue(function *Function, id static_single_assignment.IdentifierId) bool {
	// current is the value the walk has followed back to, id first.
	current := id
	seen := map[static_single_assignment.IdentifierId]bool{}
	for !seen[current] {
		seen[current] = true
		var produced InstructionValue
		for _, instruction := range function.Instructions {
			if instruction == nil {
				continue
			}
			if instruction.LValue.Identifier == current {
				produced = instruction.Value
				break
			}
			if store, isStore := instruction.Value.(*StoreLocal); isStore && store.LValue.Identifier == current {
				produced = store
				break
			}
		}
		switch source := produced.(type) {
		case *ArrayExpression, *ObjectExpression, *FunctionExpression, *ObjectMethod, *JsxExpression, *JsxFragment:
			return true
		case *LoadLocal:
			current = source.Place.Identifier
		case *StoreLocal:
			current = source.Value.Identifier
		case *TypeCastExpression:
			current = source.Value.Identifier
		default:
			return false
		}
	}
	return false
}
