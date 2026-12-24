package type_checking

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// ListHolds is whether subjectType, or one part of a union, is an array or a tuple with an item isHeld says yes to:
// `names.map(save)` is a list of promises where `save` is async. A list inside the list is not opened.
func ListHolds(
	typeChecker *checker.Checker,
	subjectType *checker.Type,
	isHeld func(item *checker.Type) bool,
) bool {
	for typePart := range UnionTypePartsSequence(subjectType) {
		apparent := checker.CheckerGetApparentType(typeChecker, typePart)
		var items []*checker.Type
		switch {
		case checker.CheckerIsArrayType(typeChecker, apparent):
			// An array's first type argument is its item.
			items = checker.CheckerGetTypeArguments(typeChecker, apparent)[:1]
		case checker.IsTupleType(apparent):
			items = checker.CheckerGetTypeArguments(typeChecker, apparent)
		}
		if slices.ContainsFunc(items, isHeld) {
			return true
		}
	}
	return false
}
