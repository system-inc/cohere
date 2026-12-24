package unread_value

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

var pureStringMethods = map[string]bool{
	"at": true, "charAt": true, "charCodeAt": true, "codePointAt": true, "concat": true, "endsWith": true,
	"includes": true, "indexOf": true, "isWellFormed": true, "lastIndexOf": true, "match": true,
	"matchAll": true, "padEnd": true, "padStart": true, "replace": true, "replaceAll": true, "search": true,
	"slice": true, "split": true, "startsWith": true, "substr": true, "substring": true,
	"toLocaleLowerCase": true, "toLocaleUpperCase": true, "toLowerCase": true, "toString": true,
	"toUpperCase": true, "toWellFormed": true, "trim": true, "trimEnd": true, "trimLeft": true,
	"trimRight": true, "trimStart": true, "valueOf": true,
}

var pureArrayMethods = map[string]bool{
	"at": true, "concat": true, "entries": true, "flat": true, "includes": true, "indexOf": true, "join": true,
	"keys": true, "lastIndexOf": true, "slice": true, "toReversed": true, "toSorted": true, "toSpliced": true,
	"values": true, "with": true,
}

// pureMethods are the side-effect-free methods by the default library interface that declares them.
var pureMethods = map[string]map[string]bool{
	"String":        pureStringMethods,
	"Array":         pureArrayMethods,
	"ReadonlyArray": pureArrayMethods,
}

// IsPureLibraryCall is whether expression calls a method of the default library's String or Array whose only effect is
// its result, `name.trim()` or `list.concat(more)`, handing it no function that could have one. It is what
// `correctness-no-discarded-pure-result` reports of a statement, and that rule's comment says which methods and why.
func IsPureLibraryCall(ruleContext rule.Context, program rule.Program, expression *ast.Node) bool {
	call := ast.SkipParentheses(expression)
	if call.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	name := callee.AsPropertyAccessExpression().Name()
	if name.Kind != ast.KindIdentifier || !isPureMethod(ruleContext, program, name) {
		return false
	}
	if arguments := call.AsCallExpression().Arguments; arguments != nil {
		for _, argument := range arguments.Nodes {
			if mayBeCallable(ruleContext, argument) {
				return false
			}
		}
	}
	return true
}

// isPureMethod says whether a method name resolves, through every declaration, to a side-effect-free method of the
// default library's String, Array or ReadonlyArray.
func isPureMethod(ruleContext rule.Context, program rule.Program, name *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		owner := declaration.Parent
		if declaration.Kind != ast.KindMethodSignature || owner == nil || owner.Kind != ast.KindInterfaceDeclaration ||
			owner.Name() == nil {
			return false
		}
		if !pureMethods[owner.Name().Text()][name.Text()] {
			return false
		}
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !rule.IsSourceFileDefaultLibrary(program, file) {
			return false
		}
	}
	return true
}

// mayBeCallable says whether an argument is a function: written as one, or of a type with a call signature in any part
// of it. A spread argument is read by its own type.
func mayBeCallable(ruleContext rule.Context, argument *ast.Node) bool {
	value := ast.SkipParentheses(argument)
	if value.Kind == ast.KindArrowFunction || value.Kind == ast.KindFunctionExpression {
		return true
	}
	argumentType := ruleContext.TypeChecker.GetTypeAtLocation(value)
	if argumentType == nil {
		return true
	}
	for part := range type_checking.UnionTypePartsSequence(argumentType) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
			return true
		}
		if len(ruleContext.TypeChecker.GetSignaturesOfType(part, checker.SignatureKindCall)) > 0 {
			return true
		}
	}
	return false
}
