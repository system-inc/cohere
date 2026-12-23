package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// plainOriginDepth is how far plainOrigin follows a value through consts and returns before it stops proving.
const plainOriginDepth = 8

// prototypeMemberLoss is the member a copy may not have, and the class whose accessor or method would lose it, "" for a
// callable member the default library declares, whose values are none of the program's classes'.
type prototypeMemberLoss struct {
	member   string
	class    string
	isMethod bool
}

// unjudgedMembers are the members of its source's type a copy isn't judged for: the ones called a name in named, which
// the copy doesn't take or writes itself, and, for a JSX spread, the callable ones the element's own props take
// (takenByElement). elementProperties answers those props when a callable member is first met, and is nil for every
// other copy.
type unjudgedMembers struct {
	named             []string
	elementProperties func() *checker.Type
}

// plainFunction is a function whose returns were judged, and whether each `structuredClone` counted as plain then.
type plainFunction struct {
	function    *ast.Node
	clonesPlain bool
}

// prototypeMemberCopies judges one file's copies for adamic/no-prototype-member-copy: its checker and program, each
// accessor class's instance type at its constraints, each class and source type's assignability, each function's
// plainness, each declaration's references, each function's rendering, each record's reads and each type's name, all
// kept for the file, and the declarations and functions plainOrigin is judging further out. A declaration is added
// while its value is judged and taken back out after, so only a true cycle ends as unproven. clonesPlain is whether
// that walk takes every `structuredClone` for plain (plainOrCloned), or only one plainClone proves.
//
// Whatever another file has to say, the program's index says, and it is asked through questions alone, so each answer
// the verdict rests on is kept with it. answers is that index, for what no answer holds: where a class is declared.
type prototypeMemberCopies struct {
	typeChecker *checker.Checker
	program     rule.Program
	questions   *copyQuestions
	answers     *programCopyAnswers
	names       *flowTypeNames
	instances   map[*ast.Node]*checker.Type
	assignable  map[[2]any]bool
	plain       map[plainFunction]bool
	clonesPlain bool
	judging     map[*ast.Node]bool
	references  map[*ast.Node][]*ast.Node
	rendered    map[*ast.Node]bool
	recordsRead map[*ast.Node]bool
}

// newPrototypeMemberCopies is a file's judgment with nothing asked yet, over what answers its questions.
func newPrototypeMemberCopies(typeChecker *checker.Checker, answers *programCopyAnswers) *prototypeMemberCopies {
	return &prototypeMemberCopies{
		typeChecker: typeChecker,
		program:     answers.program,
		questions:   newCopyQuestions(answers, answers.kept != nil),
		answers:     answers,
		names:       newFlowTypeNames(typeChecker, answers.program),
		instances:   map[*ast.Node]*checker.Type{},
		assignable:  map[[2]any]bool{},
		plain:       map[plainFunction]bool{},
		judging:     map[*ast.Node]bool{},
		references:  map[*ast.Node][]*ast.Node{},
		rendered:    map[*ast.Node]bool{},
		recordsRead: map[*ast.Node]bool{},
	}
}

// judgeAssignedRest judges an object literal destructuring target written as an assignment's left side,
// `({ a, ...rest } = v)`, whose last member is a rest: it copies v's members but those named before it.
func (copies *prototypeMemberCopies) judgeAssignedRest(
	literal *ast.Node,
	report func(node *ast.Node, copyKind string, lost prototypeMemberLoss),
) {
	members := literal.AsObjectLiteralExpression().Properties.Nodes
	if len(members) == 0 || members[len(members)-1].Kind != ast.KindSpreadAssignment {
		return
	}
	target := literal
	for target.Parent != nil && target.Parent.Kind == ast.KindParenthesizedExpression {
		target = target.Parent
	}
	parent := target.Parent
	if parent == nil || parent.Kind != ast.KindBinaryExpression {
		return
	}
	binary := parent.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken || binary.Left != target {
		return
	}
	var named []string
	for _, member := range members[:len(members)-1] {
		key := ast.GetPropertyNameForPropertyNameNode(member.Name())
		if key == ast.InternalSymbolNameMissing {
			named = nil
			break
		}
		named = append(named, key)
	}
	sourceType := copies.typeChecker.GetTypeAtLocation(binary.Right)
	if lost, found := copies.lostFromType(sourceType, binary.Right, unjudgedMembers{named: named}); found {
		report(members[len(members)-1], "rest copy", lost)
	}
}

