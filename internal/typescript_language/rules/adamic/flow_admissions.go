package adamic

import (
	"slices"
	"sync"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// flowTypeDepth is how deep flowTypeKeys and flowClassesIn read into a type's union members, intersection members,
// constraints and type arguments.
const flowTypeDepth = 4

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
 * attribute's value and spread. The slot's type is read where the slot is declared (flowSlotType), which a cast never
 * is, since a cast is refused upstream. A slot whose type is a type parameter is read at its constraint.
 *
 * A narrowing is a site too, seen where a narrowed name or property is written into a slot: the value its declared
 * type held now holds the narrowed type. One whose declared type is `unknown`, `object` or `{}` receives every class,
 * so the narrowed type is admitted to all of them (everyClass).
 *
 * # What a type is here
 *
 * The index outlives the checker that made it, so a type is named by its declaration, which every checker of the
 * program shares, never by the checker's type (flowTypeKeys): each union and intersection member and each constraint
 * is named. A generic type the default library declares, an Array, a Promise or a Record, is a container whose value
 * holds its type arguments' values, so it is named by its type arguments alone, and a value of `Lazy[]` carried to
 * `Style[]` reaches Style; naming the container would join every road through any of them. Any other generic type is
 * named by its declaration alone, its instantiations sharing the name, which joins more roads than the program has and
 * fails closed, since a value of `Schema<Instant>` holds no Instant. A type with no declaration is named by its text.
 *
 * The index is made the first time a copy's source type has a data member an accessor class names, so a program with
 * no accessor class, or no such copy, never makes it. Every worker that asks then reads files no other worker has
 * taken, each through its own checker, until all are read (flowAdmissionBuild), so the reading is spread across the
 * workers rather than done by one while the rest wait. Each file is walked from the top as the checker's own check
 * does: each call's and each JSX element's signature is asked before its arguments, and a function or class written
 * in place is never asked, so no context-sensitive argument is typed before inference. A site whose slot names no type
 * carries no road, so its value is asked about only where a narrowing may show. No contextual type is asked at all
 * (flowSlotType), and a query reads only the index, never a checker. Each class's reach is walked when first asked
 * about, and kept.
 *
 * It is read through checkers, not from declarations alone, because what a site carries is its value's type, which
 * a call's result, an unannotated binding's inferred type or a narrowing gives, and no declaration says; an index of
 * declarations would miss those roads and admit fewer classes than the program carries.
 *
 * A class is in a source type when the type, a member, a constraint or a container's type argument is its instance
 * type or a subclass's (flowClassesIn), since a subclass's value is a value of each class it extends.
 */
type flowAdmissions struct {
	// mutex guards the roads each query reads and fills in, since every checker of the program asks.
	mutex sync.Mutex
	// bySource is each site under every type its value may hold.
	bySource map[flowKey][]*flowSite
	// seeds is each accessor class's sites, those whose value may hold one of its values.
	seeds map[*ast.Node][]*flowSite
	// narrowedFromAnything is every type a narrowing from `unknown`, `object` or `{}` gives a value.
	narrowedFromAnything []flowKey
	// reached is, for each class asked about, every type a value of it reaches, made when first asked.
	reached map[*ast.Node]map[flowKey]bool
	// everyClass is every type the narrowings from `unknown`, `object` or `{}` reach, which every class reaches, made
	// when first asked.
	everyClass map[flowKey]bool
}

// flowKey names a type as the index names types (flowTypeKey): by its declaration, or by its text when it has none.
type flowKey struct {
	declaration *ast.Node
	text        string
}

// admits is whether a value of class can reach a type named by any of keys. A class's reach is walked the first time a
// copy asks about it and kept, and the walk reads only what the index holds, never a checker.
func (admissions *flowAdmissions) admits(class *ast.Node, keys []flowKey) bool {
	admissions.mutex.Lock()
	defer admissions.mutex.Unlock()
	if admissions.everyClass == nil {
		admissions.everyClass = admissions.reach(nil, admissions.narrowedFromAnything)
	}
	reached, known := admissions.reached[class]
	if !known {
		reached = admissions.reach(admissions.seeds[class], nil)
		admissions.reached[class] = reached
	}
	for _, key := range keys {
		if reached[key] || admissions.everyClass[key] {
			return true
		}
	}
	return false
}

// reach is every type a value starting at the sites in start, or at the types in from, can be carried to, the roads
// followed through bySource.
func (admissions *flowAdmissions) reach(start []*flowSite, from []flowKey) map[flowKey]bool {
	reached := map[flowKey]bool{}
	var queue []flowKey
	add := func(keys []flowKey) {
		for _, key := range keys {
			if !reached[key] {
				reached[key] = true
				queue = append(queue, key)
			}
		}
	}
	add(from)
	for _, site := range start {
		add(site.targets)
	}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		for _, site := range admissions.bySource[key] {
			add(site.targets)
		}
	}
	return reached
}

