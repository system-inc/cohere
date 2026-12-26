package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// indexedAccessWriteText is the rule's message, whose wording lives in
// `policy/messages/typescript/no-indexed-access-write.json`, and the rest its three ways of saying whether the settings
// of noIndexedAccessWriteGuard are why the site is reported: nothing, that it's off, or that it only warns.
var (
	indexedAccessWriteText    = policy.MessageOf("adamic/no-indexed-access-write", "indexedAccessWrite")
	indexedAccessWriteOwn     = indexedAccessWriteText.Option("trust", "held")
	indexedAccessWriteOff     = indexedAccessWriteText.Option("trust", "withdrawn")
	indexedAccessWriteWarning = indexedAccessWriteText.Option("trust", "warned")
)

// noIndexedAccessWriteName is the rule's name for what its own value can't name: its Run, which asks whether its
// guards are as severe as this rule. The registry reads the Name field as written, so it stays a literal, and every
// guarded fixture panics if the two differ.
const noIndexedAccessWriteName = "adamic/no-indexed-access-write"

// noIndexedAccessWriteGuard is the rule this one stays quiet beside outside generic code, since it reports most of what
// tsc lets through there (outOfTypeParameterScope says which, and what it leaves).
const noIndexedAccessWriteGuard = "@typescript-eslint/no-unsafe-return"

// noIndexedAccessWriteBoundGuard is the rule that reports a generic function's bound where this one leaves it.
const noIndexedAccessWriteBoundGuard = invariantMutableName

// noIndexedAccessWriteWalk is how NoIndexedAccessWrite walks a site.
var noIndexedAccessWriteWalk = flow.WalkOptions{Methods: true, IndexedAccessOnly: true, StopsAtSelfMade: true}

