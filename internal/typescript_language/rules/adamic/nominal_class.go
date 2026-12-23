package adamic

import (
	"crypto/sha256"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/nominal-class.json`.
var (
	nominalClassNotAnInstanceText       = policy.MessageOf("adamic/nominal-class", "notAnInstance")
	nominalClassTypeArgumentsDifferText = policy.MessageOf("adamic/nominal-class", "typeArgumentsDiffer")
)

// NominalClassOptions are the dependency declarations whose arguments the rule leaves unjudged.
type NominalClassOptions struct {
	// UncheckedCalls names each declaration by its package, version and name (PackageAllowance), the reason for it
	// written beside the option where it is set.
	UncheckedCalls []PackageAllowance `json:"uncheckedCalls"`
}

// DecodeNominalClassOptions reads the rule's one option element, refusing an unknown key and an entry missing its
// package, version or declaration (checkPackageAllowances).
func DecodeNominalClassOptions(raw []byte) (NominalClassOptions, error) {
	var options NominalClassOptions
	if len(raw) == 0 {
		return options, nil
	}
	if unmarshalOptionsError := rule.UnmarshalOptions(raw, &options); unmarshalOptionsError != nil {
		return options, unmarshalOptionsError
	}
	return options, checkPackageAllowances("uncheckedCalls", options.UncheckedCalls)
}

// nominalClassFingerprint is the installed versions of the packages uncheckedCalls names
// (packageAllowancesFingerprint), which the verdict reads beyond the file's import closure.
func nominalClassFingerprint(program rule.Program, options rule.Given[NominalClassOptions]) [sha256.Size]byte {
	settings, _ := options.Read()
	return packageAllowancesFingerprint(program, settings.UncheckedCalls)
}

// isArgumentOfUncheckedCall reports whether node is an argument of a call whose resolved signature is declared
// where one of calls names (rule.PackageDeclarationOf), at the version installed.
func isArgumentOfUncheckedCall(
	program rule.Program,
	typeChecker *checker.Checker,
	node *ast.Node,
	calls []PackageAllowance,
) bool {
	call := node.Parent
	if call == nil || (call.Kind != ast.KindCallExpression && call.Kind != ast.KindNewExpression) ||
		!slices.Contains(call.Arguments(), node) {
		return false
	}
	return isUncheckedCall(program, typeChecker, call, calls)
}

// isUncheckedCall reports whether call's resolved signature is declared where one of calls names
// (rule.PackageDeclarationOf), at the version installed.
func isUncheckedCall(
	program rule.Program,
	typeChecker *checker.Checker,
	call *ast.Node,
	calls []PackageAllowance,
) bool {
	declared, found := rule.PackageDeclarationOf(program, typeChecker.GetResolvedSignature(call))
	if !found {
		return false
	}
	return allowsDeclaration(program, calls, declared)
}

type nominal int

const (
	nominalAccepted nominal = iota
	nominalUndecided
	nominalNotAnInstance
	nominalTypeArgumentsDiffer
)

/*
 * NominalClass reports a value accepted as a class type that is not an instance of that class, or is one
 * with different type arguments (#drbrp8c).
 *
 *     invalid: const shelter: AnimalShelter = new DogShelter();             another class, same shape
 *     invalid: const shelter: AnimalShelter = { admit: (dog: Dog) => '' };  a plain object
 *     invalid: const box: Box<Animal> = dogBox;                             Box<Dog>
 *     valid:   const shelter: Shelter = new DogShelter();                   Shelter is an interface
 *     valid:   const box: Box<Dog> = dogBox;
 *
 * # The hole
 *
 * tsc relates classes structurally, and when the target member is a method it compares parameters in
 * both directions. So `DogShelter`, whose `admit` takes only a Dog, is accepted as `AnimalShelter`, whose
 * `admit` takes any Animal, and `shelter.admit(cat)` is `dog.bark is not a function` (probes h01, h18).
 * `Box<Dog>` passes as `Box<Animal>` the same way, even with a private field (adamic's generic.ts), and
 * `put(cat)` then fills the dog box. Adamic 0.1 makes classes nominal and invariant: a class type accepts
 * an instance of that class, with identical type arguments, and nothing else. An instance can still be
 * passed as an interface it satisfies, which tsc checks strictly when the interface's members are written
 * property-style (probe h02), and method-signature-style sees to that.
 *
 * # How
 *
 * At every pair the file's flow.Walker relates, when the target is a class instance type, the source must be an
 * instance of that class or of one derived from it, and every type argument of the class must be identical.
 * For a derived class that means the arguments it gives the class through its heritage (#ncheh9w): a
 * `class DogBox extends Box<Dog>` is a Box<Dog>, and a `Crate<Dog>` of `class Crate<T> extends Box<T>` is one
 * too, so either seen as a Box<Animal> takes a Cat into the dog's box, as Box<Dog> itself does. The bases are
 * mapped the way TypeScript maps a reference's own (resolveObjectTypeMembers): the declared class's type
 * parameters and `this`, to the reference's arguments, through instantiateType.
 *
 * The rule owns a class instance whole, so it does not descend into one, and invariant-mutable does not
 * either: one hole, one finding. A subclass is accepted, which is right for the value and not for a mutable
 * slot holding it: `Dog[]` seen as `Animal[]` is invariant-mutable's, which judges the slot and leaves a pair
 * this rule reports (nominalReports), so long as this rule's walk finds the site wrong too (nominalFinds).
 *
 * # An async function's or a generator's return (#smy9zjy, #1qjnv19)
 *
 * `async function load(): Promise<Result> { return { success: true }; }` hands its caller a plain object where a
 * Result is promised, as the sync form does. So a return in an async function, an async arrow's expression body
 * included, is a site against the awaited type of the annotated return, and the returned value's awaited type is
 * its source: the checker's own awaited types, as tsc checks the return (flow.ListenOptions.AwaitedReturns), never
 * a match on the name `Promise`.
 *
 * A generator's return is the same hole: `function* steps(): Generator<number, Result> { return { success: true }; }`
 * hands whoever reads the iterator's last result a plain object where a Result is named (#1qjnv19). So a return in a
 * generator, async or not, is a site against the TReturn the checker reads from its annotation's iteration types,
 * awaited for an async generator, with the returned value awaited too (flow.ListenOptions.GeneratorReturns). A
 * `yield` is no site yet.
 *
 * # Constraints
 *
 * A generic call can carry the same comparison out of sight: `f<T extends Box<Animal>>(value: T)` called with a
 * Box<Dog> infers T as Box<Dog>, so the argument meets a parameter of its own type, and the constraint, which the
 * body reads the value as, accepts Box<Dog> by shape. So at every call and `new` the rule judges each type argument,
 * inferred or written, against its type parameter's constraint as the call instantiates it, as it judges an argument
 * against a parameter, and reports it as constraintNotAnInstance or constraintTypeArgumentsDiffer (constraintSites).
 *
 * # uncheckedCalls
 *
 * A dependency can declare a parameter as a class at its widest type arguments and read nothing the
 * arguments could break: drizzle-orm 0.45.4's `on()` of `index()`, `uniqueIndex()` and `unique()` takes each
 * column as a MySqlColumn or SQLiteColumn and reads only its name, so a column with its own type arguments is
 * reported, and no spelling with the same meaning passes. The option names such a declaration as a package
 * allowance (package_allowance.go), by its package, its version and its dotted name in that package's files,
 * `{ "package": "drizzle-orm", "version": "0.45.4", "declaration": "IndexBuilderOn.on" }`, and the rule leaves a
 * call's arguments unjudged when the call's resolved signature is declared there (rule.PackageDeclarationOf) and
 * the package is installed at that version. The checker decides which declaration a call reaches, and the
 * compiler which files are a package's, so a function of the program's own spelled the same way, or a callee
 * renamed at its import, is judged as before, and so is the next release until someone reads it again. Only the
 * call's arguments and its type arguments are left: every other site in the file is judged.
 *
 * # No fix
 *
 * The repair is a different type or a different value, and only the author can pick it.
 */
var NominalClass = rule.Rule[NominalClassOptions]{
	Name:             "adamic/nominal-class",
	NeedsTypeChecker: true,
	// rule.PackageDeclarationOf asks whether the compiler found a callee's file by searching node_modules, and the
	// package's version is read from its package.json, which no import closure holds, so the findings are keyed on
	// each installed copy's directory and version (packageAllowancesFingerprint), the directory named against the
	// program's directory.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: nominalClassFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[NominalClassOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		typeChecker := ruleContext.TypeChecker
		walker := flow.WalkerFor(ruleContext)
		settings, _ := options.Read()
		// The judge and the message it picks are made once per file and set at each site, not a closure per
		// site (#m6tyg79).
		var handle policy.MessageHandle
		judge := func(pair flow.Pair) (bool, bool) {
			verdict, descend := judgeNominal(typeChecker, pair)
			switch verdict {
			case nominalTypeArgumentsDiffer:
				handle = nominalClassTypeArgumentsDifferText
			case nominalNotAnInstance:
				handle = nominalClassNotAnInstanceText
			default:
				return false, descend
			}
			return true, false
		}
		listening := flow.ListenOptions{AwaitedReturns: true, GeneratorReturns: true}
		listeners := walker.ListenersWith(listening, func(site flow.Site) {
			if nominalPassesBy(site) {
				return
			}
			if len(settings.UncheckedCalls) != 0 &&
				isArgumentOfUncheckedCall(ruleContext.Program, typeChecker, site.Node, settings.UncheckedCalls) {
				return
			}
			handle = policy.MessageHandle{}
			found, wrong := walkSite(walker, site, judge)
			if !wrong {
				return
			}
			ruleContext.ReportNode(site.Node, rule.Message{
				Id: handle.Id,
				Description: handle.Render(map[string]string{
					"slot":   slotText(ruleContext, site.Node, found.Path),
					"source": typeChecker.TypeToString(found.Source),
					"target": typeChecker.TypeToString(found.Target),
				}),
			})
		})
		// A call's type arguments are judged against their constraints as well as its arguments against
		// its parameters (constraintSites), the walker's own sites at the call going first.
		judgeConstraints := func(call *ast.Node) {
			if len(settings.UncheckedCalls) != 0 &&
				isUncheckedCall(ruleContext.Program, typeChecker, call, settings.UncheckedCalls) {
				return
			}
			for _, constraint := range constraintSites(typeChecker, call) {
				handle = policy.MessageHandle{}
				found, wrong := walker.Walk(constraint.site, judge)
				if !wrong {
					continue
				}
				constraintHandle := nominalClassConstraintNotAnInstanceText
				if handle.Id == nominalClassTypeArgumentsDifferText.Id {
					constraintHandle = nominalClassConstraintTypeArgumentsDifferText
				}
				ruleContext.ReportNode(constraint.site.Node, rule.Message{
					Id: constraintHandle.Id,
					Description: constraintHandle.Render(map[string]string{
						"slot":          slotText(ruleContext, constraint.site.Node, found.Path),
						"typeParameter": typeChecker.TypeToString(constraint.typeParameter),
						"source":        typeChecker.TypeToString(found.Source),
						"target":        typeChecker.TypeToString(found.Target),
					}),
				})
			}
		}
		for _, kind := range []ast.Kind{ast.KindCallExpression, ast.KindNewExpression} {
			argumentSites := listeners[kind]
			listeners[kind] = func(node *ast.Node) {
				if argumentSites != nil {
					argumentSites(node)
				}
				judgeConstraints(node)
			}
		}
		return listeners
	},
}

// judgeNominal is how NominalClass judges one pair: the verdict, and whether the walk goes on into its parts. It goes
// on past a target that is no class, and past a union source, whose members the walk then pairs one by one.
func judgeNominal(typeChecker *checker.Checker, pair flow.Pair) (nominal, bool) {
	classes := classTargets(pair.Target)
	if len(classes) == 0 {
		return nominalAccepted, true
	}
	// Each class the target is must be one the source is an instance of: Adamic's Weak<A> is `(A & WeakBrand) |
	// undefined`, so the A inside its intersection is a class like any (#sse0s6s).
	for _, class := range classes {
		if verdict := nominalVerdict(typeChecker, pair.Source, class); verdict != nominalAccepted {
			return verdict, verdict == nominalUndecided
		}
	}
	return nominalAccepted, false
}