// flowAdmissionIndexes holds the index for one program. Its sites are read through the checker, so it is made once
// per program by the first checker that asks. What it holds is nodes, declarations and the names flowTypeKeys gives
// types, which every checker of the program reads alike.
var flowAdmissionIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	build   *flowAdmissionBuild
}

// flowAdmissionBuild is the index being made for one program, shared by every worker that asks: each takes the next
// file no one has taken, reads its sites through its own checker and adds them, so the files are read across the
// workers rather than by one while the others wait. Each waits until every file is read, then reads the whole index.
type flowAdmissionBuild struct {
	files      []*ast.SourceFile
	classes    map[*ast.Node]bool
	next       atomic.Int64
	read       sync.WaitGroup
	adding     sync.Mutex
	admissions *flowAdmissions
}

// flowFileSites is what one file adds to the index: each site under the types its value may hold, each accessor
// class's sites, and the types narrowings from `unknown`, `object` or `{}` give a value.
type flowFileSites struct {
	bySource             map[flowKey][]*flowSite
	seeds                map[*ast.Node][]*flowSite
	narrowedFromAnything []flowKey
}

// flowSite is one site: the types of the slot its value goes into.
type flowSite struct {
	targets []flowKey
}

// flowAdmissionsOf is the program's index for the accessor classes in classes, read through typeChecker.
func flowAdmissionsOf(
	program rule.Program,
	typeChecker *checker.Checker,
	classes map[*ast.Node]bool,
) *flowAdmissions {
	cache := &flowAdmissionIndexes
	cache.Lock()
	if cache.build == nil || cache.program != program.Identity() {
		build := &flowAdmissionBuild{classes: classes, admissions: &flowAdmissions{
			bySource: map[flowKey][]*flowSite{},
			seeds:    map[*ast.Node][]*flowSite{},
			reached:  map[*ast.Node]map[flowKey]bool{},
		}}
		for _, sourceFile := range program.SourceFiles() {
			if !sourceFile.IsDeclarationFile && !rule.IsSourceFileDefaultLibrary(program, sourceFile) &&
				!program.IsSourceFileFromExternalLibrary(sourceFile) {
				build.files = append(build.files, sourceFile)
			}
		}
		build.read.Add(len(build.files))
		cache.program, cache.build = program.Identity(), build
	}
	build := cache.build
	cache.Unlock()
	for {
		index := int(build.next.Add(1)) - 1
		if index >= len(build.files) {
			break
		}
		sites := flowSitesOf(typeChecker, program, build.files[index], build.classes)
		build.adding.Lock()
		for key, each := range sites.bySource {
			build.admissions.bySource[key] = append(build.admissions.bySource[key], each...)
		}
		for class, each := range sites.seeds {
			build.admissions.seeds[class] = append(build.admissions.seeds[class], each...)
		}
		build.admissions.narrowedFromAnything = append(build.admissions.narrowedFromAnything,
			sites.narrowedFromAnything...)
		build.adding.Unlock()
		build.read.Done()
	}
	build.read.Wait()
	return build.admissions
}

/*
 * flowSitesOf is every site one file holds, read through typeChecker. A site whose slot names no type is no road, so
 * its value is never asked about, unless it reads a name or a property, where a narrowing may show. A call's or a JSX
 * element's signature is resolved before any of its arguments is asked about, as the checker's own check does: asking
 * for a context-sensitive argument's type first fixes its parameters before inference, and every later reader of
 * them then reads an error type.
 */