// NoIndexedAccessWrite proves a generic body for every permitted instantiation (#xzpba0r,
// Adamic step 16). A constraint permits number, but T['value'] may be 1 at the call.
// Only a value whose own type is that indexed access can fill the slot. The supplied
// tsc 6.0.3 / Node 24 probe instantiates 1, stores 2, and throws reading names[one].
// This is a separate rule: a readonly primitive slot has no mutable container to widen.
// The wider ruling about all parameter-retaining relations awaits a Node probe per shape.
// A value read at one key and written back at that same key passes (writesCorrelatedKey, #p3c4n1g).
// A return in an async function is judged as the sync form is, by the returned value's awaited type
// against the awaited type of the annotation (flow.ListenOptions.AwaitedReturns, #12qds7t), since
// `Promise<T['value']>` hands the caller the 2 a `T['value']` return would.
//
// A method may hand back its own type around another, so there's always one more to walk, and the walk goes no further
// than what a second such call gives (flow.WalkOptions.StopsAtSelfMade, #qnrcr3g). So a hole that first shows after two
// of those calls, `x.next().next()`, is let go, though it goes wrong in Node as the first does:
//
//	type RestType<All extends readonly unknown[]> = All extends readonly [unknown, ...infer Later] ? Later : [];
//	interface Steps<All extends readonly unknown[]> { readonly held: All[0]; next(): Steps<RestType<All>> }
//	declare const first: Steps<[1, number]>;
//	declare const second: Steps<[1, 1, number]>;
//	function make<Key extends { readonly value: number }>(names: Record<Key['value'], string>): void {
//	    { const x: Steps<[1, Key['value']]> = first; names[x.next().held].trim(); }             // reported
//	    { const x: Steps<[1, 1, Key['value']]> = second; names[x.next().next().held].trim(); }  // not reported
//	}
var NoIndexedAccessWrite = rule.Rule[rule.NoOptions]{
	Name:             "adamic/no-indexed-access-write",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	// A site outside every type parameter's scope is passed by (outOfTypeParameterScope) only while no-unsafe-return is
	// on for every linted file and at least as severe in this one as this rule, since a warning mustn't stand in for
	// this rule's error. A finding there says which failed, and `--verbose` names the rule where a file turns it
	// off. A site where the wider type loosens a generic function's bound is left to invariant-mutable while that rule
	// is on for the file and as severe there, for the same reason. It's left whole, whatever this rule finds there
	// (loosensAClosedBound), and once the bound is mended the rest is reported. Anywhere else what this rule's walk
	// finds is reported. A comment that disables that rule on a line silences this one at the same site too: whoever
	// wrote it said the widening there is meant. That rule reports a bound inside a class instance only where it takes
	// the pair over from nominal-class, so this rule asks about that guard as that rule does (invariantMutableSitesOf).
	Guards: []string{noIndexedAccessWriteGuard, noIndexedAccessWriteBoundGuard, invariantMutableClassGuard},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		walker := flow.WalkerFor(ruleContext)
		// Outside any type parameter's scope, the walk can meet one only as a generic signature's own (#r6vr7em),
		// so a site there is passed by beside no-unsafe-return (outOfTypeParameterScope).
		guardOff, guardIsOff := ruleContext.RuleOffSomewhere(noIndexedAccessWriteGuard)
		passesOutOfScope := !guardIsOff &&
			ruleContext.RuleAsSevereFor(noIndexedAccessWriteGuard, noIndexedAccessWriteName)
		boundsAreReported := ruleContext.RuleAsSevereFor(noIndexedAccessWriteBoundGuard, noIndexedAccessWriteName)
		boundSites := invariantMutableSitesOf(ruleContext, walker)
		var sourceRoot *checker.Type
		judge := func(pair flow.Pair) (bool, bool) {
			if !flow.IsTypeParameterIndexedAccess(pair.Target) {
				return false, true
			}
			if pair.Source.Flags()&checker.TypeFlagsNever != 0 {
				return false, false
			}
			if projectsIndexedAccess(ruleContext.TypeChecker, sourceRoot, pair.Target, pair.Path) ||
				returnsIndexedAccess(ruleContext.TypeChecker, sourceRoot, pair.Target, pair.Path) {
				return false, false
			}
			same := pair.Source.Flags()&checker.TypeFlagsIndexedAccess != 0 &&
				checker.CheckerIsTypeIdenticalTo(ruleContext.TypeChecker, pair.Source, pair.Target)
			return !same, false
		}
		return walker.ListenersWith(flow.ListenOptions{AwaitedReturns: true}, func(site flow.Site) {
			// Spreads can copy a concrete property into T[K]; contextual methods can
			// return one or accept one through a bivariant parameter. Their Node probes
			// are spread.ts, method-return.ts and method-argument.ts (#xzpba0r).
			if readsIndexedAccess(ruleContext.TypeChecker, site.Node, site.Target) ||
				writesCorrelatedKey(ruleContext.TypeChecker, site.Node) {
				return
			}
			if passesOutOfScope && outOfTypeParameterScope(ruleContext.TypeChecker, site.Node) {
				return
			}
			sourceRoot = site.Source
			found, wrong := walker.WalkWith(site, judge, noIndexedAccessWriteWalk)
			if !wrong {
				return
			}
			// Where a function's bound fails, the walk reads its type parameter as that bound, which can find a slot
			// nothing fills wrongly, as in a Zod schema. A closed bound that fails at the same site is a hole for
			// certain, and invariant-mutable reports it, so the site stays reported without the guess. It's asked
			// last, as a walk of its own at the few sites with something to report. This rule's own walk asks for no
			// bounds: passing by the member of a union that has one would clear the site whole (flow's matchedTo).
			if boundsAreReported && loosensAClosedBound(boundSites, site) {
				return
			}
			constraint := checker.CheckerGetBaseConstraintOfType(ruleContext.TypeChecker, found.Target)
			constraintText := "unknown"
			if constraint != nil {
				constraintText = type_checking.StableTypeText(ruleContext.TypeChecker, constraint)
			}
			values := map[string]string{
				"slot":       type_checking.StableTypeText(ruleContext.TypeChecker, found.Target),
				"source":     type_checking.StableTypeText(ruleContext.TypeChecker, found.Source),
				"constraint": constraintText,
			}
			trust := indexedAccessWriteOwn
			if !passesOutOfScope && outOfTypeParameterScope(ruleContext.TypeChecker, site.Node) {
				values["guard"], trust = noIndexedAccessWriteGuard, indexedAccessWriteWarning
				if guardIsOff {
					values["where"], trust = guardOff.Where(), indexedAccessWriteOff
				}
			}
			ruleContext.ReportNode(site.Node, rule.Message{
				Id:          "indexedAccessWrite",
				Description: indexedAccessWriteText.Render(values, trust),
			})
		})
	},
}

