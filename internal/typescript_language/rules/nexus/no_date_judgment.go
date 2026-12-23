package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// noDateJudgment is one file's state for nexus/correctness-no-date: the program's Instant, the global Date, and what is
// only asked of it.
type noDateJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	// instants is what the program holds an instant as, whose members say which edges the program has.
	instants *timeValueJudgment
	// date is the global Date, whose own signatures, with those of the interface its value is typed with, are no
	// library's edge.
	date *globalDate
	// asked tells code that asks whether something is a Date from code that holds one.
	asked *askedDate
	// readsWallClock is whether the file is the clock's adapter, where the platform's wall-clock read is the clock's
	// own edge (isWallClockRead).
	readsWallClock bool
}

// newNoDateJudgment is a file's judgment, reading the program's Instant modules by its `paths`.
func newNoDateJudgment(ruleContext rule.Context, program rule.Program) *noDateJudgment {
	date := newGlobalDate(ruleContext)
	return &noDateJudgment{
		ruleContext: ruleContext,
		program:     program,
		instants:    newTimeValueJudgment(ruleContext, program, timeKindInstant),
		date:        date,
		asked:       newAskedDate(ruleContext, date),
	}
}

// instantHas says whether the program has a member an edge is, whichever way it is called: a member of what its Instant
// module exports as `Instant`, or of an instant itself, as the class's `toDate` is.
func (judgment *noDateJudgment) instantHas(member string) bool {
	if judgment.instants.instantHas(member) {
		return true
	}
	_, has := judgment.instants.instantMember(member, "instant")
	return has
}

// isShorthandName says whether a name is a shorthand property's, `{ createdAt }`, which reads the value of its name.
func isShorthandName(name *ast.Node) bool {
	return name.Parent != nil && name.Parent.Kind == ast.KindShorthandPropertyAssignment && name.Parent.Name() == name
}

// checkIdentifier reports the name Date where it is the global, as a type or a value, unless it is only what a value or
// a type is asked against, and judges any other name that reads a value as checkValue does.
func (judgment *noDateJudgment) checkIdentifier(node *ast.Node) {
	// A shorthand property's name declares the property and reads the value of its name at once, so it is read.
	if !isShorthandName(node) && ast.IsDeclarationName(node) {
		return
	}
	if judgment.date.isName(node) {
		if judgment.readsWallClock && judgment.isWallClockRead(node) {
			return
		}
		if ast.IsPartOfTypeNode(node) || ast.IsPartOfTypeQuery(node) {
			if !judgment.asked.isTypeQuestion(node) {
				judgment.report(node, noDateType)
			}
			return
		}
		if !judgment.asked.isQuestion(node) {
			judgment.report(node, noDateValue)
		}
		return
	}
	if !judgment.readsValue(node) {
		return
	}
	judgment.checkValue(node)
}

// isWallClockRead says whether the global Date's name, known by its symbol already, is read as the platform's wall
// clock: called as `Date.now()`, with `now` declared in the default library, or made as `new Date()` given no
// argument, bare or through `globalThis`, inside any parentheses. Every other use of Date is no read of the clock.
func (judgment *noDateJudgment) isWallClockRead(name *ast.Node) bool {
	reference := name
	if reference.Parent != nil && reference.Parent.Kind == ast.KindPropertyAccessExpression &&
		reference.Parent.Name() == reference {
		reference = reference.Parent
	}
	for reference.Parent != nil && reference.Parent.Kind == ast.KindParenthesizedExpression {
		reference = reference.Parent
	}
	parent := reference.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindNewExpression:
		return parent.Expression() == reference && len(parent.Arguments()) == 0
	case ast.KindPropertyAccessExpression:
		if parent.Expression() != reference || parent.Name().Kind != ast.KindIdentifier ||
			parent.Name().Text() != "now" {
			return false
		}
		call := parent
		for call.Parent != nil && call.Parent.Kind == ast.KindParenthesizedExpression {
			call = call.Parent
		}
		if call.Parent == nil || call.Parent.Kind != ast.KindCallExpression || call.Parent.Expression() != call {
			return false
		}
		now := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(parent.Name())
		if now == nil || len(now.Declarations()) == 0 {
			return false
		}
		for _, declaration := range now.Declarations() {
			file := ast.GetSourceFileOfNode(declaration)
			if file == nil || !rule.IsSourceFileDefaultLibrary(judgment.program, file) {
				return false
			}
		}
		return true
	}
	return false
}

