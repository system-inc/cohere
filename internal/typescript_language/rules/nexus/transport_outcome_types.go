package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// platformResponseName is the one platform type that is a request's outcome and can carry no marker of ours, the
// interface lib's DOM declares for what `fetch` resolves to.
const platformResponseName = "Response"

// transportOutcomeTypes is whether a type is what a transport's request came back as, read through one checker for one
// rule's walk of one file.
//
// A type says so itself, by carrying Nexus's TransportOutcomeInterface (type_checking.TransportOutcomeMarker), so no
// type is named here but the platform's Response, decided by the default library's declaration of it. A type is one
// when it is either of those two, when an interface or a class reaches one through its base types or a class through
// what it implements, when any member of an intersection is one, and when every member of a union is one, undefined and
// null set aside. A Promise is what it resolves to, an array or a tuple its elements, and a type parameter its
// constraint.
//
// The marker is found on the type, never by asking whether the program's Nexus exports it: a program whose Nexus has
// none has no type carrying it, so nothing there is marked and only the platform's Response is an outcome.
type transportOutcomeTypes struct {
	program     rule.Program
	typeChecker *checker.Checker
	markers     *type_checking.ContractMarkers

	// judged is each type asked about so far, false while it is being read, so a type that holds itself ends.
	judged map[*checker.Type]bool
}

// newTransportOutcomeTypes is a reader for the file a rule is running on. program is the rule's own, handed in by name
// so each rule declares what this reads of it: which declarations are the default library's.
func newTransportOutcomeTypes(ruleContext rule.Context, program rule.Program) *transportOutcomeTypes {
	return &transportOutcomeTypes{
		program:     program,
		typeChecker: ruleContext.TypeChecker,
		markers:     type_checking.NewContractMarkers(ruleContext.TypeChecker),
		judged:      map[*checker.Type]bool{},
	}
}

// isOutcome is whether a value of this type is what a request came back as.
func (types *transportOutcomeTypes) isOutcome(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	if outcome, asked := types.judged[valueType]; asked {
		return outcome
	}
	types.judged[valueType] = false
	outcome := types.readOutcome(valueType)
	types.judged[valueType] = outcome
	return outcome
}

// returnsOutcome is whether a value of this type is a function that returns what a request came back as: each of its
// signatures does, and so does each member of a union, undefined and null set aside.
func (types *transportOutcomeTypes) returnsOutcome(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	return everyPresentPart(valueType, func(part *checker.Type) bool {
		signatures := type_checking.GetCallSignatures(types.typeChecker, part)
		for _, signature := range signatures {
			if !types.isOutcome(types.typeChecker.GetReturnTypeOfSignature(signature)) {
				return false
			}
		}
		return len(signatures) > 0
	})
}

// readOutcome is isOutcome for a type not asked about yet.
func (types *transportOutcomeTypes) readOutcome(valueType *checker.Type) bool {
	flags := valueType.Flags()
	switch {
	case flags&checker.TypeFlagsUnion != 0:
		return everyPresentPart(valueType, types.isOutcome)
	case flags&checker.TypeFlagsIntersection != 0:
		return type_checking.Some(valueType.Types(), types.isOutcome)
	case flags&checker.TypeFlagsInstantiable != 0:
		return types.isOutcome(checker.CheckerGetBaseConstraintOfType(types.typeChecker, valueType))
	case flags&checker.TypeFlagsObject == 0:
		return false
	}
	if checker.CheckerIsArrayOrTupleType(types.typeChecker, valueType) {
		return types.isOutcome(type_checking.GetNumberIndexType(types.typeChecker, valueType))
	}
	// A class's constructor shares its instance's symbol, and is a value that makes one rather than one.
	if checker.ObjectFlagsOfType(valueType)&(checker.ObjectFlagsClassOrInterface|checker.ObjectFlagsReference) != 0 &&
		types.isDeclaredOutcome(valueType.Symbol()) {
		return true
	}
	return types.isOutcome(checker.CheckerGetAwaitedType(types.typeChecker, valueType))
}

// isDeclaredOutcome is whether an interface or a class is declared as an outcome: the marker, the platform's Response,
// or one that reaches either through what it extends or implements.
func (types *transportOutcomeTypes) isDeclaredOutcome(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	if types.markers.IsDeclaredBy(symbol, type_checking.TransportOutcomeMarker) ||
		(symbol.Name() == platformResponseName && rule.IsSymbolFromDefaultLibrary(types.program, symbol)) {
		return true
	}
	declaredType := checker.CheckerGetDeclaredTypeOfSymbol(types.typeChecker, symbol)
	if type_checking.Some(checker.CheckerGetBaseTypes(types.typeChecker, declaredType), types.isOutcome) {
		return true
	}
	// A class can extend no interface, so what it implements is how it says it is one, and no base type holds that.
	for _, declaration := range symbol.Declarations() {
		if !ast.IsClassLike(declaration) {
			continue
		}
		for _, implemented := range ast.GetImplementsHeritageClauseElements(declaration) {
			if types.isOutcome(types.typeChecker.GetTypeAtLocation(implemented)) {
				return true
			}
		}
	}
	return false
}

// everyPresentPart is whether holds is true of every member of a union, undefined and null set aside, or of a type that
// is no union, and false where nothing is left once they are.
func everyPresentPart(valueType *checker.Type, holds func(part *checker.Type) bool) bool {
	present := false
	for part := range type_checking.UnionTypePartsSequence(valueType) {
		if part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0 {
			continue
		}
		if !holds(part) {
			return false
		}
		present = true
	}
	return present
}