// restNamedBefore is the keys an object binding pattern's elements before its rest take, which the rest doesn't copy,
// and false when one of them is computed so its key can't be read.
func restNamedBefore(elements []*ast.Node) ([]string, bool) {
	named := make([]string, 0, len(elements))
	for _, element := range elements {
		binding := element.AsBindingElement()
		name := binding.PropertyName
		if name == nil {
			name = element.Name()
		}
		if name == nil || name.Kind == ast.KindComputedPropertyName {
			return nil, false
		}
		key := ast.GetPropertyNameForPropertyNameNode(name)
		if key == ast.InternalSymbolNameMissing {
			return nil, false
		}
		named = append(named, key)
	}
	return named, true
}

// writtenKeys is the keys an object literal's members or a JSX element's attributes write, for the ones after a spread,
// which are the copy's own whatever the source held (Adamic's ruling of 2026-12-22 on #bhn8acw). A computed key counts
// when its type is one literal, and an attribute when its name is plain, `key` apart, which React takes for itself and
// never hands on. A spread writes none here, since its own source may lack the member, nor does `__proto__: value`.
func (copies *prototypeMemberCopies) writtenKeys(members []*ast.Node) []string {
	var keys []string
	for _, member := range members {
		name := member.Name()
		if name == nil || member.Kind == ast.KindSpreadAssignment || name.Kind == ast.KindJsxNamespacedName ||
			writesPrototype(member) {
			continue
		}
		if member.Kind == ast.KindJsxAttribute && name.Text() == "key" {
			continue
		}
		if name.Kind == ast.KindComputedPropertyName {
			expression := name.Expression()
			if key, single := singleKeyName(copies.typeChecker.GetTypeAtLocation(expression)); single {
				keys = append(keys, key)
			}
			continue
		}
		if key := ast.GetPropertyNameForPropertyNameNode(name); key != ast.InternalSymbolNameMissing {
			keys = append(keys, key)
		}
	}
	return keys
}

// lostFrom is the member a copy of expression may not have, and whether there is one: none when the expression is
// proven plain, and otherwise as its type says (lostFromType).
func (copies *prototypeMemberCopies) lostFrom(
	expression *ast.Node,
	unjudged unjudgedMembers,
) (prototypeMemberLoss, bool) {
	return copies.lostFromType(copies.typeChecker.GetTypeAtLocation(expression), expression, unjudged)
}

// lostFromType is the first member a copy of a value of sourceType, from origin, may not have, the unjudged ones left
// out, and whether there is one. A plain origin loses nothing. A union loses what any member does.
func (copies *prototypeMemberCopies) lostFromType(
	sourceType *checker.Type,
	origin *ast.Node,
	unjudged unjudgedMembers,
) (prototypeMemberLoss, bool) {
	if sourceType == nil || (origin != nil && copies.plainOrigin(origin, 0)) {
		return prototypeMemberLoss{}, false
	}
	for part := range type_checking.UnionTypePartsSequence(sourceType) {
		if part.Flags()&checker.TypeFlagsInstantiable != 0 {
			part = checker.CheckerGetBaseConstraintOfType(copies.typeChecker, part)
			if part == nil {
				continue
			}
			for member := range type_checking.UnionTypePartsSequence(part) {
				if lost, found := copies.lostFromPart(member, origin, unjudged); found {
					return lost, true
				}
			}
			continue
		}
		if lost, found := copies.lostFromPart(part, origin, unjudged); found {
			return lost, true
		}
	}
	return prototypeMemberLoss{}, false
}

// lostFromPart is the first member a copy of a value of one union member, part, may not have, the unjudged ones left
// out. `null`, `undefined`, `any`, `unknown`, a primitive and a class's own instance type lose nothing here, and an
// origin that is plain or a clone (plainOrCloned) names no class. A callable member the element takes isn't judged as a
// data member either, so no accessor holding one is looked for.
func (copies *prototypeMemberCopies) lostFromPart(
	part *checker.Type,
	origin *ast.Node,
	unjudged unjudgedMembers,
) (prototypeMemberLoss, bool) {
	if part.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 || isClassInstance(part) {
		return prototypeMemberLoss{}, false
	}
	var dataMembers []*ast.Symbol
	for _, property := range copies.typeChecker.GetPropertiesOfType(part) {
		if slices.Contains(unjudged.named, property.Name()) || droppedFromCopyType(property) {
			continue
		}
		if copies.callableMember(property) {
			if unjudged.elementProperties != nil && copies.takenByElement(property, unjudged.elementProperties()) {
				continue
			}
			if copies.names.declaredByLibrary(property) {
				return prototypeMemberLoss{member: property.Name(), isMethod: true}, true
			}
			if lost, found := copies.lostCallable(part, property); found && !copies.plainOrCloned(origin) {
				return lost, true
			}
			continue
		}
		dataMembers = append(dataMembers, property)
	}
	for _, property := range dataMembers {
		name := accessorMemberName(copies.program, copies.typeChecker, property)
		if class := copies.accessorClassAdmitted(part, name); class != "" {
			return prototypeMemberLoss{member: property.Name(), class: class}, !copies.plainOrCloned(origin)
		}
	}
	return prototypeMemberLoss{}, false
}

