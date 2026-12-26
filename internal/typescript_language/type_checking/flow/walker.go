package flow

import (
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// StepKind is how the walk moved from a type into one of its parts.
type StepKind string

const (
	StepElement      StepKind = "Element"
	StepProperty     StepKind = "Property"
	StepTypeArgument StepKind = "TypeArgument"
	StepReturn       StepKind = "Return"
	StepParameter    StepKind = "Parameter"
	StepBound        StepKind = "Bound"
)

// Step is one move into a part: an array's element, a tuple's element at Index, a property by Name, a
// container's type argument at Index (Name is the container, `Map`), a function's return, its parameter at
// Index, or the bound of its type parameter at Index, by Name.
type Step struct {
	Kind  StepKind
	Name  string
	Index int
}

// Pair is one part of a site's source related to the matching part of its target.
//
// Mutable is the slot's own mutability, read off the target: an element of `T[]` or a property without
// `readonly` can be written through the target's name, so whatever the source put there must be exactly
// what the target says. A `readonly` slot is read-only through the target, so a narrower source is fine
// there, and only the slots beneath it can still be holes.
//
// SourceReadonly is the source's own slot being `readonly`, read off the source's property. A read-only slot is
// covariant, so the value behind `readonly pet: Animal` may be a Dog, and a mutable target slot over it lets
// the wider type write a Cat there (#gvzdft9). tsc refuses a read-only array, tuple or map as its mutable form,
// so only a property sets it, and SourceProperty is that property, for a judge that asks where it was declared.
//
// SourceWrite and TargetWrite are a property's write types, under WalkOptions.WriteTypes, where either side's
// differs from its read type, Source and Target; both are nil where neither does.
type Pair struct {
	Source         *checker.Type
	Target         *checker.Type
	Path           []Step
	Mutable        bool
	SourceReadonly bool
	SourceProperty *ast.Symbol
	SourceWrite    *checker.Type
	TargetWrite    *checker.Type

	// Method is a pair of two methods' types (WalkOptions.Methods, or a literal's method site): the walk pairs
	// their parameters, each a MethodParameter, since tsc compares a method's parameters both ways, and their
	// returns, as a function's, Built when the method builds what it returns.
	Method          bool
	MethodParameter bool
	// Defaulted is a parameter pair whose Target, the parameter the value is passed to, has a default, and so takes
	// `undefined` too (#bbtfx99): `increment(..., value = 1)` is `value: number` to the checker.
	Defaulted bool
	// Bound is a pair of one type parameter's two bounds, under WalkOptions.Bounds, where a caller may pick a type
	// argument the source never allowed: Source is the target's bound, and Target the source's, as a parameter's are.
	Bound bool

	// Built is a function's or method's return it builds each call (returnsBuilt). Its own slots are no one else's, as
	// a Site's NewContainer's are, and what it holds may still be shared, so the walk goes on into it.
	Built bool

	// Literals are the literals a Built value is written as, when every way it is made is one (#jpdf48x): a
	// validator returning `{ valid: false, errors: [{ path }] }`. A part is Built in turn when that part of every
	// literal is a literal or a new container (partOf), so the walk knows how far down nobody else holds the value;
	// past the first part that may be held, there are none.
	Literals []*ast.Node

	// Narrowable is a container a type parameter's constraint holds in a field (#vnhypqh): the caller's value may
	// hold a narrower one there, `{ pets: Dog[] }` for `Pack extends { pets: Animal[] }`, so what the constraint
	// says it holds is no bound on what a write through a wider view can break.
	Narrowable bool
}

// Judge rules on one pair: wrong when the pair is the hole the rule exists for, and descend when the walk
// should go on into its parts. A rule that owns a whole type (nominal-class owns a class instance) stops
// the walk there, so two rules do not report one hole twice.
//
// A judge rules only where the target has an object part: a mutable slot exists only inside an array,
// tuple, container or object, and a class instance and an optional property are object types. A union with
// such a member has one, an intersection with an array-like or container member does, and so does a type
// parameter whose constraint has one (#53w68gt).
// So a site whose target has none (`const x: string = e`, a `number` argument) is never offered, which spares the
// checker its source on the most common sites (#m6tyg79). Generic indexed accesses are also offered,
// including primitive-valued ones (#xzpba0r).
type Judge func(pair Pair) (wrong bool, descend bool)

// maximumDepth bounds the walk. A recursive type meets its own pair first and stops on the visited set;
// this is for a type that keeps producing new ones, a generic instantiating itself deeper each level.
const maximumDepth = 8

// Walk relates a site's source to its target part by part, the way tsc related them when it accepted the
// site, and returns the first pair judge finds wrong. The pair it returns owns its Path; the Path a judge
// sees is the walker's, valid while the judge looks at that pair.
//
// What it pairs:
//
//	T[] and readonly T[]    the element, mutable unless the target is readonly; a tuple source pairs
//	                        each of its elements with the target's element
//	tuples                  element by element, mutable unless the target tuple is readonly
//	Map, Set, WeakMap,      the type arguments, mutable: their writes are methods, which tsc compares
//	WeakSet                 both ways (probe h04), so no structural walk could see them
//	ReadonlyMap,            the type arguments, read-only
//	ReadonlySet
//	functions               a single call signature each: the return, and the parameters with source
//	                        and target swapped, since a parameter is written by the caller; a generic
//	                        source first instantiated in the target's context, as tsc relates them
//	objects                 each property of the target the source also has, by name, mutable unless
//	                        the target's property is readonly; methods are skipped, unless Methods asks
//	                        for them, when a target method pairs as a function, never a mutable slot
//	unions                  a source union pairs each member; a target union pairs the members the
//	                        source is assignable to, and passes when any one of them passes
//	intersections           a target intersection pairs its array, tuple and container members with
//	                        the source; a source one meeting such a target pairs its members of that
//	                        kind assignable to the target alone. Under ObjectIntersections, a target's
//	                        object members too, and an intersection source's properties, unless it
//	                        has a primitive member
//	type parameters         a target parameter whose constraint has a writable slot is one mutable
//	                        slot, judged whole: its parts are no type the shim can build
//
// Index signatures outside arrays are not paired yet: whether one is readonly is an IndexInfo field the
// shim does not reach, and `Record<string, T>` is a map Adamic refuses in favor of `Map`. A lib generic
// whose writes are methods and is not in the list above relates the way tsc does.
//
// A fresh site is judged at its top only. Its parts are sites of their own, so descending would report
// one hole twice.
func (walker *Walker) Walk(site Site, judge Judge) (Pair, bool) {
	return walker.WalkWith(site, judge, WalkOptions{})
}

// WalkOptions widens one walk past what every rule's walk relates.
type WalkOptions struct {
	// ObjectIntersections pairs an intersection's object members and reads an intersection source's
	// properties, as the walk does an object's (#b9a0wgy). invariant-mutable asks for it: `{ pet: Animal } &
	// Named` written from `{ pet: Dog } & Named` is its hole, proven in Node. The other rules don't: an
	// intersection's members read one at a time are no slot of theirs, and every member paired was thousands
	// of false no-optional-widening findings on a frontend (#53w68gt). An intersection with a primitive
	// member (a brand) is never paired this way: its object member is a phantom.
	ObjectIntersections bool

	// Methods pairs a target's methods as functions (#gvzdft9 shape 5): tsc compares a method's parameters
	// in both directions, so `{ put(dog: Dog) }` passes as `{ put(animal: Animal): void }`, and a Cat passed
	// through the wider type reaches a method that reads it as a Dog, a TypeError in Node. invariant-mutable
	// asks for it and judges the parameters. The other rules don't: a method's class-typed parameter would
	// be the same hole again for nominal-class.
	Methods bool

	// WriteTypes pairs a property's write types beside its read types, Pair.SourceWrite and Pair.TargetWrite, where an
	// accessor pair splits them (#sjmasfj): Element's textContent reads string and takes string | null.
	// invariant-mutable asks for it and judges each direction. Such a pair is also judged where its read types are
	// one type, stays mutable in a container just built, and is gone into at every meeting (see relate). The other
	// rules judge what a slot holds, its read type, and none of their judges reads Mutable or a write type, so they
	// don't ask; TestOnlyAWalkAskingForWriteTypesSeesThem pins that a walk without it is offered neither.
	WriteTypes bool

	// Bounds offers the bounds of a generic function seen under two types, a Pair.Bound for each type parameter whose
	// bound in the target isn't assignable to its bound in the source (#v3jnc6w), as a method or as a property, and
	// walks on with the two type parameters matched. A bound with a type parameter left open is never offered, since
	// the checker may not be able to tell (failedBounds). invariant-mutable asks for it and reports the bound. A walk
	// that doesn't ask infers the source's type arguments there, and may read the bound itself in the source's type
	// parameter's place, as no-indexed-access-write's own walk does (matchedTo).
	Bounds bool

	// IndexedAccessOnly says the judge can report nothing but a pair whose target is an indexed access (#v3jnc6w), so
	// near the end of a large walk a pair whose types can lead to none in the steps left is passed by
	// (leadsToNoIndexedAccess). no-indexed-access-write asks for it, and it takes two thirds off a walk through Zod's
	// types. A judge that reports anything else would lose findings there, so no walk does it unasked:
	// TestOnlyAWalkForIndexedAccessesLeavesALatePair pins that.
	IndexedAccessOnly bool

	// StopsAtSelfMade has the walk judge a pair and not go into it where two pairs of its own generic around it made it
	// themselves (#qnrcr3g, selfMadeLimit): a query builder's methods hand back a builder of another type each, and
	// going into every one took a walk of 7,439 pairs for one site. invariant-mutable and no-indexed-access-write ask
	// for it. A hole that shows first in what a second such call hands back is let go, so no walk does it unasked.
	StopsAtSelfMade bool
}

// WalkWith is Walk with options.
func (walker *Walker) WalkWith(site Site, judge Judge, options WalkOptions) (Pair, bool) {
	top := Pair{Source: site.Source, Target: site.Target, Method: site.Method}
	if site.Fresh {
		wrong, _ := judge(top)
		return top, wrong
	}
	walker.judge, walker.newContainer, walker.freshElements = judge, site.NewContainer, site.FreshElements
	walker.objectIntersections = options.ObjectIntersections
	walker.methods = options.Methods
	walker.writeTypes = options.WriteTypes
	walker.bounds = options.Bounds
	walker.indexedAccessOnly = options.IndexedAccessOnly
	walker.stopsAtSelfMade = options.StopsAtSelfMade
	walker.overridden = site.Overridden
	walker.visited, walker.literalLists, walker.path = walker.visited[:0], walker.literalLists[:0], walker.path[:0]
	// A judge that panicked in the last walk may have left these set, and this one would go into nothing, or take
	// itself to be inside pairs it never met.
	walker.judgingSlots = false
	walker.within, walker.stoppedBy = walker.within[:0], 0
	if len(walker.visitedAt) > 0 {
		clear(walker.visitedAt)
	}
	found, wrong := walker.relate(top, 0)
	walker.judge, walker.overridden = nil, nil
	return found, wrong
}

// Walker relates the sites of one file, keeping what each walk would otherwise allocate for itself: the
// pairs a walk has gone into, the path to the pair it is on, and which pairs are assignable. One serves every rule
// that walks the file (WalkerFor), so the three rules also share what they ask the checker. Measured on a cold run of a
// large project, the per-walk maps, paths and pair lists, the per-site judges and each rule finding every
// site again were most of the three rules' 3.85M objects (#m6tyg79).
//
// Not safe for concurrent use, and it does not need to be: a file's rules run one at a time on the goroutine
// that owns the file, and a judge never starts a walk of its own.
type Walker struct {
	typeChecker *checker.Checker

	// judge and newContainer are the walk in progress's. newContainer is a site whose source container was
	// just built: its own slots are read-only to the walk, since no other name can write into them. See
	// Site.NewContainer.
	judge               Judge
	newContainer        bool
	freshElements       bool
	objectIntersections bool
	methods             bool
	writeTypes          bool
	bounds              bool
	indexedAccessOnly   bool
	stopsAtSelfMade     bool
	// overridden is the walk in progress's top-level target properties the value does not reach. See
	// Site.Overridden.
	overridden []string

	// visited is the pairs this walk has gone into, in the order it did, and visitedAt is the last place of each there
	// past visitedListLimit: most walks go into a handful, and a map made for each walk was a quarter of the rules'
	// objects. The judge is asked of a pair wherever it is met, and its parts are walked only the first time, or again
	// where fewer pairs around it stop the walk inside it (covers). So what a walk finds inside a pair can still depend
	// on the order it meets pairs in: one first gone into near maximumDepth isn't walked again with more steps left
	// (#y1hm78d), nor one found wrong under another member of a union (#85j4zmt), nor one whose parts a judge passed
	// for the way the walk came to them.
	visited   []goneInto
	visitedAt map[entry]int

	// within is the pairs the walk is inside of, the site's own first, under WalkOptions.StopsAtSelfMade alone, and
	// stoppedBy is which of them have stopped it inside the last of them. See goInto.
	within    []around
	stoppedBy places

	// oracle is what a test has this walker do to be held to. No rule sets it.
	oracle oracle

	// literalLists is each different list of literals this walk has met, so an entry holds a list by its number.
	literalLists [][]*ast.Node

	// judgingSlots is while the walk judges again the own slots of a pair it first met as just built, and goes no
	// further than them, and slotsPath is how many steps that pair is from the site. See enter.
	judgingSlots bool
	slotsPath    int

	// path is the steps from the site to the pair the walk is on. A pair's Path is a view of it.
	path []Step

	// assignable is the checker's answer for each pair asked, since the three rules ask the same pairs and
	// the checker builds a relation key for every ask, answered before or not.
	assignable map[[2]*checker.Type]bool

	// reach is what the walks of this file have worked out of each type they asked about: how many steps it is from an
	// indexed access. See reachesIndexedAccess.
	reach map[*checker.Type]reachKnown

	// sitesNode is the node whose sites are in sites: the first rule to reach a node finds them, and the
	// others listening there read them. See Listeners.
	sitesNode *ast.Node
	sites     []Site
}

/*
 * entry is a pair gone into, with everything of it that changes what the walk does with its parts, so going into it one
 * way never stands for going into it another (#ks3mzze):
 *
 *	method   its parameters are a method's, which tsc compares both ways, so the judge is asked of them
 *	spared   its own slots are no one else's, so they aren't mutable to the walk (sparesOwnSlots)
 *	literals the number of the whole list of literals a Built value is written as (numberOf), and 0 where there is
 *	         none: its parts are spared as far down as they are written there
 */
type entry struct {
	source   *checker.Type
	target   *checker.Type
	method   bool
	spared   bool
	literals int
}

// entryOf is the entry of pair where the walk stands.
func (walker *Walker) entryOf(pair Pair) entry {
	return entry{
		source:   pair.Source,
		target:   pair.Target,
		method:   pair.Method,
		spared:   walker.sparesOwnSlots(pair),
		literals: walker.numberOf(pair.Literals),
	}
}

// numberOf is the place of literals among the different lists this walk has met, from 1, and 0 for no literals. Every
// literal of the list counts: `[[a, b], [c]]` read as a tuple and then an array is a and b, and read as an array and
// then a tuple it is a and c.
func (walker *Walker) numberOf(literals []*ast.Node) int {
	if len(literals) == 0 {
		return 0
	}
	for index, list := range walker.literalLists {
		if slices.Equal(list, literals) {
			return index + 1
		}
	}
	walker.literalLists = append(walker.literalLists, literals)
	return len(walker.literalLists)
}

// visitedListLimit is how many pairs a walk looks through one by one before it looks them up in a map.
const visitedListLimit = 16

/*
 * oracle is how a test makes the walk plain, so that what it remembers can be held to a walk that remembers nothing
 * (TestAWalkThatStopsFindsWhatOneThatKeepsNothingFinds). keepsNothing goes into a pair wherever it's met, inside itself
 * too, for as many steps as it has. moreSteps is how many it has past maximumDepth, since what a pair met near the last
 * step loses is another question (#y1hm78d), and would drown this one.
 */
type oracle struct {
	keepsNothing bool
	moreSteps    int
}

// walkerKey is the walker's place in a file's cache.
const walkerKey = "flow.Walker"

// WalkerFor is the walker of ctx's file, made by the first rule that asks and shared by the rest. A
// context with no file cache gets a walker of its own each time, which shares nothing and judges the same.
// The walker is made empty and given the checker after, so the ask allocates no closure.
func WalkerFor(ruleContext rule.Context) *Walker {
	walker := rule.Cached(ruleContext.FileCache, walkerKey, func() *Walker { return &Walker{} })
	if walker.typeChecker == nil {
		walker.typeChecker = ruleContext.TypeChecker
	}
	return walker
}

// NewWalker is a walker over typeChecker that shares nothing yet.
func NewWalker(typeChecker *checker.Checker) *Walker {
	return &Walker{typeChecker: typeChecker}
}

// IsAssignable is the checker's isTypeAssignableTo, asked once per pair in the file.
func (walker *Walker) IsAssignable(source *checker.Type, target *checker.Type) bool {
	key := [2]*checker.Type{source, target}
	if answer, asked := walker.assignable[key]; asked {
		return answer
	}
	answer := checker.CheckerIsTypeAssignableTo(walker.typeChecker, source, target)
	if walker.assignable == nil {
		walker.assignable = map[[2]*checker.Type]bool{}
	}
	walker.assignable[key] = answer
	return answer
}

// WidenedType is the checker's getWidenedType: a fresh literal's type without its freshness or its literal
// property types.
func (walker *Walker) WidenedType(subjectType *checker.Type) *checker.Type {
	return checker.CheckerGetWidenedType(walker.typeChecker, subjectType)
}

// remains is how much of a pair is left to walk where it is met.
type remains int

const (
	// remainsNothing is a pair whose parts were walked in full, or are being walked.
	remainsNothing remains = iota
	// remainsOwnSlots is a pair whose parts were walked with its own slots spared.
	remainsOwnSlots
	// remainsAll is a pair the walk is to go into.
	remainsAll
)

/*
 * enter records that the walk goes into pair, and says how much of it is left to walk. Sparing a slot can only find
 * less, so a pair gone into as held covers the same pair just built, and one built from nothing written in view covers
 * what lies in the parts of one held or written as literals, and leaves their own slots to judge.
 *
 * Going into a pair again for no more than its own slots would lose findings, and not only time. A library's methods
 * often hand back their own type as built, Zod's `check()` among them, so everything after it would be met first two
 * steps nearer the last one, and not walked again where it comes back with more steps left (#y1hm78d). So a pair whose
 * own slots alone were spared has them judged again, and its parts are left as they are.
 */
func (walker *Walker) enter(pair Pair) remains {
	if walker.judgingSlots {
		// A member of the pair whose slots are judged stands where it does, and a part of it has just been judged.
		if len(pair.Path) == walker.slotsPath {
			return remainsAll
		}
		return remainsNothing
	}
	key := walker.entryOf(pair)
	if walker.oracle.keepsNothing {
		return remainsAll
	}
	held := entry{source: key.source, target: key.target, method: key.method}
	built := held
	built.spared = true
	for _, covering := range []entry{held, key} {
		if by, covered := walker.covers(covering); covered {
			walker.stoppedBy |= by
			return remainsNothing
		}
	}
	by, builtBefore := walker.covers(built)
	walker.record(key)
	if builtBefore {
		// Its parts are left as the built one's were, so they rest on whatever stopped the walk in there.
		walker.markStopped(len(walker.visited)-1, by)
		walker.stoppedBy |= by
		return remainsOwnSlots
	}
	return remainsAll
}

// record adds key to the pairs the walk has gone into.
func (walker *Walker) record(key entry) {
	walker.visited = append(walker.visited, goneInto{entry: key})
	if len(walker.visited) <= visitedListLimit {
		return
	}
	if walker.visitedAt == nil {
		walker.visitedAt = map[entry]int{}
	}
	if len(walker.visitedAt) == 0 {
		for index, gone := range walker.visited {
			walker.visitedAt[gone.entry] = index
		}
	}
	walker.visitedAt[key] = len(walker.visited) - 1
}

// placeOf is where in visited the walk last went into exactly key, and whether it did.
func (walker *Walker) placeOf(key entry) (int, bool) {
	if len(walker.visitedAt) != 0 {
		index, gone := walker.visitedAt[key]
		return index, gone
	}
	for index := len(walker.visited) - 1; index >= 0; index-- {
		if walker.visited[index].entry == key {
			return index, true
		}
	}
	return 0, false
}

func (walker *Walker) relate(pair Pair, depth int) (Pair, bool) {
	if pair.Source == nil || pair.Target == nil || depth > maximumDepth+walker.oracle.moreSteps {
		return Pair{}, false
	}
	// A pair whose write types split from its read types is more than its two read types, so it is judged even where
	// those are one type.
	splitWrites := pair.SourceWrite != nil || pair.TargetWrite != nil
	if pair.Source == pair.Target {
		// Two of one type have no part that differs, so the walk goes no further. The slot itself is still
		// judged when a read-only source slot is made writable here: the value behind it may be narrower than
		// the one type both name, and where a write type differs from the type both read.
		if !pair.Mutable || (!pair.SourceReadonly && !splitWrites) {
			return Pair{}, false
		}
		if wrong, _ := walker.judge(pair); wrong {
			pair.Path = slices.Clone(pair.Path)
			return pair, true
		}
		return Pair{}, false
	}
	if walker.indexedAccessOnly && walker.leadsToNoIndexedAccess(pair, depth) {
		// Its parts hold nothing to report in the steps left, which is what going into it here would have found.
		walker.enter(pair)
		return Pair{}, false
	}

	// The judge speaks of the slot, which may be readonly here and writable where these two types are met again, so
	// it's asked at every meeting. Only going into the pair is remembered, and only where the judge lets the walk in:
	// a method's parameter is judged whole, and a field of the same two types is gone into.
	wrong, descend := walker.judge(pair)
	if wrong {
		pair.Path = slices.Clone(pair.Path)
		return pair, true
	}
	if !descend {
		return Pair{}, false
	}
	// Judged, and not gone into or recorded as if it had been: met elsewhere with fewer around it, it's walked.
	if walker.stopsAtSelfMade {
		if by := walker.stopsAt(pair); by != 0 {
			walker.stoppedBy |= by
			return Pair{}, false
		}
	}
	// A pair whose write types split is gone into at every meeting, and never recorded.
	if splitWrites {
		return walker.goInto(pair, depth, notRecorded)
	}
	before, recorded := len(walker.visited), notRecorded
	left := walker.enter(pair)
	if len(walker.visited) > before {
		recorded = before
	}
	switch left {
	case remainsNothing:
		return Pair{}, false
	case remainsOwnSlots:
		walker.judgingSlots, walker.slotsPath = true, len(pair.Path)
		found, isWrong := walker.goInto(pair, depth, recorded)
		walker.judgingSlots = false
		return found, isWrong
	}
	return walker.goInto(pair, depth, recorded)
}

// inside relates what lies in pair, whose own slot is judged already: each member of a union or an intersection, or
// each part.
func (walker *Walker) inside(pair Pair, depth int) (Pair, bool) {
	// A union's members are paired as parts of the same slot, so the slot's own mutability was judged above,
	// on the whole pair, and is not judged again member by member: a `Handler | null` slot is not a `null`
	// slot a handler could be written into. Before this, every element seen as an `Element` reported its
	// `onfullscreenchange` this way, on all four consumers (#drbrp8c). What lies inside each member keeps its
	// own mutability.
	if pair.Source.Flags()&checker.TypeFlagsUnion != 0 {
		for _, member := range pair.Source.Types() {
			if found, isWrong := walker.relate(Pair{
				Source:   member,
				Target:   pair.Target,
				Path:     pair.Path,
				Method:   pair.Method,
				Built:    pair.Built,
				Literals: pair.Literals,
			}, depth+1); isWrong {
				return found, true
			}
		}
		return Pair{}, false
	}
	if pair.Target.Flags()&checker.TypeFlagsUnion != 0 {
		var first Pair
		failed := false
		for _, member := range pair.Target.Types() {
			if !walker.IsAssignable(pair.Source, member) {
				continue
			}
			found, isWrong := walker.relate(Pair{
				Source:   pair.Source,
				Target:   member,
				Path:     pair.Path,
				Method:   pair.Method,
				Built:    pair.Built,
				Literals: pair.Literals,
			}, depth+1)
			if !isWrong {
				return Pair{}, false
			}
			if !failed {
				first, failed = found, true
			}
		}
		return first, failed
	}
	/*
	 * An intersection's array, tuple or container member is paired like a union's, its slot judged whole
	 * above (#53w68gt). A target intersection's value is every member at once, so a write through its array
	 * member reaches the source: that member is related to the whole source. A source intersection meeting
	 * an array-like or container target is related through its members of that kind assignable to the
	 * target alone, since their slots are the ones the target's names reach.
	 *
	 * Only those members. Pairing every member reached two shapes no ruling covers: a branded primitive
	 * (`string & { readonly [brand]?: ... }`), whose phantom member no-optional-widening then read as an
	 * optional property a string literal lacks, thousands of findings on a frontend; and an intersection of
	 * object types (React props, typescript-eslint's RuleModuleWithName), hundreds more for
	 * invariant-mutable. Measured on the four consumers, and left for their own ruling.
	 */
	if pair.Target.Flags()&checker.TypeFlagsIntersection != 0 {
		objectMembers := walker.objectIntersections && !hasPrimitiveMember(pair.Target)
		for _, member := range pair.Target.Types() {
			if !walker.isSlotContainer(member) && (!objectMembers || member.Flags()&checker.TypeFlagsObject == 0) {
				continue
			}
			if found, isWrong := walker.relate(
				Pair{Source: pair.Source, Target: member, Path: pair.Path, Built: pair.Built, Literals: pair.Literals},
				depth+1,
			); isWrong {
				return found, true
			}
		}
		return Pair{}, false
	}
	if pair.Source.Flags()&checker.TypeFlagsIntersection != 0 && walker.isSlotContainer(pair.Target) {
		for _, member := range pair.Source.Types() {
			if !walker.isSlotContainer(member) || !walker.IsAssignable(member, pair.Target) {
				continue
			}
			if found, isWrong := walker.relate(
				Pair{Source: member, Target: pair.Target, Path: pair.Path, Built: pair.Built, Literals: pair.Literals},
				depth+1,
			); isWrong {
				return found, true
			}
		}
		return Pair{}, false
	}
	if pair.Target.Flags()&checker.TypeFlagsTypeParameter != 0 {
		return walker.typeParameterSlot(pair)
	}
	if pair.Source.Flags()&checker.TypeFlagsTypeParameter != 0 {
		return walker.sourceTypeParameterSlot(pair, depth)
	}
	return walker.parts(pair, depth)
}

// hasPrimitiveMember is an intersection with a member that is no object: `string & { readonly [brand]?: X }`,
// whose object member is a phantom the value never holds.
func hasPrimitiveMember(subjectType *checker.Type) bool {
	for _, member := range subjectType.Types() {
		if member.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsTypeParameter|checker.TypeFlagsIntersection) == 0 {
			return true
		}
	}
	return false
}

