package adamic

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/nominal-class.json`.
var (
	nominalClassNotAnInstanceText       = policy.MessageOf("adamic/nominal-class", "notAnInstance")
	nominalClassTypeArgumentsDifferText = policy.MessageOf("adamic/nominal-class", "typeArgumentsDiffer")
)

// NominalClassOptions are the dependency declarations whose arguments the rule leaves unjudged.
type NominalClassOptions struct {
	// UncheckedCalls names each declaration, the reason for it written beside the option where it is set.
	UncheckedCalls []NominalClassUncheckedCall `json:"uncheckedCalls"`
}

// NominalClassUncheckedCall names one declaration of an installed package, as rule.PackageDeclarationOf
// names a signature's.
type NominalClassUncheckedCall struct {
	// Package is the installed package's name, `drizzle-orm` or `@scope/name`.
	Package string `json:"package"`

	// Declaration is the declaration's name after the classes, interfaces and namespaces holding it, joined by
	// dots: `IndexBuilderOn.on`.
	Declaration string `json:"declaration"`
}

// DecodeNominalClassOptions reads the rule's one option element, refusing an unknown key and an entry that does
// not name both a package and a declaration, since an entry naming nothing would silently match nothing.
func DecodeNominalClassOptions(raw []byte) (NominalClassOptions, error) {
	var options NominalClassOptions
	if len(raw) == 0 {
		return options, nil
	}
	if unmarshalOptionsError := rule.UnmarshalOptions(raw, &options); unmarshalOptionsError != nil {
		return options, unmarshalOptionsError
	}
	for index, call := range options.UncheckedCalls {
		if !isPackageName(call.Package) {
			return options, fmt.Errorf(
				"uncheckedCalls[%d]: package %q is not a package name, such as `drizzle-orm` or `@scope/name`",
				index,
				call.Package,
			)
		}
		for part := range strings.SplitSeq(call.Declaration, ".") {
			if !isIdentifierText(part) {
				return options, fmt.Errorf(
					"uncheckedCalls[%d]: declaration %q is not a dotted name, such as `IndexBuilderOn.on`",
					index,
					call.Declaration,
				)
			}
		}
	}
	return options, nil
}

// isPackageName is a name an installed package's directory can have: one segment, or a scope and a name, with no
// space, and not a path's `.` or `..`.
func isPackageName(name string) bool {
	segments := strings.Split(name, "/")
	if strings.HasPrefix(name, "@") != (len(segments) == 2) || len(segments) > 2 {
		return false
	}
	for _, segment := range segments {
		if segment == "" || segment == "@" || segment == "." || segment == ".." ||
			strings.ContainsFunc(segment, text.IsWhitespace) {
			return false
		}
	}
	return true
}

// isIdentifierText is a name written as an identifier: a letter, `_` or `$`, then those or digits.
func isIdentifierText(name string) bool {
	if name == "" {
		return false
	}
	for index, character := range name {
		switch {
		case character == '_' || character == '$' || unicode.IsLetter(character):
		case index > 0 && unicode.IsDigit(character):
		default:
			return false
		}
	}
	return true
}

// isArgumentOfUncheckedCall reports whether node is an argument of a call whose resolved signature is declared
// where one of calls names (rule.PackageDeclarationOf).
func isArgumentOfUncheckedCall(
	program rule.Program,
	typeChecker *checker.Checker,
	node *ast.Node,
	calls []NominalClassUncheckedCall,
) bool {
	call := node.Parent
	if call == nil || (call.Kind != ast.KindCallExpression && call.Kind != ast.KindNewExpression) ||
		!slices.Contains(call.Arguments(), node) {
		return false
	}
	declared, found := rule.PackageDeclarationOf(program, typeChecker.GetResolvedSignature(call))
	if !found {
		return false
	}
	return slices.Contains(calls, NominalClassUncheckedCall{Package: declared.Package, Declaration: declared.Name})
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
 * this rule reports (nominalReports).
 *
 * # An async function's return (#smy9zjy)
 *
 * `async function load(): Promise<Result> { return { success: true }; }` hands its caller a plain object where a
 * Result is promised, as the sync form does. So a return in an async function, an async arrow's expression body
 * included, is a site against the awaited type of the annotated return, and the returned value's awaited type is
 * its source: the checker's own awaited types, as tsc checks the return (flow.ListenOptions.AwaitedReturns), never
 * a match on the name `Promise`. A generator's return, async or not, is no site yet.
 *
 * # uncheckedCalls
 *
 * A dependency can declare a parameter as a class at its widest type arguments and read nothing the
 * arguments could break: drizzle-orm 0.45.4's `on()` of `index()`, `uniqueIndex()` and `unique()` takes each
 * column as a MySqlColumn or SQLiteColumn and reads only its name, so a column with its own type arguments is
 * reported, and no spelling with the same meaning passes. The option names such a declaration by its package
 * and its dotted name in that package's files, `{ "package": "drizzle-orm", "declaration":
 * "IndexBuilderOn.on" }`, and the rule leaves a call's arguments unjudged when the call's resolved signature is
 * declared there (rule.PackageDeclarationOf). The checker decides which declaration a call reaches, and the
 * compiler which files are a package's, so a function of the program's own spelled the same way, or a callee
 * renamed at its import, is judged as before. Only the arguments are left: every other site in the file is
 * judged.
 *
 * # No fix
 *
 * The repair is a different type or a different value, and only the author can pick it.
 */
var NominalClass = rule.Rule[NominalClassOptions]{
	Name:             "adamic/nominal-class",
	NeedsTypeChecker: true,
	// rule.PackageDeclarationOf asks whether the compiler found a callee's file by searching node_modules.
	ProgramReads: rule.ReadsModuleResolution,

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
			classes := classTargets(pair.Target)
			if len(classes) == 0 {
				return false, true
			}
			// Each class the target is must be one the source is an instance of: Adamic's Weak<A> is
			// `(A & WeakBrand) | undefined`, so the A inside its intersection is a class like any (#sse0s6s).
			for _, class := range classes {
				switch nominalVerdict(typeChecker, pair.Source, class) {
				case nominalAccepted:
					continue
				case nominalUndecided:
					// A union or intersection source: the walk pairs its members one by one.
					return false, true
				case nominalTypeArgumentsDiffer:
					handle = nominalClassTypeArgumentsDifferText
				default:
					handle = nominalClassNotAnInstanceText
				}
				return true, false
			}
			return false, false
		}
		return walker.ListenersWith(flow.ListenOptions{AwaitedReturns: true}, func(site flow.Site) {
			if site.Spread || site.Method {
				// A spread into a literal and a literal's method are invariant-mutable's; see flow.Site.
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
					"slot":   slotText(ruleContext.SourceFile, site.Node, found.Path),
					"source": typeChecker.TypeToString(found.Source),
					"target": typeChecker.TypeToString(found.Target),
				}),
			})
		})
	},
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

// nominalReports is a pair this rule reports: a source that is no instance of the target's class, or one with other
// type arguments.
func nominalReports(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) bool {
	verdict := nominalVerdict(typeChecker, source, target)
	return verdict == nominalNotAnInstance || verdict == nominalTypeArgumentsDiffer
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
