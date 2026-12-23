package recorded_reads

import (
	"go/types"

	"github.com/system-inc/cohere/internal/go_language/type_predicates"
)

// walk is a question asked of a type and of all it holds.
type walk struct {
	question string
	asked    types.Type
}

// The questions of a walk.
const (
	// walkProperties is one a hidden field's written properties answer (type_predicates.Observe).
	walkProperties = "properties"

	// walkClosed is one only a type of the package being checked could make differ: whether a type holds itself, or one
	// whose size no build knows. A type of another package answers no in every build, unless one of ours, or a type
	// parameter of ours, is among its type arguments, since its package can't import this one.
	walkClosed = "closed"
)

// walkedTypes are the types a walk of a type meets: those it meets where the walk's answer is known with none of them
// compared, and those it meets any other way. It is known behind another package's hidden field whose properties the
// verdict compares (walkProperties), and in another package's type that is handed none of own's (walkClosed).
type walkedTypes struct {
	compared *comparison
	question string
	own      *types.Package
	hidden   map[types.Type]bool
	open     map[types.Type]bool
}

// typesWalked are what the walk of own's asks makes meets, as compared has it.
func typesWalked(compared *comparison, own *types.Package, asks walk) *walkedTypes {
	walked := &walkedTypes{compared: compared, question: asks.question, own: own, hidden: map[types.Type]bool{},
		open: map[types.Type]bool{}}
	walked.meet(asks.asked, false)
	return walked
}

// isClosed reports whether current is of another package and is handed no type of own's, and no type parameter.
func (walked *walkedTypes) isClosed(current *types.Named) bool {
	if current.Obj().Pkg() == walked.own {
		return false
	}
	for argument := range current.TypeArgs().Types() {
		if walked.names(argument) {
			return false
		}
	}
	return true
}

// names reports whether written, a type argument, names a type of own's or a type parameter, at any depth of it.
func (walked *walkedTypes) names(written types.Type) bool {
	switch written := types.Unalias(written).(type) {
	case *types.Basic:
		return false
	case *types.Named:
		return !walked.isClosed(written)
	case *types.Pointer:
		return walked.names(written.Elem())
	case *types.Slice:
		return walked.names(written.Elem())
	case *types.Array:
		return walked.names(written.Elem())
	case *types.Map:
		return walked.names(written.Key()) || walked.names(written.Elem())
	case *types.Chan:
		return walked.names(written.Elem())
	}
	// Any other type may, and is held as any read is.
	return true
}

// meet meets current, where the answer is known already when isBehind, and what it is made of. Each type is met once
// either way, a named one with its underlying type, as its package declares it.
func (walked *walkedTypes) meet(current types.Type, isBehind bool) {
	named, isNamed := current.(*types.Named)
	isHidden := isBehind || walked.question == walkClosed && isNamed && walked.isClosed(named)
	met := walked.open
	if isHidden {
		met = walked.hidden
	}
	if met[current] {
		return
	}
	met[current] = true
	switch current := current.(type) {
	case *types.Alias:
		walked.meet(current.Rhs(), isHidden)
	case *types.Named:
		walked.meet(current.Underlying(), isHidden)
		// After, since a type that is no instance is its own origin, whose underlying type is met above.
		met[current.Origin()] = true
		met[current.Origin().Underlying()] = true
	case *types.Struct:
		for field := range current.Fields() {
			isWritten := walked.question == walkProperties && type_predicates.ObservedOnly(field) &&
				walked.compared.has(readKey{kind: writtenProperties, asked: field.Type()})
			walked.meet(field.Type(), isHidden || isWritten)
		}
	case *types.Tuple:
		for variable := range current.Variables() {
			walked.meet(variable.Type(), isHidden)
		}
	case *types.Pointer:
		walked.meet(current.Elem(), isHidden)
	case *types.Array:
		walked.meet(current.Elem(), isHidden)
	case *types.Slice:
		walked.meet(current.Elem(), isHidden)
	case *types.Chan:
		walked.meet(current.Elem(), isHidden)
	case *types.Map:
		walked.meet(current.Key(), isHidden)
		walked.meet(current.Elem(), isHidden)
	case *types.Interface:
		for embedded := range current.EmbeddedTypes() {
			walked.meet(embedded, isHidden)
		}
	case *types.Union:
		for index := range current.Len() {
			walked.meet(current.Term(index).Type(), isHidden)
		}
	case *types.TypeParam:
		walked.meet(current.Constraint(), isHidden)
	}
}

// answers reports whether the walk read key only where its answer is known, so nothing of the type need be compared: a
// type the walk also meets any other way is held as any read is.
func (walked *walkedTypes) answers(key readKey) bool {
	read := key.under
	if key.of != nil {
		read = key.of.Type()
	}
	return read != nil && walked.hidden[read] && !walked.open[read]
}