/*
 * outOfTypeParameterScope says whether a site lies outside every type parameter's scope: no function, method, class,
 * interface or type alias around it, however far out, declares a type parameter, no function around it takes one from
 * a generic contextual type, and no class or interface around it holds its polymorphic `this`. It walks every
 * ancestor, so a callback in a generic function is in scope.
 *
 * A function expression, an arrow or an object literal's method with no type parameter of its own is generic all the
 * same when its contextual type is: `const assign: <T>(target: T, key: keyof T) => void = (target, key) => ...` gives
 * the arrow T, and a write into `target[key]` there is a generic body's. So each function on the chain that declares
 * none is asked for the signature the checker gives it, one question per function and never per pair. The checker
 * gives a function its contextual signature's type parameters only once it has checked it in its context, which no
 * enclosing site need have asked (`(target) => ... satisfies <T>(target: T) => void`), so that check is asked first.
 *
 * Such a site's types hold no free type parameter, so the only indexed access into one the walk can meet is a generic
 * signature's own, `get<T>(o: T, k: keyof T): T[keyof T]` met through an interface (#r6vr7em, ruled by Adamic and
 * system_cohere_lint). tsc admits only three sources there: `T[keyof T]` itself, which the walk passes too; `never`,
 * which writes nothing; and `any`. @typescript-eslint/no-unsafe-return reports an `any` or an `any[]` a function's own
 * body returns, unless its return type is written `any`, so the site is passed by only while that rule is on for every
 * linted file (RuleOffSomewhere) and as severe in this one as this rule (RuleAsSevereFor), and walked anywhere else.
 *
 * An `any` that arrives another way it doesn't report: a function given by name (`JSON.parse`, `Reflect.get`), a
 * generator's `yield`, a `Promise<any>` returned as it is, or an `any` inside what is returned. Some of those get
 * another rule's finding, and the rest pass by here with nobody's (#c9dp0bk). Where the site is walked, each is
 * reported.
 *
 * Measured on a large project, the walk judged hundreds of thousands of pairs to find a handful of such slots, nearly
 * all of its cost relating two instantiations of a generic class method by method. Passed by, the rule's CPU there
 * about halved.
 */
func outOfTypeParameterScope(typeChecker *checker.Checker, site *ast.Node) bool {
	for current := site.Parent; current != nil; current = current.Parent {
		if ast.IsClassLike(current) || current.Kind == ast.KindInterfaceDeclaration {
			return false
		}
		if current.Kind == ast.KindTypeAliasDeclaration && len(current.TypeParameters()) != 0 {
			return false
		}
		if !ast.IsFunctionLike(current) {
			continue
		}
		if len(current.TypeParameters()) != 0 {
			return false
		}
		checkInContext(typeChecker, current)
		// A function the checker gives no signature can't be shown free of type parameters, so its site is walked.
		if signature := typeChecker.GetSignatureFromDeclaration(current); signature == nil ||
			len(signature.TypeParameters()) != 0 {
			return false
		}
	}
	return true
}

// checkInContext asks the checker for the type of a function expression or arrow, or of the object literal holding a
// method, which checks the function in its context and so gives it its contextual signature's type parameters.
func checkInContext(typeChecker *checker.Checker, function *ast.Node) {
	switch {
	case function.Kind == ast.KindFunctionExpression || function.Kind == ast.KindArrowFunction:
		typeChecker.GetTypeAtLocation(function)
	case function.Kind == ast.KindMethodDeclaration && function.Parent != nil &&
		function.Parent.Kind == ast.KindObjectLiteralExpression:
		typeChecker.GetTypeAtLocation(function.Parent)
	}
}

/*
 * writesCorrelatedKey is a write that puts back, at one key, the value read at that key (#p3c4n1g,
 * Adamic.md#shapes.correlated-key-write):
 *
 *     for(const key of keys) { const value = override[key]; if(value !== undefined) { result[key] = value; } }
 *
 * The key is the union `keyof T`, so the value is typed `T[keyof T]`, every property's type at once, and the checker
 * forgets that the read and the write name one key. At run time they do: the key is one name k, the value was read
 * from the source's k, so it has `T[k]` or `T[k] | undefined` before the test, and it goes back into the target's k.
 * It passes when all four hold, each decided by symbol and type:
 *
 *  1. The key is one binding, a `const` of a loop or a block, so nothing reassigns it between the read and the write.
 *  2. The value is a `const` initialized by `source[key]` through that same binding, the same symbol, and narrowed at
 *     the write only by a test that removes `undefined` or `null`, or not at all.
 *  3. The source is typed T, the target is T, the same T, or the source is T mapped over `keyof T` to `T[K]` with any
 *     of `null` and `undefined` beside it (#4g7tfxy, Adamic's widening on #fx409cc): Partial<T>, or
 *     `{ readonly [K in keyof T]?: T[K] | null }` as Nexus's mergePatch reads its patch, readonly or not, since the
 *     source is only read. Then the value is narrowed past each member the mapping added (nullableMappingOf,
 *     narrowedPastAdded), so what is written is `T[K]` or a subtype of it.
 *  4. No member of T is readonly: tsc doesn't check readonly on a write through a union key.
 *
 * An index signature in T correlates the same way: V read, V written.
 */
