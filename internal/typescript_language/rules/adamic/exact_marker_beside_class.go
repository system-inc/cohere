package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * # A marker beside a class
 *
 * A function may take an object of fields or an instance that holds them, `source: ObjectSchema<Fields> |
 * ExactType<Fields>`. The marker is the one member of the union that promises anything: an argument that is an
 * instance of one of the classes passes, and any other is held exact as at a parameter the marker is the whole type of.
 *
 * An instance is never exact itself. A subclass's holds fields its base's type doesn't name, and a spread copies them,
 * so the parameter as a whole isn't held exact in the body (exactParameterHeld) and a spread of it is trusted nowhere.
 * For the same reason this spelling never stands in for the whole marker: a view or an overload that says it, of a body
 * whose own parameter the marker is the whole type of, would hand that body an instance it trusts to be exact
 * (exactPositionKept).
 *
 * Whether an argument is an instance is read from its type, so the class has to be nominal, by a private member or by
 * adamic/nominal-class (exactInstanceOf). Otherwise an object with the class's members would pass as one.
 */

// exactMarkerBesideClass is the marker in a plain parameter's annotation that is a union of one marker and classes,
// with each class's symbol, or nil: a union with two markers, or with any other member, `null` and an interface among
// them, says nothing the contract reads.
func exactMarkerBesideClass(typeChecker *checker.Checker, parameter *ast.Node) (*ast.Node, []*ast.Symbol) {
	if typeChecker == nil || parameter.Kind != ast.KindParameter {
		return nil, nil
	}
	union := skipParenthesizedTypes(parameter.Type())
	if union == nil || union.Kind != ast.KindUnionType {
		return nil, nil
	}
	markers := type_checking.NewContractMarkers(typeChecker)
	var marker *ast.Node
	var classes []*ast.Symbol
	for _, written := range union.AsUnionTypeNode().Types.Nodes {
		member := skipParenthesizedTypes(written)
		if member.Kind != ast.KindTypeReference {
			return nil, nil
		}
		if len(member.TypeArguments()) == 1 &&
			markers.Names(member.AsTypeReferenceNode().TypeName, type_checking.ExactMarker) {
			if marker != nil {
				return nil, nil
			}
			marker = member
			continue
		}
		memberType := checker.CheckerGetTypeFromTypeNode(typeChecker, member)
		if memberType == nil || !isClassInstance(memberType) {
			return nil, nil
		}
		classes = append(classes, classSymbol(memberType))
	}
	if marker == nil || len(classes) == 0 {
		return nil, nil
	}
	return marker, classes
}

// exactMarkerBesideClassPlacement is the parameter whose annotation holds reference as its marker beside a class, where
// the contract reads a parameter's marker at all (exactMarkerPlacement), or nil.
func exactMarkerBesideClassPlacement(typeChecker *checker.Checker, reference *ast.Node) *ast.Node {
	holder := reference.Parent
	for holder != nil && (holder.Kind == ast.KindParenthesizedType || holder.Kind == ast.KindUnionType) {
		holder = holder.Parent
	}
	if holder == nil || holder.Kind != ast.KindParameter || exactContractCarrier(holder.Parent) == nil ||
		!exactParameterNameable(holder) {
		return nil
	}
	if marker, _ := exactMarkerBesideClass(typeChecker, holder); marker != reference {
		return nil
	}
	return holder
}

// exactMarksWhole is whether a marked parameter's marker is its whole type, so a body trusts the parameter itself.
func exactMarksWhole(typeChecker *checker.Checker, parameter *ast.Node) bool {
	marker, _ := exactMarkerBesideClass(typeChecker, parameter)
	return marker == nil
}

// exactPositionKept is whether marked, what a view or another declaration of a member marks, keeps the marker the
// member has at position: it marks the position too, and where the member's marker is the parameter's whole type
// (whole), so is its own, since the body trusts every value a call through the view passes.
func exactPositionKept(typeChecker *checker.Checker, marked map[int]*ast.Node, position int, whole bool) bool {
	parameter, kept := marked[position]
	return kept && (!whole || exactMarksWhole(typeChecker, parameter))
}

// exactInstanceOf is whether every value of valueType is an instance of one of classes, or of a subclass: each member
// of a union is, some member of an intersection, and what a type parameter is constrained to. `any` is none. A class
// counts only where it is nominal, by tsc's own tell first, so the guard is asked only for a class without it.
func exactInstanceOf(typeChecker *checker.Checker, nominalClasses func() bool, valueType *checker.Type,
	classes []*ast.Symbol) bool {
	if valueType == nil {
		return false
	}
	switch {
	case valueType.Flags()&checker.TypeFlagsTypeParameter != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, valueType)
		return constraint != nil && constraint != valueType &&
			exactInstanceOf(typeChecker, nominalClasses, constraint, classes)
	case valueType.Flags()&checker.TypeFlagsUnion != 0:
		return !slices.ContainsFunc(valueType.Types(), func(member *checker.Type) bool {
			return !exactInstanceOf(typeChecker, nominalClasses, member, classes)
		})
	case valueType.Flags()&checker.TypeFlagsIntersection != 0:
		return slices.ContainsFunc(valueType.Types(), func(member *checker.Type) bool {
			return exactInstanceOf(typeChecker, nominalClasses, member, classes)
		})
	}
	return isClassInstance(valueType) &&
		exactDescendsFrom(typeChecker, valueType, classes, map[*ast.Symbol]bool{}) &&
		(exactClassNominal(typeChecker, valueType) || nominalClasses != nil && nominalClasses())
}

// exactDescendsFrom is whether a class instance's class, or one up its `extends` chain, is one of classes.
func exactDescendsFrom(typeChecker *checker.Checker, instance *checker.Type, classes []*ast.Symbol,
	seen map[*ast.Symbol]bool) bool {
	class := classSymbol(instance)
	if class == nil || seen[class] {
		return false
	}
	if slices.Contains(classes, class) {
		return true
	}
	seen[class] = true
	bases, _ := instantiatedBases(typeChecker, instance)
	return slices.ContainsFunc(bases, func(base *checker.Type) bool {
		return exactDescendsFrom(typeChecker, base, classes, seen)
	})
}

// exactPartsBesideClass are the members of a slot's type a value that is no instance is held to: all but the classes. A
// key only a class declares is one the marked type hides.
func exactPartsBesideClass(typeChecker *checker.Checker, slotType *checker.Type,
	classes []*ast.Symbol) []*checker.Type {
	return slices.DeleteFunc(slices.Collect(type_checking.UnionTypePartsSequence(slotType)),
		func(part *checker.Type) bool {
			return isClassInstance(part) && exactDescendsFrom(typeChecker, part, classes, map[*ast.Symbol]bool{})
		})
}
