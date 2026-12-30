package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// declaredPlaceReader works places out for one file.
type declaredPlaceReader struct {
	typeChecker *checker.Checker
	// wanted is what each argument of a generic call is declared as, with no call for one of any other call.
	wanted map[*ast.Node]declaredPlace
	// calls is each call an argument was asked of, read once however many it is handed.
	calls map[*ast.Node]declaredCall
}

// declaredCall is a generic call as what stands in it, and is no literal, fixes it.
type declaredCall struct {
	// signature is what its callee declares, nil for a call with nothing to infer.
	signature *checker.Signature
	// outermost is the outermost generic call its result flows into, or itself.
	outermost *ast.Node
	// readings each fix the type parameters.
	readings []*checker.TypeMapper
	// bounds each hold them to their constraints.
	bounds []*checker.TypeMapper
}

// placeOf is the place an expression stands in. The ordinary question comes first, since it resolves the calls around
// whole, and a function in one takes its parameters' types only once.
func (reader declaredPlaceReader) placeOf(node *ast.Node, flags checker.ContextFlags) declaredPlace {
	ordinary := reader.typeChecker.GetContextualType(node, flags)
	argument := argumentAround(node)
	if argument != nil {
		wanted, isKnown := reader.wanted[argument]
		if !isKnown {
			wanted = reader.wantedOf(argument)
			reader.wanted[argument] = wanted
		}
		if wanted.call != nil {
			stands := func(types []*checker.Type) []*checker.Type {
				var standing []*checker.Type
				for _, each := range types {
					reader.under(argument, each, func() {
						standing = withType(standing, reader.typeChecker.GetContextualType(node, flags))
					})
				}
				return standing
			}
			return declaredPlace{call: wanted.call, types: stands(wanted.types), bounds: stands(wanted.bounds)}
		}
	}
	return declaredPlace{types: withType(nil, ordinary)}
}

// under asks with an argument's contextual type held to wanted, as the checker holds it while it infers, so the climb
// from a literal to its argument stays the checker's own.
func (reader declaredPlaceReader) under(argument *ast.Node, wanted *checker.Type, ask func()) {
	checker.CheckerPushContextualType(reader.typeChecker, argument, wanted, false)
	defer checker.CheckerPopContextualType(reader.typeChecker)
	ask()
}

// wantedOf is what an argument of a generic call is declared as: the parameter's written type, by each reading of the
// call. Where the argument's parameter can't be told, the type is the unresolved one, which every rule leaves alone.
func (reader declaredPlaceReader) wantedOf(argument *ast.Node) declaredPlace {
	node := callHandedTo(argument)
	call, isRead := reader.calls[node]
	if !isRead {
		call = reader.readCall(node)
		reader.calls[node] = call
	}
	if call.signature == nil {
		return declaredPlace{}
	}
	place := declaredPlace{call: call.outermost}
	written := reader.parameterOf(call.signature, argument)
	if written == nil {
		place.types = withType(nil, reader.typeChecker.GetErrorType())
		return place
	}
	for _, reading := range call.readings {
		place.types = withType(place.types, checker.CheckerInstantiateType(reader.typeChecker, written, reading))
	}
	for _, bound := range call.bounds {
		place.bounds = withType(place.bounds, checker.CheckerInstantiateType(reader.typeChecker, written, bound))
	}
	return place
}

// readCall reads a call two ways: its type parameters fixed by everything that says something of them together, as the
// checker does, and by what each says alone, side by side, since a type two of them agree on can drop a key that one
// declares. A constraint is written down too, so it holds whatever fixes the parameter.
func (reader declaredPlaceReader) readCall(node *ast.Node) declaredCall {
	call := declaredCall{signature: reader.inferredSignatureOf(node), outermost: node}
	if call.signature == nil {
		return call
	}
	parts := reader.partsOf(call.signature, node)
	around := reader.placeOf(node, checker.ContextFlagsSkipBindingPatterns)
	if around.call != nil {
		call.outermost = around.call
	}
	result := func(wanted *checker.Type) declaredPart {
		return declaredPart{
			source:   reader.objectsOf(wanted),
			target:   checker.CheckerGetReturnTypeOfSignature(reader.typeChecker, call.signature),
			priority: checker.InferencePriorityReturnType,
		}
	}
	for _, each := range around.types {
		parts = append(parts, result(each))
	}
	together := reader.inferredFrom(call.signature, parts)
	bounded := reader.unfixedWhereBounded(call.signature, together)
	call.readings = []*checker.TypeMapper{
		reader.fixedBy(call.signature, together, together),
		reader.fixedBy(call.signature, reader.inferredAlone(call.signature, parts, bounded), together),
	}
	call.bounds = append(call.bounds, reader.fixedBy(call.signature, bounded, together))
	for _, each := range around.bounds {
		inferred := reader.inferredFrom(call.signature, []declaredPart{result(each)})
		call.bounds = append(call.bounds, reader.fixedBy(call.signature, inferred, together))
	}
	return call
}

