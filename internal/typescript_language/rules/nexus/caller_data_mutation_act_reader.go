package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationActs is what a function does in its own body: whether something more than working out values and
// changing what it was handed or made, whether it changes anything at all, and the functions of the file it runs, whose
// acts are its own as well. A class stands for what a `new` of it runs. lends are those of them it hands a value that
// is neither, `priceOf(prices, name)` with a table of the module's, which is fine for as long as they only read it.
type callerDataMutationActs struct {
	more    bool
	changes bool
	reaches []*ast.Node
	lends   []*ast.Node
}

// callerDataMutationActReader reads one function's acts. Each of these is something more:
//
//   - a call it can't read: of anything but a function of this file or a computation of the language's own
//     (rule.IsLanguageLibraryComputation), so of `console.log`, `fetch`, an imported function, a parameter, or a member
//     reached by brackets. A `new` is read as a call is, of a class of the language's or one written whole in this
//     file, an error of its own that extends one of the language's among them.
//   - a function handed to a call where it can't be read, `lines.sort(compare)` with `compare` a parameter or `any`.
//   - a write to something the function neither was handed nor made: `this`, a module's variable, what a module's Map
//     holds, or a parameter whose default is shared.
//   - a write to a property a browser or a package declares, `element.textContent = total`, which shows something.
//   - a getter or a setter of the project's, `import()`, a tagged template, a class, `using`, and a loop or a spread
//     over a value whose next element some other code makes, `rows: Iterable<Row>`.
//
// Throwing is fine, and so are waiting for a promise and reading a module's variable. Code written in the function but
// outside a function of its own that the graph holds counts as run here, a callback's among it.
type callerDataMutationActReader struct {
	ruleContext rule.Context
	program     rule.Program
	markers     *type_checking.ContractMarkers
	graph       *callerDataMutationCallGraph
	function    *ast.Node
	acts        callerDataMutationActs
}

// callerDataMutationReadActs reads a function's acts from its parameters and its body, or a class's from what a `new`
// of it runs: its properties' own values and its constructor.
func callerDataMutationReadActs(
	ruleContext rule.Context,
	program rule.Program,
	markers *type_checking.ContractMarkers,
	graph *callerDataMutationCallGraph,
	function *ast.Node,
) callerDataMutationActs {
	reader := &callerDataMutationActReader{
		ruleContext: ruleContext,
		program:     program,
		markers:     markers,
		graph:       graph,
		function:    function,
	}
	run := function
	if ast.IsClassLike(function) {
		for _, member := range function.Members() {
			if member.Kind == ast.KindPropertyDeclaration && !ast.IsStatic(member) {
				reader.read(member.Initializer())
			}
		}
		run = ast.GetFirstConstructorWithBody(function)
	}
	if run != nil {
		for _, parameter := range run.Parameters() {
			reader.read(parameter)
		}
		reader.read(run.Body())
	}
	return reader.acts
}

// read reads a node and everything in it, and stops at the first thing that is something more.
func (reader *callerDataMutationActReader) read(node *ast.Node) bool {
	if node == nil || ast.IsTypeNode(node) || reader.graph.holds(node) {
		return reader.acts.more
	}
	if reader.isSomethingMore(node) {
		reader.acts.more = true
		return true
	}
	return node.ForEachChild(reader.read)
}

// isSomethingMore judges one node, what is inside it aside.
func (reader *callerDataMutationActReader) isSomethingMore(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindCallExpression:
		return !reader.isReadableCall(node)
	case ast.KindNewExpression:
		if class := reader.classNamed(node.Expression()); class != nil {
			reader.runs(class, node.Arguments())
			return false
		}
		return !reader.isLanguageCall(node.Expression()) || !reader.areReadable(node.Arguments())
	case ast.KindTaggedTemplateExpression, ast.KindClassDeclaration, ast.KindClassExpression:
		return true
	case ast.KindVariableDeclarationList:
		return node.Flags&ast.NodeFlagsUsing != 0
	case ast.KindForOfStatement:
		loop := node.AsForInOrOfStatement()
		return loop.AwaitModifier != nil || !reader.isReadableSequence(loop.Expression)
	case ast.KindSpreadElement:
		return !reader.isReadableSequence(node.AsSpreadElement().Expression)
	case ast.KindDeleteExpression:
		reader.acts.changes = true
		return !reader.isWriteInside(ast.SkipParentheses(node.AsDeleteExpression().Expression))
	case ast.KindBindingElement:
		return reader.readsAccessorByPattern(node)
	case ast.KindIdentifier:
		return type_checking.IsWriteTarget(node) && !reader.isLocalBinding(node)
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		if type_checking.IsWriteTarget(node) {
			reader.acts.changes = true
			if !reader.isWriteInside(node) {
				return true
			}
		}
		return callerDataMutationIsProjectAccessor(reader.memberOf(node))
	}
	return false
}