// IsClassInstance is the instance side of a class, generic or not: `Box<Dog>`, `Shelter`. The class's own
// constructor type (`typeof Shelter`) carries the class's symbol too, and is not one.
func IsClassInstance(subjectType *checker.Type) bool {
	if subjectType == nil || subjectType.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	if subjectType.ObjectFlags()&checker.ObjectFlagsClass != 0 {
		return true
	}
	return subjectType.ObjectFlags()&checker.ObjectFlagsReference != 0 && subjectType.Target() != nil &&
		subjectType.Target().ObjectFlags()&checker.ObjectFlagsClass != 0
}

// isSlotContainer is an array, a tuple or a library container: the slots the walk pairs by position or by
// type argument, as opposed to by property name.
func (walker *Walker) isSlotContainer(subjectType *checker.Type) bool {
	if IsArrayLike(walker.typeChecker, subjectType) {
		return true
	}
	_, _, isContainer := containerOf(subjectType)
	return isContainer
}

/*
 * typeParameterSlot judges a type parameter target as one mutable slot when its constraint has a writable
 * slot anywhere in it (#53w68gt). The walk cannot go into the parameter's parts: `Pack[number]` is no type
 * the shim can build, and relating the constraints alone compares `Animal[]` with `Animal[]` and misses the
 * hole the parameter hides, `const pack: Pack = narrow` with `Narrow extends Pack`, where `pack.push` stores
 * a `Pack[number]` into a value that holds only `Narrow[number]`. Judged mutable, invariant-mutable asks
 * whether the parameter is assignable back to the source, which a narrower source is not.
 *
 * Only a source that flows into the parameter: one assignable to it, and not merely the parameter narrowed.
 * Measured on the four consumers, the walk otherwise met three shapes that are no flow at all:
 *   - `clone: <T extends this>() => T` seen under two receivers pairs one signature's `T` with the
 *     other's, two unrelated parameters;
 *   - a source union pairs every member, so `readonly Entity[]` met the parameter `Entity` it is not
 *     assignable to;
 *   - `{} & T` into `T` is `T` with its nullishness ruled out, whose parts are `T`'s own.
 * An `any` or `never` source is no value the slot could be shared with either.
 */