// lostCallable is part's callable member as a class that can reach part would lose it, by the class's method of that
// name or by its accessor, and whether one does (accessorClassAdmitted).
func (copies *prototypeMemberCopies) lostCallable(
	part *checker.Type,
	property *ast.Symbol,
) (prototypeMemberLoss, bool) {
	name := accessorMemberName(copies.program, copies.typeChecker, property)
	if class := copies.accessorClassAdmitted(part, methodMemberName(name)); class != "" {
		return prototypeMemberLoss{member: property.Name(), class: class, isMethod: true}, true
	}
	class := copies.accessorClassAdmitted(part, name)
	return prototypeMemberLoss{member: property.Name(), class: class}, class != ""
}

// plainOrCloned is whether every value origin may be is proven plain or a `structuredClone`'s. A clone is never an
// instance of one of the program's classes, so none is named for one. The platform's own cloneable objects, which a
// package may declare as classes, aren't judged yet (#d333s8f), so none of a package's is named either.
func (copies *prototypeMemberCopies) plainOrCloned(origin *ast.Node) bool {
	if origin == nil {
		return false
	}
	copies.clonesPlain = true
	defer func() { copies.clonesPlain = false }()
	return copies.plainOrigin(origin, 0)
}

// droppedFromCopyType is a member tsc leaves out of a copy's type, as its isSpreadableProperty does: a method or an
// accessor a class declares, which a copy of the class's instance never has and whose type says so, and a `#` member.
func droppedFromCopyType(property *ast.Symbol) bool {
	if slices.ContainsFunc(property.Declarations(), ast.IsPrivateIdentifierClassElementDeclaration) {
		return true
	}
	if property.Flags()&(ast.SymbolFlagsMethod|ast.SymbolFlagsAccessor) == 0 {
		return false
	}
	return slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
		return declaration.Parent != nil && ast.IsClassLike(declaration.Parent)
	})
}

// callableMember is a method signature, or a property whose type, in some union member, has a call signature: a
// member a class's prototype can supply as a method (step 1 of the ruling).
func (copies *prototypeMemberCopies) callableMember(property *ast.Symbol) bool {
	if property.Flags()&ast.SymbolFlagsMethod != 0 {
		return true
	}
	propertyType := checker.CheckerGetNonMissingTypeOfSymbol(copies.typeChecker, property)
	if propertyType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(propertyType) {
		if len(copies.typeChecker.GetSignaturesOfType(part, checker.SignatureKindCall)) != 0 {
			return true
		}
	}
	return false
}

// takenByElement is whether an element with props of type properties takes a member of a value spread onto it: its
// props have a member of that name, and every declaration of the spread's member is one of that member's. So a member
// of the same name declared elsewhere isn't taken, alone or in an intersection, nor is one with no declaration. Props
// that are a union take what any of them has. Props that can't be read, and `any`, take nothing.
func (copies *prototypeMemberCopies) takenByElement(member *ast.Symbol, properties *checker.Type) bool {
	if properties == nil {
		return false
	}
	var taken []*ast.Node
	for part := range type_checking.UnionTypePartsSequence(properties) {
		if own := copies.typeChecker.GetPropertyOfType(part, member.Name()); own != nil {
			taken = append(taken, own.Declarations()...)
		}
	}
	declarations := member.Declarations()
	return len(declarations) != 0 && !slices.ContainsFunc(declarations, func(declaration *ast.Node) bool {
		return !slices.Contains(taken, declaration)
	})
}