// isReadableCall says whether a call runs only code this reader can read, noting the function of the file it runs, and
// changes nothing but what the function was handed or made.
func (reader *callerDataMutationActReader) isReadableCall(call *ast.Node) bool {
	if callee := reader.graph.callee[call]; callee != nil {
		reader.runs(callee, call.Arguments())
		return true
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind == ast.KindSuperKeyword {
		// The only class read that extends anything extends an error of the language's (isBaseReadable).
		return reader.areReadable(call.Arguments())
	}
	if !reader.isLanguageCall(callee) || !reader.areReadable(call.Arguments()) {
		return false
	}
	if callee.Kind != ast.KindPropertyAccessExpression {
		return true
	}
	access := callee.AsPropertyAccessExpression()
	if !correctnessNoCallerDataMutationWriterNames[access.Name().Text()] ||
		!correctnessNoCallerDataMutationIsWriter(reader.ruleContext, access.Name()) {
		return true
	}
	reader.acts.changes = true
	return reader.isHandedOrMade(access.Expression, map[*ast.Node]bool{})
}

// runs notes a function of the file, or a class, that a call or a `new` runs with arguments, and whether it's lent one
// that this function was neither handed nor made.
func (reader *callerDataMutationActReader) runs(function *ast.Node, arguments []*ast.Node) {
	reader.acts.reaches = append(reader.acts.reaches, function)
	if slices.ContainsFunc(arguments, func(argument *ast.Node) bool {
		return !reader.isHandedOrMade(argument, map[*ast.Node]bool{})
	}) {
		reader.acts.lends = append(reader.acts.lends, function)
	}
}

// classNamed is the class a `new` names, where all it runs is written in this file or is the language's: nil for one
// declared somewhere else, one that extends anything but an error of the language's, whose constructor runs too, and
// one a decorator may put another in the place of.
func (reader *callerDataMutationActReader) classNamed(expression *ast.Node) *ast.Node {
	name := ast.SkipParentheses(expression)
	if name.Kind != ast.KindIdentifier {
		return nil
	}
	declarations := rule.DeclarationsIn(
		reader.ruleContext.SourceFile,
		reader.ruleContext.TypeChecker.GetSymbolAtLocation(name),
	)
	if len(declarations) != 1 || declarations[0].Kind != ast.KindClassDeclaration ||
		!reader.isBaseReadable(declarations[0]) || ast.HasDecorators(declarations[0]) ||
		slices.ContainsFunc(declarations[0].Members(), ast.HasDecorators) {
		return nil
	}
	return declarations[0]
}

// isBaseReadable says whether what a class extends runs nobody's code: nothing at all, or one of the language's own
// errors, `class OrderError extends Error`, which only keeps what it's handed.
func (reader *callerDataMutationActReader) isBaseReadable(class *ast.Node) bool {
	base := ast.GetClassExtendsHeritageElement(class)
	return base == nil || reader.isLanguageCall(base.Expression()) && type_checking.IsErrorLike(
		reader.program,
		reader.ruleContext.TypeChecker,
		reader.ruleContext.TypeChecker.GetTypeAtLocation(class),
	)
}

// isLanguageCall says whether a call or a `new` of callee is a computation of the language's own. A callee reached by
// brackets and `import()` have no name to ask about, so they are not.
func (reader *callerDataMutationActReader) isLanguageCall(callee *ast.Node) bool {
	name := ast.SkipParentheses(callee)
	if name.Kind == ast.KindPropertyAccessExpression {
		name = name.AsPropertyAccessExpression().Name()
	}
	return name.Kind == ast.KindIdentifier &&
		rule.IsLanguageLibraryComputation(
			reader.program,
			reader.ruleContext.TypeChecker.GetSymbolAtLocation(name),
		)
}

// areReadable says whether every function handed to a call of the language's can be read: written there, a function of
// this file, or another computation of the language's, as in `names.map(String)`. A value whose elements or whose
// waiting some other code runs, an iterator or a promise-like, is no more readable than a function is, and neither is
// an `any` where a function goes.
func (reader *callerDataMutationActReader) areReadable(arguments []*ast.Node) bool {
	typeChecker := reader.ruleContext.TypeChecker
	for _, written := range arguments {
		argument := ast.SkipOuterExpressions(written, ast.OEKParentheses|ast.OEKAssertions)
		if argument.Kind == ast.KindArrowFunction || argument.Kind == ast.KindFunctionExpression ||
			argument.Kind == ast.KindSpreadElement {
			// What is inside is read on the way down.
			continue
		}
		given := typeChecker.GetTypeAtLocation(argument)
		if len(type_checking.CollectAllCallSignatures(typeChecker, given)) != 0 {
			if helper := reader.helperNamed(argument); helper != nil {
				reader.acts.reaches = append(reader.acts.reaches, helper)
				continue
			}
			if !reader.isLanguageCall(argument) {
				return false
			}
			continue
		}
		if type_checking.IsTypeAnyType(given) {
			taken := typeChecker.GetContextualType(written, checker.ContextFlagsNone)
			if taken != nil && len(type_checking.CollectAllCallSignatures(typeChecker, taken)) != 0 {
				return false
			}
		}
		for part := range type_checking.UnionTypePartsSequence(given) {
			if rule.IsLanguageTypeRunningOtherCode(reader.program, checker.SymbolOfType(part)) {
				return false
			}
		}
	}
	return true
}

// helperNamed is the function of the file an expression names, nil where it names none.
func (reader *callerDataMutationActReader) helperNamed(expression *ast.Node) *ast.Node {
	name := expression
	if name.Kind == ast.KindPropertyAccessExpression {
		name = name.AsPropertyAccessExpression().Name()
	}
	if !callerDataMutationIsReferenceName(name) {
		return nil
	}
	symbol := reader.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	for _, declaration := range rule.DeclarationsIn(reader.ruleContext.SourceFile, symbol) {
		if helper := reader.graph.declaredBy(declaration); helper != nil {
			return helper
		}
	}
	return nil
}

// isReadableSequence says whether going through a value runs nobody's code: a string, an array, or one of the
// language's own collections.
func (reader *callerDataMutationActReader) isReadableSequence(expression *ast.Node) bool {
	typeChecker := reader.ruleContext.TypeChecker
	for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeAtLocation(expression)) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsStringLike) ||
			checker.CheckerIsArrayOrTupleType(typeChecker, part) {
			continue
		}
		if !rule.IsLanguageLibraryComputation(reader.program, checker.SymbolOfType(part)) {
			return false
		}
	}
	return true
}

