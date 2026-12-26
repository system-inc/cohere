package adamic

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/invariant-mutable.json`.
var (
	invariantMutableText     = policy.MessageOf("adamic/invariant-mutable", "mutableWidening")
	readonlyMadeWritableText = policy.MessageOf("adamic/invariant-mutable", "readonlyMadeWritable")
	methodParameterText      = policy.MessageOf("adamic/invariant-mutable", "methodParameterNarrowed")
	typeParameterText        = policy.MessageOf("adamic/invariant-mutable", "typeParameterNarrowed")
)

// invariantMutableName is the rule's name for what its own value can't name: its Run, which asks whether
// invariantMutableClassGuard is as severe as this rule. The registry reads the Name field as written, so it stays a
// literal, and every guarded fixture panics if the two differ.
const invariantMutableName = "adamic/invariant-mutable"

// invariantMutableClassGuard is the rule that reports a class instance of other type arguments, where this one leaves
// it.
const invariantMutableClassGuard = "adamic/nominal-class"

// invariantMutableWalk is how InvariantMutable walks a site, and how another rule asks what it finds there
// (loosensAClosedBound). Object intersections are this rule's to pair, and no other's (#b9a0wgy).
var invariantMutableWalk = flow.WalkOptions{
	ObjectIntersections: true,
	Methods:             true,
	WriteTypes:          true,
	Bounds:              true,
	StopsAtSelfMade:     true,
}

/*
 * InvariantMutable reports a value seen through a wider type at a place that type lets you write (#drbrp8c).
 *
 *     invalid: const animals: Animal[] = dogs;             animals.push(cat) puts a cat in dogs
 *     invalid: const pen: { pet: Animal } = kennel;         pen.pet = cat does the same
 *     invalid: const animals: Map<string, Animal> = dogs;   animals.set('Tom', cat)
 *     valid:   const animals: readonly Animal[] = dogs;     nothing can be written through it
 *     valid:   const pen: { pet: Animal } = { pet: rex };   the literal is held by nobody else
 *
 * # The hole
 *
 * tsc relates a mutable location covariantly: an element of `Dog[]` is accepted where an element of
 * `Animal[]` is wanted, because reading one is safe. Writing one is not, and tsc lets the wider name
 * write. Each shape above is accepted by tsc 6.0.3 under strict and fails on Node with `dog.bark is not
 * a function` (probes h03, h04, h13, h19, h20 on #drbrp8c). Adamic's rule: a mutable location is
 * invariant and a `readonly` one is covariant, which is what tsc already does for `readonly T[]`.
 *
 * # How
 *
 * The file's flow.Walker finds every place a value goes into a typed slot and pairs the value's parts
 * with the slot's. At every pair the target marks mutable, whatever the wider type can write there must be
 * something the original can read: the target's slot type must be assignable to the source's. tsc already
 * proved the other direction when it accepted the site, so together the slot is invariant. That catches a
 * literal widened in a mutable slot (`{ kind: 'Circle' }` into `{ kind: string }`) and a callback slot
 * narrowed the wrong way, and leaves alone a slot whose two types differ only where writing back is safe, as
 * a DOM event handler's `this` does on every element seen as `Element`. An accessor pair a class's body or the
 * default library keeps coherent is judged per direction instead (#sjmasfj, throughWiderType): an `HTMLElement` seen
 * as a `Node` reads its textContent as string and takes string | null through either.
 *
 * A read-only source slot made writable is the same hole one step removed (#gvzdft9): `readonly pet: Animal`
 * is covariant, so it may hold a Dog, and `{ pet: Animal }` over it writes a Cat there. tsc accepts a read-only
 * property as a writable one, though it refuses `readonly T[]` as `T[]`, so the rule reports the property
 * whatever its two types are; readonlyMadeWritable says where not.
 *
 * A method taking a narrower parameter than the wider type passes is the hole a caller opens (#gvzdft9 shape 5):
 * tsc compares a method's parameters in both directions, so `{ put(dog: Dog) }` passes as `{ put(animal: Animal):
 * void }`, and a Cat passed through the wider type reaches code reading a Dog. The rule asks the walk for methods
 * and judges their parameters one way, a function's being tsc's own under strictFunctionTypes. A generic method is
 * related as tsc relates it (#bbtfx99): one with type parameters of its own is instantiated in the context of the
 * other, so `{ put<T extends Dog>(dog: T) }` as `{ put(animal: Animal) }` is a Dog parameter under an Animal one,
 * and Promise's `then` is the same `then` under two promises. A method's return is paired as a function's is
 * (#y0ejf6a): `all(): Dog[] { return this.dogs }` seen as `all(): Animal[]` hands out the array the object still
 * holds. A method whose every return is a literal or a new container builds what it returns, and the library's
 * methods are taken to (an iterator's `next()`), so those returns' own slots are no one else's. A return in an async
 * function is judged as the sync form is, the returned value's awaited type against the awaited type of the annotation
 * (flow.ListenOptions.AwaitedReturns, #12qds7t): `async (): Promise<Animal[]> => dogs` hands the caller the dogs array
 * as a wider one, through the promise, as `(): Animal[] => dogs` does directly.
 *
 * A generic function seen under two types has one more slot a caller fills, its type argument (#v3jnc6w): where
 * `interface Filler<X> { fill<T extends X>(box: { value: T }): string }` is a Filler<Dog> seen as a Filler<Animal>, a
 * caller may pick Animal for the T the dogs' body barks at. tsc compares two views of one declaration with every type
 * parameter erased, bounds and all, and as a property no less than as a method. So the walk offers each bound the
 * wider type has loosened (flow.WalkOptions.Bounds), and the rule reports it by the type parameter's name.
 *
 * It began as identity, by the checker's identity relation, and the four consumers measured why not: an
 * `HTMLElement` seen as an `Element` reported its event handler slots, which differ only in `this` and are
 * safe to write back. `{ x }` against `{ x; y?: number }` is mutually assignable, and that hole is
 * no-optional-widening's.
 *
 * # A class instance (#pkjhz78)
 *
 * A class instance is nominal-class's while that rule is on for the file and at least as severe there: it requires
 * identical type arguments, which covers every mutable part, so this rule does not descend into one. The slot that
 * holds one is this rule's (#5y54eyj): nominal-class rightly accepts a Dog as an Animal, which is the value, and
 * `Dog[]` seen as `Animal[]` is still a cat written into the dogs, a TypeError in Node whether the animals are
 * interfaces or classes. Where nominal-class reports the pair itself, a value that is no instance or one with other
 * type arguments, this rule leaves it, so the two rules never report one hole twice. It leaves a pair only while
 * nominal-class finds the site wrong (invariantMutableSites.walk), and otherwise judges it itself: in a union, a
 * method's return, an object intersection or a spread. A finding there has this rule's severity.
 *
 * Where nominal-class is off for the file, nobody else reports that pair, and where it's less severe than this rule its
 * warning would stand in for this rule's error. So there this rule takes over the pairs nominal-class would report,
 * except in a value made in place (invariantMutableSites.goesInto): it judges the slot holding one, and goes into one
 * as into any object, beside nominal-class's warning if there is one. It reads the private, protected and `#` members
 * too, as Adamic ruled: a method of the class writes another instance's through its parameter, and `animals['held']`
 * reaches a private or protected one from outside. A `#` member only ever reached through `this` runs right and is
 * reported all the same, as nominal-class reports it. A class instance inside is a pair of its own.
 *
 * A value made in place is a known gap there. The walk spares the slots of a `new` or a literal, since nobody else
 * holds what was just built. An instance can hold itself, though, through a function its constructor made, and no type
 * shows it: `new Closing<Dog>(rex, (dog) => dog.bark())` seen as a `Closing<Animal>` takes a Cat and then barks it.
 * Through a const it's reported. A literal given to a class is spared whole, so `{ admit: (dog: Dog) => dog.bark() }`
 * passes as an AnimalShelter. Reporting every `new` would also report the many where nothing goes wrong.
 *
 * It asks what that rule makes of the pair, and can't see what else silences it: a call its uncheckedCalls option
 * names, or a comment that disables it on the line. So where nominal-class only warns, a pair it was told to leave is
 * this rule's error, until a comment there disables this rule too.
 *
 * A pair nominal-class accepts, a subclass seen as its base, is gone into at no severity, so turning that rule off adds
 * no finding there: Node's Socket is a Duplex, whose `destroyed` its types declare readonly in the one and writable in
 * the other, though a write lands in both. One with nothing in it to write, a class of readonly fields alone, is
 * nominal-class's to report and no hole of this rule's.
 *
 * # A type that makes itself (#qnrcr3g)
 *
 * A chainable type hands back itself around another type, `many(): Shape<Held[]>`, so there's always one more to walk.
 * The walk judges what a second such call gives and goes no further (flow.WalkOptions.StopsAtSelfMade). So a hole that
 * first shows after two of those calls, `x.next().next()`, is let go, though it throws in Node as the first does:
 *
 *	type RestType<All extends readonly unknown[]> = All extends readonly [unknown, ...infer Later] ? Later : [];
 *	interface Steps<All extends readonly unknown[]> { readonly held: All[0]; next(): Steps<RestType<All>> }
 *	declare const first: Steps<[1, { pet: Dog }]>;
 *	declare const second: Steps<[1, 1, { pet: Dog }]>;
 *	{ const x: Steps<[1, { pet: Animal }]> = first; x.next().held.pet = cat; }             // reported
 *	{ const x: Steps<[1, 1, { pet: Animal }]> = second; x.next().next().held.pet = cat; }  // not reported
 *
 * A type nested as it's written, `Shape<Shape<{ pet: Dog }>>`, is walked all the way.
 *
 * # A union
 *
 * A value seen as a union passes when it's fine as one member, though code can narrow to another: `if('held' in seen)`
 * reaches a member that isn't. That is a choice, kept for the noise the stricter reading makes, and not a proof that
 * the site is safe (#rp2kjeg).
 *
 * # No fix
 *
 * Every repair changes a type (add `readonly`, or copy), so none preserves meaning, and the fix pass
 * applies only fixes that do.
 */
var InvariantMutable = rule.Rule[rule.NoOptions]{
	Name:             "adamic/invariant-mutable",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	TypeReach:        rule.TypeReachShapes,
	Guards:           []string{invariantMutableClassGuard},

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		typeChecker := ruleContext.TypeChecker
		walker := flow.WalkerFor(ruleContext)
		sites := invariantMutableSitesOf(ruleContext, walker)
		// Made once per file, not per site: a judge made per site was a closure per site (#m6tyg79).
		judge := func(pair flow.Pair) (bool, bool) {
			// A method's parameter is written by the caller, so whatever the wider type passes must be something
			// the method reads: the target's parameter type (the pair's Source) assignable to the source's. tsc
			// compares a method's parameters both ways (#gvzdft9 shape 5); a function's it already checks one way
			// under strictFunctionTypes, so only a method's are judged here. The parameter is judged whole, as tsc
			// judges a function's, and the walk goes no further into it: below a callback parameter is the value it is
			// called with, and Promise's `then` read every promise's value as a slot written through the wider type,
			// about a hundred findings on fresh values, an async function's literal or `Promise.resolve([])`
			// (#bbtfx99).
			if pair.Bound {
				// The walk offers only a bound that fails: a caller through the wider type may pick a type argument
				// this function never allowed.
				return true, false
			}
			if pair.MethodParameter {
				return !walker.IsAssignableToParameter(pair.Source, pair.Target, pair.Defaulted), false
			}
			// What a class instance is, is nominal-class's, so the walk goes only into one this rule takes over from
			// it. The slot holding it is judged here either way, as any slot is (#5y54eyj). A pair judged whole above
			// is this rule's own and left to nobody, so it isn't asked of.
			descend := sites.goesInto(pair)
			if !pair.Mutable {
				return false, descend
			}
			// A container a parameter's constraint holds in a field may hold narrower than it says, so any write
			// through a mutable view of it is the hole (#vnhypqh).
			if pair.Narrowable {
				return true, false
			}
			wrong := readonlyMadeWritable(ruleContext.Program, pair) ||
				!throughWiderType(ruleContext.Program, typeChecker, walker, pair)
			if wrong && !descend && nominalReports(typeChecker, pair.Source, pair.Target) {
				// Not an instance of the class, or one with other type arguments: nominal-class's finding, on
				// this pair, and one hole is one finding.
				return false, false
			}
			return wrong, descend
		}
		return walker.ListenersWith(flow.ListenOptions{AwaitedReturns: true}, func(site flow.Site) {
			found, wrong := sites.walk(site, judge)
			if !wrong {
				return
			}
			handle, id := invariantMutableText, "mutableWidening"
			switch {
			case found.Bound:
				handle, id = typeParameterText, "typeParameterNarrowed"
			case found.MethodParameter:
				handle, id = methodParameterText, "methodParameterNarrowed"
			case readonlyMadeWritable(ruleContext.Program, found) && walker.IsAssignable(found.Target, found.Source):
				handle, id = readonlyMadeWritableText, "readonlyMadeWritable"
			}
			ruleContext.ReportNode(site.Node, rule.Message{
				Id: id,
				Description: handle.Render(map[string]string{
					"source":     type_checking.StableTypeText(typeChecker, site.Source),
					"target":     type_checking.StableTypeText(typeChecker, site.Target),
					"slot":       slotText(ruleContext, site.Node, found.Path),
					"sourcePart": type_checking.StableTypeText(typeChecker, found.Source),
					"targetPart": type_checking.StableTypeText(typeChecker, found.Target),
				}),
			})
		})
	},
}