// nominalPassesBy is a site NominalClass never judges: a spread into a literal and a literal's method are
// invariant-mutable's; see flow.Site.
func nominalPassesBy(site flow.Site) bool {
	return site.Spread || site.Method
}

// nominalFinds is whether NominalClass's walk finds a site wrong, for a rule that leaves it a pair there (#cnyj0tx). It
// answers from the types alone, so a call that rule's uncheckedCalls option names is one it finds all the same.
func nominalFinds(walker *flow.Walker, typeChecker *checker.Checker, site flow.Site) bool {
	if nominalPassesBy(site) {
		return false
	}
	_, wrong := walkSite(walker, site, func(pair flow.Pair) (bool, bool) {
		verdict, descend := judgeNominal(typeChecker, pair)
		return isReported(verdict), descend
	})
	return wrong
}

// classTargets are the class instances a target is: the target itself, or each class instance member of an
// intersection target. None for any other target.
func classTargets(target *checker.Type) []*checker.Type {
	if flow.IsClassInstance(target) {
		return []*checker.Type{target}
	}
	if target.Flags()&checker.TypeFlagsIntersection == 0 {
		return nil
	}
	var classes []*checker.Type
	for _, member := range target.Types() {
		if flow.IsClassInstance(member) {
			classes = append(classes, member)
		}
	}
	return classes
}