// readsValue says whether a name reads a value: an expression, or a shorthand property's name, which reads the value
// of the same name. A member's name is the member read's, judged with it, and a name inside a type or `typeof` reads
// no value.
func (judgment *noDateJudgment) readsValue(name *ast.Node) bool {
	parent := name.Parent
	if parent == nil {
		return false
	}
	if isShorthandName(name) {
		return true
	}
	if parent.Kind == ast.KindPropertyAccessExpression && parent.Name() == name {
		return false
	}
	if ast.IsJsxTagName(name) || ast.IsPartOfTypeNode(name) || ast.IsPartOfTypeQuery(name) {
		return false
	}
	return ast.IsExpressionNode(name)
}

// checkValue reports an expression that makes a value of Date's type, unless it stands at one of the two edges or is a
// Date only because it was asked. A `new Date(...)` is reported by its name alone.
func (judgment *noDateJudgment) checkValue(node *ast.Node) {
	if node.Kind == ast.KindNewExpression {
		callee := ast.SkipParentheses(node.Expression())
		if judgment.date.isName(callee) ||
			(callee.Kind == ast.KindPropertyAccessExpression && judgment.date.isName(callee.Name())) {
			return
		}
	}
	if !judgment.date.isType(judgment.ruleContext.TypeChecker.GetTypeAtLocation(node)) ||
		judgment.asked.isReadOfAsked(node) {
		return
	}
	if judgment.isMemberArgument(node, noDateFromDate) {
		return
	}
	if judgment.isMemberCall(node, noDateToDate) {
		if judgment.isLibraryDateDestination(node) {
			return
		}
		judgment.report(node, noDateToDateKept)
		return
	}
	judgment.report(node, noDateHeld)
}

// outermost is an expression with any parentheses and non-null assertions around it, which pass its value on as it is.
func outermost(node *ast.Node) *ast.Node {
	outer := node
	for outer.Parent != nil && (outer.Parent.Kind == ast.KindParenthesizedExpression ||
		outer.Parent.Kind == ast.KindNonNullExpression) {
		outer = outer.Parent
	}
	return outer
}

// isMemberArgument says whether an expression is, inside any parentheses or non-null assertion, the first argument of a
// call of the member of Instant's that member names.
func (judgment *noDateJudgment) isMemberArgument(node *ast.Node, member string) bool {
	outer := outermost(node)
	call := outer.Parent
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	arguments := call.Arguments()
	return len(arguments) > 0 && arguments[0] == outer && judgment.isMemberCall(call, member)
}

// isMemberCall says whether a node is a call of the member of Instant's that member names, on Instant or on an
// instant: the program has a member of that name, and the call's callee, a name or a member read inside any
// parentheses, resolves to a declaration of that name in Instant's module. A member taken out of Instant under another
// name, or into a local, resolves to that local, and its call is no call of Instant's. Where Instant has no such member
// there is nothing to call, and the call is noted under the missing member's name.
func (judgment *noDateJudgment) isMemberCall(node *ast.Node, member string) bool {
	if node.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipParentheses(node.Expression())
	name := callee
	if callee.Kind == ast.KindPropertyAccessExpression {
		name = callee.Name()
	}
	if name.Kind != ast.KindIdentifier || name.Text() != member {
		return false
	}
	if !judgment.instantHas(member) {
		judgment.ruleContext.Note("no edge: Instant has no " + member)
		return false
	}
	symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if mapped_module.IsDeclaredIn(judgment.program, instantCapabilityModule, declaration) {
			return true
		}
	}
	return false
}

// isLibraryDateDestination says whether a value, inside any parentheses or non-null assertion, is handed straight to a
// library's slot typed Date: a call's or a `new`'s argument for such a parameter, an object literal's property for
// such a property, or a JSX attribute for such a prop (isLibraryDateSlot).
func (judgment *noDateJudgment) isLibraryDateDestination(node *ast.Node) bool {
	outer := outermost(node)
	parent := outer.Parent
	if parent == nil {
		return false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	switch parent.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return judgment.isLibraryDateParameter(parent, outer)
	case ast.KindPropertyAssignment:
		if parent.Initializer() != outer || parent.Parent == nil {
			return false
		}
		name, named := propertyNameText(parent.Name())
		if !named {
			return false
		}
		contextual := typeChecker.GetContextualType(parent.Parent, checker.ContextFlagsNone)
		if contextual == nil {
			return false
		}
		return judgment.isLibraryDateSlot(typeChecker.GetPropertyOfType(contextual, name))
	case ast.KindJsxExpression:
		attribute := parent.Parent
		if attribute == nil || attribute.Kind != ast.KindJsxAttribute || attribute.Parent == nil ||
			attribute.Name().Kind != ast.KindIdentifier {
			return false
		}
		// The attribute's own symbol is declared where it is written, so the prop is read off the props type the
		// element's attributes are contextually typed by.
		contextual := typeChecker.GetContextualType(attribute.Parent, checker.ContextFlagsNone)
		if contextual == nil {
			return false
		}
		return judgment.isLibraryDateSlot(typeChecker.GetPropertyOfType(contextual, attribute.Name().Text()))
	}
	return false
}

