package type_expansion

import "go/types"

// mentionsAny reports whether typed writes any of parameters.
func mentionsAny(typed types.Type, parameters map[*types.TypeParam]bool) bool {
	mentions := false
	eachWritten(typed, func(written types.Type) {
		if named, isParameter := written.(*types.TypeParam); isParameter && parameters[named] {
			mentions = true
		}
	})
	return mentions
}

// eachWritten hands visit typed and every type written in it, a named type's arguments among them and never what its
// declaration holds, so it ends: a type is written in finitely many words.
func eachWritten(typed types.Type, visit func(written types.Type)) {
	written := types.Unalias(typed)
	visit(written)
	switch typed := written.(type) {
	case *types.Named:
		for index := range typed.TypeArgs().Len() {
			eachWritten(typed.TypeArgs().At(index), visit)
		}
	case *types.Pointer:
		eachWritten(typed.Elem(), visit)
	case *types.Slice:
		eachWritten(typed.Elem(), visit)
	case *types.Array:
		eachWritten(typed.Elem(), visit)
	case *types.Map:
		eachWritten(typed.Key(), visit)
		eachWritten(typed.Elem(), visit)
	case *types.Chan:
		eachWritten(typed.Elem(), visit)
	case *types.Signature:
		// A method writes the constraints of its own type parameters beside them, and the walk enters those too.
		for own := range typed.TypeParams().TypeParams() {
			eachWritten(own.Constraint(), visit)
		}
		eachWritten(typed.Params(), visit)
		eachWritten(typed.Results(), visit)
	case *types.Tuple:
		for index := range typed.Len() {
			eachWritten(typed.At(index).Type(), visit)
		}
	case *types.Struct:
		for index := range typed.NumFields() {
			eachWritten(typed.Field(index).Type(), visit)
		}
	case *types.Interface:
		for index := range typed.NumExplicitMethods() {
			eachWritten(typed.ExplicitMethod(index).Type(), visit)
		}
		for index := range typed.NumEmbeddeds() {
			eachWritten(typed.EmbeddedType(index), visit)
		}
	case *types.Union:
		for index := range typed.Len() {
			eachWritten(typed.Term(index).Type(), visit)
		}
	default:
		// A basic type and a type parameter are written whole.
	}
}