/*
 * walkSite walks a site, deciding a fresh site's union target as the walk decides any union target (#sse0s6s):
 * the members the source is assignable to are paired, and the site passes when one of them does. A fresh site is
 * otherwise judged at its top only, its parts being sites of their own, and the top of `const value: A | B = {
 * value: () => 3 }` is no class, so a literal reached a class through a union unjudged. Probe p3_union_literal on
 * the task: tsc 6.0.3 accepts it, and Node, past `instanceof A`, calls B's method on the literal and throws.
 * nominal-class's alone: the other rules judge a fresh site whole.
 */
func walkSite(walker *flow.Walker, site flow.Site, judge flow.Judge) (flow.Pair, bool) {
	if !site.Fresh || site.Target.Flags()&checker.TypeFlagsUnion == 0 {
		return walker.Walk(site, judge)
	}
	// A fresh literal meets tsc's excess property check member by member, which the union as a whole was spared: `{
	// tag, bark }` into `A | Named` is assignable to Named only once its freshness is gone, which widening takes.
	// Widening keeps the literal types a member asks for, since the union is the literal's contextual type.
	widened := walker.WidenedType(site.Source)
	var first flow.Pair
	failed := false
	for _, member := range site.Target.Types() {
		if !walker.IsAssignable(widened, member) {
			continue
		}
		memberSite := site
		memberSite.Target = member
		found, wrong := walker.Walk(memberSite, judge)
		if !wrong {
			return flow.Pair{}, false
		}
		if !failed {
			first, failed = found, true
		}
	}
	return first, failed
}