// elementPropertiesOf is the type of the props the element a JSX spread is written on takes, nil when they can't be
// read. A function that leaves its props to a type parameter of its own, `<Properties>(properties: Properties)`, takes
// whatever is spread, and filled in it would hold the spread's own members and say each is wanted. So there the props
// are the ones it declares, the type parameter read at its constraint.
func (copies *prototypeMemberCopies) elementPropertiesOf(spread *ast.Node) *checker.Type {
	properties := flowJsxProperties(copies.typeChecker, spread)
	if properties.declared != nil && slices.ContainsFunc(type_checking.IntersectionTypeParts(properties.declared),
		func(part *checker.Type) bool {
			return part.Flags()&checker.TypeFlagsTypeParameter != 0 && part.Symbol() != nil &&
				slices.ContainsFunc(part.Symbol().Declarations(), func(declaration *ast.Node) bool {
					return ast.IsFunctionLike(declaration.Parent)
				})
		}) {
		return properties.declared
	}
	return properties.filled
}

// accessorClassAdmitted names the first class holding an accessor called name (accessorMemberName) whose value can
// reach part and whose instance type, at its type parameters' constraints, is assignable to it, and "" when no class is
// (step 2 of the rulings). A program's class reaches part only by a road the program writes (flowAdmissions); a
// package's, or the default library's, also when its package can name part (packageReach). A free type parameter in
// part stands for whatever a caller fills it with, so it is judged as `any`: a `Box<V>` admits a class a Box<number>
// does. A class the checker gives no instance type, and a part still generic past that, can't be decided, and is taken
// as admitted, failing closed.
func (copies *prototypeMemberCopies) accessorClassAdmitted(part *checker.Type, name string) string {
	classes := copies.questions.classesHolding(name)
	if len(classes) == 0 {
		return ""
	}
	keys := copies.names.keysOf(part)
	flow := copies.answers.joined().flow
	for _, className := range classes {
		holding := flow.named[className]
		// Whether the package can name the type is no question for the index: the manifests, which the rule's program
		// fingerprint holds, and the judged file's own types say it.
		if !copies.questions.reaches(className, keys) &&
			!copies.answers.packages.namesType(
				copies.names, flow.declarations.file(copies.program, holding.file), part) {
			continue
		}
		copies.questions.asksFit(holding.file)
		class := flow.declarations.of(copies.program, holding)
		instance, known := copies.instances[class]
		if !known {
			instance = classInstanceAtConstraints(copies.typeChecker, class)
			copies.instances[class] = instance
		}
		if instance == nil {
			return accessorClassName(class)
		}
		key := [2]any{class, part}
		assignable, asked := copies.assignable[key]
		if !asked {
			filled, settled := copies.names.filledIn(part)
			assignable = !settled || copies.typeChecker.IsTypeAssignableTo(instance, filled)
			copies.assignable[key] = assignable
		}
		if assignable {
			return accessorClassName(class)
		}
	}
	return ""
}

// accessorClassName is the name a class declaration or expression is written with, or a class expression's binding's,
// and "an unnamed class" for one with neither.
func accessorClassName(class *ast.Node) string {
	if name := class.Name(); name != nil {
		return name.Text()
	}
	if class.Parent != nil && class.Parent.Kind == ast.KindVariableDeclaration &&
		class.Parent.Name().Kind == ast.KindIdentifier {
		return class.Parent.Name().Text()
	}
	return "an unnamed class"
}

/*
 * plainOrigin is whether expression is proven to evaluate to an object whose every property is its own (step 3 of the
 * rulings): an object literal with no `__proto__: value` member, a conditional whose branches both are plain, a call
 * to one of lib's fresh-object functions (plainLibraryCall), a const's initializer, a rest binding, a call to a
 * function whose every return is plain, a read of a record only read (plainRecordRead), and a parameter plain by its
 * function's references (plainParameter). Past parentheses, `as`, `satisfies` and `!`, which leave the value as it
 * is. A function's answer is kept for the file, and one being judged further out answers no, so recursion proves
 * nothing.
 * expression may be a parameter itself, the origin of a rest its binding pattern copies.
 */
