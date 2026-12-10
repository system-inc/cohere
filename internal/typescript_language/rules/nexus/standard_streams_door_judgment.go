package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// standardStreamsDoorJudgment is one file's state: the log's door, read of the program on the first call of a
// console-shaped name, since most files have none.
type standardStreamsDoorJudgment struct {
	log *doorJudgment
}

// checkCall reports `console.log`, `console.info`, `console.debug`, `console.warn` and `console.error`, each called
// on the global `console`, in a program whose nexus has the log, which isGlobal asks before it answers.
//
// Every other method of the console is left alone: `table`, `dir`, `time`, `timeEnd`, `group`, `groupEnd`, `trace`,
// `assert`, `count` and the rest have no counterpart on the log yet, so the rule would report a call with nowhere to
// send it.
func (judgment *standardStreamsDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	level, levelled := standardStreamsDoorLevels[callee.Name().Text()]
	if !levelled || !judgment.log.isGlobal(ast.SkipParentheses(callee.Expression()), standardStreamsDoorGlobal) {
		return
	}
	judgment.report(node, callee, level)
}

// report reports one console call on node, with its fix where it has one: callee rewritten as the log's member for
// level, joined with the import the log's name needs. The arguments are never touched, so each keeps its text exactly.
func (judgment *standardStreamsDoorJudgment) report(node *ast.Node, callee *ast.Node, level string) {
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
	ruleContext := judgment.log.ruleContext
	fix, fixable := judgment.log.fix(callee, replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}
