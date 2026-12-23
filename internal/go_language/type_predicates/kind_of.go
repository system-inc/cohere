package type_predicates

import "go/types"

// KindOf is the kind of an underlying type, as a use of a type's name reads it and Observe writes it of another
// package's hidden field, a basic type's by which basic type it is: SA5008 judges a `json` tag's `string` option by the
// basic kind a field's pointer points to, through the pointed type's name alone.
func KindOf(underlying types.Type) string {
	switch underlying := underlying.(type) {
	case *types.Basic:
		return "basic " + underlying.Name()
	case *types.Pointer:
		return "pointer"
	case *types.Array:
		return "array"
	case *types.Slice:
		return "slice"
	case *types.Map:
		return "map"
	case *types.Chan:
		return "channel"
	case *types.Struct:
		return "struct"
	case *types.Signature:
		return "function"
	case *types.Interface:
		return "interface"
	default:
		return "other"
	}
}
