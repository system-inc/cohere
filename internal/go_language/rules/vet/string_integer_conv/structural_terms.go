package string_integer_conv

import (
	"fmt"
	"go/types"
)

// maximumTermCount is the most terms a union's term set may hold before the computation gives up, as the original's
// does.
const maximumTermCount = 100

// termSet is the normalized terms of one type, and whether their computation is done, which tells a cycle in a
// constraint's declaration from a type met again. x/tools' typeparams termSet.
type termSet struct {
	complete bool
	terms    termList
}

// termSetOf is the type of each normalized term of constraint, an interface or a union: one for each type, or each
// `~T`, a type in its set may be, in the original's order, which decides the type a finding names. It lists none for a
// constraint every type satisfies, one no type satisfies, and one that is invalid or too complex, which the original
// reads as every type. x/tools' typeparams termSetOf.
func termSetOf(constraint types.Type) []types.Type {
	// An interface of methods alone, which every type with them satisfies, is answered before any computation, as
	// the original answers it, with the same answer the computation gives.
	constraintInterface, isInterface := constraint.(*types.Interface)
	if isInterface && constraintInterface.IsMethodSet() {
		return nil
	}
	computed, computeError := computeTermSetOf(constraint, map[types.Type]*termSet{})
	if computeError != nil || computed.terms.isAll() || computed.terms.isEmpty() {
		return nil
	}
	var termTypes []types.Type
	for _, member := range computed.terms {
		termTypes = append(termTypes, member.denoted)
	}
	return termTypes
}

// computeTermSetOf is the term set of candidate, remembered in seen, which finds a cycle in a constraint's declaration.
// x/tools' typeparams computeTermSetInternal, less its debug tracing, which is off in the original.
//
// Mutates: seen is the memo of one computation, which termSetOf makes and every recursive call fills, so a type
// met again is answered from it, or found to be a cycle where its computation has not finished.
func computeTermSetOf(candidate types.Type, seen map[types.Type]*termSet) (*termSet, error) {
	if candidate == nil {
		// Invariant: every type the checker records for a constraint, an embedded type or a union's term is set, an
		// invalid one as types.Typ[types.Invalid]; the original panics here too.
		panic("string_integer_conv: a term set of a nil type")
	}
	if remembered, isSeen := seen[candidate]; isSeen {
		// Kept for fidelity, and no fixture reaches it: the checker refuses a constraint that embeds itself, so a
		// package that type-checks holds no cycle, and a type met again after its computation is answered from seen.
		if !remembered.complete {
			return nil, fmt.Errorf("cycle detected in the declaration of %s", candidate)
		}
		return remembered, nil
	}
	// Remembered before it is computed, so meeting it again within its own computation is a cycle.
	computing := &termSet{}
	// Done however the computation ends, an error included, as the original's deferred mark is.
	defer func() {
		computing.complete = true
	}()
	seen[candidate] = computing

	switch underlying := candidate.Underlying().(type) {
	case *types.Interface:
		// An interface's term set is the intersection of its embedded types' term sets.
		computing.terms = everyType()
		for embedded := range underlying.EmbeddedTypes() {
			// Kept for fidelity, and no input reaches it: a type parameter's underlying type is its constraint's
			// interface, never a type parameter, and the checker refuses a type parameter embedded in an interface.
			if _, isParameter := embedded.Underlying().(*types.TypeParam); isParameter {
				return nil, fmt.Errorf("invalid embedded type %T", embedded)
			}
			embeddedSet, embeddedError := computeTermSetOf(embedded, seen)
			if embeddedError != nil {
				return nil, embeddedError
			}
			computing.terms = computing.terms.intersect(embeddedSet.terms)
		}
	case *types.Union:
		// A union's term set is the union of its terms' term sets.
		computing.terms = nil
		for unionTerm := range underlying.Terms() {
			var terms termList
			switch unionTerm.Type().Underlying().(type) {
			case *types.Interface:
				interfaceSet, interfaceError := computeTermSetOf(unionTerm.Type(), seen)
				if interfaceError != nil {
					return nil, interfaceError
				}
				terms = interfaceSet.terms
			// Kept for fidelity, and no input reaches it: the checker refuses a type parameter alone as a union's
			// term, and a type parameter's or a union's underlying type is never one of these.
			case *types.TypeParam, *types.Union:
				return nil, fmt.Errorf("invalid union term %T", unionTerm)
			default:
				if unionTerm.Type() == types.Typ[types.Invalid] {
					continue
				}
				terms = termList{{tilde: unionTerm.Tilde(), denoted: unionTerm.Type()}}
			}
			computing.terms = computing.terms.union(terms)
			// Kept for fidelity, and no fixture reaches it: the checker refuses a union of more than 100 terms, the
			// same limit, so a package that type-checks never holds one.
			if len(computing.terms) > maximumTermCount {
				return nil, fmt.Errorf("exceeded max term count %d", maximumTermCount)
			}
		}
	case *types.TypeParam:
		// Invariant: a type's underlying type is never a type parameter; the original panics here too.
		panic("string_integer_conv: a type parameter as an underlying type")
	default:
		// Any other type's term set is the one term of the type itself, and an invalid type's is empty.
		if underlying != types.Typ[types.Invalid] {
			computing.terms = termList{{tilde: false, denoted: candidate}}
		}
	}
	return computing, nil
}