func (walker *Walker) typeParameterSlot(pair Pair) (Pair, bool) {
	if pair.Source.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsNever) != 0 ||
		!walker.IsAssignable(pair.Source, pair.Target) {
		return Pair{}, false
	}
	if pair.Source.Flags()&checker.TypeFlagsIntersection != 0 && slices.Contains(pair.Source.Types(), pair.Target) {
		return Pair{}, false
	}
	constraint := checker.CheckerGetBaseConstraintOfType(walker.typeChecker, pair.Target)
	if constraint == nil || constraint == pair.Target || !walker.hasWritableSlot(constraint, 0) {
		return Pair{}, false
	}
	pair.Mutable = true
	if wrong, _ := walker.judge(pair); wrong {
		pair.Path = slices.Clone(pair.Path)
		return pair, true
	}
	return Pair{}, false
}

/*
 * sourceTypeParameterSlot relates a type parameter source (#sse0s6s), the mirror of typeParameterSlot. The
 * parameter's value is whatever its caller passed: its constraint, or anything narrower.
 *
 * In general the walk goes on through the constraint, the value the parameter holds at least. `Pack extends
 * Dog[]` seen as `Animal[]` is then `Dog[]` seen as `Animal[]`, and the same for a Map or an object with a
 * writable field (Adamic's type_rules_parameter_* rows, and probes p1_* on #sse0s6s: tsc 6.0.3 accepts each and
 * Node reads `undefined` as the dog's bark). A class instance constraint (`this` among them) is then the class,
 * whose fields are its own declared ones, and a class instance target is nominal-class's either way.
 *
 * One shape the constraint can't show: a parameter that is itself a container, seen as a mutable container.
 * `Pack extends Animal[]` seen as `Animal[]` relates the constraint to itself, yet the caller's `Dog[]` is what
 * pack holds, and a Cat pushed through the view lands among the dogs (probe p1_constraint_is_the_target). There
 * the parameter is one mutable slot, judged whole as a target parameter is: invariant-mutable asks whether the
 * target is assignable back to the parameter, which a type other than the parameter never is.
 *
 * Judged whole everywhere, it gave findings on a large project with no Node probe behind any of them: a
 * `T extends Element` given to `IntersectionObserver.observe`, a `{ content: string }` filter over a generic turn,
 * a spread of that turn, and a document whose readonly slot the whole judgment ignored. A parameter seen as a wider
 * object can hold a narrower writable field only through an instantiation that narrows one, where a container's
 * elements are what every instantiation narrows. A field holding a container under a parameter
 * (`Pack extends { pets: Animal[] }` seen as `{ pets: Animal[] }`) is the gap this leaves.
 */
