package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// apiCallees tells which of one file's calls make an Api, by what each calls. Asking the checker what a name means at a
// call costs more than all else the rules about an Api's keys do in a file with no Api, and such a file calls the same
// few functions over and over. So what a bare name means at the file's top is asked once, and only a name that means
// one of Nexus's makers there is asked about at each call.
type apiCallees struct {
	typeChecker *checker.Checker
	program     rule.Program
	sourceFile  *ast.SourceFile

	// isMakerAtTop is, for each bare name met so far, whether it means one of the makers at the file's top. It is nil
	// until the first is met.
	isMakerAtTop map[string]bool

	// isEachAsked is whether every callee is asked about at its call, since the file can import a name below its top
	// (importsBelowItsTop). It is read once isMakerAtTop is made.
	isEachAsked bool
}

// apiCalleesOf is what a rule asks about its file's callees, made as its run on the file starts. It reads nothing of
// the file until a callee is met.
func apiCalleesOf(ruleContext rule.Context, program rule.Program) *apiCallees {
	return &apiCallees{typeChecker: ruleContext.TypeChecker, program: program, sourceFile: ruleContext.SourceFile}
}

// importsBelowItsTop reports whether a file can import a name for a part of itself alone: a namespace by an
// `import make = Api.fromEntity` inside it, and a function of a JavaScript file by a `require`.
func importsBelowItsTop(sourceFile *ast.SourceFile) bool {
	return ast.IsSourceFileJS(sourceFile) ||
		slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
			return statement.Kind == ast.KindModuleDeclaration
		})
}

// canMakeApi reports whether a call's callee can be one of Nexus's makers, before it is asked what it means at the
// call. It is false only for a bare name that means no maker at the file's top, since nothing but an import gives a
// maker another name and every import is at the top (importsBelowItsTop). A name nearer the call can hide the one at
// the top, so a true answer is only a reason to ask (isApiMaker).
func (callees *apiCallees) canMakeApi(callee *ast.Node) bool {
	if callee.Kind != ast.KindIdentifier || slices.Contains(apiMakers, callee.Text()) {
		return true
	}
	if callees.isMakerAtTop == nil {
		callees.isMakerAtTop = map[string]bool{}
		callees.isEachAsked = importsBelowItsTop(callees.sourceFile)
	}
	if callees.isEachAsked {
		return true
	}
	name := callee.Text()
	isMaker, isKnown := callees.isMakerAtTop[name]
	if !isKnown {
		isMaker = isApiMakerSymbol(callees.typeChecker, callees.program, callees.typeChecker.ResolveName(name,
			callees.sourceFile.AsNode(), ast.SymbolFlagsValue|ast.SymbolFlagsAlias, false))
		callees.isMakerAtTop[name] = isMaker
	}
	return isMaker
}

// isApiMaker reports whether a call's callee is Nexus's fromEntity or group, under whatever name the file has it.
func (callees *apiCallees) isApiMaker(callee *ast.Node) bool {
	return callees.canMakeApi(callee) && isApiMakerSymbol(callees.typeChecker, callees.program,
		callees.typeChecker.GetSymbolAtLocation(ast.SkipParentheses(callee)))
}

// isApiMakerSymbol reports whether a symbol is one of apiModule's makers. What counts is what apiModule exports under
// those names, wherever the function is written, so each alias on the way there is asked before it is followed.
func isApiMakerSymbol(typeChecker *checker.Checker, program rule.Program, symbol *ast.Symbol) bool {
	reached := symbol
	for range apiMakerAliasDepth {
		switch {
		case reached == nil:
			return false
		case slices.Contains(apiMakers, reached.Name()) && isDeclaredInModule(program, apiModule, reached):
			return true
		case reached.Flags()&ast.SymbolFlagsAlias == 0:
			return false
		}
		reached = checker.CheckerGetImmediateAliasedSymbol(typeChecker, reached)
	}
	return false
}