// nominalVerdict judges a source against a class instance type.
func nominalVerdict(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) nominal {
	flags := source.Flags()
	switch {
	case flags&(checker.TypeFlagsAny|checker.TypeFlagsNever) != 0:
		// `any` is no-explicit-any's and the no-unsafe rules', and `never` holds no value at all.
		return nominalAccepted
	case flags&checker.TypeFlagsUnion != 0:
		return nominalUndecided
	case flags&checker.TypeFlagsIntersection != 0:
		// One member that is an instance makes the intersection one. Failing that, a member that is an instance
		// with other type arguments says so, as a `DogBox & { tag: string }` seen as a Box<Animal> is one.
		verdict := nominalNotAnInstance
		for _, member := range source.Types() {
			switch nominalVerdict(typeChecker, member, target) {
			case nominalAccepted:
				return nominalAccepted
			case nominalTypeArgumentsDiffer:
				verdict = nominalTypeArgumentsDiffer
			}
		}
		return verdict
	case flags&checker.TypeFlagsTypeParameter != 0:
		// `this` inside a class, or a parameter constrained by one: judged by its constraint.
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, source)
		if constraint == nil || constraint == source {
			return nominalNotAnInstance
		}
		return nominalVerdict(typeChecker, constraint, target)
	}
	if !flow.IsClassInstance(source) {
		return nominalNotAnInstance
	}
	targetClass := classSymbol(target)
	if classSymbol(source) == targetClass {
		return typeArgumentsVerdict(typeChecker, source, target)
	}
	if verdict, found := inheritedVerdict(typeChecker, source, target, targetClass, map[*ast.Symbol]bool{}); found {
		return verdict
	}
	return nominalNotAnInstance
}

// isReported is a verdict this rule reports: a source that is no instance of the target's class, or one with other type
// arguments.
func isReported(verdict nominal) bool {
	return verdict == nominalNotAnInstance || verdict == nominalTypeArgumentsDiffer
}

// nominalReports is a pair this rule reports.
func nominalReports(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) bool {
	return isReported(nominalVerdict(typeChecker, source, target))
}

// typeArgumentsVerdict judges an instance of the target's own class: every type argument identical.
func typeArgumentsVerdict(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) nominal {
	sourceArguments := checker.CheckerGetTypeArguments(typeChecker, source)
	targetArguments := checker.CheckerGetTypeArguments(typeChecker, target)
	if len(sourceArguments) != len(targetArguments) {
		return nominalTypeArgumentsDiffer
	}
	for index := range sourceArguments {
		if !checker.CheckerIsTypeIdenticalTo(typeChecker, sourceArguments[index], targetArguments[index]) {
			return nominalTypeArgumentsDiffer
		}
	}
	return nominalAccepted
}

