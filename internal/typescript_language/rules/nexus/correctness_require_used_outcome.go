package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

const (
	correctnessRequireUsedOutcomeStatementId    = "outcomeDroppedByStatement"
	correctnessRequireUsedOutcomeVoidCallbackId = "outcomeDroppedByVoidCallback"
	correctnessRequireUsedOutcomeUnreadId       = "outcomeNeverRead"

	// correctnessRequireUsedOutcomeProperty is the property every arm of an outcome carries.
	correctnessRequireUsedOutcomeProperty = "outcome"

	// correctnessRequireUsedOutcomeCallNameLength is the longest callee the message quotes whole; a
	// longer one, or one spread over lines, is named by its last member.
	correctnessRequireUsedOutcomeCallNameLength = 60
)

// correctnessRequireUsedOutcomeTexts are the rule's messages, one for each way an outcome is dropped,
// whose wording lives in `policy/messages/typescript/correctness-require-used-outcome.json`.
var correctnessRequireUsedOutcomeTexts = map[string]policy.MessageHandle{
	correctnessRequireUsedOutcomeStatementId: policy.MessageOf(
		"nexus/correctness-require-used-outcome",
		correctnessRequireUsedOutcomeStatementId,
	),
	correctnessRequireUsedOutcomeVoidCallbackId: policy.MessageOf(
		"nexus/correctness-require-used-outcome",
		correctnessRequireUsedOutcomeVoidCallbackId,
	),
	correctnessRequireUsedOutcomeUnreadId: policy.MessageOf(
		"nexus/correctness-require-used-outcome",
		correctnessRequireUsedOutcomeUnreadId,
	),
}

func correctnessRequireUsedOutcomeMessage(id string, call string) rule.Message {
	return rule.Message{
		Id:          id,
		Description: correctnessRequireUsedOutcomeTexts[id].Render(map[string]string{"call": call}),
	}
}