func flowSitesOf(
	typeChecker *checker.Checker,
	program rule.Program,
	sourceFile *ast.SourceFile,
	classes map[*ast.Node]bool,
) flowFileSites {
	sites := flowFileSites{bySource: map[flowKey][]*flowSite{}, seeds: map[*ast.Node][]*flowSite{}}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindCallExpression, ast.KindNewExpression, ast.KindJsxOpeningElement,
			ast.KindJsxSelfClosingElement, ast.KindTaggedTemplateExpression, ast.KindDecorator:
			typeChecker.GetResolvedSignature(node)
		}
		if flowSlot(node) {
			site := &flowSite{}
			if slot := flowSlotType(typeChecker, node, 0); slot != nil {
				site.targets = flowTypeKeys(typeChecker, program, slot)
			}
			readsName := node.Kind == ast.KindIdentifier || node.Kind == ast.KindPropertyAccessExpression
			if len(site.targets) != 0 || readsName {
				valueType := typeChecker.GetTypeAtLocation(node)
				sources := flowTypeKeys(typeChecker, program, valueType)
				if len(site.targets) != 0 {
					for _, key := range sources {
						sites.bySource[key] = append(sites.bySource[key], site)
					}
					for _, class := range flowClassesIn(typeChecker, program, valueType, classes) {
						sites.seeds[class] = append(sites.seeds[class], site)
					}
				}
				if declared := flowDeclaredType(typeChecker, node); declared != nil && declared != valueType {
					if receivesEveryClass(typeChecker, declared) {
						sites.narrowedFromAnything = append(sites.narrowedFromAnything, sources...)
					} else {
						// The value the declared type held now holds the narrowed one: a road between the two.
						narrowing := &flowSite{targets: sources}
						for _, key := range flowTypeKeys(typeChecker, program, declared) {
							sites.bySource[key] = append(sites.bySource[key], narrowing)
						}
					}
				}
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return sites
}

// flowSlot is whether node is an expression written where a value goes into a slot with a type: an argument, a
// return or an arrow's expression body, a yield's operand, an initializer, an assignment's right side, an object
// literal's field or shorthand field, an array literal's element, a spread's operand, `satisfies`'s operand, or a JSX
// attribute's value or spread. A destructuring target is no value.
func flowSlot(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil || !ast.IsExpression(node) {
		return false
	}
	// A function or class written in place is no value a class's instance can be, and asking its type before its
	// context is read fixes its parameters' types.
	switch node.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindClassExpression:
		return false
	}
	switch parent.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return slices.Contains(parent.Arguments(), node)
	case ast.KindReturnStatement, ast.KindYieldExpression, ast.KindSatisfiesExpression, ast.KindJsxExpression,
		ast.KindJsxSpreadAttribute:
		return true
	case ast.KindSpreadAssignment, ast.KindSpreadElement, ast.KindArrayLiteralExpression:
		return !flow.IsDestructuringTarget(node)
	case ast.KindArrowFunction:
		return parent.Body() == node
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyDeclaration, ast.KindBindingElement:
		return parent.Initializer() == node
	case ast.KindPropertyAssignment:
		return parent.Initializer() == node && !flow.IsDestructuringTarget(parent.Parent)
	case ast.KindShorthandPropertyAssignment:
		return parent.Name() == node && !flow.IsDestructuringTarget(parent.Parent)
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindEqualsToken, ast.KindQuestionQuestionEqualsToken, ast.KindBarBarEqualsToken,
			ast.KindAmpersandAmpersandEqualsToken:
			return binary.Right == node
		}
	}
	return false
}

/*
 * flowSlotType is the type of the slot a slot's value goes into, read from what declares it, never from the checker's
 * contextual type: asked of an argument or a JSX attribute out of the checker's own order, a contextual type fixed
 * types that other rules then read differently, run to run, as a house's census showed and no fixture has yet
 * reproduced (TestTheFlowIndexLeavesTheTypeVerdictClean). So the slot is read where it is declared: an argument's
 * parameter in the call's resolved signature, a JSX attribute's prop in the element's, an annotated variable's,
 * parameter's or field's type, an annotated function's return type, an assignment target's type, `satisfies`'s type,
 * and an object or array literal's member through the slot the literal itself goes into, to flowTypeDepth. Any other
 * slot, an unannotated callback's return say, is none, and carries no road.
 */
