package intermediate_representation

import "go/types"

// sameSpelling is whether left and right are spelled the same: they are one type, or one kind of pointer, slice, array,
// map or channel, or instances of one alias or one named type, whose parts are spelled the same.
//
// So an alias isn't spelled as the type it stands for is, whatever its name, nor byte as uint8. A struct, function or
// interface type written out holds fields, parameters or methods of its own, each with a position, so each one written
// is a spelling of its own, and nothing a rule reads of two types spelled the same tells them apart. Types spelled the
// same are identical.
func sameSpelling(left, right types.Type) bool {
	if left == right {
		return true
	}
	switch typed := left.(type) {
	case *types.Pointer:
		other, isPointer := right.(*types.Pointer)
		return isPointer && sameSpelling(typed.Elem(), other.Elem())
	case *types.Slice:
		other, isSlice := right.(*types.Slice)
		return isSlice && sameSpelling(typed.Elem(), other.Elem())
	case *types.Array:
		other, isArray := right.(*types.Array)
		return isArray && typed.Len() == other.Len() && sameSpelling(typed.Elem(), other.Elem())
	case *types.Map:
		other, isMap := right.(*types.Map)
		return isMap && sameSpelling(typed.Key(), other.Key()) && sameSpelling(typed.Elem(), other.Elem())
	case *types.Chan:
		other, isChannel := right.(*types.Chan)
		return isChannel && typed.Dir() == other.Dir() && sameSpelling(typed.Elem(), other.Elem())
	case *types.Alias:
		other, isAlias := right.(*types.Alias)
		return isAlias && typed.Origin() == other.Origin() && sameSpellings(typed.TypeArgs(), other.TypeArgs())
	case *types.Named:
		other, isNamed := right.(*types.Named)
		return isNamed && typed.Origin() == other.Origin() && sameSpellings(typed.TypeArgs(), other.TypeArgs())
	}
	return false
}

// sameSpellings is whether left and right hold as many types, each spelled the same.
func sameSpellings(left, right *types.TypeList) bool {
	if left.Len() != right.Len() {
		return false
	}
	for index := range left.Len() {
		if !sameSpelling(left.At(index), right.At(index)) {
			return false
		}
	}
	return true
}
