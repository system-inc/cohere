package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationDraftReader says whether a function is handed a draft: a value a library made to be written to, and
// makes the next state from. Redux Toolkit hands one to each reducer of a slice, and Immer to each recipe:
//
//	createSlice({ name, initialState, reducers: { added(state, action) { state.tasks.push(action.payload); } } })
//
// A library says so in the type, by taking `readonly` off what the value holds,
// `{ -readonly [Key in keyof State]: ... }`, so no library is known here by its name. One of the project's own doesn't
// count: `MutatedType` is there for that.
//
// It's the type as it's written that is read, `state: Draft<State>`, and never the finished one, where a draft of a
// list is a plain list and one of a Map a plain Map. It's looked for in three places:
//
//   - the parameter's own annotation;
//   - the signature wanted where the function stands, `const added: CaseReducer<BoardType> = (state) => { ... }`;
//   - the declaration of the call that is handed the function, by itself or in an object. TypeScript works out what
//     `createSlice` wants of its reducers from the reducers, so the signature wanted of `added(state: BoardType)` is
//     that method's own. Only the declaration still has the library's.
//
// A function that's put there by its name, `reducers: { added }`, is asked about where the name stands.
type callerDataMutationDraftReader struct {
	typeChecker *checker.Checker
	markers     *type_checking.ContractMarkers
}

// callerDataMutationDraftDepth is how many constraints and unions a wanted type is looked into, one in another.
const callerDataMutationDraftDepth = 6

// callerDataMutationDraftElement is the step to a list's element, on the way to where a function stands. Any other is a
// property's name.
const callerDataMutationDraftElement = "[]"

// callerDataMutationIsDraft says whether a parameter is a draft, by any of the three places. mentions are the places
// its function is named at, where the file can show them all, and each has to be one that hands over a draft: a
// function that's also called by hand may be given real data there.
func callerDataMutationIsDraft(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	parameter *ast.Node,
	mentions []*ast.Node,
) bool {
	reader := callerDataMutationDraftReader{typeChecker: ruleContext.TypeChecker, markers: markers}
	place, isRest := callerDataMutationPlaceOf(parameter)
	if place < 0 || isRest {
		return false
	}
	isElsewhere := func(node *ast.Node) bool {
		return !reader.isDraftIn(reader.signaturesOf(reader.wantedOf(node)), place) &&
			!reader.isDraftIn(reader.signaturesDeclaredFor(node), place)
	}
	return reader.isDraftType(parameter.Type(), map[*ast.Node]bool{}) || !isElsewhere(parameter.Parent) ||
		len(mentions) != 0 && !slices.ContainsFunc(mentions, isElsewhere)
}

// isDraftIn says whether each of the signatures, one or more, takes a draft at a place.
func (reader callerDataMutationDraftReader) isDraftIn(signatures []*ast.Node, place int) bool {
	return len(signatures) != 0 && !slices.ContainsFunc(signatures, func(signature *ast.Node) bool {
		return !slices.ContainsFunc(signature.Parameters(), func(parameter *ast.Node) bool {
			at, isRest := callerDataMutationPlaceOf(parameter)
			return at == place && !isRest && reader.isDraftType(parameter.Type(), map[*ast.Node]bool{})
		})
	})
}

// isDraftType says whether a type as it's written leads to one that takes `readonly` off in a declaration file: by
// itself, through the aliases it names, in either branch of a condition, or in every part of a union, `null` and
// `undefined` aside. What stands in an alias's brackets isn't handed over by itself, and isn't followed.
//
// Mutates: known each alias is asked once, and one that leads back to itself adds nothing
func (reader callerDataMutationDraftReader) isDraftType(written *ast.Node, known map[*ast.Node]bool) bool {
	if written == nil {
		return false
	}
	switch written.Kind {
	case ast.KindParenthesizedType:
		return reader.isDraftType(written.Type(), known)
	case ast.KindMappedType:
		token := written.AsMappedTypeNode().ReadonlyToken
		return token != nil && token.Kind == ast.KindMinusToken && ast.GetSourceFileOfNode(written).IsDeclarationFile
	case ast.KindConditionalType:
		condition := written.AsConditionalTypeNode()
		return reader.isDraftType(condition.TrueType, known) || reader.isDraftType(condition.FalseType, known)
	case ast.KindUnionType:
		isDraft := false
		for _, part := range written.AsUnionTypeNode().Types.Nodes {
			if part.Kind == ast.KindUndefinedKeyword || part.Kind == ast.KindLiteralType &&
				part.AsLiteralTypeNode().Literal.Kind == ast.KindNullKeyword {
				continue
			}
			if isDraft = reader.isDraftType(part, known); !isDraft {
				return false
			}
		}
		return isDraft
	case ast.KindTypeReference:
		alias := reader.markers.AliasDeclarationOf(written)
		if alias == nil {
			return false
		}
		if _, isKnown := known[alias]; !isKnown {
			known[alias] = false
			known[alias] = reader.isDraftType(alias.Type(), known)
		}
		return known[alias]
	}
	return false
}

