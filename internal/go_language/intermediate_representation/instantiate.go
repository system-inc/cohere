// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package intermediate_representation

import (
	"fmt"
	"go/types"
	"sync"
)

// A generic records information about a generic origin function,
// including a cache of existing instantiations.
type generic struct {
	instancesMutex sync.Mutex
	instances      map[*typeList]*Function // an instance for each spelling of its type arguments (sameSpelling).
}

// createInstance returns the instantiation of generic function fn using targs.
// If fn is a method on a generic type, fn's receiver type will be instantiated
// using rtargs.
//
// Requires fn.generic.instancesMu.
func createInstance(function *Function, rtargs, targs []types.Type) *Function {
	program := function.Program

	// Compute signature.
	var signature *types.Signature
	var object *types.Func
	if receiver := function.Signature.Recv(); receiver != nil {
		// method, len(rtargs) > 0 || len(targs) > 0
		if len(rtargs) > 0 {
			// possibly generic method on generic type
			object = program.canon.instantiateMethod(function.object, rtargs)
		} else {
			// generic method on non-generic type
			object = function.object // instantiation does not exist yet
		}
		if len(targs) > 0 {
			// generic method
			instSignature, instantiateError := types.Instantiate(nil, object.Signature(), targs, false)
			if instantiateError != nil {
				// Invariant: types.Instantiate returns an error only when it validates, and this call does not.
				panic(instantiateError)
			}
			instance, ok := instSignature.(*types.Signature)
			if !ok {
				// Invariant: types.Instantiate of a *types.Signature returns a *types.Signature.
				panic("Instantiate of a Signature returned a non-signature")
			}
			signature = instance
		} else {
			// non-generic method on generic type
			signature = object.Signature()
		}
	} else {
		// function, len(rtargs) == 0 && len(targs) > 0
		instSignature, instantiateError := types.Instantiate(nil, function.Signature, targs, false)
		if instantiateError != nil {
			// Invariant: types.Instantiate returns an error only when it validates, and this call does not.
			panic(instantiateError)
		}
		instance, ok := instSignature.(*types.Signature)
		if !ok {
			// Invariant: types.Instantiate of a *types.Signature returns a *types.Signature.
			panic("Instantiate of a Signature returned a non-signature")
		}
		object = function.object // instantiation does not exist yet
		// The signature is the instance's own. go/ir shares one among all identical signatures, another function's
		// among them, with that one's parameter names, positions and spelling.
		signature = instance
	}

	// Always a wrapper. go/ir builds an instance from the generic body with its type arguments
	// substituted when its InstantiateGenerics mode is set; ours builds generic bodies in generic
	// form only, as go/ir does without that mode.
	synthetic := fmt.Sprintf("instantiation wrapper of %s", function.Name())
	build := (*builder).buildInstantiationWrapper

	name := function.Name()
	if len(targs) > 0 {
		// Named from its type arguments unaliased (unalias.go), so instances alike but for an alias have
		// one name. go/ir names the one it keeps for them all from the call that made it first, which follows its
		// build order (#6pt3bt8).
		name = fmt.Sprintf("%s%s", name, targstr(unaliasEach(targs))) // may not be unique
	}

	/* generic instance or instantiation wrapper */
	ret := &Function{
		name:            name,
		object:          object,
		Signature:       signature,
		Synthetic:       synthetic,
		syntax:          function.syntax,          // \
		typeInformation: function.typeInformation, //  } empty for non-created packages
		goversion:       function.goversion,       // /
		build:           build,
		topLevelOrigin:  function,
		position:        object.Pos(),
		Package:         nil,
		Program:         function.Program,
		recvtypeparams:  function.recvtypeparams, // share with origin
		recvtypeargs:    rtargs,
		typeparams:      function.typeparams, // share with origin
		typeargs:        targs,
	}
	return ret
}