// inferredSignatureOf is the signature a call resolves to, as its callee declares it, where the call leaves its type
// parameters to be inferred. Nil for any other call.
func (reader declaredPlaceReader) inferredSignatureOf(call *ast.Node) *checker.Signature {
	var callee *ast.Node
	kinds := []checker.SignatureKind{checker.SignatureKindCall}
	switch {
	case ast.IsJsxOpeningLikeElement(call):
		callee, kinds = call.TagName(), append(kinds, checker.SignatureKindConstruct)
	case call.Kind == ast.KindNewExpression:
		callee, kinds[0] = call.Expression(), checker.SignatureKindConstruct
	case call.Kind == ast.KindTaggedTemplateExpression:
		callee = call.AsTaggedTemplateExpression().Tag
	default:
		callee = call.Expression()
	}
	if len(call.TypeArguments()) != 0 {
		return nil
	}
	resolved := checker.CheckerGetResolvedSignature(reader.typeChecker, call, nil, checker.CheckModeNormal)
	if resolved == nil || resolved.Declaration() == nil {
		return nil
	}
	calleeType := reader.typeChecker.GetNonNullableType(reader.typeChecker.GetTypeAtLocation(callee))
	for _, kind := range kinds {
		for _, signature := range reader.typeChecker.GetSignaturesOfType(calleeType, kind) {
			if signature.Declaration() == resolved.Declaration() && len(signature.TypeParameters()) != 0 {
				return signature
			}
		}
	}
	return nil
}

// parameterOf is the type a signature declares for an argument, and nil after a spread, which says nothing of how many
// parameters it fills.
func (reader declaredPlaceReader) parameterOf(signature *checker.Signature, argument *ast.Node) *checker.Type {
	call := callHandedTo(argument)
	if ast.IsJsxOpeningLikeElement(call) {
		return checker.CheckerGetEffectiveFirstArgumentForJsxSignature(reader.typeChecker, signature, call)
	}
	arguments := argumentsOf(call)
	index := slices.Index(arguments, argument)
	if slices.ContainsFunc(arguments[:index+1], ast.IsSpreadElement) {
		return nil
	}
	if call.Kind == ast.KindTaggedTemplateExpression {
		// The template's own text is the first parameter's.
		index++
	}
	return reader.typeChecker.GetTypeAtPosition(signature, index)
}

// fixedBy fixes a signature's type parameters as inferred says. One that it says nothing of is read as its constraint,
// with what is known of the others put in, as `Change extends Partial<Entity>` is once the entity is known.
func (reader declaredPlaceReader) fixedBy(
	signature *checker.Signature,
	inferred []*checker.Type,
	known []*checker.Type,
) *checker.TypeMapper {
	var sources []*checker.Type
	var targets []*checker.Type
	for index, parameter := range signature.TypeParameters() {
		if inferred[index].Flags()&checker.TypeFlagsNever == 0 {
			sources, targets = append(sources, parameter), append(targets, inferred[index])
		} else if constraint := reader.constraintOf(signature, index, known); constraint != nil {
			sources, targets = append(sources, parameter), append(targets, constraint)
		}
	}
	return checker.NewTypeMapper(sources, targets)
}

// constraintOf is what a signature holds one of its type parameters to, with what is known of the others put in, and
// nil for no constraint.
func (reader declaredPlaceReader) constraintOf(
	signature *checker.Signature,
	index int,
	known []*checker.Type,
) *checker.Type {
	constraint := reader.typeChecker.GetConstraintOfTypeParameter(signature.TypeParameters()[index])
	if constraint == nil {
		return nil
	}
	var sources []*checker.Type
	var targets []*checker.Type
	for other, parameter := range signature.TypeParameters() {
		if other != index && known[other].Flags()&checker.TypeFlagsNever == 0 {
			sources, targets = append(sources, parameter), append(targets, known[other])
		}
	}
	return checker.CheckerInstantiateType(reader.typeChecker, constraint, checker.NewTypeMapper(sources, targets))
}