func (walker *Walker) sourceTypeParameterSlot(pair Pair, depth int) (Pair, bool) {
	constraint := checker.CheckerGetBaseConstraintOfType(walker.typeChecker, pair.Source)
	if constraint == nil || constraint == pair.Source {
		return Pair{}, false
	}
	if IsClassInstance(pair.Target) || !walker.isSlotContainer(constraint) || !walker.isSlotContainer(pair.Target) ||
		!walker.hasWritableSlot(pair.Target, 0) {
		pair.Source = constraint
		if found, wrong := walker.narrowableFields(pair, depth); wrong {
			return found, true
		}
		return walker.relate(pair, depth+1)
	}
	pair.Mutable = true
	if wrong, _ := walker.judge(pair); wrong {
		pair.Path = slices.Clone(pair.Path)
		return pair, true
	}
	return Pair{}, false
}

/*
 * narrowableFields judges each field of a type parameter's constraint that holds a container, seen through a
 * target field whose container is writable (#vnhypqh). `Pack extends { pets: Animal[] }` seen as `{ pets:
 * Animal[] }` relates the constraint's `pets` to the target's, the same type, yet the caller's `{ pets: Dog[] }` is
 * what the parameter holds, and a Cat pushed through the view lands among the dogs (probe p5 on the task: tsc
 * 6.0.3 accepts it and Node reads `undefined` as a dog's bark). The field is Narrowable: what it holds may be
 * narrower than the constraint says.
 *
 * The constraint's own fields only, a bound over a known gap: a container behind a field of a field is the same
 * hole (`Pack extends { home: { pets: Animal[] } }`, probe p6 on #vnhypqh, Node throws alike), and it stays
 * unjudged, #k96ahyf. The DOM puts one under every element (`ownerDocument.adoptedStyleSheets`), so at any depth
 * every `T extends Element` given to an observer would report; telling a deep container an instantiation can
 * narrow from the DOM's is that task's question.
 */
func (walker *Walker) narrowableFields(pair Pair, depth int) (Pair, bool) {
	if pair.Source.Flags()&checker.TypeFlagsObject == 0 || pair.Target.Flags()&checker.TypeFlagsObject == 0 ||
		IsClassInstance(pair.Source) || walker.isSlotContainer(pair.Source) {
		return Pair{}, false
	}
	for _, property := range checker.CheckerGetPropertiesOfType(walker.typeChecker, pair.Target) {
		if property.Flags()&ast.SymbolFlagsMethod != 0 {
			continue
		}
		sourceProperty := checker.CheckerGetPropertyOfType(walker.typeChecker, pair.Source, property.Name())
		if sourceProperty == nil {
			continue
		}
		source := checker.CheckerGetTypeOfSymbol(walker.typeChecker, sourceProperty)
		target := checker.CheckerGetTypeOfSymbol(walker.typeChecker, property)
		if !walker.isSlotContainer(source) || !walker.isSlotContainer(target) || !walker.hasWritableSlot(target, 0) {
			continue
		}
		step := Step{Kind: StepProperty, Name: property.Name(), Index: -1}
		walker.path = append(walker.path[:len(pair.Path)], step)
		field := Pair{Source: source, Target: target, Path: walker.path, Mutable: true, Narrowable: true}
		wrong, _ := walker.judge(field)
		walker.path = walker.path[:len(pair.Path)]
		if wrong {
			field.Path = slices.Clone(append(slices.Clip(pair.Path), step))
			return field, true
		}
	}
	return Pair{}, false
}