// memberOf is the property an access names, nil for an element reached by a computed key.
func (reader *callerDataMutationActReader) memberOf(access *ast.Node) *ast.Symbol {
	if access.Kind == ast.KindPropertyAccessExpression {
		return reader.ruleContext.TypeChecker.GetSymbolAtLocation(access.AsPropertyAccessExpression().Name())
	}
	if key := access.AsElementAccessExpression().ArgumentExpression; ast.IsStringOrNumericLiteralLike(key) {
		return reader.ruleContext.TypeChecker.GetSymbolAtLocation(key)
	}
	return nil
}

// callerDataMutationIsProjectAccessor says whether a property is a getter or a setter the project wrote, whose code
// runs where the property is read or written.
func callerDataMutationIsProjectAccessor(property *ast.Symbol) bool {
	return property != nil && property.Flags()&ast.SymbolFlagsAccessor != 0 && rule.IsDeclaredInASourceFile(property)
}

// readsAccessorByPattern says whether a name in an object pattern, `const { total } = order`, reads a getter of the
// project's.
func (reader *callerDataMutationActReader) readsAccessorByPattern(element *ast.Node) bool {
	pattern := element.Parent
	if pattern.Kind != ast.KindObjectBindingPattern || element.AsBindingElement().DotDotDotToken != nil {
		return false
	}
	name := element.PropertyName()
	if name == nil {
		name = element.Name()
	}
	if name.Kind != ast.KindIdentifier {
		return false
	}
	typeChecker := reader.ruleContext.TypeChecker
	return callerDataMutationIsProjectAccessor(
		checker.CheckerGetPropertyOfType(typeChecker, typeChecker.GetTypeAtLocation(pattern), name.Text()),
	)
}

