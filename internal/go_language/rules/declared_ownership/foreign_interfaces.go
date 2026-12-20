package declared_ownership

import (
	"go/types"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// ForeignInterfaces are the interfaces of every package in this package's import graph, and the predeclared error,
// by the names of their methods. A method whose receiver implements one of them is named by that interface, and a
// rename would stop it implementing it. The index is built the first time a rule asks of a method, since a package
// whose names its rules find nothing in never needs it.
//
// An interface is seen when its package is in this package's import graph, so a method fixed by an interface of a
// package nothing here imports, such as a MarshalJSON in a package that never imports encoding/json, is judged as
// ours.
type ForeignInterfaces struct {
	// current is the package whose methods are judged, where the walk through the imports starts.
	current *types.Package
	// reads is the reads of current, which each question Fixes answers is recorded in, nil when the run records none:
	// the answer depends on every interface of the import closure, which no type read of current holds (#b2t9xmf).
	reads *build_reads.Reads
	// rule is the name the asking rule was registered under, which each question names.
	rule string
	// lookup is the asking rule's own scope question, which build asks of each imported package.
	lookup   Lookup
	byMethod map[string][]indexedInterface
	// genericByMethod holds the generic interfaces apart, since one is implemented only through an instantiation
	// whose type arguments the rule cannot know, and so is matched by shape rather than by types.Implements.
	genericByMethod map[string][]indexedInterface
}

// NewForeignInterfaces is the index for the context's package, recording each question in its reads under the
// context's rule and reading each imported package's scope through lookup, the rule's own. Each rule holds its own,
// so each question is recorded under the rule whose finding hangs on it.
func NewForeignInterfaces(context *rule.Context, lookup Lookup) *ForeignInterfaces {
	return &ForeignInterfaces{
		current: context.Package,
		reads:   context.Reads(),
		rule:    context.RuleName(),
		lookup:  lookup,
	}
}

// indexedInterface is one interface of the index, and the name that declares it, which a recorded answer names.
type indexedInterface struct {
	declared      *types.TypeName
	interfaceType *types.Interface
}

// Fixes is whether an interface of another package names method: the method's receiver type implements an interface
// declared outside this package that has a method of the same name, which implementing it makes the same signature.
// The question and its answer, the interface that fixes the name or none, are recorded in the reads.
func (interfaces *ForeignInterfaces) Fixes(method *types.Func) bool {
	fixedBy := interfaces.fixedBy(method)
	interfaces.reads.AddLookup(build_reads.Lookup{
		Query:   build_reads.QueryInterface,
		Name:    method.Name(),
		Subject: method,
		Found:   fixedBy != nil,
		Answer:  fixedBy,
		Rule:    interfaces.rule,
	})
	return fixedBy != nil
}

// fixedBy is the name of the first interface of another package that fixes method's name (see Fixes), nil when none
// does.
func (interfaces *ForeignInterfaces) fixedBy(method *types.Func) *types.TypeName {
	if interfaces.byMethod == nil {
		interfaces.build()
	}
	implementer := implementerOf(method)
	for _, candidate := range interfaces.byMethod[method.Name()] {
		if types.Implements(implementer, candidate.interfaceType) {
			return candidate.declared
		}
	}
	for _, candidate := range interfaces.genericByMethod[method.Name()] {
		if implementsInShape(implementer, candidate.interfaceType) {
			return candidate.declared
		}
	}
	return nil
}

// build indexes the interfaces of every package reachable through the imports, this package's own excepted: an
// interface declared here is ours, and its methods and their implementations are judged together.
func (interfaces *ForeignInterfaces) build() {
	interfaces.byMethod = map[string][]indexedInterface{}
	interfaces.genericByMethod = map[string][]indexedInterface{}
	// The predeclared error belongs to no package, and fixes Error on every error type.
	if predeclared, isTypeName := types.Universe.Lookup("error").(*types.TypeName); isTypeName {
		interfaces.add(predeclared)
	}
	visited := map[*types.Package]bool{interfaces.current: true}
	pending := []*types.Package{interfaces.current}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, imported := range current.Imports() {
			if visited[imported] {
				continue
			}
			visited[imported] = true
			pending = append(pending, imported)
			for _, name := range imported.Scope().Names() {
				if typeName, isTypeName := interfaces.lookup(imported, name).(*types.TypeName); isTypeName {
					interfaces.add(typeName)
				}
			}
		}
	}
}

// add indexes the type declared names under each of its methods' names when it is an interface a type can implement,
// which a constraint is not: only type parameters satisfy one. A generic interface goes to its own index.
func (interfaces *ForeignInterfaces) add(declared *types.TypeName) {
	interfaceType, isInterface := declared.Type().Underlying().(*types.Interface)
	if !isInterface || !interfaceType.IsMethodSet() {
		return
	}
	index := interfaces.byMethod
	if named, isNamed := types.Unalias(declared.Type()).(*types.Named); isNamed && named.TypeParams().Len() > 0 {
		index = interfaces.genericByMethod
	}
	for methodIndex := range interfaceType.NumMethods() {
		methodName := interfaceType.Method(methodIndex).Name()
		indexed := indexedInterface{declared: declared, interfaceType: interfaceType}
		index[methodName] = append(index[methodName], indexed)
	}
}

// implementsInShape is whether implementer has every method of the generic interface candidate with as many
// parameters and results, and the same variadic ending. Some instantiation may then be what implementer implements,
// so its names are left to that interface: a finding there could be a rename that breaks the implementation, and
// silence on a near miss costs only a finding.
func implementsInShape(implementer types.Type, candidate *types.Interface) bool {
	for index := range candidate.NumMethods() {
		wanted := candidate.Method(index)
		object, _, _ := types.LookupFieldOrMethod(implementer, true, wanted.Pkg(), wanted.Name())
		found, isFunction := object.(*types.Func)
		if !isFunction {
			return false
		}
		if found.Signature().Params().Len() != wanted.Signature().Params().Len() ||
			found.Signature().Results().Len() != wanted.Signature().Results().Len() ||
			found.Signature().Variadic() != wanted.Signature().Variadic() {
			return false
		}
	}
	return true
}

// implementerOf is the type whose method set holds method: an interface type for a method an interface declares,
// and otherwise a pointer to the receiver's type, whose method set holds both value and pointer methods.
func implementerOf(method *types.Func) types.Type {
	receiverType := method.Signature().Recv().Type()
	if pointer, isPointer := types.Unalias(receiverType).(*types.Pointer); isPointer {
		receiverType = pointer.Elem()
	}
	if types.IsInterface(receiverType) {
		return receiverType
	}
	return types.NewPointer(receiverType)
}
