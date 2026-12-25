package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// An Api is an entity's functions, or a group's, each under a key its name and address are worked out from:
//
//	export const OrderApi = Api.fromEntity(OrderEntitySchema, {
//	    Read: Api.read({ ... }),
//	    Refund: Api.fromEntity(RefundEntitySchema, { Create: Api.write({ ... }) }),
//	});
//
// nexus/consistency-require-api-key-name and nexus/consistency-no-uppercase-initialism both judge those keys, so what
// an Api is, and what a key of one holds, is read here once.
//
// The object's own type can't say it is an Api's, since `fromEntity` returns the object it was handed. So an Api is
// told by the call, and a function by its class, each by where Nexus declares it, as the program's `paths` map its
// module. No file is looked up to know it, so a rule asking reads the compiler options alone.

// apiModule is the module Nexus declares fromEntity and group in, as every file imports it.
const apiModule = "@nexus/source/api/Api"

// apiMakers are the functions of apiModule that take an Api's keys, an object, as their second argument. A third says
// where the Api is placed, `{ within: 'Chat' }`, and holds no key.
var apiMakers = []string{"fromEntity", "group"}

// apiMakerAliasDepth bounds the walk along a callee's aliases, so a chain the checker can't break still ends.
const apiMakerAliasDepth = 16

// apiFunctionKind is what a key of an Api holds.
type apiFunctionKind int

const (
	// apiHoldsNoFunction is anything but a function: an Api nested in this one, or a value whose type says nothing.
	apiHoldsNoFunction apiFunctionKind = iota
	// apiHoldsRead is a function that only reads.
	apiHoldsRead
	// apiHoldsWrite is a function that changes something.
	apiHoldsWrite
)

// apiFunctionClasses are Nexus's function classes, each declared in the module of its own name.
var apiFunctionClasses = map[string]apiFunctionKind{
	"ApiReadFunction":        apiHoldsRead,
	"ApiReadStreamFunction":  apiHoldsRead,
	"ApiWriteFunction":       apiHoldsWrite,
	"ApiWriteStreamFunction": apiHoldsWrite,
}

// apiFunctionClassFolder is where those modules are, before each one's name.
const apiFunctionClassFolder = "@nexus/source/api/"

// apiKey is one key of an Api: the node that spells it, and its text.
type apiKey struct {
	name *ast.Node
	text string
	// member is the property the key is of.
	member *ast.Node
}

// apiKeysOf is the keys of the Api a call makes, in order, and none when it makes none.
func apiKeysOf(typeChecker *checker.Checker, program rule.Program, call *ast.Node) []apiKey {
	object := keysObjectOf(call)
	if object == nil || !isApiMaker(typeChecker, program, call.Expression()) {
		return nil
	}
	return spelledKeysOf(object, func(string) bool { return true })
}

// keysObjectOf is the object literal a call hands over where an Api's keys go, or nil. Parentheses, `as const`, any
// other `as` and `satisfies` leave the object as it is, so it is read through them, in any order. An object made
// elsewhere and handed over by its name is not read. It is syntax alone, so nearly every call is answered before the
// checker is asked whose the callee is.
func keysObjectOf(call *ast.Node) *ast.Node {
	arguments := call.Arguments()
	if len(arguments) < 2 {
		return nil
	}
	object := ast.SkipOuterExpressions(arguments[1], ast.OEKParentheses|ast.OEKAssertions)
	if object.Kind != ast.KindObjectLiteralExpression {
		return nil
	}
	return object
}

// spelledKeysOf is an object literal's keys whose text isWanted accepts, in order. A key the source doesn't spell,
// computed from a value or brought in by a spread, isn't among them.
func spelledKeysOf(object *ast.Node, isWanted func(text string) bool) []apiKey {
	var keys []apiKey
	for _, member := range object.Properties() {
		if member.Name() == nil {
			continue
		}
		if text, isSpelled := ast.TryGetTextOfPropertyName(member.Name()); isSpelled && isWanted(text) {
			keys = append(keys, apiKey{name: member.Name(), text: text, member: member})
		}
	}
	return keys
}

// isApiMaker reports whether a call's callee is Nexus's fromEntity or group, under whatever name the file has it. What
// counts is what apiModule exports under those names, wherever the function is written, so each alias on the way from
// the callee is asked before it is followed.
func isApiMaker(typeChecker *checker.Checker, program rule.Program, callee *ast.Node) bool {
	symbol := typeChecker.GetSymbolAtLocation(ast.SkipParentheses(callee))
	for range apiMakerAliasDepth {
		switch {
		case symbol == nil:
			return false
		case slices.Contains(apiMakers, symbol.Name()) && isDeclaredInModule(program, apiModule, symbol):
			return true
		case symbol.Flags()&ast.SymbolFlagsAlias == 0:
			return false
		}
		symbol = checker.CheckerGetImmediateAliasedSymbol(typeChecker, symbol)
	}
	return false
}

// apiFunctionKindOf is what a key holds, by the class of its value, wherever that value was made: `Api.write({ ... })`
// in place, a const of another file, or a class of the project's own that extends one of Nexus's.
func apiFunctionKindOf(typeChecker *checker.Checker, program rule.Program, key apiKey) apiFunctionKind {
	var value *ast.Node
	switch key.member.Kind {
	case ast.KindPropertyAssignment:
		value = key.member.Initializer()
	case ast.KindShorthandPropertyAssignment:
		// A shorthand key, `{ Read }`, is its own value.
		value = key.name
	default:
		// A method or an accessor makes its value anew at each read, which no function of an Api's does.
		return apiHoldsNoFunction
	}
	valueType := typeChecker.GetTypeAtLocation(value)
	if valueType == nil {
		return apiHoldsNoFunction
	}
	class := valueType.Symbol()
	for depth := 0; class != nil && depth < apiFunctionBaseDepth; depth++ {
		if kind, isNamed := apiFunctionClasses[class.Name()]; isNamed &&
			isDeclaredInModule(program, apiFunctionClassFolder+class.Name(), class) {
			return kind
		}
		class = extendedClass(typeChecker, class)
	}
	return apiHoldsNoFunction
}

// isDeclaredInModule reports whether any of a symbol's declarations is in the file the program's `paths` map a module's
// name to.
func isDeclaredInModule(program rule.Program, module string, symbol *ast.Symbol) bool {
	return slices.ContainsFunc(symbol.Declarations(), func(declaration *ast.Node) bool {
		return mapped_module.IsDeclaredIn(program, module, declaration)
	})
}

// extendedClass is the class another extends, resolved by symbol through any alias, or nil.
func extendedClass(typeChecker *checker.Checker, class *ast.Symbol) *ast.Symbol {
	for _, declaration := range class.Declarations() {
		if declaration.Kind != ast.KindClassDeclaration && declaration.Kind != ast.KindClassExpression {
			continue
		}
		base := ast.GetClassExtendsHeritageElement(declaration)
		if base == nil {
			return nil
		}
		symbol := typeChecker.GetSymbolAtLocation(base.AsExpressionWithTypeArguments().Expression)
		if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			symbol = checker.SkipAlias(symbol, typeChecker)
		}
		return symbol
	}
	return nil
}
