package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// spreadWrites is what an object literal's members before a spread can write, as their types say it: the keys of
// its fields and of every earlier spread operand's type, the index signatures those types have, and whether one of
// them writes keys no later type can be shown to declare. adamic/single-spread judges a later spread of a value
// against it (judgeLaterSpread).
type spreadWrites struct {
	keys    []string
	indexes []*checker.IndexInfo

	// anything is a member whose keys are unknown: a field with a computed name, or a spread of `any` or `unknown`,
	// or of a type that is or holds a type parameter, whose instantiation may declare keys its constraint doesn't.
	anything bool
}

// field records a field's key, or that its name can't be known without evaluating it.
func (written *spreadWrites) field(member *ast.Node) {
	key := ast.GetPropertyNameForPropertyNameNode(member.Name())
	if key == ast.InternalSymbolNameMissing {
		written.anything = true
		return
	}
	written.keys = append(written.keys, key)
}

// spread records what a spread operand can write, read from its type: in every member of a union, since a value
// of the union is a value of one of them, every key the member declares, and its index signatures. A `null` or
// `undefined` member writes nothing.
func (written *spreadWrites) spread(typeChecker *checker.Checker, expression *ast.Node) {
	written.spreadType(typeChecker, typeChecker.GetTypeAtLocation(expression))
}

// spreadType records what a value of spreadType can write, as spread reads an operand's type.
func (written *spreadWrites) spreadType(typeChecker *checker.Checker, spreadType *checker.Type) {
	for part := range type_checking.UnionTypePartsSequence(spreadType) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		if part.Flags()&checker.TypeFlagsAnyOrUnknown != 0 || holdsTypeParameter(part) {
			written.anything = true
			continue
		}
		apparent := checker.CheckerGetApparentType(typeChecker, part)
		for _, property := range typeChecker.GetPropertiesOfType(apparent) {
			written.keys = append(written.keys, property.Name())
		}
		written.indexes = append(written.indexes, typeChecker.GetIndexInfosOfType(apparent)...)
	}
}
