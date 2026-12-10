package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// standardStreamsCapabilityJudgment is one file's state: nexus's Log, read of the program on the first call of a
// console-shaped name, since most files have none.
type standardStreamsCapabilityJudgment struct {
	log *capabilityJudgment
}

// checkCall reports `console.log`, `console.info`, `console.debug`, `console.warn` and `console.error`, each called
// on the global `console`, in a program whose nexus has the log, which isGlobal asks before it answers.
//
// Every other method of the console is left alone: `table`, `dir`, `time`, `timeEnd`, `group`, `groupEnd`, `trace`,
// `assert`, `count` and the rest have no counterpart on the log yet, so the rule would report a call with nowhere to
// send it.
func (judgment *standardStreamsCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	level, levelled := standardStreamsLevels[callee.Name().Text()]
	if !levelled || !judgment.log.isGlobal(ast.SkipParentheses(callee.Expression()), standardStreamsGlobal) {
		return
	}
	judgment.report(node, callee, level)
}

// report reports one console call on node, with its fix where it has one: callee rewritten as the log's member for
// level, joined with the import the log's name needs. The arguments are never touched, so each keeps its text exactly.
func (judgment *standardStreamsCapabilityJudgment) report(node *ast.Node, callee *ast.Node, level string) {
	replacement := standardStreamsLogName + "." + level
	message := rule.Message{
		Id: standardStreamsLogText.Id,
		Description: standardStreamsLogText.Render(map[string]string{
			"console": standardStreamsGlobal + "." + callee.Name().Text(),
			"call":    replacement,
			"level":   level,
			"module":  standardStreamsLogModule,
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