func (copies *prototypeMemberCopies) plainOrigin(expression *ast.Node, depth int) bool {
	if expression == nil || depth > plainOriginDepth {
		return false
	}
	if expression.Kind == ast.KindParameter {
		return copies.plainParameter(expression, depth)
	}
	node := ast.SkipOuterExpressions(expression, ast.OEKAll)
	switch node.Kind {
	case ast.KindObjectLiteralExpression:
		return !setsPrototype(node)
	case ast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()
		return copies.plainOrigin(conditional.WhenTrue, depth+1) && copies.plainOrigin(conditional.WhenFalse, depth+1)
	case ast.KindCallExpression:
		return copies.plainCall(node, depth)
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		return plainReferences{copies}.plainRecordRead(node, depth)
	case ast.KindIdentifier:
		symbol := copies.typeChecker.GetSymbolAtLocation(node)
		if symbol == nil {
			return false
		}
		if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			symbol = checker.SkipAlias(symbol, copies.typeChecker)
		}
		return copies.plainBinding(symbol.ValueDeclaration(), depth)
	}
	return false
}

// setsPrototype is whether an object literal has a member that sets its prototype (writesPrototype).
func setsPrototype(literal *ast.Node) bool {
	return slices.ContainsFunc(literal.AsObjectLiteralExpression().Properties.Nodes, writesPrototype)
}

// writesPrototype is whether an object literal's member is `__proto__: value`, which sets the literal's prototype and
// writes no own key, or a JSX attribute of that name, which a compiler may write as one. A computed `['__proto__']`, a
// shorthand `__proto__` and a method of that name write an own key.
func writesPrototype(member *ast.Node) bool {
	if member.Kind != ast.KindPropertyAssignment && member.Kind != ast.KindJsxAttribute {
		return false
	}
	name := member.Name()
	return (name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral) && name.Text() == "__proto__"
}

// plainBinding is whether a declaration binds a plain value: a const of a plain name whose initializer is plain, a
// const's rest element, which binds a fresh copy, or a parameter of a plain name plain by its function's references.
func (copies *prototypeMemberCopies) plainBinding(declaration *ast.Node, depth int) bool {
	if declaration == nil || copies.judging[declaration] {
		return false
	}
	switch declaration.Kind {
	case ast.KindParameter:
		return declaration.Name().Kind == ast.KindIdentifier && copies.plainParameter(declaration, depth)
	case ast.KindVariableDeclaration:
		variable := declaration.AsVariableDeclaration()
		if !ast.IsVarConst(declaration) || variable.Name().Kind != ast.KindIdentifier || variable.Initializer == nil {
			return false
		}
		copies.judging[declaration] = true
		defer delete(copies.judging, declaration)
		return copies.plainOrigin(variable.Initializer, depth+1)
	case ast.KindBindingElement:
		if declaration.AsBindingElement().DotDotDotToken == nil || declaration.Parent == nil ||
			declaration.Parent.Kind != ast.KindObjectBindingPattern {
			return false
		}
		root := ast.GetRootDeclaration(declaration)
		if root.Kind == ast.KindVariableDeclaration && ast.IsVarConst(root) {
			return true
		}
		// A parameter's rest binds a fresh copy too, and holds it while nothing writes the binding.
		return root.Kind == ast.KindParameter &&
			!slices.ContainsFunc(plainReferences{copies}.referencesTo(declaration), ast.IsWriteAccess)
	}
	return false
}

// plainLibraryFunctions are lib's functions whose result is a fresh object of own properties alone, the closed list of
// Adamic's second ruling on #bhn8acw (origin 3), matched by their default-library declaration (libraryFunction). Each
// makes an ordinary object and defines every property on it. structuredClone is none, since the clone of a Map is a Map
// (plainClone).
var plainLibraryFunctions = []string{
	"ObjectConstructor.getOwnPropertyDescriptor",
	"ObjectConstructor.getOwnPropertyDescriptors",
	"ObjectConstructor.fromEntries",
	"ObjectConstructor.groupBy",
}

// plainLibraryFunctionNames are plainLibraryFunctions' own names, which libraryFunction gates on.
var plainLibraryFunctionNames = []string{
	"getOwnPropertyDescriptor",
	"getOwnPropertyDescriptors",
	"fromEntries",
	"groupBy",
}

// plainLibraryCall is whether a call is to one of lib's fresh-object functions.
func (copies *prototypeMemberCopies) plainLibraryCall(call *ast.Node) bool {
	return slices.Contains(plainLibraryFunctions,
		libraryFunction(copies.typeChecker, copies.program, call.Expression(), plainLibraryFunctionNames))
}