// isLocalBinding says whether a written name is a variable or a parameter of the function's own.
func (reader *callerDataMutationActReader) isLocalBinding(name *ast.Node) bool {
	symbol := reference.ReadSymbol(reader.ruleContext.TypeChecker, name)
	declarations := rule.DeclarationsIn(reader.ruleContext.SourceFile, symbol)
	for _, declaration := range declarations {
		if !reader.isInside(declaration) {
			return false
		}
	}
	return len(declarations) != 0
}

// isInside says whether a declaration is written in the function, among its parameters or in its body.
func (reader *callerDataMutationActReader) isInside(declaration *ast.Node) bool {
	return ast.FindAncestor(declaration.Parent, func(node *ast.Node) bool { return node == reader.function }) != nil
}

// isWriteInside says whether a written property or element is the project's or the language's own, and belongs to
// something the function was handed or made.
func (reader *callerDataMutationActReader) isWriteInside(target *ast.Node) bool {
	if target.Kind != ast.KindPropertyAccessExpression && target.Kind != ast.KindElementAccessExpression {
		return false
	}
	if _, throughAccessor := correctnessNoCallerDataMutationInstalledAccessorOf(
		reader.ruleContext,
		reader.markers,
		target,
	); throughAccessor {
		return false
	}
	return !reader.isHostMember(target) && reader.isHandedOrMade(target.Expression(), map[*ast.Node]bool{})
}

// isHostMember says whether a property or an element is one a browser, a runtime or a package declares, or one of a
// value typed `any`, which may be anybody's.
func (reader *callerDataMutationActReader) isHostMember(access *ast.Node) bool {
	member := reader.memberOf(access)
	if member == nil || len(member.Declarations()) == 0 {
		// An element, or a key of an index signature, is its holder's.
		typeChecker := reader.ruleContext.TypeChecker
		holder := checker.CheckerGetApparentType(typeChecker, typeChecker.GetTypeAtLocation(access.Expression()))
		if type_checking.IsTypeAnyType(holder) {
			return true
		}
		if checker.CheckerIsArrayOrTupleType(typeChecker, holder) {
			return false
		}
		member = checker.SymbolOfType(holder)
		if member == nil || len(member.Declarations()) == 0 {
			return false
		}
	}
	return !rule.IsDeclaredInASourceFile(member) &&
		!rule.IsDeclaredByTheLanguage(reader.program, member)
}

// isHandedOrMade says whether whatever can be changed through an expression's value was handed to the function or made
// in it, so that changing it is no act of the function's beyond what its caller can see it was given. A value that
// can't be changed is always so. Anything not known to be either is not: a module's variable, `this` anywhere but in a
// class whose `new` is read, and what a function or a class of the file gives back, which may hold a module's value.
//
// How it's written is read first and its type asked last, since a type is worked out over everything before it in the
// function, and a long function asks about many values.
//
// Mutates: seen the recursion keeps what it found of each variable's declaration, so one written from itself ends
func (reader *callerDataMutationActReader) isHandedOrMade(expression *ast.Node, seen map[*ast.Node]bool) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	return reader.isWrittenAsHandedOrMade(value, seen) || reader.isPrimitive(value)
}

