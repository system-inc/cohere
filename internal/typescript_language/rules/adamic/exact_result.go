package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// The exact result's messages, beside the contract's others in `policy/messages/typescript/single-spread.json`.
var (
	inexactReturnText          = policy.MessageOf(singleSpreadName, "inexactReturn")
	hiddenKeyReturnText        = policy.MessageOf(singleSpreadName, "hiddenKeyReturn")
	unmarkedResultHereText     = policy.MessageOf(singleSpreadName, "unmarkedResultHere")
	unmarkedResultOverrideText = policy.MessageOf(singleSpreadName, "unmarkedResultOverride")
)

/*
 * # A function's result declared exact (#3b0v08n, Adamic's ruling on form 2)
 *
 * The parameter contract's mirror: a function, method or getter whose declared return type is the ExactType marker,
 * `function mergedShapeOf<Shape, Additional>(...): ExactType<Shape & Additional>`, promises every caller a value that
 * carries exactly the keys its type names, and holds its body to it.
 *
 *  - Where the marker counts: the outermost declared return type, or `ExactType<S> | undefined`, of a function
 *    declaration or a class's method or getter whose implementation has a body, an overload's signature included
 *    (exactResultHolder). Anywhere else it is misplaced and reported: a function type literal, an interface's or a
 *    type literal's method signature, an abstract method, an object literal's method, an arrow or a function
 *    expression, a generator, and `Promise<ExactType<S>>`, a generic argument.
 *  - Every `return` expression is an acquisition: a fresh literal, a spread of exact values, or another exact origin
 *    (exactHeld), whose type names no key the declared result's leaves out. `undefined` holds no key. One named form
 *    fits beside those exactKeysFit shows, Adamic's merge fit: `{ ...a, ...b }` returned where the result is
 *    declared `ExactType<Omit<A, keyof B> & B>` (exactMergeFits).
 *  - A call to it, and a read of such a getter, is an exact origin (exactResultCalled, exactResultRead) where the body
 *    that runs is its own: a function called by its name, and a method or getter through a receiver trusted to be an
 *    instance of its class (exactReceiverTrusted), while adamic/no-hidden-key-write reports every write replacing it.
 *  - Every overload, the implementation and every override agree, as an exact parameter's do
 *    (exact_parameter_reach.go). An override without the marker is reported, since a read through the base type
 *    trusts it, and so is an overload without it.
 *
 * A type parameter argument counts as (c) has it for a parameter: the function's own, named in its signature beyond
 * the marker (exactTypeParameterBound). A declaration file's marker is not read.
 */

// exactResultHolder is whether a declaration is one whose declared return type may carry the marker: a function
// declaration or a class's method or getter, not a generator, outside a declaration file, whose symbol has a
// declaration of that kind with a body.
func exactResultHolder(declaration *ast.Node) bool {
	if declaration == nil {
		return false
	}
	switch declaration.Kind {
	case ast.KindFunctionDeclaration:
	case ast.KindMethodDeclaration, ast.KindGetAccessor:
		// An object literal's member can be replaced, so nothing ties every call to its body. An abstract method has
		// no body anywhere, which the check below refuses.
		if declaration.Parent == nil || !ast.IsClassLike(declaration.Parent) {
			return false
		}
	default:
		return false
	}
	file := ast.GetSourceFileOfNode(declaration)
	if file == nil || file.IsDeclarationFile || ast.GetFunctionFlags(declaration)&ast.FunctionFlagsGenerator != 0 {
		return false
	}
	if declaration.Body() != nil {
		return true
	}
	symbol := declaration.Symbol()
	if symbol == nil {
		return false
	}
	for _, other := range symbol.Declarations() {
		if other.Kind == declaration.Kind && other.Body() != nil {
			return true
		}
	}
	return false
}

// exactResultMarked is whether a declaration declares its result exact: it may hold the marker (exactResultHolder),
// its declared return type is the marker, and the marker's type parameter, if it names one, is one (c) admits.
func exactResultMarked(typeChecker *checker.Checker, declaration *ast.Node) bool {
	if !exactResultHolder(declaration) || declaration.Type() == nil {
		return false
	}
	reference, typeParameter := exactMarkerOf(typeChecker, declaration)
	return reference != nil &&
		(typeParameter == nil || exactTypeParameterBound(typeChecker, typeParameter, reference, declaration))
}

