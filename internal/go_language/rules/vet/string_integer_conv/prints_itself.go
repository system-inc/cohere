package string_integer_conv

import (
	"go/token"
	"go/types"
)

// printsItself is whether fmt.Sprintf prints a value of candidate through its own method, not as a number, for the %d
// verb the decimal fix uses: fmt's handleMethods calls a fmt.Formatter's Format for every verb, and an error's Error or
// a fmt.Stringer's String only for a verb that prints a string, %v, %s, %x, %X or %q, so for %d those two are not asked
// about, nor GoString, which serves only %#v. A type parameter has the methods of its constraint. The interface is
// built with go/types, so the port imports nothing of fmt's to name it, and the method answers only where its
// signature is the one fmt calls.
func printsItself(candidate types.Type) bool {
	formatter := formatterInterfaceFor(candidate)
	return formatter != nil && types.Implements(candidate, formatter)
}

// formatterInterfaceFor is `interface{ Format(fmt.State, rune) }`, fmt.Formatter's method set, built with the
// fmt.State that candidate's Format method takes first, and nil where candidate has no Format method taking one. fmt's
// State is a type of fmt's own, which only a package that imports fmt can name, so it is taken from the method that
// names it: the type named State declared in the package whose path is fmt.
func formatterInterfaceFor(candidate types.Type) *types.Interface {
	object, _, _ := types.LookupFieldOrMethod(candidate, false, nil, "Format")
	method, isMethod := object.(*types.Func)
	if !isMethod || method.Signature().Params().Len() == 0 {
		return nil
	}
	state, isNamed := types.Unalias(method.Signature().Params().At(0).Type()).(*types.Named)
	if !isNamed || state.Obj().Pkg() == nil || state.Obj().Pkg().Path() != "fmt" || state.Obj().Name() != "State" {
		return nil
	}
	return types.NewInterfaceType([]*types.Func{
		types.NewFunc(token.NoPos, nil, "Format", types.NewSignatureType(nil, nil, nil, types.NewTuple(
			types.NewVar(token.NoPos, nil, "", state), types.NewVar(token.NoPos, nil, "", types.Typ[types.Rune]),
		), nil, false)),
	}, nil).Complete()
}
