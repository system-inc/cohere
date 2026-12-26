package flow

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * A chainable type, a query builder or a validator, hands back itself around a type of its own making:
 *
 *	interface Shape<Held> { readonly held: Held; many(): Shape<Held[]>; maybe(): Shape<Held | undefined> }
 *
 * Every step into one is a pair of types nobody has met, so nothing remembered ends the walk, and with n such methods
 * it goes into about n to the fourth pairs before its last step (#qnrcr3g). Under WalkOptions.StopsAtSelfMade a pair is
 * judged and not gone into where two pairs around it are of its own generic and made it themselves. So
 * `shape.many().many()` is judged, and what lies in it is not walked.
 *
 * The same generic is one interface, one class, or one alias of a type literal, whatever its type arguments
 * (genericOf). It's told by its symbol and never by type ids, as tsc's own isDeeplyNestedType tells it: an id says
 * which type was asked for first, so a finding would come and go with a line elsewhere that names the same type.
 *
 * A pair is made by one around it unless the walk came to it through that one's type arguments. `Shape<Dog[]>` is made
 * by the `Shape<Dog>` whose `many` returns it. In `Shape<Shape<Dog>>` the inner shape is what somebody wrote, or what
 * `shape(shape(dog))` inferred, so it's walked at any depth the walk has steps for.
 *
 * What the stop lets go is a hole that shows first in what a second call hands back, which takes a type that differs at
 * each step: `steps.next().next().held`, where `next(): Steps<Rest<All>>`. TestAHoleAMethodMakesIsReportedAtTheSecond
 * pins it for both rules.
 */
const selfMadeLimit = 2

// typePair is the two types of a pair, without how the walk came to them.
type typePair struct {
	source *checker.Type
	target *checker.Type
}

// around is a pair the walk is inside of. handed is what its two types were given as type arguments (handedTo), worked
// out the first time it's asked for.
type around struct {
	typePair
	handed      []*checker.Type
	handedKnown bool
}

/*
 * goneInto is a pair the walk went into. stoppedBy is the pairs around it that made the walk stop somewhere inside it,
 * and none where nothing did. What was found there holds wherever each of them would stop it again, and says nothing of
 * a place with fewer around it, where the walk goes further. So the pair is gone into again there (covers).
 */
type goneInto struct {
	entry
	stoppedBy []typePair
}

// genericOf is what every instantiation of one generic shares: the symbol of its interface or class, or of the alias a
// type literal is written under. It is nil for a type with no type arguments of its own to be told by.
func genericOf(subject *checker.Type) *ast.Symbol {
	if subject.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	if subject.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		return subject.Symbol()
	}
	if alias := subject.Alias(); alias != nil && len(alias.TypeArguments()) != 0 {
		return alias.Symbol()
	}
	return nil
}

// isOfOneGeneric is whether two pairs are of the same two generics, either way round, since a parameter's pair swaps
// its source and target.
func isOfOneGeneric(first typePair, second typePair) bool {
	source, target := genericOf(first.source), genericOf(first.target)
	if source == nil || target == nil {
		return false
	}
	otherSource, otherTarget := genericOf(second.source), genericOf(second.target)
	return source == otherSource && target == otherTarget || source == otherTarget && target == otherSource
}

// stopsAt is the places in walker.within of the two pairs that made pair themselves, nearest first, or 0 where fewer
// did.
func (walker *Walker) stopsAt(pair Pair) places {
	var by places
	met, count := typePair{pair.Source, pair.Target}, 0
	for place := len(walker.within) - 1; place >= 0; place-- {
		if !isOfOneGeneric(walker.within[place].typePair, met) || !walker.isMadeBy(met, place) {
			continue
		}
		by, count = by.with(place), count+1
		if count == selfMadeLimit {
			return by
		}
	}
	return 0
}

// isMadeBy is whether the walk came from the pair at place to met without going through what that pair was handed as
// type arguments.
func (walker *Walker) isMadeBy(met typePair, place int) bool {
	handed := walker.handedAt(place)
	isHanded := func(pair typePair) bool {
		return slices.Contains(handed, pair.source) || slices.Contains(handed, pair.target)
	}
	return !isHanded(met) && !slices.ContainsFunc(walker.within[place+1:], func(between around) bool {
		return isHanded(between.typePair)
	})
}

