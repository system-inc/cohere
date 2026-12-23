package adamic

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A class admits a copy's source type only when a value of it can reach that type (Adamic's second ruling on
 * #bhn8acw, step 2). For a program's class, that is when the program carries one of its values there: some conversion
 * site takes a value whose type contains the class's instance type into a slot typed T, or into a slot whose type
 * reaches T through further sites. This is the index of those roads, read from every source file the program holds,
 * its own and not a package's, once per program.
 *
 * # The sites
 *
 * Every expression written where a value goes into a slot with a type: an argument, a return and an arrow's body, a
 * yield, an initializer (a variable's, a parameter's default, a field's, a binding's default), an assignment's right
 * side, an object literal's field and shorthand field, an array literal's element, a spread, `satisfies`, and a JSX
 * attribute's value and spread. The slot's type is read where the slot is declared (flowSlotOf), which a cast never
 * is, since a cast is refused upstream. A slot whose type is a type parameter is read at its constraint, and one a
 * call fills in, `copied<T extends Style>(style: T)` called with a Lazy, both as the call fills it and at the
 * constraint, which is the type the function's own body copies.
 *
 * A narrowing is a site too, seen where a narrowed name or property is written into a slot: the value its declared
 * type held now holds the narrowed type. One whose declared type is `unknown`, `object` or `{}` receives every class,
 * so the narrowed type is admitted to all of them (everyClass).
 *
 * A package's class has one more road, with no site naming it: a value the default library types, taken from the
 * declaration of its package or of one depending on it, may be one of its own (packageHandover, handedOver).
 *
 * # What a type is here
 *
 * The index outlives the checker that made it, so a type is named by its declaration's name, never by the checker's
 * type (flowTypeNames): each union and intersection member and each constraint is named. No name or key here holds an
 * id of the process, an absolute path under the program's directory or the order files load in, so two runs over the
 * same text fill the index alike (declarationNames).
 *
 * A generic type the default library declares, an Array, a Promise or a Record, is a container whose value holds its
 * type arguments' values, so it is named by its type arguments alone, and a value of `Lazy[]` carried to `Style[]`
 * reaches Style; naming the container would join every road through any of them. Any other generic type is named by its
 * declaration and its type arguments, so a road to one entity's `Flattened<…>` is no road to another's. One with a free
 * type parameter in its arguments joins every instantiation: a value that reaches any of them reaches it, and one that
 * reaches it reaches them all (flowReached). A type with no declaration is named by its text.
 *
 * The index is made the first time a copy's source type has a data member an accessor class names, so a program with
 * no accessor class, or no such copy, never makes it. Each file is read by the checker that owns it, on the worker
 * walking that checker's files, and a copy that asks waits until all are read (rule.Context.ReadEachFile), so no file
 * is checked a second time for the index. Each file is walked from the top as the checker's own check
 * does: each call's and each JSX element's signature is asked before its arguments, and a function or class written
 * in place is never asked, so no context-sensitive argument is typed before inference. A site whose slot names no type
 * carries no road, so its value is asked about only where a narrowing may show. No contextual type is asked at all
 * (flowSlotOf), and a query reads only the index, never a checker. Each class's reach is walked when first asked
 * about, and kept.
 *
 * It is read through checkers, not from declarations alone, because what a site carries is its value's type, which
 * a call's result, an unannotated binding's inferred type or a narrowing gives, and no declaration says; an index of
 * declarations would miss those roads and admit fewer classes than the program carries.
 *
 * A class is in a source type when the type, a member, a constraint or a container's type argument is its instance
 * type or a subclass's (flowReading.classesIn), since a subclass's value is a value of each class it extends.
 */
