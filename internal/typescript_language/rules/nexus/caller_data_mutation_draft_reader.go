package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/wanted_signature"
)

// callerDataMutationDraftReader says whether a function is handed a draft: a value a library made to be written to, and
// makes the next state from. Redux Toolkit hands one to each reducer of a slice, and Immer to each recipe:
//
//	createSlice({ name, initialState, reducers: { added(state, action) { state.tasks.push(action.payload); } } })
//
// A library says so in the type, by taking `readonly` off what the value holds,
// `{ -readonly [Key in keyof State]: ... }`, so no library is known here by its name. One of the project's own doesn't
// count: `MutatedType` is there for that. Another way to say it is to take back what was handed over, or nothing at all
// (isGivenBackOrNothing).
//
// It's the type as it's written that is read, `state: Draft<State>`, and never the finished one, where a draft of a
// list is a plain list and one of a Map a plain Map. It's looked for in two places:
//
//   - the parameter's own annotation;
//   - the signature wanted where the function stands, as somebody wrote it (wanted_signature): the type in
//     `const added: CaseReducer<BoardType> = (state) => { ... }`, or the declaration of the call that is handed the
//     function, by itself or in an object. What TypeScript says is wanted there won't do. It works out what
//     `createSlice` wants of its reducers from the reducers, so for `added(state: BoardType)` that is the method's own.
//
// A function that's put there by its name, `reducers: { added }`, is asked about where the name stands.
type callerDataMutationDraftReader struct {
	markers     *type_checking.ContractMarkers
	typeChecker *checker.Checker
}

// callerDataMutationIsDraft says whether a parameter is a draft, by either of the two places. heldAt are the places a
// `const` is named at that holds the function in an object, `const reducers = { added(state) { ... } }`. Each has to be
// one that hands over a draft: a function that's also called by hand may be given real data there.
func callerDataMutationIsDraft(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	parameter *ast.Node,
	heldAt []*ast.Node,
) bool {
	reader := callerDataMutationDraftReader{markers: markers, typeChecker: ruleContext.TypeChecker}
	place, isRest := callerDataMutationPlaceOf(parameter)
	if place < 0 || isRest {
		return false
	}
	isHeldElsewhere := func(mention *ast.Node) bool {
		return !reader.isDraftIn(
			wanted_signature.DeclarationsThrough(ruleContext.TypeChecker, parameter.Parent, mention), place)
	}
	return reader.isDraftType(parameter.Type(), map[*ast.Node]bool{}) ||
		reader.isHandedDraft(parameter.Parent, place) ||
		len(heldAt) != 0 && !slices.ContainsFunc(heldAt, isHeldElsewhere)
}

// isHandedDraft says whether a function, or a name for one, stands where a library hands it a draft at a place.
func (reader callerDataMutationDraftReader) isHandedDraft(function *ast.Node, place int) bool {
	wanted := callerDataMutationTelling(wanted_signature.DeclarationsOf(reader.typeChecker, function))
	if len(wanted) == 0 {
		wanted = callerDataMutationTelling(wanted_signature.DeclarationsOfOverloads(reader.typeChecker, function))
	}
	return reader.isDraftIn(wanted, place)
}

// callerDataMutationTelling is the signatures that say what they take, without those that are only a bound any function
// meets, `(...given: any[]) => any`. Immer's `produce(rename)` is chosen from its overloads by one of these, and what
// the recipe is handed is said by the others.
func callerDataMutationTelling(signatures []*ast.Node) []*ast.Node {
	var telling []*ast.Node
	for _, signature := range signatures {
		parameters := signature.Parameters()
		if len(parameters) == 1 && parameters[0].AsParameterDeclaration().DotDotDotToken != nil {
			if list := parameters[0].Type(); list != nil && list.Kind == ast.KindArrayType &&
				list.AsArrayTypeNode().ElementType.Kind == ast.KindAnyKeyword {
				continue
			}
		}
		telling = append(telling, signature)
	}
	return telling
}