/*
 * hasWritableSlot is a type with a slot a write reaches: an element of a mutable array or tuple, the
 * contents of a mutable container, or a property that is not readonly (methods aside, as in parts), at any
 * depth below a readonly one, since `readonly items: Animal[]` still holds a mutable array.
 */
func (walker *Walker) hasWritableSlot(subjectType *checker.Type, depth int) bool {
	if subjectType == nil || depth > maximumDepth {
		return false
	}
	if subjectType.Flags()&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0 {
		for _, member := range subjectType.Types() {
			if walker.hasWritableSlot(member, depth+1) {
				return true
			}
		}
		return false
	}
	if checker.CheckerIsArrayType(walker.typeChecker, subjectType) {
		return !isNamed(subjectType, "ReadonlyArray") ||
			walker.hasWritableSlot(walker.typeArgument(subjectType, 0), depth+1)
	}
	if checker.IsTupleType(subjectType) {
		if !subjectType.TargetTupleType().IsReadonly() {
			return true
		}
		return slices.ContainsFunc(checker.CheckerGetTypeArguments(
			walker.typeChecker,
			subjectType,
		), func(element *checker.Type) bool {
			return walker.hasWritableSlot(element, depth+1)
		})
	}
	if _, readonly, isContainer := containerOf(subjectType); isContainer {
		return !readonly || slices.ContainsFunc(checker.CheckerGetTypeArguments(
			walker.typeChecker,
			subjectType,
		), func(argument *checker.Type) bool {
			return walker.hasWritableSlot(argument, depth+1)
		})
	}
	if subjectType.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	for _, property := range checker.CheckerGetPropertiesOfType(walker.typeChecker, subjectType) {
		if property.Flags()&ast.SymbolFlagsMethod != 0 {
			continue
		}
		if !checker.CheckerIsReadonlySymbol(walker.typeChecker, property) ||
			walker.hasWritableSlot(checker.CheckerGetTypeOfSymbol(walker.typeChecker, property), depth+1) {
			return true
		}
	}
	return false
}

// into relates part, one step below pair, with the step on the path while the part is judged.
func (walker *Walker) into(pair Pair, part Pair, step Step, depth int) (Pair, bool) {
	walker.path = append(walker.path[:len(pair.Path)], step)
	part.Path = walker.path
	found, wrong := walker.relate(part, depth+1)
	walker.path = walker.path[:len(pair.Path)]
	return found, wrong
}

// sparesOwnSlots is whether pair's own slots are no one else's: a return its function builds, or a container the site
// just built, where writing through the wider type reaches only this value. Its parts' own slots keep their mutability,
// unless the site built its elements too (Site.FreshElements), whose own slots are then no one else's either.
func (walker *Walker) sparesOwnSlots(pair Pair) bool {
	return pair.Built || walker.newContainer && len(pair.Path) == 0 ||
		walker.freshElements && len(pair.Path) == 1 && pair.Path[0].Kind == StepElement
}

// parts relates the parts of two types that are not unions, one at a time in the order they are listed,
// and stops at the first that is wrong.
func (walker *Walker) parts(pair Pair, depth int) (Pair, bool) {
	source, target := pair.Source, pair.Target
	ownSlotsShared := !walker.sparesOwnSlots(pair)

	if checker.CheckerIsArrayType(walker.typeChecker, target) {
		targetElement := walker.typeArgument(target, 0)
		mutable := ownSlotsShared && !isNamed(target, "ReadonlyArray")
		switch {
		case checker.CheckerIsArrayType(walker.typeChecker, source):
			step := Step{Kind: StepElement, Index: -1}
			built, literals := walker.partOf(pair.Literals, step)
			return walker.into(pair, Pair{
				Source:   walker.typeArgument(source, 0),
				Target:   targetElement,
				Mutable:  mutable,
				Built:    built,
				Literals: literals,
			},
				step, depth)
		case checker.IsTupleType(source):
			step := Step{Kind: StepElement, Index: -1}
			built, literals := walker.partOf(pair.Literals, step)
			for _, element := range checker.CheckerGetTypeArguments(walker.typeChecker, source) {
				if found, wrong := walker.into(
					pair,
					Pair{Source: element, Target: targetElement, Mutable: mutable, Built: built, Literals: literals},
					step,
					depth,
				); wrong {
					return found, true
				}
			}
		}
		return Pair{}, false
	}
	if checker.IsTupleType(target) {
		if !checker.IsTupleType(source) {
			return Pair{}, false
		}
		mutable := ownSlotsShared && !target.TargetTupleType().IsReadonly()
		sourceElements := checker.CheckerGetTypeArguments(walker.typeChecker, source)
		targetElements := checker.CheckerGetTypeArguments(walker.typeChecker, target)
		for index := 0; index < len(sourceElements) && index < len(targetElements); index++ {
			step := Step{Kind: StepElement, Index: index}
			built, literals := walker.partOf(pair.Literals, step)
			if found, wrong := walker.into(pair, Pair{
				Source:   sourceElements[index],
				Target:   targetElements[index],
				Mutable:  mutable,
				Built:    built,
				Literals: literals,
			},
				step, depth); wrong {
				return found, true
			}
		}
		return Pair{}, false
	}
	if container, readonly, isContainer := containerOf(target); isContainer {
		sourceContainer, _, sourceIsContainer := containerOf(source)
		if !sourceIsContainer ||
			strings.TrimPrefix(sourceContainer, "Readonly") != strings.TrimPrefix(container, "Readonly") {
			return Pair{}, false
		}
		sourceArguments := checker.CheckerGetTypeArguments(walker.typeChecker, source)
		targetArguments := checker.CheckerGetTypeArguments(walker.typeChecker, target)
		for index := 0; index < len(sourceArguments) && index < len(targetArguments); index++ {
			if found, wrong := walker.into(pair, Pair{
				Source:  sourceArguments[index],
				Target:  targetArguments[index],
				Mutable: ownSlotsShared && !readonly,
			},
				Step{Kind: StepTypeArgument, Name: container, Index: index}, depth); wrong {
				return found, true
			}
		}
		return Pair{}, false
	}
	// An intersection source is read property by property under ObjectIntersections, since a property
	// lookup on an intersection finds it in whichever member holds it.
	sourceIsObject := source.Flags()&checker.TypeFlagsObject != 0 ||
		(walker.objectIntersections && source.Flags()&checker.TypeFlagsIntersection != 0 && !hasPrimitiveMember(source))
	if target.Flags()&checker.TypeFlagsObject == 0 || !sourceIsObject {
		return Pair{}, false
	}
	targetSignatures := checker.CheckerGetSignaturesOfType(walker.typeChecker, target, checker.SignatureKindCall)
	sourceSignatures := checker.CheckerGetSignaturesOfType(walker.typeChecker, source, checker.SignatureKindCall)
	if len(targetSignatures) == 1 && len(sourceSignatures) == 1 {
		sourceSignature, targetSignature, bounds := walker.inContextOf(sourceSignatures[0], targetSignatures[0])
		built, literals := walker.returnsBuilt(source)
		// A function's return is paired, and a method's as a function's is (#y0ejf6a): `all(): Dog[] { return
		// this.dogs }` seen as `all(): Animal[]` hands out the array its object still holds. Unless the function builds
		// what it returns, every call, which nobody else then holds (#jpdf48x).
		if found, wrong := walker.into(pair, Pair{
			Source:   checker.CheckerGetReturnTypeOfSignature(walker.typeChecker, sourceSignature),
			Target:   checker.CheckerGetReturnTypeOfSignature(walker.typeChecker, targetSignature),
			Built:    built,
			Literals: literals,
		}, Step{Kind: StepReturn, Index: -1}, depth); wrong {
			return found, true
		}
		sourceParameters := checker.ParametersOfSignature(sourceSignature)
		targetParameters := checker.ParametersOfSignature(targetSignature)
		// Positional parameters pair by position, and the pairing stops at a rest parameter on either side,
		// whose type is a tuple or array of everything after it rather than one parameter's type.
		for index := 0; index < len(sourceParameters) && index < len(targetParameters); index++ {
			if isRestParameter(sourceParameters[index]) || isRestParameter(targetParameters[index]) {
				break
			}
			if found, wrong := walker.into(pair, Pair{
				Source:          checker.CheckerGetTypeOfSymbol(walker.typeChecker, targetParameters[index]),
				Target:          checker.CheckerGetTypeOfSymbol(walker.typeChecker, sourceParameters[index]),
				MethodParameter: pair.Method,
				Defaulted:       hasInitializer(sourceParameters[index]),
			}, Step{Kind: StepParameter, Name: sourceParameters[index].Name(), Index: index}, depth); wrong {
				return found, true
			}
		}
		if found, wrong := walker.judgeBounds(pair, bounds); wrong {
			return found, true
		}
	}
	// A class's `prototype` is not writable: assigning it throws in strict code before anything is stored,
	// so a constructor's `prototype` is a read-only slot (Node probe on #b9a0wgy). Read-only, not skipped:
	// nominal-class still judges what it holds, and skipping it dropped some of its findings. The value decides it,
	// the source: through an intersection target the walk meets `{ prototype: object }` alone, with no construct
	// signature of its own. Every `() => typeof Entity` resolver was a finding this way.
	isConstructor := len(
		checker.CheckerGetSignaturesOfType(walker.typeChecker, source, checker.SignatureKindConstruct),
	) > 0 ||
		len(checker.CheckerGetSignaturesOfType(walker.typeChecker, target, checker.SignatureKindConstruct)) > 0
	for _, property := range checker.CheckerGetPropertiesOfType(walker.typeChecker, target) {
		if len(pair.Path) == 0 && slices.Contains(walker.overridden, property.Name()) {
			continue
		}
		if property.Flags()&ast.SymbolFlagsMethod != 0 {
			if !walker.methods {
				continue
			}
			// A method is a function the caller passes into, never a slot the walk writes: see WalkOptions.
			if sourceProperty := checker.CheckerGetPropertyOfType(
				walker.typeChecker,
				source,
				property.Name(),
			); sourceProperty != nil {
				sourceMethod := checker.CheckerGetTypeOfSymbol(walker.typeChecker, sourceProperty)
				targetMethod := checker.CheckerGetTypeOfSymbol(walker.typeChecker, property)
				if found, wrong := walker.into(pair, Pair{Source: sourceMethod, Target: targetMethod, Method: true},
					Step{Kind: StepProperty, Name: property.Name(), Index: -1}, depth); wrong {
					return found, true
				}
			}
			continue
		}
		readonly := checker.CheckerIsReadonlySymbol(walker.typeChecker, property) ||
			(isConstructor && property.Name() == "prototype")
		sourceProperty := checker.CheckerGetPropertyOfType(walker.typeChecker, source, property.Name())
		if sourceProperty == nil {
			continue
		}
		step := Step{Kind: StepProperty, Name: property.Name(), Index: -1}
		built, literals := walker.partOf(pair.Literals, step)
		part := Pair{
			Source:         checker.CheckerGetTypeOfSymbol(walker.typeChecker, sourceProperty),
			Target:         checker.CheckerGetTypeOfSymbol(walker.typeChecker, property),
			Mutable:        ownSlotsShared && !readonly,
			SourceReadonly: checker.CheckerIsReadonlySymbol(walker.typeChecker, sourceProperty),
			SourceProperty: sourceProperty,
			Built:          built,
			Literals:       literals,
		}
		if walker.writeTypes {
			part.SourceWrite, part.TargetWrite = walker.writeTypesOf(part, sourceProperty, property)
			// A container just built is held by no other name, but a split pair's view is two names in itself: what
			// it writes, it reads back as another type (Adamic's `new Field()` seen as a split pair, then given null).
			part.Mutable = part.Mutable || (part.SourceWrite != nil && !readonly)
		}
		if found, wrong := walker.into(pair, part, step, depth); wrong {
			return found, true
		}
	}
	return Pair{}, false
}

