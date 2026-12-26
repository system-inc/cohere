package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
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
// count: `MutatedType` is there for that.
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
	markers *type_checking.ContractMarkers
}

// callerDataMutationIsDraft says whether a parameter is a draft, by either of the two places. mentions are the places
// its function is named at, where the file can show them all, and each has to be one that hands over a draft: a
// function that's also called by hand may be given real data there.
func callerDataMutationIsDraft(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	parameter *ast.Node,
	mentions []*ast.Node,
) bool {
	reader := callerDataMutationDraftReader{markers: markers}
	place, isRest := callerDataMutationPlaceOf(parameter)
	if place < 0 || isRest {
		return false
	}
	isElsewhere := func(node *ast.Node) bool {
		return !reader.isDraftIn(wanted_signature.DeclarationsOf(ruleContext.TypeChecker, node), place)
	}
	return reader.isDraftType(parameter.Type(), map[*ast.Node]bool{}) || !isElsewhere(parameter.Parent) ||
		len(mentions) != 0 && !slices.ContainsFunc(mentions, isElsewhere)
}

// isDraftIn says whether each of the signatures, one or more, takes a draft at a place.
func (reader callerDataMutationDraftReader) isDraftIn(signatures []*ast.Node, place int) bool {
	return len(signatures) != 0 && !slices.ContainsFunc(signatures, func(signature *ast.Node) bool {
		return !slices.ContainsFunc(signature.Parameters(), func(parameter *ast.Node) bool {
			at, _ := callerDataMutationPlaceOf(parameter)
			return at == place && reader.isDraftType(parameter.Type(), map[*ast.Node]bool{})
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