// inheritedVerdict walks an instance's bases, with its own type arguments mapped into them, for the target's class,
// and judges the base it reaches as an instance of that class. found is false when no base is the class.
// Mutates: seen the walk marks each base class it passes, so a class reached twice in the hierarchy is walked once
func inheritedVerdict(
	typeChecker *checker.Checker,
	instance *checker.Type,
	target *checker.Type,
	targetClass *ast.Symbol,
	seen map[*ast.Symbol]bool,
) (verdict nominal, found bool) {
	bases, mapped := instantiatedBases(typeChecker, instance)
	for _, base := range bases {
		baseClass := classSymbol(base)
		if baseClass == nil || seen[baseClass] {
			continue
		}
		if baseClass == targetClass {
			if !mapped {
				// Arguments that could not be mapped are not compared, rather than compared in the derived class's
				// own parameters, which would differ from any argument.
				return nominalAccepted, true
			}
			return typeArgumentsVerdict(typeChecker, base, target), true
		}
		seen[baseClass] = true
		if verdict, found := inheritedVerdict(typeChecker, base, target, targetClass, seen); found {
			return verdict, true
		}
	}
	return nominalNotAnInstance, false
}

// instantiatedBases is a class instance's base types with the instance's type arguments in place of the class's
// type parameters, as TypeScript resolves a reference's inherited members: the declared class's parameters and
// its `this`, mapped to the reference's arguments padded with the reference itself as `this`. A class that is not
// a reference to a generic one, or the generic declaration itself, has its bases in its own terms already. mapped
// is false when the arguments do not line up with the parameters, which TypeScript itself never produces.
func instantiatedBases(typeChecker *checker.Checker, instance *checker.Type) (bases []*checker.Type, mapped bool) {
	declared := declaredClassType(typeChecker, instance)
	if declared == nil || declared.ObjectFlags()&(checker.ObjectFlagsClass|checker.ObjectFlagsInterface) == 0 {
		return nil, true
	}
	bases = checker.CheckerGetBaseTypes(typeChecker, declared)
	if declared == instance || len(bases) == 0 {
		return bases, true
	}
	parameters := declared.AsInterfaceType().TypeParameters()
	if thisType := declared.AsInterfaceType().ThisType(); thisType != nil {
		parameters = append(slices.Clip(parameters), thisType)
	}
	arguments := checker.CheckerGetTypeArguments(typeChecker, instance)
	if len(arguments) == len(parameters)-1 {
		arguments = append(slices.Clip(arguments), instance)
	}
	if len(arguments) != len(parameters) {
		return bases, false
	}
	mapper := checker.NewTypeMapper(parameters, arguments)
	instantiated := make([]*checker.Type, len(bases))
	for index, base := range bases {
		instantiated[index] = checker.CheckerInstantiateType(typeChecker, base, mapper)
	}
	return instantiated, true
}

// classSymbol is the class an instance type is an instance of.
func classSymbol(instance *checker.Type) *ast.Symbol {
	if instance.ObjectFlags()&checker.ObjectFlagsReference != 0 && instance.Target() != nil {
		return instance.Target().Symbol()
	}
	return instance.Symbol()
}

// declaredClassType is the class's own declared type, whose base types the checker resolves.
func declaredClassType(typeChecker *checker.Checker, instance *checker.Type) *checker.Type {
	if instance.ObjectFlags()&checker.ObjectFlagsReference != 0 && instance.Target() != nil {
		return instance.Target()
	}
	return instance
}

// derivesFrom walks a class's base types for the target class.
// Mutates: seen the walk marks each base class it passes, so a class reached twice in the hierarchy is walked once
func derivesFrom(
	typeChecker *checker.Checker,
	declared *checker.Type,
	targetClass *ast.Symbol,
	seen map[*ast.Symbol]bool,
) bool {
	if declared == nil || declared.ObjectFlags()&(checker.ObjectFlagsClass|checker.ObjectFlagsInterface) == 0 {
		return false
	}
	for _, base := range checker.CheckerGetBaseTypes(typeChecker, declared) {
		baseClass := classSymbol(base)
		if baseClass == nil || seen[baseClass] {
			continue
		}
		if baseClass == targetClass {
			return true
		}
		seen[baseClass] = true
		if derivesFrom(typeChecker, declaredClassType(typeChecker, base), targetClass, seen) {
			return true
		}
	}
	return false
}
