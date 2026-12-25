package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// voidPlaces answers where a function that gives back a promise is put in a place whose type gives nothing back, the
// judgment behind `checksVoidReturn` of no-misused-promises. It reports nothing itself, so another rule can ask what
// that one says of a place and leave the place to it.
//
// There is a question for each kind of place `checksVoidReturn` has a switch for, and none of them reads the switches.
// Each answers with the type the place has, and nil where no-misused-promises has nothing to say.
type voidPlaces struct {
	typeChecker *checker.Checker
}

// isJudged is whether no-misused-promises, looking at the kinds of place in checked, finds a promise in value, a
// function where it is given or the method that is one. It then reports value, or leaves it alone because nothing is
// lost there (unwaitedFunctions), and either way the place is that rule's and no other's to speak of.
//
// value stands right in its place, so a function in brackets, or one of two to choose from, is asked about as the
// whole expression. In JSX only an attribute's value is asked about, since a child is something to show and no place
// for a function.
func (places voidPlaces) isJudged(value *ast.Node, checked checkedVoidPlaces) bool {
	place := value.Parent
	switch place.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return checked.arguments && places.ofArguments(place)[slices.Index(place.Arguments(), value)] != nil
	case ast.KindJsxExpression:
		return checked.attributes && places.ofAttribute(place.Parent.AsJsxAttribute()) != nil
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		return checked.properties && places.ofProperty(place) != nil
	case ast.KindObjectLiteralExpression:
		return checked.properties && places.ofProperty(value) != nil
	case ast.KindClassDeclaration, ast.KindClassExpression:
		return checked.inheritedMethods && len(places.ofInheritedMember(value, places.heritageTypesOf(place))) > 0
	case ast.KindPropertyDeclaration:
		return checked.inheritedMethods &&
			len(places.ofInheritedMember(place, places.heritageTypesOf(place.Parent))) > 0
	case ast.KindReturnStatement:
		return checked.returns && places.ofReturn(place.AsReturnStatement()) != nil
	case ast.KindVariableDeclaration:
		return checked.variables && places.ofVariable(place.AsVariableDeclaration()) != nil
	case ast.KindBinaryExpression:
		return checked.variables && places.ofAssignment(place.AsBinaryExpression()) != nil
	}
	return false
}

func (places voidPlaces) anySignatureIsThenableType(node *ast.Node, subjectType *checker.Type) bool {
	return type_checking.Some(type_checking.GetCallSignatures(
		places.typeChecker,
		subjectType,
	), func(signature *checker.Signature) bool {
		return type_checking.IsThenableType(
			places.typeChecker,
			node,
			checker.CheckerGetReturnTypeOfSignature(places.typeChecker, signature),
		)
	})
}

// returnsThenable is whether node is a function that gives back a promise, in any part of its type.
func (places voidPlaces) returnsThenable(node *ast.Node) bool {
	subjectType := checker.CheckerGetApparentType(
		places.typeChecker,
		places.typeChecker.GetTypeAtLocation(node),
	)
	return places.isThenableReturningFunctionType(node, subjectType)
}

func (places voidPlaces) isThenableReturningFunctionType(node *ast.Node, subjectType *checker.Type) bool {
	return type_checking.Some(type_checking.UnionTypeParts(subjectType), func(part *checker.Type) bool {
		return places.anySignatureIsThenableType(node, part)
	})
}

func (places voidPlaces) isVoidReturningFunctionType(node *ast.Node, subjectType *checker.Type) bool {
	hadVoidReturn := false
	for part := range type_checking.UnionTypePartsSequence(subjectType) {
		for _, signature := range type_checking.GetCallSignatures(places.typeChecker, part) {
			returnType := checker.CheckerGetReturnTypeOfSignature(places.typeChecker, signature)
			// If a certain positional argument accepts both thenable and void returns,
			// a promise-returning function is valid
			if type_checking.IsThenableType(places.typeChecker, node, returnType) {
				return false
			}

			hadVoidReturn = hadVoidReturn || type_checking.IsTypeFlagSet(returnType, checker.TypeFlagsVoid)
		}
	}
	return hadVoidReturn
}