func flowSlotType(typeChecker *checker.Checker, node *ast.Node, depth int) *checker.Type {
	parent := node.Parent
	if parent == nil || depth > flowTypeDepth {
		return nil
	}
	switch parent.Kind {
	case ast.KindParenthesizedExpression:
		return flowSlotType(typeChecker, parent, depth+1)
	case ast.KindCallExpression, ast.KindNewExpression:
		position := slices.Index(parent.Arguments(), node)
		signature := typeChecker.GetResolvedSignature(parent)
		if position < 0 || signature == nil {
			return nil
		}
		return typeChecker.GetTypeAtPosition(signature, position)
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyDeclaration:
		if parent.Initializer() != node || parent.Type() == nil {
			return nil
		}
		return checker.CheckerGetTypeFromTypeNode(typeChecker, parent.Type())
	case ast.KindReturnStatement, ast.KindArrowFunction:
		function := parent
		if parent.Kind == ast.KindReturnStatement {
			function = ast.GetContainingFunction(parent)
		}
		if function == nil || function.Type() == nil {
			return nil
		}
		return checker.CheckerGetTypeFromTypeNode(typeChecker, function.Type())
	case ast.KindBinaryExpression:
		return typeChecker.GetTypeAtLocation(parent.AsBinaryExpression().Left)
	case ast.KindSatisfiesExpression:
		return checker.CheckerGetTypeFromTypeNode(typeChecker, parent.Type())
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		literalSlot := flowSlotType(typeChecker, parent.Parent, depth+1)
		key := ast.GetPropertyNameForPropertyNameNode(parent.Name())
		if literalSlot == nil || key == ast.InternalSymbolNameMissing {
			return nil
		}
		if property := typeChecker.GetPropertyOfType(literalSlot, key); property != nil {
			return typeChecker.GetTypeOfSymbol(property)
		}
		return nil
	case ast.KindSpreadAssignment, ast.KindArrayLiteralExpression:
		// A spread's value and an array's element go into the literal's own slot, read whole: an array's slot is named
		// by its element type (flowTypeKeys).
		literal := parent
		if parent.Kind == ast.KindSpreadAssignment {
			literal = parent.Parent
		}
		return flowSlotType(typeChecker, literal, depth+1)
	case ast.KindJsxExpression, ast.KindJsxSpreadAttribute:
		return flowJsxSlotType(typeChecker, parent)
	}
	return nil
}

// flowJsxSlotType is the type of the slot a JSX attribute's value or spread goes into: the element's props in its
// resolved signature, for a value the prop its attribute names.
func flowJsxSlotType(typeChecker *checker.Checker, holder *ast.Node) *checker.Type {
	attribute := holder
	if holder.Kind == ast.KindJsxExpression {
		attribute = holder.Parent
		if attribute == nil || attribute.Kind != ast.KindJsxAttribute {
			return nil
		}
	}
	if attribute.Parent == nil || attribute.Parent.Parent == nil {
		return nil
	}
	element := attribute.Parent.Parent
	signature := typeChecker.GetResolvedSignature(element)
	if signature == nil || len(signature.Parameters()) == 0 {
		return nil
	}
	properties := typeChecker.GetTypeAtPosition(signature, 0)
	if attribute.Kind == ast.KindJsxSpreadAttribute {
		return properties
	}
	name := attribute.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		return nil
	}
	if property := typeChecker.GetPropertyOfType(properties, name.Text()); property != nil {
		return typeChecker.GetTypeOfSymbol(property)
	}
	return nil
}

// flowDeclaredType is the declared type of a name or property a slot's value reads, which a narrowing there may have
// narrowed, and nil for any other value.
func flowDeclaredType(typeChecker *checker.Checker, node *ast.Node) *checker.Type {
	var symbol *ast.Symbol
	switch node.Kind {
	case ast.KindIdentifier:
		symbol = typeChecker.GetSymbolAtLocation(node)
		if node.Parent != nil && node.Parent.Kind == ast.KindShorthandPropertyAssignment {
			symbol = typeChecker.GetShorthandAssignmentValueSymbol(node.Parent)
		}
	case ast.KindPropertyAccessExpression:
		symbol = typeChecker.GetSymbolAtLocation(node.AsPropertyAccessExpression().Name())
	default:
		return nil
	}
	if symbol == nil || symbol.Flags()&(ast.SymbolFlagsVariable|ast.SymbolFlagsProperty) == 0 {
		return nil
	}
	return typeChecker.GetTypeOfSymbol(symbol)
}

// receivesEveryClass is a declared type a narrowing reads every class out of: `unknown`, `object` or `{}`.
func receivesEveryClass(typeChecker *checker.Checker, declared *checker.Type) bool {
	if declared.Flags()&(checker.TypeFlagsUnknown|checker.TypeFlagsNonPrimitive) != 0 {
		return true
	}
	return declared.Flags()&checker.TypeFlagsObject != 0 && declared.ObjectFlags()&checker.ObjectFlagsAnonymous != 0 &&
		len(typeChecker.GetPropertiesOfType(declared)) == 0 &&
		len(typeChecker.GetSignaturesOfType(declared, checker.SignatureKindCall)) == 0 &&
		len(typeChecker.GetSignaturesOfType(declared, checker.SignatureKindConstruct)) == 0 &&
		len(typeChecker.GetIndexInfosOfType(declared)) == 0
}

