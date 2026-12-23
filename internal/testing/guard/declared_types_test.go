package guard

import (
	"go/types"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// declaredTypes is every named type of ours the scan loaded, which says what a call the scan can't follow by its name
// could run: a call through an interface, and a call handing a value to code with no body here.
type declaredTypes struct {
	named []*types.Named

	// answers keeps what answersTo has said of each interface's method.
	answers map[types.Object][]types.Object
}

// declaredTypesOf is the named types loaded's packages declare that aren't interfaces.
func declaredTypesOf(loaded []*go_types.Package) *declaredTypes {
	declared := &declaredTypes{answers: map[types.Object][]types.Object{}}
	for _, loadedPackage := range loaded {
		for _, object := range loadedPackage.TypeInformation.Defs {
			typeName, isType := object.(*types.TypeName)
			if !isType || typeName.IsAlias() {
				continue
			}
			if named, isNamed := typeName.Type().(*types.Named); isNamed && !types.IsInterface(named) {
				declared.named = append(declared.named, named)
			}
		}
	}
	slices.SortFunc(declared.named, func(first *types.Named, second *types.Named) int {
		if byName := strings.Compare(first.String(), second.String()); byName != 0 {
			return byName
		}
		return int(first.Obj().Pos()) - int(second.Obj().Pos())
	})
	return declared
}

// answersTo is every method a call of an interface's method could run: the one of that name each type of ours that has
// every method the interface asks for has, its own or one it gets from a type it embeds. A generic type or interface
// is taken to answer when it has the name, since which types it is used at isn't known here.
func (declared *declaredTypes) answersTo(method types.Object) []types.Object {
	if kept, isKept := declared.answers[method]; isKept {
		return kept
	}
	var answers []types.Object
	if question, isFunction := method.(*types.Func); isFunction {
		asked := question.Signature().Recv().Type()
		wanted, isInterface := asked.Underlying().(*types.Interface)
		for _, named := range declared.named {
			receiver := types.NewPointer(named)
			if !isInterface || !isGeneric(named) && !isGeneric(asked) && !types.Implements(receiver, wanted) {
				continue
			}
			found, _, _ := types.LookupFieldOrMethod(receiver, true, question.Pkg(), question.Name())
			answer, isMethod := found.(*types.Func)
			if isMethod && !slices.Contains(answers, types.Object(answer.Origin())) {
				answers = append(answers, answer.Origin())
			}
		}
	}
	declared.answers[method] = answers
	return answers
}

// methodsHanded is every method code handed a value of type subject could call: each method of a type of ours it is, or
// points to, lists, maps or has in a field, those it gets by embedding among them, and for an interface the methods
// that answer it. A value typed `any` says nothing of what it holds.
func (declared *declaredTypes) methodsHanded(subject types.Type) []types.Object {
	var methods []types.Object
	seen := map[types.Type]bool{}
	var visit func(part types.Type)
	visit = func(part types.Type) {
		if part == nil || seen[types.Unalias(part)] {
			return
		}
		seen[types.Unalias(part)] = true
		named, isNamed := types.Unalias(part).(*types.Named)
		if isNamed && !types.IsInterface(named) {
			// A type of anyone else's calls no method of ours that it isn't seen to hold.
			if named.Obj().Pkg() == nil ||
				!strings.HasPrefix(named.Obj().Pkg().Path(), "github.com/system-inc/cohere/") {
				return
			}
			for selection := range types.NewMethodSet(types.NewPointer(named)).Methods() {
				methods = append(methods, declaredObject(selection.Obj()))
			}
		}
		switch typed := types.Unalias(part).Underlying().(type) {
		case *types.Interface:
			for index := range typed.NumMethods() {
				methods = append(methods, declared.answersTo(typed.Method(index))...)
			}
		case *types.Pointer:
			visit(typed.Elem())
		case *types.Slice:
			visit(typed.Elem())
		case *types.Array:
			visit(typed.Elem())
		case *types.Chan:
			visit(typed.Elem())
		case *types.Map:
			visit(typed.Key())
			visit(typed.Elem())
		case *types.Struct:
			for index := range typed.NumFields() {
				visit(typed.Field(index).Type())
			}
		}
	}
	visit(subject)
	return methods
}

// isGeneric reports a type, or what a pointer points to, that is declared with type parameters.
func isGeneric(subject types.Type) bool {
	pointed := types.Unalias(subject)
	if pointer, isPointer := pointed.(*types.Pointer); isPointer {
		pointed = types.Unalias(pointer.Elem())
	}
	named, isNamed := pointed.(*types.Named)
	return isNamed && named.TypeParams().Len() != 0
}