// writeTypesOf is a property pair's two write types where either differs from its read type, and nil for both where
// neither does. Only an accessor pair's can: a field reads and takes one type.
func (walker *Walker) writeTypesOf(part Pair, sourceProperty *ast.Symbol, property *ast.Symbol) (
	*checker.Type,
	*checker.Type,
) {
	if (sourceProperty.Flags()|property.Flags())&ast.SymbolFlagsSetAccessor == 0 {
		return nil, nil
	}
	sourceWrite := checker.CheckerGetWriteTypeOfSymbol(walker.typeChecker, sourceProperty)
	targetWrite := checker.CheckerGetWriteTypeOfSymbol(walker.typeChecker, property)
	if sourceWrite == part.Source && targetWrite == part.Target {
		return nil, nil
	}
	return sourceWrite, targetWrite
}

/*
 * inContextOf is two signatures as tsc relates them (compareSignaturesRelated, #bbtfx99): a source with type
 * parameters of its own is instantiated in the context of the target's canonical signature, its type arguments
 * inferred from the target's parameters and return. Each signature's parts are otherwise in its own type
 * parameters, and pairing them as they stand paired one `T` with an unrelated other: Promise's
 * `then<TResult1, TResult2>` seen under two promises was thousands of findings on the consumers, the shape #53w68gt
 * measured for `clone<T>`, and a generic function's `Promise<RowType[]>` reached `then` with two unrelated
 * `RowType`s. A target alone with type parameters is compared as it stands, as tsc compares it.
 *
 * One declared function seen under two types is matched to itself instead, type parameter for type parameter
 * (matchedTo), wherever its bounds hold or the walk is offered those that fail, which then come with it to be judged.
 * Inferring can only guess at what the match knows, and it was 70% of a walk through Zod's types with nothing matched
 * (#v3jnc6w).
 */
func (walker *Walker) inContextOf(
	source *checker.Signature,
	target *checker.Signature,
) (*checker.Signature, *checker.Signature, []failedBound) {
	if len(source.TypeParameters()) == 0 || slices.Equal(source.TypeParameters(), target.TypeParameters()) {
		return source, target, nil
	}
	if matched, bounds := walker.matchedTo(source, target); matched != nil {
		return matched, target, bounds
	}
	canonicalTarget := checker.CheckerGetCanonicalSignature(walker.typeChecker, target)
	// No inference context and no comparer, as tsc's relater passes: the comparer is then assignability.
	return checker.CheckerInstantiateSignatureInContextOf(
		walker.typeChecker,
		source,
		canonicalTarget,
		nil,
		nil,
	), canonicalTarget, nil
}

// failedBound is a type parameter two views of one function share, whose bound in the target isn't assignable to its
// bound in the source, both written in the target's type parameters.
type failedBound struct {
	name   string
	index  int
	source *checker.Type
	target *checker.Type
}

/*
 * matchedTo is source with its type parameters read as target's, one for one, and the bounds the match leaves to judge
 * (failedBounds), or nil where the caller is to infer: where the two aren't one declaration with as many type
 * parameters each, and where a bound fails that no judge is offered.
 *
 * Type arguments don't exist at run time, so a source's body already holds for every argument its bounds allow, the
 * caller's own among them, and a part that differs only under some other argument is no hole. That is Adamic's ruling
 * on #v3jnc6w.
 *
 * Where a bound fails, inferring reads the source's type parameter as its bound, and may say of a slot that always
 * holds the caller's own argument that it holds less. So a walk offered the bounds matches at a bound with no type
 * parameter left open, and its judge reports the bound itself, which is a hole for certain. At a bound left open it
 * infers, since that one may be no hole.
 *
 * A walk that isn't offered them infers at both, and what it finds may be the only sign of a hole, or none at all: the
 * `T['_zod']['optout']` that Zod's `pipe<T>` returns is always the caller's, and is found wrong in a Zod schema seen as
 * a ZodType. no-indexed-access-write walks so, and leaves a site to invariant-mutable only once a second walk has found
 * a closed bound that fails there (loosensAClosedBound, #3hqeabv). One walk can't do both. A value seen as a union is
 * fine when one member is, so a walk that passed by a member for its bound would clear the whole site, though that rule
 * may have cleared it by another member and report nothing.
 */
func (walker *Walker) matchedTo(
	source *checker.Signature,
	target *checker.Signature,
) (*checker.Signature, []failedBound) {
	if source.Declaration() == nil ||
		source.Declaration() != target.Declaration() ||
		len(source.TypeParameters()) != len(target.TypeParameters()) {
		return nil, nil
	}
	bounds, hold := walker.failedBounds(source, target)
	if !hold && (len(bounds) == 0 || !walker.bounds) {
		return nil, nil
	}
	return checker.CheckerGetSignatureInstantiation(
		walker.typeChecker,
		source,
		target.TypeParameters(),
		false,
		nil,
	), bounds
}

