package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * readonlyViewArguments are the default library's functions whose parameter counts as a readonly view of what
 * it is given (Adamic's amended ruling (a) on #m9vy9pw), keyed by the name libraryFunction answers, each with the
 * position of the argument it only reads. The list is closed: a function joins it only with the reason it never
 * writes that argument nor hands it to code that does, and a getter or iterator the argument carries is the
 * program's own code, judged where it is written.
 */
var readonlyViewArguments = map[string]int{
	// EnumerableOwnProperties (ECMA-262, Object.values): reads the argument's own keys and values into a new array.
	"ObjectConstructor.values": 0,
	// EnumerableOwnProperties (ECMA-262, Object.entries): reads the argument's own keys and values into new pairs.
	"ObjectConstructor.entries": 0,
	// EnumerableOwnProperties (ECMA-262, Object.keys): reads the argument's own keys into a new array.
	"ObjectConstructor.keys": 0,
	// ECMA-262, Object.fromEntries: iterates the argument and reads each entry, writing only the new object it returns.
	"ObjectConstructor.fromEntries": 0,
	// ECMA-262, Object.getOwnPropertyNames: reads the argument's own string keys into a new array.
	"ObjectConstructor.getOwnPropertyNames": 0,
	// ECMA-262, JSON.stringify: reads the value's keys and values into a string. The value's own toJSON and the
	// replacer, the only code it hands the value to, are functions judged by their own types where they are written.
	"JSON.stringify": 0,
	// WebAssembly JS API, "read the imports": Get(importObject, moduleName), then Get on that for each import's
	// name, and nothing written. The import object is the second argument.
	"WebAssembly.instantiate": 1,
}

// readonlyViewNames are the bare names of readonlyViewArguments' functions, the gate libraryFunction reads
// before it resolves a callee.
var readonlyViewNames = func() []string {
	names := make([]string, 0, len(readonlyViewArguments))
	for function := range readonlyViewArguments {
		names = append(names, function[strings.LastIndex(function, ".")+1:])
	}
	return names
}()

// isReadonlyViewArgument is an argument a listed function only reads: the call's callee resolves to the
// default library's own declaration of an entry in readonlyViewArguments (libraryFunction, by symbol, so a
// program's own `values` is none), and the argument stands at the position the entry names.
func isReadonlyViewArgument(typeChecker *checker.Checker, program rule.Program, argument *ast.Node) bool {
	call := argument.Parent
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	index := slices.Index(call.Arguments(), argument)
	if index < 0 {
		return false
	}
	position, listed := readonlyViewArguments[libraryFunction(
		typeChecker,
		program,
		call.AsCallExpression().Expression,
		readonlyViewNames,
	)]
	return listed && position == index
}
