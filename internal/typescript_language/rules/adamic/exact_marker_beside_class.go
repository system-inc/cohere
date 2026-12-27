package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * # A marker beside a class (Adamic's amendment on #f96ggm1)
 *
 * A function may take an object of fields or an instance that holds them, `source: ObjectSchema<Fields> |
 * ExactType<Fields>`. The marker is the one member of the union that promises anything: an argument that passes as one
 * of the classes isn't held exact, and any other is, as at a parameter the marker is the whole type of.
 *
 * An instance is never exact itself. A subclass's holds fields its base's type doesn't name, and a spread copies them,
 * so the parameter as a whole isn't held exact in the body (exactParameterHeld) and a spread of it is trusted nowhere.
 *
 * Two ways past the marker are closed here. An instance that fits only the marked half, `new Holder({ b: 1 })` where
 * `Holder<{ a: number }> | ExactType<{ table: string }>` is asked, reaches the body's `instanceof` branch as a class it
 * isn't, so an argument passes as a class with its type arguments or is held exact (exactPassesAs). And a view or an
 * overload that names another class lets that class's instance into the body's marked half, so each class it names has
 * to pass as one the body names (exactPositionKept).
 *
 * Whether an argument is an instance is read from its type, so the class has to be nominal, by a private member or by
 * adamic/nominal-class. Otherwise an object with the class's members would pass as one.
 */

// exactMarkerBesideClass is the marker in a plain parameter's annotation that is a union of one marker and classes,
// with each class's type as written, or nil: a union with two markers, or with any other member, `null` and an
// interface among them, says nothing the contract reads. The marker is looked for by name before any member's type is
// asked, since almost no union holds one.
func exactMarkerBesideClass(typeChecker *checker.Checker, parameter *ast.Node) (*ast.Node, []*checker.Type) {
	if typeChecker == nil || parameter.Kind != ast.KindParameter {
		return nil, nil
	}
	union := skipParenthesizedTypes(parameter.Type())
	if union == nil || union.Kind != ast.KindUnionType {
		return nil, nil
	}
	markers := type_checking.NewContractMarkers(typeChecker)
	var marker *ast.Node
	var beside []*ast.Node
	for _, written := range union.AsUnionTypeNode().Types.Nodes {
		member := skipParenthesizedTypes(written)
		if member.Kind != ast.KindTypeReference {
			return nil, nil
		}
		if len(member.TypeArguments()) != 1 ||
			!markers.Names(member.AsTypeReferenceNode().TypeName, type_checking.ExactMarker) {
			beside = append(beside, member)
			continue
		}
		if marker != nil {
			return nil, nil
		}
		marker = member
	}
	if marker == nil || len(beside) == 0 {
		return nil, nil
	}
	classes := make([]*checker.Type, 0, len(beside))
	for _, member := range beside {
		memberType := checker.CheckerGetTypeFromTypeNode(typeChecker, member)
		if memberType == nil || !isClassInstance(memberType) {
			return nil, nil
		}
		classes = append(classes, memberType)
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

// exactPositionKept is whether marked, what a view of a member marks, keeps the marker the member's own parameter has
// at position: it marks the position too, and each class it names beside the marker passes as one parameter names
// (exactPassesAs). One that names none asks at least what the body does. Two generic signatures' type parameters are
// never told to be one, so classes naming them don't pass.
func exactPositionKept(typeChecker *checker.Checker, marked map[int]*ast.Node, position int,
	parameter *ast.Node) bool {
	view, kept := marked[position]
	if !kept || view == parameter {
		return kept
	}
	_, viewed := exactMarkerBesideClass(typeChecker, view)
	_, named := exactMarkerBesideClass(typeChecker, parameter)
	return !slices.ContainsFunc(viewed, func(class *checker.Type) bool {
		return !exactPassesAs(typeChecker, class, named)
	})
}

// exactClassesAtCall are the classes beside a marker as the call resolved to signature sees them: each type as written
// with the call's type arguments put in, and the receiver's before them. A type parameter the signature doesn't bind
// stays, and no argument passes as a class naming it.
func exactClassesAtCall(typeChecker *checker.Checker, classes []*checker.Type,
	signature *checker.Signature) []*checker.Type {
	if signature == nil || signature.Target() == nil {
		return classes
	}
	mapper := checker.MapperOfSignature(signature)
	bound := slices.Clone(exactClassesAtCall(typeChecker, classes, signature.Target()))
	if mapper == nil {
		return bound
	}
	for index, class := range bound {
		bound[index] = checker.CheckerInstantiateType(typeChecker, class, mapper)
	}
	return bound
}

// exactInstanceOf is whether every value of valueType passes as one of classes: each member of a union does, some
// member of an intersection, and what a type parameter is constrained to. `any` doesn't. A class counts only where it
// is nominal, by tsc's own tell first, so the guard is asked only for a class without it.
func exactInstanceOf(typeChecker *checker.Checker, nominalClasses func() bool, valueType *checker.Type,
	classes []*checker.Type) bool {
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
	return isClassInstance(valueType) && exactPassesAs(typeChecker, valueType, classes) &&
		(exactClassNominal(typeChecker, valueType) || nominalClasses != nil && nominalClasses())
}

// exactPassesAs is whether a class instance type is one of classes, or a subclass of one, and assignable to it with its
// type arguments. Assignable alone would take another class of the same members, which the body's `instanceof` doesn't.
func exactPassesAs(typeChecker *checker.Checker, instance *checker.Type, classes []*checker.Type) bool {
	return slices.ContainsFunc(classes, func(class *checker.Type) bool {
		return exactDescendsFrom(typeChecker, instance, classSymbol(class), map[*ast.Symbol]bool{}) &&
			checker.CheckerIsTypeAssignableTo(typeChecker, instance, class)
	})
}

// exactDescendsFrom is whether a class instance's class, or one up its `extends` chain, is class.
func exactDescendsFrom(typeChecker *checker.Checker, instance *checker.Type, class *ast.Symbol,
	seen map[*ast.Symbol]bool) bool {
	own := classSymbol(instance)
	if own == nil || seen[own] {
		return false
	}
	if own == class {
		return true
	}
	seen[own] = true
	bases, _ := instantiatedBases(typeChecker, instance)
	return slices.ContainsFunc(bases, func(base *checker.Type) bool {
		return exactDescendsFrom(typeChecker, base, class, seen)
	})
}

// exactPartsBesideClass are the members of a slot's type a value that passes as no class is held to: all but the
// classes. A key only a class declares is one the marked type hides.
func exactPartsBesideClass(typeChecker *checker.Checker, slotType *checker.Type,
	classes []*checker.Type) []*checker.Type {
	return slices.DeleteFunc(slices.Collect(type_checking.UnionTypePartsSequence(slotType)),
		func(part *checker.Type) bool {
			return isClassInstance(part) && slices.ContainsFunc(classes, func(class *checker.Type) bool {
				return exactDescendsFrom(typeChecker, part, classSymbol(class), map[*ast.Symbol]bool{})
			})
		})
}