/*
 * failedBounds is each type parameter whose bound in target lets in an argument its bound in source doesn't: target's
 * is not assignable to source's, both written in target's type parameters.
 *
 *	interface Filler<X extends Animal> { fill<T extends X>(box: { value: T }): string }
 *	const dogs: Filler<Dog> = { fill: (box) => box.value.bark() };
 *	const animals: Filler<Animal> = dogs;
 *	animals.fill({ value: cat });
 *
 * There the two T's match and their bounds don't: a caller of animals may pick Animal, which dogs' body never allowed,
 * and it throws in Node. tsc accepts it, since it compares two views of one declaration with every type parameter
 * erased, and it does so for a function property as for a method.
 *
 * Only a bound with no type parameter left open on either side is handed back to judge (isClosed). While one is open,
 * "not assignable" can also mean the checker couldn't tell: `keyof Values & string` doesn't take
 * `NoInfer<keyof Values> & string` for some Values, though the two are one type. The function's own type parameters
 * count as open too. One that names another holds the same name on both sides, and what differs is the other's bound,
 * which is judged. So hold says whether every bound held, and is false with nothing handed back where only open ones
 * failed. A bound that is an open type parameter itself is a real hole this passes by (ob2 on #nxbvnaz).
 */
func (walker *Walker) failedBounds(source *checker.Signature, target *checker.Signature) ([]failedBound, bool) {
	var failed []failedBound
	hold := true
	inTarget := checker.NewTypeMapper(source.TypeParameters(), target.TypeParameters())
	for index, parameter := range source.TypeParameters() {
		sourceBound := checker.CheckerInstantiateType(walker.typeChecker, walker.boundOf(parameter), inTarget)
		targetBound := walker.boundOf(target.TypeParameters()[index])
		if targetBound == sourceBound || walker.IsAssignable(targetBound, sourceBound) {
			continue
		}
		hold = false
		if !walker.isClosed(targetBound) || !walker.isClosed(sourceBound) {
			continue
		}
		name := ""
		if symbol := parameter.Symbol(); symbol != nil {
			name = symbol.Name()
		}
		failed = append(failed, failedBound{name: name, index: index, source: sourceBound, target: targetBound})
	}
	return failed, hold
}

// isClosed is a type with no type parameter anywhere in it, however deep: the checker's permissive instantiation, which
// puts a wildcard in place of every one, gives the type itself back. The checker keeps that answer for each type. Its
// cheaper couldContainTypeVariables says yes of any object type written in place, `{ name: string }` too.
func (walker *Walker) isClosed(subjectType *checker.Type) bool {
	return checker.CheckerGetPermissiveInstantiation(walker.typeChecker, subjectType) == subjectType
}

// judgeBounds offers the judge each bound that failed at pair, a function's two types, and returns the first it finds
// wrong. A bound is judged whole, as a method's parameter is, and never gone into.
func (walker *Walker) judgeBounds(pair Pair, bounds []failedBound) (Pair, bool) {
	for _, bound := range bounds {
		step := Step{Kind: StepBound, Name: bound.name, Index: bound.index}
		walker.path = append(walker.path[:len(pair.Path)], step)
		judged := Pair{Source: bound.target, Target: bound.source, Path: walker.path, Bound: true}
		wrong, _ := walker.judge(judged)
		walker.path = walker.path[:len(pair.Path)]
		if wrong {
			judged.Path = slices.Clone(append(slices.Clip(pair.Path), step))
			return judged, true
		}
	}
	return Pair{}, false
}

// boundOf is the type every argument of a type parameter is assignable to: its constraint, or `unknown` with none.
func (walker *Walker) boundOf(parameter *checker.Type) *checker.Type {
	if constraint := walker.typeChecker.GetConstraintOfTypeParameter(parameter); constraint != nil {
		return constraint
	}
	return walker.typeChecker.GetUnknownType()
}

func (walker *Walker) typeArgument(subjectType *checker.Type, index int) *checker.Type {
	arguments := checker.CheckerGetTypeArguments(walker.typeChecker, subjectType)
	if index >= len(arguments) {
		return nil
	}
	return arguments[index]
}

// containers are the library generics whose writes are methods, and whether each is read-only.
var containers = map[string]bool{
	"Map": false, "Set": false, "WeakMap": false, "WeakSet": false,
	"ReadonlyMap": true, "ReadonlySet": true,
}

// containerOf names `subjectType`'s container and whether it is read-only, when `subjectType` is a reference to one
// declared in a declaration file. The file test stands in for "the library": Adamic ships its own `.d.ts` under noLib,
// so asking whether the symbol came from TypeScript's default library would miss Adamic's own Map.
func containerOf(subjectType *checker.Type) (string, bool, bool) {
	if subjectType.ObjectFlags()&checker.ObjectFlagsReference == 0 || subjectType.Target() == nil {
		return "", false, false
	}
	symbol := subjectType.Target().Symbol()
	if symbol == nil {
		return "", false, false
	}
	readonly, isContainer := containers[symbol.Name()]
	if !isContainer || !declaredInDeclarationFile(symbol) {
		return "", false, false
	}
	return symbol.Name(), readonly, true
}

// isNamed is a type reference whose generic target is the library type of that name.
func isNamed(subjectType *checker.Type, name string) bool {
	if subjectType.ObjectFlags()&checker.ObjectFlagsReference == 0 || subjectType.Target() == nil {
		return false
	}
	symbol := subjectType.Target().Symbol()
	return symbol != nil && symbol.Name() == name && declaredInDeclarationFile(symbol)
}

func declaredInDeclarationFile(symbol *ast.Symbol) bool {
	for _, declaration := range symbol.Declarations() {
		if sourceFile := ast.GetSourceFileOfNode(declaration); sourceFile != nil && sourceFile.IsDeclarationFile {
			return true
		}
	}
	return false
}

/*
 * returnsBuilt is a function or method that builds what it returns (#y0ejf6a, #jpdf48x): each of its declarations'
 * returns is a literal or a new container (isFresh, isNewContainer), so nobody else holds the value: `return
 * this.dogs.slice()`, `return [rex]`, `() => [rex]`. One declared with no body in a declaration file is the
 * library's, whose returns are taken as built: an iterator's `next()` hands back a new result each call, and was
 * hundreds of findings on the consumers when a method's return was first paired (#gvzdft9). One with no body in
 * the project's own source, an interface's or a function type's, is not, since whatever implements it may hand
 * back what it holds.
 */
func (walker *Walker) returnsBuilt(function *checker.Type) (bool, []*ast.Node) {
	symbol := function.Symbol()
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false, nil
	}
	var returned []*ast.Node
	for _, declaration := range symbol.Declarations() {
		body := declaration.Body()
		if body == nil {
			if sourceFile := ast.GetSourceFileOfNode(declaration); sourceFile == nil || !sourceFile.IsDeclarationFile {
				return false, nil
			}
			// The library's value is built, and what is written in it is not in view.
			returned = append(returned, nil)
			continue
		}
		if !ast.IsBlock(body) {
			returned = append(returned, body)
			continue
		}
		ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
			if expression := statement.AsReturnStatement().Expression; expression != nil {
				returned = append(returned, expression)
			}
			return false
		})
	}
	for _, expression := range returned {
		if expression != nil && !walker.isBuilt(expression, 0) {
			return false, nil
		}
	}
	return true, walker.literalsOf(returned, 0)
}

/*
 * partOf is the part at step of a value written as literals: Built when that part of every literal is itself a
 * literal or a new container, with the literals it is written as when every one is a literal. An array literal
 * with a spread or a hole, or an object literal whose last write of the part is a shorthand, a method or an accessor,
 * or comes before a spread or a computed name, may hold what someone else does there, so it is not Built. A literal
 * that does not write the part at all puts nothing in it.
 */
func (walker *Walker) partOf(literals []*ast.Node, step Step) (bool, []*ast.Node) {
	if len(literals) == 0 {
		return false, nil
	}
	var parts []*ast.Node
	for _, literal := range literals {
		switch {
		case literal.Kind == ast.KindArrayLiteralExpression && step.Kind == StepElement:
			elements := literal.AsArrayLiteralExpression().Elements.Nodes
			for index, element := range elements {
				if element.Kind == ast.KindSpreadElement || element.Kind == ast.KindOmittedExpression {
					return false, nil
				}
				if step.Index < 0 || step.Index == index {
					parts = append(parts, element)
				}
			}
		case literal.Kind == ast.KindCallExpression && step.Kind == StepElement && step.Index < 0:
			// A `.map` whose callback returns only literals (mapsToFresh): its elements are those literals.
			parts = append(parts, mapReturns(literal)...)
		case literal.Kind == ast.KindObjectLiteralExpression && step.Kind == StepProperty:
			// The last write of the part is what the literal holds there: one after a spread overrides it, and a
			// spread, a computed name, a shorthand, a method or an accessor after the last assignment may be what is.
			var written *ast.Node
			readable := true
			for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
				name := property.Name()
				switch {
				case property.Kind == ast.KindSpreadAssignment:
					readable = false
				case name == nil || name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral:
					readable = false
				case name.Text() != step.Name:
				case property.Kind == ast.KindPropertyAssignment:
					written, readable = property.AsPropertyAssignment().Initializer, true
				case property.Kind == ast.KindShorthandPropertyAssignment &&
					property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer == nil:
					// `{ filters }` holds what the binding does, which isBuilt traces (#qq4haam).
					written, readable = name, true
				default:
					readable = false
				}
			}
			if !readable {
				return false, nil
			}
			if written != nil {
				parts = append(parts, written)
			}
		default:
			return false, nil
		}
	}
	for _, part := range parts {
		if !walker.isBuilt(part, 0) {
			return false, nil
		}
	}
	return true, walker.literalsOf(parts, 0)
}