// ofArguments is each argument of a call or a `new` that gives back a promise where its parameter wants nothing back,
// by its position.
//
// Upstream resolves the positions first, which walks every parameter of every signature and asks each its contextual
// type, for every call in the file, including calls with no arguments at all. Asking each argument first is the same
// conjunction in the other order: almost no argument returns a thenable, so almost no call resolves its positions
// (#hekjpw3).
func (places voidPlaces) ofArguments(call *ast.Expression) map[int]*checker.Type {
	thenableArguments := []int{}
	for index, argument := range call.Arguments() {
		if places.returnsThenable(argument) {
			thenableArguments = append(thenableArguments, index)
		}
	}
	if len(thenableArguments) == 0 {
		return nil
	}

	positions := places.voidFunctionArguments(call)
	misused := map[int]*checker.Type{}
	for _, index := range thenableArguments {
		if slices.Contains(positions.voids, index) {
			misused[index] = positions.voidTypes[index]
		}
	}
	return misused
}

// argumentPositions is which of a call's arguments its signatures take a function for: one that gives back a promise,
// and one that gives back nothing. A position is listed once for each type that says so.
type argumentPositions struct {
	thenables []int
	voids     []int

	// voidTypes is the first type that listed each position of voids, the parameter's own before what the call makes
	// of it.
	voidTypes map[int]*checker.Type
}

// checkThenableOrVoidArgument lists index among positions by the parameter's own type, then by what the call makes of
// it.
//
// Mutates: positions lists index once for each of the two types that takes such a function
func (places voidPlaces) checkThenableOrVoidArgument(
	node *ast.Expression,
	subjectType *checker.Type,
	index int,
	positions *argumentPositions,
) {
	if places.isThenableReturningFunctionType(node.Expression(), subjectType) {
		positions.thenables = append(positions.thenables, index)
	} else if places.isVoidReturningFunctionType(node.Expression(), subjectType) &&
		// If a certain argument accepts both thenable and void returns,
		// a promise-returning function is valid
		!slices.Contains(positions.thenables, index) {

		positions.voids = append(positions.voids, index)
		if positions.voidTypes[index] == nil {
			positions.voidTypes[index] = subjectType
		}
	}
	contextualType := checker.CheckerGetContextualTypeForArgumentAtIndex(places.typeChecker, node, index)

	if contextualType != subjectType {
		places.checkThenableOrVoidArgument(node, contextualType, index, positions)
	}
}