// CorrectnessRequireUsedOutcome reports a call that returns an outcome whose `outcome` nobody reads:
// rustc's `#[must_use]` for the house's failures-as-values.
//
//	invalid: File.remove(path);
//	invalid: await removeLater(path);              // Promise<FileSystemResultType>
//	invalid: void File.remove(path);
//	invalid: paths.forEach(path => File.remove(path));
//	invalid: const removal = File.remove(path);    // and nothing reads removal.outcome
//	valid:   const removal = File.remove(path);
//	         if(removal.outcome === 'Failure') console.warn(removal.message);
//	valid:   return File.remove(path);
//	valid:   Assert.succeeded(File.remove(path));
//	valid:   if(File.remove(path).outcome === 'Failure') { ... }
//
// TypeScript refuses a read of a field only one arm carries before the outcome is checked, but it lets
// the whole value fall on the floor: `File.remove(path);` compiles, and a remove that failed is never
// seen. Nexus's File and Directory answer outcomes instead of throwing, so a dropped outcome is a
// swallowed error in a new coat.
//
// # What an outcome is
//
// Read from the type, never from a name. After unwrapping one `Promise`, a union of two or more arms,
// `undefined` and `null` set aside, where each arm is an object type (an intersection included, as
// FileSystemResultType's `{ outcome: 'Success' } & Fields` is) with a property `outcome` whose type is
// one string literal, and the arms name at least two of them. So `{ outcome: 'Success' } | { outcome:
// 'Failure', error }` and every other spelling the house uses (`'Read' | 'NoCohere'`), since a dropped
// outcome is the same bug whatever its words. A lone object type with an `outcome` property is not a
// union to look at, and a union discriminated on another key (`kind`) is not an outcome.
//
// # Used
//
// The value is followed out from the call through parentheses, `await`, the type-only wrappers (`as`,
// `satisfies`, `!`), both branches of a conditional, both sides of `&&`, `||` and `??`, and the right of
// a comma. Where it lands decides:
//
//   - `.outcome` or `['outcome']` on it is a read, and so a comparison on `.outcome` is one.
//   - Kept in a binding, `const`, `let`, `var` or a plain `=` to a name, it is used when some reference
//     to the binding is a use by these same tests: `.outcome`, a destructure taking `outcome` or a rest,
//     the whole value passed, returned, thrown, spread or assigned onward. A binding that is exported
//     is used, since another file may read it.
//   - Destructured where it is made, it is used when the pattern takes `outcome` or a rest.
//   - A concise arrow body is used when the arrow's contextual return type is not void: the arrow's
//     return reaches whoever reads it, and an arrow with no contextual type is checked where it is
//     called, as a call returning an outcome.
//   - Anywhere else (an argument, a `return`, a `throw`, an element, a property, a spread, a template)
//     it is used. This rule follows nothing into a callee or a container.
//
// A Promise that is not yet awaited is a value whose members are its own, so `.then` and `.catch` on
// one are uses; a property other than `outcome` on an outcome is not.
//
// # Dropped
//
// Each reported at the call, under one of three messages:
//
//   - a statement: `File.remove(path);`, `await File.remove(path);`, `File.remove?.(path);`, and the
//     left of a comma. `void File.remove(path)` drops it too: setting an outcome aside on purpose is a
//     `cohere-disable-next-line` with its reason, which says why where `void` says only that.
//   - a concise arrow body whose contextual return type is void, or a union holding void, as every
//     `forEach`, `setTimeout` and event handler callback is: `paths.forEach(path => File.remove(path))`.
//     A contextual return of `unknown` or `any` counts as read, since the caller may read it.
//   - a binding never read, or read only for fields other than `outcome`, and a direct read of another
//     field: `File.remove(path).removed` has not asked whether it failed.
//
// An unawaited call to an async producer dropped as a statement is reported here and by
// `no-floating-promises` both: one says the promise floats, the other that its outcome is lost.
//
// # Declined
//
//   - An outcome inside a container: `await Promise.all(paths.map(path => removeLater(path)))` drops an
//     array of outcomes, and following them through an array is a different analysis.
//   - A binding written twice: a later read counts for the value that was overwritten.
//   - A callback whose block body returns the outcome to a caller that drops it: a `return` is a use,
//     and `strict-void-return` reports a value returned where `void` is expected.
//
// # No fix
//
// What a failure should do is the author's call: warn, exit, retry, or return the outcome upward.
var CorrectnessRequireUsedOutcome = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-used-outcome",

	// The call's type is what makes it an outcome, and the contextual type of an arrow and the symbol a
	// reference reads decide whether it was used.
	NeedsTypeChecker: true,

	// The rule reads types and signatures, never an imported function's body.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				correctnessRequireUsedOutcomeCheckCall(ruleContext, node)
			},
		}
	},
}

// correctnessRequireUsedOutcomeLanding is where a value comes to rest, as far as syntax alone says.
type correctnessRequireUsedOutcomeLanding int

const (
	// correctnessRequireUsedOutcomeLandingUsed is read, returned, passed or kept somewhere this rule does
	// not follow.
	correctnessRequireUsedOutcomeLandingUsed correctnessRequireUsedOutcomeLanding = iota
	// correctnessRequireUsedOutcomeLandingOutcomeRead is `.outcome`, or a destructure taking it.
	correctnessRequireUsedOutcomeLandingOutcomeRead
	// correctnessRequireUsedOutcomeLandingStatement is thrown away by a statement, a `void` or a comma.
	correctnessRequireUsedOutcomeLandingStatement
	// correctnessRequireUsedOutcomeLandingArrowBody is the concise body of an arrow.
	correctnessRequireUsedOutcomeLandingArrowBody
	// correctnessRequireUsedOutcomeLandingBinding is kept in a name, whose references decide.
	correctnessRequireUsedOutcomeLandingBinding
	// correctnessRequireUsedOutcomeLandingOtherField is read for a member other than `outcome`.
	correctnessRequireUsedOutcomeLandingOtherField
	// correctnessRequireUsedOutcomeLandingWrite is the target of a plain `=`, which reads nothing.
	correctnessRequireUsedOutcomeLandingWrite
)

// correctnessRequireUsedOutcomeLanded is a landing with the node that decides it: the arrow for an
// arrow body, the name for a binding, and whether an `await` was passed on the way.
type correctnessRequireUsedOutcomeLanded struct {
	landing correctnessRequireUsedOutcomeLanding
	node    *ast.Node
	awaited bool
}