// plainClone is whether a call is a `structuredClone`, lib's or an installed package's global (privateStateSink), whose
// result is plain by its own type (Adamic's word on #bhn8acw, 2026-12-22). A clone keeps a built-in's prototype and no
// other, so it is plain unless a part of its type has a method the default library declares, as a Map's, a
// ReadonlyMap's and a Date's do. A program's class is never a clone's, and its own methods are lost at the clone, not
// at the copy.
func (copies *prototypeMemberCopies) plainClone(call *ast.Node) bool {
	sink, kind, found := privateStateSink(copies.typeChecker, copies.program, call)
	if !found || kind != privateStateSinkFirst ||
		(sink != "structuredClone" && !strings.HasSuffix(sink, ".structuredClone")) {
		return false
	}
	if copies.clonesPlain {
		return true
	}
	cloned := copies.typeChecker.GetTypeAtLocation(call)
	return cloned != nil && !copies.holdsLibraryMethod(cloned)
}

// holdsLibraryMethod is whether a union member of valueType, a type parameter read at its constraint, has a method the
// default library declares.
func (copies *prototypeMemberCopies) holdsLibraryMethod(valueType *checker.Type) bool {
	for part := range type_checking.UnionTypePartsSequence(valueType) {
		if part.Flags()&checker.TypeFlagsInstantiable != 0 {
			constraint := checker.CheckerGetBaseConstraintOfType(copies.typeChecker, part)
			if constraint != nil && copies.holdsLibraryMethod(constraint) {
				return true
			}
			continue
		}
		if part.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
			continue
		}
		if slices.ContainsFunc(copies.typeChecker.GetPropertiesOfType(part), func(property *ast.Symbol) bool {
			return copies.callableMember(property) && copies.names.declaredByLibrary(property)
		}) {
			return true
		}
	}
	return false
}

// plainParameter is whether a parameter is plain by its function's references (origins 1 and 6 of Adamic's second
// ruling): a first parameter of a function React alone renders (renderedOnly), its props, or a parameter of a function
// the program alone calls with plain arguments there (calledArgumentsPlain). A parameter being judged further out
// fails closed.
func (copies *prototypeMemberCopies) plainParameter(parameter *ast.Node, depth int) bool {
	function := parameter.Parent
	if function == nil || copies.judging[parameter] || depth > plainOriginDepth {
		return false
	}
	position := slices.Index(function.Parameters(), parameter)
	if position < 0 {
		return false
	}
	if position == 0 && (plainReferences{copies}).renderedOnly(function) {
		return true
	}
	copies.judging[parameter] = true
	defer delete(copies.judging, parameter)
	return plainReferences{copies}.calledArgumentsPlain(parameter, position, depth)
}

// plainCall is whether a call's result is plain: one of lib's fresh-object functions (plainLibraryCall), or a function
// declaration, or an arrow or function expression a const binds, neither async nor a generator, every return of which
// is plain. An answer reached while no other function is judged further out is kept, since one reached inside
// another's judgment may have stopped at that function.
func (copies *prototypeMemberCopies) plainCall(call *ast.Node, depth int) bool {
	if copies.plainLibraryCall(call) || copies.plainClone(call) {
		return true
	}
	signature := copies.typeChecker.GetResolvedSignature(call)
	if signature == nil {
		return false
	}
	function := implementationOf(signature.Declaration())
	if function == nil || function.Body() == nil || copies.judging[function] {
		return false
	}
	switch function.Kind {
	case ast.KindFunctionDeclaration:
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		holder := function.Parent
		for holder != nil && holder.Kind == ast.KindParenthesizedExpression {
			holder = holder.Parent
		}
		if holder == nil || holder.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(holder) {
			return false
		}
	default:
		return false
	}
	if ast.GetFunctionFlags(function)&(ast.FunctionFlagsAsync|ast.FunctionFlagsGenerator) != 0 {
		return false
	}
	answered := plainFunction{function: function, clonesPlain: copies.clonesPlain}
	if plain, known := copies.plain[answered]; known {
		return plain
	}
	outermost := len(copies.judging) == 0
	copies.judging[function] = true
	defer delete(copies.judging, function)
	body := function.Body()
	plain := true
	if !ast.IsBlock(body) {
		plain = copies.plainOrigin(body, depth+1)
	} else {
		returned := false
		ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
			returned = true
			if !copies.plainOrigin(statement.AsReturnStatement().Expression, depth+1) {
				plain = false
			}
			return !plain
		})
		plain = plain && returned
	}
	if plain || outermost {
		copies.plain[answered] = plain
	}
	return plain
}
