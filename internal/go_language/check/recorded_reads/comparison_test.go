package recorded_reads

import (
	"go/types"
	"slices"
)

// comparison is what one verdict compares, asked whether it would notice a read being otherwise.
type comparison struct {
	reads map[readKey][]uintptr

	// sealing are the unexported methods the exported interfaces of each package asked about hold, by identity
	// (isSeen).
	sealing map[*types.Package]map[string]bool
}

// newComparison is the comparison of reads, what a verdict compares.
func newComparison(reads map[readKey][]uintptr) *comparison {
	return &comparison{reads: reads, sealing: map[*types.Package]map[string]bool{}}
}

// isSeen reports whether what an importer finds may hang on method: one it can name, or one an exported interface of
// the method's own package holds, which decides what implements that interface. An interface of no name, as in a
// signature, is left out, so a method that one alone holds is taken for unseen. What a package's interfaces hold is
// worked out once.
func (compared *comparison) isSeen(method *types.Func) bool {
	if method.Exported() || method.Pkg() == nil {
		return true
	}
	held, isKnown := compared.sealing[method.Pkg()]
	if !isKnown {
		held = map[string]bool{}
		scope := method.Pkg().Scope()
		for _, name := range scope.Names() {
			declared, isTypeName := scope.Lookup(name).(*types.TypeName)
			if !isTypeName || !declared.Exported() {
				continue
			}
			sealed, isInterface := declared.Type().Underlying().(*types.Interface)
			if !isInterface {
				continue
			}
			for each := range sealed.Methods() {
				if !each.Exported() {
					held[each.Id()] = true
				}
			}
		}
		compared.sealing[method.Pkg()] = held
	}
	return held[method.Id()]
}

// has reports whether the verdict compares exactly key.
func (compared *comparison) has(key readKey) bool {
	_, isCompared := compared.reads[key]
	return isCompared
}

// holds reports whether the verdict compares what key read, whole: what it wrote may say it in other words.
func (compared *comparison) holds(key readKey) bool {
	switch key.kind {
	case kindContent:
		return compared.underlyingHolds(key.under, map[types.Type]bool{})
	case kindUnderlying:
		// Its kind is one of the properties written of a hidden field's type.
		return compared.has(key) || compared.has(readKey{kind: writtenProperties, asked: key.of.Type()})
	case kindMethods:
		return compared.methodsHold(key.of) || compared.methodSetIsWritten(key.of)
	case kindMethod:
		return compared.methodsHold(key.of) || compared.methodSetIsWritten(key.of) ||
			compared.has(readKey{kind: kindLookup, object: key.of, name: key.name})
	case kindLookup:
		return compared.has(readKey{kind: kindLookup, object: key.of, name: key.name}) ||
			compared.methodSetHolds(key.of, map[*types.TypeName]bool{}) && compared.contentHolds(key.of) &&
				compared.promotedHolds(key.of, map[*types.TypeName]bool{})
	case kindConstraint:
		return compared.has(key) || compared.declaredConstraintHolds(key.of)
	case kindMethodSet:
		return compared.methodSetHolds(key.of, map[*types.TypeName]bool{})
	default:
		return compared.has(key)
	}
}

// methodsHold reports whether the verdict compares every method of declares: that they are all, and the line of each an
// importer's answer may hang on.
func (compared *comparison) methodsHold(of *types.TypeName) bool {
	named, isNamed := of.Type().(*types.Named)
	if !isNamed || !compared.has(readKey{kind: kindMethods, of: of}) {
		return false
	}
	for method := range named.Methods() {
		if compared.isSeen(method) && !compared.has(readKey{kind: writtenMethod, object: method}) {
			return false
		}
	}
	return true
}

// methodSetIsWritten reports whether the verdict compares the method set of of, and of a pointer to it, as one list:
// that it is all of them, and the line of each an importer's answer may hang on.
func (compared *comparison) methodSetIsWritten(of *types.TypeName) bool {
	if !compared.has(readKey{kind: kindMethodSet, object: of}) {
		return false
	}
	set := of.Type()
	if !types.IsInterface(set) {
		set = types.NewPointer(set)
	}
	for selection := range types.NewMethodSet(set).Methods() {
		method, isMethod := selection.Obj().(*types.Func)
		if isMethod && compared.isSeen(method) && !compared.has(readKey{kind: writtenObject, object: method}) &&
			!compared.has(readKey{kind: writtenObject, object: method.Origin()}) {
			return false
		}
	}
	return true
}

// declaredConstraintHolds reports whether the verdict compares the constraint of the type parameter declared where of
// is: to infer a call's type arguments the type checker makes the called function's type parameters anew, each of its
// original's place and name, and reads those.
func (compared *comparison) declaredConstraintHolds(of *types.TypeName) bool {
	for key := range compared.reads {
		if key.kind == kindConstraint && of.Pos().IsValid() && key.of.Pos() == of.Pos() && key.of.Pkg() == of.Pkg() &&
			key.of.Name() == of.Name() {
			return true
		}
	}
	return false
}

// contentHolds reports whether the verdict compares of's kind and all its underlying type is made of. Two types may
// share one underlying type, so what it's made of is said of of only beside its own kind.
func (compared *comparison) contentHolds(of *types.TypeName) bool {
	under := of.Type().Underlying()
	return compared.has(readKey{kind: kindUnderlying, of: of}) &&
		(isItsKind(under) || compared.underlyingHolds(under, map[types.Type]bool{}))
}