// correctnessRequireUsedOutcomeCheckCall reports a call returning an outcome that is dropped. Where the
// call lands is read first, from syntax, so a call passed or returned, which is most calls, costs no
// type read.
func correctnessRequireUsedOutcomeCheckCall(ruleContext rule.Context, call *ast.Node) {
	landed := correctnessRequireUsedOutcomeLand(call)
	switch landed.landing {
	case correctnessRequireUsedOutcomeLandingUsed,
		correctnessRequireUsedOutcomeLandingOutcomeRead,
		correctnessRequireUsedOutcomeLandingWrite:
		return
	}

	callType := ruleContext.TypeChecker.GetTypeAtLocation(call)
	promised := false
	if !correctnessRequireUsedOutcomeIsOutcome(ruleContext.TypeChecker, callType) {
		if callType == nil {
			return
		}
		awaitedType := checker.CheckerGetAwaitedType(ruleContext.TypeChecker, callType)
		if awaitedType == nil || awaitedType == callType ||
			!correctnessRequireUsedOutcomeIsOutcome(ruleContext.TypeChecker, awaitedType) {
			return
		}
		promised = true
	}

	id := ""
	switch landed.landing {
	case correctnessRequireUsedOutcomeLandingStatement:
		id = correctnessRequireUsedOutcomeStatementId
	case correctnessRequireUsedOutcomeLandingArrowBody:
		if correctnessRequireUsedOutcomeReturnsVoid(ruleContext.TypeChecker, landed.node) {
			id = correctnessRequireUsedOutcomeVoidCallbackId
		}
	case correctnessRequireUsedOutcomeLandingOtherField:
		// A Promise not yet awaited is read for its own members, `.then` and `.catch`.
		if !promised || landed.awaited {
			id = correctnessRequireUsedOutcomeUnreadId
		}
	case correctnessRequireUsedOutcomeLandingBinding:
		if !correctnessRequireUsedOutcomeBindingRead(ruleContext, landed.node, promised && !landed.awaited) {
			id = correctnessRequireUsedOutcomeUnreadId
		}
	}
	if id == "" {
		return
	}
	ruleContext.ReportNode(call, correctnessRequireUsedOutcomeMessage(id, correctnessRequireUsedOutcomeCallName(
		ruleContext,
		call,
	)))
}

// correctnessRequireUsedOutcomeLand follows a value out from its node to where it comes to rest.
func correctnessRequireUsedOutcomeLand(node *ast.Node) correctnessRequireUsedOutcomeLanded {
	value := node
	awaited := false
	for {
		parent := value.Parent
		if parent == nil {
			return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
		}
		switch parent.Kind {
		case ast.KindParenthesizedExpression,
			ast.KindAsExpression,
			ast.KindSatisfiesExpression,
			ast.KindNonNullExpression,
			ast.KindTypeAssertionExpression:
			value = parent
			continue
		case ast.KindAwaitExpression:
			awaited = true
			value = parent
			continue
		case ast.KindExpressionStatement, ast.KindVoidExpression:
			return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingStatement}
		case ast.KindConditionalExpression:
			if parent.AsConditionalExpression().Condition == value {
				return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
			}
			value = parent
			continue
		case ast.KindBinaryExpression:
			binary := parent.AsBinaryExpression()
			switch {
			case binary.OperatorToken.Kind == ast.KindCommaToken && binary.Left == value:
				return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingStatement}
			case binary.OperatorToken.Kind == ast.KindCommaToken || ast.IsLogicalOrCoalescingBinaryExpression(parent):
				value = parent
				continue
			case binary.OperatorToken.Kind == ast.KindEqualsToken && binary.Left == value:
				return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingWrite}
			case binary.OperatorToken.Kind == ast.KindEqualsToken &&
				ast.SkipParentheses(binary.Left).Kind == ast.KindIdentifier:
				return correctnessRequireUsedOutcomeLanded{
					landing: correctnessRequireUsedOutcomeLandingBinding,
					node:    ast.SkipParentheses(binary.Left),
					awaited: awaited,
				}
			}
			return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
		case ast.KindPropertyAccessExpression:
			access := parent.AsPropertyAccessExpression()
			if access.Expression != value {
				return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
			}
			return correctnessRequireUsedOutcomeLandMember(access.Name().Text(), awaited)
		case ast.KindElementAccessExpression:
			access := parent.AsElementAccessExpression()
			argument := ast.SkipParentheses(access.ArgumentExpression)
			if access.Expression != value || !ast.IsStringLiteralLike(argument) {
				return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
			}
			return correctnessRequireUsedOutcomeLandMember(argument.Text(), awaited)
		case ast.KindArrowFunction:
			return correctnessRequireUsedOutcomeLanded{
				landing: correctnessRequireUsedOutcomeLandingArrowBody,
				node:    parent,
			}
		case ast.KindVariableDeclaration:
			return correctnessRequireUsedOutcomeLandDeclaration(parent, value, awaited)
		}
		return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
	}
}