/*
 * loosensAClosedBound is whether InvariantMutable reports a site where the wider type loosens a generic function's
 * bound, one with no type parameter left open (#3hqeabv). It walks the site as that rule does, and finds nothing wrong
 * but such a bound. That rule finds each of those wrong too, so it reports every site this says yes of. Which part it
 * names may be another: it stops at the first it finds wrong, and in a Zod schema that is the mutable `def`.
 *
 * It goes no further than that rule into a class instance or a method's parameter: sites is that rule's own for the
 * file, which says which of the first it goes into, and walks a site a second time where that rule does. That rule
 * reports no bound where it doesn't go, so a yes for one in there would leave the site to a rule that says nothing of
 * it.
 */
func loosensAClosedBound(sites *invariantMutableSites, site flow.Site) bool {
	_, loosened := sites.walk(site, func(pair flow.Pair) (bool, bool) {
		return pair.Bound, !pair.MethodParameter && sites.goesInto(pair)
	})
	return loosened
}

/*
 * throughWiderType is a mutable slot that the wider type reads and writes soundly. A field is one storage, so
 * writing through the wider type stores a target value where the original reads a source value: every value the
 * target reads or writes must be a source value too, one type both ways. An accessor pair is not one storage
 * (#sjmasfj, Adamic.md#classes.mutable-location-invariance): its getter says what a read gets and its setter what a
 * write may send, so its getter is judged covariantly against the target's read type and its setter contravariantly
 * against the target's write type. Element's textContent reads string and takes string | null, and seen as a Node's,
 * string | null both ways, a read gets a string and a write sends what the element's own setter takes.
 *
 * Only where something keeps the pair coherent: a class's own get and set, whose body tsc checks, or the default
 * library's declaration of a host object, the platform's contract. An interface's pair or an ambient class's may
 * have a plain field behind it, since tsc relates a field to a split pair by its read type alone, so `{ text: 'a' }`
 * passes as `{ get text(): string; set text(value: string | null) }` and then takes null.
 */
