package flow

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * A walk whose judge can report only an indexed access (WalkOptions.IndexedAccessOnly) spends most of its time, in a
 * large generic library, on pairs near its deepest step that lead to no such access (#v3jnc6w): one Zod schema given
 * to a slot typed ZodType is tens of thousands of pairs, most of them there. So near its end a large walk asks each
 * pair whether either type can still lead to one in the steps left, and leaves the pair where neither can.
 *
 * The question may be wrong only by saying yes, which costs a walk. A wrong no is a finding lost.
 *
 * What is left is not what is met. A walk goes into each pair once, and not again when it comes back to it with more
 * steps left (Walker.visited), so a pair first met near the last step has had only the steps left there. Leaving a
 * pair leaves its parts unmet, so one of them may be met first somewhere else, with more steps left or fewer, and what
 * the walk finds past it may differ. The walk has that fault with no question asked, and #y1hm78d is to mend it.
 */

// lateSteps is how many steps from its end a walk begins to ask. With more left, a library's types nearly all lead to
// an open type somewhere, so the question costs its walk and answers yes.
const lateSteps = 3

// largeWalk is how many pairs a walk meets before it begins to ask: a smaller one ends sooner than its questions do.
const largeWalk = 256

// reachKnown is what a walker has worked out of one type: no is the most steps shown to lead to no indexed access, and
// yes the fewest shown to lead to one. A no holds for that many steps or fewer, and a yes for that many or more.
type reachKnown struct {
	no  int
	yes int
}

// leadsToNoIndexedAccess is whether the walk may leave pair, met at depth, because neither of its types can lead to an
// indexed access in the steps left. Both are asked, since a parameter's pair swaps which of them is the target.
func (walker *Walker) leadsToNoIndexedAccess(pair Pair, depth int) bool {
	left := maximumDepth - depth
	if left > lateSteps || len(walker.visitedAt) <= largeWalk {
		return false
	}
	return !walker.reachesIndexedAccess(pair.Source, left) && !walker.reachesIndexedAccess(pair.Target, left)
}

/*
 * reachesIndexedAccess is whether the walk could come from subjectType to an indexed access in left steps or fewer.
 *
 * Every step the walk takes is one of anyPart's, or goes to a member of a union or an intersection, or starts from an
 * open type (mayBecomeIndexedAccess), which is a yes by itself. So with no steps left, a type that is neither open nor
 * an access, and has no such member, is where the walk ends too.
 *
 * Going to a member costs the walk a step and the question none. Instantiated, the members may become one type and the
 * union that type itself, one step nearer than it stood: `A | B` with both `T['value']` is the access, and
 * `Of<A> | Of<B>` is one `Of<T['value']>`. Nothing else is known to bring a type nearer without being open already. A
 * member is made before the union that holds it, so going to members ends.
 *
 * Each question asks its parts with one step fewer, so a type that leads back to itself is asked again with fewer
 * steps, never waits for its own answer, and ends. What it says then is remembered for those fewer steps alone. The
 * memory is the walker's, so it lasts one file and serves one checker.
 *
 * The question knows nothing of where a walk stops at a type that makes itself (WalkOptions.StopsAtSelfMade). It looks
 * further than such a walk goes, so its no stays true wherever the type is met again, with few pairs around it or many.
 * Were it to stop there too, it would have to say yes at the stop, since how many are around it is no part of what is
 * remembered.
 */
func (walker *Walker) reachesIndexedAccess(subjectType *checker.Type, left int) bool {
	if subjectType == nil {
		return false
	}
	known := walker.reachOf(subjectType)
	if left <= known.no {
		return false
	}
	if left >= known.yes {
		return true
	}
	if walker.mayBecomeIndexedAccess(subjectType) {
		walker.reach[subjectType] = reachKnown{no: known.no, yes: 0}
		return true
	}
	reaches := slices.ContainsFunc(membersOf(subjectType), func(member *checker.Type) bool {
		return walker.reachesIndexedAccess(member, left)
	}) || left > 0 && walker.anyPart(subjectType, func(part *checker.Type) bool {
		return walker.reachesIndexedAccess(part, left-1)
	})
	// Read again, since a type that leads back to itself has been answered for fewer steps meanwhile.
	known = walker.reachOf(subjectType)
	if reaches {
		known.yes = min(known.yes, left)
	} else {
		known.no = max(known.no, left)
	}
	walker.reach[subjectType] = known
	return reaches
}

// reachOf is what the walker has worked out of subjectType, or that nothing is yet.
func (walker *Walker) reachOf(subjectType *checker.Type) reachKnown {
	if known, asked := walker.reach[subjectType]; asked {
		return known
	}
	if walker.reach == nil {
		walker.reach = map[*checker.Type]reachKnown{}
	}
	return reachKnown{no: -1, yes: maximumDepth + 1}
}

/*
 * mayBecomeIndexedAccess is an indexed access, or an open type: one that an instantiation could turn into an access or
 * into anything that leads to one. The walk instantiates a generic method's signature in another's context, so what a
 * type parameter, a conditional type, a `keyof` or a mapped type over any of them becomes there is not known here.
 */
func (walker *Walker) mayBecomeIndexedAccess(subjectType *checker.Type) bool {
	if subjectType.Flags()&checker.TypeFlagsInstantiable != 0 {
		return true
	}
	if subjectType.Flags()&checker.TypeFlagsObject == 0 || subjectType.ObjectFlags()&checker.ObjectFlagsMapped == 0 {
		return false
	}
	mapped := subjectType.AsMappedType()
	mapped.ResolveComponents(walker.typeChecker, subjectType)
	// A key renamed by an `as` clause is taken for open, since what the clause names may be a type parameter.
	return mapped.ConstraintType() == nil || mapped.NameType() != nil || holdsOpenKey(mapped.ConstraintType())
}

// holdsOpenKey is a mapped type's keys with an open type among them, `keyof T | 'id'`, which adds keys once T is known.
func holdsOpenKey(keys *checker.Type) bool {
	if keys.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		return slices.ContainsFunc(keys.Types(), holdsOpenKey)
	}
	return keys.Flags()&checker.TypeFlagsInstantiable != 0
}