// flowTypeKeys names every type valueType is or holds as the index names types: each union and intersection member,
// constraint and type argument, to flowTypeDepth.
func flowTypeKeys(typeChecker *checker.Checker, program rule.Program, valueType *checker.Type) []flowKey {
	var keys []flowKey
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsInstantiable != 0:
			walk(checker.CheckerGetBaseConstraintOfType(typeChecker, current), depth+1)
		case current.Flags()&checker.TypeFlagsObject != 0:
			// The default library's generic types are its containers, an Array, a Promise or a Record, whose values
			// hold their type arguments' values, so one is named by its type arguments alone: every container shares
			// one declaration, and naming it would join every road through any of them. Any other generic type is
			// named by its declaration alone, since a value of `Schema<Instant>` holds no Instant.
			arguments := flowTypeArguments(typeChecker, current)
			key := flowTypeKey(typeChecker, current)
			if !flowLibraryContainer(program, key, arguments) {
				if !slices.Contains(keys, key) {
					keys = append(keys, key)
				}
				return
			}
			for _, argument := range arguments {
				walk(argument, depth+1)
			}
		}
	}
	walk(valueType, 0)
	return keys
}

// flowTypeKey names an object type by its alias's declaration or its own symbol's, which every checker of the program
// shares, and by its text when it has neither.
func flowTypeKey(typeChecker *checker.Checker, objectType *checker.Type) flowKey {
	symbol := objectType.Symbol()
	if alias := objectType.Alias(); alias != nil && alias.Symbol() != nil {
		symbol = alias.Symbol()
	}
	if symbol != nil && len(symbol.Declarations()) != 0 {
		return flowKey{declaration: symbol.Declarations()[0]}
	}
	return flowKey{text: typeChecker.TypeToString(objectType)}
}

// flowTypeArguments is an object type's alias's type arguments and its reference's.
func flowTypeArguments(typeChecker *checker.Checker, objectType *checker.Type) []*checker.Type {
	var arguments []*checker.Type
	if alias := objectType.Alias(); alias != nil {
		arguments = append(arguments, alias.TypeArguments()...)
	}
	if objectType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		arguments = append(arguments, checker.CheckerGetTypeArguments(typeChecker, objectType)...)
	}
	return arguments
}

// flowClassesIn is every class of classes whose value valueType may hold: the class of each instance type it is or
// holds, as flowTypeKeys reads it, and each class that one extends.
func flowClassesIn(
	typeChecker *checker.Checker,
	program rule.Program,
	valueType *checker.Type,
	classes map[*ast.Node]bool,
) []*ast.Node {
	var found []*ast.Node
	// withBases adds the class an instance type is of, and each class up its base chain, that classes holds, each
	// once, seen ending a cycle of bases.
	seen := map[*checker.Type]bool{}
	var withBases func(instance *checker.Type)
	withBases = func(instance *checker.Type) {
		if instance == nil || seen[instance] || !isClassInstance(instance) {
			return
		}
		seen[instance] = true
		if symbol := classSymbol(instance); symbol != nil {
			for _, declaration := range symbol.Declarations() {
				if ast.IsClassLike(declaration) && classes[declaration] && !slices.Contains(found, declaration) {
					found = append(found, declaration)
				}
			}
		}
		if declared := declaredClassType(typeChecker, instance); declared != nil {
			for _, base := range checker.CheckerGetBaseTypes(typeChecker, declared) {
				withBases(base)
			}
		}
	}
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsInstantiable != 0:
			walk(checker.CheckerGetBaseConstraintOfType(typeChecker, current), depth+1)
		case current.Flags()&checker.TypeFlagsObject != 0:
			withBases(current)
			arguments := flowTypeArguments(typeChecker, current)
			if !flowLibraryContainer(program, flowTypeKey(typeChecker, current), arguments) {
				return
			}
			for _, argument := range arguments {
				walk(argument, depth+1)
			}
		}
	}
	walk(valueType, 0)
	return found
}

// flowLibraryContainer is whether an object type named key, with type arguments arguments, is one of the default
// library's generic types, whose values hold their type arguments' values.
func flowLibraryContainer(program rule.Program, key flowKey, arguments []*checker.Type) bool {
	return len(arguments) != 0 && key.declaration != nil &&
		rule.IsSourceFileDefaultLibrary(program, ast.GetSourceFileOfNode(key.declaration))
}
