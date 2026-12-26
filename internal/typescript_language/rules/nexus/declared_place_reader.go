package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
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
			place := declaredPlace{call: wanted.call}
			for _, each := range wanted.types {
				reader.under(argument, each, func() {
					place.add(reader.typeChecker.GetContextualType(node, flags))
				})
			}
			return place
		}
	}
	place := declaredPlace{}
	place.add(ordinary)
	return place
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
		place.add(reader.typeChecker.GetErrorType())
		return place
	}
	for _, reading := range call.readings {
		place.add(checker.CheckerInstantiateType(reader.typeChecker, written, reading))
	}
	return place
}

// readCall reads a call two ways: its type parameters fixed by everything that says something of them together, as the
// checker does, and by what each says alone, side by side, since a type two of them agree on can drop a key that one
// declares.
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
	for _, each := range around.types {
		parts = append(parts, declaredPart{
			source:   each,
			target:   checker.CheckerGetReturnTypeOfSignature(reader.typeChecker, call.signature),
			priority: checker.InferencePriorityReturnType,
		})
	}
	together := reader.inferredFrom(call.signature, parts)
	call.readings = append(call.readings, reader.fixedBy(call.signature, together))
	if len(parts) > 1 {
		alone := reader.inferredAlone(call.signature, parts, together)
		call.readings = append(call.readings, reader.fixedBy(call.signature, alone))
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

// fixedBy fixes a signature's type parameters as inferred says. One that nothing fixes is read as its constraint, with
// the fixed ones put in, as `Change extends Partial<Entity>` is once the entity is known.
func (reader declaredPlaceReader) fixedBy(signature *checker.Signature, inferred []*checker.Type) *checker.TypeMapper {
	var fixed []*checker.Type
	var loose []*checker.Type
	var targets []*checker.Type
	for index, parameter := range signature.TypeParameters() {
		if inferred[index].Flags()&checker.TypeFlagsNever != 0 {
			loose = append(loose, parameter)
		} else {
			fixed, targets = append(fixed, parameter), append(targets, inferred[index])
		}
	}
	sources := fixed
	known := checker.NewTypeMapper(fixed, slices.Clone(targets))
	for _, parameter := range loose {
		if constraint := reader.typeChecker.GetConstraintOfTypeParameter(parameter); constraint != nil {
			sources = append(sources, parameter)
			targets = append(targets, checker.CheckerInstantiateType(reader.typeChecker, constraint, known))
		}
	}
	return checker.NewTypeMapper(sources, targets)
}

// inferredAlone is what each part says of each type parameter with no other beside it, as a union that keeps them all.
// Only what can declare a key is in it. One any, or one unknown, would be all the union says, and a primitive has no
// key to give, so none of them is, and a type the checker couldn't resolve is the whole answer. A parameter with
// nothing in its union is what the parts say of it together.
func (reader declaredPlaceReader) inferredAlone(
	signature *checker.Signature,
	parts []declaredPart,
	together []*checker.Type,
) []*checker.Type {
	const saysNothing = checker.TypeFlagsAnyOrUnknown | checker.TypeFlagsPrimitive | checker.TypeFlagsNever
	said := make([][]*checker.Type, len(signature.TypeParameters()))
	for index := range parts {
		for parameter, inferred := range reader.inferredFrom(signature, parts[index:index+1]) {
			if inferred.Flags()&saysNothing == 0 || rule.IsUnresolvedType(inferred) {
				said[parameter] = append(said[parameter], inferred)
			}
		}
	}
	alone := slices.Clone(together)
	for parameter, types := range said {
		if len(types) != 0 {
			alone[parameter] = reader.typeChecker.GetUnionTypeEx(types, checker.UnionReductionNone)
		}
	}
	return alone
}

// inferredFrom is what parts say of each type parameter of a signature, worked out by the checker's own inference. For
// one they say nothing of, it's the never that the checker infers nothing from.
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
	isAssignable := func(source *checker.Type, target *checker.Type, _ bool) checker.Ternary {
		if checker.CheckerIsTypeAssignableTo(reader.typeChecker, source, target) {
			return checker.TernaryTrue
		}
		return checker.TernaryFalse
	}
	return checker.CheckerGetInferredTypes(reader.typeChecker, checker.CheckerNewInferenceContextWorker(
		reader.typeChecker, inferences, signature, checker.InferenceFlagsNoDefault, isAssignable,
	))
}

// partsOf are the declared parts of what a call is handed, each with its type.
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
