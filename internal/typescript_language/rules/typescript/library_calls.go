package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// nodeTypesPackage is the package Node's own types are installed as.
const nodeTypesPackage = "@types/node"

// losslessOfDefaultLibrary is the functions TypeScript's own library files declare that lose no promise of a function
// they're handed, though its type there gives nothing back. `finally` waits for what the function gives back, and a
// failure in it fails the promise `finally` gives. The others never run it: they look for it among what they hold.
// No other declaration in those files has one of these names and takes a function.
var losslessOfDefaultLibrary = map[string]bool{
	"finally":             true,
	"removeEventListener": true,
	"delete":              true,
	"get":                 true,
	"has":                 true,
	"includes":            true,
	"indexOf":             true,
	"lastIndexOf":         true,
}

// losslessOfNode is those Node's own types declare. A stream's `compose` waits, and a failure is the stream's `error`.
// The others never run the function. `get` isn't one here: Node's is `http.get`, which starts what it's handed.
var losslessOfNode = map[string]bool{
	"compose":             true,
	"listenerCount":       true,
	"off":                 true,
	"removeEventListener": true,
	"removeListener":      true,
	"unsubscribe":         true,
	"unwatchFile":         true,
}

// libraryCalls tells which calls lose no promise of a function they're handed, though the function's type there gives
// nothing back: the library waits for it, or never runs it (#22f3kh5).
//
// It goes by who declares what is called, and never by the name alone. An `off` of the project's own may well start the
// function, and so may one of a package nobody has looked into.
type libraryCalls struct {
	typeChecker *checker.Checker
	program     rule.Program
}

// areLossless is whether call is one of those calls. Where it may be one of several functions, as `either.off` is of
// two emitters, each of them has to be, and so has each way a function can be called.
func (calls libraryCalls) areLossless(call *ast.Node) bool {
	// Of a type parameter bound to one of two functions the checker makes one signature, declared where the first is.
	// The apparent type is the two.
	called := checker.CheckerGetApparentType(
		calls.typeChecker, calls.typeChecker.GetTypeAtLocation(call.Expression()))
	isLossless := false
	for part := range type_checking.UnionTypePartsSequence(called) {
		for _, signature := range type_checking.GetCallSignatures(calls.typeChecker, part) {
			if !calls.isLossless(signature) {
				return false
			}
			isLossless = true
		}
	}
	return isLossless
}

// isLosslessFor is areLossless for value, a function where something wants one, and false where that's no call.
func (calls libraryCalls) isLosslessFor(value *ast.Node) bool {
	return ast.IsCallExpression(value.Parent) && calls.areLossless(value.Parent)
}

// isLossless is whether signature is declared by one of the two libraries, under a name of its list.
func (calls libraryCalls) isLossless(signature *checker.Signature) bool {
	declaration := signature.Declaration()
	if declaration == nil || declaration.Name() == nil || !ast.IsIdentifier(declaration.Name()) {
		return false
	}
	name, file := declaration.Name().Text(), ast.GetSourceFileOfNode(declaration)
	return losslessOfDefaultLibrary[name] && rule.IsSourceFileDefaultLibrary(calls.program, file) ||
		losslessOfNode[name] && rule.IsFileOfPackage(calls.program, file, nodeTypesPackage)
}