func throughWiderType(
	program rule.Program,
	typeChecker *checker.Checker,
	walker *flow.Walker,
	pair flow.Pair,
) bool {
	sourceWrite, targetWrite := pair.Source, pair.Target
	if pair.SourceWrite != nil {
		sourceWrite, targetWrite = pair.SourceWrite, pair.TargetWrite
	}
	if setterWrites, coherent := coherentWrites(program, typeChecker, pair.SourceProperty, sourceWrite); coherent {
		if !walker.IsAssignable(pair.Source, pair.Target) {
			return false
		}
		for _, setterWrite := range setterWrites {
			if !walker.IsAssignable(targetWrite, setterWrite) {
				return false
			}
		}
		return true
	}
	return walker.IsAssignable(pair.Target, pair.Source) && walker.IsAssignable(targetWrite, pair.Source)
}

/*
 * coherentWrites is what a write through the wider type lands in, where the source's member is an accessor pair kept
 * coherent, and false where it is not one. A property with a setter whose every declaration is a class's own accessor,
 * outside any ambient context, or the default library's, takes its own write type.
 *
 * A property the checker builds from an intersection has no accessor flag of its own, and its write type is every
 * part's at once. `window` is `Window & typeof globalThis`, so its `location` is built from Window's pair, which takes
 * string | Location, and the global `var location: Location`, and takes only Location, while the one host attribute
 * behind both takes a string and navigates. Where each such declaration is the default library's, the platform's own
 * setter is what a write reaches, so each setter declared there is what must take it.
 */
