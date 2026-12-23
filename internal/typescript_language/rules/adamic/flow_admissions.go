package adamic

import (
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A class admits a copy's source type only when a value of it can reach that type (Adamic's second ruling on
 * #bhn8acw, step 2). For a program's class, that is when the program carries one of its values there: some conversion
 * site takes a value whose type contains the class's instance type into a slot typed T, or into a slot whose type
 * reaches T through further sites. This is the index of those roads, joined from the part each source file of the
 * program's own gives (flowReading.partOf, copyJoin), once per program, with every class that holds an accessor.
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
 * A package's class has one more road, with no site naming it: a value the default library or another package types,
 * taken from the declaration of its package or of one depending on it, may be one of its own (packageHandover,
 * handedOver).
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
 * reaches it reaches them all (flowReached). A type with no declaration, as a tuple is, is named by what it holds.
 *
 * The index is made at the first question any file asks of it (copyIndexOf): how a function is used, or which classes
 * hold an accessor of a data member's name, which is every file's to say. So a program in which none asks never makes
 * it, and one with a single copy that does needs every file's part, though no class of it holds an accessor and nothing
 * can be reported. Each file that has to be read is read by the checker that owns it, on the worker walking that
 * checker's files, and a copy that asks waits until all are read (rule.Context.ReadEachFile), so no file is checked a
 * second time for the index. Each file is walked from the top as the checker's own check does: each call's and each JSX
 * element's signature is asked before its arguments, and a function or class written in place is never asked, so no
 * context-sensitive argument is typed before inference. A site whose slot names no type carries no road, so its value
 * is asked about only where a narrowing may show. No contextual type is asked at all (flowSlotOf), and a query reads
 * only the index, never a checker. Each class's reach is walked when first asked about, and kept.
 *
 * It is read through checkers, not from declarations alone, because what a site carries is its value's type, which
 * a call's result, an unannotated binding's inferred type or a narrowing gives, and no declaration says; an index of
 * declarations would miss those roads and admit fewer classes than the program carries.
 *
 * A class is in a source type when the type, a member, a constraint or a container's type argument is its instance
 * type or a subclass's (flowReading.classesIn), since a subclass's value is a value of each class it extends.
 */
type flowAdmissions struct {
	// classes is, for each accessor's name (accessorMemberName), the classes whose instances hold an accessor of that
	// name, by their files' paths and then the order they are written in (sortByPath).
	classes map[string][]accessorClass
	// named is each of those classes by its own name.
	named map[string]accessorClass
	// declarations finds each class's declaration, nil until the index is a program's.
	declarations *classDeclarations

	// numbers is each name and each type's key the parts write, which every list below holds by its number.
	numbers *copyNumbers
	// roads is, for each type a value may hold, the types of the slots such a value goes into, one as often as a file
	// writes it.
	roads numberGroups
	// instantiations is, for each generic type's declaration, by its name, every instantiation of it a road starts at.
	instantiations numberGroups
	// seeds is, for each class, by its name, the types of the slots a value of it goes into.
	seeds numberGroups
	// narrowedFromAnything is every type a narrowing from `unknown`, `object` or `{}` gives a value.
	narrowedFromAnything []uint32
	// handed is, for each installed package, the types it doesn't declare that the program takes a value of from it.
	handed map[flowPackage]numberSet

	// mutex guards what each query fills in below, since every checker of the program asks.
	mutex sync.Mutex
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
		admissions.everyClass = admissions.reach(admissions.narrowedFromAnything)
	}
	reached, known := admissions.reached[class.name]
	if !known {
		from := admissions.handedOver(class, packages)
		if name, isNamed := admissions.numbers.byName[class.name]; isNamed {
			from = append(from, admissions.seeds.of(name)...)
		}
		reached = admissions.reach(from)
		admissions.reached[class.name] = reached
	}
	for _, key := range keys {
		if reached.holds(admissions.numbers, key) || admissions.everyClass.holds(admissions.numbers, key) {
			return true
		}
	}
	return false
}

// handedOver is every type a package may have handed the program a value of class under that it doesn't declare: those
// the program takes from the class's own package, and from each package that depends on it. A package whose
// dependencies can't be read may depend on any, so it fails closed.
func (admissions *flowAdmissions) handedOver(class accessorClass, packages *packageReach) []uint32 {
	if len(admissions.handed) == 0 {
		return nil
	}
	classPackage, _, installed := rule.InstalledPackageOf(
		packages.program, admissions.declarations.file(packages.program, class.file))
	if !installed {
		return nil
	}
	var handed []uint32
	for from, keys := range admissions.handed {
		closure, known := admissions.closures[from]
		if !known {
			closure.reachable, closure.readable = packages.dependencyClosure(from.name, packages.directoryOf(from))
			admissions.closures[from] = closure
		}
		if closure.holds(classPackage) {
			handed = append(handed, keys.numbers()...)
		}
	}
	return handed
}

/*
 * reach is every type a value at the types in from can be carried to, those types among them, each road followed. A
 * value reaching a generic type goes on from each road that starts at that instantiation: from an open one's roads too,
 * and from every instantiation's when it is open itself.
 *
 * A type every class reaches (everyClass) is left out, with all it leads to, since everyClass holds those and a query
 * asks it too. Each type's roads are followed once, though an open type's are found again from each of its
 * instantiations. Having followed an open type's roads that way is not having reached it: only a value that reaches it
 * goes on from every instantiation's.
 */
func (admissions *flowAdmissions) reach(from []uint32) *flowReached {
	numbers := admissions.numbers
	reached := &flowReached{keys: newNumberSet(len(numbers.keys)), generics: newNumberSet(len(numbers.names))}
	followed := newNumberSet(len(numbers.keys))
	var queue []uint32
	add := func(keys []uint32) {
		for _, key := range keys {
			if (admissions.everyClass != nil && admissions.everyClass.keys.holds(key)) || !reached.keys.add(key) {
				continue
			}
			queue = append(queue, key)
			if numbers.isGeneric(key) {
				reached.generics.add(numbers.keys[key].declaration)
			}
		}
	}
	follow := func(key uint32) {
		if followed.add(key) {
			add(admissions.roads.of(key))
		}
	}
	add(from)
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		follow(key)
		if !numbers.isGeneric(key) {
			continue
		}
		declaration := numbers.keys[key].declaration
		if numbers.keys[key].isOpen {
			for _, instantiation := range admissions.instantiations.of(declaration) {
				follow(instantiation)
			}
		} else if open, known := numbers.find(numberedKey{declaration: declaration, isOpen: true}); known {
			follow(open)
		}
	}
	return reached
}