func writesCorrelatedKey(typeChecker *checker.Checker, value *ast.Node) bool {
	write := value.Parent
	for write != nil && write.Kind == ast.KindParenthesizedExpression {
		write = write.Parent
	}
	if write == nil || write.Kind != ast.KindBinaryExpression ||
		write.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsToken {
		return false
	}
	slot := ast.SkipParentheses(write.AsBinaryExpression().Left)
	if slot.Kind != ast.KindElementAccessExpression {
		return false
	}
	keySymbol := correlatedConst(typeChecker, slot.AsElementAccessExpression().ArgumentExpression)
	valueSymbol := correlatedConst(typeChecker, value)
	if keySymbol == nil || valueSymbol == nil {
		return false
	}
	read := ast.SkipParentheses(valueSymbol.ValueDeclaration().Initializer())
	if read.Kind != ast.KindElementAccessExpression ||
		correlatedConst(typeChecker, read.AsElementAccessExpression().ArgumentExpression) != keySymbol {
		return false
	}
	target := typeChecker.GetTypeAtLocation(slot.AsElementAccessExpression().Expression)
	source := typeChecker.GetTypeAtLocation(read.AsElementAccessExpression().Expression)
	if target == nil || source == nil || hasReadonlyMember(typeChecker, target) {
		return false
	}
	var added checker.TypeFlags
	if !checker.CheckerIsTypeIdenticalTo(typeChecker, source, target) {
		mappingAdds, homomorphic := nullableMappingOf(typeChecker, source, target)
		if !homomorphic {
			return false
		}
		added = mappingAdds
	}
	return narrowedPastAdded(
		typeChecker,
		typeChecker.GetTypeAtLocation(value),
		typeChecker.GetTypeOfSymbol(valueSymbol),
		added,
	)
}

// correlatedConst is the symbol an expression names when it is a `const` declared by name, in a block or a loop's
// head, and nil for anything else: a parameter, a `let` that may be written again, a destructured binding.
func correlatedConst(typeChecker *checker.Checker, expression *ast.Node) *ast.Symbol {
	if expression == nil {
		return nil
	}
	identifier := ast.SkipParentheses(expression)
	if identifier.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := typeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) ||
		declaration.Name().Kind != ast.KindIdentifier {
		return nil
	}
	return symbol
}

// narrowedPastAdded says whether the type a value has where it is read is its declared type with only `undefined` or
// `null` taken away, and with each of them the source's mapping added, in added, taken away: what is written is then
// `T[K]` or a subtype of it. The checker writes a test that removes them as an intersection with `{}`, `{} | null` or
// `{} | undefined`, distributed over the union, `(V & {}) | (V & null)`, and any other test, `typeof value ===
// 'string'`, as an intersection with what it kept. The declared type untouched keeps everything, so it passes only
// when the mapping added nothing.
func narrowedPastAdded(
	typeChecker *checker.Checker,
	narrowed *checker.Type,
	declared *checker.Type,
	added checker.TypeFlags,
) bool {
	if narrowed == nil || declared == nil {
		return false
	}
	parts := []*checker.Type{narrowed}
	if narrowed.Flags()&checker.TypeFlagsUnion != 0 {
		parts = narrowed.Types()
	}
	for _, part := range parts {
		if checker.CheckerIsTypeIdenticalTo(typeChecker, part, declared) {
			if added != 0 {
				return false
			}
			continue
		}
		if part.Flags()&checker.TypeFlagsIntersection == 0 {
			return false
		}
		sawDeclared := false
		for _, member := range part.Types() {
			if checker.CheckerIsTypeIdenticalTo(typeChecker, member, declared) {
				sawDeclared = true
				continue
			}
			if !isEmptyObjectOrNullish(typeChecker, member) || nullishKept(member)&added != 0 {
				return false
			}
		}
		if !sawDeclared {
			return false
		}
	}
	return true
}

// nullishKept is the `null` and `undefined` flags a companion of the declared type in a narrowing's intersection
// keeps: `{} | null` keeps null, `{}` keeps neither.
func nullishKept(companion *checker.Type) checker.TypeFlags {
	members := []*checker.Type{companion}
	if companion.Flags()&checker.TypeFlagsUnion != 0 {
		members = companion.Types()
	}
	var kept checker.TypeFlags
	for _, member := range members {
		kept |= member.Flags() & (checker.TypeFlagsNull | checker.TypeFlagsUndefined)
	}
	return kept
}