func coherentWrites(
	program rule.Program,
	typeChecker *checker.Checker,
	property *ast.Symbol,
	sourceWrite *checker.Type,
) ([]*checker.Type, bool) {
	if property == nil {
		return nil, false
	}
	library := func(declaration *ast.Node) bool {
		file := ast.GetSourceFileOfNode(declaration)
		return file != nil && program != nil && rule.IsSourceFileDefaultLibrary(program, file)
	}
	if property.Flags()&ast.SymbolFlagsSetAccessor != 0 {
		for _, declaration := range property.Declarations() {
			if library(declaration) {
				continue
			}
			if (declaration.Kind != ast.KindGetAccessor && declaration.Kind != ast.KindSetAccessor) ||
				declaration.Parent == nil ||
				!ast.IsClassLike(declaration.Parent) ||
				declaration.Flags&ast.NodeFlagsAmbient != 0 {
				return nil, false
			}
		}
		return []*checker.Type{sourceWrite}, true
	}
	var setterWrites []*checker.Type
	for _, declaration := range property.Declarations() {
		if !library(declaration) {
			return nil, false
		}
		if declaration.Kind == ast.KindSetAccessor && declaration.Symbol() != nil {
			setterWrites = append(setterWrites, checker.CheckerGetWriteTypeOfSymbol(typeChecker, declaration.Symbol()))
		}
	}
	return setterWrites, len(setterWrites) != 0
}