// correctnessRequireUsedOutcomeLandMember is a value read for one named member.
func correctnessRequireUsedOutcomeLandMember(member string, awaited bool) correctnessRequireUsedOutcomeLanded {
	if member == correctnessRequireUsedOutcomeProperty {
		return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingOutcomeRead}
	}
	return correctnessRequireUsedOutcomeLanded{
		landing: correctnessRequireUsedOutcomeLandingOtherField,
		awaited: awaited,
	}
}

// correctnessRequireUsedOutcomeLandDeclaration is a value that initializes a declaration: kept in a
// name, or taken apart by a pattern. An exported name is used, since another file may read it.
func correctnessRequireUsedOutcomeLandDeclaration(
	declaration *ast.Node,
	value *ast.Node,
	awaited bool,
) correctnessRequireUsedOutcomeLanded {
	variable := declaration.AsVariableDeclaration()
	if variable.Initializer != value {
		return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
	}
	name := declaration.Name()
	switch {
	case name == nil:
		return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
	case name.Kind == ast.KindObjectBindingPattern:
		return correctnessRequireUsedOutcomeLandPattern(name, awaited)
	case name.Kind != ast.KindIdentifier:
		return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
	}
	statement := declaration.Parent
	if statement != nil {
		statement = statement.Parent
	}
	if statement != nil && statement.Kind == ast.KindVariableStatement &&
		statement.ModifierFlags()&ast.ModifierFlagsExport != 0 {
		return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
	}
	return correctnessRequireUsedOutcomeLanded{
		landing: correctnessRequireUsedOutcomeLandingBinding,
		node:    name,
		awaited: awaited,
	}
}

// correctnessRequireUsedOutcomeLandPattern is a value taken apart by an object pattern: it reads the
// outcome when the pattern takes `outcome` or a rest, and only other fields when it takes neither. A
// computed key the pattern cannot name is counted as a read.
func correctnessRequireUsedOutcomeLandPattern(pattern *ast.Node, awaited bool) correctnessRequireUsedOutcomeLanded {
	for _, element := range pattern.AsBindingPattern().Elements.Nodes {
		binding := element.AsBindingElement()
		if binding.DotDotDotToken != nil {
			return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingOutcomeRead}
		}
		key := binding.PropertyName
		if key == nil {
			key = element.Name()
		}
		if key == nil {
			continue
		}
		switch {
		case key.Kind == ast.KindIdentifier || ast.IsStringLiteralLike(key):
			if key.Text() == correctnessRequireUsedOutcomeProperty {
				return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingOutcomeRead}
			}
		default:
			return correctnessRequireUsedOutcomeLanded{landing: correctnessRequireUsedOutcomeLandingUsed}
		}
	}
	return correctnessRequireUsedOutcomeLanded{
		landing: correctnessRequireUsedOutcomeLandingOtherField,
		awaited: awaited,
	}
}

