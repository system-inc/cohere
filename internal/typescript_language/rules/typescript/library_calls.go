package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// nodeTypesPackage is the package Node's own types are installed as.
const nodeTypesPackage = "@types/node"

// losslessOfDefaultLibrary is the functions TypeScript's own library files declare that never run a function they're
// handed, though its type there gives nothing back. They look for it among what they hold. No other declaration in
// those files has one of these names and takes a function.
var losslessOfDefaultLibrary = map[string]bool{
	"removeEventListener": true,
	"delete":              true,
	"get":                 true,
	"has":                 true,
	"includes":            true,
	"indexOf":             true,
	"lastIndexOf":         true,
}

// losslessOfNode is those Node's own types declare, and a stream's `compose`, which waits for the function and gives
// its failure as the stream's `error`. With nobody listening for that, Node ends the program and says why. `get` isn't
// one here: Node's is `http.get`, which starts what it's handed.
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
	chains      promiseChains
}

// newLibraryCalls is libraryCalls for asking, the rule that would speak of a promise that is lost. program is
// ruleContext's, named by the caller, so what the rule reads of it is said there.
func newLibraryCalls(ruleContext rule.Context, program rule.Program, asking string) libraryCalls {
	return libraryCalls{
		typeChecker: ruleContext.TypeChecker,
		program:     program,
		chains:      newPromiseChains(ruleContext, asking),
	}
}

// areLossless is whether call is one of those calls. A `finally` hands the failure of its function on to the promise it
// gives, so it loses none where that promise is heard.
func (calls libraryCalls) areLossless(call *ast.Node) bool {
	return calls.areAll(call, calls.isLossless) || calls.areFinally(call) && calls.chains.isHeard(call)
}

// areFinally is whether call is of a promise's own `finally`.
func (calls libraryCalls) areFinally(call *ast.Node) bool {
	return calls.areAll(call, func(name string, file *ast.SourceFile) bool {
		return name == "finally" && rule.IsSourceFileDefaultLibrary(calls.program, file)
	})
}

// isLosslessFor is areLossless for value, a function where something wants one, and false where that's no call.
func (calls libraryCalls) isLosslessFor(value *ast.Node) bool {
	return ast.IsCallExpression(value.Parent) && calls.areLossless(value.Parent)
}

// isLossless is whether name, declared in file, is on the list of the library that file is of.
func (calls libraryCalls) isLossless(name string, file *ast.SourceFile) bool {
	return losslessOfDefaultLibrary[name] && rule.IsSourceFileDefaultLibrary(calls.program, file) ||
		losslessOfNode[name] && rule.IsFileOfPackage(calls.program, file, nodeTypesPackage)
}

// areAll is whether is holds of what call calls, by its name and the file that declares it. Where it may be one of
// several functions, as `either.off` is of two emitters, it has to hold of each, and of each way a function can be
// called.
func (calls libraryCalls) areAll(call *ast.Node, is func(name string, file *ast.SourceFile) bool) bool {
	// Of a type parameter bound to one of two functions the checker makes one signature, declared where the first is.
	// The apparent type is the two.
	called := checker.CheckerGetApparentType(
		calls.typeChecker, calls.typeChecker.GetTypeAtLocation(call.Expression()))
	isAny := false
	for part := range type_checking.UnionTypePartsSequence(called) {
		for _, signature := range type_checking.GetCallSignatures(calls.typeChecker, part) {
			declaration := signature.Declaration()
			if declaration == nil || declaration.Name() == nil || !ast.IsIdentifier(declaration.Name()) ||
				!is(declaration.Name().Text(), ast.GetSourceFileOfNode(declaration)) {
				return false
			}
			isAny = true
		}
	}
	return isAny
}