// exactResultCalled is whether a call's result is exact: the declaration its resolved signature comes from declares
// its result exact, and the body that runs is that declaration's. A function's is when the call names it, by its own
// name or through a namespace import, never through a binding typed like it. A method's is when the receiver is one
// the contract trusts to be an instance of its class (exactReceiverTrusted).
func exactResultCalled(typeChecker *checker.Checker, nominalClasses func() bool, call *ast.Node) bool {
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil || !exactResultMarked(typeChecker, signature.Declaration()) {
		return false
	}
	declaration := signature.Declaration()
	callee := ast.SkipParentheses(call.Expression())
	if declaration.Kind == ast.KindFunctionDeclaration {
		name := callee
		if callee.Kind == ast.KindPropertyAccessExpression &&
			isNamespaceImport(typeChecker, callee.AsPropertyAccessExpression().Expression) {
			name = callee.AsPropertyAccessExpression().Name()
		}
		symbol := typeChecker.GetSymbolAtLocation(name)
		return name.Kind == ast.KindIdentifier && symbol != nil && declaration.Symbol() != nil &&
			checker.SkipAlias(symbol, typeChecker) == declaration.Symbol()
	}
	if callee.Kind != ast.KindPropertyAccessExpression && callee.Kind != ast.KindElementAccessExpression {
		return false
	}
	return exactReceiverTrusted(typeChecker, nominalClasses, callee.Expression(), declaration)
}

// exactResultRead is whether a read of property through base is a getter that declares its result exact, read
// through a receiver the contract trusts (exactReceiverTrusted).
func exactResultRead(typeChecker *checker.Checker, nominalClasses func() bool, base *ast.Node,
	property *ast.Symbol) bool {
	if property == nil || property.Flags()&ast.SymbolFlagsGetAccessor == 0 {
		return false
	}
	for _, declaration := range property.Declarations() {
		if declaration.Kind == ast.KindGetAccessor && exactResultMarked(typeChecker, declaration) &&
			exactReceiverTrusted(typeChecker, nominalClasses, base, declaration) {
			return true
		}
	}
	return false
}

/*
 * exactReceiverTrusted is whether a call of member, a method or getter declaring its result exact, through receiver
 * runs member's body or an override's, which the contract holds to the marker (Adamic's ruling on form 2's receiver,
 * #3b0v08n). A class type is structural to tsc, so an object literal holding any function can stand where it is
 * wanted, and the trust is in the receiver being an instance of the class:
 *
 *  - `this` inside one of the class's instance members, `super`, and a fresh `new`, always;
 *  - a receiver typed as a class tsc itself holds nominal: one with a `private`, `protected` or `#private` member,
 *    inherited ones included (exactClassNominal), and any class where adamic/nominal-class is on for every file
 *    (nominalClasses, asked only for a class without that tell), which makes every class nominal;
 *  - never an interface, a union or any other type: an interface carries no body.
 *
 * A static member is never trusted: it is replaced through the class itself, a write the reports below don't read. The
 * trust holds only while nothing replaces the member, and adamic/no-hidden-key-write reports every write of its name
 * through a type holding it (exactResultNames).
 */
func exactReceiverTrusted(typeChecker *checker.Checker, nominalClasses func() bool, receiver *ast.Node,
	member *ast.Node) bool {
	if receiver == nil || ast.HasStaticModifier(member) {
		return false
	}
	node := ast.SkipParentheses(receiver)
	switch node.Kind {
	case ast.KindSuperKeyword, ast.KindNewExpression:
		return true
	case ast.KindThisKeyword:
		container := ast.GetThisContainer(node, false, false)
		return container != nil && container.Parent != nil && ast.IsClassLike(container.Parent) &&
			!ast.HasStaticModifier(container) && container.Kind != ast.KindClassStaticBlockDeclaration
	}
	receiverType := typeChecker.GetTypeAtLocation(node)
	if receiverType == nil || receiverType.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	symbol := receiverType.Symbol()
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsClass == 0 {
		return false
	}
	// tsc's own tell first, so the guard is asked only for a class without it.
	return exactClassNominal(typeChecker, receiverType) || (nominalClasses != nil && nominalClasses())
}