// isWrittenAsHandedOrMade is isHandedOrMade's answer from how a value is written, its type aside.
//
// Mutates: seen as isHandedOrMade does, whose recursion this is part of
func (reader *callerDataMutationActReader) isWrittenAsHandedOrMade(value *ast.Node, seen map[*ast.Node]bool) bool {
	all := func(values []*ast.Node) bool {
		for _, each := range values {
			if !reader.isHandedOrMade(each, seen) {
				return false
			}
		}
		return true
	}
	switch value.Kind {
	case ast.KindIdentifier:
		return reader.isNameHandedOrMade(value, seen)
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		return !reader.isHostMember(value) && reader.isHandedOrMade(value.Expression(), seen)
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindRegularExpressionLiteral:
		return true
	case ast.KindThisKeyword:
		return ast.IsClassLike(reader.function)
	case ast.KindNewExpression:
		return reader.isLanguageCall(value.Expression()) && all(value.Arguments())
	case ast.KindArrayLiteralExpression:
		return all(value.AsArrayLiteralExpression().Elements.Nodes)
	case ast.KindSpreadElement:
		return reader.isHandedOrMade(value.AsSpreadElement().Expression, seen)
	case ast.KindObjectLiteralExpression:
		return reader.areMembersHandedOrMade(value, seen)
	case ast.KindConditionalExpression:
		conditional := value.AsConditionalExpression()
		return reader.isHandedOrMade(conditional.WhenTrue, seen) && reader.isHandedOrMade(conditional.WhenFalse, seen)
	case ast.KindAwaitExpression:
		return reader.isHandedOrMade(value.AsAwaitExpression().Expression, seen)
	case ast.KindBinaryExpression:
		binary := value.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindQuestionQuestionToken, ast.KindBarBarToken, ast.KindAmpersandAmpersandToken,
			ast.KindQuestionQuestionEqualsToken, ast.KindBarBarEqualsToken, ast.KindAmpersandAmpersandEqualsToken:
			return reader.isHandedOrMade(binary.Left, seen) && reader.isHandedOrMade(binary.Right, seen)
		case ast.KindEqualsToken, ast.KindCommaToken:
			return reader.isHandedOrMade(binary.Right, seen)
		}
	case ast.KindCallExpression:
		return reader.isResultHandedOrMade(value, seen)
	}
	return false
}

// isPrimitive says whether an expression's type holds nothing that can be changed.
func (reader *callerDataMutationActReader) isPrimitive(expression *ast.Node) bool {
	given := reader.ruleContext.TypeChecker.GetTypeAtLocation(expression)
	if given == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(given) {
		if !type_checking.IsTypeFlagSet(part, checker.TypeFlagsPrimitive) {
			return false
		}
	}
	return true
}

// areMembersHandedOrMade says whether every value an object literal holds is handed or made, those it spreads among
// them.
//
// Mutates: seen as isHandedOrMade does, whose recursion this is part of
func (reader *callerDataMutationActReader) areMembersHandedOrMade(literal *ast.Node, seen map[*ast.Node]bool) bool {
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		switch member.Kind {
		case ast.KindPropertyAssignment:
			if !reader.isHandedOrMade(member.Initializer(), seen) {
				return false
			}
		case ast.KindShorthandPropertyAssignment:
			if !reader.isNameHandedOrMade(member.Name(), seen) && !reader.isPrimitive(member.Name()) {
				return false
			}
		case ast.KindSpreadAssignment:
			if !reader.isHandedOrMade(member.AsSpreadAssignment().Expression, seen) {
				return false
			}
		}
	}
	return true
}

// isResultHandedOrMade says whether what a call gives back can only hold what the function was handed or made: a method
// of the language's called on such a value, `cart.items.find(...)`, or a function of the language's handed only such
// values, `Object.values(cart.items)`. What a function of the file gives back isn't read.
//
// Mutates: seen as isHandedOrMade does, whose recursion this is part of
func (reader *callerDataMutationActReader) isResultHandedOrMade(call *ast.Node, seen map[*ast.Node]bool) bool {
	callee := ast.SkipParentheses(call.Expression())
	if !reader.isLanguageCall(callee) {
		return false
	}
	for _, argument := range call.Arguments() {
		if !reader.isHandedOrMade(argument, seen) && reader.helperNamed(argument) == nil {
			return false
		}
	}
	if callee.Kind != ast.KindPropertyAccessExpression {
		return true
	}
	receiver := ast.SkipParentheses(callee.AsPropertyAccessExpression().Expression)
	if receiver.Kind == ast.KindIdentifier && rule.IsDeclaredByTheLanguage(
		reader.program,
		reader.ruleContext.TypeChecker.GetSymbolAtLocation(receiver),
	) {
		return true
	}
	return reader.isHandedOrMade(receiver, seen)
}

