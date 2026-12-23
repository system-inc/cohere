package intermediate_representation

import (
	"fmt"
	"go/types"
	"sync"

	"honnef.co/go/tools/go/types/typeutil"
)

// canonizer keeps one list of type arguments, and one instance of a generic named type, for each way a program spells
// them (sameSpelling), so that calls written alike share an instance. Thread-safe.
//
// go/ir keeps one for each set of identical types, spelled as whichever function it built first spelled it, and hands
// it to every function that spells it otherwise. A rule that reads the spelling, as one comparing with byte or
// printing a type does, would then answer for one function by the order all of them were built in, which moves from
// run to run in a package built side by side.
type canonizer struct {
	mutex     sync.Mutex
	lists     typeListMap
	instances map[namedInstance]*types.Named
}

// namedInstance is a generic named type and the type arguments it is instantiated with, as List gives them.
type namedInstance struct {
	origin    *types.Named
	arguments *typeList
}

// List returns the one list that stands for every list spelled as ts is.
// Representative of the empty list is nil.
func (canonizer *canonizer) List(ts []types.Type) *typeList {
	if len(ts) == 0 {
		return nil
	}

	canonizer.mutex.Lock()
	defer canonizer.mutex.Unlock()
	return canonizer.lists.rep(ts)
}

// Named returns the one instance of origin that stands for every instance with type arguments spelled as targs are.
func (canonizer *canonizer) Named(origin *types.Named, targs []types.Type) *types.Named {
	key := namedInstance{origin: origin, arguments: canonizer.List(targs)}

	canonizer.mutex.Lock()
	defer canonizer.mutex.Unlock()
	if known, isKnown := canonizer.instances[key]; isKnown {
		return known
	}
	instance, instantiateError := types.Instantiate(nil, origin, targs, false)
	if instantiateError != nil {
		// Invariant: with validate false, go/types documents that Instantiate never returns an error.
		panic(instantiateError)
	}
	named, isNamed := instance.(*types.Named)
	if !isNamed {
		// Invariant: types.Instantiate gives an instance of the kind it is given.
		panic(fmt.Sprintf("Named: instance %s of %s is not a named type", instance, origin))
	}
	if canonizer.instances == nil {
		canonizer.instances = make(map[namedInstance]*types.Named)
	}
	canonizer.instances[key] = named
	return named
}

// instantiateMethod instantiates `function` with targs, and gives every caller that spells them alike one method.
func (canonizer *canonizer) instantiateMethod(function *types.Func, targs []types.Type) *types.Func {
	receiverType := methodReceiverType(function)
	if pointer, ok := types.Unalias(receiverType).(*types.Pointer); ok {
		receiverType = pointer.Elem()
	}
	named, isNamed := types.Unalias(receiverType).(*types.Named)
	if !isNamed {
		// Invariant: callers instantiate only a method with receiver type arguments, which is declared on a generic
		// named type, so its receiver is that type or a pointer to it.
		panic(fmt.Sprintf("instantiateMethod: %s has receiver %s, not a named type", function, receiverType))
	}
	rep := canonizer.Named(named.Origin(), targs)
	object, _, _ := types.LookupFieldOrMethod(rep, true, function.Pkg(), function.Name())
	method, isMethod := object.(*types.Func)
	if !isMethod {
		// Invariant: an instance of a named type has every method of its origin, function among them.
		panic(fmt.Sprintf("instantiateMethod: %s has no method %s", rep, function.Name()))
	}
	return method
}

func newCanonizer() *canonizer {
	canonizer := &canonizer{}
	canonizer.lists.hasher = typeutil.MakeHasher()
	return canonizer
}