// handedAt is what the pair at place was handed as type arguments, by either of its types.
func (walker *Walker) handedAt(place int) []*checker.Type {
	outer := &walker.within[place]
	if !outer.handedKnown {
		outer.handed = walker.handedTo(walker.handedTo(nil, outer.source), outer.target)
		outer.handedKnown = true
	}
	return outer.handed
}

/*
 * handedTo adds to handed the type arguments of subject, and the types one step inside each. The step is for a generic
 * that reads a part of its argument by name, `Steps[0]` or `Fields['home']`, whose type the walk then meets without
 * having met the argument. One that reads two steps in is taken for having made what it finds there.
 */
func (walker *Walker) handedTo(handed []*checker.Type, subject *checker.Type) []*checker.Type {
	for _, argument := range walker.typeArgumentsOf(subject) {
		handed = append(handed, argument)
		handed = append(handed, membersOf(argument)...)
		if argument.Flags()&checker.TypeFlagsObject == 0 {
			continue
		}
		if walker.isSlotContainer(argument) {
			handed = append(handed, checker.CheckerGetTypeArguments(walker.typeChecker, argument)...)
			continue
		}
		for _, property := range checker.CheckerGetPropertiesOfType(walker.typeChecker, argument) {
			handed = append(handed, checker.CheckerGetTypeOfSymbol(walker.typeChecker, property))
		}
	}
	return handed
}

// typeArgumentsOf is the type arguments of a generic's instantiation, by its own reference or by its alias's.
func (walker *Walker) typeArgumentsOf(subject *checker.Type) []*checker.Type {
	if subject.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		return checker.CheckerGetTypeArguments(walker.typeChecker, subject)
	}
	return subject.Alias().TypeArguments()
}

// notRecorded is the place in walker.visited of a pair gone into and not remembered: one whose write types split, or a
// member of one whose own slots are judged again.
const notRecorded = -1

// places is a set of places in walker.within, a bit for each. The walk is never inside more pairs than it has steps.
type places uint64

func (set places) with(place int) places { return set | 1<<place }

// below is the places of set before place.
func (set places) below(place int) places { return set & (1<<place - 1) }

/*
 * goInto relates what lies in pair, with pair among those the walk is inside of. recorded is where in walker.visited it
 * is, or notRecorded. Where the walk stopped inside pair, it's marked with the pairs around it that made it stop, and
 * so is each pair around it that they stand around too, a function's and a union's as much as a generic's.
 *
 * A gap, by reasoning alone: a pair inside this one that was passed by while the walk was still inside it isn't marked
 * for a stop found later. Marking every pair recorded since would close it. That took eleven times the pairs in a ring
 * of sixteen generics that hold one another, and over 200,000 random sites it found nothing more.
 */
func (walker *Walker) goInto(pair Pair, depth int, recorded int) (Pair, bool) {
	if !walker.stopsAtSelfMade {
		return walker.inside(pair, depth)
	}
	place, stoppedOutside := len(walker.within), walker.stoppedBy
	walker.within = append(walker.within, around{typePair: typePair{pair.Source, pair.Target}})
	walker.stoppedBy = 0
	found, wrong := walker.inside(pair, depth)
	walker.within = walker.within[:place]
	stopped := walker.stoppedBy.below(place)
	if stopped != 0 && recorded != notRecorded {
		walker.markStopped(recorded, stopped)
	}
	walker.stoppedBy = stoppedOutside | stopped
	return found, wrong
}

// markStopped adds the pairs at by to those that stopped the walk inside the pair recorded at index.
func (walker *Walker) markStopped(index int, by places) {
	gone := &walker.visited[index]
	for place := range walker.within {
		if by&(1<<place) != 0 && !slices.Contains(gone.stoppedBy, walker.within[place].typePair) {
			gone.stoppedBy = append(gone.stoppedBy, walker.within[place].typePair)
		}
	}
}

// covers is whether the walk has gone into exactly key and would find no more there from where it stands: nothing
// stopped it inside, or each pair that did is around it now and would again. by is where those pairs stand. A pair the
// walk is still inside of covers itself, as a type that holds itself has to.
func (walker *Walker) covers(key entry) (by places, covered bool) {
	index, gone := walker.placeOf(key)
	if !gone {
		return 0, false
	}
	met := typePair{key.source, key.target}
	for _, stopping := range walker.visited[index].stoppedBy {
		place := slices.IndexFunc(walker.within, func(outer around) bool { return outer.typePair == stopping })
		if place < 0 || !walker.isMadeBy(met, place) {
			return 0, false
		}
		by = by.with(place)
	}
	return by, true
}