// voidFunctionArguments gets the positions of arguments which are void functions (and not also
// thenable functions). These are the candidates for the void-return check at
// the current call site.
// If the function parameters end with a 'rest' parameter, then we consider
// the array type parameter (e.g. '...args:Array<SomeType>') when determining
// if trailing arguments are candidates.
func (places voidPlaces) voidFunctionArguments(node *ast.Expression) argumentPositions {
	positions := argumentPositions{voidTypes: map[int]*checker.Type{}}
	subjectType := places.typeChecker.GetTypeAtLocation(node.Expression())

	// We can't use checker.getResolvedSignature because it prefers an early '() => void' over a later '() =>
	// Promise<void>' See https://github.com/microsoft/TypeScript/issues/48077

	for subType := range type_checking.UnionTypePartsSequence(subjectType) {
		// Standard function calls and `new` have two different types of signatures
		var signatures []*checker.Signature
		if ast.IsCallExpression(node) {
			signatures = type_checking.GetCallSignatures(places.typeChecker, subType)
		} else {
			signatures = type_checking.GetConstructSignatures(places.typeChecker, subType)
		}
		for _, signature := range signatures {
			for index, parameter := range checker.ParametersOfSignature(signature) {
				declaration := parameter.ValueDeclaration()
				subjectType := places.typeChecker.GetTypeOfSymbolAtLocation(parameter, node.Expression())

				// If this is a array 'rest' parameter, check all of the argument indices
				// from the current argument to the end.
				if declaration != nil && type_checking.IsRestParameterDeclaration(declaration) {
					if checker.CheckerIsArrayType(places.typeChecker, subjectType) {
						// Unwrap 'Array<MaybeVoidFunction>' to 'MaybeVoidFunction',
						// so that we'll handle it in the same way as a non-rest
						// 'param: MaybeVoidFunction'
						subjectType = checker.CheckerGetTypeArguments(places.typeChecker, subjectType)[0]
						for argumentIndex := index; argumentIndex < len(node.Arguments()); argumentIndex++ {
							places.checkThenableOrVoidArgument(node, subjectType, argumentIndex, &positions)
						}
					} else if checker.IsTupleType(subjectType) {
						// Check each type in the tuple - for example, [boolean, () => void] would
						// add the index of the second tuple parameter to 'voids'
						typeArguments := checker.CheckerGetTypeArguments(places.typeChecker, subjectType)
						for argumentIndex := index; argumentIndex < len(node.Arguments()) &&
							argumentIndex-index < len(typeArguments); argumentIndex++ {
							places.checkThenableOrVoidArgument(
								node,
								typeArguments[argumentIndex-index],
								argumentIndex,
								&positions,
							)
						}
					}
				} else {
					places.checkThenableOrVoidArgument(node, subjectType, index, &positions)
				}
			}
		}
	}

	for _, index := range positions.thenables {
		at := slices.Index(positions.voids, index)
		if at >= 0 {
			positions.voids = slices.Delete(positions.voids, at, at+1)
		}
	}

	return positions
}

// ofAttribute is the type of a JSX attribute that wants nothing back and is given a function that gives back a promise.
//
// Upstream asks for the contextual type first and the expression's type last. The three questions are a conjunction
// with no side effects, so the cheap one goes first: the attribute's contextual type resolves the element's props for
// every attribute, and was 1.2s of no-misused-promises' 2.5s of CPU on a large project, while the expression's own type
// was 0.2s and is a function returning a thenable for almost no attribute (#hekjpw3).
func (places voidPlaces) ofAttribute(attribute *ast.JsxAttribute) *checker.Type {
	if attribute.Initializer == nil || attribute.Initializer.Kind != ast.KindJsxExpression {
		return nil
	}
	// `onClose={}` parses with nothing in the braces, and only the checker rejects it.
	value := attribute.Initializer.AsJsxExpression().Expression
	if value == nil || !places.returnsThenable(value) {
		return nil
	}
	return places.wantedOf(attribute.Initializer, checker.CheckerGetContextualType(
		places.typeChecker,
		attribute.Initializer,
		checker.ContextFlagsNone,
	))
}

// wantedOf is wanted where it is the type of a function that gives nothing back, and nil where it isn't.
func (places voidPlaces) wantedOf(node *ast.Node, wanted *checker.Type) *checker.Type {
	if wanted == nil || !places.isVoidReturningFunctionType(node, wanted) {
		return nil
	}
	return wanted
}

// inheritedMember is a type a class or an interface extends or implements, and the type it gives a member of the same
// name.
type inheritedMember struct {
	heritageType *checker.Type
	wanted       *checker.Type
}

// heritageTypesOf is the types a class or an interface extends or implements.
func (places voidPlaces) heritageTypesOf(classLikeOrInterface *ast.Node) []*checker.Type {
	heritageClauses := type_checking.GetHeritageClauses(classLikeOrInterface)
	if heritageClauses == nil {
		return nil
	}
	return type_checking.Flatten(
		type_checking.Map(heritageClauses.Nodes, func(heritageClause *ast.Node) []*checker.Type {
			return type_checking.Map(heritageClause.AsHeritageClause().Types.Nodes, func(
				node *ast.Node,
			) *checker.Type {
				return places.typeChecker.GetTypeAtLocation(node)
			})
		}),
	)
}