// isDraftIn says whether each of the signatures, one or more, takes a draft at a place. What it takes as `this` is at
// none.
func (reader callerDataMutationDraftReader) isDraftIn(signatures []*ast.Node, place int) bool {
	return len(signatures) != 0 && !slices.ContainsFunc(signatures, func(signature *ast.Node) bool {
		return !slices.ContainsFunc(signature.Parameters(), func(parameter *ast.Node) bool {
			at, _ := callerDataMutationPlaceOf(parameter)
			if ast.IsThisParameter(parameter) {
				return false
			}
			return at == place && (reader.isDraftType(parameter.Type(), map[*ast.Node]bool{}) ||
				place == 0 && reader.isGivenBackOrNothing(signature, parameter))
		})
	})
}

// isGivenBackOrNothing says whether a library takes back what it hands over first, or `void`, as Redux Toolkit's
// `merge(current: Result, response: Result, ...): Result | void` does. A function that gives nothing back there has
// changed what it was handed: nothing else could come of it. `undefined` in the place of `void` is a value that is
// given back, and says nothing.
func (reader callerDataMutationDraftReader) isGivenBackOrNothing(signature *ast.Node, parameter *ast.Node) bool {
	given, handed := signature.Type(), reader.namedBy(parameter.Type())
	if handed == nil || given == nil || given.Kind != ast.KindUnionType ||
		!ast.GetSourceFileOfNode(signature).IsDeclarationFile {
		return false
	}
	parts := given.AsUnionTypeNode().Types.Nodes
	return slices.ContainsFunc(parts, func(part *ast.Node) bool { return part.Kind == ast.KindVoidKeyword }) &&
		slices.ContainsFunc(parts, func(part *ast.Node) bool { return reader.namedBy(part) == handed })
}

// namedBy is what a type names, nil for one that is more than a name: `Result`, and not `Result[]` or `Page<Result>`.
func (reader callerDataMutationDraftReader) namedBy(written *ast.Node) *ast.Symbol {
	if written == nil || written.Kind != ast.KindTypeReference || len(written.TypeArguments()) != 0 {
		return nil
	}
	return reader.typeChecker.GetSymbolAtLocation(written.AsTypeReferenceNode().TypeName)
}

// isDraftType says whether a type as it's written leads to one that takes `readonly` off in a declaration file: by
// itself, through the names it goes by, in either branch of a condition, or in every part of a union, `null` and
// `undefined` aside. What stands in an alias's brackets isn't handed over by itself, and isn't followed.
//
// Mutates: known each name is asked once, and one that leads back to itself adds nothing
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
		named, meaning := reader.meaningOf(written)
		if named == nil {
			return false
		}
		if _, isKnown := known[named]; !isKnown {
			known[named] = false
			known[named] = reader.isDraftType(meaning, known)
		}
		return known[named]
	}
	return false
}

// meaningOf is the declaration a type goes by the name of, and the type written there: an alias and what it stands for,
// or a type parameter and its default. Immer's recipe is handed the second,
//
//	produce<Base, D = Draft<Base>>(base: Base, recipe: (draft: D) => ...): Base
//
// A library can only hand over its own default there, since nothing that the caller gives is a `D`. Where the signature
// names it anywhere else, `run<State, D = Draft<State>>(state: D, step: (state: D) => void)`, it may be the caller's
// own data, and it's no draft.
func (reader callerDataMutationDraftReader) meaningOf(written *ast.Node) (named *ast.Node, meaning *ast.Node) {
	if alias := reader.markers.AliasDeclarationOf(written); alias != nil {
		return alias, alias.Type()
	}
	symbol := reader.namedBy(written)
	if symbol == nil || len(symbol.Declarations()) != 1 || !ast.IsTypeParameterDeclaration(symbol.Declarations()[0]) {
		return nil, nil
	}
	parameter := symbol.Declarations()[0]
	signature, taker := parameter.Parent, ast.GetContainingFunction(written)
	if !ast.IsFunctionLike(signature) || taker == signature || !ast.GetSourceFileOfNode(parameter).IsDeclarationFile {
		return nil, nil
	}
	var isNamedIn func(node *ast.Node) bool
	isNamedIn = func(node *ast.Node) bool {
		if node == parameter || node == taker || node == signature.Type() {
			return false
		}
		return ast.IsIdentifier(node) && reader.typeChecker.GetSymbolAtLocation(node) == symbol ||
			node.ForEachChild(isNamedIn)
	}
	if signature.ForEachChild(isNamedIn) {
		return nil, nil
	}
	return parameter, parameter.AsTypeParameterDeclaration().DefaultType
}