// unfixedWhereBounded is inferred with nothing said of each type parameter whose constraint an object may fill, so
// fixedBy reads that one as its constraint. One held to words alone, `Key extends string`, stays what the call says.
func (reader declaredPlaceReader) unfixedWhereBounded(
	signature *checker.Signature,
	inferred []*checker.Type,
) []*checker.Type {
	bounded := slices.Clone(inferred)
	for index := range bounded {
		constraint := reader.constraintOf(signature, index, inferred)
		if len(type_checking.ContextualAlternatives(reader.typeChecker, constraint)) != 0 {
			bounded[index] = reader.typeChecker.GetNeverType()
		}
	}
	return bounded
}

// inferredAlone is what each part says of each type parameter with no other beside it, as a union that keeps them all.
// A primitive isn't in it, since a null or a word says nothing of an object beside it, and a parameter that nothing
// else is said of is what bounded has.
func (reader declaredPlaceReader) inferredAlone(
	signature *checker.Signature,
	parts []declaredPart,
	bounded []*checker.Type,
) []*checker.Type {
	said := make([][]*checker.Type, len(signature.TypeParameters()))
	for index := range parts {
		for parameter, inferred := range reader.inferredFrom(signature, parts[index:index+1]) {
			said[parameter] = append(said[parameter], inferred)
		}
	}
	alone := slices.Clone(bounded)
	for parameter, types := range said {
		if union := reader.joined(types); union.Flags()&checker.TypeFlagsNever == 0 {
			alone[parameter] = union
		}
	}
	return alone
}

// joined is what in types an object may fill, as one union that keeps them all and never for nothing, with the plain
// functions among them as one function. A union of functions with unlike parameters says nothing of what a callback
// returns, so theirs returns what any of them does, and takes what the one with the most parameters does. A function
// with properties stays as it is, since a key may be one of those. `unknown`, `object` and an empty type aren't in it,
// since they say that anything may stand there and nothing of its keys.
func (reader declaredPlaceReader) joined(types []*checker.Type) *checker.Type {
	var kept []*checker.Type
	var returned []*checker.Type
	var longest *checker.Signature
	for _, each := range types {
		for _, alternative := range type_checking.ContextualUnionAlternatives(reader.typeChecker, each) {
			if reader.saysNothingOfKeys(alternative) {
				continue
			}
			signatures := reader.typeChecker.GetSignaturesOfType(alternative, checker.SignatureKindCall)
			if len(signatures) != 1 || len(reader.typeChecker.GetPropertiesOfType(alternative)) != 0 {
				kept = append(kept, alternative)
				continue
			}
			returned = append(returned, checker.CheckerGetReturnTypeOfSignature(reader.typeChecker, signatures[0]))
			if longest == nil || len(signatures[0].Parameters()) > len(longest.Parameters()) {
				longest = signatures[0]
			}
		}
	}
	if longest != nil {
		kept = append(kept, checker.CheckerGetOrCreateTypeFromSignature(reader.typeChecker, checker.CheckerNewSignature(
			reader.typeChecker, longest.Flags(), longest.Declaration(), nil, nil, longest.Parameters(),
			reader.typeChecker.GetUnionTypeEx(returned, checker.UnionReductionNone), nil, longest.MinArgumentCount(),
		)))
	}
	return reader.typeChecker.GetUnionTypeEx(kept, checker.UnionReductionNone)
}

// objectsOf is what in wanted an object may fill, never for nothing. A call's result is read through its declaration,
// and through one like `Readonly<Value>` a null or a word beside an object comes out as an object with a word's own
// methods.
func (reader declaredPlaceReader) objectsOf(wanted *checker.Type) *checker.Type {
	return reader.typeChecker.GetUnionTypeEx(
		type_checking.ContextualUnionAlternatives(reader.typeChecker, wanted), checker.UnionReductionNone,
	)
}

// saysNothingOfKeys reports `unknown`, `object`, and an object type with no property, index signature or call of its
// own.
func (reader declaredPlaceReader) saysNothingOfKeys(wanted *checker.Type) bool {
	if wanted.Flags()&(checker.TypeFlagsUnknown|checker.TypeFlagsNonPrimitive) != 0 {
		return true
	}
	return wanted.Flags()&checker.TypeFlagsObject != 0 &&
		len(reader.typeChecker.GetPropertiesOfType(wanted)) == 0 &&
		len(reader.typeChecker.GetIndexInfosOfType(wanted)) == 0 &&
		len(reader.typeChecker.GetSignaturesOfType(wanted, checker.SignatureKindCall)) == 0
}