type flowAdmissions struct {
	// mutex guards the roads each query reads and fills in, since every checker of the program asks.
	mutex sync.Mutex
	// bySource is each site under every type its value may hold.
	bySource map[flowKey][]*flowSite
	// instantiations is, for each generic type's declaration, by its name, every instantiation of it bySource names.
	instantiations map[string][]flowKey
	// seeds is each accessor class's sites, by the class's name, those whose value may hold one of its values.
	seeds map[string][]*flowSite
	// narrowedFromAnything is every type a narrowing from `unknown`, `object` or `{}` gives a value.
	narrowedFromAnything []flowKey
	// handed is, for each installed package, the default library's types the program takes a value of from it.
	handed map[flowPackage][]flowKey
	// closures is each package's dependencies as handedOver first read them.
	closures map[flowPackage]packageClosure
	// reached is, for each class asked about, by its name, every type a value of it reaches beyond everyClass, made
	// when first asked.
	reached map[string]*flowReached
	// everyClass is every type the narrowings from `unknown`, `object` or `{}` reach, which every class reaches, made
	// when first asked.
	everyClass *flowReached
}

// admits is whether a value of class can reach a type named by any of keys. A class's reach is walked the first time a
// copy asks about it and kept, and the walk reads only what the index holds, never a checker. packages reads which
// packages each package depends on.
func (admissions *flowAdmissions) admits(class accessorClass, keys []flowKey, packages *packageReach) bool {
	admissions.mutex.Lock()
	defer admissions.mutex.Unlock()
	if admissions.everyClass == nil {
		admissions.everyClass = admissions.reach(nil, admissions.narrowedFromAnything)
	}
	reached, known := admissions.reached[class.name]
	if !known {
		reached = admissions.reach(admissions.seeds[class.name], admissions.handedOver(class.declaration, packages))
		admissions.reached[class.name] = reached
	}
	for _, key := range keys {
		if reached.holds(key) || admissions.everyClass.holds(key) {
			return true
		}
	}
	return false
}

// handedOver is every type of the default library's a package may have handed the program a value of class under: the
// types the program takes from the class's own package, and from each package that depends on it. A package whose
// dependencies can't be read may depend on any, so it fails closed.
func (admissions *flowAdmissions) handedOver(class *ast.Node, packages *packageReach) []flowKey {
	classPackage, _, installed := rule.InstalledPackageOf(packages.copies.program, ast.GetSourceFileOfNode(class))
	if !installed {
		return nil
	}
	var handed []flowKey
	for from, keys := range admissions.handed {
		closure, known := admissions.closures[from]
		if !known {
			closure.reachable, closure.readable = packages.dependencyClosure(from.name, packages.directoryOf(from))
			admissions.closures[from] = closure
		}
		if closure.holds(classPackage) {
			handed = append(handed, keys...)
		}
	}
	return handed
}

/*
 * reach is every type a value starting at the sites in start, or at the types in from, can be carried to, the roads
 * followed through bySource. A value reaching a generic type goes on from each site whose value may be that
 * instantiation: from an open one's sites too, and from every instantiation's when it is open itself.
 *
 * A type every class reaches (everyClass) is left out, with all it leads to, since everyClass holds those and a query
 * asks it too. Each site is taken once, though it is found under every type its value may hold, and each type's sites
 * are read once, though an open type's are found again from each of its instantiations. Having read an open type's
 * sites that way is not having reached it: only a value that reaches it goes on from every instantiation's.
 */
func (admissions *flowAdmissions) reach(start []*flowSite, from []flowKey) *flowReached {
	reached := &flowReached{keys: map[flowKey]bool{}, generics: map[string]bool{}}
	taken, followed := map[*flowSite]bool{}, map[flowKey]bool{}
	var queue []flowKey
	add := func(keys []flowKey) {
		for _, key := range keys {
			if reached.keys[key] || (admissions.everyClass != nil && admissions.everyClass.keys[key]) {
				continue
			}
			reached.keys[key] = true
			queue = append(queue, key)
			if key.generic() {
				reached.generics[key.declaration] = true
			}
		}
	}
	take := func(sites []*flowSite) {
		for _, site := range sites {
			if !taken[site] {
				taken[site] = true
				add(site.targets)
			}
		}
	}
	follow := func(key flowKey) {
		if !followed[key] {
			followed[key] = true
			take(admissions.bySource[key])
		}
	}
	add(from)
	take(start)
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		follow(key)
		if key.open {
			for _, instantiation := range admissions.instantiations[key.declaration] {
				follow(instantiation)
			}
		} else if key.generic() {
			follow(flowKey{declaration: key.declaration, open: true})
		}
	}
	return reached
}
