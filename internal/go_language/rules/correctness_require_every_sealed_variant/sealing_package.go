package correctness_require_every_sealed_variant

import (
	"go/types"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/go_language/rules/load_memo"
)

// sealingPackagesByLoad are the candidate types of each package that seals an interface a switch is over, read once
// for the load however many packages switch over its interfaces.
var sealingPackagesByLoad = load_memo.New(sealingPackageOf)

// sealingPackage is what the rule reads off a package that seals an interface: its package-level named types that are
// not interfaces, the generic ones apart, and the variants of each of its sealed interfaces once read.
type sealingPackage struct {
	concrete []*types.Named
	generic  []*types.Named

	// variantsByInterface are the variants of each sealed interface a switch was over, read the first time one was,
	// guarded by mutex, since every package of the load that switches over the interface shares them.
	mutex               sync.Mutex
	variantsByInterface map[*types.Named]variantList
}

// variantList is a sealed interface's variants, in their names' order, and whether the rule can judge a switch over
// it at all: not when a generic type of the package may implement it.
type variantList struct {
	variants []variant
	judged   bool
}

// sealingPackageOf reads declaring's candidates: every type name of its scope, aliases left out, naming a type that
// is not an interface. The scope's names come sorted, so every list read off them is in their order.
func sealingPackageOf(declaring *types.Package) *sealingPackage {
	read := &sealingPackage{variantsByInterface: map[*types.Named]variantList{}}
	for _, name := range declaring.Scope().Names() {
		typeName, isTypeName := declaring.Scope().Lookup(name).(*types.TypeName)
		if !isTypeName || typeName.IsAlias() {
			continue
		}
		named, isNamed := typeName.Type().(*types.Named)
		if !isNamed || types.IsInterface(named) {
			continue
		}
		if named.TypeParams().Len() > 0 {
			read.generic = append(read.generic, named)
			continue
		}
		read.concrete = append(read.concrete, named)
	}
	return read
}

// variantsOf are the variants of sealed, an interface this package seals, read the first time it is asked and kept.
func (read *sealingPackage) variantsOf(sealed *types.Named) ([]variant, bool) {
	read.mutex.Lock()
	defer read.mutex.Unlock()
	if known, isKnown := read.variantsByInterface[sealed]; isKnown {
		return known.variants, known.judged
	}
	interfaceType, isInterface := sealed.Underlying().(*types.Interface)
	if !isInterface {
		// Invariant: sealedInterface hands on only a named interface, so this holds for every call.
		panic("correctness_require_every_sealed_variant: a sealed type is not an interface")
	}
	list := variantList{judged: true}
	for _, candidate := range read.generic {
		if hasEveryMethod(candidate, interfaceType) {
			list.judged = false
		}
	}
	for _, candidate := range read.concrete {
		if !list.judged {
			break
		}
		implementsByValue := types.Implements(candidate, interfaceType)
		if implementsByValue || types.Implements(types.NewPointer(candidate), interfaceType) {
			list.variants = append(list.variants, variant{declared: candidate.Obj(), pointerOnly: !implementsByValue})
		}
	}
	read.variantsByInterface[sealed] = list
	return list.variants, list.judged
}

// hasEveryMethod is whether generic, a generic type, has a method of each name interfaceType's method set holds,
// declared or promoted, on its value or its pointer. One that does may implement the interface in some instance,
// which the type alone cannot say, and one that lacks a name never can.
func hasEveryMethod(generic *types.Named, interfaceType *types.Interface) bool {
	pointer := types.NewPointer(generic)
	for index := range interfaceType.NumMethods() {
		method := interfaceType.Method(index)
		found, _, _ := types.LookupFieldOrMethod(pointer, true, method.Pkg(), method.Name())
		if _, isMethod := found.(*types.Func); !isMethod {
			return false
		}
	}
	return true
}

// variantsAnswer is what a switch over declaring's interface name reads of declaring, written so two builds that
// would judge such a switch alike write it alike: the variants as the rule names them, each as its package writes it,
// in their names' order, or why there are none to judge. A switch in another package asks only for exported variants
// and never for one a test file declares, which the package it imports holds none of, so the names say all it reads.
func variantsAnswer(declaring *types.Package, name string) string {
	typeName, isTypeName := declaring.Scope().Lookup(name).(*types.TypeName)
	if !isTypeName {
		return "no type " + name
	}
	sealed, sealing := sealedInterface(typeName.Type())
	if sealed == nil || sealing != declaring {
		return name + " is no interface sealed here"
	}
	variants, judged := sealingPackageOf(declaring).variantsOf(sealed)
	if !judged {
		return "unjudged: a generic type may implement it"
	}
	written := make([]string, 0, len(variants))
	for _, each := range variants {
		written = append(written, each.written())
	}
	return "variants: " + strings.Join(written, ", ")
}
