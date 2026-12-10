package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// standardStreamsDoorJudgment is one file's state: the doors of standard output and the log, each read of the program
// on the first call of a console-shaped name its half takes, since most files have none.
type standardStreamsDoorJudgment struct {
	standardOutput *doorJudgment
	log            *doorJudgment
}

// checkCall reports `console.log`, judged on the standard output's door, and `console.error`, `console.warn`,
// `console.info` and `console.debug`, judged on the log's, each called on the global `console`. Each half asks its own
// door whether the program has it, inside isGlobal, so a program with one door has only that half judged.
//
// Every other method of the console is left alone: `table`, `dir`, `time`, `timeEnd`, `group`, `groupEnd`, `trace`,
// `assert`, `count` and the rest have no counterpart on either door yet, so the rule would report a call with nowhere
// to send it.
func (judgment *standardStreamsDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	receiver := ast.SkipParentheses(callee.Expression())
	if callee.Name().Text() == standardStreamsDoorOutputMethod {
		if judgment.standardOutput.isGlobal(receiver, standardStreamsDoorGlobal) {
			judgment.reportOutput(node, callee)
		}
		return
	}
	level, levelled := standardStreamsDoorLevels[callee.Name().Text()]
	if !levelled || !judgment.log.isGlobal(receiver, standardStreamsDoorGlobal) {
		return
	}
	judgment.reportLevel(node, callee, level)
}

// reportOutput reports one `console.log` on node, sent to the standard output's line or values.
func (judgment *standardStreamsDoorJudgment) reportOutput(node *ast.Node, callee *ast.Node) {
	method := standardStreamsDoorWriteValues
	if judgment.writesALine(node) {
		method = standardStreamsDoorWriteLine
	}
	replacement := standardStreamsDoorOutputName + "." + method
	message := rule.Message{
		Id: standardStreamsDoorOutputText.Id,
		Description: standardStreamsDoorOutputText.Render(map[string]string{
			"console": standardStreamsDoorGlobal + "." + callee.Name().Text(),
			"door":    replacement,
			"module":  standardStreamsDoorOutputModule,
		}),
	}
	judgment.report(judgment.standardOutput, node, callee, message, replacement)
}

// reportLevel reports one levelled console call on node, sent to the log's member for its level.
func (judgment *standardStreamsDoorJudgment) reportLevel(node *ast.Node, callee *ast.Node, level string) {
	replacement := standardStreamsDoorLogName + "." + level
	message := rule.Message{
		Id: standardStreamsDoorLogText.Id,
		Description: standardStreamsDoorLogText.Render(map[string]string{
			"console": standardStreamsDoorGlobal + "." + callee.Name().Text(),
			"door":    replacement,
			"level":   level,
			"module":  standardStreamsDoorLogModule,
		}),
	}
	judgment.report(judgment.log, node, callee, message, replacement)
}

// report reports one write to the machine's console on node, with its fix where it has one: callee rewritten as
// replacement, joined with the import the door's name needs. The arguments are never touched, so each keeps its text
// exactly.
func (judgment *standardStreamsDoorJudgment) report(
	door *doorJudgment,
	node *ast.Node,
	callee *ast.Node,
	message rule.Message,
	replacement string,
) {
	fix, fixable := door.fix(callee, replacement)
	if !fixable {
		door.ruleContext.ReportNode(node, message)
		return
	}
	door.ruleContext.ReportNodeWithFixes(node, message, fix)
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