// correctnessRequireUsedOutcomeBindingRead reports whether any reference to the binding a name declares
// or writes is a use. A reference is judged by where it lands, as the call was; a reference kept in a
// second binding is an assignment onward, which is a use. A binding holding a Promise not yet awaited
// is read through any of its members, as the call is.
func correctnessRequireUsedOutcomeBindingRead(ruleContext rule.Context, name *ast.Node, pending bool) bool {
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, name)
	if symbol == nil {
		return true
	}
	for _, identifier := range reference.IdentifiersNamed(ruleContext, name.Text()) {
		// The name a binding is declared by reads nothing. `{ removal }` declares a property and reads
		// the binding, so it is kept.
		if identifier == name ||
			(ast.IsDeclarationName(identifier) && identifier.Parent.Kind != ast.KindShorthandPropertyAssignment) {
			continue
		}
		if reference.ReadSymbol(ruleContext.TypeChecker, identifier) != symbol {
			continue
		}
		landed := correctnessRequireUsedOutcomeLand(identifier)
		switch landed.landing {
		case correctnessRequireUsedOutcomeLandingStatement, correctnessRequireUsedOutcomeLandingWrite:
			continue
		case correctnessRequireUsedOutcomeLandingOtherField:
			if pending && !landed.awaited {
				return true
			}
			continue
		case correctnessRequireUsedOutcomeLandingArrowBody:
			if correctnessRequireUsedOutcomeReturnsVoid(ruleContext.TypeChecker, landed.node) {
				continue
			}
		}
		return true
	}
	return false
}

// correctnessRequireUsedOutcomeIsOutcome reports whether a type is an outcome: a union of two or more
// object arms, `undefined` and `null` set aside, each with an `outcome` property typed as one string
// literal, naming at least two literals among them.
func correctnessRequireUsedOutcomeIsOutcome(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	if !type_checking.IsUnionType(subjectType) {
		return false
	}
	arms := 0
	literals := map[string]bool{}
	for _, part := range subjectType.Types() {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsUndefined|checker.TypeFlagsNull) {
			continue
		}
		if !type_checking.IsObjectType(part) && !type_checking.IsIntersectionType(part) {
			return false
		}
		property := checker.CheckerGetPropertyOfType(typeChecker, part, correctnessRequireUsedOutcomeProperty)
		if property == nil {
			return false
		}
		propertyType := checker.CheckerGetTypeOfSymbol(typeChecker, property)
		if !type_checking.IsTypeFlagSet(propertyType, checker.TypeFlagsStringLiteral) {
			return false
		}
		literal, isString := propertyType.AsLiteralType().Value().(string)
		if !isString {
			return false
		}
		literals[literal] = true
		arms++
	}
	return arms >= 2 && len(literals) >= 2
}

// correctnessRequireUsedOutcomeReturnsVoid reports whether an arrow is placed where its return is
// dropped: every call signature of its contextual type returns void, or a union holding void. An arrow
// with no contextual type, or one whose type has no call signature, returns to whoever calls it.
func correctnessRequireUsedOutcomeReturnsVoid(typeChecker *checker.Checker, arrow *ast.Node) bool {
	contextualType := checker.CheckerGetContextualType(typeChecker, arrow, checker.ContextFlagsNone)
	if contextualType == nil {
		return false
	}
	signatures := 0
	for part := range type_checking.UnionTypePartsSequence(contextualType) {
		for _, signature := range type_checking.GetCallSignatures(typeChecker, part) {
			signatures++
			returnType := checker.CheckerGetReturnTypeOfSignature(typeChecker, signature)
			holdsVoid := false
			for returnPart := range type_checking.UnionTypePartsSequence(returnType) {
				if type_checking.IsIntrinsicVoidType(returnPart) {
					holdsVoid = true
				}
			}
			if !holdsVoid {
				return false
			}
		}
	}
	return signatures > 0
}

// correctnessRequireUsedOutcomeCallName is how the message names a call: its callee as written, or the
// callee's last member when the whole would be long or spread over lines.
func correctnessRequireUsedOutcomeCallName(ruleContext rule.Context, call *ast.Node) string {
	callee := call.AsCallExpression().Expression
	text := ruleContext.NodeText(callee)
	if len(text) <= correctnessRequireUsedOutcomeCallNameLength && !strings.ContainsAny(text, "\r\n") {
		return text
	}
	if ast.IsPropertyAccessExpression(callee) {
		return callee.AsPropertyAccessExpression().Name().Text()
	}
	return "this call"
}