/*
 * readonlyMadeWritable is a read-only source slot under a writable target slot (#gvzdft9): the value behind
 * `readonly pet: Animal` may be a Dog, since a read-only slot is covariant, and the writable view stores any
 * Animal there. Not when the slot's type is a unit type (a literal, `null`), which holds nothing narrower, and
 * not when the property is declared in TypeScript's default library: `readonly` there is a WebIDL readonly
 * attribute or an accessor with no setter, and a write through any view throws in strict code before anything
 * is stored (Node: `Cannot set property readable of #<TransformStream> which has only a getter`), as a class's
 * `prototype` does (#b9a0wgy). Measured on the consumers, TransformStream's `readable` seen through
 * pipeThrough's ReadableWritablePair and SVG's `className` seen as an Element's were about seven in ten of a
 * sample.
 */
func readonlyMadeWritable(program rule.Program, pair flow.Pair) bool {
	if !pair.SourceReadonly || pair.Source.Flags()&checker.TypeFlagsUnit != 0 || pair.SourceProperty == nil {
		return false
	}
	for _, declaration := range pair.SourceProperty.Declarations() {
		if file := ast.GetSourceFileOfNode(
			declaration,
		); file != nil && program != nil && rule.IsSourceFileDefaultLibrary(program, file) {
			return false
		}
	}
	return true
}

// slotText names the mutable slot as a reader would reach it from the expression: `dogs[]`,
// `kennel.pet`, `dogs<Map value>`. A long or multi-line expression is named `value` instead.
func slotText(ruleContext rule.Context, node *ast.Node, path []flow.Step) string {
	textRange := rule.TokenRange(ruleContext.SourceFile, node)
	expression := ruleContext.SourceFile.Text()[textRange.Pos():textRange.End()]
	if len(expression) > 40 || strings.ContainsAny(expression, "\n\r") {
		expression = "value"
	}
	return expression + flow.PathText(path)
}
