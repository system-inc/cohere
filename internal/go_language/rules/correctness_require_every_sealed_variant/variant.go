package correctness_require_every_sealed_variant

import "go/types"

// variant is one type the sealing package declares that implements a sealed interface, and whether only its pointer
// does.
type variant struct {
	declared    *types.TypeName
	pointerOnly bool
}

// written is the variant as its package writes it: `*name` when only the pointer implements the interface, and the
// name otherwise.
func (each variant) written() string {
	if each.pointerOnly {
		return "*" + each.declared.Name()
	}
	return each.declared.Name()
}

// isNameableIn is whether code of switching can write the variant in a case: it is exported, or switching declares it.
// An unexported variant of another package is a variant no case there can name, so it is never asked for.
func (each variant) isNameableIn(switching *types.Package) bool {
	return each.declared.Exported() || each.declared.Pkg() == switching
}

// coveredBy is whether a case naming one of caseTypes catches the variant: a type identical to its value or its
// pointer, either form standing for the variant, or an interface its value or pointer implements. A type parameter is
// no interface here, though its underlying type is its constraint, since it stands for one type chosen at
// instantiation.
func (each variant) coveredBy(caseTypes []types.Type) bool {
	value := each.declared.Type()
	pointer := types.NewPointer(value)
	for _, caseType := range caseTypes {
		if types.Identical(caseType, value) || types.Identical(caseType, pointer) {
			return true
		}
		if _, isTypeParameter := caseType.(*types.TypeParam); isTypeParameter {
			continue
		}
		caseInterface, isInterface := caseType.Underlying().(*types.Interface)
		if isInterface && (types.Implements(value, caseInterface) || types.Implements(pointer, caseInterface)) {
			return true
		}
	}
	return false
}