// isEmptyObjectOrNullish says whether a type is `{}`, an object type with no member at all, `null`, `undefined`, or a
// union of them: beside the declared type in an intersection, each keeps a part of it and adds nothing.
func isEmptyObjectOrNullish(typeChecker *checker.Checker, subject *checker.Type) bool {
	members := []*checker.Type{subject}
	if subject.Flags()&checker.TypeFlagsUnion != 0 {
		members = subject.Types()
	}
	for _, member := range members {
		switch {
		case member.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0:
		case member.Flags()&checker.TypeFlagsObject != 0 &&
			len(typeChecker.GetPropertiesOfType(member)) == 0 &&
			len(typeChecker.GetIndexInfosOfType(member)) == 0 &&
			len(checker.CheckerGetSignaturesOfType(typeChecker, member, checker.SignatureKindCall)) == 0 &&
			len(checker.CheckerGetSignaturesOfType(typeChecker, member, checker.SignatureKindConstruct)) == 0:
		default:
			return false
		}
	}
	return true
}

// nullableMappingOf says whether a source is T mapped over its own keys to its own values with any of `null` and
// `undefined` beside each, as Partial<T> maps it and `{ readonly [K in keyof T]?: T[K] | null }` does, and which of
// the two a read of it may add to `T[K]`. It is read off the mapped type the checker built and never off the alias's
// name: its keys are `keyof T`, the same T, it renames none, and each value is `T[P]` with only null or undefined
// beside it. An optional key adds undefined, since reading one the source lacks gives it, and the checker's template
// holds it. A readonly mapping is read like any other, since the source is only read.
func nullableMappingOf(
	typeChecker *checker.Checker,
	source *checker.Type,
	target *checker.Type,
) (checker.TypeFlags, bool) {
	if source.ObjectFlags()&checker.ObjectFlagsMapped == 0 {
		return 0, false
	}
	mapped := source.AsMappedType()
	mapped.ResolveComponents(typeChecker, source)
	parameter, constraint, template := mapped.TypeParameter(), mapped.ConstraintType(), mapped.TemplateType()
	// A renaming `as` clause is refused whole. One that moves a value to another key's name,
	// `as P extends 'id' ? 'name' : P`, tsc already refuses at the write, and this belt keeps the rule from resting on
	// that; the cost is the one renaming tsc accepts here, `as P` indexed by its own keys, which is sound and stays
	// reported.
	if parameter == nil || constraint == nil || template == nil || mapped.NameType() != nil ||
		constraint.Flags()&checker.TypeFlagsIndex == 0 ||
		!checker.CheckerIsTypeIdenticalTo(typeChecker, constraint.AsIndexType().Target(), target) {
		return 0, false
	}
	// The template the checker resolves holds every member a read may give: an optional mapping's undefined is in it
	// already, added as the checker adds it to every optional property.
	members := []*checker.Type{template}
	if template.Flags()&checker.TypeFlagsUnion != 0 {
		members = template.Types()
	}
	// Each member is null, undefined, or `T[P]` itself, so no other value, another key's or another type's, sits
	// beside it whatever order the union lists them in. A template of null or undefined alone leaves a value narrowed
	// past them `never`, which writes nothing.
	var added checker.TypeFlags
	for _, member := range members {
		switch {
		case member.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0:
			added |= member.Flags() & (checker.TypeFlagsNull | checker.TypeFlagsUndefined)
		case member.Flags()&checker.TypeFlagsIndexedAccess != 0 &&
			checker.CheckerIsTypeIdenticalTo(typeChecker, member.AsIndexedAccessType().ObjectType(), target) &&
			member.AsIndexedAccessType().IndexType() == parameter:
		default:
			return 0, false
		}
	}
	return added, true
}

// hasReadonlyMember says whether any property or index signature T's constraint gives it is readonly, so a write
// through a union key could reach one.
func hasReadonlyMember(typeChecker *checker.Checker, subject *checker.Type) bool {
	apparent := checker.CheckerGetApparentType(typeChecker, subject)
	if apparent == nil {
		return false
	}
	for _, property := range typeChecker.GetPropertiesOfType(apparent) {
		if checker.CheckerIsReadonlySymbol(typeChecker, property) {
			return true
		}
	}
	for _, index := range typeChecker.GetIndexInfosOfType(apparent) {
		if index.IsReadonly() {
			return true
		}
	}
	return false
}