// membersOf is a union's or an intersection's members, and none for any other type.
func membersOf(subjectType *checker.Type) []*checker.Type {
	if subjectType.Flags()&checker.TypeFlagsUnionOrIntersection == 0 {
		return nil
	}
	return subjectType.Types()
}

/*
 * anyPart is whether holds is true of any type one step of the walk goes to from subjectType, whichever side of the
 * pair it is on. The walk relates two types and this reads one, so it takes every step either side could:
 *
 *	an array, tuple, container  its type arguments
 *	one call signature          its return, and its parameters up to a rest parameter
 *	every object                each property and method, an accessor by its read type. An array and a container too,
 *	                            since one may be seen as an interface with some of its methods. A constructor's
 *	                            `prototype` is a property like another, and a method every function has may be
 *	                            answered by one (isAnsweredByEveryFunction)
 *
 * A union and an intersection have no parts here, only members, which reachesIndexedAccess asks. The properties the
 * walk reads of an intersection, under WalkOptions.ObjectIntersections, are its members' own or intersections of
 * them. A type parameter's constraint is a step that needs no entry, since the type parameter is open already. What a
 * site writes over (Site.Overridden), a member a union's target passes by and a method under a walk that asks for none
 * are steps the walk leaves out, and are read here all the same. Index signatures, construct signatures, a second call
 * signature, a rest parameter and a property's write type are no steps of the walk.
 *
 * TestTheReachQuestionTakesEveryStepTheWalkTakes walks a pair of each of these and fails on a part missing here.
 */
func (walker *Walker) anyPart(subjectType *checker.Type, holds func(part *checker.Type) bool) bool {
	typeChecker := walker.typeChecker
	if subjectType.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	if walker.isSlotContainer(subjectType) &&
		slices.ContainsFunc(checker.CheckerGetTypeArguments(typeChecker, subjectType), holds) {
		return true
	}
	signatures := checker.CheckerGetSignaturesOfType(typeChecker, subjectType, checker.SignatureKindCall)
	if len(signatures) == 1 {
		if holds(checker.CheckerGetReturnTypeOfSignature(typeChecker, signatures[0])) {
			return true
		}
		for _, parameter := range checker.ParametersOfSignature(signatures[0]) {
			if isRestParameter(parameter) {
				break
			}
			if holds(checker.CheckerGetTypeOfSymbol(typeChecker, parameter)) {
				return true
			}
		}
	}
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, subjectType) {
		propertyType := checker.CheckerGetTypeOfSymbol(typeChecker, property)
		if holds(propertyType) || walker.isAnsweredByEveryFunction(property.Name(), propertyType) {
			return true
		}
	}
	return false
}

/*
 * isAnsweredByEveryFunction is a method that a function on the other side of the pair may answer with one of its own
 * that is generic, `call` in lib.es5.d.ts's CallableFunction, though the function's own properties don't hold it. Its
 * type parameters are open, and only this side names it: `call(this: (this: T['value']) => void, held: unknown): void`
 * gives them an indexed access from its `this`, where the walk doesn't go. What a function answers is asked of the
 * method's own type, which is one.
 */
func (walker *Walker) isAnsweredByEveryFunction(name string, method *checker.Type) bool {
	typeChecker := walker.typeChecker
	if len(checker.CheckerGetSignaturesOfType(typeChecker, method, checker.SignatureKindCall)) != 1 {
		return false
	}
	answer := checker.CheckerGetPropertyOfType(typeChecker, method, name)
	if answer == nil {
		return false
	}
	signatures := checker.CheckerGetSignaturesOfType(
		typeChecker,
		checker.CheckerGetTypeOfSymbol(typeChecker, answer),
		checker.SignatureKindCall,
	)
	return len(signatures) == 1 && len(signatures[0].TypeParameters()) != 0
}