// inferredFrom is what parts say of each type parameter of a signature, worked out by the checker's own inference. For
// one they say nothing of, it's the never that the checker infers nothing from. What they say isn't held to the
// parameter's constraint, since the checker would put the constraint in its place, and lose what somebody declared:
// Object.freeze's names a second type parameter, which its argument alone fixes.
func (reader declaredPlaceReader) inferredFrom(signature *checker.Signature, parts []declaredPart) []*checker.Type {
	inferences := make([]*checker.InferenceInfo, len(signature.TypeParameters()))
	for index, parameter := range signature.TypeParameters() {
		inferences[index] = checker.NewInferenceInfo(parameter)
	}
	for _, part := range parts {
		checker.CheckerInferTypes(
			reader.typeChecker, inferences, part.source, part.target, part.priority, part.isContravariant,
		)
	}
	meetsAny := func(*checker.Type, *checker.Type, bool) checker.Ternary { return checker.TernaryTrue }
	return checker.CheckerGetInferredTypes(reader.typeChecker, checker.CheckerNewInferenceContextWorker(
		reader.typeChecker, inferences, signature, checker.InferenceFlagsNoDefault, meetsAny,
	))
}

// partsOf are the declared parts of what a call is handed and of what it is made on, each with its type.
func (reader declaredPlaceReader) partsOf(signature *checker.Signature, call *ast.Node) []declaredPart {
	parts := &declaredParts{typeChecker: reader.typeChecker, nothing: reader.inferredFrom(signature, nil)[0]}
	for _, argument := range argumentsOf(call) {
		if written := reader.parameterOf(signature, argument); written != nil {
			reader.under(argument, written, func() {
				parts.add(argument)
				for _, child := range childrenOf(call) {
					if child.Kind == ast.KindJsxExpression {
						parts.addInBraces(child)
					}
				}
			})
		}
	}
	var typed []declaredPart
	if receiver := receiverOf(call); receiver != nil && signature.ThisParameter() != nil {
		typed = append(typed, declaredPart{
			source: reader.typeOfPart(receiver),
			target: reader.typeChecker.GetTypeOfSymbol(signature.ThisParameter()),
		})
	}
	for _, part := range parts.found {
		if part.node != nil {
			part.source = reader.typeOfPart(part.node)
		}
		if part.isElement {
			// A list says nothing of an object beside it, which is never one: `[row.tags, { at: row.seenAt }]`.
			if checker.CheckerIsArrayOrTupleType(reader.typeChecker, part.source) {
				continue
			}
			part.source = checker.CheckerCreateArrayType(reader.typeChecker, part.source)
		}
		typed = append(typed, part)
	}
	return typed
}

// receiverOf is what a method's call, or a template's tag, is made on, and nil for a function called by itself.
func receiverOf(call *ast.Node) *ast.Node {
	var callee *ast.Node
	switch call.Kind {
	case ast.KindCallExpression:
		callee = call.Expression()
	case ast.KindTaggedTemplateExpression:
		callee = call.AsTaggedTemplateExpression().Tag
	default:
		return nil
	}
	if callee = ast.SkipParentheses(callee); ast.IsAccessExpression(callee) {
		return callee.Expression()
	}
	return nil
}

// typeOfPart is a part's type. A generic call that is handed a literal answers a type inferred from it, so its declared
// result is read instead, with never for what only a literal fixes, from which nothing is inferred.
func (reader declaredPlaceReader) typeOfPart(node *ast.Node) *checker.Type {
	if (node.Kind == ast.KindCallExpression || node.Kind == ast.KindNewExpression) && isHandedALiteral(node) {
		if signature := reader.inferredSignatureOf(node); signature != nil {
			return checker.CheckerInstantiateType(
				reader.typeChecker,
				checker.CheckerGetReturnTypeOfSignature(reader.typeChecker, signature),
				checker.NewTypeMapper(
					signature.TypeParameters(),
					reader.inferredFrom(signature, reader.partsOf(signature, node)),
				),
			)
		}
	}
	return reader.typeChecker.GetTypeAtLocation(node)
}