// A dot read is reported by tsgo as the constraint's property type (number),
// even though its receiver is T. Recover the indexed access from the read's
// receiver and key, including nested reads; a read from the constraint itself
// cannot pass this check.
func readsIndexedAccess(typeChecker *checker.Checker, node *ast.Node, target *checker.Type) bool {
	if node == nil || !flow.IsTypeParameterIndexedAccess(target) {
		return false
	}
	unwrapped := ast.SkipParentheses(node)
	access := target.AsIndexedAccessType()
	var receiver *ast.Node
	switch unwrapped.Kind {
	case ast.KindPropertyAccessExpression:
		property := unwrapped.AsPropertyAccessExpression()
		key := access.IndexType()
		if key.Flags()&checker.TypeFlagsStringLiteral == 0 || key.AsLiteralType().Value() != property.Name().Text() {
			return false
		}
		receiver = property.Expression
	case ast.KindElementAccessExpression:
		element := unwrapped.AsElementAccessExpression()
		if !checker.CheckerIsTypeIdenticalTo(
			typeChecker,
			typeChecker.GetTypeAtLocation(element.ArgumentExpression),
			access.IndexType(),
		) {
			return false
		}
		receiver = element.Expression
	default:
		return false
	}
	return checker.CheckerIsTypeIdenticalTo(
		typeChecker,
		typeChecker.GetTypeAtLocation(receiver),
		access.ObjectType(),
	) ||
		readsIndexedAccess(typeChecker, receiver, access.ObjectType())
}

// The walk expands a T source through its constraint. Its property still has
// type T['value'], even when that constraint's property is number. Preserve
// the original source for indexed slots reached through the same property path.
func projectsIndexedAccess(typeChecker *checker.Checker, source, target *checker.Type, path []flow.Step) bool {
	if source == nil || len(path) == 0 {
		return false
	}
	walked := target
	for index := len(path) - 1; index >= 0; index-- {
		if walked.Flags()&checker.TypeFlagsIndexedAccess == 0 || path[index].Kind != flow.StepProperty {
			return false
		}
		access := walked.AsIndexedAccessType()
		key := access.IndexType()
		if key.Flags()&checker.TypeFlagsStringLiteral == 0 || key.AsLiteralType().Value() != path[index].Name {
			return false
		}
		walked = access.ObjectType()
	}
	return checker.CheckerIsTypeIdenticalTo(typeChecker, source, walked)
}

// An inferred function returning source.value has a number return type in tsgo,
// just as the read itself does. Preserve that read only when every return of
// the actual implementation has the indexed type; nested functions do not count.
func returnsIndexedAccess(typeChecker *checker.Checker, source, target *checker.Type, path []flow.Step) bool {
	if source == nil || len(path) == 0 || path[len(path)-1].Kind != flow.StepReturn {
		return false
	}
	walked := source
	for _, step := range path[:len(path)-1] {
		if step.Kind != flow.StepProperty {
			return false
		}
		property := checker.CheckerGetPropertyOfType(typeChecker, walked, step.Name)
		if property == nil {
			return false
		}
		walked = checker.CheckerGetTypeOfSymbol(typeChecker, property)
	}
	signatures := checker.CheckerGetSignaturesOfType(typeChecker, walked, checker.SignatureKindCall)
	if len(signatures) != 1 {
		return false
	}
	declaration := signatures[0].Declaration()
	if declaration == nil || declaration.Body() == nil {
		return false
	}
	isIndexedReturn := func(expression *ast.Node) bool {
		if expression == nil {
			return false
		}
		own := typeChecker.GetTypeAtLocation(expression)
		return own != nil && (own.Flags()&checker.TypeFlagsNever != 0 ||
			checker.CheckerIsTypeIdenticalTo(typeChecker, own, target) ||
			readsIndexedAccess(typeChecker, expression, target))
	}
	// An expression-bodied arrow has exactly one return: its body expression.
	if !ast.IsBlock(declaration.Body()) {
		return isIndexedReturn(declaration.Body())
	}
	seen, valid := 0, true
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsFunctionLike(node) {
			return false
		}
		if node.Kind == ast.KindReturnStatement {
			seen++
			valid = isIndexedReturn(node.AsReturnStatement().Expression)
			return !valid
		}
		node.ForEachChild(visit)
		return !valid
	}
	declaration.Body().ForEachChild(visit)
	return seen > 0 && valid
}
