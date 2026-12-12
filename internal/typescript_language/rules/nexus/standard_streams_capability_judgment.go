package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// StandardStreamsConsoleRules are the other rules that judge a console call, by the names a disable directive writes
// them under: ESLint's own and Base's. Exported for the registry's test, which holds that every registered rule whose
// name ends in `no-console` is here.
var StandardStreamsConsoleRules = []string{
	"base/consistency-no-console",
	"no-console",
}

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
	if judgment.isUnderConsoleDirective(node) {
		// The directive says the call is meant to reach the console, a logger's own capture path among them, where
		// the log would wrap what it is handed again. It speaks to that other rule, so this finding stays.
		ruleContext.Note("no fix: a directive for another console rule covers the call")
		ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.log.fix(callee, replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

// isUnderConsoleDirective says whether a disable directive naming one of StandardStreamsConsoleRules covers the line
// a call starts on: a next-line directive on the line above it, or a line directive on its own line, in any spelling
// the suppression index honors, read as it reads them (directives.ParseDisable). A blanket directive names no rule,
// and it silences this rule's finding as well, so it is no statement about the console.
func (judgment *standardStreamsCapabilityJudgment) isUnderConsoleDirective(call *ast.Node) bool {
	ruleContext := judgment.log.ruleContext
	callLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(
		ruleContext.SourceFile,
		rule.TokenRange(ruleContext.SourceFile, call).Pos(),
	)
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.StartLine > callLine {
			// Comments are in source order, so none past the call's line covers it.
			return false
		}
		disable, isDisable := directives.ParseDisable(comment.Text)
		if !isDisable {
			continue
		}
		covers := (disable.Scope == directives.ScopeNextLine && comment.StartLine+1 == callLine) ||
			(disable.Scope == directives.ScopeSameLine && comment.StartLine == callLine)
		if !covers {
			continue
		}
		for _, named := range disable.Rules {
			if slices.Contains(StandardStreamsConsoleRules, named) {
				return true
			}
		}
	}
	return false
}