// underlyingHolds reports whether the verdict compares all under is made of. An interface is its type set, made of each
// interface it embeds too, whose names alone its own line writes.
//
// Mutates: seen gains each type asked about
func (compared *comparison) underlyingHolds(under types.Type, seen map[types.Type]bool) bool {
	if seen[under] {
		return true
	}
	seen[under] = true
	if isItsKind(under) {
		return true
	}
	if !compared.has(readKey{kind: kindContent, under: under}) {
		return false
	}
	composite, isInterface := under.(*types.Interface)
	if !isInterface {
		return true
	}
	for _, embedded := range embeddedIn(composite) {
		if !compared.aliasesHold(embedded) || !compared.has(readKey{kind: kindUnderlying, of: embedded.of}) ||
			!compared.underlyingHolds(embedded.of.Type().Underlying(), seen) {
			return false
		}
	}
	return true
}

// methodNamesHold reports whether the verdict compares the name of each exported method declared on of's type, and that
// they are all: a list no line writes is none, though of has no method to miss.
func (compared *comparison) methodNamesHold(of *types.TypeName) bool {
	named, isNamed := of.Type().(*types.Named)
	if !isNamed || !compared.has(readKey{kind: writtenMethodNames, object: of}) {
		return false
	}
	for method := range named.Methods() {
		if method.Exported() && !compared.has(readKey{kind: writtenMethodName, object: method}) {
			return false
		}
	}
	return true
}

// methodSetHolds reports whether the verdict compares the method set of of and of a pointer to it: written whole, or
// as every method it declares and the same of each type it embeds.
//
// Mutates: seen gains each type asked about
func (compared *comparison) methodSetHolds(of *types.TypeName, seen map[*types.TypeName]bool) bool {
	if seen[of] || compared.methodSetIsWritten(of) {
		return true
	}
	seen[of] = true
	if !compared.methodsHold(of) || !compared.contentHolds(of) {
		return false
	}
	for _, embedded := range embeddedIn(of.Type().Underlying()) {
		if !compared.aliasesHold(embedded) || !compared.methodSetHolds(embedded.of, seen) {
			return false
		}
	}
	return true
}

// promotedHolds reports whether the verdict compares every field and name a lookup in of finds in, or is stopped by
// at, the types it embeds, at any depth: of each, its kind, each field an importer may select or select through, and
// the names of its methods, since one of either hides a deeper one and two at one depth are none.
//
// Mutates: seen gains each type asked about
func (compared *comparison) promotedHolds(of *types.TypeName, seen map[*types.TypeName]bool) bool {
	if seen[of] {
		return true
	}
	seen[of] = true
	for _, embedded := range embeddedIn(of.Type().Underlying()) {
		if !compared.aliasesHold(embedded) || !compared.selectableHolds(embedded.of) ||
			!compared.promotedHolds(embedded.of, seen) {
			return false
		}
	}
	return true
}

// selectableHolds reports whether the verdict compares every name of an importer may select in it.
func (compared *comparison) selectableHolds(of *types.TypeName) bool {
	hasMethodNames := compared.methodNamesHold(of) || compared.methodsHold(of) || compared.methodSetIsWritten(of)
	if !hasMethodNames || !compared.has(readKey{kind: kindUnderlying, of: of}) {
		return false
	}
	structure, isStruct := of.Type().Underlying().(*types.Struct)
	switch {
	// An interface's methods are what it holds, and none is declared on it.
	case types.IsInterface(of.Type()):
		return compared.contentHolds(of)
	case !isStruct || compared.contentHolds(of):
		return true
	}
	for field := range structure.Fields() {
		if (field.Exported() || field.Embedded()) && !compared.has(readKey{kind: writtenObject, object: field}) {
			return false
		}
	}
	return true
}

// aliasesHold reports whether the verdict compares what each alias embedded is embedded by stands for.
func (compared *comparison) aliasesHold(embedded embeddedType) bool {
	return !slices.ContainsFunc(embedded.by, func(alias *types.TypeName) bool {
		return !compared.has(readKey{kind: kindAlias, of: alias})
	})
}

// embeddedType is a type another embeds, as its package declares it, and the aliases it is named by there.
type embeddedType struct {
	of *types.TypeName
	by []*types.TypeName
}

// embeddedIn are the named types under, an underlying type, embeds itself, but the universe's.
func embeddedIn(under types.Type) []embeddedType {
	var written []types.Type
	switch composite := under.(type) {
	case *types.Struct:
		for field := range composite.Fields() {
			if field.Embedded() {
				written = append(written, field.Type())
			}
		}
	case *types.Interface:
		written = slices.Collect(composite.EmbeddedTypes())
	}
	var found []embeddedType
	for _, each := range written {
		var embedded embeddedType
		for {
			if alias, isAlias := each.(*types.Alias); isAlias {
				if alias.Obj().Pkg() != nil {
					embedded.by = append(embedded.by, alias.Origin().Obj())
				}
				each = alias.Rhs()
				continue
			}
			pointer, isPointer := each.(*types.Pointer)
			if !isPointer {
				break
			}
			each = pointer.Elem()
		}
		if named, isNamed := each.(*types.Named); isNamed && named.Obj().Pkg() != nil {
			embedded.of = named.Origin().Obj()
			found = append(found, embedded)
		}
	}
	return found
}
