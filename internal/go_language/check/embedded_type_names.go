package check

import (
	"go/types"
	"slices"
)

// embeddedTypeNames are every named type walked is or embeds, at any depth, through pointers, aliases, the embedded
// fields of structs and the embedded types of interfaces, and every alias on the way, each once, in the order the walk
// meets them, a named type as its generic declares it.
func embeddedTypeNames(walked types.Type) []*types.TypeName {
	var typeNames []*types.TypeName
	seen := map[types.Type]bool{}
	add := func(typeName *types.TypeName) {
		if !slices.Contains(typeNames, typeName) {
			typeNames = append(typeNames, typeName)
		}
	}
	var walk func(walked types.Type)
	walk = func(walked types.Type) {
		if seen[walked] {
			return
		}
		seen[walked] = true
		switch current := walked.(type) {
		case *types.Alias:
			add(current.Obj())
			walk(current.Rhs())
		case *types.Pointer:
			walk(current.Elem())
		case *types.Named:
			add(current.Origin().Obj())
			// As its generic declares it: what an instance embeds is named there, and one that embeds a larger instance
			// of itself would never end.
			walk(current.Origin().Underlying())
		case *types.Struct:
			for field := range current.Fields() {
				if field.Embedded() {
					walk(field.Type())
				}
			}
		case *types.Interface:
			for embedded := range current.EmbeddedTypes() {
				walk(embedded)
			}
		case *types.Union:
			for index := range current.Len() {
				walk(current.Term(index).Type())
			}
		}
	}
	walk(walked)
	return typeNames
}