// isNameHandedOrMade says whether a name stands for something handed to the function or made in it: a parameter, unless
// its default is shared, a callback's parameter when the callback goes to a method of such a value, or a variable of
// the function's own that only ever holds such values.
//
// Mutates: seen as isHandedOrMade does, whose recursion this is part of
func (reader *callerDataMutationActReader) isNameHandedOrMade(name *ast.Node, seen map[*ast.Node]bool) (is bool) {
	symbol := reference.ReadSymbol(reader.ruleContext.TypeChecker, name)
	declarations := rule.DeclarationsIn(reader.ruleContext.SourceFile, symbol)
	if len(declarations) != 1 || !reader.isInside(declarations[0]) {
		return false
	}
	declaration := declarations[0]
	if found, asked := seen[declaration]; asked {
		return found
	}
	// While it's being asked about, a variable written from itself adds nothing to what it holds.
	seen[declaration] = true
	defer func() { seen[declaration] = is }()
	// A name in a pattern holds a part of what the pattern takes apart, or its own default.
	holder := declaration
	for holder.Kind == ast.KindBindingElement || holder.Kind == ast.KindObjectBindingPattern ||
		holder.Kind == ast.KindArrayBindingPattern {
		if holder.Kind == ast.KindBindingElement && holder.Initializer() != nil &&
			!reader.isHandedOrMade(holder.Initializer(), seen) {
			return false
		}
		holder = holder.Parent
	}
	switch holder.Kind {
	case ast.KindParameter:
		isItsOwn := holder.Parent == reader.function ||
			holder.Parent.Kind == ast.KindConstructor && holder.Parent.Parent == reader.function
		if !isItsOwn && !reader.isCallbackOnHandedOrMade(holder.Parent, seen) {
			return false
		}
	case ast.KindVariableDeclaration:
		if loop := holder.Parent.Parent; loop != nil && loop.Kind == ast.KindForOfStatement &&
			!reader.isHandedOrMade(loop.AsForInOrOfStatement().Expression, seen) {
			return false
		}
	default:
		return false
	}
	if holder.Initializer() != nil && !reader.isHandedOrMade(holder.Initializer(), seen) {
		return false
	}
	return reader.areWritesHandedOrMade(symbol, seen)
}

// isCallbackOnHandedOrMade says whether a function is a callback handed to a method of the language's on a value the
// function was handed or made, `cart.items.forEach((item) => ...)`, whose elements its parameters are. A reduce hands
// its callback what it starts from as well, so what else the call is handed counts too.
//
// Mutates: seen as isHandedOrMade does, whose recursion this is part of
func (reader *callerDataMutationActReader) isCallbackOnHandedOrMade(
	function *ast.Node,
	seen map[*ast.Node]bool,
) bool {
	call := ast.WalkUpParenthesizedExpressions(function.Parent)
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	for _, argument := range call.Arguments() {
		if ast.SkipParentheses(argument) != function && !reader.isHandedOrMade(argument, seen) {
			return false
		}
	}
	callee := ast.SkipParentheses(call.Expression())
	return callee.Kind == ast.KindPropertyAccessExpression && reader.isLanguageCall(callee) &&
		reader.isHandedOrMade(callee.AsPropertyAccessExpression().Expression, seen)
}

// areWritesHandedOrMade says whether every value assigned to a variable of the function's is handed or made. A write
// that isn't a plain assignment, a pattern's or a loop's, leaves what it holds unknown.
//
// Mutates: seen as isHandedOrMade does, whose recursion this is part of
func (reader *callerDataMutationActReader) areWritesHandedOrMade(symbol *ast.Symbol, seen map[*ast.Node]bool) bool {
	for _, name := range correctnessNoCallerDataMutationWritesTo(reader.ruleContext, symbol, "") {
		assigned := type_checking.AssignedValue(name)
		if assigned == nil || !reader.isHandedOrMade(assigned, seen) {
			return false
		}
	}
	return true
}