// literalsOf is the object and array literals expressions are, through parentheses, a conditional's branches and a
// local binding's initializer (traced), a `null` or `undefined` adding none, and a `.map` building fresh elements
// (mapsToFresh) standing for the array of them; nil when any is something else, or nothing is a literal.
func (walker *Walker) literalsOf(expressions []*ast.Node, depth int) []*ast.Node {
	var literals []*ast.Node
	for _, expression := range expressions {
		if expression == nil {
			return nil
		}
		expression = ast.SkipParentheses(expression)
		switch {
		case expression.Kind == ast.KindObjectLiteralExpression || expression.Kind == ast.KindArrayLiteralExpression:
			literals = append(literals, expression)
		case expression.Kind == ast.KindConditionalExpression:
			conditional := expression.AsConditionalExpression()
			branches := walker.literalsOf([]*ast.Node{conditional.WhenTrue, conditional.WhenFalse}, depth)
			if branches == nil {
				return nil
			}
			literals = append(literals, branches...)
		case expression.Kind == ast.KindNullKeyword ||
			expression.Kind == ast.KindIdentifier && expression.Text() == "undefined":
		case mapsToFresh(expression):
			// A new array whose elements the callback builds, read by partOf as the literals it returns.
			literals = append(literals, ast.SkipParentheses(expression))
		default:
			initializer := walker.traced(expression, depth)
			if initializer == nil {
				return nil
			}
			traced := walker.literalsOf([]*ast.Node{initializer}, depth+1)
			if traced == nil {
				return nil
			}
			literals = append(literals, traced...)
		}
	}
	return literals
}

// isBuilt is an expression whose value is made right here, whole or as a new container, or a local binding of one
// (traced).
func (walker *Walker) isBuilt(expression *ast.Node, depth int) bool {
	if isFresh(expression) || isNewContainer(expression) {
		return true
	}
	initializer := walker.traced(expression, depth)
	return initializer != nil && walker.isBuilt(initializer, depth+1)
}

// maximumTraceDepth bounds a chain of bindings traced through one another, `const b = a` after `const a = [x]`.
const maximumTraceDepth = 4

/*
 * traced is the initializer of the local `const` expression names, when what it holds is no one else's by the time it
 * is returned (#qq4haam): `const filters = incoming.filters?.map(...)` then `return { ...incoming, filters }`. The
 * binding is a `const` declared in the function the expression is in, and the expression is its one reference there:
 * a second one may store it, pass it to a call, capture it in a closure, write through it, or put it in the result
 * twice, where two slots of different types reach one value (each a TypeError in Node; const-probe.tgz). References
 * are read through the checker, a shorthand's by its value symbol, and anything not decided by that is not traced,
 * which leaves the value held.
 */
func (walker *Walker) traced(expression *ast.Node, depth int) *ast.Node {
	unwrapped := ast.SkipParentheses(expression)
	if unwrapped.Kind != ast.KindIdentifier || depth >= maximumTraceDepth {
		return nil
	}
	symbol := walker.valueSymbol(unwrapped)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != ast.KindVariableDeclaration {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	list := declaration.Parent
	initializer := declaration.AsVariableDeclaration().Initializer
	if initializer == nil ||
		list == nil ||
		list.Kind != ast.KindVariableDeclarationList ||
		list.Flags&ast.NodeFlagsConst == 0 {
		return nil
	}
	function := ast.GetContainingFunction(unwrapped)
	if function == nil || ast.GetContainingFunction(declaration) != function || function.Body() == nil {
		return nil
	}
	references := 0
	only := true
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier &&
			node.Text() == unwrapped.Text() &&
			node != declaration.Name() &&
			walker.valueSymbol(node) == symbol {
			references++
			if node != unwrapped {
				only = false
			}
		}
		node.ForEachChild(visit)
		return !only
	}
	function.Body().ForEachChild(visit)
	if !only || references != 1 {
		return nil
	}
	return initializer
}

// valueSymbol is the symbol an identifier reads: a shorthand property's name reads the binding of that name.
func (walker *Walker) valueSymbol(identifier *ast.Node) *ast.Symbol {
	if parent := identifier.Parent; parent != nil &&
		parent.Kind == ast.KindShorthandPropertyAssignment &&
		parent.Name() == identifier {
		return walker.typeChecker.GetShorthandAssignmentValueSymbol(parent)
	}
	return walker.typeChecker.GetSymbolAtLocation(identifier)
}

// hasInitializer is a parameter declared with a default, `value = 1`, which a caller may leave out or pass
// `undefined` to though its type does not say so: tsc's getTypeOfParameter adds the `undefined` for it.
func hasInitializer(parameter *ast.Symbol) bool {
	declaration := parameter.ValueDeclaration()
	return declaration != nil && declaration.Kind == ast.KindParameter &&
		declaration.AsParameterDeclaration().Initializer != nil
}

// IsAssignableToParameter is source assignable to a parameter of type target, which takes `undefined` as well when
// it is Defaulted: then every member of source but `undefined` must be assignable.
func (walker *Walker) IsAssignableToParameter(source *checker.Type, target *checker.Type, defaulted bool) bool {
	if walker.IsAssignable(source, target) {
		return true
	}
	if !defaulted {
		return false
	}
	if source.Flags()&checker.TypeFlagsUnion == 0 {
		return source.Flags()&checker.TypeFlagsUndefined != 0
	}
	for _, member := range source.Types() {
		if member.Flags()&checker.TypeFlagsUndefined == 0 && !walker.IsAssignable(member, target) {
			return false
		}
	}
	return true
}

// isRestParameter is a parameter declared `...name`.
func isRestParameter(parameter *ast.Symbol) bool {
	declaration := parameter.ValueDeclaration()
	return declaration != nil && declaration.Kind == ast.KindParameter &&
		declaration.AsParameterDeclaration().DotDotDotToken != nil
}

// IsArrayLike is an array or a tuple, read-only or not.
func IsArrayLike(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	return checker.CheckerIsArrayType(typeChecker, subjectType) || checker.IsTupleType(subjectType)
}

// PathText is a path as a reader follows it from the whole value: `.pets[]`, `<Map value>`, `()`.
func PathText(path []Step) string {
	var text strings.Builder
	for _, step := range path {
		switch step.Kind {
		case StepElement:
			if step.Index >= 0 {
				text.WriteString("[" + strconv.Itoa(step.Index) + "]")
			} else {
				text.WriteString("[]")
			}
		case StepProperty:
			// A symbol's or a quoted name is bracketed, never its internal name: `\xfe@iterator@224` carries a
			// creation id that differs run to run (#y0ejf6a).
			switch name := type_checking.StablePropertyName(step.Name); {
			case strings.HasPrefix(name, "["):
				text.WriteString(name)
			case strings.HasPrefix(name, `"`):
				text.WriteString("[" + name + "]")
			default:
				text.WriteString("." + name)
			}
		case StepTypeArgument:
			text.WriteString("<" + step.Name + " " + containerArgumentName(step.Name, step.Index) + ">")
		case StepReturn:
			text.WriteString("()")
		case StepParameter:
			text.WriteString("(" + step.Name + ")")
		case StepBound:
			text.WriteString("<" + step.Name + ">")
		}
	}
	return text.String()
}

func containerArgumentName(container string, index int) string {
	switch strings.TrimPrefix(container, "Readonly") {
	case "Map", "WeakMap":
		if index == 0 {
			return "key"
		}
		return "value"
	}
	return "member"
}

// IsTypeParameterIndexedAccess recognizes T[K] and nested accesses such as T['inner']['value'].
// It does not expand constraints: other relations retaining a parameter need their own Node probe.
func IsTypeParameterIndexedAccess(subjectType *checker.Type) bool {
	if subjectType == nil || subjectType.Flags()&checker.TypeFlagsIndexedAccess == 0 {
		return false
	}
	// The access reached so far, walking in through each one's object type.
	current := subjectType
	for depth := 0; depth <= maximumDepth; depth++ {
		if current.Flags()&checker.TypeFlagsTypeParameter != 0 {
			return true
		}
		if current.Flags()&checker.TypeFlagsIndexedAccess == 0 {
			return false
		}
		current = current.AsIndexedAccessType().ObjectType()
	}
	return false
}