// ofInheritedMember is each of heritageTypes whose member of the same name wants nothing back, where nodeMember, a
// member of a class or an interface, gives back a promise.
func (places voidPlaces) ofInheritedMember(nodeMember *ast.Node, heritageTypes []*checker.Type) []inheritedMember {
	if nodeMember.Name() == nil {
		// Call/construct/index signatures don't have names. TS allows call signatures to mismatch,
		// and construct signatures can't be async.
		// An index signature is not checked against its compatible index signatures in
		// `heritageTypes`, because that needs `checker.isTypeAssignableTo`, which
		// `@typescript-eslint` notes it cannot use before its v8.
		return nil
	}
	if !(ast.IsIdentifier(nodeMember.Name()) ||
		ast.IsPrivateIdentifier(nodeMember.Name()) ||
		ast.IsStringLiteral(nodeMember.Name()) ||
		ast.IsNumericLiteral(nodeMember.Name()) ||
		ast.IsBigIntLiteral(nodeMember.Name())) {
		return nil
	}
	if ast.IsStatic(nodeMember) || !places.returnsThenable(nodeMember) {
		return nil
	}
	var misused []inheritedMember
	for _, heritageType := range heritageTypes {
		heritageMember := places.memberIfExists(heritageType, nodeMember.Name().Text())
		if heritageMember == nil {
			continue
		}
		memberType := places.typeChecker.GetTypeOfSymbolAtLocation(heritageMember, nodeMember)
		if wanted := places.wantedOf(nodeMember, memberType); wanted != nil {
			misused = append(misused, inheritedMember{heritageType: heritageType, wanted: wanted})
		}
	}
	return misused
}

func (places voidPlaces) memberIfExists(subjectType *checker.Type, memberName string) *ast.Symbol {
	// Upstream escapes the name first, with `ts.escapeLeadingUnderscores`. This port does not, a gap
	// carried from the Go port it came from (see NoMisusedPromises).
	symbol := checker.SymbolOfType(subjectType)
	if symbol != nil {
		symbol = symbol.Members().Get(memberName)
	}
	if symbol != nil {
		return symbol
	}

	return checker.CheckerGetPropertyOfType(places.typeChecker, subjectType, memberName)
}

// ofProperty is the type of an object literal's property that wants nothing back and is given a function that gives
// back a promise: `{ close: save }`, `{ close }` or `{ async close() {} }`.
func (places voidPlaces) ofProperty(property *ast.Node) *checker.Type {
	switch {
	case ast.IsPropertyAssignment(property):
		return places.ofValue(property.AsPropertyAssignment().Initializer)
	case ast.IsShorthandPropertyAssignment(property):
		return places.ofValue(property.Name())
	case ast.IsMethodDeclaration(property):
		return places.ofObjectMethod(property)
	}
	return nil
}

// ofValue is the type wanted where value stands, where it wants nothing back and value gives back a promise.
func (places voidPlaces) ofValue(value *ast.Node) *checker.Type {
	wanted := places.wantedOf(value, checker.CheckerGetContextualType(
		places.typeChecker,
		value,
		checker.ContextFlagsNone,
	))
	if wanted == nil || !places.returnsThenable(value) {
		return nil
	}
	return wanted
}

func (places voidPlaces) ofObjectMethod(method *ast.Node) *checker.Type {
	if ast.IsComputedPropertyName(method.Name()) {
		return nil
	}
	object := method.Parent

	// A class's method is a method declaration too, and ofInheritedMember judges those.
	if !ast.IsObjectLiteralExpression(object) {
		return nil
	}

	if !places.returnsThenable(method) {
		return nil
	}
	objectType := checker.CheckerGetContextualType(
		places.typeChecker,
		object,
		checker.ContextFlagsNone,
	)
	if objectType == nil {
		return nil
	}
	propertySymbol := checker.CheckerGetPropertyOfType(
		places.typeChecker,
		objectType,
		method.Name().Text(),
	)
	if propertySymbol == nil {
		return nil
	}

	return places.wantedOf(method.Name(), places.typeChecker.GetTypeOfSymbolAtLocation(
		propertySymbol,
		method.Name(),
	))
}