// wantedOf is the type wanted where a function, or a name for one, stands. Nil where nothing is.
func (reader callerDataMutationDraftReader) wantedOf(function *ast.Node) *checker.Type {
	switch {
	case ast.IsFunctionExpressionOrArrowFunction(function), function.Kind == ast.KindIdentifier:
		return checker.CheckerGetContextualType(reader.typeChecker, function, checker.ContextFlagsNone)
	case ast.IsObjectLiteralMethod(function):
		return reader.typeChecker.GetContextualTypeForObjectLiteralElement(function, checker.ContextFlagsNone)
	}
	return nil
}

// signaturesDeclaredFor is what the declaration of a call wants of a function it's handed, or of a name for one, by
// itself or somewhere in an object or a list: none where the function goes to no call. The names on the way in,
// `reducers` and `added`, are followed from the parameter's declared type.
func (reader callerDataMutationDraftReader) signaturesDeclaredFor(function *ast.Node) []*ast.Node {
	var steps []string
	node := function
	for node.Parent != nil {
		switch node.Kind {
		case ast.KindMethodDeclaration, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			name, isNamed := ast.TryGetTextOfPropertyName(node.Name())
			if !isNamed {
				return nil
			}
			steps, node = append(steps, name), node.Parent
			continue
		}
		around := node.Parent
		switch around.Kind {
		case ast.KindParenthesizedExpression, ast.KindSatisfiesExpression, ast.KindPropertyAssignment,
			ast.KindShorthandPropertyAssignment:
		case ast.KindArrayLiteralExpression:
			steps = append(steps, callerDataMutationDraftElement)
		case ast.KindCallExpression, ast.KindNewExpression:
			return reader.signaturesDeclaredBy(around, slices.Index(around.Arguments(), node), steps)
		default:
			return nil
		}
		node = around
	}
	return nil
}

// signaturesDeclaredBy is what the declaration of a call wants of what lies by way of steps, the innermost first, in
// the argument at a position.
func (reader callerDataMutationDraftReader) signaturesDeclaredBy(
	call *ast.Node,
	position int,
	steps []string,
) []*ast.Node {
	isSpread := func(argument *ast.Node) bool { return argument.Kind == ast.KindSpreadElement }
	if position < 0 || slices.ContainsFunc(call.Arguments()[:position], isSpread) {
		return nil
	}
	resolved := checker.CheckerGetResolvedSignature(reader.typeChecker, call, nil, checker.CheckModeNormal)
	if resolved == nil || resolved.Declaration() == nil {
		return nil
	}
	declared := checker.CheckerGetSignatureFromDeclaration(reader.typeChecker, resolved.Declaration())
	if declared == nil || position >= len(declared.Parameters()) {
		return nil
	}
	wanted := []*checker.Type{checker.CheckerGetTypeOfSymbol(reader.typeChecker, declared.Parameters()[position])}
	for _, step := range slices.Backward(steps) {
		var within []*checker.Type
		for _, holder := range wanted {
			for _, part := range reader.partsOf(holder, 0) {
				if member := reader.memberOf(part, step); member != nil && !slices.Contains(within, member) {
					within = append(within, member)
				}
			}
		}
		wanted = within
	}
	var signatures []*ast.Node
	for _, function := range wanted {
		signatures = append(signatures, reader.signaturesOf(function)...)
	}
	return signatures
}

// partsOf are the types a wanted type may be or is made of: each part of a union or an intersection, and what a type
// parameter is held to in the place of it.
func (reader callerDataMutationDraftReader) partsOf(wanted *checker.Type, depth int) []*checker.Type {
	if wanted == nil || depth > callerDataMutationDraftDepth {
		return nil
	}
	if type_checking.IsTypeFlagSet(wanted, checker.TypeFlagsUnionOrIntersection) {
		var parts []*checker.Type
		for _, part := range wanted.Types() {
			parts = append(parts, reader.partsOf(part, depth+1)...)
		}
		return parts
	}
	if held := checker.CheckerGetBaseConstraintOfType(reader.typeChecker, wanted); held != nil && held != wanted {
		return reader.partsOf(held, depth+1)
	}
	return []*checker.Type{wanted}
}

// memberOf is the type of what lies one step in a type, nil where it declares none.
func (reader callerDataMutationDraftReader) memberOf(holder *checker.Type, step string) *checker.Type {
	if step == callerDataMutationDraftElement {
		return type_checking.GetNumberIndexType(reader.typeChecker, holder)
	}
	if member := checker.CheckerGetPropertyOfType(reader.typeChecker, holder, step); member != nil {
		return checker.CheckerGetTypeOfSymbol(reader.typeChecker, member)
	}
	return reader.typeChecker.GetStringIndexType(holder)
}

// signaturesOf are the declarations of every signature a wanted type has.
func (reader callerDataMutationDraftReader) signaturesOf(wanted *checker.Type) []*ast.Node {
	var declarations []*ast.Node
	for _, part := range reader.partsOf(wanted, 0) {
		for _, signature := range type_checking.GetCallSignatures(reader.typeChecker, part) {
			if declaration := signature.Declaration(); declaration != nil && ast.IsFunctionLike(declaration) {
				declarations = append(declarations, declaration)
			}
		}
	}
	return declarations
}
