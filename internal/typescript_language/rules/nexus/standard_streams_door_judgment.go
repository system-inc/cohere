package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// standardStreamsDoorJudgment is one file's state: the doors of standard output and standard error, read of the
// program on the first call of a console-shaped name, since most files have none.
type standardStreamsDoorJudgment struct {
	standardOutput *doorJudgment
	standardError  *doorJudgment
}

// checkCall reports `console.log`, `console.info` and `console.debug`, and `console.error` and `console.warn`, each
// called on the global `console`.
//
// Every other method of the console is left alone: `table`, `dir`, `time`, `timeEnd`, `group`, `groupEnd`, `trace`,
// `assert`, `count` and the rest have no counterpart on either door yet, so the rule would report a call with nowhere
// to send it.
func (judgment *standardStreamsDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	stream, written := standardStreamsDoorMethods[callee.Name().Text()]
	if !written {
		return
	}
	if !judgment.standardOutput.isGlobal(ast.SkipParentheses(callee.Expression()), standardStreamsDoorGlobal) ||
		!judgment.programHasDoors() {
		return
	}
	judgment.report(node, callee, stream)
}

// programHasDoors says whether the program's nexus has both doors, each exported with every method a fix calls. The
// output door is read already by the time this is asked, since isGlobal reads it before it answers that a name is the
// global, and each door reads the program once for the file.
func (judgment *standardStreamsDoorJudgment) programHasDoors() bool {
	return judgment.standardOutput.programHasDoor() && judgment.standardError.programHasDoor()
}

// report reports one write to the machine's console on node, with its fix where it has one: callee rewritten as the
// door's method, joined with the import the door's name needs. The arguments are never touched, so each keeps its
// text exactly.
func (judgment *standardStreamsDoorJudgment) report(
	node *ast.Node,
	callee *ast.Node,
	stream standardStreamsDoorStream,
) {
	door := judgment.standardOutput
	if stream.name == standardStreamsDoorErrorName {
		door = judgment.standardError
	}
	method := standardStreamsDoorWriteValues
	if judgment.writesALine(node) {
		method = standardStreamsDoorWriteLine
	}
	ruleContext := door.ruleContext
	message := rule.Message{
		Id: stream.id,
		Description: standardStreamsDoorTexts[stream.id].Render(map[string]string{
			"console": standardStreamsDoorGlobal + "." + callee.Name().Text(),
			"door":    stream.name + "." + method,
			"module":  stream.module,
		}),
	}
	fix, fixable := door.fix(callee, stream.name+"."+method)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

// writesALine says whether a console call prints what `writeLine` writes: given nothing, an empty line, or given one
// argument whose type is only a string, which the console prints byte for byte since it formats a string's `%s` and
// `%d` only when values follow it. Anything else, a number, `any`, `unknown`, a union with a non-string, a spread or
// two arguments, is written by `writeValues`, which formats its values as the console does.
func (judgment *standardStreamsDoorJudgment) writesALine(node *ast.Node) bool {
	arguments := node.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) == 0 {
		return true
	}
	if len(arguments.Nodes) != 1 || arguments.Nodes[0].Kind == ast.KindSpreadElement {
		return false
	}
	argumentType := judgment.standardOutput.ruleContext.TypeChecker.GetTypeAtLocation(arguments.Nodes[0])
	if argumentType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(argumentType) {
		if !type_checking.IsTypeFlagSet(part, checker.TypeFlagsStringLike) {
			return false
		}
	}
	return true
}