// isLibraryDateParameter says whether argument is handed to a parameter of call's resolved signature, a rest one
// among them, that is a library's slot typed Date. The global Date's own signatures are none, since a Date handed to
// Date makes a Date.
func (judgment *noDateJudgment) isLibraryDateParameter(call *ast.Node, argument *ast.Node) bool {
	if call.Expression() == argument {
		return false
	}
	index := -1
	for position, each := range call.Arguments() {
		if each == argument {
			index = position
		}
	}
	if index < 0 {
		return false
	}
	signature := judgment.ruleContext.TypeChecker.GetResolvedSignature(call)
	if signature == nil || judgment.isDatesOwnSignature(signature) {
		return false
	}
	parameters := signature.Parameters()
	if index >= len(parameters) {
		if !signature.HasRestParameter() || len(parameters) == 0 {
			return false
		}
		index = len(parameters) - 1
	}
	return judgment.isLibraryDateSlot(parameters[index])
}

// isDatesOwnSignature says whether a signature is declared in the global Date's own interface or the interface its
// value is typed with.
func (judgment *noDateJudgment) isDatesOwnSignature(signature *checker.Signature) bool {
	declaration := signature.Declaration()
	if declaration == nil || declaration.Parent == nil || declaration.Parent.Kind != ast.KindInterfaceDeclaration {
		return false
	}
	owner := judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(declaration.Parent)
	return owner != nil && judgment.date.symbol() != nil &&
		(owner == judgment.date.declared || owner == judgment.date.constructor)
}

// isLibraryDateSlot says whether a parameter's or a property's every declaration sits in a library's declaration file,
// the default library or one the compiler found by searching node_modules, with a type written there that names the
// global Date. A type parameter names no Date, so a slot the library types generically is none.
func (judgment *noDateJudgment) isLibraryDateSlot(symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !(rule.IsSourceFileDefaultLibrary(judgment.program, file) ||
			judgment.program.IsSourceFileFromExternalLibrary(file)) {
			return false
		}
		if !judgment.namesDate(declaration.Type()) {
			return false
		}
	}
	return true
}

// namesDate says whether a written type names the global Date anywhere inside it, by the symbol each name resolves
// to.
func (judgment *noDateJudgment) namesDate(typeNode *ast.Node) bool {
	if typeNode == nil {
		return false
	}
	found := false
	var visit func(child *ast.Node) bool
	visit = func(child *ast.Node) bool {
		if child.Kind == ast.KindTypeReference && judgment.date.isName(child.AsTypeReferenceNode().TypeName) {
			found = true
			return true
		}
		return child.ForEachChild(visit)
	}
	visit(typeNode)
	return found
}

// propertyNameText is a property's name as written, a name, a string or a number, and false for a computed one, whose
// name only the program's values say.
func propertyNameText(name *ast.Node) (string, bool) {
	if name == nil {
		return "", false
	}
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return name.Text(), true
	}
	return "", false
}

// report reports node under a message id, naming Instant's module, what the program holds an instant as, nexus's class
// or the marked bigint its Instant's functions take, and the call that makes a library's Date of one, where the
// program's Instant has it.
func (judgment *noDateJudgment) report(node *ast.Node, id string) {
	held, operand := instantCapabilityName, "instant"
	if judgment.instants.holdsInstantNumbers() {
		held, operand = instantTypeName, "..."
	}
	toDate, hasToDate := judgment.instants.instantMember(noDateToDate, operand)
	options := []policy.MessageOption{}
	if waysOut, says := noDateWaysOut[id]; says {
		options = append(options, waysOut[hasToDate])
	} else if !hasToDate {
		// The Date was made by a function of Instant's own, and an instant has no such member.
		toDate, hasToDate = instantCapabilityName+"."+noDateToDate+"(...)", true
	}
	values := map[string]string{"module": instantCapabilityModule, "held": held}
	if hasToDate {
		values["toDate"] = toDate
	}
	judgment.ruleContext.ReportNode(node, rule.Message{
		Id:          id,
		Description: noDateTexts[id].Render(values, options...),
	})
}