// ofReturn is the type of what a function gives back, where that is itself a function that gives nothing back and
// statement returns one that gives back a promise.
func (places voidPlaces) ofReturn(statement *ast.ReturnStatement) *checker.Type {
	if statement.Expression == nil {
		return nil
	}

	// syntactically ignore some known-good cases to avoid touching type info
	functionNode := (func() *ast.Node {
		current := statement.Parent
		for current != nil && !ast.IsFunctionLike(current) {
			current = current.Parent
		}
		return current
	})()
	// A `return` outside any function parses, and only the checker rejects it. Upstream throws
	// on the missing parent; passing over it keeps one file the compiler refuses from stopping
	// the whole run.
	if functionNode == nil {
		return nil
	}

	if functionNode.Type() != nil && !isPossiblyFunctionType(functionNode.Type()) {
		return nil
	}

	return places.ofValue(statement.Expression)
}

// ofAssignment is the type of what is assigned to, where it wants nothing back and is given a function that gives back
// a promise.
func (places voidPlaces) ofAssignment(assignment *ast.BinaryExpression) *checker.Type {
	wanted := places.wantedOf(assignment.Left, places.typeChecker.GetTypeAtLocation(assignment.Left))
	if wanted == nil || !places.returnsThenable(assignment.Right) {
		return nil
	}
	return wanted
}

// ofVariable is the type a variable is declared with, where it wants nothing back and the variable starts as a function
// that gives back a promise.
func (places voidPlaces) ofVariable(declaration *ast.VariableDeclaration) *checker.Type {
	if declaration.Initializer == nil ||
		declaration.Type == nil {
		return nil
	}

	// syntactically ignore some known-good cases to avoid touching type info
	if !isPossiblyFunctionType(declaration.Type) {
		return nil
	}

	wanted := places.wantedOf(declaration.Initializer, places.typeChecker.GetTypeAtLocation(declaration.Name()))
	if wanted == nil || !places.returnsThenable(declaration.Initializer) {
		return nil
	}
	return wanted
}

// isPossiblyFunctionType is a syntactic check to see if an annotated type is maybe a function type.
// This is a perf optimization to help avoid requesting types where possible
func isPossiblyFunctionType(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindConditionalType,
		ast.KindConstructorType,
		ast.KindFunctionType,
		ast.KindImportType,
		ast.KindIndexedAccessType,
		ast.KindInferType,
		ast.KindIntersectionType,
		ast.KindQualifiedName,
		ast.KindThisType,
		ast.KindTypeOperator,
		ast.KindTypeQuery,
		ast.KindTypeReference,
		ast.KindUnionType:
		return true

	case ast.KindTypeLiteral:
		return type_checking.Some(node.AsTypeLiteralNode().Members.Nodes, func(member *ast.Node) bool {
			return member.Kind == ast.KindCallSignature || member.Kind == ast.KindConstructSignature
		})

	case ast.KindAbstractKeyword,
		ast.KindAnyKeyword,
		ast.KindArrayType,
		ast.KindAsyncKeyword,
		ast.KindBigIntKeyword,
		ast.KindBooleanKeyword,
		ast.KindDeclareKeyword,
		ast.KindExportKeyword,
		ast.KindIntrinsicKeyword,
		ast.KindLiteralType,
		ast.KindMappedType,
		ast.KindNamedTupleMember,
		ast.KindNeverKeyword,
		ast.KindNullKeyword,
		ast.KindNumberKeyword,
		ast.KindObjectKeyword,
		ast.KindOptionalType,
		ast.KindPrivateKeyword,
		ast.KindProtectedKeyword,
		ast.KindPublicKeyword,
		ast.KindReadonlyKeyword,
		ast.KindRestType,
		ast.KindStaticKeyword,
		ast.KindStringKeyword,
		ast.KindSymbolKeyword,
		ast.KindTemplateLiteralType,
		ast.KindTupleType,
		ast.KindTypePredicate,
		ast.KindUndefinedKeyword,
		ast.KindUnknownKeyword,
		ast.KindVoidKeyword:
		return false
	}
	return false
}
