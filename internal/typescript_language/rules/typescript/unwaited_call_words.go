package typescript

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// longestCallInWords is how many characters of a call a finding writes out. A longer one is in the reader's code, and
// buries the question asked of it.
const longestCallInWords = 40

// unwaitedCallWords is what no-floating-promises says of a call that catches everything itself (#qfr228d).
//
// Upstream's words ask for an `await`, a `.catch` or a `void`. A `.catch` would hear nothing there, and none of the
// three says what can still go wrong: the order things happen in. So these ask about that, and `void` answers that it
// was thought of.
type unwaitedCallWords struct {
	ruleContext rule.Context

	// statement is the line the call stands on by itself.
	statement *ast.Node
}

// message is the finding, under an id of its own.
func (words unwaitedCallWords) message() rule.Message {
	call := ast.SkipParentheses(words.statement.Expression())
	name := writtenName(lastNameOf(call.Expression()))
	written := words.ruleContext.NodeText(call)
	isShort := name != "" && len(written) <= longestCallInWords && !strings.ContainsAny(written, "`\n")

	subject, function := "`"+written+"`", "`"+name+"`"
	silenced, waited := "write `void "+written+";`", "`await "+written+";`"
	if !isShort {
		silenced, waited = "put `void` in front of it", "`await` in front of it"
		subject = "`" + name + "(...)`"
	}
	if name == "" {
		subject, function = "this call", "the function it calls"
	}

	question := "What if it's called again before it's done, or if " + words.goneBy() + " is gone by then?"
	mend := "."
	if words.hasLinesBelow() {
		question = "What if the lines below run first, if it's called again before it's done, or if " + words.goneBy() +
			" is gone by then?"
		mend = ": a line that depends on it belongs in " + function + ", after the work."
		if words.canBeAwaited() {
			mend = ": " + waited + " keeps the lines below waiting."
		}
	}
	return rule.Message{
		Id: "floatingCaught",
		Description: "Nothing waits for " + subject + ". " + question + " If all of that is fine, " + silenced +
			" to say so. If not, mend that first" + mend,
	}
}

// goneBy is what may be gone before the work is done: the page where the file holds JSX, the process where it imports a
// module of Node's, and either where neither is to be seen, or both are.
func (words unwaitedCallWords) goneBy() string {
	file := words.ruleContext.SourceFile
	isPage := file.LanguageVariant == core.LanguageVariantJSX
	isProcess := slices.ContainsFunc(file.Imports(), func(module *ast.Node) bool {
		return strings.HasPrefix(module.Text(), "node:")
	})
	switch {
	case isPage && !isProcess:
		return "the page"
	case isProcess && !isPage:
		return "the process"
	}
	return "the page or the process"
}

// canBeAwaited is whether `await` can be written in front of the call: in an `async` function, and at the top of a
// module.
func (words unwaitedCallWords) canBeAwaited() bool {
	for around := words.statement.Parent; around != nil; around = around.Parent {
		switch {
		case ast.IsFunctionLikeDeclaration(around):
			return ast.IsAsyncFunction(around)
		case ast.IsClassStaticBlockDeclaration(around), ast.IsModuleDeclaration(around):
			return false
		}
	}
	return ast.IsExternalModule(words.ruleContext.SourceFile)
}

// hasLinesBelow is whether anything after the statement runs in the function around it, so before the work is done.
func (words unwaitedCallWords) hasLinesBelow() bool {
	// What the code after the call leaves, by the kind of statement it does so with, until the walk is past it.
	left := ast.KindUnknown
	for node := words.statement; node.Parent != nil; node = node.Parent {
		around := node.Parent
		switch {
		case ast.IsFunctionLikeDeclaration(around), ast.IsClassStaticBlockDeclaration(around):
			return false
		case ast.IsTryStatement(around):
			// Its `finally` runs whichever way the rest is left.
			last := around.AsTryStatement().FinallyBlock
			if last != nil && last != node && len(last.Statements()) > 0 {
				return true
			}
		case left != ast.KindUnknown:
			if isLeftBy(around, left) {
				left = ast.KindUnknown
			}
		case around.CanHaveStatements():
			statements := around.Statements()
			var runs bool
			runs, left = runsOn(statements[slices.Index(statements, node)+1:])
			if runs {
				return true
			}
		}
	}
	return false
}

// isLeftBy is whether around is what a statement of kind leaves: a loop or a `switch` for `break`, and a loop, its turn
// of it, for `continue`. A `return` leaves the function.
func isLeftBy(around *ast.Node, kind ast.Kind) bool {
	return kind != ast.KindReturnStatement && ast.IsIterationStatement(around, false) ||
		kind == ast.KindBreakStatement && ast.IsSwitchStatement(around)
}

// runsOn is whether any of statements does something as it's reached, or else the kind of the one that leaves first,
// KindUnknown where none does. `return;` and the cleanup an effect gives back, `return () => { ... }`, only leave.
func runsOn(statements []*ast.Node) (runs bool, left ast.Kind) {
	for _, statement := range statements {
		switch statement.Kind {
		case ast.KindFunctionDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration,
			ast.KindImportDeclaration, ast.KindExportDeclaration, ast.KindEmptyStatement:
			continue
		case ast.KindBreakStatement, ast.KindContinueStatement:
			return false, statement.Kind
		case ast.KindReturnStatement:
			given := statement.Expression()
			if given == nil || ast.IsFunctionExpressionOrArrowFunction(ast.SkipParentheses(given)) {
				return false, statement.Kind
			}
		}
		return true, ast.KindUnknown
	}
	return false, ast.KindUnknown
}