// exactClassNominal is whether tsc holds a class type nominal: it has a `private`, `protected` or `#private` member,
// its own or inherited, so no object literal or unrelated class is assignable to it.
func exactClassNominal(typeChecker *checker.Checker, classType *checker.Type) bool {
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, classType) {
		for _, declaration := range property.Declarations() {
			if ast.HasSyntacticModifier(declaration, ast.ModifierFlagsPrivate|ast.ModifierFlagsProtected) {
				return true
			}
			if name := declaration.Name(); name != nil && name.Kind == ast.KindPrivateIdentifier {
				return true
			}
		}
	}
	return false
}

// exactResultNames are the names of the instance methods and getters declaring their result exact that a value of
// subjectType holds, its own and inherited: a type parameter's constraint's, an object's or an intersection's, and
// every member's of a union. A write of one of them replaces a body the contract trusts (exactReceiverTrusted).
func exactResultNames(typeChecker *checker.Checker, subjectType *checker.Type) []string {
	if subjectType == nil {
		return nil
	}
	if subjectType.Flags()&checker.TypeFlagsUnion != 0 {
		var names []string
		for _, member := range subjectType.Types() {
			for _, name := range exactResultNames(typeChecker, member) {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		return names
	}
	subject := subjectType
	if subject.Flags()&checker.TypeFlagsTypeParameter != 0 {
		subject = checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType)
		if subject == nil || subject == subjectType || subject.Flags()&checker.TypeFlagsTypeParameter != 0 {
			return nil
		}
	}
	if subject.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return nil
	}
	var names []string
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker,
		checker.CheckerGetApparentType(typeChecker, subject)) {
		if property.Flags()&(ast.SymbolFlagsMethod|ast.SymbolFlagsGetAccessor) == 0 {
			continue
		}
		if slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
			return !ast.HasStaticModifier(declaration) && exactResultMarked(typeChecker, declaration)
		}) {
			names = append(names, property.Name())
		}
	}
	return names
}

// exactResultJudge reports, for a declaration that may declare its result exact, each return its marker holds to
// the contract that isn't exact or names a key the result's type leaves out, and each declaration of its chain that
// disagrees: an overload without the marker where another has it, and an override without it of a member with it.
func exactResultJudge(typeChecker *checker.Checker, program rule.Program, nominalClasses func() bool,
	report func(*ast.Node, policy.MessageHandle, map[string]string)) func(node *ast.Node) {
	return func(declaration *ast.Node) {
		if !exactResultHolder(declaration) {
			return
		}
		name := declaration.Name()
		if name == nil {
			name = declaration
		}
		marked := exactResultMarked(typeChecker, declaration)
		if marked && declaration.Body() != nil {
			resultType := checker.CheckerGetTypeFromTypeNode(typeChecker, declaration.Type())
			values := map[string]string{"callee": exactName(declaration)}
			ast.ForEachReturnStatement(declaration.Body(), func(statement *ast.Node) bool {
				value := statement.Expression()
				if value == nil || exactUndefined(typeChecker, value) {
					return false
				}
				if !exactHeld(typeChecker, nominalClasses, value) {
					report(value, inexactReturnText, values)
					return false
				}
				valueType := typeChecker.GetTypeAtLocation(value)
				if !exactKeysFit(typeChecker, valueType, resultType) &&
					!exactMergeFits(typeChecker, program, value, declaration) {
					report(value, hiddenKeyReturnText, map[string]string{"callee": values["callee"],
						"source": typeChecker.TypeToString(valueType), "target": typeChecker.TypeToString(resultType)})
				}
				return false
			})
		}
		if marked {
			return
		}
		if symbol := declaration.Symbol(); symbol != nil {
			for _, other := range symbol.Declarations() {
				if other != declaration && other.Kind == declaration.Kind && exactResultMarked(typeChecker, other) {
					report(name, unmarkedResultHereText, map[string]string{"other": exactName(other)})
					return
				}
			}
		}
		if declaration.Kind == ast.KindFunctionDeclaration {
			return
		}
		for _, base := range type_checking.OverriddenMembers(typeChecker, declaration, everyDeclaration) {
			if exactResultMarked(typeChecker, base) {
				report(name, unmarkedResultOverrideText, map[string]string{"other": exactName(base)})
				return
			}
		}
	}
}

/*
 * exactMergeFits is Adamic's merge fit for an exact return: `{ ...a, ...b }`, two spreads and nothing else, fits a
 * result declared `ExactType<Omit<A, keyof B> & B>`, written in that order with lib's Omit, where A is identical to
 * a's type and B to b's by the checker's identity relation. The spread holds keys(A) ∪ keys(B), exactly the keys that
 * type names, though exactKeysFit can't show it while A or B is a type parameter. The return's exactness, a's and b's
 * with it, is exactHeld's to show first. It is one named form beside the plain `A & B`, and nothing more general: any
 * other shape is judged as every return is.
 */
func exactMergeFits(typeChecker *checker.Checker, program rule.Program, value *ast.Node, declaration *ast.Node) bool {
	literal := ast.SkipParentheses(value)
	if literal.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	spreads := literal.AsObjectLiteralExpression().Properties.Nodes
	if len(spreads) != 2 || spreads[0].Kind != ast.KindSpreadAssignment || spreads[1].Kind != ast.KindSpreadAssignment {
		return false
	}
	reference := exactMarkerReference(declaration.Type())
	if reference == nil {
		return false
	}
	intersection := skipParenthesizedTypes(reference.TypeArguments()[0])
	if intersection == nil || intersection.Kind != ast.KindIntersectionType ||
		len(intersection.AsIntersectionTypeNode().Types.Nodes) != 2 {
		return false
	}
	omitted := skipParenthesizedTypes(intersection.AsIntersectionTypeNode().Types.Nodes[0])
	if omitted == nil || omitted.Kind != ast.KindTypeReference || len(omitted.TypeArguments()) != 2 ||
		!exactLibraryOmit(typeChecker, program, omitted) {
		return false
	}
	keys := skipParenthesizedTypes(omitted.TypeArguments()[1])
	if keys == nil || keys.Kind != ast.KindTypeOperator || keys.AsTypeOperatorNode().Operator != ast.KindKeyOfKeyword {
		return false
	}
	first := typeChecker.GetTypeAtLocation(spreads[0].Expression())
	second := typeChecker.GetTypeAtLocation(spreads[1].Expression())
	return exactWrittenAs(typeChecker, omitted.TypeArguments()[0], first) &&
		exactWrittenAs(typeChecker, keys.AsTypeOperatorNode().Type, second) &&
		exactWrittenAs(typeChecker, intersection.AsIntersectionTypeNode().Types.Nodes[1], second)
}

// exactLibraryOmit is whether a type reference names lib's Omit, every declaration of its symbol the default
// library's, so a project's own alias of the name, whose body may name other keys, is none.
func exactLibraryOmit(typeChecker *checker.Checker, program rule.Program, reference *ast.Node) bool {
	name := reference.AsTypeReferenceNode().TypeName
	if program == nil || name.Kind != ast.KindIdentifier || name.Text() != "Omit" {
		return false
	}
	symbol := typeChecker.GetSymbolAtLocation(name)
	return symbol != nil && len(symbol.Declarations()) != 0 && rule.IsDeclaredOnlyInDefaultLibraries(program, symbol)
}

// exactWrittenAs is whether a type node, as written, is the identical type to want.
func exactWrittenAs(typeChecker *checker.Checker, typeNode *ast.Node, want *checker.Type) bool {
	written := checker.CheckerGetTypeFromTypeNode(typeChecker, typeNode)
	return written != nil && want != nil &&
		(written == want || checker.CheckerIsTypeIdenticalTo(typeChecker, written, want))
}
